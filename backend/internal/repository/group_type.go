package repository

import (
	"context"
	"fmt"

	"github.com/moh-uganda/cbhi/backend/internal/model"
)

const retiredGroupTypes = `('family', 'family group', 'family_group', 'family-group', 'household', 'household group', 'household_group', 'household-group')`
const selectableGroupType = `is_current=TRUE
	AND LOWER(BTRIM(type_code)) NOT IN ` + retiredGroupTypes + `
	AND LOWER(BTRIM(type_name)) NOT IN ` + retiredGroupTypes

type GroupTypeRepository struct {
	db DBTX
}

func NewGroupTypeRepository(db DBTX) *GroupTypeRepository {
	return &GroupTypeRepository{db: db}
}

func (r *GroupTypeRepository) Create(ctx context.Context, groupType *model.GroupType) (*model.GroupType, error) {
	const query = `
		INSERT INTO group_type (type_code, type_name, description, status, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, uuid, type_code, type_name, description, status,
			created_at, created_by, updated_at, updated_by`

	created, err := scanGroupType(r.db.QueryRow(ctx, query,
		groupType.TypeCode, groupType.TypeName, groupType.Description,
		groupType.Status, groupType.CreatedBy, groupType.UpdatedBy,
	))
	if err != nil {
		return nil, fmt.Errorf("create group type: %w", err)
	}
	return created, nil
}

func (r *GroupTypeRepository) List(ctx context.Context) ([]model.GroupType, error) {
	return r.Search(ctx, model.GroupTypeSearchFilters{})
}

func (r *GroupTypeRepository) Search(ctx context.Context, filters model.GroupTypeSearchFilters) ([]model.GroupType, error) {
	search := normalizeSearchFilter(filters.Search)
	status := normalizeSearchFilter(filters.Status)
	const query = `
		SELECT id, uuid, type_code, type_name, description, status,
			created_at, created_by, updated_at, updated_by
		FROM group_type
		WHERE ` + selectableGroupType + ` AND ($1::text IS NULL
			OR type_code ILIKE '%' || $1 || '%'
			OR type_name ILIKE '%' || $1 || '%'
			OR description ILIKE '%' || $1 || '%')
			AND ($2::text IS NULL OR status ILIKE $2)
		ORDER BY type_name, type_code`

	rows, err := r.db.Query(ctx, query, search, status)
	if err != nil {
		return nil, fmt.Errorf("search group types: %w", err)
	}
	defer rows.Close()

	groupTypes := make([]model.GroupType, 0)
	for rows.Next() {
		groupType, err := scanGroupType(rows)
		if err != nil {
			return nil, fmt.Errorf("scan group type: %w", err)
		}
		groupTypes = append(groupTypes, *groupType)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate group types: %w", err)
	}
	return groupTypes, nil
}

func scanGroupType(row rowScanner) (*model.GroupType, error) {
	var groupType model.GroupType
	if err := row.Scan(
		&groupType.ID, &groupType.UUID, &groupType.TypeCode, &groupType.TypeName,
		&groupType.Description, &groupType.Status, &groupType.CreatedAt,
		&groupType.CreatedBy, &groupType.UpdatedAt, &groupType.UpdatedBy,
	); err != nil {
		return nil, err
	}
	return &groupType, nil
}
