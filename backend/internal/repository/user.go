package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var (
	ErrOrganisationUnitNotFound = errors.New("active organisation unit not found")
	ErrUserNotFound             = errors.New("user not found")
	ErrRoleNotFound             = errors.New("role not found")
	ErrDuplicateEmail           = errors.New("a user with this email already exists")
)

const userAccountColumns = `
	id, uuid, username, password_hash, first_name, middle_name, last_name,
	email, phone_number, status, is_active, member_id, location, gender,
	created_by, created_at, updated_by, updated_at`

const userColumns = userAccountColumns + `,
 COALESCE((SELECT membership.organisation_unit_id FROM user_organization membership
 WHERE membership.user_id = "user".id AND membership.status = 'ACTIVE'
 AND membership.effective_from <= CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
 ORDER BY membership.is_primary DESC, membership.effective_from DESC, membership.id DESC LIMIT 1), 0),
 COALESCE((SELECT unit.org_unit_name FROM user_organization membership
 JOIN organisation_unit_hierrachy unit ON unit.id = membership.organisation_unit_id
 WHERE membership.user_id = "user".id AND membership.status = 'ACTIVE'
 AND membership.effective_from <= CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
 ORDER BY membership.is_primary DESC, membership.effective_from DESC, membership.id DESC LIMIT 1), '')`

type UserRepository struct {
	db DBTX
}

type transactionBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

func NewUserRepository(db DBTX) *UserRepository {
	return &UserRepository{db: db}
}

// CreateWithRole stores the user and initial role assignment atomically.
func (r *UserRepository) CreateWithRole(ctx context.Context, user *model.User, role model.UserRole) (*model.User, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("create user with role: database does not support transactions")
	}

	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create user transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var unitID int64
	var unitName string
	if err := tx.QueryRow(ctx, `SELECT id, org_unit_name FROM organisation_unit_hierrachy WHERE id = $1 AND status = 'ACTIVE' FOR SHARE`, user.OrganisationUnitID).Scan(&unitID, &unitName); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOrganisationUnitNotFound
	} else if err != nil {
		return nil, fmt.Errorf("find organisation unit: %w", err)
	}

	var roleID int64
	if err := tx.QueryRow(ctx,
		findSelectableRole,
		role.RoleName,
	).Scan(&roleID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRoleNotFound
	} else if err != nil {
		return nil, fmt.Errorf("find role by name: %w", err)
	}

	txRepository := NewUserRepository(tx)
	created, err := txRepository.Create(ctx, user)
	if err != nil {
		return nil, err
	}

	const assignRoleQuery = `
		INSERT INTO user_role (
			user_id, role_id, organization_id, effective_start_date,
			is_primary, assigned_at, assigned_by
		) VALUES ($1, $2, $3, CURRENT_TIMESTAMP, $4, CURRENT_TIMESTAMP, $5)`
	if _, err := tx.Exec(ctx, assignRoleQuery,
		created.ID,
		roleID,
		role.OrganizationID,
		role.IsPrimary,
		role.AssignedBy,
	); err != nil {
		return nil, fmt.Errorf("assign role to user: %w", err)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO user_organization (user_id, organisation_unit_id, is_primary, created_by) VALUES ($1, $2, TRUE, $3)`, created.ID, unitID, user.CreatedBy); err != nil {
		return nil, fmt.Errorf("assign organisation to user: %w", err)
	}
	created.OrganisationUnitID = unitID
	created.OrganisationUnitName = unitName

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create user transaction: %w", err)
	}
	return created, nil
}

func (r *UserRepository) Create(ctx context.Context, user *model.User) (*model.User, error) {
	if err := r.checkDuplicateEmail(ctx, r.db, user.Email, pgtype.UUID{}); err != nil {
		return nil, err
	}
	query := `
		INSERT INTO "user" (
			username, password_hash, first_name, middle_name, last_name,
			email, phone_number, status, is_active, member_id, location,
			gender, created_by, updated_by
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
		)
		RETURNING ` + userColumns

	created, err := scanUser(r.db.QueryRow(ctx, query,
		user.Username,
		user.PasswordHash,
		user.FirstName,
		user.MiddleName,
		user.LastName,
		user.Email,
		user.PhoneNumber,
		user.Status,
		user.IsActive,
		user.MemberID,
		user.LocationID,
		user.Gender,
		user.CreatedBy,
		user.UpdatedBy,
	))
	if isUniqueViolation(err, "email") {
		return nil, ErrDuplicateEmail
	}
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return created, nil
}

func (r *UserRepository) FindByUUID(ctx context.Context, uuid pgtype.UUID) (*model.User, error) {
	query := `SELECT ` + userColumns + ` FROM "user" WHERE uuid = $1 AND is_current=TRUE`

	user, err := scanUser(r.db.QueryRow(ctx, query, uuid))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by UUID: %w", err)
	}
	return user, nil
}

func (r *UserRepository) FindByUsername(ctx context.Context, username string) (*model.User, error) {
	query := `SELECT ` + userColumns + ` FROM "user" WHERE username = $1 AND is_current=TRUE`

	user, err := scanUser(r.db.QueryRow(ctx, query, username))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by username: %w", err)
	}
	return user, nil
}

func (r *UserRepository) List(ctx context.Context, userID int64) ([]model.User, error) {
	query := AssignedOrganisationHierarchy + `
 SELECT ` + userAccountColumns + `, scoped.organisation_unit_id, scoped.org_unit_name,
  (SELECT last_login_at FROM user_login_activity WHERE user_id = "user".id)
 FROM "user"
 JOIN LATERAL (
  SELECT membership.organisation_unit_id, unit.org_unit_name
  FROM user_organization membership
  JOIN accessible ON accessible.id = membership.organisation_unit_id
  JOIN organisation_unit_hierrachy unit ON unit.id = membership.organisation_unit_id
  WHERE membership.user_id = "user".id AND membership.status = 'ACTIVE'
    AND membership.effective_from <= CURRENT_DATE
    AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
  ORDER BY membership.is_primary DESC, membership.effective_from DESC, membership.id DESC
  LIMIT 1
 ) scoped ON TRUE
 WHERE "user".is_current=TRUE
 ORDER BY username`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]model.User, 0)
	for rows.Next() {
		var lastLogin *time.Time
		user, err := scanUser(rows, &lastLogin)
		if err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		user.LastLoginAt = lastLogin
		users = append(users, *user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

// Update changes account and profile fields. Password hashes and creation audit
// fields are deliberately left unchanged.
func (r *UserRepository) Update(ctx context.Context, user *model.User) (*model.User, error) {
	db := r.db
	var tx pgx.Tx
	if user.OrganisationUnitID > 0 {
		beginner, ok := r.db.(transactionBeginner)
		if !ok {
			return nil, errors.New("organisation update requires transactions")
		}
		var err error
		tx, err = beginner.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback(ctx)
		db = tx
		var unitID int64
		if err = tx.QueryRow(ctx, `SELECT id FROM organisation_unit_hierrachy WHERE id=$1 AND status='ACTIVE' FOR SHARE`, user.OrganisationUnitID).Scan(&unitID); errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrOrganisationUnitNotFound
		} else if err != nil {
			return nil, err
		}
	}
	if err := r.checkDuplicateEmail(ctx, db, user.Email, user.UUID); err != nil {
		return nil, err
	}
	query := `
		UPDATE "user"
		SET username = $2,
			first_name = $3,
			middle_name = $4,
			last_name = $5,
			email = $6,
			phone_number = $7,
			status = $8,
			is_active = $9,
			member_id = $10,
			location = $11,
			gender = $12,
			updated_by = $13,
			updated_at = CURRENT_TIMESTAMP
		WHERE uuid = $1 AND is_current=TRUE
		RETURNING ` + userColumns

	updated, err := scanUser(db.QueryRow(ctx, query,
		user.UUID,
		user.Username,
		user.FirstName,
		user.MiddleName,
		user.LastName,
		user.Email,
		user.PhoneNumber,
		user.Status,
		user.IsActive,
		user.MemberID,
		user.LocationID,
		user.Gender,
		user.UpdatedBy,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if isUniqueViolation(err, "email") {
		return nil, ErrDuplicateEmail
	}
	if err != nil {
		return nil, fmt.Errorf("update user: %w", err)
	}
	if tx != nil {
		if _, err = tx.Exec(ctx, `UPDATE user_organization SET status='INACTIVE',is_primary=FALSE,effective_to=GREATEST(effective_from,CURRENT_DATE),updated_at=CURRENT_TIMESTAMP,updated_by=$3 WHERE user_id=$1 AND is_primary=TRUE AND organisation_unit_id<>$2 AND status='ACTIVE'`, updated.ID, user.OrganisationUnitID, user.UpdatedBy); err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `UPDATE user_organization SET is_primary=TRUE,updated_at=CURRENT_TIMESTAMP,updated_by=$3 WHERE user_id=$1 AND organisation_unit_id=$2 AND status='ACTIVE' AND effective_from<=CURRENT_DATE AND (effective_to IS NULL OR effective_to>=CURRENT_DATE)`, updated.ID, user.OrganisationUnitID, user.UpdatedBy)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			if _, err = tx.Exec(ctx, `INSERT INTO user_organization(user_id,organisation_unit_id,is_primary,status,effective_from,created_by) VALUES($1,$2,TRUE,'ACTIVE',CURRENT_DATE,$3) ON CONFLICT(user_id,organisation_unit_id,effective_from) DO UPDATE SET is_primary=TRUE,status='ACTIVE',effective_to=NULL,updated_at=CURRENT_TIMESTAMP,updated_by=EXCLUDED.created_by`, updated.ID, user.OrganisationUnitID, user.UpdatedBy); err != nil {
				return nil, err
			}
		}
		updated, err = scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE id=$1`, updated.ID))
		if err != nil {
			return nil, err
		}
		if err = tx.Commit(ctx); err != nil {
			return nil, err
		}
	}
	return updated, nil
}

func (r *UserRepository) Delete(ctx context.Context, uuid pgtype.UUID) error {
	commandTag, err := r.db.Exec(ctx, `UPDATE "user" SET is_current=FALSE WHERE uuid = $1 AND is_current=TRUE`, uuid)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if commandTag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// scanUser reads userColumns, then any extra columns into extra.
func scanUser(row rowScanner, extra ...any) (*model.User, error) {
	var user model.User
	if err := row.Scan(append([]any{
		&user.ID,
		&user.UUID,
		&user.Username,
		&user.PasswordHash,
		&user.FirstName,
		&user.MiddleName,
		&user.LastName,
		&user.Email,
		&user.PhoneNumber,
		&user.Status,
		&user.IsActive,
		&user.MemberID,
		&user.LocationID,
		&user.Gender,
		&user.CreatedBy,
		&user.CreatedAt,
		&user.UpdatedBy,
		&user.UpdatedAt,
		&user.OrganisationUnitID,
		&user.OrganisationUnitName,
	}, extra...)...); err != nil {
		return nil, err
	}
	return &user, nil
}

// ChangePassword uses the previous hash to reject concurrent password changes.
func (r *UserRepository) ChangePassword(ctx context.Context, userID int64, previousHash, nextHash, username string) error {
	result, err := r.db.Exec(ctx, `UPDATE "user" SET password_hash = $1, updated_by = $2, updated_at = CURRENT_TIMESTAMP WHERE id = $3 AND password_hash = $4 AND is_active = TRUE AND LOWER(status) = 'active'`, nextHash, username, userID, previousHash)
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	if result.RowsAffected() != 1 {
		return ErrInvalidCredentials
	}
	return nil
}

// checkDuplicateEmail rejects an email already used by another user, ignoring
// case. An invalid (zero) except UUID checks against every user.
func (r *UserRepository) checkDuplicateEmail(ctx context.Context, db DBTX, email string, except pgtype.UUID) error {
	if email == "" {
		return nil
	}
	var duplicate bool
	if err := db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM "user" WHERE LOWER(email) = LOWER($1) AND ($2::uuid IS NULL OR uuid <> $2))`,
		email, except,
	).Scan(&duplicate); err != nil {
		return fmt.Errorf("check user email: %w", err)
	}
	if duplicate {
		return ErrDuplicateEmail
	}
	return nil
}

// usersInScope matches users with a current membership inside the units admin $1 can access, as List does.
const usersInScope = AssignedOrganisationHierarchy + `, scoped AS (
 SELECT DISTINCT ON (membership.user_id) membership.user_id, unit.org_unit_name
 FROM user_organization membership
 JOIN accessible ON accessible.id = membership.organisation_unit_id
 JOIN organisation_unit_hierrachy unit ON unit.id = membership.organisation_unit_id
 WHERE membership.status = 'ACTIVE' AND membership.effective_from <= CURRENT_DATE
  AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
 ORDER BY membership.user_id, membership.is_primary DESC, membership.effective_from DESC, membership.id DESC
) `

// AccessReview lists the users admin $1 can see with their current roles and last sign-in.
// Accounts idle for dormantDays or more are flagged dormant.
func (r *UserRepository) AccessReview(ctx context.Context, adminID int64, dormantDays int) ([]model.AccessReviewEntry, error) {
	rows, err := r.db.Query(ctx, usersInScope+`SELECT target.uuid::text, target.username,
  concat_ws(' ', NULLIF(trim(target.first_name), ''), NULLIF(trim(target.last_name), '')), COALESCE(target.email, ''),
  COALESCE(target.status, ''), target.is_active, scoped.org_unit_name, target.created_at::timestamptz, activity.last_login_at,
  GREATEST(0, floor(EXTRACT(EPOCH FROM CURRENT_TIMESTAMP - COALESCE(activity.last_login_at, activity.tracked_since, target.created_at::timestamptz)) / 86400))::int,
  COALESCE((SELECT json_agg(json_build_object('role_code', role.role_code, 'role_name', role.role_name,
      'assigned_at', assignment.assigned_at::timestamptz, 'assigned_by', assignment.assigned_by,
      'ends_at', assignment.effective_end_date::timestamptz) ORDER BY role.role_name)
    FROM user_role assignment JOIN role ON role.id = assignment.role_id AND role.is_current = TRUE
    WHERE assignment.user_id = target.id AND assignment.effective_start_date <= CURRENT_TIMESTAMP
      AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)), '[]')
 FROM "user" target JOIN scoped ON scoped.user_id = target.id
 LEFT JOIN user_login_activity activity ON activity.user_id = target.id
 WHERE target.is_current = TRUE
 ORDER BY 10 DESC, target.username`, adminID)
	if err != nil {
		return nil, fmt.Errorf("access review: %w", err)
	}
	defer rows.Close()
	entries := []model.AccessReviewEntry{}
	for rows.Next() {
		var entry model.AccessReviewEntry
		var assignments []byte
		if err := rows.Scan(&entry.UserUUID, &entry.Username, &entry.FullName, &entry.Email, &entry.Status, &entry.IsActive,
			&entry.OrganisationUnitName, &entry.CreatedAt, &entry.LastLoginAt, &entry.InactiveDays, &assignments); err != nil {
			return nil, fmt.Errorf("scan access review: %w", err)
		}
		if err := json.Unmarshal(assignments, &entry.Assignments); err != nil {
			return nil, fmt.Errorf("decode role assignments: %w", err)
		}
		entry.Flags = accessReviewFlags(entry, dormantDays)
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func accessReviewFlags(entry model.AccessReviewEntry, dormantDays int) []string {
	flags := []string{}
	active := entry.IsActive && strings.EqualFold(entry.Status, "active")
	if active && dormantDays > 0 && entry.InactiveDays >= dormantDays {
		flags = append(flags, model.FlagDormant)
	}
	if entry.LastLoginAt == nil {
		flags = append(flags, model.FlagNeverSignedIn)
	}
	if !active && len(entry.Assignments) > 0 {
		flags = append(flags, model.FlagInactiveWithRoles)
	}
	if active && len(entry.Assignments) == 0 {
		flags = append(flags, model.FlagNoRoles)
	}
	return flags
}

// DormantResult lists the usernames a dormant account run deactivated, and those
// it kept because they are the last active Scheme Administrator.
type DormantResult struct {
	Deactivated []string
	Kept        []string
}

const dormantActor = "system:dormant-accounts"

// activeAdministrator matches active users holding a current Scheme Administrator role.
const activeAdministrator = `SELECT 1 FROM "user" holder
 JOIN user_role assignment ON assignment.user_id = holder.id
 JOIN role ON role.id = assignment.role_id AND role.is_current = TRUE AND role.role_code = '` + model.RoleSchemeAdministrator + `'
 WHERE holder.is_current = TRUE AND holder.is_active = TRUE AND LOWER(holder.status) = 'active'
 AND assignment.effective_start_date <= CURRENT_TIMESTAMP
 AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)`

// DeactivateDormant deactivates active accounts with no sign-in for at least days
// (counted from creation, or from when sign-ins began to be recorded).
func (r *UserRepository) DeactivateDormant(ctx context.Context, days int) (DormantResult, error) {
	var result DormantResult
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return result, errors.New("deactivate dormant accounts: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return result, fmt.Errorf("begin dormant deactivation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT target.id, target.username FROM "user" target
		LEFT JOIN user_login_activity activity ON activity.user_id = target.id
		WHERE target.is_current = TRUE AND target.is_active = TRUE AND LOWER(target.status) = 'active'
		AND COALESCE(activity.last_login_at, activity.tracked_since, target.created_at::timestamptz) < CURRENT_TIMESTAMP - make_interval(days => $1)
		ORDER BY target.id FOR UPDATE OF target`, days)
	if err != nil {
		return result, fmt.Errorf("find dormant accounts: %w", err)
	}
	type candidate struct {
		id       int64
		username string
	}
	var candidates []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.username); err != nil {
			rows.Close()
			return result, fmt.Errorf("scan dormant account: %w", err)
		}
		candidates = append(candidates, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("find dormant accounts: %w", err)
	}
	for _, c := range candidates {
		// The last active administrator is kept so someone can still sign in and manage users.
		var last bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (`+activeAdministrator+` AND holder.id = $1)
			AND NOT EXISTS (`+activeAdministrator+` AND holder.id <> $1)`, c.id).Scan(&last); err != nil {
			return result, fmt.Errorf("check administrators: %w", err)
		}
		if last {
			result.Kept = append(result.Kept, c.username)
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE "user" SET is_active = FALSE, status = 'inactive', updated_by = $2,
			updated_at = CURRENT_TIMESTAMP WHERE id = $1`, c.id, dormantActor); err != nil {
			return result, fmt.Errorf("deactivate %s: %w", c.username, err)
		}
		result.Deactivated = append(result.Deactivated, c.username)
	}
	if err := tx.Commit(ctx); err != nil {
		return result, fmt.Errorf("commit dormant deactivation: %w", err)
	}
	return result, nil
}
