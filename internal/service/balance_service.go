package service

import (
	"context"
	"github.com/kold1kz/gofermat/internal/repository"
)

type BalanceService struct {
	repository repository.BalanceRepository
}

func NewBalanceService(repository repository.BalanceRepository) *BalanceService {
	return &BalanceService{repository: repository}
}

func (service *BalanceService) GetBalance(ctx context.Context, userID int64) (repository.Balance, error) {
	return service.repository.GetBalance(ctx, userID)
}

func (service *BalanceService) Withdraw(ctx context.Context, userID int64, orderNumber string, amount float64) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}
	if !IsValidLuhn(orderNumber) {
		return ErrInvalidOrderNumber
	}
	return service.repository.Withdraw(ctx, userID, orderNumber, amount)
}

func (service *BalanceService) ListWithdrawals(ctx context.Context, userID int64) ([]repository.Withdrawal, error) {
	return service.repository.ListWithdrawals(ctx, userID)
}
