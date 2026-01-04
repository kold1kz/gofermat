// Package handler содержит HTTP-хендлеры сервиса накопительной системы лояльности «Гофермарт».
package handler

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kold1kz/gofermat/internal/middleware"
	"github.com/kold1kz/gofermat/internal/repository"
	"github.com/kold1kz/gofermat/internal/service"
)

// OrderService описывает бизнес-логику, необходимую для обработки заказов.
//
// Выделение интерфейса позволяет:
//   - не связывать хендлер с конкретной реализацией сервиса;
//   - легко писать unit-тесты с моками.
type OrderService interface {
	// SubmitOrder принимает номер заказа от пользователя и возвращает результат обработки.
	SubmitOrder(ctx context.Context, userID int64, orderNumber string) (service.SubmitOrderResult, error)

	// ListOrders возвращает список заказов пользователя (от новых к старым).
	ListOrders(ctx context.Context, userID int64) ([]repository.Order, error)
}

// OrdersHandler реализует HTTP-хендлеры для работы с заказами пользователя:
// загрузку номера заказа и получение списка заказов.
type OrdersHandler struct {
	orderService OrderService
}

// NewOrdersHandler создаёт новый OrdersHandler.
func NewOrdersHandler(orderService OrderService) *OrdersHandler {
	return &OrdersHandler{orderService: orderService}
}

// SubmitOrder принимает номер заказа в формате text/plain и сохраняет его за пользователем.
//
// Хендлер доступен только авторизованному пользователю (userID берётся из контекста).
//
// Возможные ответы (в соответствии со спецификацией):
//   - 200 — номер заказа уже был загружен этим пользователем;
//   - 202 — новый номер заказа принят в обработку;
//   - 400 — неверный формат запроса (например, пустое тело или ошибка чтения);
//   - 401 — пользователь не авторизован;
//   - 409 — номер заказа уже был загружен другим пользователем;
//   - 422 — неверный формат номера заказа (например, не проходит проверку Луна);
//   - 500 — внутренняя ошибка сервера.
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

// orderResponse описывает формат элемента ответа для GET /api/user/orders.
type orderResponse struct {
	Number     string   `json:"number"`
	Status     string   `json:"status"`
	Accrual    *float64 `json:"accrual,omitempty"`
	UploadedAt string   `json:"uploaded_at"`
}

// ListOrders возвращает список заказов пользователя, отсортированный по времени загрузки
// от новых к старым. Дата форматируется в RFC3339.
//
// Возможные ответы:
//   - 200 — успешная обработка запроса, возвращён список заказов;
//   - 204 — нет данных для ответа;
//   - 401 — пользователь не авторизован;
//   - 500 — внутренняя ошибка сервера.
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
