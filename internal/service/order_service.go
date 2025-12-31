package service

import (
	"context"
	"errors"

	"github.com/kold1kz/gofermat/internal/repository"
)

type SubmitOrderResult int

const (
	SubmitOrderResultAcceptedNew SubmitOrderResult = iota
	SubmitOrderResultAlreadySubmittedBySameUser
	SubmitOrderResultSubmittedByAnotherUser
)

type OrderService struct {
	orderRepository repository.OrderRepository
}

func NewOrderService(orderRepository repository.OrderRepository) *OrderService {
	return &OrderService{orderRepository: orderRepository}
}

func (service *OrderService) SubmitOrder(ctx context.Context, userID int64, orderNumber string) (SubmitOrderResult, error) {
	if !IsValidLuhn(orderNumber) {
		return 0, ErrInvalidOrderNumber
	}

	created, alreadyOwned, err := service.orderRepository.TryCreateOrder(ctx, userID, orderNumber, "NEW")
	if err != nil {
		if errors.Is(err, repository.ErrOrderExistsForAnotherUser) {
			return SubmitOrderResultSubmittedByAnotherUser, nil
		}
		return 0, err
	}

	if created {
		return SubmitOrderResultAcceptedNew, nil
	}
	if alreadyOwned {
		return SubmitOrderResultAlreadySubmittedBySameUser, nil
	}

	return 0, errors.New("unexpected submit result")
}

func (service *OrderService) ListOrders(ctx context.Context, userID int64) ([]repository.Order, error) {
	return service.orderRepository.ListOrdersByUser(ctx, userID)
}
