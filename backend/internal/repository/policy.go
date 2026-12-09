package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type PolicyRepository struct{ db DBTX }

var ErrPolicyNotFound = errors.New("policy not found")

func NewPolicyRepository(db DBTX) *PolicyRepository { return &PolicyRepository{db: db} }

const policyColumns = `policy.id, policy.policy_code, policy.name, policy.description,
	policy.scheme_id, scheme.name, policy.effective_date, policy.expiry_date,
	policy.status, policy.created_by, policy.created_at`

const visiblePolicies = ` FROM policy
	JOIN scheme ON scheme.id = policy.scheme_id
	JOIN accessible ON accessible.id = scheme.organisation_unit_id
	WHERE policy.is_current=TRUE AND scheme.is_current=TRUE`

func (r *PolicyRepository) List(ctx context.Context, userID int64) ([]model.Policy, error) {
	rows, err := r.db.Query(ctx, AssignedOrganisationHierarchy+`SELECT `+policyColumns+visiblePolicies+
		` ORDER BY policy.created_at DESC, policy.id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list policies: %w", err)
	}
	defer rows.Close()
	items := make([]model.Policy, 0)
	for rows.Next() {
		item, err := scanPolicy(rows)
		if err != nil {
			return nil, fmt.Errorf("scan policy: %w", err)
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate policies: %w", err)
	}
	rows.Close()
	if len(items) == 0 {
		return items, nil
	}
	ids := make([]int64, len(items))
	byID := make(map[int64]int, len(items))
	for i := range items {
		ids[i] = items[i].ID
		byID[items[i].ID] = i
		items[i].Premiums = []model.PolicyPremium{}
	}
	premiums, err := r.db.Query(ctx, `SELECT policy_id,id,premium_amount,payment_frequency,effective_date::text,expiry_date::text,status FROM policy_premium WHERE is_current=TRUE AND policy_id=ANY($1::bigint[]) AND LOWER(status)='active' ORDER BY policy_id,effective_date DESC,id`, ids)
	if err != nil {
		return nil, fmt.Errorf("list package premiums: %w", err)
	}
	defer premiums.Close()
	for premiums.Next() {
		var policyID int64
		var premium model.PolicyPremium
		if err := premiums.Scan(&policyID, &premium.ID, &premium.PremiumAmount, &premium.PaymentFrequency, &premium.EffectiveDate, &premium.ExpiryDate, &premium.Status); err != nil {
			return nil, err
		}
		i := byID[policyID]
		items[i].Premiums = append(items[i].Premiums, premium)
	}
	return items, premiums.Err()
}

func (r *PolicyRepository) FindByID(ctx context.Context, id int64) (*model.Policy, error) {
	return r.loadPolicy(ctx, id, r.db.QueryRow(ctx, `SELECT `+policyColumns+` FROM policy
		JOIN scheme ON scheme.id = policy.scheme_id
		WHERE policy.is_current=TRUE AND scheme.is_current=TRUE AND policy.id = $1`, id))
}

func (r *PolicyRepository) FindVisibleByID(ctx context.Context, userID, id int64) (*model.Policy, error) {
	return r.loadPolicy(ctx, id, r.db.QueryRow(ctx, AssignedOrganisationHierarchy+
		`SELECT `+policyColumns+visiblePolicies+` AND policy.id = $2`, userID, id))
}

func (r *PolicyRepository) loadPolicy(ctx context.Context, id int64, row pgx.Row) (*model.Policy, error) {
	item, err := scanPolicy(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPolicyNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find policy: %w", err)
	}
	rows, err := r.db.Query(ctx, `SELECT ps.service_id,s.service_name,s.service_code,ps.coverage_percentage,ps.copayment_amount,ps.quantity_limit,ps.amount_limit,ps.requires_authorization,ps.waiting_period_days,ps.status,ps.unit_price FROM policy_service ps JOIN service s ON s.id=ps.service_id WHERE ps.is_current=TRUE AND s.is_current=TRUE AND ps.policy_id=$1 AND LOWER(ps.status)='active' ORDER BY ps.id`, id)
	if err != nil {
		return nil, err
	}
	item.Services = []model.PolicyService{}
	for rows.Next() {
		var v model.PolicyService
		if err = rows.Scan(&v.ServiceID, &v.ServiceName, &v.ServiceCode, &v.CoveragePercentage, &v.CopaymentAmount, &v.QuantityLimit, &v.AmountLimit, &v.RequiresAuthorization, &v.WaitingPeriodDays, &v.Status, &v.UnitPrice); err != nil {
			rows.Close()
			return nil, err
		}
		item.Services = append(item.Services, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = r.db.Query(ctx, `SELECT id,premium_amount,payment_frequency,effective_date::text,expiry_date::text,status FROM policy_premium WHERE is_current=TRUE AND policy_id=$1 AND LOWER(status)='active' ORDER BY effective_date DESC,id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	item.Premiums = []model.PolicyPremium{}
	for rows.Next() {
		var v model.PolicyPremium
		if err = rows.Scan(&v.ID, &v.PremiumAmount, &v.PaymentFrequency, &v.EffectiveDate, &v.ExpiryDate, &v.Status); err != nil {
			return nil, err
		}
		item.Premiums = append(item.Premiums, v)
	}
	return item, rows.Err()
}

func (r *PolicyRepository) Create(ctx context.Context, item *model.Policy) (*model.Policy, error) {
	if len(item.Premiums) != 1 {
		return nil, errors.New("exactly one premium is required")
	}
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("policy creation requires transaction support")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin policy transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	created, err := createPolicyIn(ctx, tx, item)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit policy: %w", err)
	}
	return created, nil
}

// createPolicyIn writes a package, its services and its premium using tx, so a
// caller can create it inside a larger transaction (see SchemeRepository.Create).
func createPolicyIn(ctx context.Context, tx DBTX, item *model.Policy) (*model.Policy, error) {
	if len(item.Premiums) != 1 {
		return nil, errors.New("exactly one premium is required")
	}
	for _, benefit := range item.Services {
		var offered bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1`+offeredSchemeServices+` AND s.id=$2)`, item.SchemeID, benefit.ServiceID).Scan(&offered); err != nil {
			return nil, fmt.Errorf("check provider service: %w", err)
		}
		if !offered {
			return nil, ErrPackageServiceUnavailable
		}
	}
	created, err := scanPolicy(tx.QueryRow(ctx, `WITH inserted AS (
		INSERT INTO policy (policy_code, name, description, scheme_id,
			effective_date, expiry_date, status, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, policy_code, name, description, scheme_id, effective_date,
			expiry_date, status, created_by, created_at
	)
	SELECT inserted.id, inserted.policy_code, inserted.name, inserted.description,
		inserted.scheme_id, scheme.name, inserted.effective_date,
		inserted.expiry_date, inserted.status, inserted.created_by, inserted.created_at
	FROM inserted JOIN scheme ON scheme.id = inserted.scheme_id
`, item.PolicyCode, item.Name, item.Description, item.SchemeID,
		item.EffectiveDate, item.ExpiryDate, item.Status, item.CreatedBy))
	if err != nil {
		return nil, fmt.Errorf("create policy: %w", err)
	}
	for _, benefit := range item.Services {
		_, err := tx.Exec(ctx, `INSERT INTO policy_service (policy_id, service_id, coverage_percentage, copayment_amount, quantity_limit, amount_limit, requires_authorization, waiting_period_days, status, unit_price, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, created.ID, benefit.ServiceID, benefit.CoveragePercentage, benefit.CopaymentAmount, benefit.QuantityLimit, benefit.AmountLimit, benefit.RequiresAuthorization, benefit.WaitingPeriodDays, benefit.Status, benefit.UnitPrice, item.CreatedBy)
		if err != nil {
			return nil, fmt.Errorf("create policy service: %w", err)
		}
	}
	for _, premium := range item.Premiums {
		_, err := tx.Exec(ctx, `INSERT INTO policy_premium (policy_id, premium_amount, payment_frequency, effective_date, expiry_date, status, created_by) VALUES ($1,$2,$3,$4::text::date,$5::text::date,$6,$7)`, created.ID, premium.PremiumAmount, premium.PaymentFrequency, premium.EffectiveDate, premium.ExpiryDate, premium.Status, item.CreatedBy)
		if err != nil {
			return nil, fmt.Errorf("create policy premium: %w", err)
		}
	}
	created.Services = item.Services
	created.Premiums = item.Premiums
	return created, nil
}

func scanPolicy(row rowScanner) (*model.Policy, error) {
	var item model.Policy
	err := row.Scan(&item.ID, &item.PolicyCode, &item.Name, &item.Description,
		&item.SchemeID, &item.SchemeName, &item.EffectiveDate, &item.ExpiryDate,
		&item.Status, &item.CreatedBy, &item.CreatedAt)
	return &item, err
}

func (r *PolicyRepository) ListServices(ctx context.Context) ([]model.ServiceOption, error) {
	rows, err := r.db.Query(ctx, `SELECT id, service_code, service_name FROM service WHERE is_current=TRUE AND LOWER(status) = 'active' ORDER BY service_name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.ServiceOption, 0)
	for rows.Next() {
		var item model.ServiceOption
		if err := rows.Scan(&item.ID, &item.ServiceCode, &item.ServiceName); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Only active, currently effective provider services belong in the selector.
// offeredProviderServices limits provider_service ps, provider p and service s
// to services a provider currently offers.
const offeredProviderServices = ` ps.is_current=TRUE AND p.is_current=TRUE AND s.is_current=TRUE
 AND LOWER(p.status) = 'active' AND LOWER(s.status) = 'active'
 AND LOWER(ps.status) = 'active' AND ps.effective_from <= CURRENT_DATE
 AND (ps.effective_to IS NULL OR ps.effective_to >= CURRENT_DATE) `

// offeredServicesFor is the FROM/WHERE for the services a scheme's provider
// currently offers; schemeParam is the placeholder holding the scheme id.
func offeredServicesFor(schemeParam string) string {
	return ` FROM provider_service ps
 JOIN provider p ON p.id = ps.provider_id
 JOIN scheme sc ON sc.organisation_unit_id = p.organisation_unit_id
 JOIN service s ON s.id = ps.service_id
 WHERE sc.is_current=TRUE AND sc.id = ` + schemeParam + ` AND` + offeredProviderServices
}

var offeredSchemeServices = offeredServicesFor("$1")

var ErrPackageServiceUnavailable = errors.New("selected service is not currently offered by the scheme organisation's provider")

func (r *PolicyRepository) ListSchemeServices(ctx context.Context, userID, schemeID int64) ([]model.ServiceOption, error) {
	// The user sees the services of a scheme in any organisation unit they are
	// assigned to or that sits below one of their units, as elsewhere in the app.
	rows, err := r.db.Query(ctx, AssignedOrganisationHierarchy+`SELECT id,service_code,service_name,service_cost FROM (
 SELECT DISTINCT ON (s.id) s.id,s.service_code,s.service_name,ps.service_cost`+offeredServicesFor("$2")+`
 AND sc.organisation_unit_id IN (SELECT id FROM accessible)
 ORDER BY s.id,ps.effective_from DESC,ps.id DESC
) offered ORDER BY service_name,id`, userID, schemeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.ServiceOption{}
	for rows.Next() {
		var item model.ServiceOption
		if err := rows.Scan(&item.ID, &item.ServiceCode, &item.ServiceName, &item.ServiceCost); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// ListOrganisationServices lists the services the provider of an organisation
// unit currently offers: what a package of a scheme registered there may include.
func (r *PolicyRepository) ListOrganisationServices(ctx context.Context, unitID int64) ([]model.ServiceOption, error) {
	rows, err := r.db.Query(ctx, `SELECT id,service_code,service_name,service_cost FROM (
 SELECT DISTINCT ON (s.id) s.id,s.service_code,s.service_name,ps.service_cost FROM provider_service ps
 JOIN provider p ON p.id = ps.provider_id
 JOIN service s ON s.id = ps.service_id
 WHERE p.organisation_unit_id = $1 AND`+offeredProviderServices+`
 ORDER BY s.id,ps.effective_from DESC,ps.id DESC
) offered ORDER BY service_name,id`, unitID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.ServiceOption{}
	for rows.Next() {
		var item model.ServiceOption
		if err := rows.Scan(&item.ID, &item.ServiceCode, &item.ServiceName, &item.ServiceCost); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const enrollmentPolicyScope = ` FROM policy
 JOIN scheme ON scheme.id=policy.scheme_id
 JOIN accessible ON accessible.id=scheme.organisation_unit_id
 WHERE policy.is_current=TRUE AND scheme.is_current=TRUE AND LOWER(policy.status)='active' AND LOWER(scheme.status)='active' AND scheme.is_active=TRUE `

func (r *PolicyRepository) ListEnrollmentPolicies(ctx context.Context, userID int64) ([]model.Policy, error) {
	rows, err := r.db.Query(ctx, schemeOrganisationUnits+`SELECT `+policyColumns+enrollmentPolicyScope+` ORDER BY policy.name,policy.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.Policy{}
	for rows.Next() {
		item, err := scanPolicy(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}
func (r *PolicyRepository) CanEnrollPolicy(ctx context.Context, userID, policyID int64) (bool, error) {
	var allowed bool
	err := r.db.QueryRow(ctx, schemeOrganisationUnits+`SELECT EXISTS(SELECT 1`+enrollmentPolicyScope+` AND policy.id=$2)`, userID, policyID).Scan(&allowed)
	return allowed, err
}

func (r *PolicyRepository) Update(ctx context.Context, item *model.Policy) (*model.Policy, error) {
	if len(item.Premiums) != 1 {
		return nil, errors.New("exactly one premium is required")
	}
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("package update requires transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var id int64
	if err = tx.QueryRow(ctx, `SELECT id FROM policy WHERE is_current=TRUE AND id=$1 FOR UPDATE`, item.ID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPolicyNotFound
	} else if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, s := range item.Services {
		var offered bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1`+offeredSchemeServices+` AND s.id=$2)`, item.SchemeID, s.ServiceID).Scan(&offered); err != nil {
			return nil, err
		}
		if !offered {
			return nil, ErrPackageServiceUnavailable
		}
		ids = append(ids, s.ServiceID)
	}
	if _, err = tx.Exec(ctx, `UPDATE policy SET policy_code=$2,name=$3,description=$4,scheme_id=$5,effective_date=$6,expiry_date=$7,updated_at=CURRENT_TIMESTAMP,updated_by=$8 WHERE id=$1`, item.ID, item.PolicyCode, item.Name, item.Description, item.SchemeID, item.EffectiveDate, item.ExpiryDate, item.CreatedBy); err != nil {
		return nil, err
	}
	// Preserve service IDs referenced by utilization and retain their benefit settings.
	if _, err = tx.Exec(ctx, `UPDATE policy_service SET status='INACTIVE' WHERE policy_id=$1 AND NOT(service_id=ANY($2::bigint[]))`, item.ID, ids); err != nil {
		return nil, err
	}
	for _, s := range item.Services {
		tag, err := tx.Exec(ctx, `UPDATE policy_service SET status='ACTIVE' WHERE is_current=TRUE AND policy_id=$1 AND service_id=$2`, item.ID, s.ServiceID)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			if _, err = tx.Exec(ctx, `INSERT INTO policy_service(policy_id,service_id,coverage_percentage,copayment_amount,requires_authorization,waiting_period_days,status,created_by) VALUES($1,$2,100,0,FALSE,0,'ACTIVE',$3)`, item.ID, s.ServiceID, item.CreatedBy); err != nil {
				return nil, err
			}
		}
	}
	if err = replaceChangedPremium(ctx, tx, item); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, item.ID)
}

// The caller locks the package before checking and replacing its premium.
func replaceChangedPremium(ctx context.Context, tx pgx.Tx, item *model.Policy) error {
	p := item.Premiums[0]
	var current model.PolicyPremium
	err := tx.QueryRow(ctx, `SELECT premium_amount,payment_frequency FROM policy_premium
 WHERE is_current=TRUE AND policy_id=$1 AND LOWER(status)='active' ORDER BY effective_date DESC,id DESC LIMIT 1 FOR UPDATE`, item.ID).Scan(&current.PremiumAmount, &current.PaymentFrequency)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil && current.PremiumAmount != nil && p.PremiumAmount != nil && *current.PremiumAmount == *p.PremiumAmount && current.PaymentFrequency == p.PaymentFrequency {
		return nil
	}
	today := time.Now().In(time.FixedZone("EAT", 3*60*60)).Format("2006-01-02")
	if _, err = tx.Exec(ctx, `UPDATE policy_premium SET expiry_date=$2::text::date,status='INACTIVE' WHERE is_current=TRUE AND policy_id=$1 AND LOWER(status)='active'`, item.ID, today); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO policy_premium(policy_id,premium_amount,payment_frequency,effective_date,expiry_date,status,created_by) VALUES($1,$2,$3,$4::text::date,NULL,'ACTIVE',$5)`, item.ID, p.PremiumAmount, p.PaymentFrequency, today, item.CreatedBy)
	return err
}
