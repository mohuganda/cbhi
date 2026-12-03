package repository

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrProviderOutsideScope = errors.New("provider is not linked to your active organisation assignments")
var ErrServiceUnavailable = errors.New("selected service is not active or does not exist")

type ProviderServiceRepository struct{ db DBTX }

func NewProviderServiceRepository(db DBTX) *ProviderServiceRepository {
	return &ProviderServiceRepository{db: db}
}

const userProviderScope = ` FROM provider p
 JOIN organisation_unit_hierrachy unit ON unit.id = p.organisation_unit_id
 WHERE p.is_current=TRUE AND unit.is_current=TRUE AND LOWER(p.status) = 'active' AND unit.status = 'ACTIVE'
 AND EXISTS (SELECT 1 FROM user_organization membership
 WHERE membership.user_id = $1 AND membership.organisation_unit_id = p.organisation_unit_id
 AND membership.status = 'ACTIVE' AND membership.effective_from <= CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)) `

// Providers lists the user's providers, starting with the one for their primary
// organisation, which the Add service form uses as the current provider.
func (r *ProviderServiceRepository) Providers(ctx context.Context, userID int64) ([]model.ProviderOption, error) {
	rows, err := r.db.Query(ctx, `SELECT p.id,p.organisation_unit_id,unit.org_unit_name,p.provider_code`+userProviderScope+`
 ORDER BY EXISTS (SELECT 1 FROM user_organization primary_membership
 WHERE primary_membership.user_id = $1 AND primary_membership.organisation_unit_id = p.organisation_unit_id
 AND primary_membership.is_primary = TRUE AND primary_membership.status = 'ACTIVE') DESC,
 unit.org_unit_name,p.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.ProviderOption{}
	for rows.Next() {
		var item model.ProviderOption
		if err := rows.Scan(&item.ID, &item.OrganisationUnitID, &item.Name, &item.Code); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *ProviderServiceRepository) List(ctx context.Context, userID int64) ([]model.ProviderService, error) {
	rows, err := r.db.Query(ctx, `WITH permitted AS (SELECT p.id,unit.org_unit_name`+userProviderScope+`)
 SELECT ps.id,ps.provider_id,permitted.org_unit_name,ps.service_id,s.service_name,s.service_code,
 ps.service_cost,ps.effective_from::text,ps.effective_to::text,ps.status,ps.remarks
 FROM provider_service ps JOIN permitted ON permitted.id=ps.provider_id JOIN service s ON s.id=ps.service_id
 WHERE ps.is_current=TRUE AND s.is_current=TRUE ORDER BY s.service_name,ps.effective_from DESC,ps.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.ProviderService{}
	for rows.Next() {
		var item model.ProviderService
		if err := rows.Scan(&item.ID, &item.ProviderID, &item.ProviderName, &item.ServiceID, &item.ServiceName, &item.ServiceCode, &item.ServiceCost, &item.EffectiveFrom, &item.EffectiveTo, &item.Status, &item.Remarks); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *ProviderServiceRepository) Create(ctx context.Context, userID int64, username string, input model.CreateProviderService) (*model.ProviderService, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("provider service creation requires transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	item := &model.ProviderService{ProviderID: input.ProviderID, ServiceCost: *input.ServiceCost, EffectiveFrom: input.EffectiveFrom, EffectiveTo: input.EffectiveTo, Remarks: input.Remarks, Status: "ACTIVE"}
	err = tx.QueryRow(ctx, `SELECT unit.org_unit_name`+userProviderScope+` AND p.id=$2 FOR SHARE OF p,unit`, userID, input.ProviderID).Scan(&item.ProviderName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrProviderOutsideScope
	}
	if err != nil {
		return nil, err
	}
	if input.ServiceID > 0 {
		err = tx.QueryRow(ctx, `SELECT id,service_name,service_code FROM service WHERE is_current=TRUE AND id=$1 AND LOWER(status)='active' FOR SHARE`, input.ServiceID).Scan(&item.ServiceID, &item.ServiceName, &item.ServiceCode)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrServiceUnavailable
		}
	} else {
		err = tx.QueryRow(ctx, `INSERT INTO service(service_code,service_name,service_type,description,status) VALUES($1,$2,$3,$4,'ACTIVE') RETURNING id,service_name,service_code`, input.ServiceCode, input.ServiceName, input.ServiceType, input.Description).Scan(&item.ServiceID, &item.ServiceName, &item.ServiceCode)
	}
	if err != nil {
		return nil, fmt.Errorf("resolve service: %w", err)
	}
	err = tx.QueryRow(ctx, `INSERT INTO provider_service(provider_id,service_id,effective_from,effective_to,status,remarks,created_by,service_cost) VALUES($1,$2,$3::text::date,$4::text::date,'ACTIVE',$5,$6,$7) RETURNING id`, input.ProviderID, item.ServiceID, input.EffectiveFrom, input.EffectiveTo, input.Remarks, username, input.ServiceCost).Scan(&item.ID)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return item, nil
}
