package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kold1kz/gofermat/internal/auth"
	"github.com/kold1kz/gofermat/internal/repository"
)

// ---- mock repository ----

type mockUserRepository struct {
	createFn   func(ctx context.Context, login string, passwordHash string) (int64, error)
	getByLogin func(ctx context.Context, login string) (repository.User, error)
}

func (m *mockUserRepository) Create(ctx context.Context, login string, passwordHash string) (int64, error) {
	return m.createFn(ctx, login, passwordHash)
}

func (m *mockUserRepository) GetByLogin(ctx context.Context, login string) (repository.User, error) {
	return m.getByLogin(ctx, login)
}

// ---- tests ----

func TestNewUserService(t *testing.T) {
	repo := &mockUserRepository{}
	svc := NewUserService(repo)
	if svc == nil {
		t.Fatal("expected non-nil service")
	}
}

func TestUserService_Register_OK(t *testing.T) {
	ctx := context.Background()

	repo := &mockUserRepository{
		createFn: func(ctx context.Context, login string, passwordHash string) (int64, error) {
			if login != "test" {
				t.Fatalf("expected login=test, got %s", login)
			}
			// проверим, что хэш не пустой и это не исходный пароль
			if passwordHash == "" || passwordHash == "pass" {
				t.Fatalf("expected bcrypt hash, got %q", passwordHash)
			}
			return 10, nil
		},
	}

	svc := NewUserService(repo)

	userID, err := svc.Register(ctx, "test", "pass")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if userID != 10 {
		t.Fatalf("expected userID=10, got %d", userID)
	}
}

func TestUserService_Register_LoginTaken(t *testing.T) {
	ctx := context.Background()

	repo := &mockUserRepository{
		createFn: func(ctx context.Context, login string, passwordHash string) (int64, error) {
			return 0, repository.ErrLoginTaken
		},
	}

	svc := NewUserService(repo)

	_, err := svc.Register(ctx, "test", "pass")
	if !errors.Is(err, repository.ErrLoginTaken) {
		t.Fatalf("expected ErrLoginTaken, got %v", err)
	}
}

func TestUserService_Authenticate_OK(t *testing.T) {
	ctx := context.Background()

	hash, err := auth.HashPassword("pass")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	repo := &mockUserRepository{
		getByLogin: func(ctx context.Context, login string) (repository.User, error) {
			return repository.User{
				ID:           7,
				Login:        "test",
				PasswordHash: hash,
			}, nil
		},
	}

	svc := NewUserService(repo)

	user, ok, err := svc.Authenticate(ctx, "test", "pass")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if user.ID != 7 || user.Login != "test" {
		t.Fatalf("unexpected user: %+v", user)
	}
}

func TestUserService_Authenticate_WrongPassword(t *testing.T) {
	ctx := context.Background()

	hash, err := auth.HashPassword("pass")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	repo := &mockUserRepository{
		getByLogin: func(ctx context.Context, login string) (repository.User, error) {
			return repository.User{
				ID:           7,
				Login:        "test",
				PasswordHash: hash,
			}, nil
		},
	}

	svc := NewUserService(repo)

	_, ok, err := svc.Authenticate(ctx, "test", "WRONG")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if ok {
		t.Fatalf("expected ok=false")
	}
}

func TestUserService_Authenticate_RepoError(t *testing.T) {
	ctx := context.Background()

	repo := &mockUserRepository{
		getByLogin: func(ctx context.Context, login string) (repository.User, error) {
			return repository.User{}, errors.New("db down")
		},
	}

	svc := NewUserService(repo)

	_, ok, err := svc.Authenticate(ctx, "test", "pass")
	if err == nil {
		t.Fatalf("expected error")
	}
	if ok {
		t.Fatalf("expected ok=false")
	}
}
