package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type createGroupTypeRequest struct {
	TypeCode    string  `json:"type_code"`
	TypeName    string  `json:"type_name"`
	Description *string `json:"description"`
	Status      string  `json:"status"`
	CreatedBy   string  `json:"created_by"`
}

func (h *Handler) CreateGroupType(w http.ResponseWriter, r *http.Request) {
	var request createGroupTypeRequest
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
	var ok bool
	if request.CreatedBy, ok = actor(w, r); !ok {
		return
	}

	created, err := h.groupTypes.Create(r.Context(), &model.GroupType{
		TypeCode: request.TypeCode, TypeName: request.TypeName,
		Description: request.Description, Status: request.Status, CreatedBy: request.CreatedBy,
	})
	if errors.Is(err, service.ErrInvalidGroupType) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		slog.Error("create group type", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create group type"})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) ListGroupTypes(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	groupTypes, err := h.groupTypes.Search(r.Context(), model.GroupTypeSearchFilters{
		Search: queryValue(query.Get("search")),
		Status: queryValue(query.Get("status")),
	})
	if err != nil {
		slog.Error("list group types", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list group types"})
		return
	}
	writeJSON(w, http.StatusOK, groupTypes)
}
