// Package main содержит точку входа сервиса накопительной системы лояльности «Гофермарт».
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/accrual"
	"github.com/kold1kz/gofermat/internal/config"
	"github.com/kold1kz/gofermat/internal/database"
	"github.com/kold1kz/gofermat/internal/handler"
	"github.com/kold1kz/gofermat/internal/middleware"
	"github.com/kold1kz/gofermat/internal/repository"
	"github.com/kold1kz/gofermat/internal/service"
	"github.com/kold1kz/gofermat/internal/worker"
)

// основная функция с инициализаей конфига, запуск сервера и воркера
func main() {
	// Инициализация конфигурации приложения и базовая валидация параметров запуска.
	configuration := config.Init()
	if err := configuration.Validate(); err != nil {
		log.Fatalf("Configuration error: %v", err)
	}
	// Инициализация логгера.
	logger := middleware.InitLogger()
	defer logger.Sync()
	// Подключение к базе данных PostgreSQL и применение миграций.
	db, err := database.NewDB(configuration.DatabaseURI)
	if err != nil {
		log.Fatalf("Database error: %v", err)
	}
	defer db.Close()
	// Подготовка секрета для подписи JWT.
	jwtSigningSecret := []byte(configuration.JWTSecret)
	// Сборка зависимостей приложения (DI вручную): репозитории → сервисы → хендлеры.
	userRepository := repository.NewUserRepositorySQL(db.GetDB())
	userService := service.NewUserService(userRepository)
	authHandler := handler.NewAuthHandler(userService, jwtSigningSecret, configuration.TokenTTL)

	orderRepository := repository.NewOrderRepositorySQL(db.GetDB())
	orderService := service.NewOrderService(orderRepository)
	ordersHandler := handler.NewOrdersHandler(orderService)

	balanceRepository := repository.NewBalanceRepositorySQL(db.GetDB())
	balanceService := service.NewBalanceService(balanceRepository)
	balanceHandler := handler.NewBalanceHandler(balanceService)
	// Клиент внешней системы начислений и фоновый воркер для периодической проверки заказов.
	accrualClient := accrual.NewClient(configuration.AccrualSystemAddress, 3*time.Second)
	accrualWorker := worker.NewAccrualWorker(
		logger.Desugar().Sugar(),
		orderRepository,
		accrualClient,
		2*time.Second,
		20,
		5,
		2*time.Minute,
	)
	// Контекст завершения приложения: отменяется по SIGINT/SIGTERM.
	rootContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Настройка HTTP-роутера и middleware (восстановление после panic, gzip, логирование).
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.GzipMiddleware())
	router.Use(middleware.HTTPLoggingMiddleware(logger))
	// Публичные эндпоинты (не требуют авторизации).
	router.POST("/api/user/register", authHandler.Register)
	router.POST("/api/user/login", authHandler.Login)
	// Приватные эндпоинты (требуют JWT).
	authorizedUserGroup := router.Group("/api/user")
	authorizedUserGroup.Use(middleware.JWTAuthenticationMiddleware(
		middleware.JWTAuthenticationMiddlewareConfig{
			JWTSigningSecret: jwtSigningSecret,
		},
	))
	// Тестовый эндпоинт для проверки, что userID успешно извлекается из JWT.
	authorizedUserGroup.GET("/me", func(c *gin.Context) {
		userID, _ := c.Get(middleware.ContextUserIDKey)
		c.JSON(http.StatusOK, gin.H{"user_id": userID})
	})
	// Эндпоинты заказов и баланса.
	authorizedUserGroup.POST("/orders", ordersHandler.SubmitOrder)
	authorizedUserGroup.GET("/orders", ordersHandler.ListOrders)
	authorizedUserGroup.GET("/balance", balanceHandler.GetBalance)
	authorizedUserGroup.POST("/balance/withdraw", balanceHandler.Withdraw)
	authorizedUserGroup.GET("/withdrawals", balanceHandler.ListWithdrawals)
	// Запуск воркера в отдельной горутине и ожидание его завершения через WaitGroup.
	var waitGroup sync.WaitGroup
	waitGroup.Add(1)
	go func() {
		defer waitGroup.Done()
		accrualWorker.Run(rootContext)
	}()
	// HTTP-сервер нужен, чтобы корректно выполнять graceful shutdown через Server.Shutdown.
	httpServer := &http.Server{
		Addr:    configuration.RunAddress,
		Handler: router,
	}
	// Запуск HTTP-сервера в отдельной горутине.
	go func() {
		log.Printf("Server starting on %s", configuration.RunAddress)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP server failed: %v", err)
			stop() // попросим всё завершиться
		}
	}()
	// Ожидание сигнала завершения (SIGINT/SIGTERM).
	<-rootContext.Done()
	log.Printf("Shutdown started...")
	// Graceful shutdown HTTP-сервера с таймаутом.
	shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(shutdownContext); err != nil {
		log.Printf("HTTP shutdown error: %v", err)
	} else {
		log.Printf("HTTP server stopped")
	}
	// Дожидаемся остановки воркера и завершаем приложение.
	waitGroup.Wait()
	log.Printf("Worker stopped")
	log.Printf("Shutdown complete")
}
