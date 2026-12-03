package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrPrincipalCoverInactive         = errors.New("the principal's enrolment is not active")
	ErrPrincipalCoverExpired          = errors.New("the principal's enrolment has expired")
	ErrDependantOutsidePrincipalCover = errors.New("a dependant's cover must fall within the principal's")
)

// fitDependantCover checks a dependant enrolment against its principal's and
// returns the expiry date to store. It locks the principal enrolment, so it
// must run in the transaction that writes the dependant.
//
//   - When the dependant enrolment is active, the principal's must be active
//     and unexpired.
//   - The dependant's cover cannot start before the principal's or end after
//     it. With no expiry given, a dependant's cover ends with the principal's.
func fitDependantCover(ctx context.Context, tx pgx.Tx, principalID int64, start time.Time, expiry *time.Time, active bool) (*time.Time, error) {
	var principalActive, principalExpired bool
	var principalStart time.Time
	var principalExpiry *time.Time
	err := tx.QueryRow(ctx, `SELECT LOWER(status) = 'active',
		expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE, effective_date, expiry_date
		FROM policy_member WHERE is_current=TRUE AND is_principal=TRUE AND id = $1 FOR UPDATE`, principalID).
		Scan(&principalActive, &principalExpired, &principalStart, &principalExpiry)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvalidPrincipalPolicyMember
	}
	if err != nil {
		return nil, fmt.Errorf("lock principal enrollment: %w", err)
	}
	if active && !principalActive {
		return nil, ErrPrincipalCoverInactive
	}
	if active && principalExpired {
		return nil, fmt.Errorf("%w on %s", ErrPrincipalCoverExpired, principalExpiry.Format(time.DateOnly))
	}
	if !start.IsZero() && start.Before(principalStart) {
		return nil, fmt.Errorf("%w: the principal's cover starts on %s", ErrDependantOutsidePrincipalCover, principalStart.Format(time.DateOnly))
	}
	if principalExpiry == nil {
		return expiry, nil
	}
	if expiry == nil {
		return principalExpiry, nil
	}
	if expiry.After(*principalExpiry) {
		return nil, fmt.Errorf("%w: the principal's cover ends on %s", ErrDependantOutsidePrincipalCover, principalExpiry.Format(time.DateOnly))
	}
	return expiry, nil
}
