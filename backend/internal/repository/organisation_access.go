package repository

import (
	"context"
	"fmt"
)

type OrganisationUnit struct {
	ID         int64  `json:"id"`
	UID        string `json:"org_unit_uid"`
	Name       string `json:"org_unit_name"`
	Level      int    `json:"hierarchy_level"`
	ParentID   *int64 `json:"parent_id"`
	Selectable bool   `json:"selectable"`
}

func (r *OrganisationRepository) AccessibleUnits(ctx context.Context, userID int64) ([]OrganisationUnit, error) {
	return r.listUnits(ctx, userID, true)
}

func (r *OrganisationRepository) listUnits(ctx context.Context, userID int64, requireActiveProvider bool) ([]OrganisationUnit, error) {
	rows, err := r.db.Query(ctx, AssignedOrganisationHierarchy+`
 , visible(id) AS (
  SELECT accessible.id FROM accessible
  WHERE NOT $2::boolean OR EXISTS (
   SELECT 1 FROM provider
   WHERE provider.organisation_unit_id = accessible.id
     AND provider.is_current=TRUE AND LOWER(provider.status) = 'active'
  )
  UNION
  SELECT parent.id FROM visible
  JOIN organisation_unit_hierrachy child ON child.id = visible.id
  JOIN accessible parent ON parent.id = child.parent_id
 )
 SELECT unit.id, unit.org_unit_uid, unit.org_unit_name, unit.hierarchy_level, unit.parent_id, TRUE AS selectable
 FROM organisation_unit_hierrachy unit JOIN visible ON visible.id = unit.id
 ORDER BY unit.hierarchy_level, unit.org_unit_name, unit.id`, userID, requireActiveProvider)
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
	err := r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT EXISTS(SELECT 1 FROM accessible WHERE id = $2)`, userID, unitID).Scan(&allowed)
	return allowed, err
}

// AssignedOrganisationUnits selects the user's directly assigned active units.
const AssignedOrganisationUnits = `SELECT DISTINCT unit.id, unit.hierarchy_level FROM user_organization membership
 JOIN organisation_unit_hierrachy unit ON unit.id = membership.organisation_unit_id
 WHERE membership.user_id = $1 AND membership.status = 'ACTIVE'
 AND membership.effective_from <= CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
 AND unit.is_current=TRUE AND unit.status = 'ACTIVE'`

// AssignedOrganisationHierarchy includes assigned units and their active descendants.
// UNION deduplicates overlapping assignments and guards against parent cycles.
const AssignedOrganisationHierarchy = `WITH RECURSIVE accessible(id) AS (
 SELECT id FROM (` + AssignedOrganisationUnits + `) assigned
 UNION
 SELECT child.id FROM organisation_unit_hierrachy child
 JOIN accessible parent ON child.parent_id = parent.id
 WHERE child.is_current=TRUE AND child.status = 'ACTIVE'
) `
