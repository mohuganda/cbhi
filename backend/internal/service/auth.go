package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

var ErrAuthenticationFailed = errors.New("invalid username/email or password")

// SessionActiveError reports the open session that blocks a sign-in.
type SessionActiveError struct{ Session model.ActiveSession }

func (e *SessionActiveError) Error() string {
	return "this account is already signed in on another device"
}

type AuthRepository interface {
	FindUserByIdentifier(context.Context, string) (*model.User, error)
	ListActiveRoleCodes(context.Context, int64) ([]string, error)
	ListActivePrivilegeCodes(context.Context, int64) ([]string, error)
	CreateSession(ctx context.Context, userID int64, expiresAt time.Time, userAgent string, idle time.Duration, replace bool) (string, *model.ActiveSession, error)
	SessionExpiry(context.Context, int64, string) (time.Time, bool, error)
	RevokeSessions(ctx context.Context, userID int64, sessionID string, exceptSession bool, revokedBy int64, reason string) (int64, error)
}

type AuthService struct {
	users  AuthRepository
	tokens *TokenManager
}

func NewAuthService(users AuthRepository, tokens *TokenManager) *AuthService {
	return &AuthService{users: users, tokens: tokens}
}

// Login signs a user in. If the account has a session in use elsewhere it returns
// SessionActiveError, unless the request asks to replace that session.
func (s *AuthService) Login(ctx context.Context, request model.LoginRequest) (*model.LoginResult, error) {
	identifier, password := strings.TrimSpace(request.Identifier), request.Password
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
	// Returned so the app can show what the user may do; never put in the token.
	privileges, err := s.users.ListActivePrivilegeCodes(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("load user privileges: %w", err)
	}
	principal := model.Principal{
		UserID: user.ID, UserUUID: formatUUID(user.UUID.Bytes),
		Username: user.Username, Roles: roles, Privileges: privileges,
		FirstName: stringValue(user.FirstName), LastName: stringValue(user.LastName),
		SessionExpiresAt: s.tokens.now().Add(s.tokens.sessionMaxAge),
	}
	// A session whose token lapsed without renewal is idle and does not block.
	sessionID, active, err := s.users.CreateSession(ctx, user.ID, principal.SessionExpiresAt, request.UserAgent, s.tokens.TTL(), request.ReplaceSession)
	if err != nil {
		return nil, err
	}
	if active != nil {
		active.Device = describeDevice(active.UserAgent)
		return nil, &SessionActiveError{Session: *active}
	}
	principal.SessionID = sessionID
	token, err := s.tokens.Issue(principal)
	if err != nil {
		return nil, err
	}
	return &model.LoginResult{
		AccessToken: token, TokenType: "Bearer",
		ExpiresIn: s.tokens.expiresIn(principal.SessionExpiresAt), User: principal,
	}, nil
}

// Refresh issues a new access token for an already authenticated principal.
// The account and its active roles are reloaded so that deactivated users
// cannot keep renewing a session and role changes take effect on renewal.
// The new token keeps the session, so it never outlives the sign-in.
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
	sessionExpiresAt, active, err := s.users.SessionExpiry(ctx, user.ID, principal.SessionID)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, ErrAuthenticationFailed
	}
	roles, err := s.users.ListActiveRoleCodes(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("load user roles: %w", err)
	}
	// Returned so the app can show what the user may do; never put in the token.
	privileges, err := s.users.ListActivePrivilegeCodes(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("load user privileges: %w", err)
	}
	refreshed := model.Principal{
		UserID: user.ID, UserUUID: formatUUID(user.UUID.Bytes),
		Username: user.Username, Roles: roles, Privileges: privileges,
		FirstName: stringValue(user.FirstName), LastName: stringValue(user.LastName),
		SessionID: principal.SessionID, SessionExpiresAt: sessionExpiresAt,
	}
	token, err := s.tokens.Issue(refreshed)
	if err != nil {
		return nil, err
	}
	return &model.LoginResult{
		AccessToken: token, TokenType: "Bearer",
		ExpiresIn: s.tokens.expiresIn(sessionExpiresAt), User: refreshed,
	}, nil
}

// describeDevice names the browser and system in a user agent, e.g. "Chrome on Windows".
func describeDevice(userAgent string) string {
	browser := "Unknown browser"
	for _, b := range [][2]string{{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}} {
		if strings.Contains(userAgent, b[0]) {
			browser = b[1]
			break
		}
	}
	for _, o := range [][2]string{{"Windows", "Windows"}, {"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Mac OS X", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"}} {
		if strings.Contains(userAgent, o[0]) {
			return browser + " on " + o[1]
		}
	}
	return browser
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
	if err != nil {
		return err
	}
	// Sign out everywhere else; the session that changed the password stays.
	_, err = s.users.RevokeSessions(ctx, user.ID, principal.SessionID, true, user.ID, "password_changed")
	return err
}

// Logout ends the caller's current session.
func (s *AuthService) Logout(ctx context.Context, principal model.Principal) error {
	if principal.SessionID == "" {
		return nil
	}
	_, err := s.users.RevokeSessions(ctx, principal.UserID, principal.SessionID, false, principal.UserID, "logout")
	return err
}
