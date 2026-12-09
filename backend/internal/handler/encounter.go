package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type startEncounterRequest struct {
	MemberNumber           string   `json:"member_number"`
	PolicyID               int64    `json:"policy_id"`
	EncounterType          string   `json:"encounter_type"`
	Notes                  *string  `json:"notes"`
	CopaymentAmount        *float64 `json:"copayment_amount"`
	CopaymentMethod        *string  `json:"copayment_method"`
	CopaymentReceiptNumber *string  `json:"copayment_receipt_number"`
	CreatedBy              string   `json:"created_by"`
}

func (h *Handler) StartEncounter(w http.ResponseWriter, r *http.Request) {
	var request startEncounterRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return
	}
	request.MemberNumber = strings.TrimSpace(request.MemberNumber)
	request.EncounterType = strings.ToUpper(strings.TrimSpace(request.EncounterType))
	var ok bool
	if request.CreatedBy, ok = actor(w, r); !ok {
		return
	}
	if request.MemberNumber == "" || request.PolicyID <= 0 || request.EncounterType == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member_number, policy_id and encounter_type are required"})
		return
	}
	request.CopaymentMethod = trimNullable(request.CopaymentMethod)
	if !validEncounterCopayment(request.CopaymentAmount, request.CopaymentMethod) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "copayment requires a positive UGX amount with up to two decimal places and a valid payment method"})
		return
	}
	request.CopaymentReceiptNumber = trimNullable(request.CopaymentReceiptNumber)
	if request.CopaymentAmount != nil && request.CopaymentReceiptNumber == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "receipt number is required for a copayment"})
		return
	}
	if request.CopaymentReceiptNumber != nil && (request.CopaymentAmount == nil || utf8.RuneCountInString(*request.CopaymentReceiptNumber) > 64) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "receipt number requires a copayment and must be at most 64 characters"})
		return
	}
	created, err := h.encounters.Start(r.Context(), &model.StartEncounter{
		MemberNumber: request.MemberNumber, PolicyID: request.PolicyID, EncounterType: request.EncounterType,
		Notes: trimNullable(request.Notes), CreatedBy: request.CreatedBy,
		CopaymentAmount: request.CopaymentAmount, CopaymentMethod: request.CopaymentMethod,
		CopaymentReceiptNumber: request.CopaymentReceiptNumber,
	})
	switch {
	case errors.Is(err, repository.ErrEncounterAlreadyExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrNoActivePolicyEnrollment), errors.Is(err, repository.ErrEncounterProviderNotFound):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
	case err != nil:
		slog.Error("start encounter", "member_number", request.MemberNumber, "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to start encounter"})
	default:
		writeJSON(w, http.StatusCreated, created)
	}
}

func validEncounterCopayment(amount *float64, method *string) bool {
	if amount == nil || method == nil {
		return amount == nil && method == nil
	}
	if *amount < 0.01 || *amount > 9999999999.99 || math.Round(*amount*100)/100 != *amount {
		return false
	}
	*method = strings.ToUpper(*method)
	switch *method {
	case "CASH", "MOBILE_MONEY", "BANK_TRANSFER", "CARD", "CHEQUE":
		return true
	default:
		return false
	}
}
