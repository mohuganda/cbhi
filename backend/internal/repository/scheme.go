package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type SchemeRepository struct{ db DBTX }

func NewSchemeRepository(db DBTX) *SchemeRepository { return &SchemeRepository{db: db} }

const schemeColumns = `scheme.id, scheme.scheme_code, scheme.name, scheme.scheme_type,
	scheme.description, scheme.registration_number, scheme.start_date, scheme.end_date,
	scheme.status, scheme.is_active, scheme.created_at, scheme.created_by,
	scheme.organisation_unit_id, organisation_unit_hierrachy.org_unit_name`

// Direct organisation scope for scheme changes and related operations.
const schemeOrganisationUnits = `WITH accessible(id) AS (
 SELECT DISTINCT unit.id
 FROM user_organization membership
 JOIN organisation_unit_hierrachy unit ON unit.id = membership.organisation_unit_id
 WHERE membership.user_id = $1 AND membership.status = 'ACTIVE'
 AND membership.effective_from <= CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
 AND unit.is_current=TRUE AND unit.status = 'ACTIVE'
) `

func (r *SchemeRepository) List(ctx context.Context, userID int64) ([]model.Scheme, error) {
	items, _, err := r.ListPage(ctx, userID, 1, 1_000_000)
	return items, err
}

func (r *SchemeRepository) ListPage(ctx context.Context, userID int64, page, pageSize int) ([]model.Scheme, int64, error) {
	var total int64
	if err := r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT COUNT(*) FROM scheme
 JOIN accessible ON accessible.id = scheme.organisation_unit_id WHERE scheme.is_current=TRUE`, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count schemes: %w", err)
	}
	rows, err := r.db.Query(ctx, AssignedOrganisationHierarchy+`SELECT `+schemeColumns+` FROM scheme
        JOIN accessible ON accessible.id = scheme.organisation_unit_id
		JOIN organisation_unit_hierrachy ON organisation_unit_hierrachy.id = scheme.organisation_unit_id
		WHERE scheme.is_current=TRUE
		ORDER BY scheme.name, scheme.id LIMIT $2 OFFSET $3`, userID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list schemes: %w", err)
	}
	defer rows.Close()
	items := make([]model.Scheme, 0)
	for rows.Next() {
		item, err := scanScheme(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan scheme: %w", err)
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate schemes: %w", err)
	}
	return items, total, nil
}

// Create registers a scheme. Packages given with it are created in the same
// transaction: if any of them fails, the scheme is not registered either.
func (r *SchemeRepository) Create(ctx context.Context, item *model.Scheme) (*model.Scheme, error) {
	if len(item.Packages) == 0 {
		return createSchemeIn(ctx, r.db, item)
	}
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("scheme creation with packages requires transaction support")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin scheme transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	created, err := createSchemeIn(ctx, tx, item)
	if err != nil {
		return nil, err
	}
	for i := range item.Packages {
		pkg := item.Packages[i]
		pkg.SchemeID = created.ID
		saved, err := createPolicyIn(ctx, tx, &pkg)
		if err != nil {
			return nil, &PackageError{Index: i, Code: pkg.PolicyCode, Err: err}
		}
		created.Packages = append(created.Packages, *saved)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit scheme: %w", err)
	}
	return created, nil
}

// PackageError names the package that stopped a scheme from being registered.
type PackageError struct {
	Index int
	Code  string
	Err   error
}

func (e *PackageError) Error() string {
	return fmt.Sprintf("package %d (%s): %v", e.Index+1, e.Code, e.Err)
}
func (e *PackageError) Unwrap() error { return e.Err }

func createSchemeIn(ctx context.Context, db DBTX, item *model.Scheme) (*model.Scheme, error) {
	created, err := scanScheme(db.QueryRow(ctx, `WITH inserted AS (
		INSERT INTO scheme (scheme_code, name, scheme_type, description,
			registration_number, start_date, end_date, status, is_active,
			created_by, organisation_unit_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, scheme_code, name, scheme_type, description,
			registration_number, start_date, end_date, status, is_active,
			created_at, created_by, organisation_unit_id
	)
	SELECT inserted.id, inserted.scheme_code, inserted.name, inserted.scheme_type,
		inserted.description, inserted.registration_number, inserted.start_date,
		inserted.end_date, inserted.status, inserted.is_active, inserted.created_at,
		inserted.created_by, inserted.organisation_unit_id, organisation_unit_hierrachy.org_unit_name
	FROM inserted JOIN organisation_unit_hierrachy ON organisation_unit_hierrachy.id = inserted.organisation_unit_id`,
		item.SchemeCode, item.Name, item.SchemeType, item.Description,
		item.RegistrationNumber, item.StartDate, item.EndDate, item.Status,
		item.IsActive, item.CreatedBy, item.OrganisationID))
	if err != nil {
		return nil, fmt.Errorf("create scheme: %w", err)
	}
	return created, nil
}

func scanScheme(row rowScanner) (*model.Scheme, error) {
	var item model.Scheme
	err := row.Scan(&item.ID, &item.SchemeCode, &item.Name, &item.SchemeType,
		&item.Description, &item.RegistrationNumber, &item.StartDate, &item.EndDate,
		&item.Status, &item.IsActive, &item.CreatedAt, &item.CreatedBy,
		&item.OrganisationID, &item.OrganisationName)
	return &item, err
}

func (r *SchemeRepository) ListOrganisationUnits(ctx context.Context, userID int64) ([]OrganisationUnit, error) {
	return NewOrganisationRepository(r.db).listUnits(ctx, userID, false)
}

func (r *SchemeRepository) CanAccessOrganisation(ctx context.Context, userID, unitID int64) (bool, error) {
	var allowed bool
	err := r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT EXISTS(SELECT 1 FROM accessible WHERE id = $2)`, userID, unitID).Scan(&allowed)
	return allowed, err
}

// Update checks the existing scheme scope in the same statement as the write.
func (r *SchemeRepository) Update(ctx context.Context, userID int64, item *model.Scheme) (*model.Scheme, error) {
	updated, err := scanScheme(r.db.QueryRow(ctx, schemeOrganisationUnits+`, changed AS (
 UPDATE scheme SET scheme_code=$3, name=$4, scheme_type=$5, description=$6,
 registration_number=$7, start_date=$8, end_date=$9, status=$10, is_active=$11,
 organisation_unit_id=$12
 WHERE is_current=TRUE AND id=$2 AND organisation_unit_id IN (SELECT id FROM accessible)
 AND $12 IN (SELECT id FROM accessible)
 RETURNING *
 ) SELECT `+schemeColumns+` FROM changed AS scheme
 JOIN organisation_unit_hierrachy ON organisation_unit_hierrachy.id=scheme.organisation_unit_id`,
		userID, item.ID, item.SchemeCode, item.Name, item.SchemeType, item.Description,
		item.RegistrationNumber, item.StartDate, item.EndDate, item.Status, item.IsActive, item.OrganisationID))
	if err != nil {
		return nil, fmt.Errorf("update scheme: %w", err)
	}
	return updated, nil
}
