package server

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/handler"
	reportHandler "github.com/moh-uganda/cbhi/backend/internal/handler/reports"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/ratelimit"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

// Connection timeouts. WriteTimeout matches the nginx proxy_read_timeout (60s).
const (
	ReadHeaderTimeout = 5 * time.Second
	ReadTimeout       = 30 * time.Second
	WriteTimeout      = 60 * time.Second
	IdleTimeout       = 60 * time.Second
)

// MaxRequestBodyBytes caps every request body; requests are small JSON documents.
const MaxRequestBodyBytes = 1 << 20

func New(address string, db *pgxpool.Pool, tokens *service.TokenManager, nationalities []string, limits config.RateLimits) *http.Server {
	h := handler.New(db, tokens)
	reports := reportHandler.New(db)
	mux := http.NewServeMux()

	// Token bucket limiters. A disabled configuration has zero-valued rules,
	// which allow every request. The per-user limit runs after token
	// verification and before the account lookup, so throttled requests never
	// reach the database.
	limitIP := middleware.RateLimitByIP(ratelimit.New(limits.PerIP), limits.TrustedProxies, "/health")
	limitUser := middleware.RateLimitByUser(ratelimit.New(limits.PerUser))
	limitLogin := middleware.RateLimitLogin(ratelimit.New(limits.LoginPerIP), ratelimit.New(limits.LoginPerAccount), limits.TrustedProxies)

	verify := middleware.Authenticate(tokens)
	authenticate := func(next http.Handler) http.Handler { return verify(limitUser(next)) }
	// Idempotency runs after authentication because keys are scoped to the user.
	idempotent := middleware.Idempotency(repository.NewIdempotencyRepository(db), middleware.IdempotencyOptions{})
	protected := func(next http.Handler) http.Handler { return authenticate(h.RequireCurrentUser(idempotent(next))) }

	// Every route needs an entry in routeAccess; privileges are loaded per request so revocation applies at once.
	var privileges middleware.PrivilegeLoader
	if db != nil {
		privileges = repository.NewAuthRepository(db)
	}
	registered := make(map[string]bool, len(routeAccess))
	handle := func(pattern string, next http.Handler) {
		access, ok := routeAccess[pattern]
		if !ok {
			panic("server: no access decision for " + pattern)
		}
		registered[pattern] = true
		switch access[0] {
		case Public:
			mux.Handle(pattern, next)
		case Authenticated:
			mux.Handle(pattern, protected(next))
		default:
			mux.Handle(pattern, protected(middleware.RequirePrivilege(privileges, access...)(next)))
		}
	}

	memberAccess := repository.NewMemberRepository(db)
	handleMember := func(pattern string, byNumber bool, next http.HandlerFunc) {
		handle(pattern, middleware.RequireMemberAccess(memberAccess, byNumber)(next))
	}
	// Encounter routes by ID are scoped through the facility the encounter happened at.
	handleEncounter := func(pattern string, next http.HandlerFunc) {
		handle(pattern, middleware.RequireEncounterAccess(memberAccess)(next))
	}

	// Infrastructure health and authentication must remain public. Every other
	// application endpoint requires a valid bearer access token.
	handle("GET /health", http.HandlerFunc(h.Health))
	handle("POST /api/v1/auth/login", limitLogin(http.HandlerFunc(h.Login)))
	handle("GET /api/v1/status", http.HandlerFunc(h.Status))
	handle("GET /api/v1/dashboard", http.HandlerFunc(reports.Dashboard))
	handle("GET /api/v1/dashboard/membership", http.HandlerFunc(reports.MembershipReport))
	handle("GET /api/v1/dashboard/service-utilization", http.HandlerFunc(reports.ServiceUtilization))
	handle("GET /api/v1/dashboard/premium-payments", http.HandlerFunc(reports.PremiumPayments))
	handle("GET /api/v1/dashboard/co-payments", http.HandlerFunc(reports.CoPayments))
	handle("GET /api/v1/administrative-costs", http.HandlerFunc(h.ListAdministrativeCosts))
	handle("POST /api/v1/administrative-costs", http.HandlerFunc(h.SaveAdministrativeCost))
	handle("DELETE /api/v1/administrative-costs/{id}", http.HandlerFunc(h.DeleteAdministrativeCost))
	handle("GET /api/v1/locations", http.HandlerFunc(h.ListLocations))
	handle("GET /api/v1/nationalities", handler.Nationalities(nationalities))
	handle("POST /api/v1/users", http.HandlerFunc(h.CreateUser))
	handle("GET /api/v1/users", http.HandlerFunc(h.ListUsers))
	handle("PUT /api/v1/users/{uuid}", http.HandlerFunc(h.UpdateUser))
	handle("GET /api/v1/roles", http.HandlerFunc(h.ListRoles))
	handle("POST /api/v1/roles", http.HandlerFunc(h.CreateRole))
	handle("PUT /api/v1/roles/{id}", http.HandlerFunc(h.UpdateRole))
	handle("PUT /api/v1/roles/{id}/status", http.HandlerFunc(h.SetRoleStatus))
	handle("GET /api/v1/roles/{id}/privileges", http.HandlerFunc(h.GetRolePrivileges))
	handle("PUT /api/v1/roles/{id}/privileges", http.HandlerFunc(h.ReplaceRolePrivileges))
	handle("GET /api/v1/privileges", http.HandlerFunc(h.ListPrivileges))
	handle("GET /api/v1/audit-logs", http.HandlerFunc(h.ListAuditLogs))
	handle("PUT /api/v1/users/{uuid}/role", http.HandlerFunc(h.AssignUserRole))
	handle("PUT /api/v1/users/{uuid}/roles", http.HandlerFunc(h.ReplaceUserRoles))
	handle("POST /api/v1/members", http.HandlerFunc(h.RegisterMember))
	handle("GET /api/v1/members", http.HandlerFunc(h.ListMembers))
	handleMember("GET /api/v1/members/{id}", false, h.GetMember)
	handleMember("GET /api/v1/members/{id}/registration-details", false, h.GetMemberRegistrationDetails)
	handleMember("GET /api/v1/members/{id}/dependants", false, h.ListMemberDependants)
	handleMember("PUT /api/v1/members/{id}", false, h.UpdateMember)
	handle("POST /api/v1/group-types", http.HandlerFunc(h.CreateGroupType))
	handle("GET /api/v1/group-types", http.HandlerFunc(h.ListGroupTypes))
	handle("POST /api/v1/groups", http.HandlerFunc(h.RegisterGroup))
	handle("GET /api/v1/groups", http.HandlerFunc(h.ListGroups))
	handle("PUT /api/v1/groups/{id}", http.HandlerFunc(h.UpdateGroup))
	handle("GET /api/v1/organisation-units", http.HandlerFunc(h.ListAccessibleOrganisationUnits))
	handle("GET /api/v1/organisations", http.HandlerFunc(h.ListOrganisations))
	handle("POST /api/v1/organisations", http.HandlerFunc(h.CreateOrganisation))
	handle("PUT /api/v1/organisations/{id}/organisation-unit", http.HandlerFunc(h.SetOrganisationUnit))
	handle("GET /api/v1/organisation-types", http.HandlerFunc(h.ListOrganisationTypes))
	handle("GET /api/v1/schemes", http.HandlerFunc(h.ListSchemes))
	handle("GET /api/v1/schemes/organisation-units", http.HandlerFunc(h.ListSchemeOrganisationUnits))
	handle("POST /api/v1/schemes", http.HandlerFunc(h.CreateScheme))
	handle("PUT /api/v1/schemes/{id}", http.HandlerFunc(h.UpdateScheme))
	handle("GET /api/v1/services", http.HandlerFunc(h.ListServices))
	handle("GET /api/v1/schemes/{id}/services", http.HandlerFunc(h.ListSchemeServices))
	handle("GET /api/v1/schemes/organisation-units/{id}/services", http.HandlerFunc(h.ListOrganisationServices))
	handle("GET /api/v1/providers", http.HandlerFunc(h.ListUserProviders))
	handle("GET /api/v1/provider-services", http.HandlerFunc(h.ListProviderServices))
	handle("POST /api/v1/provider-services", http.HandlerFunc(h.CreateProviderService))
	handle("GET /api/v1/policies", http.HandlerFunc(h.ListPolicies))
	handle("GET /api/v1/enrollment-packages", http.HandlerFunc(h.ListEnrollmentPolicies))
	handle("GET /api/v1/enrollment-packages/{id}/premium", http.HandlerFunc(h.GetEnrollmentPremium))
	handle("GET /api/v1/policies/{id}", http.HandlerFunc(h.GetPolicy))
	handle("POST /api/v1/policies", http.HandlerFunc(h.CreatePolicy))
	handle("PUT /api/v1/policies/{id}", http.HandlerFunc(h.UpdatePolicy))
	handle("POST /api/v1/policy-members", http.HandlerFunc(h.EnrollPolicyMember))
	handle("PUT /api/v1/policy-members/{id}", http.HandlerFunc(h.UpdatePolicyMember))
	handleMember("GET /api/v1/members/{id}/policy-enrollments", false, h.ListMemberPolicyEnrollments)
	handleMember("GET /api/v1/eligibility/members/{member_number}", true, h.DetermineMemberEligibility)
	handle("POST /api/v1/encounters", http.HandlerFunc(h.StartEncounter))
	handleMember("GET /api/v1/encounters/members/{member_number}/current", true, h.GetCurrentMemberEncounter)
	handleMember("GET /api/v1/encounters/members/{member_number}/history", true, h.ListMemberEncounters)
	handleEncounter("GET /api/v1/encounters/{id}/utilization", h.ListServiceUtilization)
	handleEncounter("GET /api/v1/encounters/{id}/services", h.ListEncounterServices)
	handleEncounter("POST /api/v1/encounters/{id}/utilization", h.RecordServiceUtilization)
	handleEncounter("PATCH /api/v1/encounters/{id}/status", h.UpdateEncounterStatus)
	handleEncounter("GET /api/v1/encounters/{id}/invoice", h.DownloadEncounterInvoice)
	handleMember("GET /api/v1/members/{id}/insurance-card", false, h.DownloadInsuranceCard)
	handle("GET /api/v1/relationship-types", http.HandlerFunc(h.ListRelationshipTypes))
	handle("GET /api/v1/policies/{id}/principal-members", http.HandlerFunc(h.ListPolicyPrincipals))
	handle("POST /api/v1/group-members", http.HandlerFunc(h.AssignGroupMember))
	handle("GET /api/v1/auth/me", http.HandlerFunc(h.CurrentUser))
	handle("POST /api/v1/auth/password", http.HandlerFunc(h.ChangePassword))
	handle("POST /api/v1/auth/refresh", http.HandlerFunc(h.RefreshToken))

	handle("DELETE /api/v1/users/{uuid}", h.DeleteResource("users"))
	handle("DELETE /api/v1/members/{id}", h.DeleteResource("members"))
	handle("DELETE /api/v1/groups/{id}", h.DeleteResource("groups"))
	handle("DELETE /api/v1/group-types/{id}", h.DeleteResource("group-types"))
	handle("DELETE /api/v1/group-members/{id}", h.DeleteResource("group-members"))
	handle("DELETE /api/v1/organisations/{id}", h.DeleteResource("organisations"))
	handle("DELETE /api/v1/organisation-types/{id}", h.DeleteResource("organisation-types"))
	handle("DELETE /api/v1/organisation-units/{id}", h.DeleteResource("organisation-units"))
	handle("DELETE /api/v1/locations/{id}", h.DeleteResource("locations"))
	handle("DELETE /api/v1/schemes/{id}", h.DeleteResource("schemes"))
	handle("DELETE /api/v1/policies/{id}", h.DeleteResource("policies"))
	handle("DELETE /api/v1/policy-members/{id}", h.DeleteResource("policy-members"))
	handle("DELETE /api/v1/policy-services/{id}", h.DeleteResource("policy-services"))
	handle("DELETE /api/v1/policy-premiums/{id}", h.DeleteResource("policy-premiums"))
	handle("DELETE /api/v1/providers/{id}", h.DeleteResource("providers"))
	handle("DELETE /api/v1/provider-services/{id}", h.DeleteResource("provider-services"))
	handle("DELETE /api/v1/services/{id}", h.DeleteResource("services"))
	handle("DELETE /api/v1/encounters/{id}", h.DeleteResource("encounters"))
	handle("DELETE /api/v1/service-utilizations/{id}", h.DeleteResource("service-utilizations"))
	handle("DELETE /api/v1/roles/{id}", h.DeleteResource("roles"))
	handle("DELETE /api/v1/relationship-types/{id}", h.DeleteResource("relationship-types"))

	for pattern := range routeAccess {
		if !registered[pattern] {
			panic("server: access decision for unregistered route " + pattern)
		}
	}

	return &http.Server{
		Addr:              address,
		Handler:           middleware.Recovery(middleware.Logging(limitIP(middleware.LimitRequestBody(MaxRequestBodyBytes)(mux)))),
		ReadHeaderTimeout: ReadHeaderTimeout,
		ReadTimeout:       ReadTimeout,
		WriteTimeout:      WriteTimeout,
		IdleTimeout:       IdleTimeout,
	}
}

// Public and Authenticated mark routes that need no privilege; any other entry lists privileges, one of which is enough.
const (
	Public        = "PUBLIC"
	Authenticated = "AUTHENTICATED"
)

// routeAccess follows docs/RBAC-PRIVILEGES.md.
var routeAccess = map[string][]string{
	"GET /health":                    {Public},
	"POST /api/v1/auth/login":        {Public},
	"GET /api/v1/auth/me":            {Authenticated},
	"POST /api/v1/auth/password":     {Authenticated},
	"POST /api/v1/auth/refresh":      {Authenticated},
	"GET /api/v1/status":             {Authenticated},
	"GET /api/v1/group-types":        {Authenticated},
	"GET /api/v1/locations":          {Authenticated},
	"GET /api/v1/nationalities":      {Authenticated},
	"GET /api/v1/organisation-types": {Authenticated},
	"GET /api/v1/organisation-units": {Authenticated},
	"GET /api/v1/organisations":      {Authenticated},
	"GET /api/v1/relationship-types": {Authenticated},

	"GET /api/v1/dashboard":                     {"DASHBOARD_VIEW"},
	"GET /api/v1/dashboard/membership":          {"REPORT_VIEW"},
	"GET /api/v1/dashboard/service-utilization": {"REPORT_VIEW", "CLAIM_REPORT_VIEW", "FACILITY_REPORT_VIEW"},
	"GET /api/v1/dashboard/premium-payments":    {"FINANCIAL_REPORT_VIEW"},
	"GET /api/v1/dashboard/co-payments":         {"FINANCIAL_REPORT_VIEW"},
	"GET /api/v1/administrative-costs":          {"FINANCIAL_REPORT_VIEW", "ADMIN_COST_MANAGE"},
	"POST /api/v1/administrative-costs":         {"ADMIN_COST_MANAGE"},
	"DELETE /api/v1/administrative-costs/{id}":  {"ADMIN_COST_MANAGE"},

	"GET /api/v1/members":                             {"MEMBER_SEARCH"},
	"POST /api/v1/members":                            {"MEMBER_CREATE"},
	"GET /api/v1/members/{id}":                        {"MEMBER_VIEW"},
	"PUT /api/v1/members/{id}":                        {"MEMBER_UPDATE"},
	"DELETE /api/v1/members/{id}":                     {"MEMBER_DEACTIVATE"},
	"GET /api/v1/members/{id}/registration-details":   {"MEMBER_VIEW"},
	"GET /api/v1/members/{id}/dependants":             {"MEMBER_VIEW"},
	"GET /api/v1/members/{id}/policy-enrollments":     {"MEMBER_VIEW"},
	"GET /api/v1/members/{id}/insurance-card":         {"MEMBER_VIEW"},
	"GET /api/v1/eligibility/members/{member_number}": {"ELIGIBILITY_CHECK"},

	"GET /api/v1/groups":                {"GROUP_VIEW"},
	"POST /api/v1/groups":               {"GROUP_CREATE"},
	"PUT /api/v1/groups/{id}":           {"GROUP_UPDATE"},
	"DELETE /api/v1/groups/{id}":        {"GROUP_DELETE"},
	"POST /api/v1/group-types":          {"GROUP_TYPE_MANAGE"},
	"DELETE /api/v1/group-types/{id}":   {"GROUP_TYPE_MANAGE"},
	"POST /api/v1/group-members":        {"GROUP_MEMBER_ADD"},
	"DELETE /api/v1/group-members/{id}": {"GROUP_MEMBER_REMOVE"},

	"GET /api/v1/enrollment-packages":              {"POLICY_MEMBER_ADD"},
	"GET /api/v1/enrollment-packages/{id}/premium": {"POLICY_MEMBER_ADD"},
	"GET /api/v1/policies/{id}/principal-members":  {"POLICY_MEMBER_ADD", "POLICY_VIEW"},
	"POST /api/v1/policy-members":                  {"POLICY_MEMBER_ADD"},
	"PUT /api/v1/policy-members/{id}":              {"POLICY_UPDATE"},
	"DELETE /api/v1/policy-members/{id}":           {"POLICY_MEMBER_REMOVE"},

	"POST /api/v1/encounters":                                {"CLAIM_CREATE"},
	"GET /api/v1/encounters/members/{member_number}/current": {"CLAIM_VIEW", "ELIGIBILITY_CHECK"},
	"GET /api/v1/encounters/members/{member_number}/history": {"CLAIM_VIEW"},
	"GET /api/v1/encounters/{id}/utilization":                {"CLAIM_VIEW"},
	"POST /api/v1/encounters/{id}/utilization":               {"CLAIM_ITEM_CREATE"},
	"GET /api/v1/encounters/{id}/services":                   {"CLAIM_VIEW"},
	"PATCH /api/v1/encounters/{id}/status":                   {"CLAIM_SUBMIT", "CLAIM_STATUS_UPDATE"},
	"GET /api/v1/encounters/{id}/invoice":                    {"CLAIM_VIEW", "INVOICE_VIEW"},
	"DELETE /api/v1/encounters/{id}":                         {"CLAIM_DELETE"},
	"DELETE /api/v1/service-utilizations/{id}":               {"CLAIM_ITEM_UPDATE"},

	"GET /api/v1/policies":                {"PRODUCT_VIEW"},
	"GET /api/v1/policies/{id}":           {"PRODUCT_VIEW"},
	"POST /api/v1/policies":               {"PRODUCT_CREATE"},
	"PUT /api/v1/policies/{id}":           {"PRODUCT_UPDATE"},
	"DELETE /api/v1/policies/{id}":        {"PRODUCT_DEACTIVATE"},
	"DELETE /api/v1/policy-premiums/{id}": {"PRODUCT_UPDATE"},
	"DELETE /api/v1/policy-services/{id}": {"PRODUCT_SERVICE_MANAGE"},

	"GET /api/v1/schemes":                                  {"SCHEME_VIEW"},
	"GET /api/v1/schemes/organisation-units":               {"SCHEME_CREATE", "SCHEME_UPDATE"},
	"POST /api/v1/schemes":                                 {"SCHEME_CREATE"},
	"PUT /api/v1/schemes/{id}":                             {"SCHEME_UPDATE"},
	"DELETE /api/v1/schemes/{id}":                          {"SCHEME_DEACTIVATE"},
	"GET /api/v1/schemes/{id}/services":                    {"PRODUCT_SERVICE_MANAGE", "SERVICE_VIEW"},
	"GET /api/v1/schemes/organisation-units/{id}/services": {"PRODUCT_SERVICE_MANAGE", "SERVICE_VIEW"},
	"GET /api/v1/services":                                 {"SERVICE_VIEW"},
	"DELETE /api/v1/services/{id}":                         {"SERVICE_UPDATE"},
	"GET /api/v1/providers":                                {"PROVIDER_VIEW"},
	"DELETE /api/v1/providers/{id}":                        {"PROVIDER_UPDATE"},
	"GET /api/v1/provider-services":                        {"PROVIDER_VIEW"},
	"POST /api/v1/provider-services":                       {"PRODUCT_PROVIDER_MANAGE"},
	"DELETE /api/v1/provider-services/{id}":                {"PRODUCT_PROVIDER_MANAGE"},

	"GET /api/v1/users":                 {"USER_VIEW"},
	"POST /api/v1/users":                {"USER_CREATE"},
	"PUT /api/v1/users/{uuid}":          {"USER_UPDATE"},
	"DELETE /api/v1/users/{uuid}":       {"USER_DEACTIVATE"},
	"PUT /api/v1/users/{uuid}/role":     {"USER_ROLE_ASSIGN"},
	"PUT /api/v1/users/{uuid}/roles":    {"USER_ROLE_ASSIGN"},
	"GET /api/v1/roles":                 {"ROLE_VIEW", "USER_ROLE_ASSIGN"},
	"POST /api/v1/roles":                {"ROLE_CREATE"},
	"PUT /api/v1/roles/{id}":            {"ROLE_UPDATE"},
	"PUT /api/v1/roles/{id}/status":     {"ROLE_UPDATE"},
	"GET /api/v1/roles/{id}/privileges": {"ROLE_VIEW", "PRIVILEGE_VIEW"},
	"PUT /api/v1/roles/{id}/privileges": {"PRIVILEGE_ASSIGN"},
	"GET /api/v1/audit-logs":            {"AUDIT_LOG_VIEW"},
	"GET /api/v1/privileges":            {"ROLE_VIEW", "PRIVILEGE_VIEW"},
	"DELETE /api/v1/roles/{id}":         {"ROLE_UPDATE"},

	"POST /api/v1/organisations":                       {"ORGANIZATION_CREATE"},
	"PUT /api/v1/organisations/{id}/organisation-unit": {"ORGANIZATION_UPDATE"},
	"DELETE /api/v1/organisations/{id}":                {"ORGANIZATION_UPDATE"},
	"DELETE /api/v1/organisation-types/{id}":           {"SYSTEM_CONFIG_UPDATE"},
	"DELETE /api/v1/organisation-units/{id}":           {"SYSTEM_CONFIG_UPDATE"},
	"DELETE /api/v1/locations/{id}":                    {"SYSTEM_CONFIG_UPDATE"},
	"DELETE /api/v1/relationship-types/{id}":           {"SYSTEM_CONFIG_UPDATE"},
}

// RouteAccess returns a copy of every route's access decision.
func RouteAccess() map[string][]string {
	routes := make(map[string][]string, len(routeAccess))
	for pattern, access := range routeAccess {
		routes[pattern] = append([]string(nil), access...)
	}
	return routes
}
