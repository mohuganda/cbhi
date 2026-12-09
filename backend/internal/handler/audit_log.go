package handler

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type AuditLogReader interface {
	List(context.Context, int64, model.AuditFilter) ([]model.AuditEntry, int64, error)
}

func NewWithAuditLog(audit AuditLogReader) *Handler { return &Handler{auditLog: audit} }

// ListAuditLogs returns recorded changes inside the caller's units, newest first.
// Filters: table, actor, record_id, from and to (YYYY-MM-DD, to inclusive), page, page_size.
func (h *Handler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	principal, ok := middleware.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication is required"})
		return
	}
	if h.auditLog == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "audit log is unavailable"})
		return
	}
	query := r.URL.Query()
	filter := model.AuditFilter{
		TableName: strings.TrimSpace(query.Get("table")),
		Actor:     strings.TrimSpace(query.Get("actor")),
		Page:      positiveQueryInt(r, "page", 1, 1_000_000),
		PageSize:  positiveQueryInt(r, "page_size", 50, 200),
	}
	if value := strings.TrimSpace(query.Get("record_id")); value != "" {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "record_id must be a positive integer"})
			return
		}
		filter.RecordID = id
	}
	for _, bound := range []struct {
		name   string
		target **time.Time
		days   int
	}{{"from", &filter.From, 0}, {"to", &filter.To, 1}} {
		if value := strings.TrimSpace(query.Get(bound.name)); value != "" {
			day, err := time.Parse("2006-01-02", value)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": bound.name + " must use YYYY-MM-DD"})
				return
			}
			day = day.AddDate(0, 0, bound.days)
			*bound.target = &day
		}
	}
	entries, total, err := h.auditLog.List(r.Context(), principal.UserID, filter)
	if err != nil {
		slog.Error("list audit log", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load the audit log"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": entries, "total": total, "page": filter.Page, "page_size": filter.PageSize})
}
