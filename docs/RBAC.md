# Role-Based Access Control (RBAC): Current State and Gaps

This document reviews how access control works in the CBHI backend and frontend today. It covers role and privilege checks (section 2) and organisation-hierarchy scoping (section 3). It lists the gaps found and proposes how to close them.

Based on `upstream/main` at `aa2d5de`.

---

## 1. Current implementation

### 1.1 Data model (`backend/db/cbhi.sql`)

| Table            | Purpose                                                                                  | Used by code? |
| ---------------- | ---------------------------------------------------------------------------------------- | ------------- |
| `role`           | 12 seeded roles (`role_code`, `role_name`)                                               | Yes           |
| `user_role`      | Assigns roles to users, with effective dates, `is_primary` and `organization_id`         | Partly. `organization_id` is never read |
| `privilege`      | ~100 seeded privileges (`MEMBER_CREATE`, `POLICY_UPDATE`, `CLAIM_APPROVE`, …)            | **No**        |
| `role_privilege` | Maps privileges to roles, with effective dates (every role has 7–25 privileges)          | **No**        |

Seeded roles: Enrolment Officer, Manager, Accountant, Clerk, Medical Officer, **Scheme Administrator**, IMIS Administrator, Receptionist, Claim Administrator, Claim Contributor, HF Administrator, Offline Administrator.

### 1.2 Authentication and token

- `POST /api/v1/auth/login` issues a signed access token. Its claims include the user's active **role names** (`internal/service/auth.go`, `internal/service/token.go`).
- The token lifetime is set by `ACCESS_TOKEN_TTL` (default `15m`). `POST /api/v1/auth/refresh` reloads the user's active roles from the database.

### 1.3 Authorization middleware

| Middleware | Location | Behaviour |
| --- | --- | --- |
| `Authenticate` | `internal/middleware/auth.go` | Verifies the bearer token and puts the `Principal` in the request context. |
| `RequireCurrentUser` | `internal/handler/soft_delete.go` | Checks the database on each request to confirm the user is still `is_current`. |
| `RequireRoles(...)` | `internal/middleware/auth.go` | Allows the request if any **role name in the token** matches (case-insensitive). |
| `RequireMemberAccess` | `internal/middleware/member_access.go` | Limits member routes to members within the user's organisation scope. Returns 404 otherwise. |

### 1.4 Route wiring (`internal/server/server.go`)

Routes get one of only three access levels:

- `handleProtected`: any authenticated, current user.
- `handleSchemeAdmin`: requires the **Scheme Administrator** role.
- `handleMember`: any authenticated user, plus organisation scoping on the member.

### 1.5 Frontend (`frontend/src/utils/permissions.ts`)

The frontend hides five sections (`Schemes`, `Policies`, `Services`, `Users`, `Roles & Privileges`) unless the user's roles include "scheme administrator". All other UI is visible to every logged-in user.

---

## 2. Gaps

### G1. Privileges are modelled but never enforced. Severity: **High**

The `privilege` and `role_privilege` tables are seeded, but no backend or frontend code reads them. Only one role is ever checked (Scheme Administrator). In practice the system has just two tiers: *Scheme Administrator* and *everyone else*. A Receptionist, Clerk or Accountant has exactly the same API access as an Enrolment Officer or Medical Officer.

### G2. Sensitive operations only require login. Severity: **High**

The following routes use `handleProtected` or `handleMember`. Any logged-in user can call them regardless of role:

| Route | Operation | Seeded privilege that should apply |
| --- | --- | --- |
| `DELETE /api/v1/members/{id}` | Delete member | `MEMBER_DEACTIVATE` |
| `PUT /api/v1/members/{id}` | Update member | `MEMBER_UPDATE` |
| `POST /api/v1/members` | Register member | `MEMBER_CREATE` |
| `DELETE /api/v1/groups/{id}` | Delete group | `GROUP_UPDATE` (no dedicated delete privilege) |
| `POST /api/v1/groups`, `PUT /api/v1/groups/{id}` | Create / update group | `GROUP_CREATE`, `GROUP_UPDATE` |
| `POST /api/v1/group-types` | Create group type | none (configuration, should be admin) |
| `POST /api/v1/group-members`, `DELETE /api/v1/group-members/{id}` | Add / remove group member | `GROUP_MEMBER_ADD`, `GROUP_MEMBER_REMOVE` |
| `POST /api/v1/policy-members`, `PUT /api/v1/policy-members/{id}` | Enrol / update policy member | `POLICY_MEMBER_ADD` |
| `DELETE /api/v1/policy-members/{id}` | Remove policy member | `POLICY_MEMBER_REMOVE` |
| `POST /api/v1/encounters` | Start encounter | `CLAIM_CREATE` |
| `POST /api/v1/encounters/{id}/utilization` | Record service utilisation | `CLAIM_ITEM_CREATE` |
| `PATCH /api/v1/encounters/{id}/status` | Change encounter status | `CLAIM_STATUS_UPDATE` |
| `DELETE /api/v1/encounters/{id}` | Delete encounter | none (should be restricted) |
| `DELETE /api/v1/service-utilizations/{id}` | Delete utilisation | `CLAIM_ITEM_UPDATE` |
| `POST /api/v1/organisations` | Create organisation | `ORGANIZATION_CREATE` |
| `POST /api/v1/administrative-costs`, `DELETE /api/v1/administrative-costs/{id}` | Financial records | `PAYMENT_CREATE` (or a new privilege) |
| `GET /api/v1/dashboard/*` | Reports incl. premium and co-payments | `DASHBOARD_VIEW`, `REPORT_VIEW`, `FINANCIAL_REPORT_VIEW` |
| `GET /api/v1/encounters/{id}/invoice` | Download invoice | `INVOICE_VIEW` |

### G3. Role changes are not applied immediately. Severity: **Medium**

`RequireRoles` trusts the roles inside the token. `RequireCurrentUser` only checks that the account still exists, not its roles. A role that is revoked or expired (`user_role.effective_end_date`) keeps working until the token expires or is refreshed, which by default takes up to 15 minutes. If `ACCESS_TOKEN_TTL` is raised in production, the window grows with it.

### G4. Authorization matches the role display name instead of a stable code. Severity: **Medium**

The backend checks `model.RoleSchemeAdministrator = "Scheme Administrator"`. The frontend matches the string `"scheme administrator"`. Both depend on `role_name`, which is a human-readable label that an admin can edit. The stable `role_code` (`SCHEME_ADMINISTRATOR`) exists but is not used. Renaming the role would silently lock administrators out.

### G5. IMIS Administrator gets no access. Severity: **Medium**

`IMIS_ADMINISTRATOR` is described as "overall IMIS system administration and configuration", but it is not accepted anywhere. An IMIS Administrator cannot manage users, roles or schemes unless they also hold Scheme Administrator.

### G6. Organisation scoping is incomplete. Severity: **Medium**

- `user_role.organization_id` is stored (and populated for some users) but never used. Roles are effectively global.
- Organisation scoping is applied to member routes (`RequireMemberAccess`). Comments mention handler-level organisation checks for configuration routes. Encounters, encounter utilisation, invoices, groups, group members and policy members by ID have no **middleware-level** scope check. Each handler needs to be audited to confirm it limits access by organisation. Otherwise a user could act on records from another organisation by guessing IDs (IDOR).

### G7. Role administration has no safeguards. Severity: **Low–Medium**

- `PUT /api/v1/users/{uuid}/roles` lets a Scheme Administrator assign **any** role, including IMIS Administrator, and change their own roles. Nothing prevents privilege escalation or an admin removing the last administrator.
- `DELETE /api/v1/roles/{id}` exists. There is no endpoint to create or edit roles, or to manage `role_privilege`, even though the frontend has a "Roles & Privileges" section.
- Role assignments are not audit-logged beyond `assigned_by` on `user_role`.

### G8. The frontend controls access only at section level, using role names. Severity: **Low**

- `canAccessSection` hides whole sections. Individual actions (delete buttons, enrol, status changes) are shown to every user, and permission is only enforced by the API when it returns a 403.
- `/auth/me` returns roles but no privileges, so the frontend cannot show controls based on privileges.

### G9. Test coverage. Severity: **Low**

`tests/middleware/auth_test.go` and `member_access_test.go` cover the middleware on its own. No test checks that each route in `server.go` has the intended protection. A route could be wired with `handleProtected` by mistake, as several in G2 appear to be, and nothing would catch it.

---

## 3. Hierarchical (organisation-scoped) access

Users at different levels of the health system should only see data inside their part of the hierarchy. A region sees all of its districts and facilities. A district sees its subcounties and facilities. A facility sees only itself.

### 3.1 What exists today

**Hierarchy.** `organisation_unit_hierrachy` is a 7-level tree linked by `parent_id`:

| Level | Meaning                | Units | Example                              |
| ----- | ---------------------- | ----- | ------------------------------------ |
| 1     | National               | 1     | MOH - Uganda                         |
| 2     | Region                 | 15    | Acholi                               |
| 3     | District               | 146   | Abim District                        |
| 4     | District local gov.    | 178   | Abim DLG                             |
| 5     | Subcounty              | 2,206 | Abako Subcounty                      |
| 6     | Health facility        | 8,790 | Kisenyi Health Centre IV             |
| 7     | Facility sub-unit      | 96    | Kiruddu NRH - Burns Clinic           |

**User placement.** `user_organization` assigns a user to one or more units. Each assignment has `status` and effective dates.

**Scope resolution.** `internal/repository/organisation_access.go` defines recursive CTEs. They expand a user's assigned units to include **all active descendants**:

- `accessibleOrganisationUnits`: assigned units and descendants. It also gives the **whole tree** to users holding the IMIS Administrator role.
- `AssignedOrganisationHierarchy`: assigned units and descendants only, with no IMIS Administrator override.

**Where scoping is applied.** Member search and access (`member.go`, `member_access.go`), insurance cards, policies and enrolment packages, schemes, administrative costs, provider services, soft-delete checks, all dashboard reports (`repository/reports/*`), and the unit check when creating or updating a user.

**Member affiliation.** An enrolled member belongs to the organisation unit of their policy's scheme. An unenrolled member belongs to the organisation of the user who created the record (`memberAffiliation` in `member_access.go`).

### 3.2 Gaps

#### H1. Many resources are not scoped by hierarchy. Severity: **High**

These repositories and handlers have no organisation filter. Any authenticated user can list or act on records anywhere in the country, and by-ID routes are open to IDOR:

| Area | Routes | Problem |
| --- | --- | --- |
| Groups | `GET/POST /groups`, `PUT/DELETE /groups/{id}` | `GroupRepository.List` returns every group nationwide. Update and delete do not check ownership. |
| Group members | `POST /group-members`, `DELETE /group-members/{id}` | No scope check. |
| Encounters / claims | `POST /encounters`, `/encounters/{id}/utilization`, `/encounters/{id}/services`, `/encounters/{id}/status`, `/encounters/{id}/invoice`, `DELETE /encounters/{id}`, `DELETE /service-utilizations/{id}` | By-ID routes do not check that the encounter belongs to the caller's facility or hierarchy. |
| Policy members | `POST/PUT/DELETE /policy-members`, `GET /policies/{id}/principal-members` | No scope check on the policy member or the policy. |
| Users | `GET /users` | `UserRepository.List` returns all users, so a regional Scheme Administrator sees national staff. |
| Organisations, group types, locations | `GET/POST /organisations`, `GET/POST /group-types`, `GET /locations` | Not scoped. |

#### H2. Two scope definitions disagree. Severity: **Medium**

`accessibleOrganisationUnits` grants national scope to IMIS Administrators. `AssignedOrganisationHierarchy`, which members and reports use, does not. A facility-posted IMIS Administrator therefore sees the whole country on some endpoints and only their facility on others. Both also detect the role by `role_name` instead of `role_code` (see G4).

#### H3. Roles and organisation scope are independent. Severity: **Medium**

Roles are global (`user_role`) and location is separate (`user_organization`). A user cannot be, for example, *Manager for Acholi* but *Enrolment Officer only at one facility*. The `user_role.organization_id` column exists for this purpose but is never read.

#### H4. No link between role and hierarchy level. Severity: **Medium**

Nothing prevents giving facility-only roles (Receptionist) at national level, or administrative roles (Scheme Administrator, IMIS Administrator) to facility users. In the development seed, a facility-level user holds all 12 roles, including IMIS Administrator, which silently gives them national scope.

#### H5. Unenrolled members are placed by their creator's username. Severity: **Medium**

Unenrolled members are scoped through `member.created_by = "user".username` and that user's *current* organisation. If the creator moves facility, their unenrolled members move with them. If the creator is deleted, the members are visible only to national users. Members have no stored owning unit.

#### H6. Client-supplied audit identity. Severity: **Low–Medium**

`POST /encounters` takes `created_by` from the request body instead of the authenticated principal, so audit records can be forged.

#### H7. Scoping is opt-in per query. Severity: **Low**

Every repository must remember to prepend the scope CTE and join `accessible`. Nothing enforces this, which is how H1 happened.

### 3.3 Proposed design

1. **Scoped role assignments.** Each `user_role` row carries an organisation unit (for example *Manager @ Acholi* or *Receptionist @ Kisenyi HC IV*). An authorization check becomes: *the user holds privilege P through an assignment at the record's owning unit or one of its ancestors.*
2. **One scope primitive.** Provide a single `accessible_units(user_id, privilege_code)` SQL function or Go helper that every repository uses. Add a test that fails when a data query on a scoped table skips it.
3. **Owning unit on every scoped record.** Add `organisation_unit_id` to `member`, `group`, `encounter`, `policy_member`, etc., and backfill it using today's rules (scheme unit for enrolled members, creator's unit otherwise). Scope checks become simple joins, and H5 goes away.
4. **Role level constraints.** Add `min_level` / `max_level` to `role` (for example Receptionist only at levels 6–7) and enforce them when roles are assigned.
5. **National access through the tree.** Grant national scope by assigning a role at *MOH - Uganda* (level 1) instead of special-casing a role name. This removes H2.
6. **Fast ancestry checks.** At ~11k units the recursive CTE is acceptable, but every request will check scope. A materialised `path` (`ltree`) or closure table turns "is X under Y" into an indexed lookup.
7. **Read-down / write-down policy (decided).** Read and write access both reach the unit a role is assigned at and every unit below it, but only through a role that grants the privilege the action needs. A district manager without `MEMBER_UPDATE` can read members below them but change none. See section 5.

---

## 4. Recommendations

1. **Add privilege-based middleware.** Use `RequirePrivilege(codes ...string)`, which resolves `user_role → role_privilege → privilege` and respects effective dates on both join tables. Load privileges per request, or cache them briefly by user ID, so revocation takes effect immediately (fixes G1, G3).
2. **Map every route to a privilege** in `server.go`, starting with the table in G2. Add privileges that are missing (for example `ENCOUNTER_DELETE`, `ADMIN_COST_MANAGE`, `GROUP_TYPE_MANAGE`) through a migration (fixes G2).
3. **Use `role_code` everywhere** instead of `role_name`. Replace `RoleSchemeAdministrator` with the code (fixes G4).
4. **Decide what IMIS Administrator can do.** Either make it a superuser or seed its privileges in `role_privilege` (fixes G5).
5. **Make organisation scoping consistent.** Add scope middleware (or audited handler checks) for encounters, groups, policy members and invoices. Decide whether `user_role.organization_id` should limit a role to one organisation (fixes G6).
6. **Protect role administration.** Prevent self-escalation, only allow granting privileges the assigning user already holds, protect the last administrator, and write an audit log (fixes G7).
7. **Expose privileges from `/auth/me`.** Add a `hasPrivilege()` helper in the frontend and use it to show or hide individual actions (fixes G8).
8. **Add a route-protection test.** It should list every registered route and its required privilege, and fail when a new route has no explicit decision (fixes G9).

---

## 5. Status

Everything in sections 2–4 is implemented. This table records where each gap was closed and the decisions taken.

| Gap | How it is closed |
|---|---|
| G1, G3 | `RequirePrivilege` loads privileges through `user_role → role_privilege → privilege` on every request, honouring effective dates, so revocation applies on the next request. |
| G2, G9 | Every route has an entry in `routeAccess` (`internal/server/server.go`); `tests/server/access_test.go` fails when a route has no decision or names a privilege that does not exist. |
| G4 | Authorization uses `role_code`; login, refresh and `/auth/me` return codes and privileges. |
| G5 | IMIS Administrator is a system administrator, not a superuser (D2 in `RBAC-PRIVILEGES.md`); national reach comes from its assignment at MOH - Uganda. |
| G6, H1, H2, H7 | One scope primitive, `repository.AccessibleUnits(ctx)`, built from role assignments and the route's privileges. Members, enrolments, encounters (by ID and on start), groups, group memberships, organisations, users, administrative costs, insurance cards, reports and soft deletes all use it. |
| G7 | You can only grant roles whose privileges you hold at that unit, only change users whose privileges you all hold, never change your own roles or deactivate yourself, and never remove the last Scheme or IMIS Administrator. Role, unit and role-privilege changes are written to the append-only `access_audit_log`. |
| G8 | The frontend shows sections and actions with `hasPrivilege()`. |
| H3 | Roles are held at an organisation unit (`user_role.organisation_unit_id`). |
| H4 | Roles carry `min_level`/`max_level` (1 national … 7 clinic). A role newly given outside its range is refused; existing assignments are kept. Defaults: IMIS Administrator 1; Scheme Administrator, Manager, Accountant, Claim Administrator, Offline Administrator 1–6; HF Administrator 5–7; Enrolment Officer, Clerk 3–7; Receptionist, Medical Officer, Claim Contributor 6–7. |
| H5 | Members, enrolments, encounters, utilisation, groups and organisations store their owning unit. |
| H6 | `created_by`, `updated_by` and `assigned_by` come from the token. |

**Decisions**

- **Write policy:** writes flow down like reads, through the write privilege (see design step 7). `TestWritesFlowDownThroughTheWritePrivilege` proves it.
- **Role management:** `POST /roles`, `PUT /roles/{id}`, `GET /privileges`, `GET` and `PUT /roles/{id}/privileges`. Changes need `ROLE_CREATE`, `ROLE_UPDATE` or `PRIVILEGE_ASSIGN` held at the national unit, because a role applies wherever it is assigned, and a privilege can only be added by someone who holds it there. The Roles & Privileges page uses these.
- **Role status:** roles are switched on and off with `role.status` (`ACTIVE`/`INACTIVE`) rather than retired, through `PUT /roles/{id}/status` (`ROLE_UPDATE` at the national unit) or the Roles & Privileges page. An inactive role grants no privileges or scope and can't be newly assigned; users keep their assignments, so activating it again restores them. Switching off a role is refused if it would leave no active administrator.
- **#82 (two roles):** its migration `20261201000004` retired every role except `SCHEME_ADMINISTRATOR` and `SCHEME_USER` and replaced each user's assignments with one of them. `20261204220000` reverses that: the standard roles come back and each user's earlier assignments are restored. `20261204230000` creates `SCHEME_USER` where it is missing and makes it an active day-to-day role: member search, view, create and update; eligibility checks; enrolment (enrol, update, view packages); groups (view, create, update, add and remove members); encounters and claims (view, start, record and correct services, submit); viewing packages, schemes, services and providers; dashboard; documents. It deletes nothing and has no payments, invoices, premiums or waivers, claim approval, user or role management, scheme or package set-up, reports or audit log.
- **Waived premiums:** need `PREMIUM_WAIVE` at the package's scheme and a reason, kept on the invoice.
- **Hierarchy performance:** measured on 11,432 units. An index on `parent_id` cut a facility user's scope from 2.2 ms to 0.13 ms and national scope from 22 ms to 15 ms. A stored ancestry path (ltree or closure table) was not adopted: national scope is every unit either way, and scoped queries need that set.
- **Verification:** `TestHierarchyAccessMatrix` builds national → region → district → facility plus a second region, with a user at each level, and checks list, by-ID, write scope and delete for every scoped resource.

