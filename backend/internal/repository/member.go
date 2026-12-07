package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
)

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
	UserID      int64
	Name        *string
	PhoneNumber *string
	NIN         *string
}

func NewMemberRepository(db DBTX) *MemberRepository {
	return &MemberRepository{db: db}
}

func (r *MemberRepository) List(ctx context.Context) ([]model.Member, error) {
	return r.Search(ctx, MemberSearchFilters{})
}

func (r *MemberRepository) ListDependants(ctx context.Context, principalMemberID int64) ([]model.Member, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT ON (dependant.id) dependant.id,
			COALESCE(NULLIF(TRIM(relationship_type.code), ''), 'Not specified')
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
	for rows.Next() {
		var id int64
		var relationship string
		if err := rows.Scan(&id, &relationship); err != nil {
			return nil, fmt.Errorf("scan dependant id: %w", err)
		}
		ids = append(ids, id)
		relationships[id] = relationship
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
		member.RelationshipToPrincipal = relationships[id]
		dependants = append(dependants, *member)
	}
	return dependants, nil
}

func (r *MemberRepository) Search(ctx context.Context, filters MemberSearchFilters) ([]model.Member, error) {
	name := normalizeSearchFilter(filters.Name)
	phoneNumber := normalizeSearchFilter(filters.PhoneNumber)
	nin := normalizeSearchFilter(filters.NIN)
	rows, err := r.db.Query(ctx, AccessibleUnits(ctx)+`
		SELECT `+memberColumns+`,
			COALESCE((SELECT g.group_name FROM group_member gm JOIN "group" g ON g.id=gm.group_id WHERE gm.member_id=member.id AND gm.is_current=TRUE AND g.is_current=TRUE ORDER BY gm.id DESC LIMIT 1), ''),
            affiliation.scheme_name, affiliation.organisation_name,
			EXISTS (SELECT 1 FROM policy_member pm
				JOIN policy p ON p.id=pm.policy_id AND p.is_current=TRUE
				JOIN scheme s ON s.id=p.scheme_id AND s.is_current=TRUE
				WHERE pm.member_id=member.id AND pm.is_current=TRUE
					AND pm.is_principal=TRUE AND LOWER(pm.status)='active') AS is_principal
        FROM member
        `+memberAffiliation+`
		WHERE member.is_current = TRUE
			AND ($2::text IS NULL OR CONCAT_WS(' ', first_name, last_name) ILIKE '%' || $2 || '%')
			AND ($3::text IS NULL OR primary_phone_number ILIKE '%' || $3 || '%'
				OR alternate_phone_number ILIKE '%' || $3 || '%')
			AND ($4::text IS NULL OR national_id_number ILIKE '%' || $4 || '%')
		ORDER BY created_at DESC NULLS LAST, id DESC`, filters.UserID, name, phoneNumber, nin)
	if err != nil {
		return nil, fmt.Errorf("search members: %w", err)
	}
	defer rows.Close()

	members := make([]model.Member, 0)
	for rows.Next() {
		member, err := scanMemberWithRegistration(rows)
		if err != nil {
			return nil, fmt.Errorf("scan member: %w", err)
		}
		members = append(members, *member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate members: %w", err)
	}
	return members, nil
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

// Register inserts a member, address, and relationship in one transaction.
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

	addressTypeID, err := findLookupID(ctx, tx,
		`SELECT id FROM address_type WHERE code = $1 AND is_active = TRUE`,
		registration.Address.AddressTypeCode,
		ErrAddressTypeNotFound,
	)
	if err != nil {
		return nil, err
	}
	var relatedMemberID, relationshipTypeID int64
	if relationship := registration.Relationship; relationship != nil {
		relatedMemberID, err = findLookupID(ctx, tx,
			`SELECT id FROM member WHERE is_current=TRUE AND number = $1`, relationship.RelatedMemberNumber,
			ErrRelatedMemberNotFound)
		if err != nil {
			return nil, err
		}
		relationshipTypeID, err = findLookupID(ctx, tx,
			`SELECT id FROM relationship_type WHERE is_current=TRUE AND code = $1`, relationship.RelationshipTypeCode,
			ErrRelationshipTypeNotFound)
		if err != nil {
			return nil, err
		}
	}

	m := &registration.Member
	if m.NationalIDNumber != nil && *m.NationalIDNumber != "" {
		var duplicate bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM member WHERE UPPER(national_id_number) = UPPER($1))`, *m.NationalIDNumber).Scan(&duplicate); err != nil {
			return nil, fmt.Errorf("check member National ID: %w", err)
		}
		if duplicate {
			return nil, ErrDuplicateNationalID
		}
	}
	const createMemberQuery = `
		INSERT INTO member (
			number, national_id_number, first_name, last_name, gender,
			date_of_birth, deceased, date_of_death, primary_phone_number,
			alternate_phone_number, email, occupation, level_of_education,
			photo_url, biometric_id, status, is_current, location, created_by,
			updated_by, nationality, organisation_unit_id
		) VALUES (
			NULLIF($1, ''), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
			$14, $15, $16, $17, $18, $19, $20, $21,
			-- Registered at the creator's primary unit.
			(SELECT membership.organisation_unit_id FROM "user" creator
			 JOIN user_organization membership ON membership.user_id = creator.id AND membership.status = 'ACTIVE'
			 AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
			 WHERE creator.username = $22 AND creator.is_current ORDER BY membership.is_primary DESC, membership.id LIMIT 1)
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
		// The creator again as its own parameter: member.created_by and "user".username have different types.
		m.CreatedBy,
	))
	if isUniqueViolation(err, "national") {
		return nil, ErrDuplicateNationalID
	}
	if err != nil {
		return nil, fmt.Errorf("create member: %w", err)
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
		return nil, fmt.Errorf("create member address: %w", err)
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
			return nil, fmt.Errorf("create member relationship: %w", err)
		}
	}

	if assignment := registration.GroupAssignment; assignment != nil {
		groupID, err := findLookupID(ctx, tx,
			`SELECT id FROM "group" WHERE is_current=TRUE AND group_number = $1`,
			assignment.GroupNumber,
			ErrGroupNotFound,
		)
		if err != nil {
			return nil, err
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
			return nil, fmt.Errorf("assign registered member to group: %w", err)
		}
	}

	if enrollment := registration.PolicyEnrollment; enrollment != nil {
		var schemeCode string
		if err := tx.QueryRow(ctx, `SELECT scheme.scheme_code
			FROM policy JOIN scheme ON scheme.id = policy.scheme_id
			WHERE policy.id = $1`, enrollment.PolicyID).Scan(&schemeCode); err != nil {
			return nil, fmt.Errorf("resolve package numbering codes: %w", err)
		}
		if !enrollment.IsPrincipal {
			var valid bool
			if enrollment.PrincipalPolicyMemberID != nil {
				err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM policy_member
					WHERE id = $1 AND policy_id = $2 AND is_principal = TRUE
					AND LOWER(status) = 'active')`, *enrollment.PrincipalPolicyMemberID, enrollment.PolicyID).Scan(&valid)
			}
			if err != nil {
				return nil, fmt.Errorf("validate principal package member: %w", err)
			}
			if !valid {
				return nil, ErrInvalidPrincipalPolicyMember
			}
			if isActiveStatus(enrollment.Status) {
				if err := reserveDependantPlace(ctx, tx, *enrollment.PrincipalPolicyMemberID, 0); err != nil {
					return nil, err
				}
			}
		}
		var policyMemberID int64
		if err := tx.QueryRow(ctx, `INSERT INTO policy_member (
			member_id, relationship_type, principal_policy_member_id, is_principal,
			effective_date, expiry_date, status, policy_id, created_by, organisation_unit_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, (SELECT scheme.organisation_unit_id FROM policy JOIN scheme ON scheme.id = policy.scheme_id WHERE policy.id = $8)) RETURNING id`,
			created.ID, enrollment.RelationshipType, enrollment.PrincipalPolicyMemberID,
			enrollment.IsPrincipal, enrollment.EffectiveDate, enrollment.ExpiryDate,
			enrollment.Status, enrollment.PolicyID, enrollment.CreatedBy).Scan(&policyMemberID); err != nil {
			return nil, fmt.Errorf("enroll registered member in package: %w", err)
		}
		if err := recordEnrollmentPayment(ctx, tx, enrollment, policyMemberID); err != nil {
			return nil, err
		}
		created.Number, err = enrollmentMemberNumber(ctx, tx, schemeCode, policyMemberID, enrollment.PrincipalPolicyMemberID, enrollment.RelationshipType)
		if err != nil {
			return nil, fmt.Errorf("generate enrolled member number: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE member SET number = $2, updated_by = $3,
			updated_at = CURRENT_TIMESTAMP WHERE is_current=TRUE AND id = $1`, created.ID, created.Number, enrollment.CreatedBy); err != nil {
			return nil, fmt.Errorf("assign enrolled member number: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit member registration transaction: %w", err)
	}
	return created, nil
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
		&member.CreatedBy, &member.UpdatedBy, &member.UpdatedAt, &member.Nationality, &member.GroupName,
		&member.SchemeName, &member.OrganisationName, &member.IsPrincipal,
	); err != nil {
		return nil, err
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
