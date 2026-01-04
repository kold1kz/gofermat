// Package repository содержит реализации репозиториев для работы с заказами и их
// обработкой (выборка на обработку, фиксация результата начисления и т. д.).
//
// Этот файл отвечает за функциональность, необходимую воркеру начислений:
// - "захват" заказов в обработку (ClaimOrders / ClaimNewOrders);
// - транзакционное применение результата расчёта (ApplyAccrualResultTx).
package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// OrderForProcessing — минимальный набор данных о заказе, который нужен воркеру
// для последующей проверки/обработки во внешнем сервисе начислений.
type OrderForProcessing struct {
	// Number — номер заказа.
	Number string
	// UserID — идентификатор пользователя, которому принадлежит заказ.
	UserID int64
	// Status — текущий статус заказа в системе лояльности.
	Status string
}

// OrderProcessingRepository описывает операции, необходимые воркеру начислений.
// Эти методы работают с БД и не содержат бизнес-логики.
type OrderProcessingRepository interface {
	// ClaimOrders выбирает из БД пакет заказов для обработки и помечает их
	// как PROCESSING, чтобы другие воркеры не взяли те же записи.
	//
	// processingTimeout используется для повторного "захвата" заказов,
	// которые зависли в PROCESSING дольше заданного времени.
	ClaimOrders(
		ctx context.Context,
		limit int,
		processingTimeout time.Duration,
	) ([]OrderForProcessing, error)

	// ApplyAccrualResultTx транзакционно применяет результат проверки заказа:
	// обновляет статус и начисление (accrual), а при необходимости увеличивает
	// баланс пользователя.
	//
	// Важно: метод должен быть идемпотентным в части начисления — повторное
	// применение результата для уже обработанного заказа не должно увеличивать
	// баланс повторно.
	ApplyAccrualResultTx(
		ctx context.Context,
		orderNumber string,
		newStatus string,
		accrual *float64,
	) error
}

// ClaimNewOrders выбирает из БД новые заказы со статусом NEW и переводит их в
// статус PROCESSING. Использует SELECT ... FOR UPDATE SKIP LOCKED для безопасной
// конкурентной обработки несколькими воркерами.
//
// Примечание: если в проекте используется ClaimOrders (с TTL для PROCESSING),
// то ClaimNewOrders можно считать упрощённой версией без обработки "зависших"
// заказов.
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

// ApplyAccrualResultTx применяет результат начисления в рамках транзакции.
//
// Алгоритм:
//  1. Блокирует запись заказа (FOR UPDATE) и читает текущее состояние.
//  2. Если заказ уже в финальном статусе (INVALID/PROCESSED) — коммит и выход.
//  3. Обновляет статус и accrual заказа.
//  4. Если новый статус PROCESSED и accrual задан и ранее начисления не было,
//     увеличивает current_balance пользователя.
//
// Таким образом защищаемся от двойного начисления при повторной обработке.
func (repository *OrderRepositorySQL) ApplyAccrualResultTx(
	ctx context.Context,
	orderNumber string,
	newStatus string,
	accrual *float64,
) error {

	transaction, err := repository.database.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	// Откатываем транзакцию, если Commit не будет выполнен.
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

	// Финальные статусы: повторная обработка не должна менять баланс.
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

	// Начисляем баланс только один раз: если раньше accrual был NULL.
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

// ClaimOrders выбирает из БД пакет заказов для обработки и переводит их в PROCESSING.
//
// В выборку попадают:
//   - NEW заказы;
//   - PROCESSING заказы, которые "зависли" дольше processingTimeout
//     (или у которых processing_started_at не был выставлен).
//
// Для конкурентной безопасной обработки используется FOR UPDATE SKIP LOCKED,
// благодаря чему несколько воркеров не возьмут один и тот же заказ.
func (repository *OrderRepositorySQL) ClaimOrders(
	ctx context.Context,
	limit int,
	processingTimeout time.Duration,
) ([]OrderForProcessing, error) {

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
