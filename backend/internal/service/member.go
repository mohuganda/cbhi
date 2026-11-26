package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

var ErrInvalidMemberRegistration = errors.New("invalid member registration")
var ugandaPhonePattern = regexp.MustCompile(`^(?:0[2-7][0-9]{8}|\+?256[2-7][0-9]{8})$`)

type MemberRegistrar interface {
	Register(context.Context, *model.MemberRegistration) (*model.Member, error)
	List(context.Context) ([]model.Member, error)
	FindByID(context.Context, int64) (*model.Member, error)
	Search(context.Context, repository.MemberSearchFilters) ([]model.Member, error)
}

type MemberUpdater interface {
	Update(context.Context, *model.Member) (*model.Member, error)
}

type MemberSearchFilters struct {
	UserID      int64
	Name        *string
	PhoneNumber *string
	NIN         *string
}

func (s *MemberService) List(ctx context.Context) ([]model.Member, error) {
	return s.Search(ctx, MemberSearchFilters{})

}

func (s *MemberService) Search(ctx context.Context, filters MemberSearchFilters) ([]model.Member, error) {
	members, err := s.members.Search(ctx, repository.MemberSearchFilters{
		UserID: filters.UserID, Name: filters.Name, PhoneNumber: filters.PhoneNumber, NIN: filters.NIN,
	})
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	return members, nil
}

func (s *MemberService) GetByID(ctx context.Context, id int64) (*model.Member, error) {
	if id <= 0 {
		return nil, invalidMemberRegistration("member ID must be greater than zero")
	}
	member, err := s.members.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get member: %w", err)
	}
	return member, nil
}

func (s *MemberService) Update(ctx context.Context, member *model.Member) (*model.Member, error) {
	if member == nil {
		return nil, invalidMemberRegistration("member is required")
	}
	member.Number = strings.TrimSpace(member.Number)
	member.FirstName = strings.TrimSpace(member.FirstName)
	member.LastName = strings.TrimSpace(member.LastName)
	member.Status = strings.TrimSpace(member.Status)
	if member.ID <= 0 || member.FirstName == "" || member.LastName == "" || member.DateOfBirth.IsZero() || member.Status == "" || member.UpdatedBy == nil || strings.TrimSpace(*member.UpdatedBy) == "" {
		return nil, invalidMemberRegistration("member id, first name, last name, date of birth, status and updated_by are required")
	}
	updatedBy := strings.TrimSpace(*member.UpdatedBy)
	member.UpdatedBy = &updatedBy
	member.NationalIDNumber = normalizeOptionalNationalID(member.NationalIDNumber)
	member.PrimaryPhoneNumber = normalizeOptionalPhone(member.PrimaryPhoneNumber)
	member.AlternatePhoneNumber = normalizeOptionalPhone(member.AlternatePhoneNumber)
	if err := normalizeMemberEmail(member); err != nil {
		return nil, err
	}
	updater, ok := s.members.(MemberUpdater)
	if !ok {
		return nil, errors.New("update member: repository does not support updates")
	}
	updated, err := updater.Update(ctx, member)
	if err != nil {
		return nil, fmt.Errorf("update member: %w", err)
	}
	return updated, nil
}

type MemberService struct {
	members MemberRegistrar
}

func NewMemberService(members MemberRegistrar) *MemberService {
	return &MemberService{members: members}
}

func (s *MemberService) Register(ctx context.Context, registration *model.MemberRegistration) (*model.Member, error) {
	if registration == nil {
		return nil, invalidMemberRegistration("registration is required")
	}

	m := &registration.Member
	a := &registration.Address
	m.Number = strings.TrimSpace(m.Number)
	m.FirstName = strings.TrimSpace(m.FirstName)
	m.LastName = strings.TrimSpace(m.LastName)
	m.Status = strings.TrimSpace(m.Status)
	m.CreatedBy = strings.TrimSpace(m.CreatedBy)
	m.NationalIDNumber = normalizeOptionalNationalID(m.NationalIDNumber)
	m.PrimaryPhoneNumber = normalizeOptionalPhone(m.PrimaryPhoneNumber)
	m.AlternatePhoneNumber = normalizeOptionalPhone(m.AlternatePhoneNumber)
	a.Village = trimOptionalString(a.Village)
	a.Country = trimOptionalString(a.Country)
	a.SubRegion = trimOptionalString(a.SubRegion)
	a.District = trimOptionalString(a.District)
	a.County = trimOptionalString(a.County)
	a.SubCounty = trimOptionalString(a.SubCounty)
	a.Parish = trimOptionalString(a.Parish)
	a.AddressTypeCode = strings.TrimSpace(a.AddressTypeCode)
	a.Status = strings.TrimSpace(a.Status)
	if registration.Relationship != nil {
		r := registration.Relationship
		r.RelatedMemberNumber = strings.TrimSpace(r.RelatedMemberNumber)
		r.RelationshipTypeCode = strings.TrimSpace(r.RelationshipTypeCode)
		r.Status = strings.TrimSpace(r.Status)
	}

	switch {
	case m.FirstName == "":
		return nil, invalidMemberRegistration("first_name is required")
	case m.LastName == "":
		return nil, invalidMemberRegistration("last_name is required")
	case m.DateOfBirth.IsZero():
		return nil, invalidMemberRegistration("date_of_birth is required")
	case m.Status == "":
		return nil, invalidMemberRegistration("status is required")
	case m.CreatedBy == "":
		return nil, invalidMemberRegistration("created_by is required")
	case m.PrimaryPhoneNumber != nil && *m.PrimaryPhoneNumber != "" && !ugandaPhonePattern.MatchString(*m.PrimaryPhoneNumber):
		return nil, fieldError(ErrInvalidMemberRegistration, "primary_phone_number", "primary_phone_number must be a valid Ugandan phone number")
	case m.AlternatePhoneNumber != nil && *m.AlternatePhoneNumber != "" && !ugandaPhonePattern.MatchString(*m.AlternatePhoneNumber):
		return nil, fieldError(ErrInvalidMemberRegistration, "alternate_phone_number", "alternate_phone_number must be a valid Ugandan phone number")
	case a.AddressTypeCode == "":
		return nil, invalidMemberRegistration("address_type_code is required")
	case a.Status == "":
		return nil, invalidMemberRegistration("address status is required")
	case a.EffectiveStartDate.IsZero():
		return nil, invalidMemberRegistration("address effective_start_date is required")
	}
	if r := registration.Relationship; r != nil {
		switch {
		case r.RelatedMemberNumber == "":
			return nil, invalidMemberRegistration("related_member_number is required")
		case r.RelationshipTypeCode == "":
			return nil, invalidMemberRegistration("relationship_type_code is required")
		case r.Status == "":
			return nil, invalidMemberRegistration("relationship status is required")
		case r.EffectiveFrom.IsZero():
			return nil, invalidMemberRegistration("relationship effective_from is required")
		}
	}
	if assignment := registration.GroupAssignment; assignment != nil {
		assignment.GroupNumber = strings.TrimSpace(assignment.GroupNumber)
		assignment.GroupMember.CreatedBy = strings.TrimSpace(assignment.GroupMember.CreatedBy)
		if assignment.GroupMember.CreatedBy == "" {
			assignment.GroupMember.CreatedBy = m.CreatedBy
		}
		switch {
		case assignment.GroupNumber == "":
			return nil, invalidMemberRegistration("group_assignment.group_number is required")
		case assignment.GroupMember.JoinDate.IsZero():
			return nil, invalidMemberRegistration("group_assignment.join_date is required")
		case assignment.GroupMember.ExitDate != nil && assignment.GroupMember.ExitDate.Before(assignment.GroupMember.JoinDate):
			return nil, invalidMemberRegistration("group_assignment.exit_date cannot precede join_date")
		}
	}
	if enrollment := registration.PolicyEnrollment; enrollment != nil {
		enrollment.Status = strings.TrimSpace(enrollment.Status)
		enrollment.CreatedBy = strings.TrimSpace(enrollment.CreatedBy)
		switch {
		case enrollment.PolicyID <= 0:
			return nil, invalidMemberRegistration("policy_enrollment.policy_id is required")
		case enrollment.EffectiveDate.IsZero():
			return nil, invalidMemberRegistration("policy_enrollment.effective_date is required")
		case enrollment.ExpiryDate != nil && enrollment.ExpiryDate.Before(enrollment.EffectiveDate):
			return nil, invalidMemberRegistration("policy_enrollment.expiry_date cannot precede effective_date")
		case enrollment.Status == "":
			return nil, invalidMemberRegistration("policy_enrollment.status is required")
		case enrollment.CreatedBy == "":
			enrollment.CreatedBy = m.CreatedBy
		}
		if !enrollment.IsPrincipal && (enrollment.RelationshipType == nil || enrollment.PrincipalPolicyMemberID == nil) {
			return nil, invalidMemberRegistration("policy_enrollment principal and relationship type are required for a dependant")
		}
	}

	member, err := s.members.Register(ctx, registration)
	if err != nil {
		return nil, fmt.Errorf("register member: %w", err)
	}
	return member, nil
}

func invalidMemberRegistration(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidMemberRegistration, message)
}

func trimOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

var (
	localUgandaPhone  = regexp.MustCompile(`^0[2-7][0-9]{8}$`)
	unprefixedUgPhone = regexp.MustCompile(`^256[2-7][0-9]{8}$`)
)

// normalizeOptionalPhone strips separators and converts Ugandan numbers to
// E.164: a leading 0 or a bare 256 country code becomes +256.
func normalizeOptionalPhone(value *string) *string {
	if value == nil {
		return nil
	}
	normalized := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(strings.TrimSpace(*value))
	switch {
	case localUgandaPhone.MatchString(normalized):
		normalized = "+256" + normalized[1:]
	case unprefixedUgPhone.MatchString(normalized):
		normalized = "+" + normalized
	}
	return &normalized
}

func normalizeOptionalNationalID(value *string) *string {
	if value == nil {
		return nil
	}
	nationalID := strings.ToUpper(strings.TrimSpace(*value))
	return &nationalID
}

// normalizeMemberEmail lowercases an optional email and rejects malformed ones.
func normalizeMemberEmail(member *model.Member) error {
	if member.Email == nil || strings.TrimSpace(*member.Email) == "" {
		return nil
	}
	email := strings.ToLower(strings.TrimSpace(*member.Email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return fieldError(ErrInvalidMemberRegistration, "email", "email is invalid")
	}
	member.Email = &email
	return nil
}
