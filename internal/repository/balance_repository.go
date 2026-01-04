// Package repository содержит реализации репозиториев для работы с балансом
// пользователя и операциями списания баллов лояльности.
//
// Репозиторий отвечает исключительно за работу с БД и не содержит бизнес-логики.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrInsufficientFunds возвращается при попытке списания суммы,
// превышающей текущий баланс пользователя.
var ErrInsufficientFunds = errors.New("insufficient funds")

// Balance описывает текущее состояние баланса пользователя.
//
// Current   — доступные к использованию баллы лояльности.
// Withdrawn — суммарное количество баллов, списанных за всё время.
type Balance struct {
	Current   float64
	Withdrawn float64
}

// Withdrawal описывает факт списания баллов лояльности.
//
// Order       — номер заказа, в счёт которого произведено списание.
// Sum         — сумма списанных баллов.
// ProcessedAt — дата и время выполнения операции списания.
type Withdrawal struct {
	Order       string
	Sum         float64
	ProcessedAt time.Time
}

// BalanceRepository определяет интерфейс работы с балансом пользователя.
//
// Используется сервисным слоем и позволяет абстрагироваться
// от конкретной реализации хранилища данных.
type BalanceRepository interface {
	// GetBalance возвращает текущий баланс и сумму списаний пользователя.
	GetBalance(ctx context.Context, userID int64) (Balance, error)

	// Withdraw выполняет списание баллов с баланса пользователя
	// в счёт оплаты заказа.
	Withdraw(ctx context.Context, userID int64, orderNumber string, amount float64) error

	// ListWithdrawals возвращает список всех операций списания пользователя,
	// отсортированных по времени (от новых к старым).
	ListWithdrawals(ctx context.Context, userID int64) ([]Withdrawal, error)
}

// BalanceRepositorySQL — реализация BalanceRepository,
// использующая PostgreSQL в качестве хранилища данных.
type BalanceRepositorySQL struct {
	database *sql.DB
}

// NewBalanceRepositorySQL создаёт новый экземпляр BalanceRepositorySQL.
func NewBalanceRepositorySQL(database *sql.DB) *BalanceRepositorySQL {
	return &BalanceRepositorySQL{database: database}
}

// GetBalance возвращает текущий баланс пользователя.
//
// Метод выполняет простой SELECT без транзакции, так как данные
// используются только для чтения.
func (repository *BalanceRepositorySQL) GetBalance(ctx context.Context, userID int64) (Balance, error) {
	var result Balance

	err := repository.database.QueryRowContext(
		ctx,
		`SELECT current_balance, withdrawn_total FROM users WHERE id=$1`,
		userID,
	).Scan(&result.Current, &result.Withdrawn)

	return result, err
}

// Withdraw выполняет списание баллов с баланса пользователя.
//
// Операция выполняется в транзакции и включает:
//  1. Блокировку строки пользователя (FOR UPDATE);
//  2. Проверку достаточности средств;
//  3. Добавление записи о списании;
//  4. Обновление баланса пользователя.
//
// В случае недостатка средств возвращается ErrInsufficientFunds.
// При любой ошибке транзакция откатывается.
func (repository *BalanceRepositorySQL) Withdraw(
	ctx context.Context,
	userID int64,
	orderNumber string,
	amount float64,
) error {

	transaction, err := repository.database.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	// Гарантируем откат транзакции, если Commit не будет вызван.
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

	// Проверка достаточности средств.
	if currentBalance < amount {
		return ErrInsufficientFunds
	}

	// Регистрируем факт списания.
	_, err = transaction.ExecContext(
		ctx,
		`INSERT INTO withdrawals(user_id, order_number, amount, processed_at)
		 VALUES ($1, $2, $3, now())`,
		userID, orderNumber, amount,
	)
	if err != nil {
		return err
	}

	// Обновляем баланс пользователя.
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

	// Фиксируем транзакцию.
	return transaction.Commit()
}

// ListWithdrawals возвращает список всех операций списания пользователя.
//
// Результат отсортирован по времени обработки (от новых к старым).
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
