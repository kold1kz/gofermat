// Package service содержит бизнес-логику системы лояльности «Гофермарт».
package service

import "errors"

// ErrInvalidOrderNumber возвращается, если номер заказа имеет некорректный формат.
//
// Используется при:
//   - загрузке номера заказа;
//   - списании баллов;
//
// В качестве проверки может применяться алгоритм Луна.
var ErrInvalidOrderNumber = errors.New("invalid order number")

// ErrInvalidAmount возвращается, если сумма списания баллов некорректна.
//
// Ошибка возникает, если сумма:
//   - меньше либо равна нулю;
//   - не может быть использована для списания.
var ErrInvalidAmount = errors.New("invalid amount")
