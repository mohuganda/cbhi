package handler

import (
	"net/http"
	"strconv"
	"strings"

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

func (h *Handler) updateMemberRegistrationDetails(r *http.Request, memberID int64, address *memberAddressDetails, group *memberGroupDetails, updatedBy string) error {
	if address != nil {
		_, err := h.db.Exec(r.Context(), `UPDATE member_address SET address_type = (SELECT id FROM address_type WHERE code = $2 AND is_active = TRUE),
			country=$3, sub_region=$4, district=$5, county=$6, subcounty=$7, parish=$8, village=$9, updated_by=$10, updated_at=CURRENT_TIMESTAMP
			WHERE id = (SELECT id FROM member_address WHERE member_id=$1 ORDER BY is_primary DESC, effective_start_date DESC, id DESC LIMIT 1)`,
			memberID, address.AddressTypeCode, address.Country, address.SubRegion, address.District, address.County, address.SubCounty, address.Parish, address.Village, updatedBy)
		if err != nil {
			return err
		}
	}
	if group != nil {
		return repository.NewGroupMemberRepository(h.db).MoveToGroup(r.Context(), memberID, strings.TrimSpace(group.GroupNumber), updatedBy)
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
		WHERE group_member.member_id = $1 AND group_member.is_current = TRUE AND "group".is_current=TRUE ORDER BY group_member.id DESC LIMIT 1`, id).Scan(&group.GroupNumber)
	if err == nil {
		result.Group = &group
	}
	writeJSON(w, http.StatusOK, result)
}
