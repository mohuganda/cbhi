package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type AuthRepository struct {
	db DBTX
}

func NewAuthRepository(db DBTX) *AuthRepository { return &AuthRepository{db: db} }

// IsActiveAccount applies the login rule: current, enabled and status active.
func (r *AuthRepository) IsActiveAccount(ctx context.Context, userID int64) (bool, error) {
	var active bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM "user"
		WHERE id = $1 AND is_current = TRUE AND is_active = TRUE AND LOWER(status) = 'active')`, userID).Scan(&active)
	if err != nil {
		return false, fmt.Errorf("check active account: %w", err)
	}
	return active, nil
}

func (r *AuthRepository) FindUserByIdentifier(ctx context.Context, identifier string) (*model.User, error) {
	query := `SELECT ` + userColumns + `
		FROM "user"
		WHERE is_current=TRUE AND (LOWER(username) = LOWER($1) OR LOWER(email) = LOWER($1))`
	user, err := scanUser(r.db.QueryRow(ctx, query, strings.TrimSpace(identifier)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("find authentication user: %w", err)
	}
	return user, nil
}

// ListActivePrivilegeCodes returns the user's privileges from current roles and grants in effect.
func (r *AuthRepository) ListActivePrivilegeCodes(ctx context.Context, userID int64) ([]string, error) {
	const query = `
		SELECT DISTINCT privilege.privilege_code
		FROM user_role
		JOIN role ON role.id = user_role.role_id AND role.is_current = TRUE AND role.status = 'ACTIVE'
		JOIN role_privilege ON role_privilege.role_id = role.id
		JOIN privilege ON privilege.id = role_privilege.privilege_id
		WHERE user_role.user_id = $1
			AND user_role.effective_start_date <= CURRENT_TIMESTAMP
			AND (user_role.effective_end_date IS NULL OR user_role.effective_end_date > CURRENT_TIMESTAMP)
			AND role_privilege.effective_start_date <= CURRENT_TIMESTAMP
			AND (role_privilege.effective_end_date IS NULL OR role_privilege.effective_end_date > CURRENT_TIMESTAMP)
			AND UPPER(privilege.status) = 'ACTIVE'
		ORDER BY privilege.privilege_code`
	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list active user privileges: %w", err)
	}
	defer rows.Close()
	codes := make([]string, 0)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, fmt.Errorf("scan user privilege: %w", err)
		}
		codes = append(codes, code)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user privileges: %w", err)
	}
	return codes, nil
}

// ListActiveRoleCodes returns the stable codes of the user's current roles.
// These are carried in access tokens and used for authorization checks.
func (r *AuthRepository) ListActiveRoleCodes(ctx context.Context, userID int64) ([]string, error) {
	const query = `
		SELECT DISTINCT role.role_code
		FROM user_role
		JOIN role ON role.id = user_role.role_id
		WHERE role.is_current=TRUE AND role.status = 'ACTIVE' AND user_role.user_id = $1
			AND user_role.effective_start_date <= CURRENT_TIMESTAMP
			AND (user_role.effective_end_date IS NULL OR user_role.effective_end_date > CURRENT_TIMESTAMP)
		ORDER BY role.role_code`
	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list active user roles: %w", err)
	}
	defer rows.Close()

	roles := make([]string, 0)
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, fmt.Errorf("scan active user role: %w", err)
		}
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active user roles: %w", err)
	}
	return roles, nil
}
