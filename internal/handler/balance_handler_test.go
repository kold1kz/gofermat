package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/middleware"
	"github.com/kold1kz/gofermat/internal/repository"
)

type mockBalanceService struct {
	getBalanceFn      func(ctx context.Context, userID int64) (repository.Balance, error)
	withdrawFn        func(ctx context.Context, userID int64, orderNumber string, amount float64) error
	listWithdrawalsFn func(ctx context.Context, userID int64) ([]repository.Withdrawal, error)
}

func (m *mockBalanceService) GetBalance(ctx context.Context, userID int64) (repository.Balance, error) {
	return m.getBalanceFn(ctx, userID)
}

func (m *mockBalanceService) Withdraw(ctx context.Context, userID int64, orderNumber string, amount float64) error {
	return m.withdrawFn(ctx, userID, orderNumber, amount)
}

func (m *mockBalanceService) ListWithdrawals(ctx context.Context, userID int64) ([]repository.Withdrawal, error) {
	return m.listWithdrawalsFn(ctx, userID)
}

func setupBalanceRouter(handler *BalanceHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	// middleware-замена: просто кладём userID в context, как будто JWT уже прошёл
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserIDKey, int64(42))
		c.Next()
	})

	r.GET("/api/user/balance", handler.GetBalance)
	r.POST("/api/user/balance/withdraw", handler.Withdraw)
	r.GET("/api/user/withdrawals", handler.ListWithdrawals)

	return r
}

func TestBalanceHandler_GetBalance_OK(t *testing.T) {
	h := NewBalanceHandler(&mockBalanceService{
		getBalanceFn: func(ctx context.Context, userID int64) (repository.Balance, error) {
			if userID != 42 {
				t.Fatalf("unexpected userID: %d", userID)
			}
			return repository.Balance{Current: 10.5, Withdrawn: 2}, nil
		},
		withdrawFn: func(ctx context.Context, userID int64, order string, amount float64) error {
			t.Fatalf("Withdraw should not be called")
			return nil
		},
		listWithdrawalsFn: func(ctx context.Context, userID int64) ([]repository.Withdrawal, error) {
			t.Fatalf("ListWithdrawals should not be called")
			return nil, nil
		},
	})

	r := setupBalanceRouter(h)
	req := httptest.NewRequest(http.MethodGet, "/api/user/balance", nil)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d", http.StatusOK, rec.Code)
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}

	if resp["current"] != 10.5 {
		t.Fatalf("expected current=10.5, got %v", resp["current"])
	}
	// withdrawn приходит как float64 из json
	if resp["withdrawn"] != float64(2) {
		t.Fatalf("expected withdrawn=2, got %v", resp["withdrawn"])
	}
}

func TestBalanceHandler_Withdraw_InvalidJSON_Returns422(t *testing.T) {
	h := NewBalanceHandler(&mockBalanceService{
		getBalanceFn: func(ctx context.Context, userID int64) (repository.Balance, error) {
			return repository.Balance{}, nil
		},
		withdrawFn: func(ctx context.Context, userID int64, order string, amount float64) error {
			t.Fatalf("Withdraw should not be called on invalid request")
			return nil
		},
		listWithdrawalsFn: func(ctx context.Context, userID int64) ([]repository.Withdrawal, error) {
			return nil, nil
		},
	})

	r := setupBalanceRouter(h)

	req := httptest.NewRequest(http.MethodPost, "/api/user/balance/withdraw", strings.NewReader("not-json"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected %d, got %d", http.StatusUnprocessableEntity, rec.Code)
	}
}

func TestBalanceHandler_Withdraw_InsufficientFunds_Returns402(t *testing.T) {
	h := NewBalanceHandler(&mockBalanceService{
		getBalanceFn: func(ctx context.Context, userID int64) (repository.Balance, error) {
			return repository.Balance{}, nil
		},
		withdrawFn: func(ctx context.Context, userID int64, order string, amount float64) error {
			return repository.ErrInsufficientFunds
		},
		listWithdrawalsFn: func(ctx context.Context, userID int64) ([]repository.Withdrawal, error) {
			return nil, nil
		},
	})

	r := setupBalanceRouter(h)

	body := `{"order":"79927398713","sum":100}`
	req := httptest.NewRequest(http.MethodPost, "/api/user/balance/withdraw", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("expected %d, got %d", http.StatusPaymentRequired, rec.Code)
	}
}

func TestBalanceHandler_Withdraw_OK_Returns200(t *testing.T) {
	h := NewBalanceHandler(&mockBalanceService{
		getBalanceFn: func(ctx context.Context, userID int64) (repository.Balance, error) {
			return repository.Balance{}, nil
		},
		withdrawFn: func(ctx context.Context, userID int64, order string, amount float64) error {
			if userID != 42 || order != "79927398713" || amount != 50 {
				t.Fatalf("unexpected args: userID=%d order=%q amount=%v", userID, order, amount)
			}
			return nil
		},
		listWithdrawalsFn: func(ctx context.Context, userID int64) ([]repository.Withdrawal, error) {
			return nil, nil
		},
	})

	r := setupBalanceRouter(h)

	body := `{"order":"79927398713","sum":50}`
	req := httptest.NewRequest(http.MethodPost, "/api/user/balance/withdraw", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestBalanceHandler_ListWithdrawals_Empty_Returns204(t *testing.T) {
	h := NewBalanceHandler(&mockBalanceService{
		getBalanceFn: func(ctx context.Context, userID int64) (repository.Balance, error) {
			return repository.Balance{}, nil
		},
		withdrawFn: func(ctx context.Context, userID int64, order string, amount float64) error {
			return nil
		},
		listWithdrawalsFn: func(ctx context.Context, userID int64) ([]repository.Withdrawal, error) {
			return []repository.Withdrawal{}, nil
		},
	})

	r := setupBalanceRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/user/withdrawals", nil)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected %d, got %d", http.StatusNoContent, rec.Code)
	}
}

func TestBalanceHandler_ListWithdrawals_OK_Returns200AndRFC3339(t *testing.T) {
	now := time.Date(2025, 12, 31, 10, 0, 0, 0, time.UTC)

	h := NewBalanceHandler(&mockBalanceService{
		getBalanceFn: func(ctx context.Context, userID int64) (repository.Balance, error) {
			return repository.Balance{}, nil
		},
		withdrawFn: func(ctx context.Context, userID int64, order string, amount float64) error {
			return nil
		},
		listWithdrawalsFn: func(ctx context.Context, userID int64) ([]repository.Withdrawal, error) {
			return []repository.Withdrawal{
				{Order: "1", Sum: 10, ProcessedAt: now},
			}, nil
		},
	})

	r := setupBalanceRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/user/withdrawals", nil)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d", http.StatusOK, rec.Code)
	}

	var arr []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &arr); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if len(arr) != 1 {
		t.Fatalf("expected 1 item, got %d", len(arr))
	}
	if arr[0]["processed_at"] != now.Format(time.RFC3339) {
		t.Fatalf("expected processed_at=%q got %v", now.Format(time.RFC3339), arr[0]["processed_at"])
	}
}
