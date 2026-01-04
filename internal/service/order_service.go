// Package service содержит бизнес-логику системы лояльности «Гофермарт».
package service

import (
	"context"
	"errors"

	"github.com/kold1kz/gofermat/internal/repository"
)

// SubmitOrderResult описывает результат попытки загрузки номера заказа пользователем.
type SubmitOrderResult int

const (
	// SubmitOrderResultAcceptedNew — номер заказа принят в обработку впервые.
	SubmitOrderResultAcceptedNew SubmitOrderResult = iota

	// SubmitOrderResultAlreadySubmittedBySameUser — номер заказа уже был ранее загружен
	// этим же пользователем.
	SubmitOrderResultAlreadySubmittedBySameUser

	// SubmitOrderResultSubmittedByAnotherUser — номер заказа уже был загружен
	// другим пользователем.
	SubmitOrderResultSubmittedByAnotherUser
)

// OrderService реализует бизнес-логику работы с заказами пользователей.
//
// Отвечает за:
//   - валидацию номера заказа;
//   - загрузку номера заказа в систему;
//   - определение владельца заказа;
//   - получение списка заказов пользователя.
type OrderService struct {
	orderRepository repository.OrderRepository
}

// NewOrderService создаёт новый экземпляр OrderService.
//
// orderRepository — репозиторий для работы с хранилищем заказов.
func NewOrderService(orderRepository repository.OrderRepository) *OrderService {
	return &OrderService{orderRepository: orderRepository}
}

// SubmitOrder принимает номер заказа от пользователя и регистрирует его в системе.
//
// Выполняемые шаги:
//   - проверка корректности номера заказа (алгоритм Луна);
//   - попытка сохранить номер заказа в хранилище;
//   - определение результата загрузки (новый, повторный или принадлежащий другому пользователю).
//
// Возможные результаты:
//   - SubmitOrderResultAcceptedNew — заказ принят впервые;
//   - SubmitOrderResultAlreadySubmittedBySameUser — заказ уже был загружен этим пользователем;
//   - SubmitOrderResultSubmittedByAnotherUser — заказ принадлежит другому пользователю.
//
// Возвращает ErrInvalidOrderNumber, если номер заказа некорректен.
func (service *OrderService) SubmitOrder(
	ctx context.Context,
	userID int64,
	orderNumber string,
) (SubmitOrderResult, error) {

	if !IsValidLuhn(orderNumber) {
		return 0, ErrInvalidOrderNumber
	}

	created, alreadyOwned, err := service.orderRepository.TryCreateOrder(
		ctx,
		userID,
		orderNumber,
		"NEW",
	)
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

// ListOrders возвращает список заказов, загруженных пользователем.
//
// Заказы возвращаются в том порядке, в котором их предоставляет репозиторий
// (обычно от новых к старым).
func (service *OrderService) ListOrders(
	ctx context.Context,
	userID int64,
) ([]repository.Order, error) {
	return service.orderRepository.ListOrdersByUser(ctx, userID)
}
