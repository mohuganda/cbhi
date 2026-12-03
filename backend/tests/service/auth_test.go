package service_test

import (
	"context"
	"errors"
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
	privilegeErr  error
	privilegeUser int64
}

func (s *authRepositoryStub) ListActivePrivilegeCodes(_ context.Context, userID int64) ([]string, error) {
	s.privilegeUser = userID
	if s.privileges == nil {
		return []string{}, s.privilegeErr
	}
	return s.privileges, s.privilegeErr
}

func (s *authRepositoryStub) FindUserByIdentifier(context.Context, string) (*model.User, error) {
	return s.user, nil
}
func (s *authRepositoryStub) ListActiveRoleNames(context.Context, int64) ([]string, error) {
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
		roles: []string{"Administrator"},
	}
	auth := service.NewAuthService(repository, service.NewTokenManager("01234567890123456789012345678901", 15*time.Minute))

	result, err := auth.Login(context.Background(), "admin", "correct-password")
	if err != nil {
		t.Fatalf("login: %v", err)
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
	_, err := auth.Login(context.Background(), "admin", "wrong-password")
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
			err := auth.ChangePassword(context.Background(), model.Principal{UserID: tc.userID, Username: "admin"}, tc.current, tc.next)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.want == nil {
				if bcrypt.CompareHashAndPassword([]byte(repo.savedHash), []byte(tc.next)) != nil {
					t.Fatal("new password was not hashed and saved")
				}
			} else if repo.savedHash != "" {
				t.Fatal("password changed after rejected request")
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

// Login and refresh return the user's privileges, but the token does not carry
// them, so revoking one takes effect on the next GET /auth/me.
func TestAuthServiceReturnsPrivilegesOutsideTheToken(t *testing.T) {
	t.Parallel()
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	tokens := service.NewTokenManager("01234567890123456789012345678901", 15*time.Minute)
	repository := &authRepositoryStub{
		user:       &model.User{ID: 7, UUID: pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, Username: "admin", PasswordHash: string(hash), Status: "active", IsActive: true},
		privileges: []string{"MEMBER_CREATE", "MEMBER_VIEW"},
	}
	auth := service.NewAuthService(repository, tokens)
	login, err := auth.Login(context.Background(), "admin", "correct-password")
	if err != nil {
		t.Fatal(err)
	}
	refresh, err := auth.Refresh(context.Background(), model.Principal{UserID: 7, Username: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	for name, result := range map[string]*model.LoginResult{"login": login, "refresh": refresh} {
		if len(result.User.Privileges) != 2 || result.User.Privileges[0] != "MEMBER_CREATE" || repository.privilegeUser != 7 {
			t.Fatalf("%s privileges = %v (user %d)", name, result.User.Privileges, repository.privilegeUser)
		}
		principal, err := tokens.Verify(result.AccessToken)
		if err != nil || principal.Privileges != nil {
			t.Fatalf("%s token must not carry privileges: %v %v", name, principal.Privileges, err)
		}
	}
}

func TestAuthServiceFailsWhenPrivilegesCannotLoad(t *testing.T) {
	t.Parallel()
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	auth := service.NewAuthService(&authRepositoryStub{
		user:         &model.User{ID: 7, Username: "admin", PasswordHash: string(hash), Status: "active", IsActive: true},
		privilegeErr: errors.New("database down"),
	}, service.NewTokenManager("01234567890123456789012345678901", time.Minute))
	if _, err := auth.Login(context.Background(), "admin", "correct-password"); err == nil {
		t.Fatal("login must fail when privileges cannot be loaded")
	}
	if _, err := auth.Refresh(context.Background(), model.Principal{UserID: 7, Username: "admin"}); err == nil {
		t.Fatal("refresh must fail when privileges cannot be loaded")
	}
}
