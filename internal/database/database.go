// Package database содержит логику инициализации и управления
// подключением к базе данных PostgreSQL.
//
// Пакет отвечает за:
//   - открытие соединения с БД;
//   - проверку доступности БД;
//   - применение миграций;
//   - корректное закрытие соединения.
package database

import (
	"database/sql"
	"fmt"
	"log"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Pinger описывает минимальный интерфейс для проверки доступности БД.
// Используется для абстрагирования источника данных в тестах.
type Pinger interface {
	Ping() error
}

// DB является обёрткой над *sql.DB и инкапсулирует
// логику работы с подключением к базе данных.
type DB struct {
	db *sql.DB
}

// NewDB инициализирует подключение к базе данных PostgreSQL.
//
// Если строка подключения (dsn) пустая, возвращается объект DB
// без активного соединения, что позволяет запускать сервис
// в режиме без БД (например, в тестах).
//
// При успешном подключении:
//   - выполняется проверка доступности БД (Ping);
//   - применяются миграции базы данных.
func NewDB(dsn string) (*DB, error) {
	if dsn == "" {
		return &DB{db: nil}, nil
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	if err := AutoMigrate(db); err != nil {
		return nil, fmt.Errorf("failed to apply migrations: %w", err)
	}

	log.Printf("Database connected and migrations applied")
	return &DB{db: db}, nil
}

// Ping проверяет доступность базы данных.
//
// Возвращает ошибку, если база данных не сконфигурирована
// или соединение недоступно.
func (d *DB) Ping() error {
	if d == nil || d.db == nil {
		return fmt.Errorf("database not configured")
	}
	return d.db.Ping()
}

// Close корректно закрывает соединение с базой данных.
//
// Если база данных не была инициализирована,
// метод не выполняет никаких действий.
func (d *DB) Close() error {
	if d == nil || d.db == nil {
		return nil
	}
	return d.db.Close()
}

// GetDB возвращает внутренний объект *sql.DB.
//
// Используется репозиториями для выполнения SQL-запросов.
func (d *DB) GetDB() *sql.DB {
	return d.db
}

// IsConfigured возвращает true, если подключение к базе данных
// было успешно инициализировано.
func (d *DB) IsConfigured() bool {
	return d.db != nil
}
