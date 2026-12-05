package user

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"bank-queue/internal/domain"
	"bank-queue/internal/model"
)

func TestRegister(t *testing.T) {
	tests := []struct {
		name     string
		username string
		password string
		wantErr  error
	}{
		{name: "valid", username: "alice_01", password: "password123", wantErr: nil},
		{name: "short username", username: "ab", password: "password123", wantErr: domain.ErrInvalidInput},
		{name: "bad username", username: "alice!", password: "password123", wantErr: domain.ErrInvalidInput},
		{name: "short password", username: "alice_02", password: "1234567", wantErr: domain.ErrInvalidInput},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeRepository()
			service := NewService(repo)

			user, err := service.Register(context.Background(), RegisterRequest{
				Username: tt.username,
				Password: tt.password,
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Register() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if user == nil {
				t.Fatal("Register() returned nil user")
			}
			if user.PasswordHash == tt.password {
				t.Fatal("Register() stored plain password")
			}
			if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(tt.password)); err != nil {
				t.Fatalf("stored hash cannot verify password: %v", err)
			}
			if user.Role != domain.RoleNormal || user.Status != domain.StatusActive {
				t.Fatalf("Register() role = %s status = %s", user.Role, user.Status)
			}
		})
	}
}

func TestRegisterDuplicate(t *testing.T) {
	repo := newFakeRepository()
	service := NewService(repo)
	req := RegisterRequest{Username: "alice_01", Password: "password123"}

	if _, err := service.Register(context.Background(), req); err != nil {
		t.Fatalf("first Register() error = %v", err)
	}
	if _, err := service.Register(context.Background(), req); !errors.Is(err, domain.ErrUsernameTaken) {
		t.Fatalf("second Register() error = %v, want ErrUsernameTaken", err)
	}
}

func TestLogin(t *testing.T) {
	password := "password123"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword() error = %v", err)
	}

	tests := []struct {
		name     string
		username string
		password string
		status   string
		wantErr  error
	}{
		{name: "valid", username: "alice_01", password: password, status: domain.StatusActive, wantErr: nil},
		{name: "wrong password", username: "alice_01", password: "wrongpass", status: domain.StatusActive, wantErr: domain.ErrInvalidCredentials},
		{name: "unknown user", username: "unknown_01", password: password, status: domain.StatusActive, wantErr: domain.ErrInvalidCredentials},
		{name: "disabled", username: "alice_01", password: password, status: domain.StatusDisabled, wantErr: domain.ErrUserDisabled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeRepository()
			repo.seed("alice_01", string(hash), tt.status)
			service := NewService(repo)

			user, err := service.Login(context.Background(), LoginRequest{
				Username: tt.username,
				Password: tt.password,
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Login() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && user == nil {
				t.Fatal("Login() returned nil user")
			}
		})
	}
}

type fakeRepository struct {
	users  map[string]*model.User
	byID   map[uint]*model.User
	nextID uint
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		users: make(map[string]*model.User),
		byID:  make(map[uint]*model.User),
	}
}

func (r *fakeRepository) seed(username, hash, status string) {
	r.nextID++
	user := &model.User{
		ID:           r.nextID,
		Username:     username,
		PasswordHash: hash,
		Role:         domain.RoleNormal,
		Status:       status,
	}
	r.users[username] = user
	r.byID[user.ID] = user
}

func (r *fakeRepository) Create(_ context.Context, user *model.User) error {
	if _, ok := r.users[user.Username]; ok {
		return domain.ErrUsernameTaken
	}
	r.nextID++
	user.ID = r.nextID
	r.users[user.Username] = user
	r.byID[user.ID] = user
	return nil
}

func (r *fakeRepository) FindByUsername(_ context.Context, username string) (*model.User, error) {
	return r.users[username], nil
}

func (r *fakeRepository) FindByID(_ context.Context, id uint) (*model.User, error) {
	return r.byID[id], nil
}
