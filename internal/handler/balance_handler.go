package handler

import (
	"context"
	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/middleware"
	"github.com/kold1kz/gofermat/internal/repository"
	"net/http"
	"time"
)

type BalanceService interface {
	GetBalance(ctx context.Context, userID int64) (repository.Balance, error)
	Withdraw(ctx context.Context, userID int64, orderNumber string, amount float64) error
	ListWithdrawals(ctx context.Context, userID int64) ([]repository.Withdrawal, error)
}

type BalanceHandler struct {
	service BalanceService
}

func NewBalanceHandler(service BalanceService) *BalanceHandler {
	return &BalanceHandler{service: service}
}

type balanceResponse struct {
	Current   float64 `json:"current"`
	Withdrawn float64 `json:"withdrawn"`
}

func (handler *BalanceHandler) GetBalance(ginContext *gin.Context) {
	userIDAny, _ := ginContext.Get(middleware.ContextUserIDKey)
	userID := userIDAny.(int64)

	balance, err := handler.service.GetBalance(ginContext.Request.Context(), userID)
	if err != nil {
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	ginContext.JSON(http.StatusOK, balanceResponse{
		Current:   balance.Current,
		Withdrawn: balance.Withdrawn,
	})
}

type withdrawRequest struct {
	Order string  `json:"order"`
	Sum   float64 `json:"sum"`
}

func (handler *BalanceHandler) Withdraw(ginContext *gin.Context) {
	userIDAny, _ := ginContext.Get(middleware.ContextUserIDKey)
	userID := userIDAny.(int64)

	var request withdrawRequest
	if err := ginContext.ShouldBindJSON(&request); err != nil || request.Order == "" {
		ginContext.Status(http.StatusUnprocessableEntity)
		return
	}

	err := handler.service.Withdraw(ginContext.Request.Context(), userID, request.Order, request.Sum)
	if err != nil {
		if err == repository.ErrInsufficientFunds {
			ginContext.Status(http.StatusPaymentRequired)
			return
		}
		ginContext.Status(http.StatusUnprocessableEntity)
		return
	}

	ginContext.Status(http.StatusOK)
}

type withdrawalResponse struct {
	Order       string  `json:"order"`
	Sum         float64 `json:"sum"`
	ProcessedAt string  `json:"processed_at"`
}

func (handler *BalanceHandler) ListWithdrawals(ginContext *gin.Context) {
	userIDAny, _ := ginContext.Get(middleware.ContextUserIDKey)
	userID := userIDAny.(int64)

	items, err := handler.service.ListWithdrawals(ginContext.Request.Context(), userID)
	if err != nil {
		ginContext.Status(http.StatusInternalServerError)
		return
	}
	if len(items) == 0 {
		ginContext.Status(http.StatusNoContent)
		return
	}

	resp := make([]withdrawalResponse, 0, len(items))
	for _, item := range items {
		resp = append(resp, withdrawalResponse{
			Order:       item.Order,
			Sum:         item.Sum,
			ProcessedAt: item.ProcessedAt.Format(time.RFC3339),
		})
	}

	ginContext.JSON(http.StatusOK, resp)
}
