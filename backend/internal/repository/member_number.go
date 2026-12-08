package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// assignEnrollmentMemberNumber keeps an existing member identifier and assigns
// a household sequence only when a new identifier needs one.
func assignEnrollmentMemberNumber(ctx context.Context, tx pgx.Tx, schemeID, memberID, enrollmentID int64, principalID, relationshipType *int64, updatedBy string, replaceNumber bool) (string, error) {
	householdEnrollmentID := enrollmentID
	if principalID != nil {
		householdEnrollmentID = *principalID
	}
	var household *int
	if err := tx.QueryRow(ctx, `SELECT household_number FROM policy_member
        WHERE id=$1 FOR NO KEY UPDATE`, householdEnrollmentID).Scan(&household); err != nil {
		return "", err
	}
	var number, nationality string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(number, ''), COALESCE(nationality, '')
        FROM member WHERE is_current=TRUE AND id=$1 FOR NO KEY UPDATE`, memberID).Scan(&number, &nationality); err != nil {
		return "", err
	}
	if number != "" && !replaceNumber {
		return number, nil
	}
	country, err := membershipCountryCode(nationality)
	if err != nil {
		return "", err
	}
	if household == nil {
		var allocated int
		err := tx.QueryRow(ctx, `INSERT INTO scheme_household_counter AS counter (scheme_id, household_number)
            VALUES ($1, 1)
            ON CONFLICT (scheme_id) DO UPDATE SET household_number = counter.household_number + 1
                WHERE counter.household_number < 9999
            RETURNING household_number`, schemeID).Scan(&allocated)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", fmt.Errorf("scheme %d has reached the membership number limit of 9999 households", schemeID)
		}
		if err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, `UPDATE policy_member SET household_number=$2 WHERE id=$1`, householdEnrollmentID, allocated); err != nil {
			return "", err
		}
		household = &allocated
	}

	suffix := "01"
	if principalID != nil {
		suffix, err = dependantMemberSuffix(ctx, tx, *principalID, enrollmentID, relationshipType)
		if err != nil {
			return "", err
		}
	}
	number = formatEnrollmentMemberNumber(country, schemeID, *household, suffix)
	if _, err := tx.Exec(ctx, `UPDATE member SET number=$2, updated_by=$3,
        updated_at=CURRENT_TIMESTAMP WHERE id=$1`, memberID, number, updatedBy); err != nil {
		return "", err
	}
	return number, nil
}

func formatEnrollmentMemberNumber(country string, schemeID int64, household int, suffix string) string {
	return fmt.Sprintf("%s%02d%04d-%s", country, schemeID, household, suffix)
}

var membershipCountryCodes = func() map[string]string {
	codes := map[string]string{
		"UGANDAN":                          "UG",
		"DEMOCRATIC REPUBLIC OF THE CONGO": "CD",
		"TANZANIA, UNITED REPUBLIC OF":     "TZ",
	}
	for first := 'A'; first <= 'Z'; first++ {
		for second := 'A'; second <= 'Z'; second++ {
			code := string([]rune{first, second})
			region, err := language.ParseRegion(code)
			if err == nil && region.IsCountry() && !region.IsPrivateUse() {
				codes[strings.ToUpper(display.English.Regions().Name(region))] = code
			}
		}
	}
	return codes
}()

func membershipCountryCode(nationality string) (string, error) {
	name := strings.ToUpper(strings.TrimSpace(nationality))
	if name == "" {
		return "UG", nil
	}
	if code := membershipCountryCodes[name]; code != "" {
		return code, nil
	}
	return "", fmt.Errorf("no country code found for nationality %q", nationality)
}

func dependantMemberSuffix(ctx context.Context, db DBTX, principalID, enrollmentID int64, relationshipType *int64) (string, error) {
	used := map[int]bool{1: true}
	rows, err := db.Query(ctx, `SELECT COALESCE(member.number, '') FROM policy_member JOIN member ON member.id=policy_member.member_id WHERE policy_member.id<>$2 AND (policy_member.id=$1 OR policy_member.principal_policy_member_id=$1)`, principalID, enrollmentID)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var number string
		if err := rows.Scan(&number); err != nil {
			rows.Close()
			return "", err
		}
		parts := strings.Split(number, "-")
		if len(parts) > 0 {
			used[memberSuffixPosition(parts[len(parts)-1])] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	spouse := false
	if relationshipType != nil {
		var code, description string
		if err := db.QueryRow(ctx, `SELECT code, description FROM relationship_type WHERE id=$1`, *relationshipType).Scan(&code, &description); err != nil {
			return "", err
		}
		spouse = strings.Contains(strings.ToLower(code+" "+description), "spous")
	}
	return nextMemberSuffix(used, spouse), nil
}

func nextMemberSuffix(used map[int]bool, spouse bool) string {
	if spouse && !used[2] {
		return "02"
	}
	for position := 3; ; position++ {
		if !used[position] {
			return fmt.Sprintf("%02d", position)
		}
	}
}

// Treat legacy letter suffixes as occupied positions in the numeric sequence.
func memberSuffixPosition(suffix string) int {
	if position, err := strconv.Atoi(suffix); err == nil {
		return position
	}
	position := 0
	for _, letter := range suffix {
		if letter < 'A' || letter > 'Z' {
			return 0
		}
		position = position*26 + int(letter-'A') + 1
	}
	return position
}
