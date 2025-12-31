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

const ContextUserIDKey = "userID"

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

func InitLogger() *zap.SugaredLogger {
	logger, err := zap.NewProduction()
	if err != nil {
		log.Printf("Failed to initialize zap logger: %v", err)
		return zap.NewNop().Sugar()
	}

	logger = logger.WithOptions(zap.IncreaseLevel(zap.InfoLevel))
	return logger.Sugar()
}

type gzipResponseWriter struct {
	gin.ResponseWriter
	gzipWriter *gzip.Writer
}

func GzipResponseWriter(responseWriter gin.ResponseWriter) *gzipResponseWriter {
	return &gzipResponseWriter{
		ResponseWriter: responseWriter,
		gzipWriter:     gzip.NewWriter(responseWriter),
	}
}

func (writer *gzipResponseWriter) Write(data []byte) (int, error) {
	return writer.gzipWriter.Write(data)
}

func (writer *gzipResponseWriter) WriteString(data string) (int, error) {
	return writer.gzipWriter.Write([]byte(data))
}

func (writer *gzipResponseWriter) Close() error {
	return writer.gzipWriter.Close()
}

type gzipRequestReader struct {
	io.ReadCloser
	gzipReader *gzip.Reader
}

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

func (reader *gzipRequestReader) Read(buffer []byte) (int, error) {
	return reader.gzipReader.Read(buffer)
}

func (reader *gzipRequestReader) Close() error {
	if err := reader.ReadCloser.Close(); err != nil {
		return err
	}
	return reader.gzipReader.Close()
}

func GzipMiddleware() gin.HandlerFunc {
	return func(ginContext *gin.Context) {
		clientAcceptEncodingHeader := ginContext.GetHeader("Accept-Encoding")
		clientAcceptsGzipResponse := strings.Contains(clientAcceptEncodingHeader, "gzip")

		requestContentEncodingHeader := ginContext.GetHeader("Content-Encoding")
		requestBodyIsGzipped := strings.Contains(requestContentEncodingHeader, "gzip")

		if requestBodyIsGzipped {
			wrappedReader, err := GzipRequestReader(ginContext.Request.Body)
			if err != nil {
				ginContext.JSON(http.StatusInternalServerError, gin.H{"error": "failed to decompress request body"})
				ginContext.Abort()
				return
			}
			defer wrappedReader.Close()
			ginContext.Request.Body = wrappedReader
		}

		if clientAcceptsGzipResponse {
			wrappedWriter := GzipResponseWriter(ginContext.Writer)
			defer wrappedWriter.Close()

			ginContext.Writer = wrappedWriter

			ginContext.Header("Vary", "Accept-Encoding")
			ginContext.Header("Content-Encoding", "gzip")
		}

		ginContext.Next()
	}
}

type JWTAuthenticationMiddlewareConfig struct {
	JWTSigningSecret []byte
}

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
