package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrInsufficientFunds = errors.New("insufficient funds")

type Balance struct {
	Current   float64
	Withdrawn float64
}

type Withdrawal struct {
	Order       string
	Sum         float64
	ProcessedAt time.Time
}

type BalanceRepository interface {
	GetBalance(ctx context.Context, userID int64) (Balance, error)
	Withdraw(ctx context.Context, userID int64, orderNumber string, amount float64) error
	ListWithdrawals(ctx context.Context, userID int64) ([]Withdrawal, error)
}

type BalanceRepositorySQL struct {
	database *sql.DB
}

func NewBalanceRepositorySQL(database *sql.DB) *BalanceRepositorySQL {
	return &BalanceRepositorySQL{database: database}
}

func (repository *BalanceRepositorySQL) GetBalance(ctx context.Context, userID int64) (Balance, error) {
	var result Balance
	err := repository.database.QueryRowContext(
		ctx,
		`SELECT current_balance, withdrawn_total FROM users WHERE id=$1`,
		userID,
	).Scan(&result.Current, &result.Withdrawn)
	return result, err
}

func (repository *BalanceRepositorySQL) Withdraw(ctx context.Context, userID int64, orderNumber string, amount float64) error {
	transaction, err := repository.database.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = transaction.Rollback() }()

	var currentBalance float64
	err = transaction.QueryRowContext(
		ctx,
		`SELECT current_balance FROM users WHERE id=$1 FOR UPDATE`,
		userID,
	).Scan(&currentBalance)
	if err != nil {
		return err
	}

	if currentBalance < amount {
		return ErrInsufficientFunds
	}

	_, err = transaction.ExecContext(
		ctx,
		`INSERT INTO withdrawals(user_id, order_number, amount, processed_at)
		 VALUES ($1, $2, $3, now())`,
		userID, orderNumber, amount,
	)
	if err != nil {
		return err
	}

	_, err = transaction.ExecContext(
		ctx,
		`UPDATE users
		   SET current_balance = current_balance - $1,
		       withdrawn_total = withdrawn_total + $1,
		       updated_at = now()
		 WHERE id=$2`,
		amount, userID,
	)
	if err != nil {
		return err
	}

	return transaction.Commit()
}

func (repository *BalanceRepositorySQL) ListWithdrawals(ctx context.Context, userID int64) ([]Withdrawal, error) {
	rows, err := repository.database.QueryContext(
		ctx,
		`SELECT order_number, amount, processed_at
		   FROM withdrawals
		  WHERE user_id=$1
		  ORDER BY processed_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Withdrawal
	for rows.Next() {
		var item Withdrawal
		if err := rows.Scan(&item.Order, &item.Sum, &item.ProcessedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
