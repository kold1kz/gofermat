// Package service содержит бизнес-логику системы лояльности «Гофермарт».
package service

// IsValidLuhn проверяет корректность номера заказа с использованием алгоритма Луна.
//
// Алгоритм Луна применяется для проверки последовательности цифр
// и позволяет выявить большинство ошибок ввода.
//
// Функция возвращает false, если:
//   - строка пуста;
//   - содержит символы, отличные от цифр;
//   - не проходит проверку по алгоритму Луна.
//
// Используется при:
//   - загрузке номера заказа пользователем;
//   - списании баллов лояльности.
func IsValidLuhn(number string) bool {
	if number == "" {
		return false
	}

	sum := 0
	shouldDouble := false

	for i := len(number) - 1; i >= 0; i-- {
		digit := number[i]
		if digit < '0' || digit > '9' {
			return false
		}

		value := int(digit - '0')
		if shouldDouble {
			value *= 2
			if value > 9 {
				value -= 9
			}
		}

		sum += value
		shouldDouble = !shouldDouble
	}

	return sum%10 == 0
}
