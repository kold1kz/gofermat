package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kold1kz/gofermat/internal/repository"
)

type mockOrderRepository struct {
	tryCreateCalled bool

	gotUserID     int64
	gotOrder      string
	gotInitStatus string

	created      bool
	alreadyOwned bool
	err          error
}

func (m *mockOrderRepository) TryCreateOrder(
	ctx context.Context,
	userID int64,
	orderNumber string,
	initialStatus string,
) (bool, bool, error) {
	m.tryCreateCalled = true
	m.gotUserID = userID
	m.gotOrder = orderNumber
	m.gotInitStatus = initialStatus
	return m.created, m.alreadyOwned, m.err
}

func (m *mockOrderRepository) ListOrdersByUser(ctx context.Context, userID int64) ([]repository.Order, error) {
	return nil, nil
}

func TestOrderService_SubmitOrder_InvalidLuhn_ReturnsErrInvalidOrderNumber(t *testing.T) {
	t.Parallel()

	repo := &mockOrderRepository{}
	svc := NewOrderService(repo)

	_, err := svc.SubmitOrder(context.Background(), 1, "12345678901") // Luhn fail
	if !errors.Is(err, ErrInvalidOrderNumber) {
		t.Fatalf("expected ErrInvalidOrderNumber, got: %v", err)
	}
	if repo.tryCreateCalled {
		t.Fatalf("repo.TryCreateOrder should not be called on invalid order number")
	}
}

func TestOrderService_SubmitOrder_CreatedNew_ReturnsAcceptedNew(t *testing.T) {
	t.Parallel()

	repo := &mockOrderRepository{
		created: true,
	}
	svc := NewOrderService(repo)

	result, err := svc.SubmitOrder(context.Background(), 7, "79927398713")
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if result != SubmitOrderResultAcceptedNew {
		t.Fatalf("expected SubmitOrderResultAcceptedNew, got: %v", result)
	}
	if !repo.tryCreateCalled {
		t.Fatalf("repo.TryCreateOrder should be called")
	}
	if repo.gotUserID != 7 || repo.gotOrder != "79927398713" || repo.gotInitStatus != "NEW" {
		t.Fatalf("unexpected args: userID=%d order=%q status=%q",
			repo.gotUserID, repo.gotOrder, repo.gotInitStatus)
	}
}

func TestOrderService_SubmitOrder_AlreadyOwned_ReturnsAlreadySubmittedBySameUser(t *testing.T) {
	t.Parallel()

	repo := &mockOrderRepository{
		created:      false,
		alreadyOwned: true,
	}
	svc := NewOrderService(repo)

	result, err := svc.SubmitOrder(context.Background(), 2, "79927398713")
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if result != SubmitOrderResultAlreadySubmittedBySameUser {
		t.Fatalf("expected SubmitOrderResultAlreadySubmittedBySameUser, got: %v", result)
	}
}

func TestOrderService_SubmitOrder_ExistsForAnotherUser_ReturnsSubmittedByAnotherUser_NoError(t *testing.T) {
	t.Parallel()

	repo := &mockOrderRepository{
		err: repository.ErrOrderExistsForAnotherUser,
	}
	svc := NewOrderService(repo)

	result, err := svc.SubmitOrder(context.Background(), 2, "79927398713")
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if result != SubmitOrderResultSubmittedByAnotherUser {
		t.Fatalf("expected SubmitOrderResultSubmittedByAnotherUser, got: %v", result)
	}
}

func TestOrderService_SubmitOrder_UnexpectedRepoResult_ReturnsError(t *testing.T) {
	t.Parallel()

	// created=false, alreadyOwned=false, err=nil -> должно упасть в "unexpected submit result"
	repo := &mockOrderRepository{
		created:      false,
		alreadyOwned: false,
		err:          nil,
	}
	svc := NewOrderService(repo)

	_, err := svc.SubmitOrder(context.Background(), 2, "79927398713")
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}
