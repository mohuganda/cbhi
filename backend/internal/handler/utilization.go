package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	pdfdocument "github.com/moh-uganda/cbhi/backend/internal/pdf"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

func (h *Handler) GetCurrentMemberEncounter(w http.ResponseWriter, r *http.Request) {
	memberNumber := strings.TrimSpace(r.PathValue("member_number"))
	if memberNumber == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member number is required"})
		return
	}
	item, err := h.encounterUtilization.CurrentByMember(r.Context(), memberNumber)
	if errors.Is(err, repository.ErrEncounterNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		slog.Error("get current encounter", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to get current encounter"})
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) ListMemberEncounters(w http.ResponseWriter, r *http.Request) {
	memberNumber := strings.TrimSpace(r.PathValue("member_number"))
	if memberNumber == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member number is required"})
		return
	}
	items, err := h.encounterUtilization.ListByMember(r.Context(), memberNumber)
	if err != nil {
		slog.Error("list member encounters", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list member encounters"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) DownloadEncounterInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "encounter id must be a positive integer"})
		return
	}
	invoice, err := h.encounterUtilization.Invoice(r.Context(), id)
	switch {
	case errors.Is(err, repository.ErrEncounterNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, repository.ErrEncounterNotCompleted):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case err != nil:
		slog.Error("generate encounter invoice", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to generate invoice"})
		return
	}
	document := pdfdocument.Invoice(invoice)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="invoice-`+invoice.Encounter.EncounterNumber+`.pdf"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(document)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(document)
}

func (h *Handler) ListServiceUtilization(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "encounter id must be a positive integer"})
		return
	}
	items, err := h.encounterUtilization.ListUtilization(r.Context(), id)
	if err != nil {
		slog.Error("list utilization", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list service utilization"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

type recordUtilizationRequest struct {
	PolicyServiceID     int64   `json:"policy_service_id"`
	Quantity            float64 `json:"quantity"`
	UnitAmount          float64 `json:"unit_amount"`
	AuthorizationNumber *string `json:"authorization_number"`
	Notes               *string `json:"notes"`
	CreatedBy           string  `json:"created_by"`
}

func (h *Handler) RecordServiceUtilization(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "encounter id must be a positive integer"})
		return
	}
	var request recordUtilizationRequest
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
	request.CreatedBy = strings.TrimSpace(request.CreatedBy)
	if request.PolicyServiceID <= 0 || request.Quantity <= 0 || request.CreatedBy == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy_service_id, positive quantity and created_by are required"})
		return
	}
	item, err := h.encounterUtilization.RecordUtilization(r.Context(), &model.RecordUtilization{EncounterID: id, PolicyServiceID: request.PolicyServiceID, Quantity: request.Quantity, AuthorizationNumber: trimNullable(request.AuthorizationNumber), Notes: trimNullable(request.Notes), CreatedBy: request.CreatedBy})
	switch {
	case errors.Is(err, repository.ErrEncounterNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, repository.ErrProviderTariffUnavailable), errors.Is(err, repository.ErrEncounterNotInProgress), errors.Is(err, repository.ErrServiceNotCovered), errors.Is(err, repository.ErrServiceLimitExceeded), errors.Is(err, repository.ErrAuthorizationRequired):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
	case err != nil:
		slog.Error("record utilization", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to record service utilization"})
	default:
		writeJSON(w, http.StatusCreated, item)
	}
}

type encounterStatusRequest struct {
	Status    string `json:"status"`
	UpdatedBy string `json:"updated_by"`
}

func (h *Handler) UpdateEncounterStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "encounter id must be a positive integer"})
		return
	}
	var request encounterStatusRequest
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
	request.Status, request.UpdatedBy = strings.ToUpper(strings.TrimSpace(request.Status)), strings.TrimSpace(request.UpdatedBy)
	if (request.Status != "COMPLETED" && request.Status != "CANCELLED") || request.UpdatedBy == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "status must be COMPLETED or CANCELLED and updated_by is required"})
		return
	}
	item, err := h.encounterUtilization.SetStatus(r.Context(), id, request.Status, request.UpdatedBy)
	if errors.Is(err, repository.ErrEncounterNotInProgress) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		slog.Error("update encounter status", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update encounter"})
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) ListEncounterServices(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "invalid encounter id"})
		return
	}
	items, err := repository.NewEncounterRepository(h.db).ServiceOptions(r.Context(), id)
	if err != nil {
		slog.Error("encounter services", "error", err)
		writeJSON(w, 500, map[string]string{"error": "could not load provider service costs"})
		return
	}
	writeJSON(w, 200, items)
}
