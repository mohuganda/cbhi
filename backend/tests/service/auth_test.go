package service_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/service"
	"golang.org/x/crypto/bcrypt"
)

type authRepositoryStub struct {
	user          *model.User
	roles         []string
	privileges    []string
	sessionEnded  bool
	sessionExpiry time.Time
	created       time.Time
	revoked       []revokeCall
	open          *model.ActiveSession
	replace       bool
	userAgent     string
}

type revokeCall struct {
	userID, by int64
	session    string
	except     bool
	reason     string
}

func (s *authRepositoryStub) ListActivePrivilegeCodes(context.Context, int64) ([]string, error) {
	return s.privileges, nil
}

func (s *authRepositoryStub) CreateSession(_ context.Context, _ int64, expiresAt time.Time, userAgent string, _ time.Duration, replace bool) (string, *model.ActiveSession, error) {
	s.replace, s.userAgent = replace, userAgent
	if s.open != nil && !replace {
		return "", s.open, nil
	}
	s.created = expiresAt
	return "session-1", nil, nil
}

func (s *authRepositoryStub) SessionExpiry(context.Context, int64, string) (time.Time, bool, error) {
	if s.sessionEnded {
		return time.Time{}, false, nil
	}
	if s.sessionExpiry.IsZero() {
		return time.Now().Add(24 * time.Hour), true, nil
	}
	return s.sessionExpiry, true, nil
}

func (s *authRepositoryStub) RevokeSessions(_ context.Context, userID int64, session string, except bool, by int64, reason string) (int64, error) {
	s.revoked = append(s.revoked, revokeCall{userID, by, session, except, reason})
	return 1, nil
}

func (s *authRepositoryStub) FindUserByIdentifier(context.Context, string) (*model.User, error) {
	return s.user, nil
}
func (s *authRepositoryStub) ListActiveRoleCodes(context.Context, int64) ([]string, error) {
	return s.roles, nil
}

func TestAuthServiceLogin(t *testing.T) {
	t.Parallel()
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	firstName, lastName := "Isaac", "Akileng"
	repository := &authRepositoryStub{
		user:  &model.User{ID: 7, UUID: pgtype.UUID{Bytes: [16]byte{1, 2, 3}, Valid: true}, Username: "admin", FirstName: &firstName, LastName: &lastName, PasswordHash: string(hash), Status: "active", IsActive: true},
		roles: []string{"Administrator"}, privileges: []string{"MEMBER_VIEW", "USER_VIEW"},
	}
	auth := service.NewAuthService(repository, service.NewTokenManager("01234567890123456789012345678901", 15*time.Minute))

	result, err := auth.Login(context.Background(), model.LoginRequest{Identifier: "admin", Password: "correct-password"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if !reflect.DeepEqual(result.User.Privileges, []string{"MEMBER_VIEW", "USER_VIEW"}) {
		t.Fatalf("login should return the privileges: %v", result.User.Privileges)
	}
	// They are for the app only; access is checked against the database on every request.
	if verified, err := service.NewTokenManager("01234567890123456789012345678901", 15*time.Minute).Verify(result.AccessToken); err != nil || verified.Privileges != nil {
		t.Fatalf("the token must not carry privileges: %v %v", verified.Privileges, err)
	}
	if result.AccessToken == "" || result.User.UserID != 7 || len(result.User.Roles) != 1 {
		t.Fatalf("unexpected login result: %#v", result)
	}
	if result.User.FirstName != "Isaac" || result.User.LastName != "Akileng" {
		t.Fatalf("expected display names in login result, got %q %q", result.User.FirstName, result.User.LastName)
	}
}

func TestAuthServiceRejectsWrongPassword(t *testing.T) {
	t.Parallel()
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	auth := service.NewAuthService(&authRepositoryStub{user: &model.User{
		ID: 7, Username: "admin", PasswordHash: string(hash), Status: "active", IsActive: true,
	}}, service.NewTokenManager("01234567890123456789012345678901", time.Minute))
	_, err := auth.Login(context.Background(), model.LoginRequest{Identifier: "admin", Password: "wrong-password"})
	if !errors.Is(err, service.ErrAuthenticationFailed) {
		t.Fatalf("expected authentication failure, got %v", err)
	}
}

func TestTokenManagerRejectsTamperedToken(t *testing.T) {
	t.Parallel()
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	token, err := tokens.Issue(model.Principal{UserID: 1, UserUUID: "uuid", Username: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = tokens.Verify(token + "tampered")
	if !errors.Is(err, service.ErrInvalidToken) {
		t.Fatalf("expected invalid token, got %v", err)
	}
}

type passwordRepositoryStub struct {
	authRepositoryStub
	savedHash string
}

func (s *passwordRepositoryStub) ChangePassword(_ context.Context, id int64, previousHash, nextHash, username string) error {
	if id != s.user.ID || previousHash != s.user.PasswordHash || username != s.user.Username {
		return errors.New("incorrect account update")
	}
	s.savedHash = nextHash
	return nil
}

func TestChangePassword(t *testing.T) {
	for _, tc := range []struct {
		name, current, next string
		userID              int64
		want                error
	}{
		{"success", "old-password", "new-password", 7, nil},
		{"wrong current password", "wrong-password", "new-password", 7, service.ErrAuthenticationFailed},
		{"different account", "old-password", "new-password", 8, service.ErrAuthenticationFailed},
		{"short password", "old-password", "short", 7, service.ErrInvalidPassword},
		{"unchanged password", "old-password", "old-password", 7, service.ErrInvalidPassword},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hash, _ := bcrypt.GenerateFromPassword([]byte("old-password"), bcrypt.MinCost)
			repo := &passwordRepositoryStub{authRepositoryStub: authRepositoryStub{user: &model.User{ID: 7, Username: "admin", PasswordHash: string(hash), IsActive: true, Status: "active"}}}
			auth := service.NewAuthService(repo, nil)
			err := auth.ChangePassword(context.Background(), model.Principal{UserID: tc.userID, Username: "admin", SessionID: "current"}, tc.current, tc.next)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.want == nil {
				if bcrypt.CompareHashAndPassword([]byte(repo.savedHash), []byte(tc.next)) != nil {
					t.Fatal("new password was not hashed and saved")
				}
				want := []revokeCall{{7, 7, "current", true, "password_changed"}}
				if len(repo.revoked) != 1 || repo.revoked[0] != want[0] {
					t.Fatalf("other sessions not ended: %+v", repo.revoked)
				}
			} else if repo.savedHash != "" || len(repo.revoked) != 0 {
				t.Fatal("password or sessions changed after rejected request")
			}
		})
	}
}

func TestAuthServiceRefreshIssuesTokenWithCurrentRoles(t *testing.T) {
	t.Parallel()
	tokens := service.NewTokenManager("01234567890123456789012345678901", 15*time.Minute)
	auth := service.NewAuthService(&authRepositoryStub{
		user:  &model.User{ID: 7, UUID: pgtype.UUID{Bytes: [16]byte{1, 2, 3}, Valid: true}, Username: "admin", Status: "active", IsActive: true},
		roles: []string{"Clerk"},
	}, tokens)
	result, err := auth.Refresh(context.Background(), model.Principal{UserID: 7, Username: "admin", Roles: []string{"Administrator"}})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	principal, err := tokens.Verify(result.AccessToken)
	if err != nil || principal.UserID != 7 || len(principal.Roles) != 1 || principal.Roles[0] != "Clerk" {
		t.Fatalf("unexpected refreshed token: %#v %v", principal, err)
	}
	if result.ExpiresIn != int64((15 * time.Minute).Seconds()) {
		t.Fatalf("unexpected expiry: %d", result.ExpiresIn)
	}
}

func TestAuthServiceRefreshRejectsInactiveOrMismatchedAccount(t *testing.T) {
	t.Parallel()
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	for name, user := range map[string]*model.User{
		"inactive":  {ID: 7, Username: "admin", Status: "active", IsActive: false},
		"suspended": {ID: 7, Username: "admin", Status: "suspended", IsActive: true},
		"other id":  {ID: 8, Username: "admin", Status: "active", IsActive: true},
	} {
		auth := service.NewAuthService(&authRepositoryStub{user: user}, tokens)
		if _, err := auth.Refresh(context.Background(), model.Principal{UserID: 7, Username: "admin"}); !errors.Is(err, service.ErrAuthenticationFailed) {
			t.Fatalf("%s: expected authentication failure, got %v", name, err)
		}
	}
}

func TestLoginStartsSessionAndRefreshKeepsIt(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	tokens := service.NewTokenManager("01234567890123456789012345678901", 15*time.Minute).WithSessionMaxAge(time.Hour)
	repo := &authRepositoryStub{user: &model.User{ID: 7, UUID: pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, Username: "admin", PasswordHash: string(hash), Status: "active", IsActive: true}}
	auth := service.NewAuthService(repo, tokens)
	login, err := auth.Login(context.Background(), model.LoginRequest{Identifier: "admin", Password: "correct-password"})
	if err != nil {
		t.Fatal(err)
	}
	if until := time.Until(repo.created); until < 59*time.Minute || until > time.Hour {
		t.Fatalf("session expiry = %v from now, want 1h", until)
	}
	principal, err := tokens.Verify(login.AccessToken)
	if err != nil || principal.SessionID != "session-1" {
		t.Fatalf("login token session = %q, %v", principal.SessionID, err)
	}

	// Near the end of the session the token lasts only until the session ends.
	repo.sessionExpiry = time.Now().Add(5 * time.Minute)
	refresh, err := auth.Refresh(context.Background(), principal)
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := tokens.Verify(refresh.AccessToken)
	if err != nil || refreshed.SessionID != "session-1" {
		t.Fatalf("refresh token session = %q, %v", refreshed.SessionID, err)
	}
	if refresh.ExpiresIn > 300 || refresh.ExpiresIn < 290 {
		t.Fatalf("refresh expires_in = %d, want about 300", refresh.ExpiresIn)
	}

	repo.sessionEnded = true
	if _, err := auth.Refresh(context.Background(), principal); !errors.Is(err, service.ErrAuthenticationFailed) {
		t.Fatalf("refresh of an ended session: %v", err)
	}
}

func TestLogoutEndsOnlyTheCurrentSession(t *testing.T) {
	repo := &authRepositoryStub{}
	auth := service.NewAuthService(repo, nil)
	if err := auth.Logout(context.Background(), model.Principal{UserID: 7, SessionID: "abc"}); err != nil {
		t.Fatal(err)
	}
	if len(repo.revoked) != 1 || repo.revoked[0] != (revokeCall{7, 7, "abc", false, "logout"}) {
		t.Fatalf("revoked = %+v", repo.revoked)
	}
}

func TestLoginAsksBeforeEndingASessionElsewhere(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	tokens := service.NewTokenManager("01234567890123456789012345678901", time.Minute)
	repo := &authRepositoryStub{
		user: &model.User{ID: 7, Username: "admin", PasswordHash: string(hash), Status: "active", IsActive: true},
		open: &model.ActiveSession{UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"},
	}
	auth := service.NewAuthService(repo, tokens)

	_, err := auth.Login(context.Background(), model.LoginRequest{Identifier: "admin", Password: "correct-password", UserAgent: "Firefox"})
	var active *service.SessionActiveError
	if !errors.As(err, &active) || active.Session.Device != "Chrome on Windows" {
		t.Fatalf("expected the open Chrome on Windows session, got %v", err)
	}
	if repo.userAgent != "Firefox" {
		t.Fatalf("user agent passed = %q", repo.userAgent)
	}
	repo.replace = false
	if _, err := auth.Login(context.Background(), model.LoginRequest{Identifier: "admin", Password: "wrong-password", ReplaceSession: true}); !errors.Is(err, service.ErrAuthenticationFailed) || repo.replace {
		t.Fatalf("a wrong password must not end the other session, got %v", err)
	}
	result, err := auth.Login(context.Background(), model.LoginRequest{Identifier: "admin", Password: "correct-password", ReplaceSession: true})
	if err != nil {
		t.Fatalf("replace session: %v", err)
	}
	if principal, err := tokens.Verify(result.AccessToken); err != nil || principal.SessionID != "session-1" {
		t.Fatalf("expected a token for the new session, got %#v %v", principal, err)
	}
}
