package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type assignGroupMemberRequest struct {
	GroupNumber      string  `json:"group_number"`
	MemberID         int64   `json:"member_id"`
	MemberNumber     string  `json:"member_number"`
	MemberRole       *string `json:"member_role"`
	MembershipNumber *string `json:"membership_number"`
	JoinDate         string  `json:"join_date"`
	ExitDate         *string `json:"exit_date"`
	IsCurrent        *bool   `json:"is_current"`
	CreatedBy        string  `json:"created_by"`
}

func (h *Handler) AssignGroupMember(w http.ResponseWriter, r *http.Request) {
	var request assignGroupMemberRequest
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

	assignment, err := parseGroupMemberAssignment(request, request.CreatedBy)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	created, err := h.groupMembers.Assign(r.Context(), assignment)
	if errors.Is(err, service.ErrInvalidGroupMember) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	switch {
	case errors.Is(err, repository.ErrGroupNotFound):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "group not found"})
		return
	case errors.Is(err, repository.ErrGroupMemberNotFound):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member not found"})
		return
	case errors.Is(err, repository.ErrGroupInactive), errors.Is(err, repository.ErrGroupMemberInactive), errors.Is(err, repository.ErrGroupMemberDeceased):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, repository.ErrGroupMemberAlreadyExists), errors.Is(err, repository.ErrAlreadyInGroup):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case err != nil:
		slog.Error("assign group member", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to assign member to group"})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// parseGroupMemberAssignment records the assignment under createdBy, the authenticated user.
func parseGroupMemberAssignment(request assignGroupMemberRequest, createdBy string) (*model.GroupMemberAssignment, error) {
	joinDate, err := parseDate(request.JoinDate)
	if err != nil {
		return nil, fmt.Errorf("join_date must use YYYY-MM-DD")
	}
	exitDate, err := parseOptionalDate(request.ExitDate)
	if err != nil {
		return nil, fmt.Errorf("exit_date must use YYYY-MM-DD")
	}
	// is_current is the soft-delete flag; new memberships are always current.
	if request.IsCurrent != nil && !*request.IsCurrent {
		return nil, fmt.Errorf("is_current cannot be false; new group memberships are always current")
	}
	if exitDate != nil && exitDate.Before(currentDate()) {
		return nil, fmt.Errorf("exit_date cannot be in the past for a current group membership")
	}
	return &model.GroupMemberAssignment{
		GroupNumber: request.GroupNumber, MemberID: request.MemberID, MemberNumber: request.MemberNumber,
		GroupMember: model.GroupMember{
			MemberRole: request.MemberRole, MembershipNumber: request.MembershipNumber,
			JoinDate: joinDate, ExitDate: exitDate,
			IsCurrent: true, CreatedBy: createdBy,
		},
	}, nil
}

// currentDate is today at midnight UTC, comparable with parseDate.
func currentDate() time.Time {
	year, month, day := time.Now().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
