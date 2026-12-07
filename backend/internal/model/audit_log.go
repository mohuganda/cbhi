package model

import (
	"encoding/json"
	"time"
)

// AuditEntry is one recorded change from the append-only audit log.
type AuditEntry struct {
	ID                   int64           `json:"id"`
	OccurredAt           time.Time       `json:"occurred_at"`
	TableName            string          `json:"table_name"`
	Operation            string          `json:"operation"`
	RecordID             *int64          `json:"record_id,omitempty"`
	SubjectUserID        *int64          `json:"subject_user_id,omitempty"`
	SubjectRoleID        *int64          `json:"subject_role_id,omitempty"`
	ActorUserID          *int64          `json:"actor_user_id,omitempty"`
	Actor                string          `json:"actor"`
	OrganisationUnitID   *int64          `json:"organisation_unit_id,omitempty"`
	OrganisationUnitName string          `json:"organisation_unit_name,omitempty"`
	Before               json.RawMessage `json:"before,omitempty"`
	After                json.RawMessage `json:"after,omitempty"`
}

// AuditFilter narrows an audit log listing; zero values mean no filter.
type AuditFilter struct {
	TableName string
	Actor     string
	RecordID  int64
	From, To  *time.Time
	Page      int
	PageSize  int
}
