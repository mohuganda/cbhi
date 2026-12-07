package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type OrganisationRepository struct{ db DBTX }

func NewOrganisationRepository(db DBTX) *OrganisationRepository {
	return &OrganisationRepository{db: db}
}

// ListPage returns organisations owned by units in the user's scope.
func (r *OrganisationRepository) ListPage(ctx context.Context, userID int64, page, pageSize int) ([]model.Organisation, int64, error) {
	var total int64
	if err := r.db.QueryRow(ctx, AccessibleUnits(ctx)+`SELECT COUNT(*) FROM organization
		WHERE is_current=TRUE AND organisation_unit_id IN (SELECT id FROM accessible)`, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count organisations: %w", err)
	}
	rows, err := r.db.Query(ctx, AccessibleUnits(ctx)+`SELECT organization.id, organization.code, organization.name,
		organization.type_id, organisation_type.name, organization.parent, organization.location,
		organization.registration_number, organization.tax_identificationo_number,
		organization.phone_number, organization.email, organization.registration_date,
		organization.created_by, organization.created_at, organization.organisation_unit_id, COALESCE(unit.org_unit_name, '')
		FROM organization JOIN organisation_type ON organisation_type.id = organization.type_id
		LEFT JOIN organisation_unit_hierrachy unit ON unit.id = organization.organisation_unit_id
		WHERE organization.is_current=TRUE AND organization.organisation_unit_id IN (SELECT id FROM accessible)
		ORDER BY organization.name, organization.id LIMIT $2 OFFSET $3`, userID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list organisations: %w", err)
	}
	defer rows.Close()
	items := make([]model.Organisation, 0)
	for rows.Next() {
		var item model.Organisation
		if err := scanOrganisation(rows, &item); err != nil {
			return nil, 0, fmt.Errorf("scan organisation: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate organisations: %w", err)
	}
	return items, total, nil
}

func (r *OrganisationRepository) Create(ctx context.Context, item *model.Organisation) (*model.Organisation, error) {
	created := &model.Organisation{}
	err := scanOrganisation(r.db.QueryRow(ctx, `WITH inserted AS (
	INSERT INTO organization (
		code, name, type_id, parent, location, registration_number,
		tax_identificationo_number, phone_number, email, registration_date, created_by, organisation_unit_id
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
		-- Owned by the chosen unit, otherwise the creator's primary unit.
		COALESCE($12, (SELECT membership.organisation_unit_id FROM "user" creator
		 JOIN user_organization membership ON membership.user_id = creator.id
		 WHERE creator.username = $13 AND creator.is_current = TRUE AND membership.status = 'ACTIVE'
		 AND membership.effective_from <= CURRENT_DATE AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
		 ORDER BY membership.is_primary DESC, membership.effective_from DESC, membership.id DESC LIMIT 1)))
	RETURNING id, code, name, type_id, parent, location, registration_number,
		tax_identificationo_number, phone_number, email, registration_date,
		created_by, created_at, organisation_unit_id
	)
	SELECT inserted.id, inserted.code, inserted.name, inserted.type_id,
		organisation_type.name, inserted.parent, inserted.location,
		inserted.registration_number, inserted.tax_identificationo_number,
		inserted.phone_number, inserted.email, inserted.registration_date,
		inserted.created_by, inserted.created_at, inserted.organisation_unit_id, COALESCE(unit.org_unit_name, '')
	FROM inserted JOIN organisation_type ON organisation_type.id = inserted.type_id
	LEFT JOIN organisation_unit_hierrachy unit ON unit.id = inserted.organisation_unit_id`, item.Code, item.Name, item.TypeID,
		item.ParentID, item.LocationID, item.RegistrationNumber,
		item.TaxIdentificationNumber, item.PhoneNumber, item.Email,
		item.RegistrationDate, item.CreatedBy, item.OrganisationUnitID, item.CreatedBy), created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errors.New("organisation type not found")
	}
	if err != nil {
		return nil, fmt.Errorf("create organisation: %w", err)
	}
	return created, nil
}

func (r *OrganisationRepository) ListTypes(ctx context.Context) ([]model.OrganisationType, error) {
	rows, err := r.db.Query(ctx, `SELECT id, code, name FROM organisation_type WHERE is_current=TRUE ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list organisation types: %w", err)
	}
	defer rows.Close()
	items := make([]model.OrganisationType, 0)
	for rows.Next() {
		var item model.OrganisationType
		if err := rows.Scan(&item.ID, &item.Code, &item.Name); err != nil {
			return nil, fmt.Errorf("scan organisation type: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanOrganisation(row rowScanner, item *model.Organisation) error {
	return row.Scan(&item.ID, &item.Code, &item.Name, &item.TypeID, &item.TypeName,
		&item.ParentID, &item.LocationID, &item.RegistrationNumber,
		&item.TaxIdentificationNumber, &item.PhoneNumber, &item.Email,
		&item.RegistrationDate, &item.CreatedBy, &item.CreatedAt, &item.OrganisationUnitID, &item.OrganisationUnitName)
}

// ErrOrganisationNotFound means the organisation does not exist or is outside the user's scope.
var ErrOrganisationNotFound = errors.New("organisation not found")

// SetUnit moves an organisation the user can reach to another unit; the handler checks the new unit's scope.
func (r *OrganisationRepository) SetUnit(ctx context.Context, userID, organisationID, unitID int64, updatedBy string) error {
	tag, err := r.db.Exec(ctx, AccessibleUnits(ctx)+`UPDATE organization SET organisation_unit_id = $3, updated_by = $4, updated_at = CURRENT_TIMESTAMP
 WHERE id = $2 AND is_current = TRUE AND organisation_unit_id IN (SELECT id FROM accessible)`, userID, organisationID, unitID, updatedBy)
	if err != nil {
		return fmt.Errorf("set organisation unit: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrOrganisationNotFound
	}
	return nil
}
