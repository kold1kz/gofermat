// Package handler содержит HTTP-хендлеры сервиса накопительной системы лояльности «Гофермарт».
package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/auth"
	"github.com/kold1kz/gofermat/internal/repository"
)

// AuthHandler реализует HTTP-хендлеры для регистрации
// и аутентификации пользователей.
//
// Отвечает за:
//   - валидацию входных данных;
//   - взаимодействие с сервисом пользователей;
//   - выпуск JWT-токенов при успешной аутентификации.
type AuthHandler struct {
	userService      UserService
	jwtSigningSecret []byte
	tokenTimeToLive  time.Duration
}

// UserService описывает интерфейс сервиса пользователей,
// необходимый для регистрации и аутентификации.
//
// Выделение интерфейса позволяет:
//   - изолировать хендлер от конкретной реализации сервиса;
//   - удобно писать unit-тесты с моками.
type UserService interface {
	Register(ctx context.Context, login string, password string) (int64, error)
	Authenticate(ctx context.Context, login string, password string) (repository.User, bool, error)
}

// NewAuthHandler создаёт новый экземпляр AuthHandler.
//
// Принимает сервис пользователей, секрет для подписи JWT
// и время жизни токена.
func NewAuthHandler(
	userService UserService,
	jwtSigningSecret []byte,
	tokenTimeToLive time.Duration,
) *AuthHandler {
	return &AuthHandler{
		userService:      userService,
		jwtSigningSecret: jwtSigningSecret,
		tokenTimeToLive:  tokenTimeToLive,
	}
}

// authenticationRequest описывает формат запроса
// для регистрации и аутентификации пользователя.
type authenticationRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// Register обрабатывает регистрацию нового пользователя.
//
// После успешной регистрации автоматически выполняется
// аутентификация пользователя и выдаётся JWT-токен.
//
// Возможные ответы:
//   - 200 — пользователь успешно зарегистрирован;
//   - 400 — неверный формат запроса;
//   - 409 — логин уже занят;
//   - 500 — внутренняя ошибка сервера.
func (handler *AuthHandler) Register(ginContext *gin.Context) {
	var request authenticationRequest
	if err := ginContext.ShouldBindJSON(&request); err != nil ||
		request.Login == "" || request.Password == "" {
		ginContext.Status(http.StatusBadRequest)
		return
	}

	userID, err := handler.userService.Register(
		ginContext.Request.Context(),
		request.Login,
		request.Password,
	)
	if err != nil {
		if err == repository.ErrLoginTaken {
			ginContext.Status(http.StatusConflict)
			return
		}
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	jwtTokenString, err := auth.IssueUserJWTToken(
		handler.jwtSigningSecret,
		userID,
		request.Login,
		handler.tokenTimeToLive,
	)
	if err != nil {
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	ginContext.Header("Authorization", "Bearer "+jwtTokenString)
	ginContext.Status(http.StatusOK)
}

// Login обрабатывает аутентификацию пользователя.
//
// При успешной проверке логина и пароля пользователю
// выдаётся JWT-токен.
//
// Возможные ответы:
//   - 200 — пользователь успешно аутентифицирован;
//   - 400 — неверный формат запроса;
//   - 401 — неверная пара логин/пароль;
//   - 500 — внутренняя ошибка сервера.
func (handler *AuthHandler) Login(ginContext *gin.Context) {
	var request authenticationRequest
	if err := ginContext.ShouldBindJSON(&request); err != nil ||
		request.Login == "" || request.Password == "" {
		ginContext.Status(http.StatusBadRequest)
		return
	}

	user, ok, err := handler.userService.Authenticate(
		ginContext.Request.Context(),
		request.Login,
		request.Password,
	)
	if err != nil || !ok {
		ginContext.Status(http.StatusUnauthorized)
		return
	}

	jwtTokenString, err := auth.IssueUserJWTToken(
		handler.jwtSigningSecret,
		user.ID,
		user.Login,
		handler.tokenTimeToLive,
	)
	if err != nil {
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	ginContext.Header("Authorization", "Bearer "+jwtTokenString)
	ginContext.Status(http.StatusOK)
}
