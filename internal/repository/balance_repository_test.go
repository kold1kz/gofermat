package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
)

func TestBalanceRepositorySQL_GetBalance_OK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT current_balance, withdrawn_total FROM users WHERE id=$1`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"current_balance", "withdrawn_total"}).AddRow(100.5, 20.0))

	got, err := repo.GetBalance(context.Background(), 7)
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if got.Current != 100.5 || got.Withdrawn != 20.0 {
		t.Fatalf("unexpected balance: %+v", got)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_GetBalance_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	dbErr := errors.New("db error")
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT current_balance, withdrawn_total FROM users WHERE id=$1`,
	)).
		WithArgs(int64(7)).
		WillReturnError(dbErr)

	_, err = repo.GetBalance(context.Background(), 7)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected db error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_Withdraw_BeginTxError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	dbErr := errors.New("begin error")
	mock.ExpectBegin().WillReturnError(dbErr)

	err = repo.Withdraw(context.Background(), 7, "123", 10)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected begin error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_Withdraw_SelectBalanceError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	dbErr := errors.New("select error")

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT current_balance FROM users WHERE id=$1 FOR UPDATE`,
	)).
		WithArgs(int64(7)).
		WillReturnError(dbErr)
	mock.ExpectRollback()

	err = repo.Withdraw(context.Background(), 7, "123", 10)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected select error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_Withdraw_InsufficientFunds(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT current_balance FROM users WHERE id=$1 FOR UPDATE`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"current_balance"}).AddRow(5.0))
	mock.ExpectRollback()

	err = repo.Withdraw(context.Background(), 7, "123", 10.0)
	if !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("expected ErrInsufficientFunds, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_Withdraw_InsertError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	dbErr := errors.New("insert error")

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT current_balance FROM users WHERE id=$1 FOR UPDATE`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"current_balance"}).AddRow(100.0))

	mock.ExpectExec(regexp.QuoteMeta(
		`INSERT INTO withdrawals(user_id, order_number, amount, processed_at)
		 VALUES ($1, $2, $3, now())`,
	)).
		WithArgs(int64(7), "123", 10.0).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	err = repo.Withdraw(context.Background(), 7, "123", 10.0)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected insert error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_Withdraw_UpdateError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	dbErr := errors.New("update error")

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT current_balance FROM users WHERE id=$1 FOR UPDATE`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"current_balance"}).AddRow(100.0))

	mock.ExpectExec(regexp.QuoteMeta(
		`INSERT INTO withdrawals(user_id, order_number, amount, processed_at)
		 VALUES ($1, $2, $3, now())`,
	)).
		WithArgs(int64(7), "123", 10.0).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectExec(regexp.QuoteMeta(
		`UPDATE users
		   SET current_balance = current_balance - $1,
		       withdrawn_total = withdrawn_total + $1,
		       updated_at = now()
		 WHERE id=$2`,
	)).
		WithArgs(10.0, int64(7)).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	err = repo.Withdraw(context.Background(), 7, "123", 10.0)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected update error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_Withdraw_OK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT current_balance FROM users WHERE id=$1 FOR UPDATE`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"current_balance"}).AddRow(100.0))

	mock.ExpectExec(regexp.QuoteMeta(
		`INSERT INTO withdrawals(user_id, order_number, amount, processed_at)
		 VALUES ($1, $2, $3, now())`,
	)).
		WithArgs(int64(7), "123", 10.0).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectExec(regexp.QuoteMeta(
		`UPDATE users
		   SET current_balance = current_balance - $1,
		       withdrawn_total = withdrawn_total + $1,
		       updated_at = now()
		 WHERE id=$2`,
	)).
		WithArgs(10.0, int64(7)).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	err = repo.Withdraw(context.Background(), 7, "123", 10.0)
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_ListWithdrawals_OK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	t1 := time.Date(2025, 12, 29, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2025, 12, 29, 9, 0, 0, 0, time.UTC)

	rows := sqlmock.NewRows([]string{"order_number", "amount", "processed_at"}).
		AddRow("A", 10.0, t1).
		AddRow("B", 5.5, t2)

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT order_number, amount, processed_at
		   FROM withdrawals
		  WHERE user_id=$1
		  ORDER BY processed_at DESC`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(rows)

	got, err := repo.ListWithdrawals(context.Background(), 7)
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(got))
	}
	if got[0].Order != "A" || got[0].Sum != 10.0 || !got[0].ProcessedAt.Equal(t1) {
		t.Fatalf("unexpected row[0]: %+v", got[0])
	}
	if got[1].Order != "B" || got[1].Sum != 5.5 || !got[1].ProcessedAt.Equal(t2) {
		t.Fatalf("unexpected row[1]: %+v", got[1])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_ListWithdrawals_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	dbErr := errors.New("query error")
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT order_number, amount, processed_at
		   FROM withdrawals
		  WHERE user_id=$1
		  ORDER BY processed_at DESC`,
	)).
		WithArgs(int64(7)).
		WillReturnError(dbErr)

	_, err = repo.ListWithdrawals(context.Background(), 7)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected query error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_ListWithdrawals_ScanError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	// processed_at должен сканиться в time.Time, дадим строку
	rows := sqlmock.NewRows([]string{"order_number", "amount", "processed_at"}).
		AddRow("A", 10.0, "not-a-time")

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT order_number, amount, processed_at
		   FROM withdrawals
		  WHERE user_id=$1
		  ORDER BY processed_at DESC`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(rows)

	_, err = repo.ListWithdrawals(context.Background(), 7)
	if err == nil {
		t.Fatalf("expected scan error, got nil")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBalanceRepositorySQL_ListWithdrawals_RowsErr(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewBalanceRepositorySQL(db)

	rows := sqlmock.NewRows([]string{"order_number", "amount", "processed_at"}).
		AddRow("A", 10.0, time.Now()).
		RowError(0, errors.New("row error"))

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT order_number, amount, processed_at
		   FROM withdrawals
		  WHERE user_id=$1
		  ORDER BY processed_at DESC`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(rows)

	_, err = repo.ListWithdrawals(context.Background(), 7)
	if err == nil {
		t.Fatalf("expected rows error, got nil")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
