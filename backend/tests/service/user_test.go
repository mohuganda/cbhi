package service_test

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/service"
	"golang.org/x/crypto/bcrypt"
)

type userRepositoryStub struct {
	created   *model.User
	role      model.UserRole
	resetHash string
	resetBy   int64
}

func (s *userRepositoryStub) CreateWithRole(_ context.Context, user *model.User, role model.UserRole) (*model.User, error) {
	s.created = user
	s.role = role
	return user, nil
}

func (*userRepositoryStub) FindByUUID(context.Context, pgtype.UUID) (*model.User, error) {
	return nil, nil
}

func (*userRepositoryStub) List(context.Context, int64, model.ListQuery) ([]model.User, int64, error) {
	return []model.User{}, 0, nil
}

func (*userRepositoryStub) Update(_ context.Context, user *model.User) (*model.User, error) {
	return user, nil
}

func (*userRepositoryStub) Delete(context.Context, pgtype.UUID) error {
	return nil
}

func (s *userRepositoryStub) ResetPassword(_ context.Context, adminID int64, _ pgtype.UUID, hash, _ string) (int64, error) {
	s.resetHash, s.resetBy = hash, adminID
	return 2, nil
}

func TestUserServiceResetPasswordStoresOnlyAHashOfARandomPassword(t *testing.T) {
	repository := &userRepositoryStub{}
	users := service.NewUserService(repository)
	first, ended, err := users.ResetPassword(context.Background(), 7, pgtype.UUID{Valid: true}, "admin")
	if err != nil || ended != 2 || repository.resetBy != 7 {
		t.Fatalf("reset: %q %d %v by %d", first, ended, err, repository.resetBy)
	}
	if !regexp.MustCompile(`^[a-km-zA-HJ-NP-Z2-9]{4}-[a-km-zA-HJ-NP-Z2-9]{4}-[a-km-zA-HJ-NP-Z2-9]{4}$`).MatchString(first) {
		t.Fatalf("temporary password %q should be three groups of four unambiguous characters", first)
	}
	if repository.resetHash == first || bcrypt.CompareHashAndPassword([]byte(repository.resetHash), []byte(first)) != nil {
		t.Fatal("the repository must get a bcrypt hash of the returned password, never the password")
	}
	second, _, _ := users.ResetPassword(context.Background(), 7, pgtype.UUID{Valid: true}, "admin")
	if second == first {
		t.Fatal("each reset must generate a new password")
	}
}

func TestUserServiceCreateHashesPasswordAndNormalizesUser(t *testing.T) {
	t.Parallel()

	repository := &userRepositoryStub{}
	userService := service.NewUserService(repository)
	user := &model.User{
		OrganisationUnitID: 1,
		Username:           "  solema  ",
		Email:              "SOLEMA@EXAMPLE.COM ",
		Status:             " active ",
		CreatedBy:          " admin ",
	}

	created, err := userService.Create(context.Background(), user, "secret-password", model.UserRole{RoleName: " Administrator "})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if created.Username != "solema" || created.Email != "solema@example.com" {
		t.Fatalf("user was not normalized: %#v", created)
	}
	if !created.MustChangePassword {
		t.Fatal("new users must change their initial password")
	}
	if created.PasswordHash == "secret-password" || created.PasswordHash == "" {
		t.Fatal("password was not hashed")
	}
	if repository.role.RoleName != "Administrator" || repository.role.AssignedBy != "admin" {
		t.Fatalf("role assignment was not normalized: %#v", repository.role)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(created.PasswordHash), []byte("secret-password")); err != nil {
		t.Fatalf("stored hash does not match password: %v", err)
	}
}

func TestUserServiceCreateRejectsInvalidUser(t *testing.T) {
	t.Parallel()

	userService := service.NewUserService(&userRepositoryStub{})
	_, err := userService.Create(context.Background(), &model.User{
		Username:  "solema",
		Email:     "not-an-email",
		Status:    "active",
		CreatedBy: "admin",
	}, "secret-password", model.UserRole{RoleName: "Administrator"})

	if !errors.Is(err, service.ErrInvalidUser) {
		t.Fatalf("expected ErrInvalidUser, got %v", err)
	}
}

func TestUserServiceCreateRequiresPassword(t *testing.T) {
	t.Parallel()

	userService := service.NewUserService(&userRepositoryStub{})
	_, err := userService.Create(context.Background(), &model.User{
		Username:  "solema",
		Email:     "solema@example.com",
		Status:    "active",
		CreatedBy: "admin",
	}, " ", model.UserRole{RoleName: "Administrator"})

	if !errors.Is(err, service.ErrInvalidUser) {
		t.Fatalf("expected ErrInvalidUser, got %v", err)
	}
}

func TestUserServiceCreateRequiresRole(t *testing.T) {
	t.Parallel()

	userService := service.NewUserService(&userRepositoryStub{})
	_, err := userService.Create(context.Background(), &model.User{
		Username:  "solema",
		Email:     "solema@example.com",
		Status:    "active",
		CreatedBy: "admin",
	}, "secret-password", model.UserRole{})

	if !errors.Is(err, service.ErrInvalidUser) {
		t.Fatalf("expected ErrInvalidUser, got %v", err)
	}
}
