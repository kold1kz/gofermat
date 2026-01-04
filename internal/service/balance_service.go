// Package service содержит бизнес-логику системы лояльности «Гофермарт».
package service

import (
	"context"

	"github.com/kold1kz/gofermat/internal/repository"
)

// BalanceService реализует бизнес-логику работы с балансом пользователя.
//
// Отвечает за:
//   - получение текущего баланса пользователя;
//   - списание баллов с баланса;
//   - получение истории списаний.
//
// Валидация входных данных выполняется на уровне сервиса
// до обращения к репозиторию.
type BalanceService struct {
	repository repository.BalanceRepository
}

// NewBalanceService создаёт новый сервис работы с балансом пользователя.
func NewBalanceService(repository repository.BalanceRepository) *BalanceService {
	return &BalanceService{repository: repository}
}

// GetBalance возвращает текущий баланс пользователя.
//
// В ответе содержится:
//   - текущее количество баллов;
//   - общее количество списанных баллов за всё время.
func (service *BalanceService) GetBalance(
	ctx context.Context,
	userID int64,
) (repository.Balance, error) {

	return service.repository.GetBalance(ctx, userID)
}

// Withdraw выполняет списание баллов с баланса пользователя
// в счёт оплаты заказа.
//
// Перед выполнением операции производится проверка:
//   - сумма списания должна быть больше нуля;
//   - номер заказа должен быть корректным (алгоритм Луна).
//
// Возможные ошибки:
//   - ErrInvalidAmount — если сумма некорректна;
//   - ErrInvalidOrderNumber — если номер заказа некорректен;
//   - repository.ErrInsufficientFunds — если недостаточно средств.
func (service *BalanceService) Withdraw(
	ctx context.Context,
	userID int64,
	orderNumber string,
	amount float64,
) error {

	if amount <= 0 {
		return ErrInvalidAmount
	}

	if !IsValidLuhn(orderNumber) {
		return ErrInvalidOrderNumber
	}

	return service.repository.Withdraw(ctx, userID, orderNumber, amount)
}

// ListWithdrawals возвращает историю списаний баллов пользователя.
//
// Списания возвращаются в порядке убывания времени обработки
// (от самых новых к самым старым).
func (service *BalanceService) ListWithdrawals(
	ctx context.Context,
	userID int64,
) ([]repository.Withdrawal, error) {

	return service.repository.ListWithdrawals(ctx, userID)
}
