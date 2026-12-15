package server

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/handler"
	reportHandler "github.com/moh-uganda/cbhi/backend/internal/handler/reports"
	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/ratelimit"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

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
	requireSchemeAccess := middleware.RequireRoles(model.RoleSchemeAdministrator, model.RoleSchemeUser)
	// Every route needs a current account with a role; RequireCurrentUser loads its privileges.
	// Then the route's privileges from routeAccess apply. A route missing from routeAccess panics here.
	used := make(map[string]bool, len(routeAccess))
	protect := func(pattern string, next http.Handler) http.Handler {
		codes, ok := routeAccess[pattern]
		if !ok {
			panic("server: no access rule for " + pattern)
		}
		used[pattern] = true
		if len(codes) > 0 {
			next = middleware.RequirePrivilege(codes...)(next)
		}
		return authenticate(h.RequireCurrentUser(requireSchemeAccess(next)))
	}
	handle := func(pattern string, next http.HandlerFunc) {
		mux.Handle(pattern, protect(pattern, next))
	}
	memberAccess := repository.NewMemberRepository(db)
	handleMember := func(pattern string, byNumber bool, next http.HandlerFunc) {
		mux.Handle(pattern, protect(pattern, middleware.RequireMemberAccess(memberAccess, byNumber)(next)))
	}

	// Infrastructure health and authentication must remain public. Every other
	// application endpoint requires a valid bearer access token.
	mux.HandleFunc("GET /health", h.Health)
	mux.Handle("POST /api/v1/auth/login", limitLogin(http.HandlerFunc(h.Login)))
	handle("GET /api/v1/status", h.Status)
	handle("GET /api/v1/dashboard", reports.Dashboard)
	handle("GET /api/v1/dashboard/membership", reports.MembershipReport)
	handle("GET /api/v1/dashboard/service-utilization", reports.ServiceUtilization)
	handle("GET /api/v1/dashboard/premium-payments", reports.PremiumPayments)
	handle("GET /api/v1/dashboard/co-payments", reports.CoPayments)
	handle("GET /api/v1/administrative-costs", h.ListAdministrativeCosts)
	handle("POST /api/v1/administrative-costs", h.SaveAdministrativeCost)
	handle("DELETE /api/v1/administrative-costs/{id}", h.DeleteAdministrativeCost)
	handle("GET /api/v1/locations", h.ListLocations)
	handle("GET /api/v1/nationalities", handler.Nationalities(nationalities))
	handle("POST /api/v1/users", h.CreateUser)
	handle("GET /api/v1/users", h.ListUsers)
	handle("GET /api/v1/audit-logs", h.ListAuditLogs)
	handle("PUT /api/v1/users/{uuid}", h.UpdateUser)
	handle("GET /api/v1/roles", h.ListRoles)
	handle("PUT /api/v1/users/{uuid}/role", h.AssignUserRole)
	handle("PUT /api/v1/users/{uuid}/roles", h.ReplaceUserRoles)
	handle("POST /api/v1/members", h.RegisterMember)
	handle("GET /api/v1/members", h.ListMembers)
	handleMember("GET /api/v1/members/{id}", false, h.GetMember)
	handleMember("GET /api/v1/members/{id}/registration-details", false, h.GetMemberRegistrationDetails)
	handleMember("GET /api/v1/members/{id}/dependants", false, h.ListMemberDependants)
	handleMember("PUT /api/v1/members/{id}", false, h.UpdateMember)
	handle("POST /api/v1/group-types", h.CreateGroupType)
	handle("GET /api/v1/group-types", h.ListGroupTypes)
	handle("POST /api/v1/groups", h.RegisterGroup)
	handle("GET /api/v1/group-enrollments/{id}/premium", h.GroupPremium)
	handle("POST /api/v1/group-enrollments/{id}/premium", h.GroupPremium)
	handle("POST /api/v1/group-enrollments/{id}/premium/{action}", h.GroupPremium)
	handle("GET /api/v1/groups", h.ListGroups)
	handle("PUT /api/v1/groups/{id}", h.UpdateGroup)
	handle("GET /api/v1/organisation-units", h.ListAccessibleOrganisationUnits)
	handle("GET /api/v1/organisations", h.ListOrganisations)
	handle("POST /api/v1/organisations", h.CreateOrganisation)
	handle("GET /api/v1/organisation-types", h.ListOrganisationTypes)
	handle("GET /api/v1/schemes", h.ListSchemes)
	handle("GET /api/v1/schemes/organisation-units", h.ListSchemeOrganisationUnits)
	handle("POST /api/v1/schemes", h.CreateScheme)
	handle("PUT /api/v1/schemes/{id}", h.UpdateScheme)
	handle("GET /api/v1/services", h.ListServices)
	handle("GET /api/v1/schemes/{id}/services", h.ListSchemeServices)
	handle("GET /api/v1/schemes/organisation-units/{id}/services", h.ListOrganisationServices)
	handle("GET /api/v1/providers", h.ListUserProviders)
	handle("GET /api/v1/provider-services", h.ListProviderServices)
	handle("POST /api/v1/provider-services", h.CreateProviderService)
	handle("PUT /api/v1/provider-services/{id}", h.UpdateProviderService)
	handle("GET /api/v1/policies", h.ListPolicies)
	handle("GET /api/v1/enrollment-packages", h.ListEnrollmentPolicies)
	handle("GET /api/v1/enrollment-packages/{id}/premium", h.GetEnrollmentPremium)
	handle("GET /api/v1/policies/{id}", h.GetPolicy)
	handle("POST /api/v1/policies", h.CreatePolicy)
	handle("PUT /api/v1/policies/{id}", h.UpdatePolicy)
	handle("POST /api/v1/policy-members", h.EnrollPolicyMember)
	handle("PUT /api/v1/policy-members/{id}", h.UpdatePolicyMember)
	handleMember("GET /api/v1/members/{id}/policy-enrollments", false, h.ListMemberPolicyEnrollments)
	handleMember("GET /api/v1/eligibility/members/{member_number}", true, h.DetermineMemberEligibility)
	handle("POST /api/v1/encounters", h.StartEncounter)
	handleMember("GET /api/v1/encounters/members/{member_number}/current", true, h.GetCurrentMemberEncounter)
	handleMember("GET /api/v1/encounters/members/{member_number}/history", true, h.ListMemberEncounters)
	handle("GET /api/v1/encounters/{id}/utilization", h.ListServiceUtilization)
	handle("GET /api/v1/encounters/{id}/services", h.ListEncounterServices)
	handle("POST /api/v1/encounters/{id}/utilization", h.RecordServiceUtilization)
	handle("PATCH /api/v1/encounters/{id}/status", h.UpdateEncounterStatus)
	handle("GET /api/v1/encounters/{id}/invoice", h.DownloadEncounterInvoice)
	handleMember("GET /api/v1/members/{id}/insurance-card", false, h.DownloadInsuranceCard)
	handle("GET /api/v1/relationship-types", h.ListRelationshipTypes)
	handle("GET /api/v1/policies/{id}/principal-members", h.ListPolicyPrincipals)
	handle("POST /api/v1/group-members", h.AssignGroupMember)
	handle("GET /api/v1/auth/me", h.CurrentUser)
	handle("POST /api/v1/auth/password", h.ChangePassword)
	handle("POST /api/v1/auth/refresh", h.RefreshToken)
	handle("POST /api/v1/auth/logout", h.Logout)
	handle("DELETE /api/v1/users/{uuid}/sessions", h.RevokeUserSessions)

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
	handle("DELETE /api/v1/relationship-types/{id}", h.DeleteResource("relationship-types"))
	for pattern := range routeAccess {
		if !used[pattern] {
			panic("server: access rule for an unregistered route " + pattern)
		}
	}

	return &http.Server{
		Addr:              address,
		Handler:           middleware.Recovery(middleware.Logging(limitIP(mux))),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// signedIn routes are open to any current account with a role: its own account, and pick-lists.
var signedIn = []string{}

// routeAccess lists the privileges each route accepts; holding any one is enough. Every protected
// route must be listed. docs/API_INVENTORY.md shows the same table.
var routeAccess = map[string][]string{
	"GET /api/v1/status":             signedIn,
	"GET /api/v1/auth/me":            signedIn,
	"POST /api/v1/auth/password":     signedIn,
	"POST /api/v1/auth/refresh":      signedIn,
	"POST /api/v1/auth/logout":       signedIn,
	"GET /api/v1/locations":          signedIn,
	"GET /api/v1/nationalities":      signedIn,
	"GET /api/v1/group-types":        signedIn,
	"GET /api/v1/organisation-units": signedIn,
	"GET /api/v1/organisations":      signedIn,
	"GET /api/v1/organisation-types": signedIn,
	"GET /api/v1/relationship-types": signedIn,

	"GET /api/v1/dashboard":                     {"DASHBOARD_VIEW"},
	"GET /api/v1/dashboard/membership":          {"REPORT_VIEW"},
	"GET /api/v1/dashboard/service-utilization": {"REPORT_VIEW", "CLAIM_REPORT_VIEW", "FACILITY_REPORT_VIEW"},
	"GET /api/v1/dashboard/premium-payments":    {"FINANCIAL_REPORT_VIEW"},
	"GET /api/v1/dashboard/co-payments":         {"FINANCIAL_REPORT_VIEW"},
	"GET /api/v1/administrative-costs":          {"FINANCIAL_REPORT_VIEW", "ADMIN_COST_MANAGE"},
	"POST /api/v1/administrative-costs":         {"ADMIN_COST_MANAGE"},
	"DELETE /api/v1/administrative-costs/{id}":  {"ADMIN_COST_MANAGE"},

	"POST /api/v1/members":                            {"MEMBER_CREATE"},
	"GET /api/v1/members":                             {"MEMBER_SEARCH"},
	"GET /api/v1/members/{id}":                        {"MEMBER_VIEW"},
	"GET /api/v1/members/{id}/registration-details":   {"MEMBER_VIEW"},
	"GET /api/v1/members/{id}/dependants":             {"MEMBER_VIEW"},
	"GET /api/v1/members/{id}/insurance-card":         {"MEMBER_VIEW"},
	"GET /api/v1/members/{id}/policy-enrollments":     {"MEMBER_VIEW"},
	"PUT /api/v1/members/{id}":                        {"MEMBER_UPDATE"},
	"DELETE /api/v1/members/{id}":                     {"MEMBER_DEACTIVATE"},
	"GET /api/v1/eligibility/members/{member_number}": {"ELIGIBILITY_CHECK"},

	"POST /api/v1/group-types":                             {"GROUP_TYPE_MANAGE"},
	"DELETE /api/v1/group-types/{id}":                      {"SYSTEM_CONFIG_UPDATE"},
	"POST /api/v1/groups":                                  {"GROUP_CREATE"},
	"GET /api/v1/groups":                                   {"GROUP_VIEW"},
	"PUT /api/v1/groups/{id}":                              {"GROUP_UPDATE"},
	"DELETE /api/v1/groups/{id}":                           {"GROUP_DELETE"},
	"POST /api/v1/group-members":                           {"GROUP_MEMBER_ADD"},
	"DELETE /api/v1/group-members/{id}":                    {"GROUP_MEMBER_REMOVE"},
	"GET /api/v1/group-enrollments/{id}/premium":           {"PREMIUM_VIEW"},
	"POST /api/v1/group-enrollments/{id}/premium":          {"PREMIUM_CREATE"},
	"POST /api/v1/group-enrollments/{id}/premium/{action}": {"PAYMENT_CREATE"},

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
	"GET /api/v1/encounters/{id}/services":                   {"CLAIM_VIEW"},
	"POST /api/v1/encounters/{id}/utilization":               {"CLAIM_ITEM_CREATE"},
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
	"GET /api/v1/services":                                 {"SERVICE_VIEW"},
	"GET /api/v1/schemes/{id}/services":                    {"PRODUCT_SERVICE_MANAGE", "SERVICE_VIEW"},
	"GET /api/v1/schemes/organisation-units/{id}/services": {"SERVICE_VIEW"},
	"DELETE /api/v1/services/{id}":                         {"SERVICE_UPDATE"},
	"GET /api/v1/providers":                                {"PROVIDER_VIEW"},
	"DELETE /api/v1/providers/{id}":                        {"PROVIDER_UPDATE"},
	"GET /api/v1/provider-services":                        {"PROVIDER_VIEW"},
	"POST /api/v1/provider-services":                       {"PRODUCT_PROVIDER_MANAGE"},
	"PUT /api/v1/provider-services/{id}":                   {"PRODUCT_PROVIDER_MANAGE"},
	"DELETE /api/v1/provider-services/{id}":                {"PRODUCT_PROVIDER_MANAGE"},

	"GET /api/v1/users":                    {"USER_VIEW"},
	"POST /api/v1/users":                   {"USER_CREATE"},
	"PUT /api/v1/users/{uuid}":             {"USER_UPDATE"},
	"DELETE /api/v1/users/{uuid}":          {"USER_DEACTIVATE"},
	"DELETE /api/v1/users/{uuid}/sessions": {"USER_UPDATE"},
	"PUT /api/v1/users/{uuid}/role":        {"USER_ROLE_ASSIGN"},
	"PUT /api/v1/users/{uuid}/roles":       {"USER_ROLE_ASSIGN"},
	"GET /api/v1/roles":                    {"ROLE_VIEW", "USER_ROLE_ASSIGN"},
	"GET /api/v1/audit-logs":               {"AUDIT_LOG_VIEW"},

	"POST /api/v1/organisations":             {"ORGANIZATION_CREATE"},
	"DELETE /api/v1/organisations/{id}":      {"ORGANIZATION_UPDATE"},
	"DELETE /api/v1/organisation-types/{id}": {"SYSTEM_CONFIG_UPDATE"},
	"DELETE /api/v1/organisation-units/{id}": {"SYSTEM_CONFIG_UPDATE"},
	"DELETE /api/v1/locations/{id}":          {"SYSTEM_CONFIG_UPDATE"},
	"DELETE /api/v1/relationship-types/{id}": {"SYSTEM_CONFIG_UPDATE"},
}

// RouteAccess returns a copy of the access rules, for tests and documentation.
func RouteAccess() map[string][]string {
	copied := make(map[string][]string, len(routeAccess))
	for pattern, codes := range routeAccess {
		copied[pattern] = append([]string(nil), codes...)
	}
	return copied
}
