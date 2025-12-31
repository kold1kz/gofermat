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

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

type OrderInfo struct {
	Order   string   `json:"order"`
	Status  string   `json:"status"`
	Accrual *float64 `json:"accrual,omitempty"`
}

var ErrTooManyRequests = errors.New("too many requests")

type TooManyRequestsError struct {
	RetryAfter time.Duration
}

func (e TooManyRequestsError) Error() string { return "too many requests" }

func (client *Client) GetOrderInfo(ctx context.Context, orderNumber string) (*OrderInfo, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+"/api/orders/"+orderNumber, nil)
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
		return nil, nil

	case http.StatusTooManyRequests:
		retryAfterSeconds := 60
		if v := response.Header.Get("Retry-After"); v != "" {
			if parsed, err := strconv.Atoi(v); err == nil {
				retryAfterSeconds = parsed
			}
		}
		return nil, TooManyRequestsError{RetryAfter: time.Duration(retryAfterSeconds) * time.Second}

	default:
		return nil, fmt.Errorf("accrual service returned status %d", response.StatusCode)
	}
}
