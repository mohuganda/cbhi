package model

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

type GroupMember struct {
	ID               int64       `json:"id"`
	UUID             pgtype.UUID `json:"uuid"`
	GroupID          int64       `json:"group_id"`
	MemberID         int64       `json:"member_id"`
	MemberRole       *string     `json:"member_role,omitempty"`
	MembershipNumber *string     `json:"membership_number,omitempty"`
	JoinDate         time.Time   `json:"join_date"`
	ExitDate         *time.Time  `json:"exit_date,omitempty"`
	IsCurrent        bool        `json:"is_current"`
	CreatedBy        string      `json:"created_by"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedBy        *string     `json:"updated_by,omitempty"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

type GroupMemberAssignment struct {
	UserID       int64
	GroupNumber  string
	MemberID     int64
	MemberNumber string
	GroupMember  GroupMember
}
