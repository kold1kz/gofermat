package handler

import (
	"context"
	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/middleware"
	"github.com/kold1kz/gofermat/internal/repository"
	"github.com/kold1kz/gofermat/internal/service"
	"io"
	"net/http"
	"strings"
	"time"
)

type OrderService interface {
	SubmitOrder(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error)
	ListOrders(ctx context.Context, userID int64) ([]repository.Order, error)
}

type OrdersHandler struct {
	orderService OrderService
}

func NewOrdersHandler(orderService OrderService) *OrdersHandler {
	return &OrdersHandler{orderService: orderService}
}

func (handler *OrdersHandler) SubmitOrder(ginContext *gin.Context) {
	userIDValue, ok := ginContext.Get(middleware.ContextUserIDKey)
	if !ok {
		ginContext.Status(http.StatusUnauthorized)
		return
	}
	userID, ok := userIDValue.(int64)
	if !ok || userID <= 0 {
		ginContext.Status(http.StatusUnauthorized)
		return
	}

	bodyBytes, err := io.ReadAll(ginContext.Request.Body)
	if err != nil {
		ginContext.Status(http.StatusBadRequest)
		return
	}

	orderNumber := strings.TrimSpace(string(bodyBytes))
	if orderNumber == "" {
		ginContext.Status(http.StatusBadRequest)
		return
	}

	result, err := handler.orderService.SubmitOrder(ginContext.Request.Context(), userID, orderNumber)
	if err != nil {
		if err == service.ErrInvalidOrderNumber {
			ginContext.Status(http.StatusUnprocessableEntity)
			return
		}
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	switch result {
	case service.SubmitOrderResultAcceptedNew:
		ginContext.Status(http.StatusAccepted) // 202
	case service.SubmitOrderResultAlreadySubmittedBySameUser:
		ginContext.Status(http.StatusOK) // 200
	case service.SubmitOrderResultSubmittedByAnotherUser:
		ginContext.Status(http.StatusConflict) // 409
	default:
		ginContext.Status(http.StatusInternalServerError)
	}
}

type orderResponse struct {
	Number     string   `json:"number"`
	Status     string   `json:"status"`
	Accrual    *float64 `json:"accrual,omitempty"`
	UploadedAt string   `json:"uploaded_at"`
}

func (handler *OrdersHandler) ListOrders(ginContext *gin.Context) {
	userIDValue, ok := ginContext.Get(middleware.ContextUserIDKey)
	if !ok {
		ginContext.Status(http.StatusUnauthorized)
		return
	}
	userID, ok := userIDValue.(int64)
	if !ok || userID <= 0 {
		ginContext.Status(http.StatusUnauthorized)
		return
	}

	orders, err := handler.orderService.ListOrders(ginContext.Request.Context(), userID)
	if err != nil {
		ginContext.Status(http.StatusInternalServerError)
		return
	}

	if len(orders) == 0 {
		ginContext.Status(http.StatusNoContent) // 204
		return
	}

	response := make([]orderResponse, 0, len(orders))
	for _, order := range orders {
		var accrualPointer *float64
		if order.Accrual.Valid {
			value := order.Accrual.Float64
			accrualPointer = &value
		}

		response = append(response, orderResponse{
			Number:     order.Number,
			Status:     order.Status,
			Accrual:    accrualPointer,
			UploadedAt: order.UploadedAt.Format(time.RFC3339),
		})
	}

	ginContext.JSON(http.StatusOK, response)
}
