package service

import (
	"context"

	"github.com/kold1kz/gofermat/internal/auth"
	"github.com/kold1kz/gofermat/internal/repository"
)

type UserService struct {
	userRepository repository.UserRepository
}

func NewUserService(userRepository repository.UserRepository) *UserService {
	return &UserService{userRepository: userRepository}
}

func (service *UserService) Register(ctx context.Context, login string, password string) (int64, error) {
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return 0, err
	}
	return service.userRepository.Create(ctx, login, passwordHash)
}

func (service *UserService) Authenticate(ctx context.Context, login string, password string) (repository.User, bool, error) {
	user, err := service.userRepository.GetByLogin(ctx, login)
	if err != nil {
		return repository.User{}, false, err
	}
	if !auth.CheckPassword(user.PasswordHash, password) {
		return repository.User{}, false, nil
	}
	return user, true, nil
}
