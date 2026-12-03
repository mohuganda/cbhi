package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var (
	ErrEnrolmentMemberInactive = errors.New("member is not active and cannot be enrolled")
	ErrEnrolmentMemberDeceased = errors.New("member is deceased and cannot be enrolled")
)

// checkEnrolableMember locks the member and checks that they can hold active
// cover: current (ErrMemberNotFound otherwise), not deceased, and with status
// active. It must run in the transaction that writes the enrolment.
func checkEnrolableMember(ctx context.Context, tx pgx.Tx, memberID int64) error {
	var active, deceased bool
	err := tx.QueryRow(ctx, `SELECT LOWER(status) = 'active', COALESCE(deceased, FALSE)
		FROM member WHERE is_current=TRUE AND id = $1 FOR UPDATE`, memberID).Scan(&active, &deceased)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMemberNotFound
	}
	if err != nil {
		return fmt.Errorf("check enrolled member: %w", err)
	}
	// Checked before status: a deceased member is usually also inactive, and
	// "deceased" tells the user why.
	if deceased {
		return ErrEnrolmentMemberDeceased
	}
	if !active {
		return ErrEnrolmentMemberInactive
	}
	return nil
}
