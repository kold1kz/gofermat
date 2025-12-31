package handler

import (
	"context"
	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/auth"
	"github.com/kold1kz/gofermat/internal/repository"
	"net/http"
	"time"
)

type AuthHandler struct {
	userService      UserService
	jwtSigningSecret []byte
	tokenTimeToLive  time.Duration
}

type UserService interface {
	Register(ctx context.Context, login string, password string) (int64, error)
	Authenticate(ctx context.Context, login string, password string) (repository.User, bool, error)
}

func NewAuthHandler(userService UserService, jwtSigningSecret []byte, tokenTimeToLive time.Duration) *AuthHandler {
	return &AuthHandler{
		userService:      userService,
		jwtSigningSecret: jwtSigningSecret,
		tokenTimeToLive:  tokenTimeToLive,
	}
}

type authenticationRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

func (handler *AuthHandler) Register(ginContext *gin.Context) {
	var request authenticationRequest
	if err := ginContext.ShouldBindJSON(&request); err != nil || request.Login == "" || request.Password == "" {
		ginContext.Status(http.StatusBadRequest)
		return
	}

	userID, err := handler.userService.Register(ginContext.Request.Context(), request.Login, request.Password)
	if err != nil {
		if err == repository.ErrLoginTaken {
			ginContext.Status(http.StatusConflict)
			return
		}
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	jwtTokenString, err := auth.IssueUserJWTToken(handler.jwtSigningSecret, userID, request.Login, handler.tokenTimeToLive)
	if err != nil {
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	ginContext.Header("Authorization", "Bearer "+jwtTokenString)
	ginContext.Status(http.StatusOK)
}

func (handler *AuthHandler) Login(ginContext *gin.Context) {
	var request authenticationRequest
	if err := ginContext.ShouldBindJSON(&request); err != nil || request.Login == "" || request.Password == "" {
		ginContext.Status(http.StatusBadRequest)
		return
	}

	user, ok, err := handler.userService.Authenticate(ginContext.Request.Context(), request.Login, request.Password)
	if err != nil || !ok {
		ginContext.Status(http.StatusUnauthorized)
		return
	}

	jwtTokenString, err := auth.IssueUserJWTToken(handler.jwtSigningSecret, user.ID, user.Login, handler.tokenTimeToLive)
	if err != nil {
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	ginContext.Header("Authorization", "Bearer "+jwtTokenString)
	ginContext.Status(http.StatusOK)
}
