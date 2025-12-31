package handler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/middleware"
	"github.com/kold1kz/gofermat/internal/repository"
	"github.com/kold1kz/gofermat/internal/service"
)

type mockOrderService struct {
	submitFn func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error)
	listFn   func(ctx context.Context, userID int64) ([]repository.Order, error)
}

func (m *mockOrderService) SubmitOrder(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
	return m.submitFn(ctx, userID, orderNumber)
}

func (m *mockOrderService) ListOrders(ctx context.Context, userID int64) ([]repository.Order, error) {
	return m.listFn(ctx, userID)
}

func setupOrdersRouter(handler *OrdersHandler, setUser bool, userID any) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	// имитируем поведение JWT middleware
	if setUser {
		r.Use(func(c *gin.Context) {
			c.Set(middleware.ContextUserIDKey, userID)
			c.Next()
		})
	}

	r.POST("/api/user/orders", handler.SubmitOrder)
	r.GET("/api/user/orders", handler.ListOrders)
	return r
}

func TestOrdersHandler_SubmitOrder_Unauthorized_NoUserID(t *testing.T) {
	h := NewOrdersHandler(&mockOrderService{
		submitFn: func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
			t.Fatalf("SubmitOrder should not be called")
			return 0, nil
		},
		listFn: func(ctx context.Context, userID int64) ([]repository.Order, error) {
			return nil, nil
		},
	})
	r := setupOrdersRouter(h, false, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/user/orders", strings.NewReader("79927398713"))
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestOrdersHandler_SubmitOrder_Unauthorized_BadUserIDType(t *testing.T) {
	h := NewOrdersHandler(&mockOrderService{
		submitFn: func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
			t.Fatalf("SubmitOrder should not be called")
			return 0, nil
		},
		listFn: func(ctx context.Context, userID int64) ([]repository.Order, error) {
			return nil, nil
		},
	})
	r := setupOrdersRouter(h, true, "not-int64")

	req := httptest.NewRequest(http.MethodPost, "/api/user/orders", strings.NewReader("79927398713"))
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestOrdersHandler_SubmitOrder_BadRequest_EmptyBody(t *testing.T) {
	h := NewOrdersHandler(&mockOrderService{
		submitFn: func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
			t.Fatalf("SubmitOrder should not be called")
			return 0, nil
		},
		listFn: func(ctx context.Context, userID int64) ([]repository.Order, error) {
			return nil, nil
		},
	})
	r := setupOrdersRouter(h, true, int64(1))

	req := httptest.NewRequest(http.MethodPost, "/api/user/orders", strings.NewReader("   \n"))
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected %d got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestOrdersHandler_SubmitOrder_InvalidOrder_Returns422(t *testing.T) {
	h := NewOrdersHandler(&mockOrderService{
		submitFn: func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
			return 0, service.ErrInvalidOrderNumber
		},
		listFn: func(ctx context.Context, userID int64) ([]repository.Order, error) {
			return nil, nil
		},
	})
	r := setupOrdersRouter(h, true, int64(1))

	req := httptest.NewRequest(http.MethodPost, "/api/user/orders", strings.NewReader("123"))
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected %d got %d", http.StatusUnprocessableEntity, rec.Code)
	}
}

func TestOrdersHandler_SubmitOrder_AcceptedNew_Returns202(t *testing.T) {
	h := NewOrdersHandler(&mockOrderService{
		submitFn: func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
			if userID != 1 || orderNumber != "79927398713" {
				t.Fatalf("unexpected args: userID=%d order=%q", userID, orderNumber)
			}
			return service.SubmitOrderResultAcceptedNew, nil
		},
		listFn: func(ctx context.Context, userID int64) ([]repository.Order, error) {
			return nil, nil
		},
	})
	r := setupOrdersRouter(h, true, int64(1))

	req := httptest.NewRequest(http.MethodPost, "/api/user/orders", strings.NewReader("79927398713"))
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected %d got %d", http.StatusAccepted, rec.Code)
	}
}

func TestOrdersHandler_SubmitOrder_AlreadySubmitted_Returns200(t *testing.T) {
	h := NewOrdersHandler(&mockOrderService{
		submitFn: func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
			return service.SubmitOrderResultAlreadySubmittedBySameUser, nil
		},
		listFn: func(ctx context.Context, userID int64) ([]repository.Order, error) {
			return nil, nil
		},
	})
	r := setupOrdersRouter(h, true, int64(1))

	req := httptest.NewRequest(http.MethodPost, "/api/user/orders", strings.NewReader("79927398713"))
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d got %d", http.StatusOK, rec.Code)
	}
}

func TestOrdersHandler_SubmitOrder_SubmittedByAnotherUser_Returns409(t *testing.T) {
	h := NewOrdersHandler(&mockOrderService{
		submitFn: func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
			return service.SubmitOrderResultSubmittedByAnotherUser, nil
		},
		listFn: func(ctx context.Context, userID int64) ([]repository.Order, error) {
			return nil, nil
		},
	})
	r := setupOrdersRouter(h, true, int64(1))

	req := httptest.NewRequest(http.MethodPost, "/api/user/orders", strings.NewReader("79927398713"))
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected %d got %d", http.StatusConflict, rec.Code)
	}
}

func TestOrdersHandler_ListOrders_NoContent_204(t *testing.T) {
	h := NewOrdersHandler(&mockOrderService{
		submitFn: func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
			return 0, nil
		},
		listFn: func(ctx context.Context, userID int64) ([]repository.Order, error) {
			return []repository.Order{}, nil
		},
	})
	r := setupOrdersRouter(h, true, int64(1))

	req := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected %d got %d", http.StatusNoContent, rec.Code)
	}
}

func TestOrdersHandler_ListOrders_OK_200_WithRFC3339AndAccrualOptional(t *testing.T) {
	now := time.Date(2025, 12, 31, 12, 0, 0, 0, time.UTC)

	withAccrual := repository.Order{
		Number: "1",
		Status: "PROCESSED",
		Accrual: sql.NullFloat64{
			Float64: 10,
			Valid:   true,
		},
		UploadedAt: now,
	}
	withoutAccrual := repository.Order{
		Number: "2",
		Status: "PROCESSING",
		Accrual: sql.NullFloat64{
			Valid: false,
		},
		UploadedAt: now.Add(-time.Minute),
	}

	h := NewOrdersHandler(&mockOrderService{
		submitFn: func(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error) {
			return 0, nil
		},
		listFn: func(ctx context.Context, userID int64) ([]repository.Order, error) {
			return []repository.Order{withAccrual, withoutAccrual}, nil
		},
	})
	r := setupOrdersRouter(h, true, int64(1))

	req := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d got %d", http.StatusOK, rec.Code)
	}

	var resp []map[string]any
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if len(resp) != 2 {
		t.Fatalf("expected 2 items, got %d", len(resp))
	}

	// первый должен иметь accrual
	if _, ok := resp[0]["accrual"]; !ok {
		t.Fatalf("expected accrual field for first item")
	}
	// второй не должен иметь accrual (omitempty)
	if _, ok := resp[1]["accrual"]; ok {
		t.Fatalf("did not expect accrual field for second item")
	}
	if resp[0]["uploaded_at"] != now.Format(time.RFC3339) {
		t.Fatalf("expected uploaded_at=%q, got %v", now.Format(time.RFC3339), resp[0]["uploaded_at"])
	}
}
