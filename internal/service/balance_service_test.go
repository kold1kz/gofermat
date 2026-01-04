package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kold1kz/gofermat/internal/repository"
)

type mockBalanceRepo struct {
	withdrawCalled bool
	gotUserID      int64
	gotOrder       string
	gotAmount      float64

	withdrawErr error
}

func (m *mockBalanceRepo) GetBalance(ctx context.Context, userID int64) (repository.Balance, error) {
	return repository.Balance{}, nil
}

func (m *mockBalanceRepo) Withdraw(ctx context.Context, userID int64, orderNumber string, amount float64) error {
	m.withdrawCalled = true
	m.gotUserID = userID
	m.gotOrder = orderNumber
	m.gotAmount = amount
	return m.withdrawErr
}

func (m *mockBalanceRepo) ListWithdrawals(ctx context.Context, userID int64) ([]repository.Withdrawal, error) {
	return nil, nil
}

func TestBalanceService_Withdraw_InvalidAmount(t *testing.T) {
	t.Parallel()

	repo := &mockBalanceRepo{}
	svc := NewBalanceService(repo)

	err := svc.Withdraw(context.Background(), 1, "79927398713", 0)
	if !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("expected ErrInvalidAmount, got: %v", err)
	}
	if repo.withdrawCalled {
		t.Fatalf("repo.Withdraw should not be called on invalid amount")
	}
}

func TestBalanceService_Withdraw_InvalidOrderNumber(t *testing.T) {
	t.Parallel()

	repo := &mockBalanceRepo{}
	svc := NewBalanceService(repo)

	err := svc.Withdraw(context.Background(), 1, "12345678901", 10) // Luhn fail
	if !errors.Is(err, ErrInvalidOrderNumber) {
		t.Fatalf("expected ErrInvalidOrderNumber, got: %v", err)
	}
	if repo.withdrawCalled {
		t.Fatalf("repo.Withdraw should not be called on invalid order")
	}
}

func TestBalanceService_Withdraw_RepoInsufficientFunds(t *testing.T) {
	t.Parallel()

	repo := &mockBalanceRepo{withdrawErr: repository.ErrInsufficientFunds}
	svc := NewBalanceService(repo)

	err := svc.Withdraw(context.Background(), 10, "79927398713", 100)
	if !errors.Is(err, repository.ErrInsufficientFunds) {
		t.Fatalf("expected ErrInsufficientFunds, got: %v", err)
	}
	if !repo.withdrawCalled {
		t.Fatalf("repo.Withdraw should be called")
	}
}

func TestBalanceService_Withdraw_OK(t *testing.T) {
	t.Parallel()

	repo := &mockBalanceRepo{}
	svc := NewBalanceService(repo)

	err := svc.Withdraw(context.Background(), 7, "79927398713", 42)
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if !repo.withdrawCalled {
		t.Fatalf("repo.Withdraw should be called")
	}
	if repo.gotUserID != 7 || repo.gotOrder != "79927398713" || repo.gotAmount != 42 {
		t.Fatalf("unexpected args: userID=%d order=%q amount=%v", repo.gotUserID, repo.gotOrder, repo.gotAmount)
	}
}
