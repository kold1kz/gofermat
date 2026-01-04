// Package config содержит логику инициализации и валидации
// конфигурации сервиса накопительной системы лояльности «Гофермарт».
//
// Конфигурация может задаваться через:
//   - флаги командной строки;
//   - переменные окружения ОС;
//   - значения по умолчанию.
package config

import (
	"flag"
	"fmt"
	"os"
	"time"
)

// Config описывает конфигурацию сервиса.
//
// Используется для хранения параметров запуска HTTP-сервера,
// подключения к базе данных, взаимодействия с системой начислений
// и настройки аутентификации.
type Config struct {
	// Адрес и порт HTTP-сервера.
	RunAddress string

	// URI подключения к базе данных PostgreSQL.
	DatabaseURI string

	// Адрес системы расчёта баллов лояльности.
	AccrualSystemAddress string

	// Секрет для подписи JWT-токенов.
	JWTSecret string

	// Время жизни JWT-токена.
	TokenTTL time.Duration
}

// Init инициализирует конфигурацию сервиса.
//
// Значения читаются в следующем порядке приоритета:
//  1. переменные окружения;
//  2. флаги командной строки;
//  3. значения по умолчанию.
//
// Функция не выполняет валидацию конфигурации —
// для этого необходимо вызвать метод Validate.
func Init() *Config {
	cfg := &Config{}

	flag.StringVar(
		&cfg.RunAddress,
		"a",
		"localhost:8080",
		"HTTP server address",
	)
	flag.StringVar(
		&cfg.DatabaseURI,
		"d",
		"postgres://username:password@localhost:5432/database_name",
		"Database address",
	)
	flag.StringVar(
		&cfg.AccrualSystemAddress,
		"r",
		"http://localhost:8080",
		"адрес системы расчёта начислений",
	)
	flag.StringVar(
		&cfg.JWTSecret,
		"jwt-secret",
		"testvalue",
		"JWT secret",
	)
	flag.DurationVar(
		&cfg.TokenTTL,
		"jwt-ttl",
		24*time.Hour,
		"JWT token ttl",
	)

	flag.Parse()

	if envJwtSecret := os.Getenv("JWT_SECRET"); envJwtSecret != "" {
		cfg.JWTSecret = envJwtSecret
	}
	if envServer := os.Getenv("RUN_ADDRESS"); envServer != "" {
		cfg.RunAddress = envServer
	}
	if envDatabaseURI := os.Getenv("DATABASE_URI"); envDatabaseURI != "" {
		cfg.DatabaseURI = envDatabaseURI
	}
	if envAccrualSystemAddress := os.Getenv("ACCRUAL_SYSTEM_ADDRESS"); envAccrualSystemAddress != "" {
		cfg.AccrualSystemAddress = envAccrualSystemAddress
	}

	return cfg
}

// Validate проверяет корректность конфигурации сервиса.
//
// Возвращает ошибку, если один из обязательных параметров
// не задан или имеет некорректное значение.
func (c *Config) Validate() error {
	if c.RunAddress == "" {
		return fmt.Errorf("RUN_ADDRESS cannot be empty")
	}
	if c.DatabaseURI == "" {
		return fmt.Errorf("DATABASE_URI cannot be empty")
	}
	if c.AccrualSystemAddress == "" {
		return fmt.Errorf("ACCRUAL_SYSTEM_ADDRESS cannot be empty")
	}
	if c.JWTSecret == "" {
		return fmt.Errorf("JWT_SECRET cannot be empty")
	}
	return nil
}
