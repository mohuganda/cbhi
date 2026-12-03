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
	ErrGroupNotFound            = errors.New("group not found")
	ErrGroupMemberNotFound      = errors.New("member not found")
	ErrGroupMemberAlreadyExists = errors.New("member is already assigned to group for this join date")
)

type GroupMemberRepository struct {
	db DBTX
}

func NewGroupMemberRepository(db DBTX) *GroupMemberRepository {
	return &GroupMemberRepository{db: db}
}

func (r *GroupMemberRepository) Assign(ctx context.Context, assignment *model.GroupMemberAssignment) (*model.GroupMember, error) {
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
