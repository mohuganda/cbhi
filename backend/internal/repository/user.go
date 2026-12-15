package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var (
	ErrOrganisationUnitNotFound = errors.New("active organisation unit not found")
	ErrUserNotFound             = errors.New("user not found")
	ErrRoleNotFound             = errors.New("role not found")
	ErrDuplicateEmail           = errors.New("a user with this email already exists")
	ErrUserInactive             = errors.New("the account is not active; activate it before resetting its password")
	ErrOwnPassword              = errors.New("change your own password from your account menu instead")
)

const userAccountColumns = `
	id, uuid, username, password_hash, first_name, middle_name, last_name,
	email, phone_number, status, is_active, must_change_password, member_id, location, gender,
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
	if err := setAuditActor(ctx, tx); err != nil {
		return nil, err
	}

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
			gender, created_by, updated_by, must_change_password
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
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
		user.MustChangePassword,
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

// List returns one page of the users in the admin's units, by username, and how many match.
// Search matches username, name, email or phone number. Status "active" means enabled with
// status active, as sign-in requires; any other status means every other user.
func (r *UserRepository) List(ctx context.Context, userID int64, page model.ListQuery) ([]model.User, int64, error) {
	query := AssignedOrganisationHierarchy + `
 SELECT ` + userAccountColumns + `, scoped.organisation_unit_id, scoped.org_unit_name` + pageColumns + `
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
  AND ($2 = '' OR CONCAT_WS(' ', username, first_name, middle_name, last_name, email, phone_number) ILIKE '%' || $2 || '%')
  AND ($3 = '' OR (is_active AND LOWER(status) = 'active') = (LOWER($3) = 'active'))
 ORDER BY username LIMIT $4 OFFSET $5`

	rows, err := r.db.Query(ctx, query, userID, page.Search, page.Status, page.PageSize, page.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]model.User, 0)
	var total int64
	for rows.Next() {
		user, err := scanUser(countingScanner{rows, &total})
		if err != nil {
			return nil, 0, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, *user)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate users: %w", err)
	}
	return users, total, nil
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
		if err = setAuditActor(ctx, tx); err != nil {
			return nil, err
		}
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

func scanUser(row rowScanner) (*model.User, error) {
	var user model.User
	if err := row.Scan(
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
		&user.MustChangePassword,
		&user.MemberID,
		&user.LocationID,
		&user.Gender,
		&user.CreatedBy,
		&user.CreatedAt,
		&user.UpdatedBy,
		&user.UpdatedAt,
		&user.OrganisationUnitID,
		&user.OrganisationUnitName,
	); err != nil {
		return nil, err
	}
	return &user, nil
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

// setAuditActor names the signed-in user as the actor in this transaction's audit entries.
// ResetPassword gives a user in the admin's units a new password hash, makes them replace it at their next
// sign-in and ends their sessions. It returns how many sessions ended.
func (r *UserRepository) ResetPassword(ctx context.Context, adminID int64, target pgtype.UUID, hash, actor string) (int64, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return 0, errors.New("reset password: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin password reset: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setAuditActor(ctx, tx); err != nil {
		return 0, err
	}
	var userID int64
	var active bool
	err = tx.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT target.id, target.is_active AND LOWER(target.status) = 'active'
 FROM "user" target WHERE target.uuid = $2 AND target.is_current = TRUE
 AND EXISTS (SELECT 1 FROM user_organization membership WHERE membership.user_id = target.id AND membership.status = 'ACTIVE'
  AND membership.effective_from <= CURRENT_DATE AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
  AND membership.organisation_unit_id IN (SELECT id FROM accessible))
 FOR UPDATE OF target`, adminID, target).Scan(&userID, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrUserNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("find user for password reset: %w", err)
	}
	if userID == adminID {
		return 0, ErrOwnPassword
	}
	if !active {
		return 0, ErrUserInactive
	}
	if _, err := tx.Exec(ctx, `UPDATE "user" SET password_hash = $2, must_change_password = TRUE, updated_by = $3, updated_at = CURRENT_TIMESTAMP
 WHERE id = $1`, userID, hash, actor); err != nil {
		return 0, fmt.Errorf("reset password: %w", err)
	}
	ended, err := tx.Exec(ctx, `UPDATE user_session SET revoked_at = CURRENT_TIMESTAMP, revoked_by = $2, revoke_reason = 'password_reset'
 WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > CURRENT_TIMESTAMP`, userID, adminID)
	if err != nil {
		return 0, fmt.Errorf("end sessions after password reset: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit password reset: %w", err)
	}
	return ended.RowsAffected(), nil
}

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
