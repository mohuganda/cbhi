package repository

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
)

// setAuditActor records the authenticated user as the actor for the access
// audit triggers (migration 20261203120000_access_audit_log) for the rest of
// the transaction. Call it before changing user_role, user_organization or
// role_privilege. Without an authenticated user, as in seed scripts, the
// triggers record the database login instead.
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
