package accrual

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// ⚠️ Если у тебя другой return-type у GetOrderInfo — поправь типы в тесте под свой код.

func TestClient_GetOrderInfo_200_OK(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// обычно клиент ходит на /api/orders/{number}
		if r.Method != http.MethodGet {
			t.Fatalf("expected GET, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"123","status":"PROCESSED","accrual":500}`))
	}))
	defer ts.Close()

	client := NewClient(ts.URL, 2*time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	info, err := client.GetOrderInfo(ctx, "123")
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}

	// Тут подстрой под свой тип (если у тебя поля называются иначе)
	if info.Order != "123" {
		t.Fatalf("expected order=123, got %q", info.Order)
	}
	if info.Status != "PROCESSED" {
		t.Fatalf("expected status=PROCESSED, got %q", info.Status)
	}
	if info.Accrual == nil || *info.Accrual != 500 {
		t.Fatalf("expected accrual=500, got %#v", info.Accrual)
	}
}

func TestClient_GetOrderInfo_204_NotRegistered(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent) // 204
	}))
	defer ts.Close()

	client := NewClient(ts.URL, 2*time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	info, err := client.GetOrderInfo(ctx, "999")
	if err != nil {
		t.Fatalf("expected nil error on 204, got %v", err)
	}
	if info != nil {
		t.Fatalf("expected nil info on 204, got %#v", info)
	}
}

func TestClient_GetOrderInfo_429_TooManyRequests(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("No more than N requests per minute allowed"))
	}))
	defer ts.Close()

	client := NewClient(ts.URL, 2*time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	_, err := client.GetOrderInfo(ctx, "123")
	if err == nil {
		t.Fatalf("expected error on 429, got nil")
	}

	// Если у тебя есть поле RetryAfterSeconds — проверь его тут.
}
