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
	// Any role the app assigns opens the scheme pages; RequireCurrentUser loads only those roles.
	requireSchemeAccess := middleware.RequireAnyRole
	protected := func(next http.Handler) http.Handler {
		return authenticate(h.RequireCurrentUser(requireSchemeAccess(next)))
	}
	handleProtected := func(pattern string, next http.HandlerFunc) {
		mux.Handle(pattern, protected(next))
	}

	// Configuration resources require the scheme administrator role in addition
	// to authentication. Handlers retain their organisation access checks.
	// Check the token's roles first, then the reloaded ones.
	requireSchemeAdmin := middleware.RequireRoles(model.RoleSchemeAdministrator)
	handleSchemeAdmin := func(pattern string, next http.HandlerFunc) {
		mux.Handle(pattern, authenticate(requireSchemeAdmin(h.RequireCurrentUser(requireSchemeAdmin(next)))))
	}

	memberAccess := repository.NewMemberRepository(db)
	handleMember := func(pattern string, byNumber bool, next http.HandlerFunc) {
		mux.Handle(pattern, protected(middleware.RequireMemberAccess(memberAccess, byNumber)(next)))
	}

	// Infrastructure health and authentication must remain public. Every other
	// application endpoint requires a valid bearer access token.
	mux.HandleFunc("GET /health", h.Health)
	mux.Handle("POST /api/v1/auth/login", limitLogin(http.HandlerFunc(h.Login)))
	handleProtected("GET /api/v1/status", h.Status)
	handleProtected("GET /api/v1/dashboard", reports.Dashboard)
	handleProtected("GET /api/v1/dashboard/membership", reports.MembershipReport)
	handleProtected("GET /api/v1/dashboard/service-utilization", reports.ServiceUtilization)
	handleProtected("GET /api/v1/dashboard/premium-payments", reports.PremiumPayments)
	handleProtected("GET /api/v1/dashboard/co-payments", reports.CoPayments)
	handleProtected("GET /api/v1/administrative-costs", h.ListAdministrativeCosts)
	handleProtected("POST /api/v1/administrative-costs", h.SaveAdministrativeCost)
	handleProtected("DELETE /api/v1/administrative-costs/{id}", h.DeleteAdministrativeCost)
	handleProtected("GET /api/v1/locations", h.ListLocations)
	handleProtected("GET /api/v1/nationalities", handler.Nationalities(nationalities))
	handleSchemeAdmin("POST /api/v1/users", h.CreateUser)
	handleSchemeAdmin("GET /api/v1/users", h.ListUsers)
	handleSchemeAdmin("GET /api/v1/audit-logs", h.ListAuditLogs)
	handleSchemeAdmin("PUT /api/v1/users/{uuid}", h.UpdateUser)
	handleSchemeAdmin("GET /api/v1/roles", h.ListRoles)
	handleSchemeAdmin("POST /api/v1/roles", h.CreateRole)
	handleSchemeAdmin("PUT /api/v1/roles/{id}", h.UpdateRole)
	handleSchemeAdmin("DELETE /api/v1/roles/{id}", h.DeleteRole)
	handleSchemeAdmin("GET /api/v1/roles/{id}/privileges", h.GetRolePrivileges)
	handleSchemeAdmin("PUT /api/v1/roles/{id}/privileges", h.ReplaceRolePrivileges)
	handleSchemeAdmin("GET /api/v1/privileges", h.ListPrivileges)
	handleSchemeAdmin("PUT /api/v1/users/{uuid}/role", h.AssignUserRole)
	handleSchemeAdmin("PUT /api/v1/users/{uuid}/roles", h.ReplaceUserRoles)
	handleProtected("POST /api/v1/members", h.RegisterMember)
	handleProtected("GET /api/v1/members", h.ListMembers)
	handleMember("GET /api/v1/members/{id}", false, h.GetMember)
	handleMember("GET /api/v1/members/{id}/registration-details", false, h.GetMemberRegistrationDetails)
	handleMember("GET /api/v1/members/{id}/dependants", false, h.ListMemberDependants)
	handleMember("PUT /api/v1/members/{id}", false, h.UpdateMember)
	handleProtected("POST /api/v1/group-types", h.CreateGroupType)
	handleProtected("GET /api/v1/group-types", h.ListGroupTypes)
	handleProtected("POST /api/v1/groups", h.RegisterGroup)
	handleProtected("GET /api/v1/group-enrollments/{id}/premium", h.GroupPremium)
	handleProtected("POST /api/v1/group-enrollments/{id}/premium", h.GroupPremium)
	handleProtected("POST /api/v1/group-enrollments/{id}/premium/{action}", h.GroupPremium)
	handleProtected("GET /api/v1/groups", h.ListGroups)
	handleProtected("PUT /api/v1/groups/{id}", h.UpdateGroup)
	handleProtected("GET /api/v1/organisation-units", h.ListAccessibleOrganisationUnits)
	handleProtected("GET /api/v1/organisations", h.ListOrganisations)
	handleProtected("POST /api/v1/organisations", h.CreateOrganisation)
	handleProtected("GET /api/v1/organisation-types", h.ListOrganisationTypes)
	handleSchemeAdmin("GET /api/v1/schemes", h.ListSchemes)
	handleSchemeAdmin("GET /api/v1/schemes/organisation-units", h.ListSchemeOrganisationUnits)
	handleSchemeAdmin("POST /api/v1/schemes", h.CreateScheme)
	handleSchemeAdmin("PUT /api/v1/schemes/{id}", h.UpdateScheme)
	handleSchemeAdmin("GET /api/v1/services", h.ListServices)
	handleSchemeAdmin("GET /api/v1/schemes/{id}/services", h.ListSchemeServices)
	handleSchemeAdmin("GET /api/v1/schemes/organisation-units/{id}/services", h.ListOrganisationServices)
	handleSchemeAdmin("GET /api/v1/providers", h.ListUserProviders)
	handleSchemeAdmin("GET /api/v1/provider-services", h.ListProviderServices)
	handleSchemeAdmin("POST /api/v1/provider-services", h.CreateProviderService)
	handleSchemeAdmin("PUT /api/v1/provider-services/{id}", h.UpdateProviderService)
	handleSchemeAdmin("GET /api/v1/policies", h.ListPolicies)
	handleProtected("GET /api/v1/enrollment-packages", h.ListEnrollmentPolicies)
	handleProtected("GET /api/v1/enrollment-packages/{id}/premium", h.GetEnrollmentPremium)
	handleSchemeAdmin("GET /api/v1/policies/{id}", h.GetPolicy)
	handleSchemeAdmin("POST /api/v1/policies", h.CreatePolicy)
	handleSchemeAdmin("PUT /api/v1/policies/{id}", h.UpdatePolicy)
	handleProtected("POST /api/v1/policy-members", h.EnrollPolicyMember)
	handleProtected("PUT /api/v1/policy-members/{id}", h.UpdatePolicyMember)
	handleMember("GET /api/v1/members/{id}/policy-enrollments", false, h.ListMemberPolicyEnrollments)
	handleMember("GET /api/v1/eligibility/members/{member_number}", true, h.DetermineMemberEligibility)
	handleProtected("POST /api/v1/encounters", h.StartEncounter)
	handleMember("GET /api/v1/encounters/members/{member_number}/current", true, h.GetCurrentMemberEncounter)
	handleMember("GET /api/v1/encounters/members/{member_number}/history", true, h.ListMemberEncounters)
	handleProtected("GET /api/v1/encounters/{id}/utilization", h.ListServiceUtilization)
	handleProtected("GET /api/v1/encounters/{id}/services", h.ListEncounterServices)
	handleProtected("POST /api/v1/encounters/{id}/utilization", h.RecordServiceUtilization)
	handleProtected("PATCH /api/v1/encounters/{id}/status", h.UpdateEncounterStatus)
	handleProtected("GET /api/v1/encounters/{id}/invoice", h.DownloadEncounterInvoice)
	handleMember("GET /api/v1/members/{id}/insurance-card", false, h.DownloadInsuranceCard)
	handleProtected("GET /api/v1/relationship-types", h.ListRelationshipTypes)
	handleProtected("GET /api/v1/policies/{id}/principal-members", h.ListPolicyPrincipals)
	handleProtected("POST /api/v1/group-members", h.AssignGroupMember)
	handleProtected("GET /api/v1/auth/me", h.CurrentUser)
	handleProtected("POST /api/v1/auth/password", h.ChangePassword)
	handleProtected("POST /api/v1/auth/refresh", h.RefreshToken)
	handleProtected("POST /api/v1/auth/logout", h.Logout)
	handleSchemeAdmin("DELETE /api/v1/users/{uuid}/sessions", h.RevokeUserSessions)

	handleSchemeAdmin("DELETE /api/v1/users/{uuid}", h.DeleteResource("users"))
	handleProtected("DELETE /api/v1/members/{id}", h.DeleteResource("members"))
	handleProtected("DELETE /api/v1/groups/{id}", h.DeleteResource("groups"))
	handleSchemeAdmin("DELETE /api/v1/group-types/{id}", h.DeleteResource("group-types"))
	handleProtected("DELETE /api/v1/group-members/{id}", h.DeleteResource("group-members"))
	handleSchemeAdmin("DELETE /api/v1/organisations/{id}", h.DeleteResource("organisations"))
	handleSchemeAdmin("DELETE /api/v1/organisation-types/{id}", h.DeleteResource("organisation-types"))
	handleSchemeAdmin("DELETE /api/v1/organisation-units/{id}", h.DeleteResource("organisation-units"))
	handleSchemeAdmin("DELETE /api/v1/locations/{id}", h.DeleteResource("locations"))
	handleSchemeAdmin("DELETE /api/v1/schemes/{id}", h.DeleteResource("schemes"))
	handleSchemeAdmin("DELETE /api/v1/policies/{id}", h.DeleteResource("policies"))
	handleProtected("DELETE /api/v1/policy-members/{id}", h.DeleteResource("policy-members"))
	handleSchemeAdmin("DELETE /api/v1/policy-services/{id}", h.DeleteResource("policy-services"))
	handleSchemeAdmin("DELETE /api/v1/policy-premiums/{id}", h.DeleteResource("policy-premiums"))
	handleSchemeAdmin("DELETE /api/v1/providers/{id}", h.DeleteResource("providers"))
	handleSchemeAdmin("DELETE /api/v1/provider-services/{id}", h.DeleteResource("provider-services"))
	handleSchemeAdmin("DELETE /api/v1/services/{id}", h.DeleteResource("services"))
	handleProtected("DELETE /api/v1/encounters/{id}", h.DeleteResource("encounters"))
	handleProtected("DELETE /api/v1/service-utilizations/{id}", h.DeleteResource("service-utilizations"))
	handleSchemeAdmin("DELETE /api/v1/relationship-types/{id}", h.DeleteResource("relationship-types"))

	return &http.Server{
		Addr:              address,
		Handler:           middleware.Recovery(middleware.Logging(limitIP(mux))),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}
