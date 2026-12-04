package repository

import (
	"context"
	"fmt"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

// OrganisationHierarchyScope includes active assignments and their descendants,
// with access to all active units for IMIS administrators.
// UNION deduplicates overlapping memberships and terminates even if parent links cycle.
const OrganisationHierarchyScope = `WITH RECURSIVE accessible(id) AS (
 SELECT unit.id FROM user_organization membership
 JOIN organisation_unit_hierrachy unit ON unit.id = membership.organisation_unit_id
 WHERE membership.user_id = $1 AND membership.status = 'ACTIVE'
 AND membership.effective_from <= CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
 AND unit.is_current=TRUE AND unit.status = 'ACTIVE'
 UNION
 SELECT unit.id FROM organisation_unit_hierrachy unit
 WHERE unit.is_current=TRUE AND unit.status = 'ACTIVE' AND EXISTS (
 SELECT 1 FROM user_role assignment JOIN role ON role.id = assignment.role_id
 WHERE role.is_current=TRUE AND assignment.user_id = $1 AND role.role_code = '` + model.RoleIMISAdministrator + `'
 AND assignment.effective_start_date <= CURRENT_TIMESTAMP
 AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)
 )
 UNION
 SELECT child.id FROM organisation_unit_hierrachy child
 JOIN accessible parent ON child.parent_id = parent.id
 WHERE child.is_current=TRUE AND child.status = 'ACTIVE'
) `

type OrganisationUnit struct {
	ID         int64  `json:"id"`
	UID        string `json:"org_unit_uid"`
	Name       string `json:"org_unit_name"`
	Level      int    `json:"hierarchy_level"`
	ParentID   *int64 `json:"parent_id"`
	Selectable bool   `json:"selectable"`
}

func (r *OrganisationRepository) AccessibleUnits(ctx context.Context, userID int64) ([]OrganisationUnit, error) {
	return r.listUnits(ctx, userID, OrganisationHierarchyScope, true)
}

func (r *OrganisationRepository) listUnits(ctx context.Context, userID int64, scope string, providersOnly bool) ([]OrganisationUnit, error) {
	rows, err := r.db.Query(ctx, scope+`
 , scoped_units AS (
  SELECT unit.id, unit.org_unit_uid, unit.org_unit_name, unit.hierarchy_level, unit.parent_id,
   (NOT $2::boolean OR EXISTS (
    SELECT 1 FROM provider p WHERE p.organisation_unit_id = unit.id
   )) AS selectable
  FROM organisation_unit_hierrachy unit JOIN accessible ON accessible.id = unit.id
 ), visible_units(id, parent_id) AS (
  SELECT id, parent_id FROM scoped_units WHERE selectable
  UNION
  SELECT parent.id, parent.parent_id
  FROM scoped_units parent JOIN visible_units child ON child.parent_id = parent.id
 )
 SELECT unit.id, unit.org_unit_uid, unit.org_unit_name, unit.hierarchy_level, unit.parent_id, unit.selectable
 FROM scoped_units unit JOIN visible_units visible ON visible.id = unit.id
 ORDER BY unit.hierarchy_level, unit.org_unit_name, unit.id`, userID, providersOnly)
	if err != nil {
		return nil, fmt.Errorf("list accessible organisation units: %w", err)
	}
	defer rows.Close()
	units := make([]OrganisationUnit, 0)
	for rows.Next() {
		var unit OrganisationUnit
		if err := rows.Scan(&unit.ID, &unit.UID, &unit.Name, &unit.Level, &unit.ParentID, &unit.Selectable); err != nil {
			return nil, err
		}
		units = append(units, unit)
	}
	return units, rows.Err()
}

func (r *OrganisationRepository) CanAccessUnit(ctx context.Context, userID, unitID int64) (bool, error) {
	var allowed bool
	err := r.db.QueryRow(ctx, OrganisationHierarchyScope+`SELECT EXISTS(SELECT 1 FROM accessible WHERE id = $2)`, userID, unitID).Scan(&allowed)
	return allowed, err
}

// Assigned units and their active descendants. UNION deduplicates overlapping
// assignments and terminates even if parent links contain a cycle.
// AssignedOrganisationHierarchy scopes queries to the user’s assigned organisations.
const AssignedOrganisationHierarchy = `WITH RECURSIVE accessible(id) AS (
 SELECT unit.id FROM user_organization membership
 JOIN organisation_unit_hierrachy unit ON unit.id = membership.organisation_unit_id
 WHERE membership.user_id = $1 AND membership.status = 'ACTIVE'
 AND membership.effective_from <= CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
 AND unit.is_current=TRUE AND unit.status = 'ACTIVE'
 UNION
 SELECT child.id FROM organisation_unit_hierrachy child
 JOIN accessible parent ON child.parent_id = parent.id
 WHERE child.is_current=TRUE AND child.status = 'ACTIVE'
) `
