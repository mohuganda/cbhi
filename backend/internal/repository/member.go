package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var (
	ErrMemberNotFound           = errors.New("member not found")
	ErrAddressTypeNotFound      = errors.New("address type not found")
	ErrRelatedMemberNotFound    = errors.New("related member not found")
	ErrRelationshipTypeNotFound = errors.New("relationship type not found")
	ErrDuplicateNationalID      = errors.New("a member with this National ID already exists")
	ErrDependantsNeedPrincipal  = errors.New("dependants can only be added to a principal member with an active package enrollment")
	// ErrDependantRelationshipRequired guards callers that skip service validation.
	ErrDependantRelationshipRequired = errors.New("relationship to the principal is required")
)

// DependantError names the dependant that stopped a household save.
type DependantError struct {
	Index int
	Name  string
	Err   error
}

func (e *DependantError) Error() string {
	return fmt.Sprintf("dependant %d (%s): %v", e.Index+1, e.Name, e.Err)
}

func (e *DependantError) Unwrap() error { return e.Err }

const memberColumns = `
	id, uuid, COALESCE(number, '') AS number, national_id_number, first_name, last_name, gender,
	date_of_birth, deceased, date_of_death, primary_phone_number,
	alternate_phone_number, email, occupation, level_of_education, photo_url,
	biometric_id, status, is_current, location, created_at, created_by,
	updated_by, updated_at, nationality`

type MemberRepository struct {
	db DBTX
}

type MemberSearchFilters struct {
	model.ListQuery
	UserID      int64
	Name        *string
	PhoneNumber *string
	NIN         *string
	// Number matches one member number exactly.
	Number string
}

func NewMemberRepository(db DBTX) *MemberRepository {
	return &MemberRepository{db: db}
}

func (r *MemberRepository) List(ctx context.Context) ([]model.Member, error) {
	members, _, err := r.Search(ctx, MemberSearchFilters{ListQuery: model.ListQuery{Page: 1, PageSize: 100}})
	return members, err
}

func (r *MemberRepository) ListDependants(ctx context.Context, principalMemberID int64) ([]model.Member, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT ON (dependant.id) dependant.id, dependant_enrollment.id,
			COALESCE(NULLIF(TRIM(relationship_type.code), ''), 'Not specified'),
			COALESCE((SELECT g.group_name FROM group_member gm JOIN "group" g ON g.id=gm.group_id
			 WHERE gm.member_id=`+GroupMemberSourceSQL("dependant.id", "CURRENT_DATE")+`
			 AND gm.is_current AND g.is_current AND gm.join_date<=CURRENT_DATE
			 AND (gm.exit_date IS NULL OR gm.exit_date>=CURRENT_DATE)
			 ORDER BY gm.join_date DESC, gm.id DESC LIMIT 1), '')
		FROM policy_member principal
		JOIN policy_member dependant_enrollment ON dependant_enrollment.principal_policy_member_id = principal.id
		JOIN member dependant ON dependant.id = dependant_enrollment.member_id
		LEFT JOIN relationship_type ON relationship_type.id = dependant_enrollment.relationship_type
		WHERE principal.is_current=TRUE AND dependant_enrollment.is_current=TRUE AND dependant.is_current=TRUE AND principal.member_id = $1 AND principal.is_principal = TRUE
			AND LOWER(principal.status) = 'active' AND LOWER(dependant_enrollment.status) = 'active'
		ORDER BY dependant.id, dependant_enrollment.id DESC`, principalMemberID)
	if err != nil {
		return nil, fmt.Errorf("list member dependants: %w", err)
	}
	defer rows.Close()
	ids := make([]int64, 0)
	relationships := make(map[int64]string)
	groups := make(map[int64]string)
	enrollments := make(map[int64]int64)
	for rows.Next() {
		var id, enrollmentID int64
		var relationship, groupName string
		if err := rows.Scan(&id, &enrollmentID, &relationship, &groupName); err != nil {
			return nil, fmt.Errorf("scan dependant id: %w", err)
		}
		ids = append(ids, id)
		groups[id] = groupName
		relationships[id] = relationship
		enrollments[id] = enrollmentID
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dependant ids: %w", err)
	}
	dependants := make([]model.Member, 0, len(ids))
	for _, id := range ids {
		member, err := r.FindByID(ctx, id)
		if err != nil {
			return nil, err
		}
		member.GroupName = groups[id]
		member.RelationshipToPrincipal = relationships[id]
		member.PolicyMemberID = enrollments[id]
		dependants = append(dependants, *member)
	}
	return dependants, nil
}

// Search returns one page of the members the user can see, newest first, and how many match.
// Search matches name, member number, phone numbers or NIN; Status matches exactly.
func (r *MemberRepository) Search(ctx context.Context, filters MemberSearchFilters) ([]model.Member, int64, error) {
	name := normalizeSearchFilter(filters.Name)
	phoneNumber := normalizeSearchFilter(filters.PhoneNumber)
	nin := normalizeSearchFilter(filters.NIN)
	if filters.PageSize <= 0 {
		filters.Page, filters.PageSize = 1, 25
	}
	rows, err := r.db.Query(ctx, AssignedOrganisationHierarchy+`
		SELECT `+memberColumns+`,
			(SELECT json_build_object('id',CASE WHEN gm.member_id=member.id THEN gm.id ELSE 0 END,
				'inherited',gm.member_id<>member.id,'group_id',g.id,'group_name',g.group_name,'group_number',g.group_number,
				'member_role',CASE WHEN gm.member_id=member.id THEN gm.member_role ELSE 'member' END,
				'membership_number',CASE WHEN gm.member_id=member.id THEN gm.membership_number END,
				'join_date',gm.join_date,'exit_date',gm.exit_date)
			 FROM group_member gm JOIN "group" g ON g.id=gm.group_id
			 WHERE gm.member_id=`+GroupMemberSourceSQL("member.id", "CURRENT_DATE")+` AND gm.is_current AND g.is_current
			 AND gm.join_date<=CURRENT_DATE AND (gm.exit_date IS NULL OR gm.exit_date>=CURRENT_DATE)
			 ORDER BY gm.join_date DESC, gm.id DESC LIMIT 1),
            affiliation.scheme_name, affiliation.organisation_name,
			EXISTS (SELECT 1 FROM policy_member pm
				JOIN policy p ON p.id=pm.policy_id AND p.is_current=TRUE
				JOIN scheme s ON s.id=p.scheme_id AND s.is_current=TRUE
				WHERE pm.member_id=member.id AND pm.is_current=TRUE
					AND pm.is_principal=TRUE AND LOWER(pm.status)='active') AS is_principal`+pageColumns+`
        FROM member
        `+memberAffiliation+`
		WHERE member.is_current = TRUE
			AND ($2::text IS NULL OR CONCAT_WS(' ', first_name, last_name) ILIKE '%' || $2 || '%')
			AND ($3::text IS NULL OR primary_phone_number ILIKE '%' || $3 || '%'
				OR alternate_phone_number ILIKE '%' || $3 || '%')
			AND ($4::text IS NULL OR national_id_number ILIKE '%' || $4 || '%')
			AND ($5 = '' OR CONCAT_WS(' ', first_name, last_name) ILIKE '%' || $5 || '%'
				OR member.number ILIKE '%' || $5 || '%' OR primary_phone_number ILIKE '%' || $5 || '%'
				OR alternate_phone_number ILIKE '%' || $5 || '%' OR national_id_number ILIKE '%' || $5 || '%')
			AND ($6 = '' OR LOWER(member.status) = LOWER($6))
			AND ($7 = '' OR member.number = $7)
		ORDER BY created_at DESC NULLS LAST, id DESC LIMIT $8 OFFSET $9`, filters.UserID, name, phoneNumber, nin,
		filters.Search, filters.Status, strings.TrimSpace(filters.Number), filters.PageSize, filters.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("search members: %w", err)
	}
	defer rows.Close()

	members := make([]model.Member, 0)
	var total int64
	for rows.Next() {
		member, err := scanMemberWithRegistration(countingScanner{rows, &total})
		if err != nil {
			return nil, 0, fmt.Errorf("scan member: %w", err)
		}
		members = append(members, *member)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate members: %w", err)
	}
	return members, total, nil
}

func (r *MemberRepository) FindByID(ctx context.Context, id int64) (*model.Member, error) {
	member, err := scanMember(r.db.QueryRow(ctx,
		`SELECT `+memberColumns+` FROM member WHERE is_current=TRUE AND id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMemberNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find member by ID: %w", err)
	}
	return member, nil
}

func (r *MemberRepository) Update(ctx context.Context, member *model.Member) (*model.Member, error) {
	if member.NationalIDNumber != nil && *member.NationalIDNumber != "" {
		var duplicate bool
		if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM member WHERE UPPER(national_id_number) = UPPER($1) AND id <> $2)`, *member.NationalIDNumber, member.ID).Scan(&duplicate); err != nil {
			return nil, fmt.Errorf("check member National ID: %w", err)
		}
		if duplicate {
			return nil, ErrDuplicateNationalID
		}
	}
	updated, err := scanMember(r.db.QueryRow(ctx, `UPDATE member SET
		number = NULLIF($2, ''), national_id_number = $3, first_name = $4, last_name = $5,
		gender = $6, date_of_birth = $7, deceased = $8, date_of_death = $9,
		primary_phone_number = $10, alternate_phone_number = $11, email = $12,
		occupation = $13, level_of_education = $14, photo_url = $15,
		biometric_id = $16, status = $17, is_current = $18, updated_by = $19,
		nationality = $20,
		updated_at = CURRENT_TIMESTAMP WHERE is_current=TRUE AND id = $1
		RETURNING `+memberColumns,
		member.ID, member.Number, member.NationalIDNumber, member.FirstName,
		member.LastName, member.Gender, member.DateOfBirth, member.Deceased,
		member.DateOfDeath, member.PrimaryPhoneNumber, member.AlternatePhoneNumber,
		member.Email, member.Occupation, member.LevelOfEducation, member.PhotoURL,
		member.BiometricID, member.Status, member.IsCurrent, member.UpdatedBy,
		member.Nationality))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMemberNotFound
	}
	if isUniqueViolation(err, "national") {
		return nil, ErrDuplicateNationalID
	}
	if err != nil {
		return nil, fmt.Errorf("update member: %w", err)
	}
	return updated, nil
}

// Register inserts a member with their address, relationship, group, package
// enrollment and dependants in one transaction, so a failure saves nothing.
func (r *MemberRepository) Register(ctx context.Context, registration *model.MemberRegistration) (*model.Member, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("register member: database does not support transactions")
	}

	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin member registration transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	created, policyMemberID, err := registerMember(ctx, tx, registration)
	if err != nil {
		return nil, err
	}
	if len(registration.Dependants) > 0 {
		if registration.PolicyEnrollment == nil || !registration.PolicyEnrollment.IsPrincipal {
			return nil, ErrDependantsNeedPrincipal
		}
		if _, err := registerDependants(ctx, tx, policyMemberID, registration.Dependants, false); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit member registration transaction: %w", err)
	}
	return created, nil
}

// RegisterDependants registers new members and enrolls them under an existing
// principal enrollment in one transaction. Their cover starts today, or on the
// principal's start date when that is later.
func (r *MemberRepository) RegisterDependants(ctx context.Context, principalPolicyMemberID int64, dependants []model.MemberRegistration) ([]model.Member, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("register dependants: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin dependant registration transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	created, err := registerDependants(ctx, tx, principalPolicyMemberID, dependants, true)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit dependant registration transaction: %w", err)
	}
	return created, nil
}

// registerDependants enrolls each dependant under the principal's package,
// dates and status. A dependant added after the principal starts cover today.
func registerDependants(ctx context.Context, tx pgx.Tx, principalID int64, dependants []model.MemberRegistration, addedLater bool) ([]model.Member, error) {
	var policyID int64
	var effectiveDate time.Time
	var expiryDate *time.Time
	var status string
	var groupEnrollmentID *int64
	err := tx.QueryRow(ctx, `SELECT policy_id,
			CASE WHEN $2 THEN GREATEST(effective_date, CURRENT_DATE) ELSE effective_date END,
			expiry_date, status, group_enrollment_id
		FROM policy_member
		WHERE id = $1 AND is_current = TRUE AND is_principal = TRUE AND LOWER(status) = 'active'
			AND (expiry_date IS NULL OR expiry_date >= CASE WHEN $2 THEN CURRENT_DATE ELSE effective_date END)`,
		principalID, addedLater).Scan(&policyID, &effectiveDate, &expiryDate, &status, &groupEnrollmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDependantsNeedPrincipal
	}
	if err != nil {
		return nil, fmt.Errorf("load principal enrollment for dependants: %w", err)
	}
	created := make([]model.Member, 0, len(dependants))
	for i := range dependants {
		dependant := &dependants[i]
		name := strings.TrimSpace(dependant.Member.FirstName + " " + dependant.Member.LastName)
		enrollment := dependant.PolicyEnrollment
		if enrollment == nil || enrollment.RelationshipType == nil || len(dependant.Dependants) > 0 {
			return nil, &DependantError{Index: i, Name: name, Err: ErrDependantRelationshipRequired}
		}
		principal := principalID
		enrollment.IsPrincipal = false
		enrollment.Payment = nil
		enrollment.PrincipalPolicyMemberID = &principal
		enrollment.PolicyID = policyID
		enrollment.EffectiveDate = effectiveDate
		enrollment.ExpiryDate = expiryDate
		enrollment.Status = status
		// Dependants share their principal's funding: a group-funded principal's
		// dependants are covered by the same group enrollment.
		enrollment.GroupEnrollmentID = groupEnrollmentID
		if enrollment.CreatedBy == "" {
			enrollment.CreatedBy = dependant.Member.CreatedBy
		}
		member, _, err := registerMember(ctx, tx, dependant)
		if err != nil {
			return nil, &DependantError{Index: i, Name: name, Err: err}
		}
		created = append(created, *member)
	}
	return created, nil
}

// registerMember inserts one member and everything captured with them, and
// returns the member and their package enrollment ID (0 when not enrolled).
func registerMember(ctx context.Context, tx pgx.Tx, registration *model.MemberRegistration) (*model.Member, int64, error) {
	addressTypeID, err := findLookupID(ctx, tx,
		`SELECT id FROM address_type WHERE code = $1 AND is_active = TRUE`,
		registration.Address.AddressTypeCode,
		ErrAddressTypeNotFound,
	)
	if err != nil {
		return nil, 0, err
	}
	var relatedMemberID, relationshipTypeID int64
	if relationship := registration.Relationship; relationship != nil {
		relatedMemberID, err = findLookupID(ctx, tx,
			`SELECT id FROM member WHERE is_current=TRUE AND number = $1`, relationship.RelatedMemberNumber,
			ErrRelatedMemberNotFound)
		if err != nil {
			return nil, 0, err
		}
		relationshipTypeID, err = findLookupID(ctx, tx,
			`SELECT id FROM relationship_type WHERE is_current=TRUE AND code = $1`, relationship.RelationshipTypeCode,
			ErrRelationshipTypeNotFound)
		if err != nil {
			return nil, 0, err
		}
	}

	m := &registration.Member
	if m.NationalIDNumber != nil && *m.NationalIDNumber != "" {
		var duplicate bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM member WHERE UPPER(national_id_number) = UPPER($1))`, *m.NationalIDNumber).Scan(&duplicate); err != nil {
			return nil, 0, fmt.Errorf("check member National ID: %w", err)
		}
		if duplicate {
			return nil, 0, ErrDuplicateNationalID
		}
	}
	const createMemberQuery = `
		INSERT INTO member (
			number, national_id_number, first_name, last_name, gender,
			date_of_birth, deceased, date_of_death, primary_phone_number,
			alternate_phone_number, email, occupation, level_of_education,
			photo_url, biometric_id, status, is_current, location, created_by,
			updated_by, nationality
		) VALUES (
			NULLIF($1, ''), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
			$14, $15, $16, $17, $18, $19, $20, $21
		)
		RETURNING id, uuid, COALESCE(number, '') AS number, national_id_number, first_name, last_name,
			gender, date_of_birth, deceased, date_of_death, primary_phone_number,
			alternate_phone_number, email, occupation, level_of_education,
			photo_url, biometric_id, status, is_current, location, created_at,
			created_by, updated_by, updated_at, nationality`
	created, err := scanMember(tx.QueryRow(ctx, createMemberQuery,
		m.Number, m.NationalIDNumber, m.FirstName, m.LastName, m.Gender,
		m.DateOfBirth, m.Deceased, m.DateOfDeath, m.PrimaryPhoneNumber,
		m.AlternatePhoneNumber, m.Email, m.Occupation, m.LevelOfEducation,
		m.PhotoURL, m.BiometricID, m.Status, m.IsCurrent, m.LocationID,
		m.CreatedBy, m.UpdatedBy, m.Nationality,
	))
	if isUniqueViolation(err, "national") {
		return nil, 0, ErrDuplicateNationalID
	}
	if err != nil {
		return nil, 0, fmt.Errorf("create member: %w", err)
	}

	a := registration.Address
	const createAddressQuery = `
		INSERT INTO member_address (
			member_id, address_type, country, sub_region, district, county,
			subcounty, parish, village, plot_number, postal_address, latitude,
			longitude, is_primary, status, effective_start_date,
			effective_end_date, created_by
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
			$14, $15, $16, $17, $18
		)`
	if _, err := tx.Exec(ctx, createAddressQuery,
		created.ID, addressTypeID, a.Country, a.SubRegion, a.District, a.County,
		a.SubCounty, a.Parish, a.Village, a.PlotNumber, a.PostalAddress,
		a.Latitude, a.Longitude, a.IsPrimary, a.Status, a.EffectiveStartDate,
		a.EffectiveEndDate, m.CreatedBy,
	); err != nil {
		return nil, 0, fmt.Errorf("create member address: %w", err)
	}

	if relationship := registration.Relationship; relationship != nil {
		const createRelationshipQuery = `
		INSERT INTO member_relationship (
			member_id, related_member_id, relationship_type_id, is_dependent,
			effective_from, effective_to, status, created_by, is_current
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
		if _, err := tx.Exec(ctx, createRelationshipQuery,
			created.ID, relatedMemberID, relationshipTypeID, relationship.IsDependent,
			relationship.EffectiveFrom, relationship.EffectiveTo, relationship.Status,
			m.CreatedBy, relationship.IsCurrent,
		); err != nil {
			return nil, 0, fmt.Errorf("create member relationship: %w", err)
		}
	}

	if assignment := registration.GroupAssignment; assignment != nil {
		groupID, err := findLookupID(ctx, tx,
			`SELECT id FROM "group" WHERE is_current=TRUE AND group_number = $1`,
			assignment.GroupNumber,
			ErrGroupNotFound,
		)
		if err != nil {
			return nil, 0, err
		}
		groupMember := assignment.GroupMember
		const assignGroupQuery = `
			INSERT INTO group_member (
				group_id, member_id, member_role, membership_number, join_date,
				exit_date, is_current, created_by, updated_by
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
		if _, err := tx.Exec(ctx, assignGroupQuery,
			groupID, created.ID, groupMember.MemberRole, groupMember.MembershipNumber,
			groupMember.JoinDate, groupMember.ExitDate, groupMember.IsCurrent,
			groupMember.CreatedBy, groupMember.UpdatedBy,
		); err != nil {
			return nil, 0, fmt.Errorf("assign registered member to group: %w", err)
		}
	}

	var policyMemberID int64
	if enrollment := registration.PolicyEnrollment; enrollment != nil {
		enrollment.MemberID = created.ID
		if err := validateGroupCoverage(ctx, tx, enrollment, true); err != nil {
			return nil, 0, err
		}
		var schemeID int64
		if err := tx.QueryRow(ctx, `SELECT scheme.id
			FROM policy JOIN scheme ON scheme.id = policy.scheme_id
			WHERE policy.id = $1`, enrollment.PolicyID).Scan(&schemeID); err != nil {
			return nil, 0, fmt.Errorf("resolve package scheme ID: %w", err)
		}
		if !enrollment.IsPrincipal {
			var valid bool
			if enrollment.PrincipalPolicyMemberID != nil {
				err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM policy_member
					WHERE id = $1 AND policy_id = $2 AND is_principal = TRUE
					AND LOWER(status) = 'active' AND group_enrollment_id IS NOT DISTINCT FROM $3::bigint
					AND ($3::bigint IS NULL OR (is_current AND effective_date <= $4 AND expiry_date >= $5)))`,
					*enrollment.PrincipalPolicyMemberID, enrollment.PolicyID, enrollment.GroupEnrollmentID, enrollment.EffectiveDate, enrollment.ExpiryDate).Scan(&valid)
			}
			if err != nil {
				return nil, 0, fmt.Errorf("validate principal package member: %w", err)
			}
			if !valid {
				return nil, 0, ErrInvalidPrincipalPolicyMember
			}
			if enrollment.GroupEnrollmentID == nil && isActiveStatus(enrollment.Status) {
				if err := reserveDependantPlace(ctx, tx, *enrollment.PrincipalPolicyMemberID, 0); err != nil {
					return nil, 0, err
				}
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO policy_member (
			member_id, relationship_type, principal_policy_member_id, is_principal,
			effective_date, expiry_date, status, policy_id, created_by, group_enrollment_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
			created.ID, enrollment.RelationshipType, enrollment.PrincipalPolicyMemberID,
			enrollment.IsPrincipal, enrollment.EffectiveDate, enrollment.ExpiryDate,
			enrollment.Status, enrollment.PolicyID, enrollment.CreatedBy, enrollment.GroupEnrollmentID).Scan(&policyMemberID); err != nil {
			return nil, 0, fmt.Errorf("enroll registered member in package: %w", err)
		}
		if err := recordEnrollmentPayment(ctx, tx, enrollment, policyMemberID); err != nil {
			return nil, 0, err
		}
		created.Number, err = assignEnrollmentMemberNumber(ctx, tx, schemeID, created.ID, policyMemberID,
			enrollment.PrincipalPolicyMemberID, enrollment.RelationshipType, enrollment.CreatedBy, true)
		if err != nil {
			return nil, 0, fmt.Errorf("assign enrolled member number: %w", err)
		}
	}

	return created, policyMemberID, nil
}

func findLookupID(ctx context.Context, tx pgx.Tx, query, value string, notFound error) (int64, error) {
	var id int64
	if err := tx.QueryRow(ctx, query, value).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return 0, notFound
	} else if err != nil {
		return 0, fmt.Errorf("resolve registration lookup: %w", err)
	}
	return id, nil
}

func scanMember(row rowScanner) (*model.Member, error) {
	var member model.Member
	if err := row.Scan(
		&member.ID, &member.UUID, &member.Number, &member.NationalIDNumber,
		&member.FirstName, &member.LastName, &member.Gender, &member.DateOfBirth,
		&member.Deceased, &member.DateOfDeath, &member.PrimaryPhoneNumber,
		&member.AlternatePhoneNumber, &member.Email, &member.Occupation,
		&member.LevelOfEducation, &member.PhotoURL, &member.BiometricID,
		&member.Status, &member.IsCurrent, &member.LocationID, &member.CreatedAt,
		&member.CreatedBy, &member.UpdatedBy, &member.UpdatedAt, &member.Nationality,
	); err != nil {
		return nil, err
	}
	return &member, nil
}

func scanMemberWithRegistration(row rowScanner) (*model.Member, error) {
	var member model.Member
	if err := row.Scan(
		&member.ID, &member.UUID, &member.Number, &member.NationalIDNumber,
		&member.FirstName, &member.LastName, &member.Gender, &member.DateOfBirth,
		&member.Deceased, &member.DateOfDeath, &member.PrimaryPhoneNumber,
		&member.AlternatePhoneNumber, &member.Email, &member.Occupation,
		&member.LevelOfEducation, &member.PhotoURL, &member.BiometricID,
		&member.Status, &member.IsCurrent, &member.LocationID, &member.CreatedAt,
		&member.CreatedBy, &member.UpdatedBy, &member.UpdatedAt, &member.Nationality, &member.GroupMembership,
		&member.SchemeName, &member.OrganisationName, &member.IsPrincipal,
	); err != nil {
		return nil, err
	}
	if member.GroupMembership != nil {
		member.GroupName = member.GroupMembership.GroupName
	}
	return &member, nil
}

// isUniqueViolation reports whether err is a unique-constraint violation on a
// constraint whose name contains the given fragment.
func isUniqueViolation(err error, constraintFragment string) bool {
	var pgError *pgconn.PgError
	return errors.As(err, &pgError) && pgError.Code == "23505" &&
		strings.Contains(strings.ToLower(pgError.ConstraintName), constraintFragment)
}
