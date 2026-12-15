# CBHF API inventory

The development server uses `http://localhost:8080`. Paths below include the full prefix. All protected routes require `Authorization: Bearer <access_token>` and a current account with a role. Handlers may enforce additional permissions, and organisation scope still decides which records a user sees.

Source [Go router](../backend/internal/server/server.go): `routeAccess` holds the rules below, and the server refuses to start if a route has none. The group premium action accepts `payments`.

## Public

| Method | Path |
|---|---|
| POST | `/api/v1/auth/login` |
| GET | `/health` |

## Signed in

Open to any current account with a role: the user's own account and form pick-lists.

| Method | Path |
|---|---|
| POST | `/api/v1/auth/logout` |
| GET | `/api/v1/auth/me` |
| POST | `/api/v1/auth/password` |
| POST | `/api/v1/auth/refresh` |
| GET | `/api/v1/group-types` |
| GET | `/api/v1/locations` |
| GET | `/api/v1/nationalities` |
| GET | `/api/v1/organisation-types` |
| GET | `/api/v1/organisation-units` |
| GET | `/api/v1/organisations` |
| GET | `/api/v1/relationship-types` |
| GET | `/api/v1/status` |

## Privileged

Holding any one of the listed privileges is enough. Users hold privileges through their roles; administrators change them in Roles & Privileges. "Scheme User" shows whether the Scheme User role has the route by default (Scheme Administrator has every route). "Member" routes also check that the member is in the user's scope.

| Method | Path | Privilege | Scheme User | Member |
|---|---|---|---|---|
| GET | `/api/v1/administrative-costs` | `FINANCIAL_REPORT_VIEW` or `ADMIN_COST_MANAGE` | yes |  |
| POST | `/api/v1/administrative-costs` | `ADMIN_COST_MANAGE` | yes |  |
| DELETE | `/api/v1/administrative-costs/{id}` | `ADMIN_COST_MANAGE` | yes |  |
| GET | `/api/v1/audit-logs` | `AUDIT_LOG_VIEW` |  |  |
| GET | `/api/v1/dashboard` | `DASHBOARD_VIEW` | yes |  |
| GET | `/api/v1/dashboard/co-payments` | `FINANCIAL_REPORT_VIEW` | yes |  |
| GET | `/api/v1/dashboard/membership` | `REPORT_VIEW` | yes |  |
| GET | `/api/v1/dashboard/premium-payments` | `FINANCIAL_REPORT_VIEW` | yes |  |
| GET | `/api/v1/dashboard/service-utilization` | `REPORT_VIEW` or `CLAIM_REPORT_VIEW` or `FACILITY_REPORT_VIEW` | yes |  |
| GET | `/api/v1/eligibility/members/{member_number}` | `ELIGIBILITY_CHECK` | yes | yes |
| POST | `/api/v1/encounters` | `CLAIM_CREATE` | yes |  |
| GET | `/api/v1/encounters/members/{member_number}/current` | `CLAIM_VIEW` or `ELIGIBILITY_CHECK` | yes | yes |
| GET | `/api/v1/encounters/members/{member_number}/history` | `CLAIM_VIEW` | yes | yes |
| DELETE | `/api/v1/encounters/{id}` | `CLAIM_DELETE` | yes |  |
| GET | `/api/v1/encounters/{id}/invoice` | `CLAIM_VIEW` or `INVOICE_VIEW` | yes |  |
| GET | `/api/v1/encounters/{id}/services` | `CLAIM_VIEW` | yes |  |
| PATCH | `/api/v1/encounters/{id}/status` | `CLAIM_SUBMIT` or `CLAIM_STATUS_UPDATE` | yes |  |
| GET | `/api/v1/encounters/{id}/utilization` | `CLAIM_VIEW` | yes |  |
| POST | `/api/v1/encounters/{id}/utilization` | `CLAIM_ITEM_CREATE` | yes |  |
| GET | `/api/v1/enrollment-packages` | `POLICY_MEMBER_ADD` | yes |  |
| GET | `/api/v1/enrollment-packages/{id}/premium` | `POLICY_MEMBER_ADD` | yes |  |
| GET | `/api/v1/group-enrollments/{id}/premium` | `PREMIUM_VIEW` | yes |  |
| POST | `/api/v1/group-enrollments/{id}/premium` | `PREMIUM_CREATE` | yes |  |
| POST | `/api/v1/group-enrollments/{id}/premium/{action}` | `PAYMENT_CREATE` | yes |  |
| POST | `/api/v1/group-members` | `GROUP_MEMBER_ADD` | yes |  |
| DELETE | `/api/v1/group-members/{id}` | `GROUP_MEMBER_REMOVE` | yes |  |
| POST | `/api/v1/group-types` | `GROUP_TYPE_MANAGE` | yes |  |
| DELETE | `/api/v1/group-types/{id}` | `SYSTEM_CONFIG_UPDATE` |  |  |
| GET | `/api/v1/groups` | `GROUP_VIEW` | yes |  |
| POST | `/api/v1/groups` | `GROUP_CREATE` | yes |  |
| PUT | `/api/v1/groups/{id}` | `GROUP_UPDATE` | yes |  |
| DELETE | `/api/v1/groups/{id}` | `GROUP_DELETE` | yes |  |
| DELETE | `/api/v1/locations/{id}` | `SYSTEM_CONFIG_UPDATE` |  |  |
| GET | `/api/v1/members` | `MEMBER_SEARCH` | yes |  |
| POST | `/api/v1/members` | `MEMBER_CREATE` | yes |  |
| GET | `/api/v1/members/{id}` | `MEMBER_VIEW` | yes | yes |
| PUT | `/api/v1/members/{id}` | `MEMBER_UPDATE` | yes | yes |
| DELETE | `/api/v1/members/{id}` | `MEMBER_DEACTIVATE` | yes |  |
| GET | `/api/v1/members/{id}/dependants` | `MEMBER_VIEW` | yes | yes |
| GET | `/api/v1/members/{id}/insurance-card` | `MEMBER_VIEW` | yes | yes |
| GET | `/api/v1/members/{id}/policy-enrollments` | `MEMBER_VIEW` | yes | yes |
| GET | `/api/v1/members/{id}/registration-details` | `MEMBER_VIEW` | yes | yes |
| DELETE | `/api/v1/organisation-types/{id}` | `SYSTEM_CONFIG_UPDATE` |  |  |
| DELETE | `/api/v1/organisation-units/{id}` | `SYSTEM_CONFIG_UPDATE` |  |  |
| POST | `/api/v1/organisations` | `ORGANIZATION_CREATE` | yes |  |
| DELETE | `/api/v1/organisations/{id}` | `ORGANIZATION_UPDATE` |  |  |
| GET | `/api/v1/policies` | `PRODUCT_VIEW` |  |  |
| POST | `/api/v1/policies` | `PRODUCT_CREATE` |  |  |
| GET | `/api/v1/policies/{id}` | `PRODUCT_VIEW` |  |  |
| PUT | `/api/v1/policies/{id}` | `PRODUCT_UPDATE` |  |  |
| DELETE | `/api/v1/policies/{id}` | `PRODUCT_DEACTIVATE` |  |  |
| GET | `/api/v1/policies/{id}/principal-members` | `POLICY_MEMBER_ADD` or `POLICY_VIEW` | yes |  |
| POST | `/api/v1/policy-members` | `POLICY_MEMBER_ADD` | yes |  |
| PUT | `/api/v1/policy-members/{id}` | `POLICY_UPDATE` | yes |  |
| DELETE | `/api/v1/policy-members/{id}` | `POLICY_MEMBER_REMOVE` | yes |  |
| DELETE | `/api/v1/policy-premiums/{id}` | `PRODUCT_UPDATE` |  |  |
| DELETE | `/api/v1/policy-services/{id}` | `PRODUCT_SERVICE_MANAGE` |  |  |
| GET | `/api/v1/provider-services` | `PROVIDER_VIEW` |  |  |
| POST | `/api/v1/provider-services` | `PRODUCT_PROVIDER_MANAGE` |  |  |
| PUT | `/api/v1/provider-services/{id}` | `PRODUCT_PROVIDER_MANAGE` |  |  |
| DELETE | `/api/v1/provider-services/{id}` | `PRODUCT_PROVIDER_MANAGE` |  |  |
| GET | `/api/v1/providers` | `PROVIDER_VIEW` |  |  |
| DELETE | `/api/v1/providers/{id}` | `PROVIDER_UPDATE` |  |  |
| DELETE | `/api/v1/relationship-types/{id}` | `SYSTEM_CONFIG_UPDATE` |  |  |
| GET | `/api/v1/roles` | `ROLE_VIEW` or `USER_ROLE_ASSIGN` |  |  |
| GET | `/api/v1/schemes` | `SCHEME_VIEW` |  |  |
| POST | `/api/v1/schemes` | `SCHEME_CREATE` |  |  |
| GET | `/api/v1/schemes/organisation-units` | `SCHEME_CREATE` or `SCHEME_UPDATE` |  |  |
| GET | `/api/v1/schemes/organisation-units/{id}/services` | `SERVICE_VIEW` |  |  |
| PUT | `/api/v1/schemes/{id}` | `SCHEME_UPDATE` |  |  |
| DELETE | `/api/v1/schemes/{id}` | `SCHEME_DEACTIVATE` |  |  |
| GET | `/api/v1/schemes/{id}/services` | `PRODUCT_SERVICE_MANAGE` or `SERVICE_VIEW` |  |  |
| DELETE | `/api/v1/service-utilizations/{id}` | `CLAIM_ITEM_UPDATE` | yes |  |
| GET | `/api/v1/services` | `SERVICE_VIEW` |  |  |
| DELETE | `/api/v1/services/{id}` | `SERVICE_UPDATE` |  |  |
| GET | `/api/v1/users` | `USER_VIEW` |  |  |
| POST | `/api/v1/users` | `USER_CREATE` |  |  |
| PUT | `/api/v1/users/{uuid}` | `USER_UPDATE` |  |  |
| DELETE | `/api/v1/users/{uuid}` | `USER_DEACTIVATE` |  |  |
| PUT | `/api/v1/users/{uuid}/role` | `USER_ROLE_ASSIGN` |  |  |
| PUT | `/api/v1/users/{uuid}/roles` | `USER_ROLE_ASSIGN` |  |  |
| DELETE | `/api/v1/users/{uuid}/sessions` | `USER_UPDATE` |  |  |
