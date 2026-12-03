package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var (
	ErrGroupNotFound            = errors.New("group not found")
	ErrGroupMemberNotFound      = errors.New("member not found")
	ErrGroupMemberAlreadyExists = errors.New("member is already assigned to group for this join date")
	ErrGroupInactive            = errors.New("group is not active")
	ErrGroupMemberInactive      = errors.New("member is not active")
	ErrGroupMemberDeceased      = errors.New("member is deceased")
	ErrAlreadyInGroup           = errors.New("member is already in this group")
)

type GroupMemberRepository struct {
	db DBTX
}

func NewGroupMemberRepository(db DBTX) *GroupMemberRepository {
	return &GroupMemberRepository{db: db}
}

// Assign starts a membership and ends the member's current one: a member has one current group.
func (r *GroupMemberRepository) Assign(ctx context.Context, assignment *model.GroupMemberAssignment) (*model.GroupMember, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("assign group member: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin group member assignment: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var groupID int64
	var groupActive bool
	if err := tx.QueryRow(ctx, `SELECT id, LOWER(status) = 'active' FROM "group" WHERE is_current=TRUE AND group_number = $1`, assignment.GroupNumber).Scan(&groupID, &groupActive); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGroupNotFound
	} else if err != nil {
		return nil, fmt.Errorf("find group: %w", err)
	}
	if !groupActive {
		return nil, ErrGroupInactive
	}

	var memberID int64
	var memberActive, deceased bool
	// The parentheses matter: without them AND binds tighter than OR, and a
	// lookup by member number would also match soft-deleted members.
	memberLookup := tx.QueryRow(ctx, `SELECT id, LOWER(status) = 'active', COALESCE(deceased, FALSE) FROM member WHERE is_current=TRUE AND (id = $1 OR ($1 <= 0 AND number = $2))`, assignment.MemberID, assignment.MemberNumber)
	if err := memberLookup.Scan(&memberID, &memberActive, &deceased); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGroupMemberNotFound
	} else if err != nil {
		return nil, fmt.Errorf("find member: %w", err)
	}
	// Deceased first: it explains an inactive status.
	if deceased {
		return nil, ErrGroupMemberDeceased
	}
	if !memberActive {
		return nil, ErrGroupMemberInactive
	}

	m := &assignment.GroupMember
	if err := endCurrentMembership(ctx, tx, memberID, groupID, m.JoinDate, m.CreatedBy); err != nil {
		return nil, err
	}
	const query = `
		INSERT INTO group_member (
			group_id, member_id, member_role, membership_number, join_date,
			exit_date, is_current, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, uuid, group_id, member_id, member_role, membership_number,
			join_date, exit_date, is_current, created_by, created_at, updated_by,
			updated_at`
	created, err := scanGroupMember(tx.QueryRow(ctx, query,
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
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit group member assignment: %w", err)
	}
	return created, nil
}

// MoveToGroup makes groupNumber the member's only current group; an empty number ends the current membership.
func (r *GroupMemberRepository) MoveToGroup(ctx context.Context, memberID int64, groupNumber, actor string) error {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("move group member: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin group move: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var groupID int64
	if groupNumber != "" {
		var active bool
		if err := tx.QueryRow(ctx, `SELECT id, LOWER(status) = 'active' FROM "group" WHERE is_current=TRUE AND group_number = $1`, groupNumber).Scan(&groupID, &active); errors.Is(err, pgx.ErrNoRows) {
			return ErrGroupNotFound
		} else if err != nil {
			return fmt.Errorf("find group: %w", err)
		}
		if !active {
			return ErrGroupInactive
		}
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	err = endCurrentMembership(ctx, tx, memberID, groupID, today, actor)
	if errors.Is(err, ErrAlreadyInGroup) {
		return nil
	}
	if err != nil {
		return err
	}
	if groupID != 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO group_member (group_id, member_id, member_role, join_date, is_current, created_by)
			VALUES ($1, $2, 'member', CURRENT_DATE, TRUE, $3)`, groupID, memberID, actor); err != nil {
			return fmt.Errorf("start group membership: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// endCurrentMembership ends the member's current membership on endDate, or returns ErrAlreadyInGroup when it is in groupID.
func endCurrentMembership(ctx context.Context, tx pgx.Tx, memberID, groupID int64, endDate time.Time, actor string) error {
	var inGroup bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM group_member WHERE member_id = $1 AND group_id = $2 AND is_current = TRUE)`, memberID, groupID).Scan(&inGroup); err != nil {
		return fmt.Errorf("check current group: %w", err)
	}
	if inGroup {
		return ErrAlreadyInGroup
	}
	if _, err := tx.Exec(ctx, `UPDATE group_member SET is_current = FALSE, exit_date = GREATEST(join_date, $2::date),
		updated_by = $3, updated_at = CURRENT_TIMESTAMP WHERE member_id = $1 AND is_current = TRUE`, memberID, endDate, actor); err != nil {
		return fmt.Errorf("end current group membership: %w", err)
	}
	return nil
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
