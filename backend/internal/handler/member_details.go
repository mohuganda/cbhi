package handler

import (
	"context"
	"net/http"
	"strconv"

	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type memberAddressDetails struct {
	AddressTypeCode string  `json:"address_type_code"`
	Country         *string `json:"country"`
	SubRegion       *string `json:"sub_region"`
	District        *string `json:"district"`
	County          *string `json:"county"`
	SubCounty       *string `json:"subcounty"`
	Parish          *string `json:"parish"`
	Village         *string `json:"village"`
}

// updateMemberRegistrationDetails runs on the caller's transaction so it is
// saved or rolled back with the rest of the member update.
func updateMemberRegistrationDetails(ctx context.Context, db repository.DBTX, memberID int64, address *memberAddressDetails, group *memberGroupDetails, updatedBy string) error {
	if address != nil {
		_, err := db.Exec(ctx, `UPDATE member_address SET address_type = (SELECT id FROM address_type WHERE code = $2 AND is_active = TRUE),
			country=$3, sub_region=$4, district=$5, county=$6, subcounty=$7, parish=$8, village=$9, updated_by=$10, updated_at=CURRENT_TIMESTAMP
			WHERE id = (SELECT id FROM member_address WHERE member_id=$1 ORDER BY is_primary DESC, effective_start_date DESC, id DESC LIMIT 1)`,
			memberID, address.AddressTypeCode, address.Country, address.SubRegion, address.District, address.County, address.SubCounty, address.Parish, address.Village, updatedBy)
		if err != nil {
			return err
		}
	}
	if group != nil {
		if group.GroupNumber == "" {
			_, err := db.Exec(ctx, `UPDATE group_member SET is_current=FALSE, updated_by=$2, updated_at=CURRENT_TIMESTAMP WHERE member_id=$1 AND is_current=TRUE`, memberID, updatedBy)
			return err
		}
		tag, err := db.Exec(ctx, `UPDATE group_member SET group_id=(SELECT id FROM "group" WHERE is_current=TRUE AND group_number=$2), updated_by=$3, updated_at=CURRENT_TIMESTAMP WHERE member_id=$1 AND is_current=TRUE`, memberID, group.GroupNumber, updatedBy)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			_, err = db.Exec(ctx, `INSERT INTO group_member (group_id, member_id, member_role, join_date, is_current, created_by) VALUES ((SELECT id FROM "group" WHERE is_current=TRUE AND group_number=$2), $1, 'member', CURRENT_DATE, TRUE, $3)`, memberID, group.GroupNumber, updatedBy)
		}
		return err
	}
	return nil
}

type memberGroupDetails struct {
	GroupNumber string `json:"group_number"`
}

type memberRegistrationDetails struct {
	Address *memberAddressDetails `json:"address"`
	Group   *memberGroupDetails   `json:"group_assignment"`
}

func (h *Handler) GetMemberRegistrationDetails(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member id must be a positive integer"})
		return
	}
	if h.db == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "member detail store is unavailable"})
		return
	}
	result := memberRegistrationDetails{}
	address := memberAddressDetails{}
	err = h.db.QueryRow(r.Context(), `SELECT address_type.code, country, sub_region, district, county, subcounty, parish, village
		FROM member_address JOIN address_type ON address_type.id = member_address.address_type
		WHERE member_id = $1 ORDER BY is_primary DESC, effective_start_date DESC, member_address.id DESC LIMIT 1`, id).
		Scan(&address.AddressTypeCode, &address.Country, &address.SubRegion, &address.District, &address.County, &address.SubCounty, &address.Parish, &address.Village)
	if err == nil {
		result.Address = &address
	}
	group := memberGroupDetails{}
	err = h.db.QueryRow(r.Context(), `SELECT "group".group_number FROM group_member JOIN "group" ON "group".id = group_member.group_id
		WHERE group_member.member_id = `+repository.GroupMemberSourceSQL("$1", "CURRENT_DATE")+`
		AND group_member.is_current AND "group".is_current AND group_member.join_date<=CURRENT_DATE
		AND (group_member.exit_date IS NULL OR group_member.exit_date>=CURRENT_DATE)
		ORDER BY group_member.join_date DESC, group_member.id DESC LIMIT 1`, id).Scan(&group.GroupNumber)
	if err == nil {
		result.Group = &group
	}
	writeJSON(w, http.StatusOK, result)
}
