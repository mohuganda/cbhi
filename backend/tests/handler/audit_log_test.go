package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/handler"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type auditLogStub struct {
	user   int64
	filter model.AuditFilter
}

func (s *auditLogStub) List(_ context.Context, user int64, filter model.AuditFilter) ([]model.AuditEntry, int64, error) {
	s.user, s.filter = user, filter
	return []model.AuditEntry{{ID: 1, TableName: "member", Operation: "UPDATE", Actor: "mutoni"}}, 1, nil
}

func TestListAuditLogs(t *testing.T) {
	stub := &auditLogStub{}
	h := handler.NewWithAuditLog(stub)
	res := httptest.NewRecorder()
	serveAs("imis", h.ListAuditLogs, res, httptest.NewRequest(http.MethodGet, "/api/v1/audit-logs?table=member&actor=mut&record_id=5&from=2026-12-01&to=2026-12-07&page=2&page_size=20", nil))
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"total":1`) {
		t.Fatalf("got %d %s", res.Code, res.Body.String())
	}
	f := stub.filter
	if stub.user != 7 || f.TableName != "member" || f.Actor != "mut" || f.RecordID != 5 || f.Page != 2 || f.PageSize != 20 ||
		!f.From.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || !f.To.Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("filter %+v for user %d", f, stub.user)
	}
	for _, query := range []string{"record_id=x", "from=07-12-2026", "to=yesterday"} {
		res := httptest.NewRecorder()
		serveAs("imis", h.ListAuditLogs, res, httptest.NewRequest(http.MethodGet, "/api/v1/audit-logs?"+query, nil))
		if res.Code != http.StatusBadRequest {
			t.Fatalf("%s: got %d %s", query, res.Code, res.Body.String())
		}
	}
}
