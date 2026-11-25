package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

// validateEnrollmentCover ensures an enrollment's cover period fits inside the
// package validity period and, for dependants, inside the principal's cover.
func validateEnrollmentCover(ctx context.Context, q DBTX, item *model.PolicyMember) error {
	var start time.Time
	var end *time.Time
	err := q.QueryRow(ctx, `SELECT effective_date, expiry_date FROM policy
		WHERE is_current=TRUE AND id=$1`, item.PolicyID).Scan(&start, &end)
	if err != nil {
		return fmt.Errorf("load package validity period: %w", err)
	}
	if err := model.ValidateCoverPeriod(item.EffectiveDate, item.ExpiryDate, start, end, model.ErrCoverOutsidePackagePeriod); err != nil {
		return err
	}
	if item.IsPrincipal || item.PrincipalPolicyMemberID == nil {
		return nil
	}
	err = q.QueryRow(ctx, `SELECT effective_date, expiry_date FROM policy_member
		WHERE is_current=TRUE AND id=$1`, *item.PrincipalPolicyMemberID).Scan(&start, &end)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidPrincipalPolicyMember
	}
	if err != nil {
		return fmt.Errorf("load principal cover period: %w", err)
	}
	return model.ValidateCoverPeriod(item.EffectiveDate, item.ExpiryDate, start, end, model.ErrCoverOutsidePrincipalPeriod)
}

// IsCoverPeriodError reports whether err is a cover period validation failure.
func IsCoverPeriodError(err error) bool {
	return errors.Is(err, model.ErrCoverEndBeforeStart) ||
		errors.Is(err, model.ErrCoverOutsidePackagePeriod) ||
		errors.Is(err, model.ErrCoverOutsidePrincipalPeriod)
}
