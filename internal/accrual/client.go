// Package accrual содержит HTTP-клиент для взаимодействия
// с внешней системой расчёта баллов лояльности.
//
// Клиент используется фоновым воркером для получения статуса
// и размера начислений по номеру заказа.
package accrual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Client реализует HTTP-клиент для обращения
// к системе расчёта баллов лояльности.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient создаёт новый клиент системы начислений.
//
// baseURL — базовый адрес сервиса начислений,
// timeout — таймаут выполнения HTTP-запросов.
func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

// OrderInfo представляет информацию о заказе,
// полученную из системы расчёта баллов лояльности.
type OrderInfo struct {
	Order   string   `json:"order"`             // номер заказа
	Status  string   `json:"status"`            // статус обработки
	Accrual *float64 `json:"accrual,omitempty"` // начисленные баллы (если есть)
}

// ErrTooManyRequests используется как маркер ошибки
// превышения лимита запросов к системе начислений.
var ErrTooManyRequests = errors.New("too many requests")

// TooManyRequestsError описывает ошибку превышения лимита запросов
// с указанием времени, через которое запрос можно повторить.
type TooManyRequestsError struct {
	RetryAfter time.Duration
}

// Error реализует интерфейс error.
func (e TooManyRequestsError) Error() string {
	return "too many requests"
}

// GetOrderInfo запрашивает информацию о заказе в системе начислений.
//
// Возможные варианты поведения:
//   - возвращает OrderInfo при успешном ответе (200);
//   - возвращает nil, nil если заказ не зарегистрирован (204);
//   - возвращает TooManyRequestsError при превышении лимита (429);
//   - возвращает ошибку при иных кодах ответа или ошибках сети.
func (client *Client) GetOrderInfo(ctx context.Context, orderNumber string) (*OrderInfo, error) {
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		client.baseURL+"/api/orders/"+orderNumber,
		nil,
	)
	if err != nil {
		return nil, err
	}

	response, err := client.httpClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
		var info OrderInfo
		if err := json.NewDecoder(response.Body).Decode(&info); err != nil {
			return nil, err
		}
		return &info, nil

	case http.StatusNoContent:
		// Заказ не зарегистрирован в системе начислений
		return nil, nil

	case http.StatusTooManyRequests:
		// Превышен лимит запросов, читаем Retry-After
		retryAfterSeconds := 60
		if v := response.Header.Get("Retry-After"); v != "" {
			if parsed, err := strconv.Atoi(v); err == nil {
				retryAfterSeconds = parsed
			}
		}
		return nil, TooManyRequestsError{
			RetryAfter: time.Duration(retryAfterSeconds) * time.Second,
		}

	default:
		return nil, fmt.Errorf(
			"accrual service returned status %d",
			response.StatusCode,
		)
	}
}
