package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestUserRepositorySQL_Create_OK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewUserRepositorySQL(db)

	mock.ExpectQuery(regexp.QuoteMeta(
		`INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id`,
	)).
		WithArgs("test", "hash").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(1)))

	id, err := repo.Create(context.Background(), "test", "hash")
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if id != 1 {
		t.Fatalf("expected id=1 got %d", id)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestUserRepositorySQL_Create_LoginTaken(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewUserRepositorySQL(db)

	mock.ExpectQuery(regexp.QuoteMeta(
		`INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id`,
	)).
		WithArgs("test", "hash").
		WillReturnError(&pgconn.PgError{Code: "23505"})

	_, err = repo.Create(context.Background(), "test", "hash")
	if !errors.Is(err, ErrLoginTaken) {
		t.Fatalf("expected ErrLoginTaken, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestUserRepositorySQL_Create_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewUserRepositorySQL(db)

	dbErr := errors.New("db error")

	mock.ExpectQuery(regexp.QuoteMeta(
		`INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id`,
	)).
		WithArgs("test", "hash").
		WillReturnError(dbErr)

	_, err = repo.Create(context.Background(), "test", "hash")
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected db error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestUserRepositorySQL_GetByLogin_OK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewUserRepositorySQL(db)

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, login, password_hash FROM users WHERE login=$1`,
	)).
		WithArgs("test").
		WillReturnRows(sqlmock.NewRows([]string{"id", "login", "password_hash"}).
			AddRow(int64(1), "test", "hash"))

	u, err := repo.GetByLogin(context.Background(), "test")
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}

	if u.ID != 1 || u.Login != "test" || u.PasswordHash != "hash" {
		t.Fatalf("unexpected user: %+v", u)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestUserRepositorySQL_GetByLogin_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewUserRepositorySQL(db)

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, login, password_hash FROM users WHERE login=$1`,
	)).
		WithArgs("test").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetByLogin(context.Background(), "test")
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestUserRepositorySQL_GetByLogin_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewUserRepositorySQL(db)

	dbErr := errors.New("db error")

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, login, password_hash FROM users WHERE login=$1`,
	)).
		WithArgs("test").
		WillReturnError(dbErr)

	_, err = repo.GetByLogin(context.Background(), "test")
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected db error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
