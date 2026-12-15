package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var (
	ErrGroupMembershipUnavailable = errors.New("current membership or selected group is unavailable")
	ErrGroupNotFound              = errors.New("group not found")
	ErrGroupMemberNotFound        = errors.New("member not found")
	ErrGroupMemberAlreadyExists   = errors.New("member is already assigned to group for this join date")
)

type GroupMemberRepository struct {
	db DBTX
}

func NewGroupMemberRepository(db DBTX) *GroupMemberRepository {
	return &GroupMemberRepository{db: db}
}

func (r *GroupMemberRepository) Assign(ctx context.Context, assignment *model.GroupMemberAssignment) (*model.GroupMember, error) {
	if assignment.GroupMember.ID > 0 {
		return r.update(ctx, assignment)
	}
	var groupID int64
	if err := r.db.QueryRow(ctx, `SELECT id FROM "group" WHERE is_current=TRUE AND group_number = $1`, assignment.GroupNumber).Scan(&groupID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGroupNotFound
	} else if err != nil {
		return nil, fmt.Errorf("find group: %w", err)
	}

	var memberID int64
	// The parentheses matter: without them AND binds tighter than OR, and a
	// lookup by member number would also match soft-deleted members.
	memberLookup := r.db.QueryRow(ctx, `SELECT id FROM member WHERE is_current=TRUE AND (id = $1 OR ($1 <= 0 AND number = $2))`, assignment.MemberID, assignment.MemberNumber)
	if err := memberLookup.Scan(&memberID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGroupMemberNotFound
	} else if err != nil {
		return nil, fmt.Errorf("find member: %w", err)
	}

	m := &assignment.GroupMember
	const query = `
		INSERT INTO group_member (
			group_id, member_id, member_role, membership_number, join_date,
			exit_date, is_current, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, uuid, group_id, member_id, member_role, membership_number,
			join_date, exit_date, is_current, created_by, created_at, updated_by,
			updated_at`
	created, err := scanGroupMember(r.db.QueryRow(ctx, query,
		groupID, memberID, m.MemberRole, m.MembershipNumber, m.JoinDate,
		m.ExitDate, m.IsCurrent, m.CreatedBy, m.UpdatedBy,
	))
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		return nil, ErrGroupMemberAlreadyExists
	}
	if err != nil {
		return nil, fmt.Errorf("create group member: %w", err)
	}
	return created, nil
}

func (r *GroupMemberRepository) update(ctx context.Context, assignment *model.GroupMemberAssignment) (*model.GroupMember, error) {
	m := assignment.GroupMember
	updated, err := scanGroupMember(r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`
		UPDATE group_member gm SET group_id=target.id, member_role=$5, membership_number=$6,
			join_date=$7, exit_date=$8, is_current=$9, updated_by=$10, updated_at=CURRENT_TIMESTAMP
		FROM "group" target, "group" previous
		WHERE gm.id=$2 AND gm.member_id=$3 AND gm.is_current
			AND previous.id=gm.group_id AND previous.is_current AND previous.organisation_unit_id IN (SELECT id FROM accessible)
			AND target.group_number=$4 AND target.is_current AND target.organisation_unit_id IN (SELECT id FROM accessible)
			AND (target.id=previous.id OR LOWER(target.status)='active')
		RETURNING gm.id,gm.uuid,gm.group_id,gm.member_id,gm.member_role,gm.membership_number,
			gm.join_date,gm.exit_date,gm.is_current,gm.created_by,gm.created_at,gm.updated_by,gm.updated_at`,
		assignment.UserID, m.ID, assignment.MemberID, assignment.GroupNumber, m.MemberRole, m.MembershipNumber,
		m.JoinDate, m.ExitDate, m.IsCurrent, m.CreatedBy))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGroupMembershipUnavailable
	}
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		return nil, ErrGroupMemberAlreadyExists
	}
	return updated, err
}

func scanGroupMember(row rowScanner) (*model.GroupMember, error) {
	var groupMember model.GroupMember
	if err := row.Scan(
		&groupMember.ID, &groupMember.UUID, &groupMember.GroupID,
		&groupMember.MemberID, &groupMember.MemberRole,
		&groupMember.MembershipNumber, &groupMember.JoinDate,
		&groupMember.ExitDate, &groupMember.IsCurrent, &groupMember.CreatedBy,
		&groupMember.CreatedAt, &groupMember.UpdatedBy, &groupMember.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &groupMember, nil
}

// GroupMemberSourceSQL returns the member whose group applies on a given date.
// Older registrations copied the principal's group to dependants. An ordinary,
// unedited copy can follow a recorded move, while an independent membership wins.
// Arguments are SQL expressions supplied by the calling query, never user input.
func GroupMemberSourceSQL(member, date string) string {
	return `COALESCE(
		(SELECT principal.member_id FROM policy_member dep
		 JOIN policy_member principal ON principal.id=dep.principal_policy_member_id
		   AND principal.policy_id=dep.policy_id AND principal.is_principal
		 JOIN group_member inherited ON inherited.member_id=principal.member_id
		 JOIN "group" parent_group ON parent_group.id=inherited.group_id AND parent_group.is_current
		 WHERE dep.member_id=` + member + ` AND NOT dep.is_principal
		   AND dep.is_current AND principal.is_current
		   AND LOWER(dep.status)='active' AND LOWER(principal.status)='active'
		   AND dep.effective_date<=` + date + ` AND (dep.expiry_date IS NULL OR dep.expiry_date>=` + date + `)
		   AND principal.effective_date<=` + date + ` AND (principal.expiry_date IS NULL OR principal.expiry_date>=` + date + `)
		   AND inherited.is_current AND inherited.join_date<=` + date + `
		   AND (inherited.exit_date IS NULL OR inherited.exit_date>=` + date + `)
		   AND NOT EXISTS (
			 SELECT 1 FROM group_member own
			 JOIN "group" direct_group ON direct_group.id=own.group_id AND direct_group.is_current
			 WHERE own.member_id=dep.member_id AND own.is_current AND own.join_date<=` + date + `
			   AND (own.exit_date IS NULL OR own.exit_date>=` + date + `)
			   AND NOT (
				 own.updated_by IS NULL AND NULLIF(TRIM(own.membership_number),'') IS NULL
				 AND LOWER(COALESCE(own.member_role,''))='member'
				 AND EXISTS (
				   SELECT 1 FROM access_audit_log change
				   WHERE change.table_name='group_member' AND change.record_id=inherited.id
					 AND change.operation='UPDATE' AND change.occurred_at>=own.created_at
					 AND change.occurred_at::date<=` + date + `
					 AND change.before->>'group_id'=own.group_id::text
					 AND change.after->>'group_id'<>own.group_id::text
				 )
			   )
		   )
		 ORDER BY dep.effective_date DESC, dep.id DESC LIMIT 1), ` + member + `)`
}
