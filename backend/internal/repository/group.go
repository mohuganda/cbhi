package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var (
	ErrGroupTypeNotFound = errors.New("group type not found")
	// ErrNoOrganisationUnit means the creator has no current organisation
	// assignment, so the group would have no owner.
	ErrNoOrganisationUnit = errors.New("your account must be assigned to an organisation unit to register groups")
)

const groupColumns = `"group".id, "group".uuid, "group".group_number, "group".group_name, "group".group_type_id,
	"group".registration_date, "group".registration_number, "group".phone_number, "group".email, "group".status,
	"group".created_at, "group".created_by, "group".updated_at, "group".updated_by, "group".is_current,
	"group".total_members, "group".male_members, "group".female_members, "group".organisation_unit_id`

// groupInScope limits "group" rows to the caller's organisation hierarchy;
// use it with AssignedOrganisationHierarchy (user ID as $1).
const groupInScope = `"group".organisation_unit_id IN (SELECT id FROM accessible)`

type GroupRepository struct {
	db DBTX
}

func NewGroupRepository(db DBTX) *GroupRepository {
	return &GroupRepository{db: db}
}

// List returns current groups owned by units in the user's organisation
// hierarchy.
func (r *GroupRepository) List(ctx context.Context, userID int64) ([]model.Group, error) {
	rows, err := r.db.Query(ctx, AssignedOrganisationHierarchy+`SELECT `+groupColumns+`
		FROM "group" WHERE "group".is_current=TRUE AND `+groupInScope+`
		ORDER BY "group".group_name, "group".id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	defer rows.Close()

	groups := make([]model.Group, 0)
	for rows.Next() {
		group, err := scanGroup(rows)
		if err != nil {
			return nil, fmt.Errorf("scan group: %w", err)
		}
		groups = append(groups, *group)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate groups: %w", err)
	}
	return groups, nil
}

// CanAccessGroup reports whether the current group with groupNumber is owned
// by a unit in the user's organisation hierarchy.
func (r *GroupRepository) CanAccessGroup(ctx context.Context, userID int64, groupNumber string) (bool, error) {
	var allowed bool
	err := r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT EXISTS (SELECT 1 FROM "group"
		WHERE "group".is_current=TRUE AND "group".group_number=$2 AND `+groupInScope+`)`, userID, groupNumber).Scan(&allowed)
	if err != nil {
		return false, fmt.Errorf("check group access: %w", err)
	}
	return allowed, nil
}

// Update changes a current group owned by a unit in the user's organisation
// hierarchy. A group outside that scope is reported as not found.
func (r *GroupRepository) Update(ctx context.Context, userID int64, group *model.Group, groupType string) (*model.Group, error) {
	updated, err := scanGroup(r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`UPDATE "group" SET
		group_number = $3, group_name = $4,
		group_type_id = (SELECT id FROM group_type WHERE is_current=TRUE AND type_name = $5),
		registration_date = $6, registration_number = $7, phone_number = $8,
		email = $9, status = $10, updated_by = $11, updated_at = CURRENT_TIMESTAMP,
		total_members = COALESCE($13, total_members),
		male_members = CASE WHEN $13::integer IS NULL THEN male_members ELSE $14 END,
		female_members = CASE WHEN $13::integer IS NULL THEN female_members ELSE $15 END,
		is_current = $12 WHERE "group".id = $2 AND "group".is_current=TRUE AND `+groupInScope+`
		RETURNING `+groupColumns,
		userID, group.ID, group.GroupNumber, group.GroupName, groupType,
		group.RegistrationDate, group.RegistrationNumber, group.PhoneNumber,
		group.Email, group.Status, group.UpdatedBy, group.IsCurrent, group.TotalMembers, group.MaleMembers, group.FemaleMembers))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGroupNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update group: %w", err)
	}
	return updated, nil
}

func (r *GroupRepository) Register(ctx context.Context, registration *model.GroupRegistration) (*model.Group, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("register group: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin group registration transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var groupTypeID int64
	if err := tx.QueryRow(ctx,
		`SELECT id FROM group_type WHERE is_current=TRUE AND type_name = $1`, registration.GroupType,
	).Scan(&groupTypeID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGroupTypeNotFound
	} else if err != nil {
		return nil, fmt.Errorf("find group type: %w", err)
	}

	// The group is owned by the creator's primary current organisation unit,
	// chosen the same way as for administrative costs.
	var ownerUnitID int64
	if err := tx.QueryRow(ctx, `SELECT unit.id FROM user_organization membership
		JOIN organisation_unit_hierrachy unit ON unit.id = membership.organisation_unit_id
		WHERE membership.user_id = $1 AND membership.status = 'ACTIVE'
		AND membership.effective_from <= CURRENT_DATE
		AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
		AND unit.is_current = TRUE AND unit.status = 'ACTIVE'
		ORDER BY membership.is_primary DESC, membership.effective_from DESC, membership.id DESC
		LIMIT 1`, registration.CreatorUserID).Scan(&ownerUnitID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoOrganisationUnit
	} else if err != nil {
		return nil, fmt.Errorf("resolve group owner unit: %w", err)
	}

	g := &registration.Group
	const createGroupQuery = `
		INSERT INTO "group" (
			group_number, group_name, group_type_id, registration_date,
			registration_number, phone_number, email, status, created_by,
			updated_by, is_current, total_members, male_members, female_members,
			organisation_unit_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING ` + groupColumns
	g.GroupTypeID = groupTypeID
	created, err := scanGroup(tx.QueryRow(ctx, createGroupQuery,
		g.GroupNumber, g.GroupName, groupTypeID, g.RegistrationDate,
		g.RegistrationNumber, g.PhoneNumber, g.Email, g.Status, g.CreatedBy,
		g.UpdatedBy, g.IsCurrent, g.TotalMembers, g.MaleMembers, g.FemaleMembers,
		ownerUnitID,
	))
	if err != nil {
		return nil, fmt.Errorf("create group: %w", err)
	}

	a := registration.Address
	const createAddressQuery = `
		INSERT INTO group_address (
			group_id, country, sub_region, district, county, subcounty, parish,
			village, plot_number, postal_address, latitude, longitude, is_primary,
			status, effective_start_date, effective_end_date, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
			$13, $14, $15, $16, $17)`
	if _, err := tx.Exec(ctx, createAddressQuery,
		created.ID, a.Country, a.SubRegion, a.District, a.County, a.SubCounty,
		a.Parish, a.Village, a.PlotNumber, a.PostalAddress, a.Latitude,
		a.Longitude, a.IsPrimary, a.Status, a.EffectiveStartDate,
		a.EffectiveEndDate, g.CreatedBy,
	); err != nil {
		return nil, fmt.Errorf("create group address: %w", err)
	}

	groupMembers := NewGroupMemberRepository(tx)
	for i := range registration.Members {
		assignment := &registration.Members[i]
		assignment.GroupNumber = created.GroupNumber
		if _, err := groupMembers.Assign(ctx, assignment); err != nil {
			return nil, fmt.Errorf("assign member %q to registered group: %w", assignment.MemberNumber, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit group registration transaction: %w", err)
	}
	return created, nil
}

func scanGroup(row rowScanner) (*model.Group, error) {
	var group model.Group
	if err := row.Scan(
		&group.ID, &group.UUID, &group.GroupNumber, &group.GroupName,
		&group.GroupTypeID, &group.RegistrationDate, &group.RegistrationNumber,
		&group.PhoneNumber, &group.Email, &group.Status, &group.CreatedAt,
		&group.CreatedBy, &group.UpdatedAt, &group.UpdatedBy, &group.IsCurrent, &group.TotalMembers, &group.MaleMembers, &group.FemaleMembers,
		&group.OrganisationUnitID,
	); err != nil {
		return nil, err
	}
	return &group, nil
}
