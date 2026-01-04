// Package service содержит бизнес-логику системы лояльности «Гофермарт».
package service

import (
	"context"

	"github.com/kold1kz/gofermat/internal/auth"
	"github.com/kold1kz/gofermat/internal/repository"
)

// UserService реализует бизнес-логику работы с пользователями.
//
// Отвечает за:
//   - регистрацию пользователей;
//   - аутентификацию пользователей;
//   - взаимодействие с репозиторием пользователей;
//   - хеширование и проверку паролей.
type UserService struct {
	userRepository repository.UserRepository
}

// NewUserService создаёт новый экземпляр UserService.
//
// userRepository — репозиторий для работы с пользователями в хранилище данных.
func NewUserService(userRepository repository.UserRepository) *UserService {
	return &UserService{userRepository: userRepository}
}

// Register регистрирует нового пользователя в системе.
//
// Выполняемые шаги:
//   - хеширование пароля пользователя;
//   - сохранение пользователя в хранилище;
//
// Возвращает:
//   - идентификатор нового пользователя;
//   - ошибку, если логин уже занят или произошла внутренняя ошибка.
func (service *UserService) Register(
	ctx context.Context,
	login string,
	password string,
) (int64, error) {

	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return 0, err
	}

	return service.userRepository.Create(ctx, login, passwordHash)
}

// Authenticate выполняет аутентификацию пользователя по логину и паролю.
//
// Выполняемые шаги:
//   - поиск пользователя по логину;
//   - проверка соответствия переданного пароля сохранённому хешу.
//
// Возвращает:
//   - объект пользователя;
//   - флаг успешной аутентификации;
//   - ошибку при сбое доступа к хранилищу.
func (service *UserService) Authenticate(
	ctx context.Context,
	login string,
	password string,
) (repository.User, bool, error) {

	user, err := service.userRepository.GetByLogin(ctx, login)
	if err != nil {
		return repository.User{}, false, err
	}

	if !auth.CheckPassword(user.PasswordHash, password) {
		return repository.User{}, false, nil
	}

	return user, true, nil
}
