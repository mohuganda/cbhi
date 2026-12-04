package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type RoleRepository struct{ db DBTX }

func NewRoleRepository(db DBTX) *RoleRepository { return &RoleRepository{db: db} }

func (r *RoleRepository) List(ctx context.Context) ([]model.Role, error) {
	const query = `SELECT id, role_name FROM role WHERE is_current=TRUE ORDER BY role_name`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()
	roles := make([]model.Role, 0)
	for rows.Next() {
		var role model.Role
		if err := rows.Scan(&role.ID, &role.RoleName); err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate roles: %w", err)
	}
	return roles, nil
}

func (r *RoleRepository) ListActiveByUser(ctx context.Context) (map[int64][]string, error) {
	const query = `SELECT user_role.user_id, role.role_name FROM user_role JOIN role ON role.id = user_role.role_id WHERE role.is_current=TRUE AND user_role.effective_start_date <= CURRENT_TIMESTAMP AND (user_role.effective_end_date IS NULL OR user_role.effective_end_date > CURRENT_TIMESTAMP) ORDER BY user_role.user_id, user_role.is_primary DESC, role.role_name`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list active roles by user: %w", err)
	}
	defer rows.Close()
	result := make(map[int64][]string)
	for rows.Next() {
		var userID int64
		var roleName string
		if err := rows.Scan(&userID, &roleName); err != nil {
			return nil, fmt.Errorf("scan active user role: %w", err)
		}
		result[userID] = append(result[userID], roleName)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active user roles: %w", err)
	}
	return result, nil
}

func (r *RoleRepository) ReplaceActive(ctx context.Context, userUUID pgtype.UUID, roleNames []string, assignedBy string) error {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("replace roles: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin role replacement: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setAuditActor(ctx, tx); err != nil {
		return err
	}
	checkAdministrators, err := guardAdministrators(ctx, tx)
	if err != nil {
		return err
	}
	var userID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM "user" WHERE is_current=TRUE AND uuid = $1`, userUUID).Scan(&userID); errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	} else if err != nil {
		return fmt.Errorf("find user for roles: %w", err)
	}
	roleIDs := make([]int64, 0, len(roleNames))
	for _, roleName := range roleNames {
		var roleID int64
		if err := tx.QueryRow(ctx, `SELECT id FROM role WHERE is_current=TRUE AND role_name = $1`, roleName).Scan(&roleID); errors.Is(err, pgx.ErrNoRows) {
			return ErrRoleNotFound
		} else if err != nil {
			return fmt.Errorf("find role %q: %w", roleName, err)
		}
		roleIDs = append(roleIDs, roleID)
	}
	if _, err := tx.Exec(ctx, `UPDATE user_role SET effective_end_date = CURRENT_TIMESTAMP WHERE user_id = $1 AND (effective_end_date IS NULL OR effective_end_date > CURRENT_TIMESTAMP)`, userID); err != nil {
		return fmt.Errorf("expire user roles: %w", err)
	}
	for index, roleID := range roleIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO user_role (user_id, role_id, effective_start_date, is_primary, assigned_at, assigned_by) VALUES ($1, $2, CURRENT_TIMESTAMP, $3, CURRENT_TIMESTAMP, $4)`, userID, roleID, index == 0, assignedBy); err != nil {
			return fmt.Errorf("insert user role: %w", err)
		}
	}
	if err := checkAdministrators(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit role replacement: %w", err)
	}
	return nil
}

func (r *RoleRepository) AssignPrimary(ctx context.Context, userUUID pgtype.UUID, roleName, assignedBy string) error {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("assign role: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin role assignment: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setAuditActor(ctx, tx); err != nil {
		return err
	}
	checkAdministrators, err := guardAdministrators(ctx, tx)
	if err != nil {
		return err
	}
	var userID, roleID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM "user" WHERE is_current=TRUE AND uuid = $1`, userUUID).Scan(&userID); errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	} else if err != nil {
		return fmt.Errorf("find user for role assignment: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM role WHERE is_current=TRUE AND role_name = $1`, roleName).Scan(&roleID); errors.Is(err, pgx.ErrNoRows) {
		return ErrRoleNotFound
	} else if err != nil {
		return fmt.Errorf("find assigned role: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE user_role SET effective_end_date = CURRENT_TIMESTAMP WHERE user_id = $1 AND is_primary = TRUE AND (effective_end_date IS NULL OR effective_end_date > CURRENT_TIMESTAMP)`, userID); err != nil {
		return fmt.Errorf("expire primary role: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_role (user_id, role_id, effective_start_date, is_primary, assigned_at, assigned_by) VALUES ($1, $2, CURRENT_TIMESTAMP, TRUE, CURRENT_TIMESTAMP, $3)`, userID, roleID, assignedBy); err != nil {
		return fmt.Errorf("assign primary role: %w", err)
	}
	if err := checkAdministrators(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit role assignment: %w", err)
	}
	return nil
}

// ErrLastAdministrator means a change would leave an administrator role with no active holder.
var ErrLastAdministrator = errors.New("this change would leave no active administrator")

// administratorRolesLock serialises changes that can remove an administrator.
const administratorRolesLock = 4_600_046

// activeAdministrators counts active holders per administrator role code.
const activeAdministrators = `SELECT role.role_code, count(DISTINCT u.id)
	FROM user_role
	JOIN role ON role.id = user_role.role_id AND role.is_current = TRUE
	JOIN "user" u ON u.id = user_role.user_id
	WHERE role.role_code IN ('SCHEME_ADMINISTRATOR', 'IMIS_ADMINISTRATOR')
		AND u.is_current = TRUE AND u.is_active = TRUE AND LOWER(u.status) = 'active'
		AND user_role.effective_start_date <= CURRENT_TIMESTAMP
		AND (user_role.effective_end_date IS NULL OR user_role.effective_end_date > CURRENT_TIMESTAMP)
	GROUP BY role.role_code`

func countAdministrators(ctx context.Context, tx pgx.Tx) (map[string]int, error) {
	rows, err := tx.Query(ctx, activeAdministrators)
	if err != nil {
		return nil, fmt.Errorf("count administrators: %w", err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var code string
		var count int
		if err := rows.Scan(&code, &count); err != nil {
			return nil, fmt.Errorf("scan administrator count: %w", err)
		}
		counts[code] = count
	}
	return counts, rows.Err()
}

// guardAdministrators locks and counts administrators; run the returned check before commit.
func guardAdministrators(ctx context.Context, tx pgx.Tx) (func() error, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, administratorRolesLock); err != nil {
		return nil, fmt.Errorf("lock administrator roles: %w", err)
	}
	before, err := countAdministrators(ctx, tx)
	if err != nil {
		return nil, err
	}
	return func() error {
		after, err := countAdministrators(ctx, tx)
		if err != nil {
			return err
		}
		for code, count := range before {
			if count > 0 && after[code] == 0 {
				return fmt.Errorf("%w: %s", ErrLastAdministrator, code)
			}
		}
		return nil
	}, nil
}

// setAuditActor gives the access audit triggers the authenticated user for this transaction.
func setAuditActor(ctx context.Context, tx pgx.Tx) error {
	principal, ok := middleware.PrincipalFromContext(ctx)
	if !ok {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('cbhi.actor_user_id', $1, true), set_config('cbhi.actor_username', $2, true)`,
		strconv.FormatInt(principal.UserID, 10), principal.Username); err != nil {
		return fmt.Errorf("set audit actor: %w", err)
	}
	return nil
}
