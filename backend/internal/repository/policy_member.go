package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrPolicyMemberAlreadyExists = errors.New("member is already enrolled in this policy for the effective date")
var ErrInvalidPrincipalPolicyMember = errors.New("selected principal is not a principal member of this policy")
var ErrPolicyMemberNotFound = errors.New("policy member enrollment not found")
var ErrPrincipalHasDependants = errors.New("principal has linked dependants and cannot be demoted or moved to another policy")
var ErrDependantLimitReached = errors.New("the principal's premium covers no more dependants")
var ErrExpiryBeforeEnrolmentStart = errors.New("expiry_date cannot precede the enrolment start date")

type PolicyMemberRepository struct{ db DBTX }

func NewPolicyMemberRepository(db DBTX) *PolicyMemberRepository {
	return &PolicyMemberRepository{db: db}
}

func (r *PolicyMemberRepository) Enroll(ctx context.Context, item *model.PolicyMember) (*model.PolicyMember, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("enroll policy member: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin policy enrollment transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Check the member before anything is written.
	if err := checkEnrolableMember(ctx, tx, item.MemberID); err != nil {
		return nil, err
	}

	var schemeCode string
	if err := tx.QueryRow(ctx, `SELECT scheme.scheme_code
		FROM policy JOIN scheme ON scheme.id = policy.scheme_id
		WHERE policy.is_current=TRUE AND scheme.is_current=TRUE AND policy.id = $1`, item.PolicyID).Scan(&schemeCode); err != nil {
		return nil, fmt.Errorf("resolve policy numbering codes: %w", err)
	}
	if !item.IsPrincipal {
		var valid bool
		if item.PrincipalPolicyMemberID != nil {
			err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM policy_member
				WHERE is_current=TRUE AND id = $1 AND policy_id = $2 AND is_principal = TRUE)`,
				*item.PrincipalPolicyMemberID, item.PolicyID).Scan(&valid)
		}
		if err != nil {
			return nil, fmt.Errorf("validate principal policy member: %w", err)
		}
		if !valid {
			return nil, ErrInvalidPrincipalPolicyMember
		}
		if item.ExpiryDate, err = fitDependantCover(ctx, tx, *item.PrincipalPolicyMemberID, item.EffectiveDate, item.ExpiryDate, isActiveStatus(item.Status)); err != nil {
			return nil, err
		}
		if isActiveStatus(item.Status) {
			if err := reserveDependantPlace(ctx, tx, *item.PrincipalPolicyMemberID, 0); err != nil {
				return nil, err
			}
		}
	}

	created := &model.PolicyMember{}
	err = tx.QueryRow(ctx, `INSERT INTO policy_member (
		member_id, relationship_type, principal_policy_member_id, is_principal,
		effective_date, expiry_date, status, policy_id, created_by
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	RETURNING id, member_id, relationship_type, principal_policy_member_id,
		is_principal, effective_date, expiry_date, status, policy_id, created_at,
		created_by`, item.MemberID, item.RelationshipType,
		item.PrincipalPolicyMemberID, item.IsPrincipal, item.EffectiveDate,
		item.ExpiryDate, item.Status, item.PolicyID, item.CreatedBy).Scan(&created.ID, &created.MemberID,
		&created.RelationshipType, &created.PrincipalPolicyMemberID,
		&created.IsPrincipal, &created.EffectiveDate,
		&created.ExpiryDate, &created.Status, &created.PolicyID,
		&created.CreatedAt, &created.CreatedBy)
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		return nil, ErrPolicyMemberAlreadyExists
	}
	if err != nil {
		return nil, fmt.Errorf("enroll policy member: %w", err)
	}

	generatedNumber, err := enrollmentMemberNumber(ctx, tx, schemeCode, created.ID, created.PrincipalPolicyMemberID, created.RelationshipType)
	if err != nil {
		return nil, fmt.Errorf("generate enrolled member number: %w", err)
	}
	if err := tx.QueryRow(ctx, `UPDATE member SET
		number = CASE WHEN COALESCE(number, '') = '' THEN $2 ELSE number END,
		updated_by = $3, updated_at = CURRENT_TIMESTAMP
		WHERE is_current=TRUE AND id = $1 RETURNING COALESCE(number, '')`, created.MemberID,
		generatedNumber, created.CreatedBy).Scan(&created.MemberNumber); err != nil {
		return nil, fmt.Errorf("assign enrolled member number: %w", err)
	}
	if err := recordEnrollmentPayment(ctx, tx, item, created.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit policy enrollment transaction: %w", err)
	}
	if item.Payment != nil {
		created.DependantsCovered = item.Payment.DependantsCovered
	}
	return created, nil
}

func (r *PolicyMemberRepository) ListPrincipals(ctx context.Context, policyID int64) ([]model.PrincipalPolicyMember, error) {
	rows, err := r.db.Query(ctx, `SELECT policy_member.id, member.id,
		COALESCE(member.number, ''), CONCAT_WS(' ', member.first_name, member.last_name)
		FROM policy_member JOIN member ON member.id = policy_member.member_id
		WHERE policy_member.is_current=TRUE AND member.is_current=TRUE AND policy_member.policy_id = $1 AND policy_member.is_principal = TRUE
			AND LOWER(policy_member.status) = 'active'
		ORDER BY member.first_name, member.last_name`, policyID)
	if err != nil {
		return nil, fmt.Errorf("list policy principals: %w", err)
	}
	defer rows.Close()
	items := make([]model.PrincipalPolicyMember, 0)
	for rows.Next() {
		var item model.PrincipalPolicyMember
		if err := rows.Scan(&item.PolicyMemberID, &item.MemberID, &item.MemberNumber, &item.MemberName); err != nil {
			return nil, fmt.Errorf("scan policy principal: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PolicyMemberRepository) ListByMember(ctx context.Context, memberID int64) ([]model.PolicyMember, error) {
	rows, err := r.db.Query(ctx, `SELECT policy_member.id, policy_member.member_id,
		policy_member.relationship_type, policy_member.principal_policy_member_id,
		policy_member.is_principal, policy_member.effective_date,
		policy_member.expiry_date, policy_member.status, policy_member.policy_id,
		policy_member.created_at, policy_member.created_by, policy.policy_code,
		scheme.name, policy_member.dependants_covered FROM policy_member
		JOIN policy ON policy.id = policy_member.policy_id
		JOIN scheme ON scheme.id = policy.scheme_id
		WHERE policy_member.is_current=TRUE AND policy.is_current=TRUE AND scheme.is_current=TRUE AND policy_member.member_id = $1
		ORDER BY policy_member.effective_date DESC, policy_member.id DESC`, memberID)
	if err != nil {
		return nil, fmt.Errorf("list member policy enrollments: %w", err)
	}
	defer rows.Close()
	items := make([]model.PolicyMember, 0)
	for rows.Next() {
		var item model.PolicyMember
		if err := rows.Scan(&item.ID, &item.MemberID, &item.RelationshipType,
			&item.PrincipalPolicyMemberID, &item.IsPrincipal, &item.EffectiveDate,
			&item.ExpiryDate, &item.Status, &item.PolicyID, &item.CreatedAt,
			&item.CreatedBy, &item.PolicyCode, &item.SchemeName, &item.DependantsCovered); err != nil {
			return nil, fmt.Errorf("scan member policy enrollment: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PolicyMemberRepository) Update(ctx context.Context, item *model.PolicyMember, updatedBy string) (*model.PolicyMember, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("update policy member: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin policy member update transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentPolicyID int64
	var hasDependants, counted bool
	var currentPrincipalID *int64
	var startDate time.Time
	var memberID int64
	if err := tx.QueryRow(ctx, `SELECT policy_id, EXISTS (
		SELECT 1 FROM policy_member dependant
		WHERE dependant.is_current=TRUE AND dependant.principal_policy_member_id = policy_member.id
	), principal_policy_member_id, (`+countedDependant+`), effective_date, member_id
	FROM policy_member WHERE is_current=TRUE AND id = $1 FOR UPDATE`, item.ID).Scan(&currentPolicyID, &hasDependants, &currentPrincipalID, &counted, &startDate, &memberID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPolicyMemberNotFound
	} else if err != nil {
		return nil, fmt.Errorf("inspect policy member enrollment: %w", err)
	}
	// Making an enrolment active needs a member who can hold cover.
	if isActiveStatus(item.Status) {
		if err := checkEnrolableMember(ctx, tx, memberID); err != nil {
			return nil, err
		}
	}
	// Updates never change the start date; check expiry against the stored one.
	if item.ExpiryDate != nil && item.ExpiryDate.Before(startDate) {
		return nil, ErrExpiryBeforeEnrolmentStart
	}
	if hasDependants && (!item.IsPrincipal || item.PolicyID != currentPolicyID) {
		return nil, ErrPrincipalHasDependants
	}
	if !item.IsPrincipal {
		var valid bool
		if item.PrincipalPolicyMemberID != nil {
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM policy_member
				WHERE is_current=TRUE AND id = $1 AND id <> $2 AND policy_id = $3 AND is_principal = TRUE)`,
				*item.PrincipalPolicyMemberID, item.ID, item.PolicyID).Scan(&valid); err != nil {
				return nil, fmt.Errorf("validate principal policy member: %w", err)
			}
		}
		if !valid {
			return nil, ErrInvalidPrincipalPolicyMember
		}
		if item.ExpiryDate, err = fitDependantCover(ctx, tx, *item.PrincipalPolicyMemberID, startDate, item.ExpiryDate, isActiveStatus(item.Status)); err != nil {
			return nil, err
		}
		// A dependant already counted under this principal keeps its place.
		alreadyCounted := counted && currentPrincipalID != nil && *currentPrincipalID == *item.PrincipalPolicyMemberID
		if isActiveStatus(item.Status) && !alreadyCounted {
			if err := reserveDependantPlace(ctx, tx, *item.PrincipalPolicyMemberID, item.ID); err != nil {
				return nil, err
			}
		}
	}
	created := &model.PolicyMember{}
	err = tx.QueryRow(ctx, `UPDATE policy_member SET relationship_type = $2,
		principal_policy_member_id = $3, is_principal = $4,
		expiry_date = $5, status = $6, policy_id = $7, updated_by = $8,
		updated_at = CURRENT_TIMESTAMP WHERE is_current=TRUE AND id = $1
	RETURNING id, member_id, relationship_type, principal_policy_member_id,
		is_principal, effective_date, expiry_date, status, policy_id, created_at,
		created_by, dependants_covered`, item.ID, item.RelationshipType, item.PrincipalPolicyMemberID,
		item.IsPrincipal, item.ExpiryDate, item.Status,
		item.PolicyID, updatedBy).Scan(&created.ID, &created.MemberID,
		&created.RelationshipType, &created.PrincipalPolicyMemberID,
		&created.IsPrincipal, &created.EffectiveDate, &created.ExpiryDate,
		&created.Status, &created.PolicyID, &created.CreatedAt, &created.CreatedBy, &created.DependantsCovered)
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		return nil, ErrPolicyMemberAlreadyExists
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPolicyMemberNotFound
		}
		return nil, fmt.Errorf("update policy member: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit policy member update transaction: %w", err)
	}
	return created, nil
}

func (r *PolicyMemberRepository) ListRelationshipTypes(ctx context.Context) ([]model.RelationshipType, error) {
	rows, err := r.db.Query(ctx, `SELECT id, code, description, status FROM relationship_type WHERE is_current=TRUE AND LOWER(status) = 'active' ORDER BY code`)
	if err != nil {
		return nil, fmt.Errorf("list relationship types: %w", err)
	}
	defer rows.Close()
	items := make([]model.RelationshipType, 0)
	for rows.Next() {
		var item model.RelationshipType
		if err := rows.Scan(&item.ID, &item.Code, &item.Description, &item.Status); err != nil {
			return nil, fmt.Errorf("scan relationship type: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// countedDependant matches a dependant using one of its principal's covered places.
const countedDependant = `is_current=TRUE AND is_principal=FALSE AND LOWER(status)='active'
	AND (expiry_date IS NULL OR expiry_date >= CURRENT_DATE)`

// reserveDependantPlace locks the principal and fails when its covered places are taken.
func reserveDependantPlace(ctx context.Context, tx pgx.Tx, principalID, excludeID int64) error {
	var covered, enrolled int
	err := tx.QueryRow(ctx, `SELECT dependants_covered FROM policy_member
		WHERE is_current=TRUE AND is_principal=TRUE AND id = $1 FOR UPDATE`, principalID).Scan(&covered)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidPrincipalPolicyMember
	}
	if err != nil {
		return fmt.Errorf("lock principal enrollment: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM policy_member
		WHERE `+countedDependant+` AND principal_policy_member_id = $1 AND id <> $2`, principalID, excludeID).Scan(&enrolled); err != nil {
		return fmt.Errorf("count principal dependants: %w", err)
	}
	if enrolled >= covered {
		return fmt.Errorf("%w (%d of %d enrolled); review the principal's enrollment and dependants", ErrDependantLimitReached, enrolled, covered)
	}
	return nil
}

func isActiveStatus(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), "active")
}

var (
	ErrEnrolmentMemberInactive = errors.New("member is not active and cannot be enrolled")
	ErrEnrolmentMemberDeceased = errors.New("member is deceased and cannot be enrolled")
)

// checkEnrolableMember locks the member and requires them current, alive and active.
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
	// Deceased first: it explains an inactive status.
	if deceased {
		return ErrEnrolmentMemberDeceased
	}
	if !active {
		return ErrEnrolmentMemberInactive
	}
	return nil
}

var (
	ErrPrincipalCoverInactive         = errors.New("the principal's enrolment is not active")
	ErrPrincipalCoverExpired          = errors.New("the principal's enrolment has expired")
	ErrDependantOutsidePrincipalCover = errors.New("a dependant's cover must fall within the principal's")
)

// fitDependantCover locks the principal, requires it active and unexpired for an active dependant,
// keeps the dependant's dates within its cover and returns the expiry to store (the principal's if none).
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
