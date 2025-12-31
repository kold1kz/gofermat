package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrOrderExistsForAnotherUser = errors.New("order already exists for another user")

type Order struct {
	Number     string
	Status     string
	Accrual    sql.NullFloat64
	UploadedAt time.Time
}

type OrderRepository interface {
	TryCreateOrder(ctx context.Context, userID int64, orderNumber string, initialStatus string) (created bool, alreadyOwned bool, err error)
	ListOrdersByUser(ctx context.Context, userID int64) ([]Order, error)
}

type OrderRepositorySQL struct {
	database *sql.DB
}

func NewOrderRepositorySQL(database *sql.DB) *OrderRepositorySQL {
	return &OrderRepositorySQL{database: database}
}

func (repository *OrderRepositorySQL) TryCreateOrder(
	ctx context.Context,
	userID int64,
	orderNumber string,
	initialStatus string,
) (created bool, alreadyOwned bool, err error) {

	var inserted int
	insertError := repository.database.QueryRowContext(
		ctx,
		`INSERT INTO orders (number, user_id, status) VALUES ($1, $2, $3)
		 ON CONFLICT (number) DO NOTHING
		 RETURNING 1`,
		orderNumber, userID, initialStatus,
	).Scan(&inserted)

	if insertError == nil {
		return true, false, nil
	}

	if !errors.Is(insertError, sql.ErrNoRows) {
		return false, false, insertError
	}

	var existingUserID int64
	selectError := repository.database.QueryRowContext(
		ctx,
		`SELECT user_id FROM orders WHERE number=$1`,
		orderNumber,
	).Scan(&existingUserID)
	if selectError != nil {
		return false, false, selectError
	}

	if existingUserID == userID {
		return false, true, nil
	}

	return false, false, ErrOrderExistsForAnotherUser
}

func (repository *OrderRepositorySQL) ListOrdersByUser(ctx context.Context, userID int64) ([]Order, error) {
	rows, err := repository.database.QueryContext(
		ctx,
		`SELECT number, status, accrual, uploaded_at
		   FROM orders
		  WHERE user_id=$1
		  ORDER BY uploaded_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []Order
	for rows.Next() {
		var order Order
		if err := rows.Scan(&order.Number, &order.Status, &order.Accrual, &order.UploadedAt); err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return orders, nil
}
