package database

import (
	"database/sql"
	"fmt"
	"log"

	migrate "github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

// AutoMigrate выполняет автоматическое применение миграций базы данных.
//
// Функция использует библиотеку golang-migrate и применяет миграции
// из директории "migrations" к базе данных PostgreSQL.
//
// Если все миграции уже были применены ранее, функция не возвращает ошибку.
// Ошибка migrate.ErrNoChange считается нормальным состоянием.
//
// Функция предназначена для вызова при старте сервиса и является идемпотентной.
func AutoMigrate(db *sql.DB) error {
	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		return fmt.Errorf("failed to create migration driver: %w", err)
	}

	m, err := migrate.NewWithDatabaseInstance(
		"file://migrations",
		"postgres",
		driver,
	)
	if err != nil {
		return fmt.Errorf("failed to create migration instance: %w", err)
	}

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("failed to apply migrations: %w", err)
	}

	log.Printf("Database migrations applied successfully")
	return nil
}
