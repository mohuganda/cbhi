package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrFinancialContext = errors.New("Your account must be attached to exactly one current scheme through its assigned organisation before costs can be saved")

var ErrAdministrativeCostOrganisation = errors.New("an active primary organisation assignment is required")

type AdministrativeCostRepository struct{ db DBTX }

func NewAdministrativeCostRepository(db DBTX) *AdministrativeCostRepository {
	return &AdministrativeCostRepository{db: db}
}

func (r *AdministrativeCostRepository) List(ctx context.Context, userID int64) ([]model.AdministrativeCost, error) {
	rows, err := r.db.Query(ctx, AssignedOrganisationHierarchy+`
 SELECT cost.id, cost.organisation_unit_id, unit.org_unit_name, to_char(cost.month,'YYYY-MM'), cost.amount, CASE WHEN cost.details IS NULL THEN NULL ELSE cost.details || jsonb_build_object('scheme_id',COALESCE(s.id::text,cost.scheme_key),'scheme_name',s.name,'facility_name',unit.org_unit_name) END, cost.created_at, cost.updated_at
 FROM administrative_cost cost JOIN accessible scope ON scope.id=cost.organisation_unit_id
 JOIN organisation_unit_hierrachy unit ON unit.id=cost.organisation_unit_id
 LEFT JOIN scheme s ON s.id::text=cost.scheme_key
 ORDER BY cost.month DESC, unit.org_unit_name, cost.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	costs := make([]model.AdministrativeCost, 0)
	for rows.Next() {
		var cost model.AdministrativeCost
		if err := rows.Scan(&cost.ID, &cost.OrganisationUnitID, &cost.OrganisationName, &cost.Month, &cost.Amount, &cost.Details, &cost.CreatedAt, &cost.UpdatedAt); err != nil {
			return nil, err
		}
		costs = append(costs, cost)
	}
	return costs, rows.Err()
}

func (r *AdministrativeCostRepository) Save(ctx context.Context, userID int64, month string, amount float64) (*model.AdministrativeCost, error) {
	return r.SaveDetails(ctx, userID, month, amount, nil)
}

func (r *AdministrativeCostRepository) SaveDetails(ctx context.Context, userID int64, month string, amount float64, details *model.FinancialDetails) (*model.AdministrativeCost, error) {
	var cost model.AdministrativeCost
	var payload []byte
	scheme, facility := "", ""
	var recordID int64
	if details != nil {
		if err := r.resolveFinancialContext(ctx, userID, month, details); err != nil {
			return nil, err
		}
		var err error
		payload, err = json.Marshal(details)
		if err != nil {
			return nil, err
		}
		recordID = details.RecordID
		scheme = details.SchemeID
		// Location is mapped through the scheme, not captured as a record key.
		facility = ""
	}
	err := r.db.QueryRow(ctx, `WITH organisation AS (
 SELECT unit.id, unit.org_unit_name FROM user_organization membership
 JOIN organisation_unit_hierrachy unit ON unit.id=membership.organisation_unit_id
 WHERE membership.user_id=$1 AND membership.status='ACTIVE'
 AND membership.effective_from<=CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to>=CURRENT_DATE)
 AND unit.is_current=TRUE AND unit.status='ACTIVE'
 AND ($7::bigint=0 OR EXISTS(SELECT 1 FROM administrative_cost existing WHERE existing.id=$7 AND existing.organisation_unit_id=unit.id AND existing.month=$2::date))
 ORDER BY membership.is_primary DESC, membership.effective_from DESC, membership.id DESC LIMIT 1
 ), updated AS (
 UPDATE administrative_cost cost SET amount=$3,details=CASE WHEN $4::jsonb IS NULL THEN NULL ELSE $4::jsonb || jsonb_build_object('period_date',COALESCE(cost.details->>'period_date',to_char(cost.created_at,'YYYY-MM-DD'))) END,updated_by=$1,updated_at=CURRENT_TIMESTAMP
 FROM organisation WHERE cost.id=$7 AND cost.organisation_unit_id=organisation.id
 RETURNING cost.id,cost.organisation_unit_id,cost.month,cost.amount,cost.details,cost.created_at,cost.updated_at
 ), inserted AS (
 INSERT INTO administrative_cost(organisation_unit_id,month,amount,created_by,updated_by,details,scheme_key,facility_key)
 SELECT id,$2::date,$3,$1,$1,CASE WHEN $4::jsonb IS NULL THEN NULL ELSE $4::jsonb || jsonb_build_object('period_date',to_char(CURRENT_DATE,'YYYY-MM-DD')) END,$5,$6 FROM organisation WHERE $7::bigint=0
 RETURNING id,organisation_unit_id,month,amount,details,created_at,updated_at
 ), saved AS (
 SELECT * FROM updated UNION ALL SELECT * FROM inserted
 ) SELECT saved.id,saved.organisation_unit_id,organisation.org_unit_name,to_char(saved.month,'YYYY-MM'),saved.amount,CASE WHEN saved.details IS NULL THEN NULL ELSE saved.details || jsonb_build_object('scheme_name',s.name,'facility_name',organisation.org_unit_name) END,saved.created_at,saved.updated_at
 FROM saved JOIN organisation ON organisation.id=saved.organisation_unit_id
 LEFT JOIN scheme s ON s.id::text=COALESCE(saved.details->>'scheme_id','')`, userID, month+"-01", amount, payload, scheme, facility, recordID).Scan(&cost.ID, &cost.OrganisationUnitID, &cost.OrganisationName, &cost.Month, &cost.Amount, &cost.Details, &cost.CreatedAt, &cost.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrAdministrativeCostOrganisation
	}
	if err != nil {
		return nil, err
	}
	return &cost, nil
}

// Resolve the scheme from the authenticated account's organisation assignment.
// No submitted scheme or location identifiers are trusted or required.
func (r *AdministrativeCostRepository) resolveFinancialContext(ctx context.Context, userID int64, month string, d *model.FinancialDetails) error {
	var resolved model.FinancialDetails
	err := r.db.QueryRow(ctx, `WITH assigned AS (
 SELECT unit.id FROM user_organization membership
 JOIN organisation_unit_hierrachy unit ON unit.id=membership.organisation_unit_id
 WHERE membership.user_id=$1 AND membership.status='ACTIVE'
 AND membership.effective_from<=CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to>=CURRENT_DATE)
 AND unit.is_current=TRUE AND unit.status='ACTIVE'
 AND ($2::bigint=0 OR EXISTS(SELECT 1 FROM administrative_cost c WHERE c.id=$2 AND c.organisation_unit_id=unit.id AND c.month=$3::date))
 ORDER BY membership.is_primary DESC,membership.effective_from DESC,membership.id DESC LIMIT 1
 ), candidate AS (
 SELECT s.id FROM scheme s JOIN assigned unit ON unit.id=s.organisation_unit_id
 WHERE s.is_current=TRUE
 ) SELECT jsonb_build_object('scheme_id',id::text) FROM candidate
 WHERE (SELECT COUNT(*) FROM candidate)=1`, userID, d.RecordID, month+"-01").Scan(&resolved)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrFinancialContext
	}
	if err != nil {
		return err
	}
	d.SchemeID = resolved.SchemeID
	d.SchemeName = ""
	d.FacilityName = ""
	d.District = ""
	d.Region = ""
	d.OnboardDate = ""
	return nil
}

// Delete uses the same accessible organisation scope as the saved-record list.
func (r *AdministrativeCostRepository) Delete(ctx context.Context, userID, id int64) (bool, error) {
	result, err := r.db.Exec(ctx, AssignedOrganisationHierarchy+`
 DELETE FROM administrative_cost cost USING accessible scope
 WHERE cost.id=$2 AND cost.organisation_unit_id=scope.id`, userID, id)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() > 0, nil
}
