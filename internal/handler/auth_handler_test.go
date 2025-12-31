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
	"github.com/kold1kz/gofermat/internal/repository"
)

type mockUserService struct {
	registerFn     func(ctx context.Context, login string, password string) (int64, error)
	authenticateFn func(ctx context.Context, login string, password string) (repository.User, bool, error)
}

func (m *mockUserService) Register(ctx context.Context, login string, password string) (int64, error) {
	return m.registerFn(ctx, login, password)
}

func (m *mockUserService) Authenticate(ctx context.Context, login string, password string) (repository.User, bool, error) {
	return m.authenticateFn(ctx, login, password)
}

func setupGin() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	return router
}

func TestAuthHandler_Register_BadRequest(t *testing.T) {
	router := setupGin()

	h := NewAuthHandler(&mockUserService{
		registerFn: func(ctx context.Context, login, password string) (int64, error) {
			t.Fatalf("Register should not be called on bad request")
			return 0, nil
		},
	}, []byte("secret"), time.Hour)

	router.POST("/api/user/register", h.Register)

	// пустое тело
	req := httptest.NewRequest(http.MethodPost, "/api/user/register", bytes.NewReader(nil))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestAuthHandler_Register_Conflict(t *testing.T) {
	router := setupGin()

	h := NewAuthHandler(&mockUserService{
		registerFn: func(ctx context.Context, login, password string) (int64, error) {
			return 0, repository.ErrLoginTaken
		},
	}, []byte("secret"), time.Hour)

	router.POST("/api/user/register", h.Register)

	body := `{"login":"test","password":"123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected %d, got %d", http.StatusConflict, rec.Code)
	}
}

func TestAuthHandler_Register_OK_ReturnsBearerToken(t *testing.T) {
	router := setupGin()

	h := NewAuthHandler(&mockUserService{
		registerFn: func(ctx context.Context, login, password string) (int64, error) {
			if login != "test" || password != "123" {
				t.Fatalf("unexpected args: login=%q password=%q", login, password)
			}
			return 1, nil
		},
	}, []byte("secret"), time.Hour)

	router.POST("/api/user/register", h.Register)

	body := `{"login":"test","password":"123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d", http.StatusOK, rec.Code)
	}

	authHeader := rec.Header().Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("expected Authorization header with Bearer token, got %q", authHeader)
	}
}

func TestAuthHandler_Login_BadRequest(t *testing.T) {
	router := setupGin()

	h := NewAuthHandler(&mockUserService{
		authenticateFn: func(ctx context.Context, login, password string) (repository.User, bool, error) {
			t.Fatalf("Authenticate should not be called on bad request")
			return repository.User{}, false, nil
		},
	}, []byte("secret"), time.Hour)

	router.POST("/api/user/login", h.Login)

	req := httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestAuthHandler_Login_Unauthorized(t *testing.T) {
	router := setupGin()

	h := NewAuthHandler(&mockUserService{
		authenticateFn: func(ctx context.Context, login, password string) (repository.User, bool, error) {
			return repository.User{}, false, nil
		},
	}, []byte("secret"), time.Hour)

	router.POST("/api/user/login", h.Login)

	body := `{"login":"test","password":"wrong"}`
	req := httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestAuthHandler_Login_OK_ReturnsBearerToken(t *testing.T) {
	router := setupGin()

	h := NewAuthHandler(&mockUserService{
		authenticateFn: func(ctx context.Context, login, password string) (repository.User, bool, error) {
			return repository.User{ID: 1, Login: login}, true, nil
		},
	}, []byte("secret"), time.Hour)

	router.POST("/api/user/login", h.Login)

	reqBody := authenticationRequest{Login: "test", Password: "123"}
	b, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/api/user/login", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d", http.StatusOK, rec.Code)
	}

	authHeader := rec.Header().Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("expected Authorization header with Bearer token, got %q", authHeader)
	}
}
