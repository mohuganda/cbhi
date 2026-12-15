package handler

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

type LocationLister interface {
	List(context.Context) ([]model.Location, error)
}

type UserCreator interface {
	Create(context.Context, *model.User, string, model.UserRole) (*model.User, error)
}

type UserLister interface {
	List(context.Context, int64, model.ListQuery) ([]model.User, int64, error)
}

type UserUpdater interface {
	Update(context.Context, *model.User) (*model.User, error)
}

type RoleLister interface {
	List(context.Context) ([]model.Role, error)
	ListActiveByUser(context.Context) (map[int64][]string, error)
	AssignPrimary(context.Context, pgtype.UUID, string, string) error
}

// RoleManager edits roles and the privileges they grant.
type RoleManager interface {
	ListPrivileges(context.Context) ([]model.Privilege, error)
	RolePrivileges(context.Context, int64) ([]string, error)
	CreateRole(context.Context, model.Role, []string, int64, string) (*model.Role, error)
	UpdateRole(context.Context, model.Role, string) (*model.Role, error)
	DeleteRole(context.Context, int64, string) error
	ReplaceRolePrivileges(context.Context, int64, []string, int64, string) error
}

type MemberRegistrar interface {
	Register(context.Context, *model.MemberRegistration) (*model.Member, error)
	List(context.Context) ([]model.Member, error)
	Search(context.Context, service.MemberSearchFilters) ([]model.Member, int64, error)
	GetByID(context.Context, int64) (*model.Member, error)
}

type MemberUpdater interface {
	Update(context.Context, *model.Member) (*model.Member, error)
}

type MemberDependantLister interface {
	ListDependants(context.Context, int64) ([]model.Member, error)
}

type GroupTypeManager interface {
	Create(context.Context, *model.GroupType) (*model.GroupType, error)
	Search(context.Context, model.GroupTypeSearchFilters) ([]model.GroupType, error)
}

type GroupRegistrar interface {
	Register(context.Context, *model.GroupRegistration) (*model.Group, error)
}

type GroupLister interface {
	List(context.Context, int64, model.ListQuery) ([]model.Group, int64, error)
}

type GroupUpdater interface {
	Update(context.Context, int64, *model.Group, string) (*model.Group, error)
}

type OrganisationLister interface {
	List(context.Context) ([]model.Organisation, error)
	ListPage(context.Context, model.ListQuery, string) ([]model.Organisation, int64, error)
	Create(context.Context, *model.Organisation) (*model.Organisation, error)
	ListTypes(context.Context) ([]model.OrganisationType, error)
}

type SchemeManager interface {
	Update(context.Context, int64, *model.Scheme) (*model.Scheme, error)
	ListOrganisationUnits(context.Context, int64) ([]repository.OrganisationUnit, error)
	CanAccessOrganisation(context.Context, int64, int64) (bool, error)
	List(context.Context, int64) ([]model.Scheme, error)
	ListPage(context.Context, int64, model.ListQuery) ([]model.Scheme, int64, error)
	Create(context.Context, *model.Scheme) (*model.Scheme, error)
}

type PolicyManager interface {
	Update(context.Context, *model.Policy) (*model.Policy, error)
	ListEnrollmentPolicies(context.Context, int64) ([]model.Policy, error)
	CanEnrollPolicy(context.Context, int64, int64) (bool, error)
	List(context.Context, int64, model.ListQuery, int64) ([]model.Policy, int64, error)
	FindByID(context.Context, int64) (*model.Policy, error)
	FindVisibleByID(context.Context, int64, int64) (*model.Policy, error)
	Create(context.Context, *model.Policy) (*model.Policy, error)
}

type PolicyMemberManager interface {
	Enroll(context.Context, *model.PolicyMember) (*model.PolicyMember, error)
	Update(context.Context, *model.PolicyMember, string) (*model.PolicyMember, error)
	ListByMember(context.Context, int64) ([]model.PolicyMember, error)
	ListRelationshipTypes(context.Context) ([]model.RelationshipType, error)
	ListPrincipals(context.Context, int64) ([]model.PrincipalPolicyMember, error)
}

type EligibilityDeterminer interface {
	Determine(context.Context, string, time.Time) (*model.MemberEligibility, error)
}

type EncounterStarter interface {
	Start(context.Context, *model.StartEncounter) (*model.ServiceEncounter, error)
}

type EncounterUtilizationManager interface {
	CurrentByMember(context.Context, string) (*model.EncounterDetails, error)
	ListByMember(context.Context, string) ([]model.EncounterDetails, error)
	ListUtilization(context.Context, int64) ([]model.ServiceUtilization, error)
	RecordUtilization(context.Context, *model.RecordUtilization) (*model.ServiceUtilization, error)
	SetStatus(context.Context, int64, string, string) (*model.EncounterDetails, error)
	Invoice(context.Context, int64) (*model.EncounterInvoice, error)
}

type GroupMemberAssigner interface {
	Assign(context.Context, *model.GroupMemberAssignment) (*model.GroupMember, error)
}

type Authenticator interface {
	Login(context.Context, model.LoginRequest) (*model.LoginResult, error)
}

// AccountChecker re-validates an authenticated user on every request.
type AccountChecker interface {
	SessionStatus(ctx context.Context, userID int64, sessionID string) (string, error)
	ListActiveRoleCodes(context.Context, int64) ([]string, error)
}

// SessionRevoker ends another user's sessions.
type SessionRevoker interface {
	RevokeUserSessions(ctx context.Context, userUUID pgtype.UUID, revokedBy int64, reason string) (int64, error)
}

type Handler struct {
	accounts             AccountChecker
	sessions             SessionRevoker
	auditLog             AuditLogReader
	administrativeCosts  AdministrativeCostManager
	softDeleter          SoftDeleter
	insuranceCards       InsuranceCardReader
	providerServices     ProviderServiceManager
	db                   *pgxpool.Pool
	locations            LocationLister
	users                UserCreator
	userLister           UserLister
	userUpdater          UserUpdater
	roles                RoleLister
	roleManager          RoleManager
	members              MemberRegistrar
	memberUpdater        MemberUpdater
	dependants           MemberDependantLister
	groupTypes           GroupTypeManager
	groups               GroupRegistrar
	groupLister          GroupLister
	groupUpdater         GroupUpdater
	organisationAccess   OrganisationAccess
	organisations        OrganisationLister
	schemes              SchemeManager
	policies             PolicyManager
	policyMembers        PolicyMemberManager
	eligibility          EligibilityDeterminer
	encounters           EncounterStarter
	encounterUtilization EncounterUtilizationManager
	groupMembers         GroupMemberAssigner
	auth                 Authenticator
}

// NewWithLocationLister constructs a handler with an injected location data
// source. It is useful for callers that need to decorate or substitute the
// repository, including isolated HTTP tests.
func NewWithLocationLister(locations LocationLister) *Handler {
	return &Handler{locations: locations}
}

func NewWithRoleManager(roles RoleManager) *Handler { return &Handler{roleManager: roles} }

func NewWithUserCreator(users UserCreator) *Handler {
	return &Handler{users: users}
}

func NewWithMemberRegistrar(members MemberRegistrar) *Handler {
	return &Handler{members: members}
}

func NewWithEligibilityDeterminer(eligibility EligibilityDeterminer) *Handler {
	return &Handler{eligibility: eligibility}
}

func NewWithEncounterStarter(encounters EncounterStarter) *Handler {
	return &Handler{encounters: encounters}
}

func NewWithGroupTypeManager(groupTypes GroupTypeManager) *Handler {
	return &Handler{groupTypes: groupTypes}
}

func NewWithGroupRegistrar(groups GroupRegistrar) *Handler {
	return &Handler{groups: groups}
}

func NewWithGroupMemberAssigner(groupMembers GroupMemberAssigner) *Handler {
	return &Handler{groupMembers: groupMembers}
}

func New(db *pgxpool.Pool, tokens *service.TokenManager) *Handler {
	userService := service.NewUserService(repository.NewUserRepository(db))
	groupService := service.NewGroupService(repository.NewGroupRepository(db))
	memberRepository := repository.NewMemberRepository(db)
	memberService := service.NewMemberService(memberRepository)
	// Without a pool, RequireCurrentUser reports the store as unavailable.
	var accounts AccountChecker
	if db != nil {
		accounts = repository.NewAuthRepository(db)
	}
	return &Handler{
		accounts:             accounts,
		sessions:             repository.NewAuthRepository(db),
		auditLog:             repository.NewAuditLogRepository(db),
		db:                   db,
		administrativeCosts:  repository.NewAdministrativeCostRepository(db),
		softDeleter:          repository.NewSoftDeleteRepository(db),
		insuranceCards:       memberRepository,
		providerServices:     repository.NewProviderServiceRepository(db),
		locations:            repository.NewLocationRepository(db),
		users:                userService,
		userLister:           userService,
		userUpdater:          userService,
		roles:                repository.NewRoleRepository(db),
		roleManager:          repository.NewRoleRepository(db),
		members:              memberService,
		memberUpdater:        memberService,
		dependants:           memberRepository,
		groupTypes:           service.NewGroupTypeService(repository.NewGroupTypeRepository(db)),
		groups:               groupService,
		groupLister:          groupService,
		groupUpdater:         groupService,
		organisationAccess:   repository.NewOrganisationRepository(db),
		organisations:        repository.NewOrganisationRepository(db),
		schemes:              repository.NewSchemeRepository(db),
		policies:             repository.NewPolicyRepository(db),
		policyMembers:        repository.NewPolicyMemberRepository(db),
		eligibility:          repository.NewEligibilityRepository(db),
		encounters:           repository.NewEncounterRepository(db),
		encounterUtilization: repository.NewEncounterRepository(db),
		groupMembers:         service.NewGroupMemberService(repository.NewGroupMemberRepository(db)),
		auth:                 service.NewAuthService(repository.NewAuthRepository(db), tokens),
	}
}

type OrganisationAccess interface {
	AccessibleUnits(context.Context, int64) ([]repository.OrganisationUnit, error)
	CanAccessUnit(context.Context, int64, int64) (bool, error)
}

func NewWithUserCreatorAndOrganisationAccess(users UserCreator, access OrganisationAccess) *Handler {
	return &Handler{users: users, organisationAccess: access}
}

func NewWithAccountChecker(accounts AccountChecker) *Handler {
	return &Handler{accounts: accounts}
}

func NewWithSessionRevoker(sessions SessionRevoker) *Handler {
	return &Handler{sessions: sessions}
}

func NewWithSchemeManager(schemes SchemeManager) *Handler {
	return &Handler{schemes: schemes}
}

func NewWithPolicyManager(policies PolicyManager) *Handler {
	return &Handler{policies: policies}
}

// NewWithMemberRegistrarAndPolicies is for tests of registration with a package.
func NewWithMemberRegistrarAndPolicies(members MemberRegistrar, policies PolicyManager) *Handler {
	return &Handler{members: members, policies: policies}
}

// NewWithPolicyMemberEnrollment is for enrolment tests.
func NewWithPolicyMemberEnrollment(policies PolicyManager, policyMembers PolicyMemberManager) *Handler {
	return &Handler{policies: policies, policyMembers: policyMembers}
}
