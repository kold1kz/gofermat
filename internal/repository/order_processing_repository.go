package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type OrderForProcessing struct {
	Number string
	UserID int64
	Status string
}

type OrderProcessingRepository interface {
	ClaimOrders(
		ctx context.Context,
		limit int,
		processingTimeout time.Duration,
	) ([]OrderForProcessing, error)

	ApplyAccrualResultTx(
		ctx context.Context,
		orderNumber string,
		newStatus string,
		accrual *float64,
	) error
}

func (repository *OrderRepositorySQL) ClaimNewOrders(ctx context.Context, limit int) ([]OrderForProcessing, error) {

	rows, err := repository.database.QueryContext(
		ctx,
		`
		WITH picked AS (
			SELECT number
			FROM orders
			WHERE status = 'NEW'
			ORDER BY uploaded_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE orders o
		SET status = 'PROCESSING'
		FROM picked
		WHERE o.number = picked.number
		RETURNING o.number, o.user_id, o.status
		`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []OrderForProcessing
	for rows.Next() {
		var item OrderForProcessing
		if err := rows.Scan(&item.Number, &item.UserID, &item.Status); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (repository *OrderRepositorySQL) ApplyAccrualResultTx(ctx context.Context, orderNumber string, newStatus string, accrual *float64) error {
	transaction, err := repository.database.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = transaction.Rollback() }()

	var userID int64
	var currentStatus string
	var currentAccrual sql.NullFloat64

	err = transaction.QueryRowContext(
		ctx,
		`SELECT user_id, status, accrual FROM orders WHERE number=$1 FOR UPDATE`,
		orderNumber,
	).Scan(&userID, &currentStatus, &currentAccrual)
	if err != nil {
		return err
	}

	if currentStatus == "INVALID" || currentStatus == "PROCESSED" {
		return transaction.Commit()
	}

	var newAccrual sql.NullFloat64
	if accrual != nil {
		newAccrual = sql.NullFloat64{Float64: *accrual, Valid: true}
	} else {
		newAccrual = sql.NullFloat64{Valid: false}
	}

	_, err = transaction.ExecContext(
		ctx,
		`UPDATE orders
	    SET status=$2,
	        accrual=$3,
	        processing_started_at = CASE
	            WHEN $2 IN ('INVALID','PROCESSED') THEN NULL
	            ELSE processing_started_at
	        END
	  WHERE number=$1`,
		orderNumber, newStatus, newAccrual,
	)
	if err != nil {
		return err
	}

	if newStatus == "PROCESSED" && accrual != nil && !currentAccrual.Valid {
		_, err = transaction.ExecContext(
			ctx,
			`UPDATE users SET current_balance = current_balance + $1, updated_at = now() WHERE id = $2`,
			*accrual, userID,
		)
		if err != nil {
			return err
		}
	}

	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit failed: %w", err)
	}
	return nil
}

func (repository *OrderRepositorySQL) ClaimOrders(ctx context.Context, limit int, processingTimeout time.Duration) ([]OrderForProcessing, error) {
	rows, err := repository.database.QueryContext(
		ctx,
		`
		WITH picked AS (
			SELECT number
			FROM orders
			WHERE
				status = 'NEW'
				OR (
					status = 'PROCESSING'
				AND (
				  processing_started_at IS NULL
				  OR processing_started_at < (now() - $2::interval)
				
				))
			ORDER BY uploaded_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE orders o
		SET status = 'PROCESSING',
		    processing_started_at = now()
		FROM picked
		WHERE o.number = picked.number
		RETURNING o.number, o.user_id, o.status
		`,
		limit,
		processingTimeout.String(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []OrderForProcessing
	for rows.Next() {
		var item OrderForProcessing
		if err := rows.Scan(&item.Number, &item.UserID, &item.Status); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
