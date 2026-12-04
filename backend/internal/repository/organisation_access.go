package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

// AccessibleUnits returns the scope CTE "accessible" for user $1: the units where the user holds a role granting
// one of the route's privileges, and their descendants. Without route privileges every role counts.
func AccessibleUnits(ctx context.Context) string { return scopeUnits(ctx, true) }

// assignedUnits is AccessibleUnits without descendants, for scheme management.
func assignedUnits(ctx context.Context) string { return scopeUnits(ctx, false) }

func scopeUnits(ctx context.Context, descendants bool) string {
	privileges := "NULL"
	if codes := model.ScopePrivileges(ctx); len(codes) > 0 {
		privileges = "ARRAY['" + strings.Join(codes, "','") + "']"
	}
	cte := `WITH RECURSIVE accessible(id) AS (
 SELECT DISTINCT unit.id FROM user_role assignment
 JOIN role ON role.id = assignment.role_id AND role.is_current = TRUE
 JOIN organisation_unit_hierrachy unit ON unit.id = assignment.organisation_unit_id
 WHERE assignment.user_id = $1 AND unit.is_current = TRUE AND unit.status = 'ACTIVE'
 AND assignment.effective_start_date <= CURRENT_TIMESTAMP
 AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)
 AND (` + privileges + `::text[] IS NULL OR EXISTS (
  SELECT 1 FROM role_privilege grant_row JOIN privilege ON privilege.id = grant_row.privilege_id
  WHERE grant_row.role_id = role.id AND privilege.privilege_code = ANY (` + privileges + `::text[])
  AND UPPER(privilege.status) = 'ACTIVE' AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
  AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP)))`
	if descendants {
		// UNION deduplicates overlapping assignments and terminates even if parent links cycle.
		cte += `
 UNION
 SELECT child.id FROM organisation_unit_hierrachy child
 JOIN accessible parent ON child.parent_id = parent.id
 WHERE child.is_current = TRUE AND child.status = 'ACTIVE'`
	}
	return cte + `
) `
}

type OrganisationUnit struct {
	ID         int64  `json:"id"`
	UID        string `json:"org_unit_uid"`
	Name       string `json:"org_unit_name"`
	Level      int    `json:"hierarchy_level"`
	ParentID   *int64 `json:"parent_id"`
	Selectable bool   `json:"selectable"`
}

func (r *OrganisationRepository) AccessibleUnits(ctx context.Context, userID int64) ([]OrganisationUnit, error) {
	return r.listUnits(ctx, userID, AccessibleUnits(ctx), true)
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
	err := r.db.QueryRow(ctx, AccessibleUnits(ctx)+`SELECT EXISTS(SELECT 1 FROM accessible WHERE id = $2)`, userID, unitID).Scan(&allowed)
	return allowed, err
}
