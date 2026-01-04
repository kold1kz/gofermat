// Package repository содержит реализации репозиториев для работы
// с пользователями системы лояльности «Гофермарт».
package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// User представляет пользователя системы лояльности.
//
// Используется для аутентификации и авторизации.
// Пароль хранится в виде хэша.
type User struct {
	// ID — уникальный идентификатор пользователя.
	ID int64
	// Login — логин пользователя (уникальный).
	Login string
	// PasswordHash — bcrypt-хэш пароля пользователя.
	PasswordHash string
}

var (
	// ErrLoginTaken возвращается при попытке регистрации
	// пользователя с уже существующим логином.
	ErrLoginTaken = errors.New("login taken")

	// ErrUserNotFound возвращается, если пользователь
	// с указанным логином не найден в базе данных.
	ErrUserNotFound = errors.New("user not found")
)

// UserRepository описывает интерфейс репозитория пользователей.
//
// Отвечает за:
// - создание пользователя;
// - получение пользователя по логину.
type UserRepository interface {
	// Create создаёт нового пользователя.
	//
	// Возвращает:
	// - идентификатор созданного пользователя;
	// - ErrLoginTaken, если логин уже существует.
	Create(ctx context.Context, login string, passwordHash string) (int64, error)

	// GetByLogin возвращает пользователя по логину.
	//
	// Возвращает ErrUserNotFound, если пользователь не найден.
	GetByLogin(ctx context.Context, login string) (User, error)
}

// UserRepositorySQL — SQL-реализация репозитория пользователей.
type UserRepositorySQL struct {
	database *sql.DB
}

// NewUserRepositorySQL создаёт новый SQL-репозиторий пользователей.
func NewUserRepositorySQL(database *sql.DB) *UserRepositorySQL {
	return &UserRepositorySQL{database: database}
}

// Create создаёт нового пользователя в базе данных.
//
// Логин пользователя должен быть уникальным.
// В случае нарушения уникальности возвращается ErrLoginTaken.
func (repository *UserRepositorySQL) Create(
	ctx context.Context,
	login string,
	passwordHash string,
) (int64, error) {

	var userID int64

	err := repository.database.QueryRowContext(
		ctx,
		`INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id`,
		login,
		passwordHash,
	).Scan(&userID)

	if err != nil {
		var postgresError *pgconn.PgError
		// Код 23505 — нарушение уникального ограничения в PostgreSQL
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return 0, ErrLoginTaken
		}
		return 0, err
	}

	return userID, nil
}

// GetByLogin возвращает пользователя по логину.
//
// Если пользователь не найден, возвращается ErrUserNotFound.
func (repository *UserRepositorySQL) GetByLogin(
	ctx context.Context,
	login string,
) (User, error) {

	var user User

	err := repository.database.QueryRowContext(
		ctx,
		`SELECT id, login, password_hash FROM users WHERE login=$1`,
		login,
	).Scan(&user.ID, &user.Login, &user.PasswordHash)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, err
	}

	return user, nil
}
