package repository

import (
	"context"
	"fmt"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type AuditLogRepository struct{ db DBTX }

func NewAuditLogRepository(db DBTX) *AuditLogRepository { return &AuditLogRepository{db: db} }

// auditInScope keeps entries filed under the user's units; entries with no unit (users, roles) need the national unit.
const auditInScope = `(entry.organisation_unit_id IN (SELECT id FROM accessible)
 OR (entry.organisation_unit_id IS NULL AND EXISTS (SELECT 1 FROM accessible JOIN organisation_unit_hierrachy root ON root.id = accessible.id WHERE root.parent_id IS NULL)))`

const auditFilters = ` AND ($2::text = '' OR entry.table_name = $2)
 AND ($3::text = '' OR entry.actor ILIKE '%' || $3 || '%')
 AND ($4::bigint = 0 OR entry.record_id = $4)
 AND ($5::timestamptz IS NULL OR entry.occurred_at >= $5)
 AND ($6::timestamptz IS NULL OR entry.occurred_at < $6)`

// List returns the newest audit entries the user may see, with the total that match.
func (r *AuditLogRepository) List(ctx context.Context, userID int64, filter model.AuditFilter) ([]model.AuditEntry, int64, error) {
	args := []any{userID, filter.TableName, filter.Actor, filter.RecordID, filter.From, filter.To}
	var total int64
	if err := r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT COUNT(*) FROM access_audit_log entry WHERE `+auditInScope+auditFilters, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit entries: %w", err)
	}
	rows, err := r.db.Query(ctx, AssignedOrganisationHierarchy+`SELECT entry.id, entry.occurred_at, entry.table_name, entry.operation, entry.record_id,
 entry.subject_user_id, entry.subject_role_id, entry.actor_user_id, entry.actor, entry.organisation_unit_id,
 COALESCE(unit.org_unit_name, ''), entry.before, entry.after
 FROM access_audit_log entry LEFT JOIN organisation_unit_hierrachy unit ON unit.id = entry.organisation_unit_id
 WHERE `+auditInScope+auditFilters+` ORDER BY entry.id DESC LIMIT $7 OFFSET $8`,
		append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit entries: %w", err)
	}
	defer rows.Close()
	entries := make([]model.AuditEntry, 0)
	for rows.Next() {
		var e model.AuditEntry
		if err := rows.Scan(&e.ID, &e.OccurredAt, &e.TableName, &e.Operation, &e.RecordID, &e.SubjectUserID, &e.SubjectRoleID,
			&e.ActorUserID, &e.Actor, &e.OrganisationUnitID, &e.OrganisationUnitName, &e.Before, &e.After); err != nil {
			return nil, 0, fmt.Errorf("scan audit entry: %w", err)
		}
		entries = append(entries, e)
	}
	return entries, total, rows.Err()
}
