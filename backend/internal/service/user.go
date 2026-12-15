package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidUser = errors.New("invalid user")

type UserRepository interface {
	CreateWithRole(context.Context, *model.User, model.UserRole) (*model.User, error)
	FindByUUID(context.Context, pgtype.UUID) (*model.User, error)
	List(context.Context, int64, model.ListQuery) ([]model.User, int64, error)
	Update(context.Context, *model.User) (*model.User, error)
	Delete(context.Context, pgtype.UUID) error
}

type UserService struct {
	users UserRepository
}

func NewUserService(users UserRepository) *UserService {
	return &UserService{users: users}
}

func (s *UserService) Create(ctx context.Context, user *model.User, password string, role model.UserRole) (*model.User, error) {
	if user == nil {
		return nil, invalidUser("user is required")
	}

	normalizeUser(user) //ensure the supplied details are formatted as required
	if err := validateUser(user); err != nil {
		return nil, err
	} //checks that all the required fields are supplied
	if strings.TrimSpace(password) == "" {
		return nil, invalidUser("password is required")
	} //check if password is supplied
	if user.OrganisationUnitID <= 0 {
		return nil, invalidUser("organisation_unit_id is required and must be greater than zero")
	}
	role.RoleName = strings.TrimSpace(role.RoleName)
	if role.RoleName == "" {
		return nil, invalidUser("role_name is required")
	}
	if role.OrganizationID != nil && *role.OrganizationID <= 0 {
		return nil, invalidUser("organization_id must be greater than zero")
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash user password: %w", err)
	}
	user.PasswordHash = string(passwordHash)
	user.MustChangePassword = true

	role.AssignedBy = user.CreatedBy
	created, err := s.users.CreateWithRole(ctx, user, role)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return created, nil
}

func (s *UserService) GetByUUID(ctx context.Context, uuid pgtype.UUID) (*model.User, error) {
	user, err := s.users.FindByUUID(ctx, uuid)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	return user, nil
}

func (s *UserService) List(ctx context.Context, userID int64, query model.ListQuery) ([]model.User, int64, error) {
	users, total, err := s.users.List(ctx, userID, query)
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	return users, total, nil
}

func (s *UserService) Update(ctx context.Context, user *model.User) (*model.User, error) {
	if user == nil {
		return nil, invalidUser("user is required")
	}

	normalizeUser(user)
	if err := validateUser(user); err != nil {
		return nil, err
	}

	updated, err := s.users.Update(ctx, user)
	if err != nil {
		return nil, fmt.Errorf("update user: %w", err)
	}
	return updated, nil
}

func (s *UserService) Delete(ctx context.Context, uuid pgtype.UUID) error {
	if err := s.users.Delete(ctx, uuid); err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	return nil
}

func normalizeUser(user *model.User) {
	user.Username = strings.TrimSpace(user.Username)
	user.Email = strings.ToLower(strings.TrimSpace(user.Email))
	user.Status = strings.TrimSpace(user.Status)
	user.CreatedBy = strings.TrimSpace(user.CreatedBy)
}

func validateUser(user *model.User) error {
	switch {
	case user.Username == "":
		return invalidUser("username is required")
	case user.Email == "":
		return fieldError(ErrInvalidUser, "email", "email is required")
	case user.Status == "":
		return invalidUser("status is required")
	case user.CreatedBy == "":
		return invalidUser("created_by is required")
	}

	address, err := mail.ParseAddress(user.Email)
	if err != nil || address.Address != user.Email {
		return fieldError(ErrInvalidUser, "email", "email is invalid")
	}
	return nil
}

func invalidUser(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidUser, message)
}
