package config

import (
	"flag"
	"fmt"
	"os"
	"time"
)

type Config struct {
	RunAddress           string
	DatabaseURI          string
	AccrualSystemAddress string

	JWTSecret string
	TokenTTL  time.Duration
}

func Init() *Config {
	cfg := &Config{}

	flag.StringVar(&cfg.RunAddress, "a", "localhost:8080", "HTTP server address")
	flag.StringVar(&cfg.DatabaseURI, "d", "postgres://username:password@localhost:5432/database_name",
		"Database address")
	flag.StringVar(&cfg.AccrualSystemAddress, "r", "http://localhost:8080",
		"адрес системы расчёта начислений: переменная окружения ОС")
	flag.StringVar(&cfg.JWTSecret, "jwt-secret", "testvalue", "JWT secret")
	flag.DurationVar(&cfg.TokenTTL, "jwt-ttl", 24*time.Hour, "JWT token ttl")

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
