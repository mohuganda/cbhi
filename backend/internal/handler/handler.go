package handler

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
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
	List(context.Context) ([]model.User, error)
}

type UserUpdater interface {
	Update(context.Context, *model.User) (*model.User, error)
}

// UserScope limits user management to users inside the administrator's organisation units.
type UserScope interface {
	CanAccessUser(context.Context, int64, pgtype.UUID) (bool, error)
	AccessibleUserIDs(context.Context, int64) (map[int64]bool, error)
}

// RoleGrantChecker stops users granting roles with privileges they don't hold at that unit,
// and changing users who hold privileges they don't.
type RoleGrantChecker interface {
	CanGrantRole(context.Context, int64, string, int64) (bool, error)
	CanManageUser(context.Context, int64, pgtype.UUID) (bool, error)
}

// RoleManager creates and edits roles and the privileges they grant (Task 47).
type RoleManager interface {
	ListPrivileges(context.Context) ([]model.Privilege, error)
	RolePrivileges(context.Context, int64) ([]string, error)
	CreateRole(context.Context, model.Role, string) (*model.Role, error)
	UpdateRole(context.Context, model.Role, string) (*model.Role, error)
	ReplaceRolePrivileges(context.Context, int64, []string, int64, string) error
	SetRoleStatus(ctx context.Context, roleID int64, status, updatedBy string) (*model.Role, error)
	HoldsNationally(context.Context, int64, string) (bool, error)
}

type RoleLister interface {
	List(context.Context) ([]model.Role, error)
	ListActiveByUser(context.Context) (map[int64][]model.RoleAssignment, error)
	PrimaryUnit(context.Context, pgtype.UUID) (*int64, error)
	AssignPrimary(context.Context, pgtype.UUID, model.RoleAssignment, string) error
	ReplaceActive(context.Context, pgtype.UUID, []model.RoleAssignment, string) error
}

type MemberRegistrar interface {
	Register(context.Context, *model.MemberRegistration) (*model.Member, error)
	List(context.Context) ([]model.Member, error)
	Search(context.Context, service.MemberSearchFilters) ([]model.Member, error)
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
	List(context.Context, int64) ([]model.Group, error)
}

type GroupUpdater interface {
	Update(context.Context, int64, *model.Group, string) (*model.Group, error)
}

// GroupAccessChecker checks a group, by number, against the user's hierarchy.
type GroupAccessChecker interface {
	CanAccessGroup(context.Context, int64, string) (bool, error)
}

type OrganisationLister interface {
	ListPage(context.Context, int64, int, int) ([]model.Organisation, int64, error)
	Create(context.Context, *model.Organisation) (*model.Organisation, error)
	ListTypes(context.Context) ([]model.OrganisationType, error)
	SetUnit(context.Context, int64, int64, int64, string) error
}

type SchemeManager interface {
	Update(context.Context, int64, *model.Scheme) (*model.Scheme, error)
	ListOrganisationUnits(context.Context, int64) ([]repository.OrganisationUnit, error)
	CanAccessOrganisation(context.Context, int64, int64) (bool, error)
	List(context.Context, int64) ([]model.Scheme, error)
	ListPage(context.Context, int64, int, int) ([]model.Scheme, int64, error)
	Create(context.Context, *model.Scheme) (*model.Scheme, error)
}

type PolicyManager interface {
	Update(context.Context, *model.Policy) (*model.Policy, error)
	ListEnrollmentPolicies(context.Context, int64) ([]model.Policy, error)
	CanEnrollPolicy(context.Context, int64, int64) (bool, error)
	List(ctx context.Context, userID int64) ([]model.Policy, error)
	FindByID(context.Context, int64) (*model.Policy, error)
	FindVisibleByID(ctx context.Context, userID, id int64) (*model.Policy, error)
	Create(context.Context, *model.Policy) (*model.Policy, error)
}

type PolicyMemberManager interface {
	Enroll(context.Context, *model.PolicyMember) (*model.PolicyMember, error)
	Update(context.Context, *model.PolicyMember, string) (*model.PolicyMember, error)
	ListByMember(context.Context, int64) ([]model.PolicyMember, error)
	ListRelationshipTypes(context.Context) ([]model.RelationshipType, error)
	ListPrincipals(context.Context, int64) ([]model.PrincipalPolicyMember, error)
}

// PolicyMemberLocator finds the member and current package of an enrolment.
type PolicyMemberLocator interface {
	Locate(context.Context, int64) (int64, int64, error)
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
	Login(context.Context, string, string) (*model.LoginResult, error)
}

// AccountChecker re-validates an authenticated user on every request.
type AccountChecker interface {
	IsActiveAccount(context.Context, int64) (bool, error)
	ListActiveRoleCodes(context.Context, int64) ([]string, error)
}

type Handler struct {
	accounts             AccountChecker
	policyMemberLocator  PolicyMemberLocator
	memberAccess         middleware.MemberAccessChecker
	groupAccess          GroupAccessChecker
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
	grants               RoleGrantChecker
	userScope            UserScope
	roleManager          RoleManager
	auditLog             AuditLogReader
	members              MemberRegistrar
	memberUpdater        MemberUpdater
	dependants           MemberDependantLister
	groupTypes           GroupTypeManager
	privileges           PrivilegeLister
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

func NewWithUserCreator(users UserCreator) *Handler {
	return &Handler{users: users}
}

func NewWithMemberRegistrar(members MemberRegistrar) *Handler {
	return &Handler{members: members}
}

func NewWithEligibilityDeterminer(eligibility EligibilityDeterminer) *Handler {
	return &Handler{eligibility: eligibility}
}

func NewWithEncounterStarterAndMemberAccess(encounters EncounterStarter, access middleware.MemberAccessChecker, policies PolicyManager) *Handler {
	return &Handler{encounters: encounters, memberAccess: access, policies: policies}
}

func NewWithEncounterUtilizationManager(encounters EncounterUtilizationManager) *Handler {
	return &Handler{encounterUtilization: encounters}
}

func NewWithEncounterStarter(encounters EncounterStarter) *Handler {
	return &Handler{encounters: encounters}
}

func NewWithGroupTypeManager(groupTypes GroupTypeManager) *Handler {
	return &Handler{groupTypes: groupTypes}
}

func NewWithMemberRegistrarAndGroupAccess(members MemberRegistrar, groupAccess GroupAccessChecker) *Handler {
	return &Handler{members: members, groupAccess: groupAccess}
}

func NewWithGroupListerAndUpdater(lister GroupLister, updater GroupUpdater) *Handler {
	return &Handler{groupLister: lister, groupUpdater: updater}
}

func NewWithMemberUpdaterAndGroupAccess(updater MemberUpdater, groupAccess GroupAccessChecker) *Handler {
	return &Handler{memberUpdater: updater, groupAccess: groupAccess}
}

func NewWithGroupAccess(groupAccess GroupAccessChecker) *Handler {
	return &Handler{groupAccess: groupAccess}
}

func NewWithGroupRegistrar(groups GroupRegistrar) *Handler {
	return &Handler{groups: groups}
}

// NewWithGroupMemberAssignerAndAccess checks both the member's scope and the group's owning unit.
func NewWithGroupMemberAssignerAndAccess(groupMembers GroupMemberAssigner, members middleware.MemberAccessChecker, groups GroupAccessChecker) *Handler {
	return &Handler{groupMembers: groupMembers, memberAccess: members, groupAccess: groups}
}

func NewWithGroupRegistrarAndMemberAccess(groups GroupRegistrar, access middleware.MemberAccessChecker) *Handler {
	return &Handler{groups: groups, memberAccess: access}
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
		policyMemberLocator:  repository.NewPolicyMemberRepository(db),
		memberAccess:         memberRepository,
		groupAccess:          repository.NewGroupRepository(db),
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
		grants:               repository.NewRoleRepository(db),
		userScope:            repository.NewOrganisationRepository(db),
		roleManager:          repository.NewRoleRepository(db),
		auditLog:             repository.NewAuditLogRepository(db),
		members:              memberService,
		memberUpdater:        memberService,
		dependants:           memberRepository,
		groupTypes:           service.NewGroupTypeService(repository.NewGroupTypeRepository(db)),
		privileges:           repository.NewAuthRepository(db),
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

func NewWithRoleManagement(roles RoleLister, access OrganisationAccess, grants RoleGrantChecker) *Handler {
	return &Handler{roles: roles, organisationAccess: access, grants: grants, userScope: anyUser{}}
}

func NewWithRoleManager(roles RoleManager) *Handler { return &Handler{roleManager: roles} }

func NewWithOrganisations(organisations OrganisationLister, access OrganisationAccess) *Handler {
	return &Handler{organisations: organisations, organisationAccess: access}
}

func NewWithUserManagement(users UserLister, roles RoleLister, updater UserUpdater, scope UserScope, access OrganisationAccess, grants RoleGrantChecker) *Handler {
	return &Handler{userLister: users, roles: roles, userUpdater: updater, userScope: scope, organisationAccess: access, grants: grants}
}

type anyMember struct{}

func (anyMember) CanAccessMember(context.Context, int64, int64, string) (bool, error) {
	return true, nil
}

// anyEnrolment locates every enrolment as member 1 on package 1.
type anyEnrolment struct{}

func (anyEnrolment) Locate(context.Context, int64) (int64, int64, error) { return 1, 1, nil }

type anyUser struct{}

func (anyUser) CanAccessUser(context.Context, int64, pgtype.UUID) (bool, error)  { return true, nil }
func (anyUser) AccessibleUserIDs(context.Context, int64) (map[int64]bool, error) { return nil, nil }

// NewWithUserCreatorAndOrganisationAccess is for user creation tests that don't exercise role grants.
func NewWithUserCreatorAndOrganisationAccess(users UserCreator, access OrganisationAccess) *Handler {
	return &Handler{users: users, organisationAccess: access, grants: anyGrant{}}
}

type anyGrant struct{}

func (anyGrant) CanGrantRole(context.Context, int64, string, int64) (bool, error) { return true, nil }
func (anyGrant) CanManageUser(context.Context, int64, pgtype.UUID) (bool, error)  { return true, nil }

func NewWithAccountChecker(accounts AccountChecker) *Handler {
	return &Handler{accounts: accounts}
}

func NewWithSchemeManager(schemes SchemeManager) *Handler {
	return &Handler{schemes: schemes}
}

func NewWithPolicyEnrollment(policies PolicyManager, policyMembers PolicyMemberManager, access middleware.MemberAccessChecker) *Handler {
	return &Handler{policies: policies, policyMembers: policyMembers, memberAccess: access}
}

func NewWithPolicyMemberUpdate(policies PolicyManager, policyMembers PolicyMemberManager, locator PolicyMemberLocator, access middleware.MemberAccessChecker) *Handler {
	return &Handler{policies: policies, policyMembers: policyMembers, policyMemberLocator: locator, memberAccess: access}
}

func NewWithPolicyManager(policies PolicyManager) *Handler {
	return &Handler{policies: policies}
}

// PrivilegeLister loads a user's active privilege codes.
type PrivilegeLister interface {
	ListActivePrivilegeCodes(context.Context, int64) ([]string, error)
}

// NewWithPrivilegeLister is for /auth/me tests.
func NewWithPrivilegeLister(privileges PrivilegeLister) *Handler {
	return &Handler{privileges: privileges}
}

// NewWithPolicyMemberEnrollment is for enrolment tests that don't exercise member scope.
func NewWithPolicyMemberEnrollment(policies PolicyManager, policyMembers PolicyMemberManager) *Handler {
	return &Handler{policies: policies, policyMembers: policyMembers, memberAccess: anyMember{}, policyMemberLocator: anyEnrolment{}}
}
