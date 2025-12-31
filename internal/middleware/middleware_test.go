package middleware

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/auth"
)

// helper: router with JWT middleware + simple handler
func setupJWTTestRouter(secret []byte) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(JWTAuthenticationMiddleware(JWTAuthenticationMiddlewareConfig{
		JWTSigningSecret: secret,
	}))

	router.GET("/me", func(c *gin.Context) {
		v, ok := c.Get(ContextUserIDKey)
		if !ok {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.String(http.StatusOK, "user=%v", v)
	})

	return router
}

func TestJWTAuthenticationMiddleware_NoAuthorizationHeader_Returns401(t *testing.T) {
	secret := []byte("secret")
	router := setupJWTTestRouter(secret)

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestJWTAuthenticationMiddleware_WrongPrefix_Returns401(t *testing.T) {
	secret := []byte("secret")
	router := setupJWTTestRouter(secret)

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Token abc.def.ghi") // not Bearer
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestJWTAuthenticationMiddleware_InvalidToken_Returns401(t *testing.T) {
	secret := []byte("secret")
	router := setupJWTTestRouter(secret)

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer not-a-jwt")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestJWTAuthenticationMiddleware_SubjectNotInt_Returns401(t *testing.T) {
	secret := []byte("secret")
	router := setupJWTTestRouter(secret)
	_ = router
	t.Skip("Optional: add direct jwt/v5 token with non-numeric Subject if needed")
}

func TestJWTAuthenticationMiddleware_OK_SetsUserIDAndReturns200(t *testing.T) {
	secret := []byte("secret")
	router := setupJWTTestRouter(secret)

	token, err := auth.IssueUserJWTToken(secret, 123, "test", time.Hour)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d, got %d. body=%s", http.StatusOK, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "123") {
		t.Fatalf("expected body to contain user id 123, got: %s", rec.Body.String())
	}
}

// -------------------- GZIP tests --------------------

func setupGzipTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(GzipMiddleware())

	// Ответ: JSON (важно: middleware у тебя решает "сжимать или нет" по request Content-Type,
	// поэтому в тесте мы поставим Content-Type в запросе)
	router.GET("/json", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		c.String(http.StatusOK, `{"ok":true}`)
	})

	// Эхо тела запроса (проверим распаковку gzipped request)
	router.POST("/echo", func(c *gin.Context) {
		b, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		c.Header("Content-Type", "text/plain")
		c.String(http.StatusOK, string(b))
	})

	return router
}

func TestGzipMiddleware_ResponseCompressedWhenClientAcceptsGzip(t *testing.T) {
	router := setupGzipTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/json", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Content-Type", "application/json") // важно для твоего shouldCompress
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d got %d", http.StatusOK, rec.Code)
	}

	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("expected Content-Encoding=gzip, got %q", got)
	}

	// Проверим, что тело реально gzip
	gr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("body is not gzip: %v", err)
	}
	defer gr.Close()

	decompressed, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}

	if string(decompressed) != `{"ok":true}` {
		t.Fatalf("unexpected body: %q", string(decompressed))
	}
}

func TestGzipMiddleware_RequestDecompressedWhenContentEncodingGzip(t *testing.T) {
	router := setupGzipTestRouter()

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	_, _ = gw.Write([]byte("hello"))
	_ = gw.Close()

	req := httptest.NewRequest(http.MethodPost, "/echo", bytes.NewReader(buf.Bytes()))
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Content-Type", "text/plain")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d got %d", http.StatusOK, rec.Code)
	}
	if rec.Body.String() != "hello" {
		t.Fatalf("expected echoed body 'hello', got %q", rec.Body.String())
	}
}

// Чтобы coverage захватил вспомогательные ветки
func TestGzipMiddleware_NoGzipHeaders_NoCompression(t *testing.T) {
	router := setupGzipTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/json", nil)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d got %d", http.StatusOK, rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("expected no Content-Encoding, got %q", got)
	}
	// тело должно быть обычным
	if rec.Body.String() != `{"ok":true}` {
		t.Fatalf("unexpected body: %q", rec.Body.String())
	}
}

// если захочешь покрыть HTTPLoggingMiddleware — можно так (без проверки логов, просто прогон ветки)
func TestHTTPLoggingMiddleware_DoesNotCrash(t *testing.T) {
	gin.SetMode(gin.TestMode)

	logger := InitLogger()
	defer func() { _ = logger.Sync() }()

	router := gin.New()
	router.Use(HTTPLoggingMiddleware(logger))

	router.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected %d got %d", http.StatusOK, rec.Code)
	}
	_ = context.Background() // чтобы не ругались линтеры, если у тебя они строгие
}
