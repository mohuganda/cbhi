package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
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

	status := http.StatusCreated
	if r.Method == http.MethodPut {
		memberID, memberErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
		membershipID, idErr := strconv.ParseInt(r.PathValue("membershipID"), 10, 64)
		if memberErr != nil || idErr != nil || membershipID <= 0 || memberID <= 0 || memberID != assignment.MemberID {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid member or membership ID"})
			return
		}
		principal, _ := middleware.PrincipalFromContext(r.Context())
		assignment.UserID = principal.UserID
		assignment.GroupMember.ID = membershipID
		status = http.StatusOK
	}
	created, err := h.groupMembers.Assign(r.Context(), assignment)
	if errors.Is(err, service.ErrInvalidGroupMember) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	switch {
	case errors.Is(err, repository.ErrGroupMembershipUnavailable):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, repository.ErrGroupNotFound):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "group not found"})
		return
	case errors.Is(err, repository.ErrGroupMemberNotFound):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member not found"})
		return
	case errors.Is(err, repository.ErrGroupMemberAlreadyExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case err != nil:
		slog.Error("assign group member", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to assign member to group"})
		return
	}
	writeJSON(w, status, created)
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
	return &model.GroupMemberAssignment{
		GroupNumber: request.GroupNumber, MemberID: request.MemberID, MemberNumber: request.MemberNumber,
		GroupMember: model.GroupMember{
			MemberRole: request.MemberRole, MembershipNumber: request.MembershipNumber,
			JoinDate: joinDate, ExitDate: exitDate,
			IsCurrent: boolValue(request.IsCurrent, true), CreatedBy: createdBy,
		},
	}, nil
}
