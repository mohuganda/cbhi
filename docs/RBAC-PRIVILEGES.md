# Route-to-Privilege Matrix

Phase 2 of the RBAC plan (`docs/RBAC.md`, Tasks 31–34) replaces the single "Scheme Administrator or not" check with **privilege checks**. Each API route requires a privilege, such as `MEMBER_CREATE`, and users hold privileges through their roles (`user_role → role_privilege → privilege`). The checking code is in #54.

**Status:** applied. Migration `20261204100000_phase2_privileges` adds the new privileges and the recommended grants for D1–D5 (D4: receptionists do not get `CLAIM_CREATE`). `routeAccess` in `backend/internal/server/server.go` wires every route below, and `tests/server/access_test.go` fails if a route has no decision. The "Roles that would have it" column and [Impact by role](#impact-by-role) show the seeded grants **before** these decisions.

Generated from the routes registered in `backend/internal/server/server.go` and the role grants in `backend/db/cbhi.sql`. Privileges marked **\*** do not exist yet and would be added by a migration (Task 31). "Roles that would have it" uses the **seeded** grants, before any decisions below.

## Decisions (applied as recommended)

| # | Decision | Recommendation |
| --- | --- | --- |
| D1 | **Scheme Administrator.** Today it is the only "admin" role: it manages users and roles, schemes, services, providers, packages and configuration. Its seeded grants have **no** `USER_*`, `ROLE_*`, `SCHEME_CREATE`, `SERVICE_*` or `ORGANIZATION_*`, so it would lose 42 routes. | Keep today's responsibilities: grant it `USER_VIEW`, `USER_CREATE`, `USER_UPDATE`, `USER_DEACTIVATE`, `USER_ROLE_ASSIGN`, `ROLE_VIEW`, `SCHEME_CREATE`, `SCHEME_DEACTIVATE`, `SERVICE_UPDATE`, `PROVIDER_UPDATE`, `ORGANIZATION_CREATE`, `ORGANIZATION_UPDATE` and the new `GROUP_TYPE_MANAGE`. Phase 4 can later limit these to the admin's own units. |
| D2 | **IMIS Administrator (Task 33).** Its seed covers system administration (users, roles, schemes, configuration, audit log), but **no member, enrolment or claims data**. Data scope was already made national in #35. | Keep the seeded set (a system administrator, not a data clerk), and add `SYSTEM_CONFIG_UPDATE` for the configuration deletes it already holds. Do **not** make it a superuser. |
| D3 | **Dashboard and reports.** `DASHBOARD_VIEW` and `REPORT_VIEW` belong only to Manager, Scheme Administrator and IMIS Administrator. Clerks, enrolment officers, receptionists and facility roles would lose the dashboard they see today. | Grant `DASHBOARD_VIEW` to every operational role, so the landing page keeps working. Keep the detailed and financial reports restricted as seeded. |
| D4 | **Starting encounters.** This requires `CLAIM_CREATE` (Claim Contributor, HF Administrator). **Receptionists** handle "initial service activities" but cannot start encounters under the seed. | Decide whether receptionists start encounters. If yes, grant them `CLAIM_CREATE`. |
| D5 | **Routes nobody could use** (listed below). New privileges need an owner, and three seeded ones are granted to no role. | `ADMIN_COST_MANAGE`\* → Accountant and Scheme Administrator. `CLAIM_DELETE`\* → Claim Administrator. `GROUP_DELETE`\* → Scheme Administrator (Task 10 asked for admin-only). `GROUP_TYPE_MANAGE`\* → Scheme and IMIS Administrators. `MEMBER_DEACTIVATE` → Scheme Administrator. `SERVICE_UPDATE` and `PROVIDER_UPDATE` → Scheme Administrator. |
| D6 | **Narrowing operational roles.** Accountants, medical officers, claim roles and offline administrators would lose member registration, groups and enrolment, which they can use today only because every route is open. | Accept. This is the purpose of Phase 2. |

Most real users hold several roles (in the seed, two users hold 11–12 roles each), so the impact on any one person is the union of their roles.

## Matrix

### Account

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `GET /api/v1/auth/me` | any logged-in user | any logged-in user | all | Own account. |
| `POST /api/v1/auth/login` | public | public | all |  |
| `POST /api/v1/auth/password` | any logged-in user | any logged-in user | all | Own password. |
| `POST /api/v1/auth/refresh` | any logged-in user | any logged-in user | all | Own session. |

### System

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `GET /api/v1/status` | any logged-in user | any logged-in user | all |  |
| `GET /health` | public | public | all | Container health check. |

### Reference data

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `GET /api/v1/group-types` | any logged-in user | any logged-in user | all | Form pick-list. |
| `GET /api/v1/locations` | any logged-in user | any logged-in user | all | Form pick-list. |
| `GET /api/v1/nationalities` | any logged-in user | any logged-in user | all | Form pick-list. |
| `GET /api/v1/organisation-types` | any logged-in user | any logged-in user | all | Form pick-list. |
| `GET /api/v1/organisation-units` | any logged-in user | any logged-in user | all | Returns only the caller's own units. |
| `GET /api/v1/organisations` | any logged-in user | any logged-in user | all | Listed through each organisation's owning unit (Task 27). |
| `GET /api/v1/relationship-types` | any logged-in user | any logged-in user | all | Form pick-list. |

### Dashboard & reports

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `DELETE /api/v1/administrative-costs/{id}` | any logged-in user | `ADMIN_COST_MANAGE`\* | **nobody** | New privilege. |
| `GET /api/v1/administrative-costs` | any logged-in user | `FINANCIAL_REPORT_VIEW` or `ADMIN_COST_MANAGE`\* | Accountant, Manager, Scheme Administrator |  |
| `GET /api/v1/dashboard` | any logged-in user | `DASHBOARD_VIEW` | IMIS Administrator, Manager, Scheme Administrator |  |
| `GET /api/v1/dashboard/co-payments` | any logged-in user | `FINANCIAL_REPORT_VIEW` | Accountant, Manager, Scheme Administrator |  |
| `GET /api/v1/dashboard/membership` | any logged-in user | `REPORT_VIEW` | IMIS Administrator, Manager, Scheme Administrator |  |
| `GET /api/v1/dashboard/premium-payments` | any logged-in user | `FINANCIAL_REPORT_VIEW` | Accountant, Manager, Scheme Administrator |  |
| `GET /api/v1/dashboard/service-utilization` | any logged-in user | `REPORT_VIEW` or `CLAIM_REPORT_VIEW` or `FACILITY_REPORT_VIEW` | Claim Administrator, HF Administrator, IMIS Administrator, Manager, Scheme Administrator |  |
| `POST /api/v1/administrative-costs` | any logged-in user | `ADMIN_COST_MANAGE`\* | **nobody** | New privilege. |

### Members

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `DELETE /api/v1/members/{id}` | any logged-in user | `MEMBER_DEACTIVATE` | **nobody** | Seeded but granted to no role. |
| `GET /api/v1/eligibility/members/{member_number}` | any logged-in user (own members) | `ELIGIBILITY_CHECK` | Claim Administrator, Claim Contributor, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist |  |
| `GET /api/v1/members` | any logged-in user | `MEMBER_SEARCH` | Accountant, Claim Administrator, Claim Contributor, Clerk, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `GET /api/v1/members/{id}` | any logged-in user (own members) | `MEMBER_VIEW` | Accountant, Claim Administrator, Claim Contributor, Clerk, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `GET /api/v1/members/{id}/dependants` | any logged-in user (own members) | `MEMBER_VIEW` | Accountant, Claim Administrator, Claim Contributor, Clerk, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `GET /api/v1/members/{id}/insurance-card` | any logged-in user (own members) | `MEMBER_VIEW` | Accountant, Claim Administrator, Claim Contributor, Clerk, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `GET /api/v1/members/{id}/policy-enrollments` | any logged-in user (own members) | `MEMBER_VIEW` | Accountant, Claim Administrator, Claim Contributor, Clerk, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `GET /api/v1/members/{id}/registration-details` | any logged-in user (own members) | `MEMBER_VIEW` | Accountant, Claim Administrator, Claim Contributor, Clerk, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `POST /api/v1/members` | any logged-in user | `MEMBER_CREATE` | Clerk, Enrolment Officer |  |
| `PUT /api/v1/members/{id}` | any logged-in user (own members) | `MEMBER_UPDATE` | Clerk, Enrolment Officer |  |

### Groups

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `DELETE /api/v1/group-members/{id}` | any logged-in user | `GROUP_MEMBER_REMOVE` | Enrolment Officer |  |
| `DELETE /api/v1/group-types/{id}` | Scheme Administrator | `GROUP_TYPE_MANAGE`\* | **nobody** | New privilege. |
| `DELETE /api/v1/groups/{id}` | any logged-in user | `GROUP_DELETE`\* | **nobody** | New privilege (Task 10 asked for admin-only). |
| `GET /api/v1/groups` | any logged-in user | `GROUP_VIEW` | Clerk, Enrolment Officer, Manager |  |
| `POST /api/v1/group-members` | any logged-in user | `GROUP_MEMBER_ADD` | Enrolment Officer |  |
| `POST /api/v1/group-types` | any logged-in user | `GROUP_TYPE_MANAGE`\* | **nobody** | New privilege. |
| `POST /api/v1/groups` | any logged-in user | `GROUP_CREATE` | Enrolment Officer |  |
| `PUT /api/v1/groups/{id}` | any logged-in user | `GROUP_UPDATE` | Enrolment Officer |  |

### Enrolment

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `DELETE /api/v1/policy-members/{id}` | any logged-in user | `POLICY_MEMBER_REMOVE` | Enrolment Officer |  |
| `GET /api/v1/enrollment-packages` | any logged-in user | `POLICY_MEMBER_ADD` | Enrolment Officer | Packages a user may enrol into. |
| `GET /api/v1/enrollment-packages/{id}/premium` | any logged-in user | `POLICY_MEMBER_ADD` | Enrolment Officer |  |
| `GET /api/v1/policies/{id}/principal-members` | any logged-in user | `POLICY_MEMBER_ADD` or `POLICY_VIEW` | Accountant, Claim Administrator, Claim Contributor, Clerk, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `POST /api/v1/policy-members` | any logged-in user | `POLICY_MEMBER_ADD` | Enrolment Officer |  |
| `POST /api/v1/policy-members` with a waived premium | any logged-in user | `POLICY_MEMBER_ADD` and `PREMIUM_WAIVE` at the package's scheme | Scheme Administrator | Needs a reason, kept on the invoice (Task 60). |
| `PUT /api/v1/policy-members/{id}` | any logged-in user | `POLICY_UPDATE` | Enrolment Officer |  |

### Encounters & claims

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `DELETE /api/v1/encounters/{id}` | any logged-in user | `CLAIM_DELETE`\* | **nobody** | New privilege. |
| `DELETE /api/v1/service-utilizations/{id}` | any logged-in user | `CLAIM_ITEM_UPDATE` | Claim Contributor, HF Administrator |  |
| `GET /api/v1/encounters/members/{member_number}/current` | any logged-in user (own members) | `CLAIM_VIEW` or `ELIGIBILITY_CHECK` | Claim Administrator, Claim Contributor, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `GET /api/v1/encounters/members/{member_number}/history` | any logged-in user (own members) | `CLAIM_VIEW` | Claim Administrator, Claim Contributor, HF Administrator, Manager, Medical Officer, Scheme Administrator |  |
| `GET /api/v1/encounters/{id}/invoice` | any logged-in user | `CLAIM_VIEW` or `INVOICE_VIEW` | Accountant, Claim Administrator, Claim Contributor, HF Administrator, Manager, Medical Officer, Scheme Administrator |  |
| `GET /api/v1/encounters/{id}/services` | any logged-in user | `CLAIM_VIEW` | Claim Administrator, Claim Contributor, HF Administrator, Manager, Medical Officer, Scheme Administrator |  |
| `GET /api/v1/encounters/{id}/utilization` | any logged-in user | `CLAIM_VIEW` | Claim Administrator, Claim Contributor, HF Administrator, Manager, Medical Officer, Scheme Administrator |  |
| `PATCH /api/v1/encounters/{id}/status` | any logged-in user | `CLAIM_SUBMIT` or `CLAIM_STATUS_UPDATE` | Claim Administrator, Claim Contributor, HF Administrator |  |
| `POST /api/v1/encounters` | any logged-in user | `CLAIM_CREATE` | Claim Contributor, HF Administrator | Receptionists hold no CLAIM_CREATE. |
| `POST /api/v1/encounters/{id}/utilization` | any logged-in user | `CLAIM_ITEM_CREATE` | Claim Contributor, HF Administrator |  |

### Packages

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `DELETE /api/v1/policies/{id}` | Scheme Administrator | `PRODUCT_DEACTIVATE` | Scheme Administrator |  |
| `DELETE /api/v1/policy-premiums/{id}` | Scheme Administrator | `PRODUCT_UPDATE` | Scheme Administrator |  |
| `DELETE /api/v1/policy-services/{id}` | Scheme Administrator | `PRODUCT_SERVICE_MANAGE` | Scheme Administrator |  |
| `GET /api/v1/policies` | Scheme Administrator | `PRODUCT_VIEW` | Claim Administrator, Claim Contributor, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator | In code, a 'policy' is a package (seed: PRODUCT_*). |
| `GET /api/v1/policies/{id}` | Scheme Administrator | `PRODUCT_VIEW` | Claim Administrator, Claim Contributor, Enrolment Officer, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `POST /api/v1/policies` | Scheme Administrator | `PRODUCT_CREATE` | Scheme Administrator |  |
| `PUT /api/v1/policies/{id}` | Scheme Administrator | `PRODUCT_UPDATE` | Scheme Administrator |  |

### Schemes, services & providers

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `DELETE /api/v1/provider-services/{id}` | Scheme Administrator | `PRODUCT_PROVIDER_MANAGE` | Scheme Administrator |  |
| `DELETE /api/v1/providers/{id}` | Scheme Administrator | `PROVIDER_UPDATE` | **nobody** | Seeded but granted to no role. |
| `DELETE /api/v1/schemes/{id}` | Scheme Administrator | `SCHEME_DEACTIVATE` | IMIS Administrator |  |
| `DELETE /api/v1/services/{id}` | Scheme Administrator | `SERVICE_UPDATE` | **nobody** | Seeded but granted to no role. |
| `GET /api/v1/provider-services` | Scheme Administrator | `PROVIDER_VIEW` | Claim Administrator, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `GET /api/v1/providers` | Scheme Administrator | `PROVIDER_VIEW` | Claim Administrator, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `GET /api/v1/schemes` | Scheme Administrator | `SCHEME_VIEW` | Enrolment Officer, IMIS Administrator, Manager, Scheme Administrator |  |
| `GET /api/v1/schemes/organisation-units` | Scheme Administrator | `SCHEME_CREATE` or `SCHEME_UPDATE` | IMIS Administrator, Scheme Administrator |  |
| `GET /api/v1/schemes/{id}/services` | Scheme Administrator | `PRODUCT_SERVICE_MANAGE` or `SERVICE_VIEW` | Claim Administrator, Claim Contributor, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `GET /api/v1/services` | Scheme Administrator | `SERVICE_VIEW` | Claim Administrator, Claim Contributor, HF Administrator, Manager, Medical Officer, Receptionist, Scheme Administrator |  |
| `POST /api/v1/provider-services` | Scheme Administrator | `PRODUCT_PROVIDER_MANAGE` | Scheme Administrator |  |
| `POST /api/v1/schemes` | Scheme Administrator | `SCHEME_CREATE` | IMIS Administrator |  |
| `PUT /api/v1/schemes/{id}` | Scheme Administrator | `SCHEME_UPDATE` | IMIS Administrator, Scheme Administrator |  |

### Users & roles

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `DELETE /api/v1/roles/{id}` | Scheme Administrator | `ROLE_UPDATE` | IMIS Administrator |  |
| `DELETE /api/v1/users/{uuid}` | Scheme Administrator | `USER_DEACTIVATE` | HF Administrator, IMIS Administrator |  |
| `GET /api/v1/roles` | Scheme Administrator | `ROLE_VIEW` or `USER_ROLE_ASSIGN` | HF Administrator, IMIS Administrator | Role list for the assignment form. |
| `POST /api/v1/roles` | — | `ROLE_CREATE` at the national unit | IMIS Administrator | Task 47. |
| `PUT /api/v1/roles/{id}` | — | `ROLE_UPDATE` at the national unit | IMIS Administrator | Name, description and level range (Tasks 44, 47). |
| `PUT /api/v1/roles/{id}/status` | — | `ROLE_UPDATE` at the national unit | IMIS Administrator | Activate or deactivate a role; refused if it would leave no active administrator. |
| `GET /api/v1/roles/{id}/privileges` | — | `ROLE_VIEW` or `PRIVILEGE_VIEW` | IMIS Administrator, Scheme Administrator | Task 47. |
| `PUT /api/v1/roles/{id}/privileges` | — | `PRIVILEGE_ASSIGN` at the national unit | IMIS Administrator | Only privileges the caller holds nationally can be added (Task 47). |
| `GET /api/v1/privileges` | — | `ROLE_VIEW` or `PRIVILEGE_VIEW` | IMIS Administrator, Scheme Administrator | Task 47. |
| `GET /api/v1/audit-logs` | — | `AUDIT_LOG_VIEW` | IMIS Administrator | Entries inside the caller's units; entries without a unit need the national unit. |
| `GET /api/v1/users` | Scheme Administrator | `USER_VIEW` | HF Administrator, IMIS Administrator |  |
| `POST /api/v1/users` | Scheme Administrator | `USER_CREATE` | HF Administrator, IMIS Administrator |  |
| `PUT /api/v1/users/{uuid}` | Scheme Administrator | `USER_UPDATE` | HF Administrator, IMIS Administrator |  |
| `PUT /api/v1/users/{uuid}/role` | Scheme Administrator | `USER_ROLE_ASSIGN` | HF Administrator, IMIS Administrator |  |
| `PUT /api/v1/users/{uuid}/roles` | Scheme Administrator | `USER_ROLE_ASSIGN` | HF Administrator, IMIS Administrator |  |

### Configuration

| Route | Today | Proposed privilege | Roles that would have it | Note |
| --- | --- | --- | --- | --- |
| `DELETE /api/v1/locations/{id}` | Scheme Administrator | `SYSTEM_CONFIG_UPDATE` | IMIS Administrator |  |
| `DELETE /api/v1/organisation-types/{id}` | Scheme Administrator | `SYSTEM_CONFIG_UPDATE` | IMIS Administrator |  |
| `DELETE /api/v1/organisation-units/{id}` | Scheme Administrator | `SYSTEM_CONFIG_UPDATE` | IMIS Administrator |  |
| `DELETE /api/v1/organisations/{id}` | Scheme Administrator | `ORGANIZATION_UPDATE` | IMIS Administrator |  |
| `DELETE /api/v1/relationship-types/{id}` | Scheme Administrator | `SYSTEM_CONFIG_UPDATE` | IMIS Administrator |  |
| `POST /api/v1/organisations` | any logged-in user | `ORGANIZATION_CREATE` | IMIS Administrator |  |
| `PUT /api/v1/organisations/{id}/organisation-unit` | — | `ORGANIZATION_UPDATE` | IMIS Administrator, Scheme Administrator | Both units in the caller's scope. |

## Impact by role

Routes each role could use today but not under the proposal (**loses**), and the reverse (**gains**). Public and any-logged-in-user routes are excluded because they do not change.

| Role | Loses | Gains |
| --- | --- | --- |
| Accountant | 31: Configuration (1), Dashboard & reports (5), Encounters & claims (9), Enrolment (5), Groups (7), Members (4) | — |
| Claim Administrator | 27: Configuration (1), Dashboard & reports (7), Encounters & claims (4), Enrolment (5), Groups (7), Members (3) | 6: Packages (2), Schemes, services & providers (4) |
| Claim Contributor | 25: Configuration (1), Dashboard & reports (8), Encounters & claims (1), Enrolment (5), Groups (7), Members (3) | 4: Packages (2), Schemes, services & providers (2) |
| Clerk | 32: Configuration (1), Dashboard & reports (8), Encounters & claims (10), Enrolment (5), Groups (6), Members (2) | — |
| Enrolment Officer | 21: Configuration (1), Dashboard & reports (8), Encounters & claims (9), Groups (2), Members (1) | 3: Packages (2), Schemes, services & providers (1) |
| HF Administrator | 24: Configuration (1), Dashboard & reports (7), Encounters & claims (1), Enrolment (5), Groups (7), Members (3) | 13: Packages (2), Schemes, services & providers (4), Users & roles (7) |
| IMIS Administrator | 38: Dashboard & reports (5), Encounters & claims (10), Enrolment (6), Groups (7), Members (10) | 18: Configuration (5), Schemes, services & providers (5), Users & roles (8) |
| Manager | 22: Configuration (1), Dashboard & reports (2), Encounters & claims (5), Enrolment (5), Groups (6), Members (3) | 7: Packages (2), Schemes, services & providers (5) |
| Medical Officer | 29: Configuration (1), Dashboard & reports (8), Encounters & claims (5), Enrolment (5), Groups (7), Members (3) | 6: Packages (2), Schemes, services & providers (4) |
| Offline Administrator | 42: Configuration (1), Dashboard & reports (8), Encounters & claims (10), Enrolment (6), Groups (7), Members (10) | — |
| Receptionist | 33: Configuration (1), Dashboard & reports (8), Encounters & claims (9), Enrolment (5), Groups (7), Members (3) | 6: Packages (2), Schemes, services & providers (4) |
| Scheme Administrator | 42: Configuration (6), Dashboard & reports (2), Encounters & claims (5), Enrolment (5), Groups (8), Members (4), Schemes, services & providers (4), Users & roles (8) | — |


## Routes nobody could use under the seeded grants

| Route | Privilege | Proposed owner (D5) |
| --- | --- | --- |
| `POST /api/v1/administrative-costs`, `DELETE /api/v1/administrative-costs/{id}` | `ADMIN_COST_MANAGE`\* | Accountant, Scheme Administrator |
| `DELETE /api/v1/encounters/{id}` | `CLAIM_DELETE`\* | Claim Administrator |
| `DELETE /api/v1/groups/{id}` | `GROUP_DELETE`\* | Scheme Administrator |
| `POST /api/v1/group-types`, `DELETE /api/v1/group-types/{id}` | `GROUP_TYPE_MANAGE`\* | Scheme Administrator, IMIS Administrator |
| `DELETE /api/v1/members/{id}` | `MEMBER_DEACTIVATE` | Scheme Administrator |
| `DELETE /api/v1/services/{id}` | `SERVICE_UPDATE` | Scheme Administrator |
| `DELETE /api/v1/providers/{id}` | `PROVIDER_UPDATE` | Scheme Administrator |

## Notes on the mapping

- **Packages and enrolments.** In the code, a "policy" is a **package** (`/policies`). The seed uses `PRODUCT_*` for packages and `POLICY_*` / `POLICY_MEMBER_*` for a member's enrolment, so package routes map to `PRODUCT_*` and `/policy-members` routes map to `POLICY_*`.
- **Encounters map to claims.** An encounter and its service utilisation form the claim (`CLAIM_CREATE`, `CLAIM_ITEM_CREATE`, `CLAIM_SUBMIT` / `CLAIM_STATUS_UPDATE`).
- **"Or" means any one is enough.** For example, the role list for assigning roles accepts `ROLE_VIEW` or `USER_ROLE_ASSIGN`, so HF Administrators, who can assign roles, can also load the list.
- **Organisation scope still applies.** Privileges decide *what* a user may do; the organisation checks (Phase 1) still decide *which records*.
- **Reference data stays open.** Pick-list routes (locations, nationalities, relationship, organisation and group types, the organisation register, the user's own organisation units) stay open to every logged-in user.

## Implementation

1. Migration (Tasks 31, 33): new privileges and the D1–D5 grants.
2. Every route wired to its privilege (Task 32) in `routeAccess`, replacing `handleSchemeAdmin`.
3. Route-protection test (Task 34): `server.New` panics on a route without a decision; the test checks every route fails closed and every privilege exists.
4. Frontend (Tasks 35–36): privileges from login, refresh and `/auth/me`; sections and user actions use `hasPrivilege`.
