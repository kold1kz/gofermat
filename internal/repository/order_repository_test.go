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

func TestOrderRepositorySQL_TryCreateOrder_CreatedOK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	mock.ExpectQuery(regexp.QuoteMeta(
		`INSERT INTO orders (number, user_id, status) VALUES ($1, $2, $3)
		 ON CONFLICT (number) DO NOTHING
		 RETURNING 1`,
	)).
		WithArgs("123", int64(7), "NEW").
		WillReturnRows(sqlmock.NewRows([]string{"1"}).AddRow(1))

	created, alreadyOwned, err := repo.TryCreateOrder(context.Background(), 7, "123", "NEW")
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if !created || alreadyOwned {
		t.Fatalf("expected created=true, alreadyOwned=false; got created=%v alreadyOwned=%v", created, alreadyOwned)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_TryCreateOrder_InsertDBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	dbErr := errors.New("db error")

	mock.ExpectQuery(regexp.QuoteMeta(
		`INSERT INTO orders (number, user_id, status) VALUES ($1, $2, $3)
		 ON CONFLICT (number) DO NOTHING
		 RETURNING 1`,
	)).
		WithArgs("123", int64(7), "NEW").
		WillReturnError(dbErr)

	_, _, err = repo.TryCreateOrder(context.Background(), 7, "123", "NEW")
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected db error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_TryCreateOrder_AlreadyOwned(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	// Insert "DO NOTHING" + RETURNING 1 -> Scan получает sql.ErrNoRows
	mock.ExpectQuery(regexp.QuoteMeta(
		`INSERT INTO orders (number, user_id, status) VALUES ($1, $2, $3)
		 ON CONFLICT (number) DO NOTHING
		 RETURNING 1`,
	)).
		WithArgs("123", int64(7), "NEW").
		WillReturnError(sql.ErrNoRows)

	// Потом SELECT user_id
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT user_id FROM orders WHERE number=$1`,
	)).
		WithArgs("123").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(int64(7)))

	created, alreadyOwned, err := repo.TryCreateOrder(context.Background(), 7, "123", "NEW")
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if created || !alreadyOwned {
		t.Fatalf("expected created=false, alreadyOwned=true; got created=%v alreadyOwned=%v", created, alreadyOwned)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_TryCreateOrder_ExistsForAnotherUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	mock.ExpectQuery(regexp.QuoteMeta(
		`INSERT INTO orders (number, user_id, status) VALUES ($1, $2, $3)
		 ON CONFLICT (number) DO NOTHING
		 RETURNING 1`,
	)).
		WithArgs("123", int64(7), "NEW").
		WillReturnError(sql.ErrNoRows)

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT user_id FROM orders WHERE number=$1`,
	)).
		WithArgs("123").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(int64(999)))

	created, alreadyOwned, err := repo.TryCreateOrder(context.Background(), 7, "123", "NEW")
	if !errors.Is(err, ErrOrderExistsForAnotherUser) {
		t.Fatalf("expected ErrOrderExistsForAnotherUser, got %v", err)
	}
	if created || alreadyOwned {
		t.Fatalf("expected created=false, alreadyOwned=false; got created=%v alreadyOwned=%v", created, alreadyOwned)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_TryCreateOrder_SelectErrorAfterConflict(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	mock.ExpectQuery(regexp.QuoteMeta(
		`INSERT INTO orders (number, user_id, status) VALUES ($1, $2, $3)
		 ON CONFLICT (number) DO NOTHING
		 RETURNING 1`,
	)).
		WithArgs("123", int64(7), "NEW").
		WillReturnError(sql.ErrNoRows)

	dbErr := errors.New("select error")
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT user_id FROM orders WHERE number=$1`,
	)).
		WithArgs("123").
		WillReturnError(dbErr)

	_, _, err = repo.TryCreateOrder(context.Background(), 7, "123", "NEW")
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected select error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ListOrdersByUser_OK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	t1 := time.Date(2025, 12, 29, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2025, 12, 29, 9, 0, 0, 0, time.UTC)

	rows := sqlmock.NewRows([]string{"number", "status", "accrual", "uploaded_at"}).
		AddRow("A", "NEW", sql.NullFloat64{Valid: false}, t1).
		AddRow("B", "PROCESSED", sql.NullFloat64{Valid: true, Float64: 10.5}, t2)

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT number, status, accrual, uploaded_at
		   FROM orders
		  WHERE user_id=$1
		  ORDER BY uploaded_at DESC`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(rows)

	got, err := repo.ListOrdersByUser(context.Background(), 7)
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(got))
	}

	if got[0].Number != "A" || got[0].Status != "NEW" || got[0].Accrual.Valid || !got[0].UploadedAt.Equal(t1) {
		t.Fatalf("unexpected order[0]: %+v", got[0])
	}
	if got[1].Number != "B" || got[1].Status != "PROCESSED" || !got[1].Accrual.Valid || got[1].Accrual.Float64 != 10.5 || !got[1].UploadedAt.Equal(t2) {
		t.Fatalf("unexpected order[1]: %+v", got[1])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ListOrdersByUser_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	dbErr := errors.New("query error")

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT number, status, accrual, uploaded_at
		   FROM orders
		  WHERE user_id=$1
		  ORDER BY uploaded_at DESC`,
	)).
		WithArgs(int64(7)).
		WillReturnError(dbErr)

	_, err = repo.ListOrdersByUser(context.Background(), 7)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected query error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ListOrdersByUser_ScanError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	// uploaded_at должен сканиться в time.Time, подсовываем строку -> scan error
	rows := sqlmock.NewRows([]string{"number", "status", "accrual", "uploaded_at"}).
		AddRow("A", "NEW", sql.NullFloat64{Valid: false}, "not-a-time")

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT number, status, accrual, uploaded_at
		   FROM orders
		  WHERE user_id=$1
		  ORDER BY uploaded_at DESC`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(rows)

	_, err = repo.ListOrdersByUser(context.Background(), 7)
	if err == nil {
		t.Fatalf("expected scan error, got nil")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestOrderRepositorySQL_ListOrdersByUser_RowsErr(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	repo := NewOrderRepositorySQL(db)

	rows := sqlmock.NewRows([]string{"number", "status", "accrual", "uploaded_at"}).
		AddRow("A", "NEW", sql.NullFloat64{Valid: false}, time.Now()).
		RowError(0, errors.New("row error"))

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT number, status, accrual, uploaded_at
		   FROM orders
		  WHERE user_id=$1
		  ORDER BY uploaded_at DESC`,
	)).
		WithArgs(int64(7)).
		WillReturnRows(rows)

	_, err = repo.ListOrdersByUser(context.Background(), 7)
	if err == nil {
		t.Fatalf("expected rows error, got nil")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
