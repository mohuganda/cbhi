package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type memberUpdaterStub struct {
	memberRepositoryStub
	updated *model.Member
}

func (s *memberUpdaterStub) Update(_ context.Context, member *model.Member) (*model.Member, error) {
	s.updated = member
	return member, nil
}

func validMemberUpdate() *model.Member {
	updatedBy := "admin"
	return &model.Member{ID: 1, FirstName: "Jane", LastName: "Doe", DateOfBirth: time.Now(), Status: "active", UpdatedBy: &updatedBy}
}

func TestMemberServiceUpdateUppercasesNationalID(t *testing.T) {
	t.Parallel()

	repository := &memberUpdaterStub{}
	member := validMemberUpdate()
	nin := "  cm9001234567ab "
	member.NationalIDNumber = &nin

	if _, err := service.NewMemberService(repository).Update(context.Background(), member); err != nil {
		t.Fatal(err)
	}
	if got := *repository.updated.NationalIDNumber; got != "CM9001234567AB" {
		t.Fatalf("expected normalized National ID, got %q", got)
	}
}

func TestMemberServiceUpdateInvalidEmailNamesField(t *testing.T) {
	t.Parallel()

	member := validMemberUpdate()
	email := "not-an-email"
	member.Email = &email

	_, err := service.NewMemberService(&memberUpdaterStub{}).Update(context.Background(), member)
	var fieldErr *service.FieldError
	if !errors.As(err, &fieldErr) || fieldErr.Field != "email" {
		t.Fatalf("expected email FieldError, got %v", err)
	}
	if !errors.Is(err, service.ErrInvalidMemberRegistration) {
		t.Fatalf("expected FieldError to unwrap to ErrInvalidMemberRegistration, got %v", err)
	}
}

func TestMemberServiceRegisterInvalidPhoneNamesField(t *testing.T) {
	t.Parallel()

	phone := "12345"
	_, err := service.NewMemberService(&memberRepositoryStub{}).Register(context.Background(), &model.MemberRegistration{
		Member: model.Member{
			FirstName: "Jane", LastName: "Doe", DateOfBirth: time.Now(), Status: "active", CreatedBy: "admin",
			PrimaryPhoneNumber: &phone,
		},
		Address: model.MemberAddress{AddressTypeCode: "HOME", Status: "active", EffectiveStartDate: time.Now()},
	})
	var fieldErr *service.FieldError
	if !errors.As(err, &fieldErr) || fieldErr.Field != "primary_phone_number" {
		t.Fatalf("expected primary_phone_number FieldError, got %v", err)
	}
}

func TestMemberServiceRegisterPrefixesUgandanPhoneNumbers(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]string{
		"0772123456":        "+256772123456",
		"0772 123-456":      "+256772123456",
		"256772123456":      "+256772123456",
		"256 414 123456":    "+256414123456",
		"+256772123456":     "+256772123456",
		"+256 (772) 123456": "+256772123456",
	} {
		primary, alternate := input, input
		member, err := service.NewMemberService(&memberRepositoryStub{}).Register(context.Background(), &model.MemberRegistration{
			Member: model.Member{
				Number: "MEM-010", FirstName: "Jane", LastName: "Doe", DateOfBirth: time.Now(), Status: "active", CreatedBy: "admin",
				PrimaryPhoneNumber: &primary, AlternatePhoneNumber: &alternate,
			},
			Address: model.MemberAddress{AddressTypeCode: "HOME", Status: "active", EffectiveStartDate: time.Now()},
		})
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		if *member.PrimaryPhoneNumber != want || *member.AlternatePhoneNumber != want {
			t.Fatalf("%q: got %q / %q, want %q", input, *member.PrimaryPhoneNumber, *member.AlternatePhoneNumber, want)
		}
	}
}

func TestMemberServiceUpdatePrefixesUgandanPhoneNumbers(t *testing.T) {
	t.Parallel()

	repository := &memberUpdaterStub{}
	member := validMemberUpdate()
	primary, alternate, legacy := "0772123456", "256392123456", "12345"
	member.PrimaryPhoneNumber, member.AlternatePhoneNumber = &primary, &alternate
	if _, err := service.NewMemberService(repository).Update(context.Background(), member); err != nil {
		t.Fatal(err)
	}
	if *repository.updated.PrimaryPhoneNumber != "+256772123456" || *repository.updated.AlternatePhoneNumber != "+256392123456" {
		t.Fatalf("unexpected phones %q / %q", *repository.updated.PrimaryPhoneNumber, *repository.updated.AlternatePhoneNumber)
	}

	// A legacy value that is not a Ugandan number is left as stored.
	member = validMemberUpdate()
	member.PrimaryPhoneNumber = &legacy
	if _, err := service.NewMemberService(repository).Update(context.Background(), member); err != nil {
		t.Fatal(err)
	}
	if *repository.updated.PrimaryPhoneNumber != "12345" {
		t.Fatalf("legacy phone changed to %q", *repository.updated.PrimaryPhoneNumber)
	}
}
