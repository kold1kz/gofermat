package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
)

func TestOrderRepositorySQL_ClaimNewOrders_OK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	rows := sqlmock.NewRows([]string{"number", "user_id", "status"}).
		AddRow("A", int64(1), "PROCESSING").
		AddRow("B", int64(2), "PROCESSING")

	mock.ExpectQuery(regexp.QuoteMeta(`
		WITH picked AS (
			SELECT number
			FROM orders
			WHERE status = 'NEW'
			ORDER BY uploaded_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE orders o
		SET status = 'PROCESSING'
		FROM picked
		WHERE o.number = picked.number
		RETURNING o.number, o.user_id, o.status
		`)).
		WithArgs(10).
		WillReturnRows(rows)

	got, err := repo.ClaimNewOrders(context.Background(), 10)
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 items, got %d", len(got))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ClaimNewOrders_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)
	dbErr := errors.New("query error")

	mock.ExpectQuery(regexp.QuoteMeta(`
		WITH picked AS (
			SELECT number
			FROM orders
			WHERE status = 'NEW'
			ORDER BY uploaded_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE orders o
		SET status = 'PROCESSING'
		FROM picked
		WHERE o.number = picked.number
		RETURNING o.number, o.user_id, o.status
		`)).
		WithArgs(10).
		WillReturnError(dbErr)

	_, err = repo.ClaimNewOrders(context.Background(), 10)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected db err, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ClaimNewOrders_ScanError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	// user_id ожидается int64, дадим строку
	rows := sqlmock.NewRows([]string{"number", "user_id", "status"}).
		AddRow("A", "not-int", "PROCESSING")

	mock.ExpectQuery(regexp.QuoteMeta(`
		WITH picked AS (
			SELECT number
			FROM orders
			WHERE status = 'NEW'
			ORDER BY uploaded_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE orders o
		SET status = 'PROCESSING'
		FROM picked
		WHERE o.number = picked.number
		RETURNING o.number, o.user_id, o.status
		`)).
		WithArgs(10).
		WillReturnRows(rows)

	_, err = repo.ClaimNewOrders(context.Background(), 10)
	if err == nil {
		t.Fatalf("expected scan err, got nil")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ClaimOrders_OK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	rows := sqlmock.NewRows([]string{"number", "user_id", "status"}).
		AddRow("A", int64(1), "PROCESSING")

	timeout := 2 * time.Second

	mock.ExpectQuery(regexp.QuoteMeta(`
		WITH picked AS (
			SELECT number
			FROM orders
			WHERE
				status = 'NEW'
				OR (
					status = 'PROCESSING'
				AND (
				  processing_started_at IS NULL
				  OR processing_started_at < (now() - $2::interval)
				
				))
			ORDER BY uploaded_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE orders o
		SET status = 'PROCESSING',
		    processing_started_at = now()
		FROM picked
		WHERE o.number = picked.number
		RETURNING o.number, o.user_id, o.status
		`)).
		WithArgs(5, timeout.String()).
		WillReturnRows(rows)

	got, err := repo.ClaimOrders(context.Background(), 5, timeout)
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if len(got) != 1 || got[0].Number != "A" {
		t.Fatalf("unexpected result: %+v", got)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ApplyAccrualResultTx_BeginError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	dbErr := errors.New("begin error")
	mock.ExpectBegin().WillReturnError(dbErr)

	err = repo.ApplyAccrualResultTx(context.Background(), "A", "PROCESSED", ptrFloat(10))
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected begin err, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ApplyAccrualResultTx_SelectError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	dbErr := errors.New("select error")

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT user_id, status, accrual FROM orders WHERE number=$1 FOR UPDATE`,
	)).
		WithArgs("A").
		WillReturnError(dbErr)
	mock.ExpectRollback()

	err = repo.ApplyAccrualResultTx(context.Background(), "A", "PROCESSED", ptrFloat(10))
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected select err, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ApplyAccrualResultTx_AlreadyFinalStatus_Commits(t *testing.T) {
	tests := []string{"INVALID", "PROCESSED"}

	for _, st := range tests {
		t.Run(st, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock.New: %v", err)
			}
			defer db.Close()

			repo := NewOrderRepositorySQL(db)

			mock.ExpectBegin()
			mock.ExpectQuery(regexp.QuoteMeta(
				`SELECT user_id, status, accrual FROM orders WHERE number=$1 FOR UPDATE`,
			)).
				WithArgs("A").
				WillReturnRows(sqlmock.NewRows([]string{"user_id", "status", "accrual"}).
					AddRow(int64(7), st, sql.NullFloat64{Valid: false}))

			mock.ExpectCommit()

			err = repo.ApplyAccrualResultTx(context.Background(), "A", "PROCESSED", ptrFloat(10))
			if err != nil {
				t.Fatalf("expected nil err, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("unmet expectations: %v", err)
			}
		})
	}
}

func TestOrderRepositorySQL_ApplyAccrualResultTx_UpdateOrdersError_Rollback(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)
	dbErr := errors.New("update orders error")

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT user_id, status, accrual FROM orders WHERE number=$1 FOR UPDATE`,
	)).
		WithArgs("A").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "status", "accrual"}).
			AddRow(int64(7), "PROCESSING", sql.NullFloat64{Valid: false}))

	mock.ExpectExec(regexp.QuoteMeta(
		`UPDATE orders
	    SET status=$2,
	        accrual=$3,
	        processing_started_at = CASE
	            WHEN $2 IN ('INVALID','PROCESSED') THEN NULL
	            ELSE processing_started_at
	        END
	  WHERE number=$1`,
	)).
		WithArgs("A", "PROCESSED", sql.NullFloat64{Float64: 10, Valid: true}).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	err = repo.ApplyAccrualResultTx(context.Background(), "A", "PROCESSED", ptrFloat(10))
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected err, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ApplyAccrualResultTx_Processed_AddsToUserBalance_OnlyIfWasNull(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT user_id, status, accrual FROM orders WHERE number=$1 FOR UPDATE`,
	)).
		WithArgs("A").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "status", "accrual"}).
			AddRow(int64(7), "PROCESSING", sql.NullFloat64{Valid: false}))

	mock.ExpectExec(regexp.QuoteMeta(
		`UPDATE orders
	    SET status=$2,
	        accrual=$3,
	        processing_started_at = CASE
	            WHEN $2 IN ('INVALID','PROCESSED') THEN NULL
	            ELSE processing_started_at
	        END
	  WHERE number=$1`,
	)).
		WithArgs("A", "PROCESSED", sql.NullFloat64{Float64: 10, Valid: true}).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectExec(regexp.QuoteMeta(
		`UPDATE users SET current_balance = current_balance + $1, updated_at = now() WHERE id = $2`,
	)).
		WithArgs(10.0, int64(7)).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	err = repo.ApplyAccrualResultTx(context.Background(), "A", "PROCESSED", ptrFloat(10))
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ApplyAccrualResultTx_Processed_DoesNotAddBalance_IfAlreadyHadAccrual(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT user_id, status, accrual FROM orders WHERE number=$1 FOR UPDATE`,
	)).
		WithArgs("A").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "status", "accrual"}).
			AddRow(int64(7), "PROCESSING", sql.NullFloat64{Float64: 99, Valid: true}))

	mock.ExpectExec(regexp.QuoteMeta(
		`UPDATE orders
	    SET status=$2,
	        accrual=$3,
	        processing_started_at = CASE
	            WHEN $2 IN ('INVALID','PROCESSED') THEN NULL
	            ELSE processing_started_at
	        END
	  WHERE number=$1`,
	)).
		WithArgs("A", "PROCESSED", sql.NullFloat64{Float64: 10, Valid: true}).
		WillReturnResult(sqlmock.NewResult(1, 1))

	// ВАЖНО: не ожидаем UPDATE users — если он случится, sqlmock упадет.
	mock.ExpectCommit()

	err = repo.ApplyAccrualResultTx(context.Background(), "A", "PROCESSED", ptrFloat(10))
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ApplyAccrualResultTx_CommitError_IsWrapped(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	commitErr := errors.New("commit error")

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT user_id, status, accrual FROM orders WHERE number=$1 FOR UPDATE`,
	)).
		WithArgs("A").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "status", "accrual"}).
			AddRow(int64(7), "PROCESSING", sql.NullFloat64{Valid: false}))

	mock.ExpectExec(regexp.QuoteMeta(
		`UPDATE orders
	    SET status=$2,
	        accrual=$3,
	        processing_started_at = CASE
	            WHEN $2 IN ('INVALID','PROCESSED') THEN NULL
	            ELSE processing_started_at
	        END
	  WHERE number=$1`,
	)).
		WithArgs("A", "INVALID", sql.NullFloat64{Valid: false}).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit().WillReturnError(commitErr)

	err = repo.ApplyAccrualResultTx(context.Background(), "A", "INVALID", nil)
	if err == nil {
		t.Fatalf("expected commit err, got nil")
	}
	if !regexp.MustCompile(`commit failed`).MatchString(err.Error()) {
		t.Fatalf("expected wrapped error, got: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func ptrFloat(v float64) *float64 { return &v }
