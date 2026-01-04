// Package middleware содержит HTTP-мидлвари для сервиса «Гофермарт»:
// логирование запросов, поддержку gzip-сжатия и JWT-аутентификацию.
package middleware

import (
	"compress/gzip"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/auth"
	"go.uber.org/zap"
)

// ContextUserIDKey — ключ, под которым в gin.Context хранится идентификатор пользователя,
// извлечённый из JWT-токена после успешной аутентификации.
const ContextUserIDKey = "userID"

// HTTPLoggingMiddleware возвращает gin-мидлварь для структурированного логирования HTTP-запросов.
//
// Мидлварь:
//   - фиксирует время начала обработки;
//   - пропускает запрос дальше по цепочке обработчиков (ginContext.Next());
//   - после завершения записывает в лог метод, путь, query-параметры, статус ответа,
//     размер ответа и длительность обработки.
//
// Логирование происходит ПОСЛЕ выполнения хендлера, поэтому статус и размер ответа
// будут уже финальными.
func HTTPLoggingMiddleware(logger *zap.SugaredLogger) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		requestStartTime := time.Now()

		ginContext.Next()

		requestDuration := time.Since(requestStartTime)

		logger.Infow("http_request",
			zap.String("method", ginContext.Request.Method),
			zap.String("path", ginContext.Request.URL.Path),
			zap.String("query", ginContext.Request.URL.RawQuery),
			zap.Int("status", ginContext.Writer.Status()),
			zap.Int("response_size_bytes", ginContext.Writer.Size()),
			zap.Duration("duration", requestDuration),
		)
	}
}

// InitLogger инициализирует zap-логгер для приложения.
//
// Используется Production-конфигурация. Если создание логгера не удалось,
// возвращается "пустой" логгер (zap.NewNop), чтобы приложение могло продолжить работу.
func InitLogger() *zap.SugaredLogger {
	logger, err := zap.NewProduction()
	if err != nil {
		log.Printf("Failed to initialize zap logger: %v", err)
		return zap.NewNop().Sugar()
	}

	// Повышаем минимальный уровень логов до INFO.
	logger = logger.WithOptions(zap.IncreaseLevel(zap.InfoLevel))
	return logger.Sugar()
}

// gzipResponseWriter — обёртка над gin.ResponseWriter, которая сжимает тело ответа gzip’ом.
//
// Важно: чтобы корректно завершить gzip-поток, Close() должен быть вызван обязательно
// (обычно через defer).
type gzipResponseWriter struct {
	gin.ResponseWriter
	gzipWriter *gzip.Writer
}

// GzipResponseWriter создаёт gzipResponseWriter для заданного ResponseWriter.
//
// Возвращаемая обёртка пишет в gzip.Writer, который, в свою очередь, пишет в исходный writer.
func GzipResponseWriter(responseWriter gin.ResponseWriter) *gzipResponseWriter {
	return &gzipResponseWriter{
		ResponseWriter: responseWriter,
		gzipWriter:     gzip.NewWriter(responseWriter),
	}
}

// Write сжимает данные и пишет их в ответ.
func (writer *gzipResponseWriter) Write(data []byte) (int, error) {
	return writer.gzipWriter.Write(data)
}

// WriteString сжимает строку и пишет её в ответ.
func (writer *gzipResponseWriter) WriteString(data string) (int, error) {
	return writer.gzipWriter.Write([]byte(data))
}

// Close завершает gzip-поток (важно для корректной записи footer/CRC).
func (writer *gzipResponseWriter) Close() error {
	return writer.gzipWriter.Close()
}

// gzipRequestReader — обёртка над телом запроса, которая читает данные через gzip.Reader.
//
// Используется, когда клиент отправил тело запроса, сжатое gzip’ом (Content-Encoding: gzip).
type gzipRequestReader struct {
	io.ReadCloser
	gzipReader *gzip.Reader
}

// GzipRequestReader создаёт gzipRequestReader для requestBody.
//
// Если тело запроса не является корректным gzip-потоком, возвращает ошибку.
func GzipRequestReader(requestBody io.ReadCloser) (*gzipRequestReader, error) {
	gzipReader, err := gzip.NewReader(requestBody)
	if err != nil {
		return nil, err
	}

	return &gzipRequestReader{
		ReadCloser: requestBody,
		gzipReader: gzipReader,
	}, nil
}

// Read читает распакованные данные из gzip-потока.
func (reader *gzipRequestReader) Read(buffer []byte) (int, error) {
	return reader.gzipReader.Read(buffer)
}

// Close закрывает исходное тело запроса и gzip.Reader.
func (reader *gzipRequestReader) Close() error {
	if err := reader.ReadCloser.Close(); err != nil {
		return err
	}
	return reader.gzipReader.Close()
}

// GzipMiddleware добавляет поддержку gzip для входящих запросов и исходящих ответов.
//
// Поведение:
//   - Если запрос содержит "Content-Encoding: gzip", тело запроса будет распаковано.
//   - Если клиент объявил поддержку gzip в "Accept-Encoding", ответ будет сжат.
//
// Также выставляются заголовки:
//   - Content-Encoding: gzip (если ответ сжат)
//   - Vary: Accept-Encoding (важно для корректного кеширования прокси/CDN)
//
// При ошибке распаковки тела запроса мидлварь завершает обработку (Abort)
// и возвращает 500.
func GzipMiddleware() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		clientAcceptEncodingHeader := ginContext.GetHeader("Accept-Encoding")
		clientAcceptsGzipResponse := strings.Contains(clientAcceptEncodingHeader, "gzip")

		requestContentEncodingHeader := ginContext.GetHeader("Content-Encoding")
		requestBodyIsGzipped := strings.Contains(requestContentEncodingHeader, "gzip")

		// Распаковка gzip-тела запроса (если оно пришло с Content-Encoding: gzip).
		if requestBodyIsGzipped {
			wrappedReader, err := GzipRequestReader(ginContext.Request.Body)
			if err != nil {
				ginContext.JSON(http.StatusInternalServerError, gin.H{"error": "failed to decompress request body"})
				ginContext.Abort()
				return
			}
			// Закрытие reader происходит после завершения обработки запроса.
			defer wrappedReader.Close()
			ginContext.Request.Body = wrappedReader
		}

		// Сжатие ответа gzip’ом, если клиент его поддерживает.
		if clientAcceptsGzipResponse {
			wrappedWriter := GzipResponseWriter(ginContext.Writer)
			defer wrappedWriter.Close()

			ginContext.Writer = wrappedWriter

			// Vary нужен, чтобы кэши не отдавали gzipped-ответ клиентам без gzip.
			ginContext.Header("Vary", "Accept-Encoding")
			ginContext.Header("Content-Encoding", "gzip")
		}

		ginContext.Next()
	}
}

// JWTAuthenticationMiddlewareConfig содержит параметры JWT-мидлвари.
type JWTAuthenticationMiddlewareConfig struct {
	// JWTSigningSecret — секрет, которым подписаны JWT-токены (HMAC).
	JWTSigningSecret []byte
}

// JWTAuthenticationMiddleware возвращает gin-мидлварь для авторизации по JWT.
//
// Ожидается заголовок:
//
//	Authorization: Bearer <token>
//
// Если токен валиден, мидлварь извлекает userID из claim "sub" и кладёт его в контекст
// под ключом ContextUserIDKey. Иначе возвращает 401 и прерывает цепочку обработчиков.
func JWTAuthenticationMiddleware(config JWTAuthenticationMiddlewareConfig) gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		authorizationHeader := ginContext.GetHeader("Authorization")
		if authorizationHeader == "" {
			ginContext.Status(http.StatusUnauthorized)
			ginContext.Abort()
			return
		}

		const bearerPrefix = "Bearer "
		if !strings.HasPrefix(authorizationHeader, bearerPrefix) {
			ginContext.Status(http.StatusUnauthorized)
			ginContext.Abort()
			return
		}

		jwtTokenString := strings.TrimSpace(strings.TrimPrefix(authorizationHeader, bearerPrefix))
		if jwtTokenString == "" {
			ginContext.Status(http.StatusUnauthorized)
			ginContext.Abort()
			return
		}

		userTokenClaims, err := auth.ParseUserJWTToken(config.JWTSigningSecret, jwtTokenString)
		if err != nil {
			ginContext.Status(http.StatusUnauthorized)
			ginContext.Abort()
			return
		}

		// userID хранится в Subject (sub) как строка.
		userID, err := strconv.ParseInt(userTokenClaims.Subject, 10, 64)
		if err != nil || userID <= 0 {
			ginContext.Status(http.StatusUnauthorized)
			ginContext.Abort()
			return
		}

		ginContext.Set(ContextUserIDKey, userID)
		ginContext.Next()
	}
}
