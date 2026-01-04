package worker

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/kold1kz/gofermat/internal/accrual"
	"github.com/kold1kz/gofermat/internal/repository"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

func TestNewAccrualWorker_Defaults(t *testing.T) {
	logger := zaptest.NewLogger(t).Sugar()

	db, _, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	orderRepo := repository.NewOrderRepositorySQL(db)

	worker := NewAccrualWorker(
		logger,
		orderRepo,
		nil,
		0,
		0,
		0,
		0,
	)

	if worker.maxConcurrent != 1 {
		t.Fatalf("expected maxConcurrent=1, got %d", worker.maxConcurrent)
	}
	if worker.batchSize != 1 {
		t.Fatalf("expected batchSize=1, got %d", worker.batchSize)
	}
	if worker.processingTTL != 2*time.Minute {
		t.Fatalf("expected processingTTL=2m, got %s", worker.processingTTL)
	}
}

func TestRun_StopsOnContextCancel(t *testing.T) {
	logger := zaptest.NewLogger(t).Sugar()

	db, _, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	orderRepo := repository.NewOrderRepositorySQL(db)

	worker := NewAccrualWorker(
		logger,
		orderRepo,
		nil,
		5*time.Second,
		1,
		1,
		2*time.Minute,
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	go func() {
		worker.Run(ctx)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("Run did not stop after context cancel")
	}
}

func TestTick_Paused_SkipsDB(t *testing.T) {
	logger := zaptest.NewLogger(t).Sugar()

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	orderRepo := repository.NewOrderRepositorySQL(db)

	worker := NewAccrualWorker(
		logger,
		orderRepo,
		nil,
		100*time.Millisecond,
		1,
		1,
		2*time.Minute,
	)

	worker.setPause(200 * time.Millisecond)
	worker.tick(context.Background())

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected db calls: %v", err)
	}
}

func TestTick_ClaimOrdersError_Returns(t *testing.T) {
	logger := zaptest.NewLogger(t).Sugar()

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	orderRepo := repository.NewOrderRepositorySQL(db)

	worker := NewAccrualWorker(
		logger,
		orderRepo,
		nil,
		100*time.Millisecond,
		5,
		2,
		2*time.Minute,
	)

	mock.ExpectQuery(`WITH picked AS`).
		WithArgs(5, (2 * time.Minute).String()).
		WillReturnError(sql.ErrConnDone)

	worker.tick(context.Background())

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestTick_NoOrders_Returns(t *testing.T) {
	logger := zaptest.NewLogger(t).Sugar()

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	orderRepo := repository.NewOrderRepositorySQL(db)

	worker := NewAccrualWorker(
		logger,
		orderRepo,
		nil,
		100*time.Millisecond,
		5,
		2,
		2*time.Minute,
	)

	rows := sqlmock.NewRows([]string{"number", "user_id", "status"})
	mock.ExpectQuery(`WITH picked AS`).
		WithArgs(5, (2 * time.Minute).String()).
		WillReturnRows(rows)

	worker.tick(context.Background())

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestProcessOne_TooManyRequests_SetsPause(t *testing.T) {
	logger := zaptest.NewLogger(t).Sugar()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	accrualClient := accrual.NewClient(server.URL, 1*time.Second)

	db, _, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	orderRepo := repository.NewOrderRepositorySQL(db)

	worker := NewAccrualWorker(
		logger,
		orderRepo,
		accrualClient,
		100*time.Millisecond,
		1,
		1,
		2*time.Minute,
	)

	worker.processOne(context.Background(), "12345678903")

	if !worker.isPaused() {
		t.Fatalf("expected worker to be paused after 429")
	}
}

func TestProcessOne_InfoNil_NoApply(t *testing.T) {
	logger := zaptest.NewLogger(t).Sugar()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	accrualClient := accrual.NewClient(server.URL, 1*time.Second)

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	orderRepo := repository.NewOrderRepositorySQL(db)

	worker := NewAccrualWorker(
		logger,
		orderRepo,
		accrualClient,
		100*time.Millisecond,
		1,
		1,
		2*time.Minute,
	)

	worker.processOne(context.Background(), "12345678903")

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected db calls: %v", err)
	}
}

func TestTick_OneOrder_ProcessesAndApplies(t *testing.T) {
	logger := zaptest.NewLogger(t).Sugar()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"12345678903","status":"PROCESSED","accrual":10.5}`))
	}))
	defer server.Close()

	accrualClient := accrual.NewClient(server.URL, 1*time.Second)

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	orderRepo := repository.NewOrderRepositorySQL(db)

	worker := NewAccrualWorker(
		logger,
		orderRepo,
		accrualClient,
		100*time.Millisecond,
		1,
		1,
		2*time.Minute,
	)

	// 1) ClaimOrders returns 1 order
	claimRows := sqlmock.NewRows([]string{"number", "user_id", "status"}).
		AddRow("12345678903", int64(1), "PROCESSING")

	mock.ExpectQuery(`WITH picked AS`).
		WithArgs(1, (2 * time.Minute).String()).
		WillReturnRows(claimRows)

	// 2) ApplyAccrualResultTx transaction
	mock.ExpectBegin()

	mock.ExpectQuery(`SELECT user_id, status, accrual FROM orders WHERE number=\$1 FOR UPDATE`).
		WithArgs("12345678903").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "status", "accrual"}).
			AddRow(int64(1), "PROCESSING", sql.NullFloat64{Valid: false}),
		)

	mock.ExpectExec(`UPDATE orders`).
		WithArgs("12345678903", "PROCESSED", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE users SET current_balance = current_balance \+ \$1`).
		WithArgs(10.5, int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	worker.tick(context.Background())

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestNewAccrualWorker_AcceptsZapLogger(t *testing.T) {
	l, _ := zap.NewProduction()
	defer l.Sync()

	db, _, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	orderRepo := repository.NewOrderRepositorySQL(db)

	_ = NewAccrualWorker(
		l.Sugar(),
		orderRepo,
		nil,
		100*time.Millisecond,
		1,
		1,
		2*time.Minute,
	)
}
