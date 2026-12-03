package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

var ErrAuthenticationFailed = errors.New("invalid username/email or password")

type AuthRepository interface {
	ListActivePrivilegeCodes(context.Context, int64) ([]string, error)
	FindUserByIdentifier(context.Context, string) (*model.User, error)
	ListActiveRoleCodes(context.Context, int64) ([]string, error)
}

type AuthService struct {
	users  AuthRepository
	tokens *TokenManager
}

func NewAuthService(users AuthRepository, tokens *TokenManager) *AuthService {
	return &AuthService{users: users, tokens: tokens}
}

func (s *AuthService) Login(ctx context.Context, identifier, password string) (*model.LoginResult, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" || password == "" {
		return nil, ErrAuthenticationFailed
	}
	user, err := s.users.FindUserByIdentifier(ctx, identifier)
	if errors.Is(err, repository.ErrInvalidCredentials) {
		return nil, ErrAuthenticationFailed
	}
	if err != nil {
		return nil, fmt.Errorf("authenticate user: %w", err)
	}
	if !user.IsActive || !strings.EqualFold(user.Status, "active") ||
		bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, ErrAuthenticationFailed
	}
	roles, err := s.users.ListActiveRoleCodes(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("load user roles: %w", err)
	}
	principal := model.Principal{
		UserID: user.ID, UserUUID: formatUUID(user.UUID.Bytes),
		Username: user.Username, Roles: roles,
		FirstName: stringValue(user.FirstName), LastName: stringValue(user.LastName),
	}
	token, err := s.tokens.Issue(principal)
	if err != nil {
		return nil, err
	}
	// Loaded after the token is issued: privileges are returned to the client
	// but never carried in the token.
	if principal.Privileges, err = s.users.ListActivePrivilegeCodes(ctx, user.ID); err != nil {
		return nil, fmt.Errorf("load user privileges: %w", err)
	}
	return &model.LoginResult{
		AccessToken: token, TokenType: "Bearer",
		ExpiresIn: int64(s.tokens.TTL().Seconds()), User: principal,
	}, nil
}

// Refresh issues a new access token for an already authenticated principal.
// The account and its active roles are reloaded so that deactivated users
// cannot keep renewing a session and role changes take effect on renewal.
func (s *AuthService) Refresh(ctx context.Context, principal model.Principal) (*model.LoginResult, error) {
	user, err := s.users.FindUserByIdentifier(ctx, principal.Username)
	if errors.Is(err, repository.ErrInvalidCredentials) {
		return nil, ErrAuthenticationFailed
	}
	if err != nil {
		return nil, fmt.Errorf("find account: %w", err)
	}
	if user.ID != principal.UserID || !user.IsActive || !strings.EqualFold(user.Status, "active") {
		return nil, ErrAuthenticationFailed
	}
	roles, err := s.users.ListActiveRoleCodes(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("load user roles: %w", err)
	}
	refreshed := model.Principal{
		UserID: user.ID, UserUUID: formatUUID(user.UUID.Bytes),
		Username: user.Username, Roles: roles,
		FirstName: stringValue(user.FirstName), LastName: stringValue(user.LastName),
	}
	token, err := s.tokens.Issue(refreshed)
	if err != nil {
		return nil, err
	}
	// Loaded after the token is issued: privileges are returned to the client
	// but never carried in the token.
	if refreshed.Privileges, err = s.users.ListActivePrivilegeCodes(ctx, user.ID); err != nil {
		return nil, fmt.Errorf("load user privileges: %w", err)
	}
	return &model.LoginResult{
		AccessToken: token, TokenType: "Bearer",
		ExpiresIn: int64(s.tokens.TTL().Seconds()), User: refreshed,
	}, nil
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func formatUUID(value [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[0:4], value[4:6], value[6:8], value[8:10], value[10:16])
}

var ErrInvalidPassword = errors.New("new password must contain between 8 and 72 bytes and differ from your current password")

func (s *AuthService) ChangePassword(ctx context.Context, principal model.Principal, currentPassword, newPassword string) error {
	if len(newPassword) < 8 || len(newPassword) > 72 || newPassword == currentPassword {
		return ErrInvalidPassword
	}
	user, err := s.users.FindUserByIdentifier(ctx, principal.Username)
	if errors.Is(err, repository.ErrInvalidCredentials) {
		return ErrAuthenticationFailed
	}
	if err != nil {
		return fmt.Errorf("find account: %w", err)
	}
	if user.ID != principal.UserID || !user.IsActive || !strings.EqualFold(user.Status, "active") || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)) != nil {
		return ErrAuthenticationFailed
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	writer, ok := s.users.(interface {
		ChangePassword(context.Context, int64, string, string, string) error
	})
	if !ok {
		return errors.New("password updates are unavailable")
	}
	err = writer.ChangePassword(ctx, user.ID, user.PasswordHash, string(hash), principal.Username)
	if errors.Is(err, repository.ErrInvalidCredentials) {
		return ErrAuthenticationFailed
	}
	return err
}
