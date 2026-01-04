// Package handler содержит HTTP-хендлеры сервиса накопительной системы лояльности «Гофермарт».
package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/middleware"
	"github.com/kold1kz/gofermat/internal/repository"
)

// BalanceService описывает бизнес-логику, необходимую для работы
// хендлеров баланса и списаний.
//
// Выделение интерфейса позволяет:
//   - не связывать хендлер с конкретной реализацией сервиса;
//   - легко писать unit-тесты с моками.
type BalanceService interface {
	// GetBalance возвращает текущий баланс пользователя и сумму списаний за всё время.
	GetBalance(ctx context.Context, userID int64) (repository.Balance, error)

	// Withdraw регистрирует списание баллов в счёт оплаты заказа.
	Withdraw(ctx context.Context, userID int64, orderNumber string, amount float64) error

	// ListWithdrawals возвращает список операций списания пользователя.
	ListWithdrawals(ctx context.Context, userID int64) ([]repository.Withdrawal, error)
}

// BalanceHandler реализует HTTP-хендлеры для работы с балансом пользователя:
// получение баланса, списание и получение истории списаний.
type BalanceHandler struct {
	service BalanceService
}

// NewBalanceHandler создаёт новый BalanceHandler.
func NewBalanceHandler(service BalanceService) *BalanceHandler {
	return &BalanceHandler{service: service}
}

// balanceResponse описывает формат ответа для GET /api/user/balance.
type balanceResponse struct {
	Current   float64 `json:"current"`
	Withdrawn float64 `json:"withdrawn"`
}

// GetBalance возвращает текущий баланс пользователя.
//
// Хендлер доступен только авторизованному пользователю (userID берётся из контекста).
//
// Возможные ответы:
//   - 200 — успешная обработка запроса;
//   - 401 — пользователь не авторизован (обычно обрабатывается middleware до хендлера);
//   - 500 — внутренняя ошибка сервера.
func (handler *BalanceHandler) GetBalance(ginContext *gin.Context) {
	userIDAny, _ := ginContext.Get(middleware.ContextUserIDKey)
	userID := userIDAny.(int64)

	balance, err := handler.service.GetBalance(ginContext.Request.Context(), userID)
	if err != nil {
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	ginContext.JSON(http.StatusOK, balanceResponse{
		Current:   balance.Current,
		Withdrawn: balance.Withdrawn,
	})
}

// withdrawRequest описывает формат запроса для POST /api/user/balance/withdraw.
type withdrawRequest struct {
	Order string  `json:"order"`
	Sum   float64 `json:"sum"`
}

// Withdraw регистрирует списание баллов пользователя в счёт оплаты заказа.
//
// Возможные ответы:
//   - 200 — успешная обработка запроса;
//   - 401 — пользователь не авторизован (обычно обрабатывается middleware до хендлера);
//   - 402 — на счету недостаточно средств;
//   - 422 — неверный формат запроса или бизнес-валидация (например, неверный номер заказа);
//   - 500 — внутренняя ошибка сервера.
func (handler *BalanceHandler) Withdraw(ginContext *gin.Context) {
	userIDAny, _ := ginContext.Get(middleware.ContextUserIDKey)
	userID := userIDAny.(int64)

	var request withdrawRequest
	if err := ginContext.ShouldBindJSON(&request); err != nil || request.Order == "" {
		ginContext.Status(http.StatusUnprocessableEntity)
		return
	}

	err := handler.service.Withdraw(ginContext.Request.Context(), userID, request.Order, request.Sum)
	if err != nil {
		if err == repository.ErrInsufficientFunds {
			ginContext.Status(http.StatusPaymentRequired)
			return
		}
		ginContext.Status(http.StatusUnprocessableEntity)
		return
	}

	ginContext.Status(http.StatusOK)
}

// withdrawalResponse описывает формат ответа для GET /api/user/withdrawals.
type withdrawalResponse struct {
	Order       string  `json:"order"`
	Sum         float64 `json:"sum"`
	ProcessedAt string  `json:"processed_at"`
}

// ListWithdrawals возвращает список списаний пользователя, отсортированный по времени
// от новых к старым. Дата форматируется в RFC3339.
//
// Возможные ответы:
//   - 200 — успешная обработка запроса;
//   - 204 — списаний нет;
//   - 401 — пользователь не авторизован (обычно обрабатывается middleware до хендлера);
//   - 500 — внутренняя ошибка сервера.
func (handler *BalanceHandler) ListWithdrawals(ginContext *gin.Context) {
	userIDAny, _ := ginContext.Get(middleware.ContextUserIDKey)
	userID := userIDAny.(int64)

	items, err := handler.service.ListWithdrawals(ginContext.Request.Context(), userID)
	if err != nil {
		ginContext.Status(http.StatusInternalServerError)
		return
	}
	if len(items) == 0 {
		ginContext.Status(http.StatusNoContent)
		return
	}

	resp := make([]withdrawalResponse, 0, len(items))
	for _, item := range items {
		resp = append(resp, withdrawalResponse{
			Order:       item.Order,
			Sum:         item.Sum,
			ProcessedAt: item.ProcessedAt.Format(time.RFC3339),
		})
	}

	ginContext.JSON(http.StatusOK, resp)
}
