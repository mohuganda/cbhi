package repository

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type RoleRepository struct{ db DBTX }

func NewRoleRepository(db DBTX) *RoleRepository { return &RoleRepository{db: db} }

func (r *RoleRepository) List(ctx context.Context) ([]model.Role, error) {
	const query = `SELECT id, role_code, role_name, description, min_level, max_level, status FROM role WHERE is_current=TRUE ORDER BY role_name`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()
	roles := make([]model.Role, 0)
	for rows.Next() {
		var role model.Role
		if err := rows.Scan(&role.ID, &role.RoleCode, &role.RoleName, &role.Description, &role.MinLevel, &role.MaxLevel, &role.Status); err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate roles: %w", err)
	}
	return roles, nil
}

// primaryUnit is the user's ($1) primary active organisation unit.
// ErrRoleLevel means a role was newly given at a unit outside the role's level range.
var ErrRoleLevel = errors.New("role is outside its organisation level range")

// checkRoleLevel refuses a role newly given at a unit outside its range; assignments the user already holds are kept.
func checkRoleLevel(ctx context.Context, tx pgx.Tx, userID, roleID int64, unit *int64) error {
	var name string
	var minLevel, maxLevel int
	var level *int
	var held bool
	err := tx.QueryRow(ctx, `WITH target AS (SELECT COALESCE($3, `+primaryUnit+`) AS unit)
 SELECT role.role_name, role.min_level, role.max_level, place.hierarchy_level,
  EXISTS (SELECT 1 FROM user_role held_role WHERE held_role.user_id = $1 AND held_role.role_id = $2
   AND held_role.organisation_unit_id = target.unit AND held_role.effective_start_date <= CURRENT_TIMESTAMP
   AND (held_role.effective_end_date IS NULL OR held_role.effective_end_date > CURRENT_TIMESTAMP))
 FROM role CROSS JOIN target LEFT JOIN organisation_unit_hierrachy place ON place.id = target.unit
 WHERE role.id = $2`, userID, roleID, unit).Scan(&name, &minLevel, &maxLevel, &level, &held)
	if err != nil {
		return fmt.Errorf("check role level: %w", err)
	}
	if held || level == nil || (*level >= minLevel && *level <= maxLevel) {
		return nil
	}
	return fmt.Errorf("%w: %s can only be assigned at levels %d to %d", ErrRoleLevel, name, minLevel, maxLevel)
}

const primaryUnit = `(SELECT organisation_unit_id FROM user_organization WHERE user_id = $1 AND status = 'ACTIVE'
 AND (effective_to IS NULL OR effective_to >= CURRENT_DATE) ORDER BY is_primary DESC, id LIMIT 1)`

func (r *RoleRepository) ListActiveByUser(ctx context.Context) (map[int64][]model.RoleAssignment, error) {
	const query = `SELECT user_role.user_id, role.role_name, user_role.organisation_unit_id, COALESCE(unit.org_unit_name, ''), role.status
 FROM user_role JOIN role ON role.id = user_role.role_id
 LEFT JOIN organisation_unit_hierrachy unit ON unit.id = user_role.organisation_unit_id
 WHERE role.is_current=TRUE AND user_role.effective_start_date <= CURRENT_TIMESTAMP
 AND (user_role.effective_end_date IS NULL OR user_role.effective_end_date > CURRENT_TIMESTAMP)
 ORDER BY user_role.user_id, user_role.is_primary DESC, role.role_name, unit.org_unit_name`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list active roles by user: %w", err)
	}
	defer rows.Close()
	result := make(map[int64][]model.RoleAssignment)
	for rows.Next() {
		var userID int64
		var assignment model.RoleAssignment
		if err := rows.Scan(&userID, &assignment.RoleName, &assignment.OrganisationUnitID, &assignment.OrganisationUnitName, &assignment.RoleStatus); err != nil {
			return nil, fmt.Errorf("scan active user role: %w", err)
		}
		result[userID] = append(result[userID], assignment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active user roles: %w", err)
	}
	return result, nil
}

// PrimaryUnit returns the user's primary active organisation unit, or nil.
func (r *RoleRepository) PrimaryUnit(ctx context.Context, userUUID pgtype.UUID) (*int64, error) {
	var userID int64
	if err := r.db.QueryRow(ctx, `SELECT id FROM "user" WHERE is_current=TRUE AND uuid = $1`, userUUID).Scan(&userID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	} else if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}
	var unitID *int64
	if err := r.db.QueryRow(ctx, `SELECT `+primaryUnit, userID).Scan(&unitID); err != nil {
		return nil, fmt.Errorf("find primary unit: %w", err)
	}
	return unitID, nil
}

func (r *RoleRepository) ReplaceActive(ctx context.Context, userUUID pgtype.UUID, assignments []model.RoleAssignment, assignedBy string) error {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("replace roles: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin role replacement: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setAuditActor(ctx, tx); err != nil {
		return err
	}
	checkAdministrators, err := guardAdministrators(ctx, tx)
	if err != nil {
		return err
	}
	var userID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM "user" WHERE is_current=TRUE AND uuid = $1`, userUUID).Scan(&userID); errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	} else if err != nil {
		return fmt.Errorf("find user for roles: %w", err)
	}
	// Assignments of inactive roles are kept as they are; one can only be resent, not added.
	roleIDs := make([]int64, 0, len(assignments))
	kept := make([]model.RoleAssignment, 0, len(assignments))
	for _, assignment := range assignments {
		var roleID int64
		var status string
		if err := tx.QueryRow(ctx, `SELECT id, status FROM role WHERE is_current=TRUE AND role_name = $1`, assignment.RoleName).Scan(&roleID, &status); errors.Is(err, pgx.ErrNoRows) {
			return ErrRoleNotFound
		} else if err != nil {
			return fmt.Errorf("find role %q: %w", assignment.RoleName, err)
		}
		if status != "ACTIVE" {
			var held bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_role WHERE user_id = $1 AND role_id = $2
 AND organisation_unit_id IS NOT DISTINCT FROM COALESCE($3, `+primaryUnit+`)
 AND effective_start_date <= CURRENT_TIMESTAMP AND (effective_end_date IS NULL OR effective_end_date > CURRENT_TIMESTAMP))`,
				userID, roleID, assignment.OrganisationUnitID).Scan(&held); err != nil {
				return fmt.Errorf("check inactive role assignment: %w", err)
			}
			if !held {
				return ErrRoleInactive
			}
			continue
		}
		if err := checkRoleLevel(ctx, tx, userID, roleID, assignment.OrganisationUnitID); err != nil {
			return err
		}
		roleIDs = append(roleIDs, roleID)
		kept = append(kept, assignment)
	}
	if _, err := tx.Exec(ctx, `UPDATE user_role SET effective_end_date = CURRENT_TIMESTAMP WHERE user_id = $1 AND (effective_end_date IS NULL OR effective_end_date > CURRENT_TIMESTAMP)
 AND role_id NOT IN (SELECT id FROM role WHERE status <> 'ACTIVE')`, userID); err != nil {
		return fmt.Errorf("expire user roles: %w", err)
	}
	for index, roleID := range roleIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO user_role (user_id, role_id, organisation_unit_id, effective_start_date, is_primary, assigned_at, assigned_by)
 VALUES ($1, $2, COALESCE($3, `+primaryUnit+`), CURRENT_TIMESTAMP, $4, CURRENT_TIMESTAMP, $5)
 ON CONFLICT DO NOTHING`, userID, roleID, kept[index].OrganisationUnitID, index == 0, assignedBy); err != nil {
			return fmt.Errorf("insert user role: %w", err)
		}
	}
	if err := checkAdministrators(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit role replacement: %w", err)
	}
	return nil
}

func (r *RoleRepository) AssignPrimary(ctx context.Context, userUUID pgtype.UUID, assignment model.RoleAssignment, assignedBy string) error {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("assign role: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin role assignment: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setAuditActor(ctx, tx); err != nil {
		return err
	}
	checkAdministrators, err := guardAdministrators(ctx, tx)
	if err != nil {
		return err
	}
	var userID, roleID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM "user" WHERE is_current=TRUE AND uuid = $1`, userUUID).Scan(&userID); errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	} else if err != nil {
		return fmt.Errorf("find user for role assignment: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM role WHERE is_current=TRUE AND role_name = $1 AND status = 'ACTIVE'`, assignment.RoleName).Scan(&roleID); errors.Is(err, pgx.ErrNoRows) {
		if inactiveRole(ctx, tx, assignment.RoleName) {
			return ErrRoleInactive
		}
		return ErrRoleNotFound
	} else if err != nil {
		return fmt.Errorf("find assigned role: %w", err)
	}
	if err := checkRoleLevel(ctx, tx, userID, roleID, assignment.OrganisationUnitID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE user_role SET effective_end_date = CURRENT_TIMESTAMP WHERE user_id = $1 AND is_primary = TRUE AND (effective_end_date IS NULL OR effective_end_date > CURRENT_TIMESTAMP)`, userID); err != nil {
		return fmt.Errorf("expire primary role: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_role (user_id, role_id, organisation_unit_id, effective_start_date, is_primary, assigned_at, assigned_by)
 VALUES ($1, $2, COALESCE($3, `+primaryUnit+`), CURRENT_TIMESTAMP, TRUE, CURRENT_TIMESTAMP, $4)`, userID, roleID, assignment.OrganisationUnitID, assignedBy); err != nil {
		return fmt.Errorf("assign primary role: %w", err)
	}
	if err := checkAdministrators(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit role assignment: %w", err)
	}
	return nil
}

// CanGrantRole reports whether the actor holds every privilege of the role through a role assigned at the unit or an ancestor.
func (r *RoleRepository) CanGrantRole(ctx context.Context, actorID int64, roleName string, unitID int64) (bool, error) {
	const query = `WITH RECURSIVE ancestors(id) AS (
  SELECT id FROM organisation_unit_hierrachy WHERE id = $3
  UNION
  SELECT unit.parent_id FROM organisation_unit_hierrachy unit JOIN ancestors ON unit.id = ancestors.id WHERE unit.parent_id IS NOT NULL
 ), held AS (
  SELECT grant_row.privilege_id FROM user_role assignment
  JOIN role ON role.id = assignment.role_id AND role.is_current = TRUE AND role.status = 'ACTIVE'
  JOIN role_privilege grant_row ON grant_row.role_id = role.id
  WHERE assignment.user_id = $1 AND assignment.organisation_unit_id IN (SELECT id FROM ancestors)
  AND assignment.effective_start_date <= CURRENT_TIMESTAMP
  AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)
  AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
  AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP)
 )
 SELECT NOT EXISTS (
  SELECT 1 FROM role
  JOIN role_privilege grant_row ON grant_row.role_id = role.id
  JOIN privilege ON privilege.id = grant_row.privilege_id AND UPPER(privilege.status) = 'ACTIVE'
  WHERE role.role_name = $2 AND role.is_current = TRUE AND role.status = 'ACTIVE'
  AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
  AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP)
  AND grant_row.privilege_id NOT IN (SELECT privilege_id FROM held)
 )`
	var allowed bool
	if err := r.db.QueryRow(ctx, query, actorID, roleName, unitID).Scan(&allowed); err != nil {
		return false, fmt.Errorf("check role grant: %w", err)
	}
	return allowed, nil
}

// CanManageUser reports whether the actor holds every privilege the target holds, at each unit the target holds it or above.
func (r *RoleRepository) CanManageUser(ctx context.Context, actorID int64, target pgtype.UUID) (bool, error) {
	const query = `WITH RECURSIVE target_grants AS (
  SELECT DISTINCT assignment.organisation_unit_id AS unit, grant_row.privilege_id FROM "user" target
  JOIN user_role assignment ON assignment.user_id = target.id
  JOIN role ON role.id = assignment.role_id AND role.is_current = TRUE AND role.status = 'ACTIVE'
  JOIN role_privilege grant_row ON grant_row.role_id = role.id
  JOIN privilege ON privilege.id = grant_row.privilege_id AND UPPER(privilege.status) = 'ACTIVE'
  WHERE target.uuid = $2 AND target.is_current = TRUE
  AND assignment.effective_start_date <= CURRENT_TIMESTAMP
  AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)
  AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
  AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP)
 ), ancestors(unit, id) AS (
  SELECT DISTINCT unit, unit FROM target_grants
  UNION
  SELECT ancestors.unit, parent.parent_id FROM organisation_unit_hierrachy parent JOIN ancestors ON parent.id = ancestors.id WHERE parent.parent_id IS NOT NULL
 ), held AS (
  SELECT ancestors.unit, grant_row.privilege_id FROM ancestors
  JOIN user_role assignment ON assignment.organisation_unit_id = ancestors.id AND assignment.user_id = $1
  JOIN role ON role.id = assignment.role_id AND role.is_current = TRUE AND role.status = 'ACTIVE'
  JOIN role_privilege grant_row ON grant_row.role_id = role.id
  WHERE assignment.effective_start_date <= CURRENT_TIMESTAMP
  AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)
  AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
  AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP)
 )
 SELECT NOT EXISTS (
  SELECT 1 FROM target_grants WHERE NOT EXISTS (
   SELECT 1 FROM held WHERE held.unit = target_grants.unit AND held.privilege_id = target_grants.privilege_id)
 )`
	var allowed bool
	if err := r.db.QueryRow(ctx, query, actorID, target).Scan(&allowed); err != nil {
		return false, fmt.Errorf("check user management: %w", err)
	}
	return allowed, nil
}

// ErrLastAdministrator means a change would leave an administrator role with no active holder.
var ErrLastAdministrator = errors.New("this change would leave no active administrator")

// administratorRolesLock serialises changes that can remove an administrator.
const administratorRolesLock = 4_600_046

// activeAdministrators counts active holders per administrator role code.
const activeAdministrators = `SELECT role.role_code, count(DISTINCT u.id)
	FROM user_role
	JOIN role ON role.id = user_role.role_id AND role.is_current = TRUE AND role.status = 'ACTIVE'
	JOIN "user" u ON u.id = user_role.user_id
	WHERE role.role_code IN ('SCHEME_ADMINISTRATOR', 'IMIS_ADMINISTRATOR')
		AND u.is_current = TRUE AND u.is_active = TRUE AND LOWER(u.status) = 'active'
		AND user_role.effective_start_date <= CURRENT_TIMESTAMP
		AND (user_role.effective_end_date IS NULL OR user_role.effective_end_date > CURRENT_TIMESTAMP)
	GROUP BY role.role_code`

func countAdministrators(ctx context.Context, tx pgx.Tx) (map[string]int, error) {
	rows, err := tx.Query(ctx, activeAdministrators)
	if err != nil {
		return nil, fmt.Errorf("count administrators: %w", err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var code string
		var count int
		if err := rows.Scan(&code, &count); err != nil {
			return nil, fmt.Errorf("scan administrator count: %w", err)
		}
		counts[code] = count
	}
	return counts, rows.Err()
}

// guardAdministrators locks and counts administrators; run the returned check before commit.
func guardAdministrators(ctx context.Context, tx pgx.Tx) (func() error, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, administratorRolesLock); err != nil {
		return nil, fmt.Errorf("lock administrator roles: %w", err)
	}
	before, err := countAdministrators(ctx, tx)
	if err != nil {
		return nil, err
	}
	return func() error {
		after, err := countAdministrators(ctx, tx)
		if err != nil {
			return err
		}
		for code, count := range before {
			if count > 0 && after[code] == 0 {
				return fmt.Errorf("%w: %s", ErrLastAdministrator, code)
			}
		}
		return nil
	}, nil
}

// setAuditActor gives the access audit triggers the authenticated user for this transaction.
func setAuditActor(ctx context.Context, tx pgx.Tx) error {
	principal, ok := middleware.PrincipalFromContext(ctx)
	if !ok {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('cbhi.actor_user_id', $1, true), set_config('cbhi.actor_username', $2, true)`,
		strconv.FormatInt(principal.UserID, 10), principal.Username); err != nil {
		return fmt.Errorf("set audit actor: %w", err)
	}
	return nil
}

var (
	ErrDuplicateRole     = errors.New("a role with this code or name already exists")
	ErrPrivilegeNotFound = errors.New("one or more privileges were not found")
	ErrPrivilegeNotHeld  = errors.New("you can only grant privileges you hold at the national level")
	ErrInvalidRoleLevels = errors.New("levels must satisfy 1 <= min_level <= max_level <= 7")
	roleCodePattern      = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,49}$`)
	ErrInvalidRoleCode   = errors.New("role_code must be 2 to 50 upper-case letters, digits or underscores")
)

// ListPrivileges returns the active privileges roles can grant.
func (r *RoleRepository) ListPrivileges(ctx context.Context) ([]model.Privilege, error) {
	rows, err := r.db.Query(ctx, `SELECT id, privilege_code, privilege_name, description FROM privilege WHERE UPPER(status) = 'ACTIVE' ORDER BY privilege_code`)
	if err != nil {
		return nil, fmt.Errorf("list privileges: %w", err)
	}
	defer rows.Close()
	items := make([]model.Privilege, 0)
	for rows.Next() {
		var item model.Privilege
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Description); err != nil {
			return nil, fmt.Errorf("scan privilege: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// RolePrivileges returns the codes of the privileges a current role grants now.
func (r *RoleRepository) RolePrivileges(ctx context.Context, roleID int64) ([]string, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE id = $1 AND is_current = TRUE)`, roleID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("find role: %w", err)
	}
	if !exists {
		return nil, ErrRoleNotFound
	}
	rows, err := r.db.Query(ctx, `SELECT privilege.privilege_code FROM role_privilege grant_row
 JOIN privilege ON privilege.id = grant_row.privilege_id
 WHERE grant_row.role_id = $1 AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
 AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP)
 ORDER BY privilege.privilege_code`, roleID)
	if err != nil {
		return nil, fmt.Errorf("list role privileges: %w", err)
	}
	defer rows.Close()
	codes := make([]string, 0)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, rows.Err()
}

func validRole(role *model.Role, creating bool) error {
	role.RoleName = strings.TrimSpace(role.RoleName)
	if creating {
		role.RoleCode = strings.ToUpper(strings.TrimSpace(role.RoleCode))
		if !roleCodePattern.MatchString(role.RoleCode) {
			return ErrInvalidRoleCode
		}
	}
	if role.RoleName == "" || len(role.RoleName) > 100 {
		return errors.New("role_name is required and must be at most 100 characters")
	}
	if role.MinLevel < 1 || role.MinLevel > role.MaxLevel || role.MaxLevel > 7 {
		return ErrInvalidRoleLevels
	}
	return nil
}

// inactiveRole reports whether a current role with that name exists but is switched off.
func inactiveRole(ctx context.Context, db DBTX, name string) bool {
	var inactive bool
	_ = db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE is_current = TRUE AND role_name = $1 AND status <> 'ACTIVE')`, name).Scan(&inactive)
	return inactive
}

// SetRoleStatus switches a role on (ACTIVE) or off (INACTIVE). Switching one off
// keeps its assignments but stops them granting anything, so it is refused when
// it would leave no active administrator.
func (r *RoleRepository) SetRoleStatus(ctx context.Context, roleID int64, status, updatedBy string) (*model.Role, error) {
	if status != "ACTIVE" && status != "INACTIVE" {
		return nil, ErrInvalidRoleStatus
	}
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("set role status: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin role status change: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setAuditActor(ctx, tx); err != nil {
		return nil, err
	}
	checkAdministrators, err := guardAdministrators(ctx, tx)
	if err != nil {
		return nil, err
	}
	var role model.Role
	err = tx.QueryRow(ctx, `UPDATE role SET status = $2, updated_by = $3, updated_at = CURRENT_TIMESTAMP
 WHERE id = $1 AND is_current = TRUE
 RETURNING id, role_code, role_name, description, min_level, max_level, status`, roleID, status, updatedBy).
		Scan(&role.ID, &role.RoleCode, &role.RoleName, &role.Description, &role.MinLevel, &role.MaxLevel, &role.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRoleNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("set role status: %w", err)
	}
	if err := checkAdministrators(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit role status: %w", err)
	}
	return &role, nil
}

// ErrInvalidRoleStatus means a status other than ACTIVE or INACTIVE was given.
var ErrInvalidRoleStatus = errors.New("status must be ACTIVE or INACTIVE")

// CreateRole adds a role with no privileges; grant them with ReplaceRolePrivileges.
func (r *RoleRepository) CreateRole(ctx context.Context, role model.Role, createdBy string) (*model.Role, error) {
	if err := validRole(&role, true); err != nil {
		return nil, err
	}
	created := role
	created.Status = "ACTIVE"
	err := r.db.QueryRow(ctx, `INSERT INTO role (role_code, role_name, description, min_level, max_level, created_by)
 SELECT $1::text, $2::text, $3::text, $4::integer, $5::integer, $6::text
 WHERE NOT EXISTS (SELECT 1 FROM role WHERE is_current = TRUE AND (role_code = $1::text OR LOWER(role_name) = LOWER($2::text)))
 RETURNING id`, role.RoleCode, role.RoleName, role.Description, role.MinLevel, role.MaxLevel, createdBy).Scan(&created.ID)
	if errors.Is(err, pgx.ErrNoRows) || isUniqueViolation(err, "role") {
		return nil, ErrDuplicateRole
	}
	if err != nil {
		return nil, fmt.Errorf("create role: %w", err)
	}
	return &created, nil
}

// UpdateRole changes a role's name, description and level range; the code is fixed.
func (r *RoleRepository) UpdateRole(ctx context.Context, role model.Role, updatedBy string) (*model.Role, error) {
	if err := validRole(&role, false); err != nil {
		return nil, err
	}
	updated := role
	err := r.db.QueryRow(ctx, `UPDATE role SET role_name = $2::text, description = $3::text, min_level = $4::integer, max_level = $5::integer, updated_by = $6::text, updated_at = CURRENT_TIMESTAMP
 WHERE id = $1 AND is_current = TRUE
 AND NOT EXISTS (SELECT 1 FROM role other WHERE other.is_current = TRUE AND other.id <> $1 AND LOWER(other.role_name) = LOWER($2::text))
 RETURNING role_code, status`, role.ID, role.RoleName, role.Description, role.MinLevel, role.MaxLevel, updatedBy).Scan(&updated.RoleCode, &updated.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE id = $1 AND is_current = TRUE)`, role.ID).Scan(&exists); exists {
			return nil, ErrDuplicateRole
		}
		return nil, ErrRoleNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update role: %w", err)
	}
	return &updated, nil
}

// ReplaceRolePrivileges sets the privileges a role grants. Added privileges must be held by the actor through a
// role at the national unit, because a role applies wherever it is assigned. Changes are audited by trigger.
func (r *RoleRepository) ReplaceRolePrivileges(ctx context.Context, roleID int64, codes []string, actorID int64, actor string) error {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("replace role privileges: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin role privilege replacement: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setAuditActor(ctx, tx); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE id = $1 AND is_current = TRUE FOR UPDATE)`, roleID).Scan(&exists); err != nil {
		return fmt.Errorf("find role: %w", err)
	}
	if !exists {
		return ErrRoleNotFound
	}
	var unknown int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM unnest($1::text[]) AS wanted(code)
 WHERE NOT EXISTS (SELECT 1 FROM privilege WHERE privilege.privilege_code = wanted.code AND UPPER(privilege.status) = 'ACTIVE')`, codes).Scan(&unknown); err != nil {
		return fmt.Errorf("check privileges: %w", err)
	}
	if unknown > 0 {
		return ErrPrivilegeNotFound
	}
	const current = `grant_row.role_id = $1 AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
 AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP)`
	var notHeld int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM privilege WHERE privilege.privilege_code = ANY ($2::text[])
 AND NOT EXISTS (SELECT 1 FROM role_privilege grant_row WHERE `+current+` AND grant_row.privilege_id = privilege.id)
 AND NOT EXISTS (SELECT 1 FROM user_role assignment
  JOIN organisation_unit_hierrachy unit ON unit.id = assignment.organisation_unit_id AND unit.parent_id IS NULL
  JOIN role held ON held.id = assignment.role_id AND held.is_current = TRUE AND held.status = 'ACTIVE'
  JOIN role_privilege held_grant ON held_grant.role_id = held.id AND held_grant.privilege_id = privilege.id
  WHERE assignment.user_id = $3 AND assignment.effective_start_date <= CURRENT_TIMESTAMP
  AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)
  AND held_grant.effective_start_date <= CURRENT_TIMESTAMP
  AND (held_grant.effective_end_date IS NULL OR held_grant.effective_end_date > CURRENT_TIMESTAMP))`, roleID, codes, actorID).Scan(&notHeld); err != nil {
		return fmt.Errorf("check held privileges: %w", err)
	}
	if notHeld > 0 {
		return ErrPrivilegeNotHeld
	}
	if _, err := tx.Exec(ctx, `UPDATE role_privilege grant_row SET effective_end_date = CURRENT_TIMESTAMP, updated_by = $3, updated_at = CURRENT_TIMESTAMP
 WHERE `+current+` AND grant_row.privilege_id NOT IN (SELECT id FROM privilege WHERE privilege_code = ANY ($2::text[]))`, roleID, codes, actor); err != nil {
		return fmt.Errorf("end role privileges: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO role_privilege (role_id, privilege_id, effective_start_date, created_by)
 SELECT $1, privilege.id, CURRENT_TIMESTAMP, $3 FROM privilege WHERE privilege.privilege_code = ANY ($2::text[])
 AND NOT EXISTS (SELECT 1 FROM role_privilege grant_row WHERE `+current+` AND grant_row.privilege_id = privilege.id)`, roleID, codes, actor); err != nil {
		return fmt.Errorf("grant role privileges: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit role privileges: %w", err)
	}
	return nil
}

// HoldsNationally reports whether the user holds the privilege through a role at the national unit.
func (r *RoleRepository) HoldsNationally(ctx context.Context, userID int64, code string) (bool, error) {
	var held bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_role assignment
 JOIN organisation_unit_hierrachy unit ON unit.id = assignment.organisation_unit_id AND unit.parent_id IS NULL
 JOIN role ON role.id = assignment.role_id AND role.is_current = TRUE AND role.status = 'ACTIVE'
 JOIN role_privilege grant_row ON grant_row.role_id = role.id
 JOIN privilege ON privilege.id = grant_row.privilege_id AND privilege.privilege_code = $2 AND UPPER(privilege.status) = 'ACTIVE'
 WHERE assignment.user_id = $1 AND assignment.effective_start_date <= CURRENT_TIMESTAMP
 AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)
 AND grant_row.effective_start_date <= CURRENT_TIMESTAMP
 AND (grant_row.effective_end_date IS NULL OR grant_row.effective_end_date > CURRENT_TIMESTAMP))`, userID, code).Scan(&held)
	if err != nil {
		return false, fmt.Errorf("check national privilege: %w", err)
	}
	return held, nil
}
