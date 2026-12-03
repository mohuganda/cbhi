package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrLocationNotFound = errors.New("location not found")

// DBTX is implemented by both pgxpool.Pool and pgx.Tx, allowing repository
// operations to participate in a caller-managed transaction when required.
type DBTX interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type LocationRepository struct {
	db DBTX
}

type LocationSearchFilters struct {
	SubRegion *string
	District  *string
	Village   *string
}

func NewLocationRepository(db DBTX) *LocationRepository {
	return &LocationRepository{db: db}
}

func (r *LocationRepository) Create(ctx context.Context, location *model.Location) (*model.Location, error) {
	const query = `
		INSERT INTO location (
			code, country, sub_region, district, county, subcounty,
			division, parish, village, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, uuid, code, country, sub_region, district, county,
			subcounty, division, parish, village, created_by, created_at,
			updated_by, updated_at`

	created, err := scanLocation(r.db.QueryRow(ctx, query,
		location.Code,
		location.Country,
		location.SubRegion,
		location.District,
		location.County,
		location.SubCounty,
		location.Division,
		location.Parish,
		location.Village,
		location.CreatedBy,
		location.UpdatedBy,
	))
	if err != nil {
		return nil, fmt.Errorf("create location: %w", err)
	}
	return created, nil
}

func (r *LocationRepository) FindByUUID(ctx context.Context, uuid pgtype.UUID) (*model.Location, error) {
	const query = `
		SELECT id, uuid, code, country, sub_region, district, county,
			subcounty, division, parish, village, created_by, created_at,
			updated_by, updated_at
		FROM location
		WHERE is_current=TRUE AND uuid = $1`

	location, err := scanLocation(r.db.QueryRow(ctx, query, uuid))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrLocationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find location by UUID: %w", err)
	}
	return location, nil
}

func (r *LocationRepository) FindByCode(ctx context.Context, code string) (*model.Location, error) {
	const query = `
		SELECT id, uuid, code, country, sub_region, district, county,
			subcounty, division, parish, village, created_by, created_at,
			updated_by, updated_at
		FROM location
		WHERE is_current=TRUE AND code = $1`

	location, err := scanLocation(r.db.QueryRow(ctx, query, code))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrLocationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find location by code: %w", err)
	}
	return location, nil
}

func (r *LocationRepository) List(ctx context.Context) ([]model.Location, error) {
	const query = `
		SELECT id, uuid, code, country, sub_region, district, county,
			subcounty, division, parish, village, created_by, created_at,
			updated_by, updated_at
		FROM location WHERE is_current=TRUE
		ORDER BY country, district NULLS FIRST, county NULLS FIRST,
			subcounty NULLS FIRST, parish NULLS FIRST, village NULLS FIRST`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}
	defer rows.Close()

	locations := make([]model.Location, 0)
	for rows.Next() {
		location, err := scanLocation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan location: %w", err)
		}
		locations = append(locations, *location)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate locations: %w", err)
	}
	return locations, nil
}

func (r *LocationRepository) ListPage(ctx context.Context, page, pageSize int, search string) ([]model.Location, int64, error) {
	search = strings.TrimSpace(search)
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM location WHERE is_current=TRUE AND ($1 = '' OR
		code ILIKE '%' || $1 || '%' OR country ILIKE '%' || $1 || '%' OR
		COALESCE(sub_region, '') ILIKE '%' || $1 || '%' OR COALESCE(district, '') ILIKE '%' || $1 || '%' OR
		COALESCE(county, '') ILIKE '%' || $1 || '%' OR COALESCE(subcounty, '') ILIKE '%' || $1 || '%' OR
		COALESCE(parish, '') ILIKE '%' || $1 || '%' OR COALESCE(village, '') ILIKE '%' || $1 || '%')`, search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count locations: %w", err)
	}
	rows, err := r.db.Query(ctx, `SELECT id, uuid, code, country, sub_region, district, county,
		subcounty, division, parish, village, created_by, created_at, updated_by, updated_at
		FROM location WHERE is_current=TRUE AND ($1 = '' OR code ILIKE '%' || $1 || '%' OR country ILIKE '%' || $1 || '%' OR
		COALESCE(sub_region, '') ILIKE '%' || $1 || '%' OR COALESCE(district, '') ILIKE '%' || $1 || '%' OR
		COALESCE(county, '') ILIKE '%' || $1 || '%' OR COALESCE(subcounty, '') ILIKE '%' || $1 || '%' OR
		COALESCE(parish, '') ILIKE '%' || $1 || '%' OR COALESCE(village, '') ILIKE '%' || $1 || '%')
		ORDER BY country, district NULLS FIRST, county NULLS FIRST, subcounty NULLS FIRST, parish NULLS FIRST, village NULLS FIRST
		LIMIT $2 OFFSET $3`, search, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list location page: %w", err)
	}
	defer rows.Close()
	items := make([]model.Location, 0, pageSize)
	for rows.Next() {
		item, err := scanLocation(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan location page: %w", err)
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate location page: %w", err)
	}
	return items, total, nil
}

// Search returns locations matching any supplied administrative filters.
// Matching is case-insensitive and partial; nil or blank filters are ignored.
func (r *LocationRepository) Search(ctx context.Context, filters LocationSearchFilters) ([]model.Location, error) {
	const query = `
		SELECT id, uuid, code, country, sub_region, district, county,
			subcounty, division, parish, village, created_by, created_at,
			updated_by, updated_at
		FROM location
		WHERE is_current=TRUE AND ($1::text IS NULL OR sub_region ILIKE '%' || $1 || '%')
			AND ($2::text IS NULL OR district ILIKE '%' || $2 || '%')
			AND ($3::text IS NULL OR village ILIKE '%' || $3 || '%')
		ORDER BY country, district NULLS FIRST, county NULLS FIRST,
			subcounty NULLS FIRST, parish NULLS FIRST, village NULLS FIRST`

	rows, err := r.db.Query(ctx, query,
		normalizeSearchFilter(filters.SubRegion),
		normalizeSearchFilter(filters.District),
		normalizeSearchFilter(filters.Village),
	)
	if err != nil {
		return nil, fmt.Errorf("search locations: %w", err)
	}
	defer rows.Close()

	locations := make([]model.Location, 0)
	for rows.Next() {
		location, err := scanLocation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan location search result: %w", err)
		}
		locations = append(locations, *location)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate location search results: %w", err)
	}
	return locations, nil
}

func (r *LocationRepository) Update(ctx context.Context, location *model.Location) (*model.Location, error) {
	const query = `
		UPDATE location
		SET code = $2,
			country = $3,
			sub_region = $4,
			district = $5,
			county = $6,
			subcounty = $7,
			division = $8,
			parish = $9,
			village = $10,
			updated_by = $11,
			updated_at = CURRENT_TIMESTAMP
		WHERE is_current=TRUE AND uuid = $1
		RETURNING id, uuid, code, country, sub_region, district, county,
			subcounty, division, parish, village, created_by, created_at,
			updated_by, updated_at`

	updated, err := scanLocation(r.db.QueryRow(ctx, query,
		location.UUID,
		location.Code,
		location.Country,
		location.SubRegion,
		location.District,
		location.County,
		location.SubCounty,
		location.Division,
		location.Parish,
		location.Village,
		location.UpdatedBy,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrLocationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update location: %w", err)
	}
	return updated, nil
}

func (r *LocationRepository) Delete(ctx context.Context, uuid pgtype.UUID) error {
	commandTag, err := r.db.Exec(ctx, `UPDATE location SET is_current=FALSE WHERE is_current=TRUE AND uuid = $1`, uuid)
	if err != nil {
		return fmt.Errorf("delete location: %w", err)
	}
	if commandTag.RowsAffected() == 0 {
		return ErrLocationNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(...any) error
}

func scanLocation(row rowScanner) (*model.Location, error) {
	var location model.Location
	err := row.Scan(
		&location.ID,
		&location.UUID,
		&location.Code,
		&location.Country,
		&location.SubRegion,
		&location.District,
		&location.County,
		&location.SubCounty,
		&location.Division,
		&location.Parish,
		&location.Village,
		&location.CreatedBy,
		&location.CreatedAt,
		&location.UpdatedBy,
		&location.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &location, nil
}

func normalizeSearchFilter(value *string) *string {
	if value == nil {
		return nil
	}
	normalized := strings.TrimSpace(*value)
	if normalized == "" {
		return nil
	}
	return &normalized
}

