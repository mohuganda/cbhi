package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrLastAdministrator means a change would leave an administrator role with
// no active holder, locking everyone out of user and scheme administration.
var ErrLastAdministrator = errors.New("this change would leave no active administrator")

// administratorRolesLock is the advisory lock key that serialises changes able
// to remove an administrator, so two administrators cannot remove each other
// at the same time and both succeed.
const administratorRolesLock = 4_600_046

// activeAdministrators counts, per administrator role code, the active users
// who currently hold it. Role codes are stable identifiers (see #34).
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

// guardAdministrators must be called at the start of a transaction that may
// remove an administrator (changing roles, deactivating or deleting a user).
// It returns a check to run just before commit, which fails with
// ErrLastAdministrator if an administrator role that had active holders has
// none left.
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
