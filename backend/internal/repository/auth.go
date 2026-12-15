package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type AuthRepository struct {
	db DBTX
}

func NewAuthRepository(db DBTX) *AuthRepository { return &AuthRepository{db: db} }

// SessionStatus applies the login rule (current, enabled, status active) and checks the
// session. It returns "" for a live session, otherwise why it ended: the revoke reason,
// "expired" or "account_inactive".
func (r *AuthRepository) SessionStatus(ctx context.Context, userID int64, sessionID string) (string, error) {
	var status string
	err := r.db.QueryRow(ctx, `SELECT CASE
		WHEN NOT (u.is_current AND u.is_active AND LOWER(u.status) = 'active') THEN 'account_inactive'
		WHEN s.id IS NULL OR s.expires_at <= CURRENT_TIMESTAMP THEN COALESCE(s.revoke_reason, 'expired')
		ELSE COALESCE(s.revoke_reason, '') END
		FROM "user" u LEFT JOIN user_session s ON s.user_id = u.id AND s.id::text = $2
		WHERE u.id = $1`, userID, sessionID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "account_inactive", nil
	}
	if err != nil {
		return "", fmt.Errorf("check active session: %w", err)
	}
	return status, nil
}

// CreateSession starts a session and removes the user's sessions that ended over 30 days ago.
// A session used within idle blocks it unless replace is set; it is then returned instead.
// Any other open session is revoked, so the user keeps one.
func (r *AuthRepository) CreateSession(ctx context.Context, userID int64, expiresAt time.Time, userAgent string, idle time.Duration, replace bool) (string, *model.ActiveSession, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return "", nil, errors.New("create session: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("begin session transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM user_session WHERE user_id = $1
		AND COALESCE(revoked_at, expires_at) < CURRENT_TIMESTAMP - INTERVAL '30 days'`, userID); err != nil {
		return "", nil, fmt.Errorf("remove old sessions: %w", err)
	}
	const live = `revoked_at IS NULL AND expires_at > CURRENT_TIMESTAMP AND last_seen_at > CURRENT_TIMESTAMP - make_interval(secs => $2)`
	if !replace {
		var active model.ActiveSession
		var agent *string
		err := tx.QueryRow(ctx, `SELECT user_agent, created_at, last_seen_at FROM user_session
			WHERE user_id = $1 AND `+live+` FOR UPDATE`, userID, idle.Seconds()).Scan(&agent, &active.SignedInAt, &active.LastActiveAt)
		if err == nil {
			if agent != nil {
				active.UserAgent = *agent
			}
			return "", &active, tx.Commit(ctx)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", nil, fmt.Errorf("find open session: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE user_session SET revoked_at = CURRENT_TIMESTAMP, revoked_by = $1,
		revoke_reason = CASE WHEN `+live+` THEN 'signed_in_elsewhere' ELSE 'expired' END
		WHERE user_id = $1 AND revoked_at IS NULL`, userID, idle.Seconds()); err != nil {
		return "", nil, fmt.Errorf("end previous session: %w", err)
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO user_session (user_id, expires_at, user_agent)
		VALUES ($1, $2, NULLIF(LEFT($3, 512), '')) RETURNING id::text`, userID, expiresAt, userAgent).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		// A sign-in on another device won the race.
		return "", &model.ActiveSession{}, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("create session: %w", err)
	}
	return id, nil, tx.Commit(ctx)
}

// SessionExpiry marks an active session as used now and returns when it ends;
// ok is false if it was revoked or has ended.
func (r *AuthRepository) SessionExpiry(ctx context.Context, userID int64, sessionID string) (expiresAt time.Time, ok bool, err error) {
	err = r.db.QueryRow(ctx, `UPDATE user_session SET last_seen_at = CURRENT_TIMESTAMP
		WHERE user_id = $1 AND id::text = $2 AND revoked_at IS NULL AND expires_at > CURRENT_TIMESTAMP
		RETURNING expires_at`, userID, sessionID).Scan(&expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("load session: %w", err)
	}
	return expiresAt, true, nil
}

// RevokeUserSessions ends every active session of the user with that UUID.
func (r *AuthRepository) RevokeUserSessions(ctx context.Context, userUUID pgtype.UUID, revokedBy int64, reason string) (int64, error) {
	result, err := r.db.Exec(ctx, `UPDATE user_session
		SET revoked_at = CURRENT_TIMESTAMP, revoked_by = $2, revoke_reason = $3
		WHERE user_id = (SELECT id FROM "user" WHERE uuid = $1)
		AND revoked_at IS NULL AND expires_at > CURRENT_TIMESTAMP`, userUUID, revokedBy, reason)
	if err != nil {
		return 0, fmt.Errorf("revoke user sessions: %w", err)
	}
	return result.RowsAffected(), nil
}

// RevokeSessions ends the user's active sessions, all of them when sessionID is
// empty, otherwise only that one (or every other one when exceptSession is true).
func (r *AuthRepository) RevokeSessions(ctx context.Context, userID int64, sessionID string, exceptSession bool, revokedBy int64, reason string) (int64, error) {
	result, err := r.db.Exec(ctx, `UPDATE user_session
		SET revoked_at = CURRENT_TIMESTAMP, revoked_by = $3, revoke_reason = $4
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > CURRENT_TIMESTAMP
		AND ($2 = '' OR (id::text = $2) <> $5)`, userID, sessionID, revokedBy, reason, exceptSession)
	if err != nil {
		return 0, fmt.Errorf("revoke sessions: %w", err)
	}
	return result.RowsAffected(), nil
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

// ListActivePrivilegeCodes returns the privileges the user's current roles grant now.
// Only roles the app assigns count, as for ListActiveRoleCodes.
func (r *AuthRepository) ListActivePrivilegeCodes(ctx context.Context, userID int64) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT DISTINCT privilege.privilege_code FROM user_role
		JOIN role ON role.id = user_role.role_id AND role.is_current = TRUE AND `+selectableRoleCodes+`
		JOIN role_privilege grant_row ON grant_row.role_id = role.id
		JOIN privilege ON privilege.id = grant_row.privilege_id AND UPPER(privilege.status) = 'ACTIVE'
		WHERE user_role.user_id = $1
		AND user_role.effective_start_date <= CURRENT_TIMESTAMP
		AND (user_role.effective_end_date IS NULL OR user_role.effective_end_date > CURRENT_TIMESTAMP)
		AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
		AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP)
		ORDER BY privilege.privilege_code`, userID)
	if err != nil {
		return nil, fmt.Errorf("list user privileges: %w", err)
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
	return codes, rows.Err()
}

// ListActiveRoleCodes returns the stable codes of the user's current roles.
// These are carried in access tokens and used for authorization checks.
func (r *AuthRepository) ListActiveRoleCodes(ctx context.Context, userID int64) ([]string, error) {
	const query = `
		SELECT DISTINCT role.role_code
		FROM user_role
		JOIN role ON role.id = user_role.role_id
		WHERE role.is_current=TRUE AND ` + selectableRoleCodes + ` AND user_role.user_id = $1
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
