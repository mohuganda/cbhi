package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

type startEncounterRequest struct {
	MemberNumber  string  `json:"member_number"`
	PolicyID      int64   `json:"policy_id"`
	EncounterType string  `json:"encounter_type"`
	Notes         *string `json:"notes"`
	CreatedBy     string  `json:"created_by"`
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
	request.CreatedBy = strings.TrimSpace(request.CreatedBy)
	if request.MemberNumber == "" || request.PolicyID <= 0 || request.EncounterType == "" || request.CreatedBy == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member_number, policy_id, encounter_type and created_by are required"})
		return
	}
	// The member must be inside the caller's organisation scope, the same
	// rule as the encounter routes by ID and member routes.
	if !h.requireAccessibleMember(w, r, 0, request.MemberNumber) {
		return
	}
	// The encounter is booked to a provider of the package's scheme
	// organisation, so the package must be in scope too. Otherwise a member
	// enrolled in another organisation's scheme could have an encounter
	// started there.
	if !h.requireEnrollmentPolicy(w, r, request.PolicyID) {
		return
	}
	created, err := h.encounters.Start(r.Context(), &model.StartEncounter{MemberNumber: request.MemberNumber, PolicyID: request.PolicyID, EncounterType: request.EncounterType, Notes: trimNullable(request.Notes), CreatedBy: request.CreatedBy})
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
