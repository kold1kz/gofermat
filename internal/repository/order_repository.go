// Package repository содержит реализации репозиториев для работы с заказами
// пользователей в системе лояльности «Гофермарт».
package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrOrderExistsForAnotherUser возвращается в случае, если номер заказа
// уже существует в системе и принадлежит другому пользователю.
var ErrOrderExistsForAnotherUser = errors.New("order already exists for another user")

// Order представляет заказ пользователя в системе лояльности.
//
// Используется для возврата данных через HTTP API и содержит:
// номер заказа, статус обработки, начисление (если есть)
// и время загрузки заказа пользователем.
type Order struct {
	// Number — номер заказа.
	Number string
	// Status — текущий статус обработки заказа (NEW, PROCESSING, INVALID, PROCESSED).
	Status string
	// Accrual — начисленные баллы (NULL, если начисление отсутствует).
	Accrual sql.NullFloat64
	// UploadedAt — время загрузки заказа пользователем.
	UploadedAt time.Time
}

// OrderRepository описывает интерфейс репозитория заказов.
//
// Отвечает за:
// - добавление новых заказов;
// - проверку принадлежности заказа пользователю;
// - получение списка заказов пользователя.
type OrderRepository interface {
	// TryCreateOrder пытается создать новый заказ.
	//
	// Возможные варианты результата:
	// - created = true — заказ успешно создан;
	// - alreadyOwned = true — заказ уже существует и принадлежит этому пользователю;
	// - ErrOrderExistsForAnotherUser — заказ принадлежит другому пользователю.
	TryCreateOrder(
		ctx context.Context,
		userID int64,
		orderNumber string,
		initialStatus string,
	) (created bool, alreadyOwned bool, err error)

	// ListOrdersByUser возвращает список заказов пользователя,
	// отсортированных по времени загрузки (от новых к старым).
	ListOrdersByUser(ctx context.Context, userID int64) ([]Order, error)
}

// OrderRepositorySQL — SQL-реализация репозитория заказов.
type OrderRepositorySQL struct {
	database *sql.DB
}

// NewOrderRepositorySQL создаёт новый экземпляр SQL-репозитория заказов.
func NewOrderRepositorySQL(database *sql.DB) *OrderRepositorySQL {
	return &OrderRepositorySQL{database: database}
}

// TryCreateOrder пытается добавить заказ в БД.
//
// Используется UPSERT-подобная логика:
// - выполняется INSERT с ON CONFLICT DO NOTHING;
// - если вставка успешна — заказ новый;
// - если конфликт — определяется, кому принадлежит заказ.
//
// Метод гарантирует:
// - заказ может быть принят повторно тем же пользователем;
// - заказ не может быть принят другим пользователем.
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

	// Заказ успешно вставлен — новый заказ.
	if insertError == nil {
		return true, false, nil
	}

	// Ошибка, отличная от отсутствия строк, — ошибка БД.
	if !errors.Is(insertError, sql.ErrNoRows) {
		return false, false, insertError
	}

	// Заказ уже существует — проверяем владельца.
	var existingUserID int64
	selectError := repository.database.QueryRowContext(
		ctx,
		`SELECT user_id FROM orders WHERE number=$1`,
		orderNumber,
	).Scan(&existingUserID)
	if selectError != nil {
		return false, false, selectError
	}

	// Заказ уже был загружен этим же пользователем.
	if existingUserID == userID {
		return false, true, nil
	}

	// Заказ принадлежит другому пользователю.
	return false, false, ErrOrderExistsForAnotherUser
}

// ListOrdersByUser возвращает список заказов пользователя.
//
// Заказы сортируются по времени загрузки в порядке убывания
// (сначала самые новые).
func (repository *OrderRepositorySQL) ListOrdersByUser(
	ctx context.Context,
	userID int64,
) ([]Order, error) {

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
		if err := rows.Scan(
			&order.Number,
			&order.Status,
			&order.Accrual,
			&order.UploadedAt,
		); err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return orders, nil
}
