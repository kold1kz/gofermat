package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

type User struct {
	ID           int64
	Login        string
	PasswordHash string
}

var (
	ErrLoginTaken   = errors.New("login taken")
	ErrUserNotFound = errors.New("user not found")
)

type UserRepository interface {
	Create(ctx context.Context, login string, passwordHash string) (int64, error)
	GetByLogin(ctx context.Context, login string) (User, error)
}

type UserRepositorySQL struct {
	database *sql.DB
}

func NewUserRepositorySQL(database *sql.DB) *UserRepositorySQL {
	return &UserRepositorySQL{database: database}
}

func (repository *UserRepositorySQL) Create(ctx context.Context, login string, passwordHash string) (int64, error) {
	var userID int64

	err := repository.database.QueryRowContext(
		ctx,
		`INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id`,
		login,
		passwordHash,
	).Scan(&userID)

	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return 0, ErrLoginTaken
		}
		return 0, err
	}

	return userID, nil
}

func (repository *UserRepositorySQL) GetByLogin(ctx context.Context, login string) (User, error) {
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
