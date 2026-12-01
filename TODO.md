## CBHF Project tasks
### Database Tasks
- [ ] Task 1: Add Insurance Product to Scheme table
- [ ] Task 2: Add Insurance Product to Product table

### API Tasks
- [ ] Task 3: Create a principal member and dependent member API endpoint
- [ ] Task 4: Revise Policy to Package 
- 

### Backend Tasks
- [ ] Task 5: The scheme code, should carry along with the organisation code
- [ ] Task 6: The member number should be unique across the scheme and organisation code
- [ ] Task 7: Highlight, registration details on failure of registration

### Backend Security Tasks
Findings from a review of the backend on 2026-11-20.

#### High: access to records outside the user's organisation
- [ ] Task 8: Scope encounter-by-ID routes to the caller's organisation. `GET /encounters/{id}/invoice`, `GET /encounters/{id}/utilization`, `GET /encounters/{id}/services`, `POST /encounters/{id}/utilization` and `PATCH /encounters/{id}/status` look records up by ID only (`backend/internal/repository/utilization.go`). Add a `CanAccessEncounter(userID, encounterID)` check and wrap these routes with it, like `handleMember` in `backend/internal/server/server.go`.
- [ ] Task 9: Check the member's organisation in `POST /encounters`. `Start` in `backend/internal/repository/encounter.go` finds the member by number only.
- [ ] Task 10: Restrict group deletion. The `"groups"` rule in `backend/internal/repository/soft_delete.go` is `TRUE`, and `DELETE /groups/{id}` only requires login. Scope it and make it admin-only.
- [ ] Task 11: Scope `PUT /groups/{id}` and `GET /groups` to the caller's organisation (`backend/internal/repository/group.go`).
- [ ] Task 12: Scope `PUT /policy-members/{id}` and `GET /policies/{id}/principal-members` to the caller's organisation (`backend/internal/repository/policy_member.go`).
- [ ] Task 13: Limit user and role management to the admin's own organisation. `PUT /users/{uuid}/role`, `PUT /users/{uuid}/roles` and `GET /users` don't check the target user's organisation. `PUT /users/{uuid}` only checks when the organisation is being changed (`backend/internal/handler/user.go`).

#### Medium
- [x] Task 14: Take "who did this" fields from the logged-in user. `created_by`, `updated_by` and `assigned_by` come from the request body on encounters, utilisation, members, groups, policy members and roles, so actions can be recorded under someone else's name. The dashboard report also decides a member's organisation from `created_by` (`backend/internal/repository/reports/dashboard.go`).
- [x] Task 15: Add rate limiting or lockout to `POST /auth/login`, and limit its request body size (`backend/internal/handler/auth.go`).
- [x] Task 16: Make `RequireCurrentUser` (`backend/internal/handler/soft_delete.go`) also check `is_active` and `status`. Today a deactivated user's token keeps working, and removed roles stay in effect, until the token expires (15 minutes by default).

#### Low
- [x] Task 17: Add request body size limits (`http.MaxBytesReader`) to the JSON handlers. Only 4 handlers have one today.
- [x] Task 18: Set `ReadTimeout` and `WriteTimeout` on the HTTP server (`backend/internal/server/server.go`).
- [x] Task 19: Make `UpdateEncounterStatus` (`backend/internal/handler/utilization.go`) reject unknown fields and trailing content, like the other handlers.

#### Follow-up
- [x] Task 20: Review group-member assignment (`POST /group-members`) and policy-member enrolment (`POST /policy-members`) in depth. They only got a light look in this review.

#### Findings from Task 20 (2026-12-01)
Numbered from 51 to avoid clashing with the RBAC plan (Tasks 21–50, PR #32).

`POST /group-members` (`backend/internal/handler/group_member.go`, `backend/internal/repository/group_member.go`):
- [ ] Task 51 (High): Scope group-member creation to the caller's organisation. Neither the group nor the member is checked, so any logged-in user can add any member to any group nationwide. Deleting a group membership is already scoped (`memberDeleteScope` in `soft_delete.go`); creating one is not.
- [ ] Task 52 (High, confirmed bug): Fix operator precedence in the member lookup in `GroupMemberRepository.Assign`: `is_current=TRUE AND id = $1 OR ($1 <= 0 AND number = $2)`. A lookup by member number skips `is_current`, so soft-deleted members can be added to groups, and when old and current rows share a number an arbitrary one is picked. Verified against the seed data. Wrap the `OR` in parentheses.
- [ ] Task 53 (Medium): Reject inactive groups and inactive or deceased members when assigning.
- [ ] Task 54 (Medium): Decide whether a member may belong to more than one current group. Today only `(group_id, member_id, join_date)` is unique, so a member can hold several current memberships, while member updates (`member_details.go`) assume there is only one.
- [ ] Task 55 (Low): Stop trusting `is_current` from the client, and reject an `exit_date` in the past on a current membership.

`POST /policy-members` (`backend/internal/handler/policy_member.go`, `backend/internal/repository/policy_member.go`, `backend/internal/repository/enrollment_payment.go`):
- [ ] Task 56 (High): Check that the caller can access the member, not just the package. Any user can enrol any member nationwide into their own package. Member access follows enrolment, and the creator-organisation fallback stops applying once any current enrolment exists (`memberAffiliation` in `member_access.go`), so this moves the member out of their original organisation's view and into the enroller's. It also assigns them a member number from the enroller's scheme.
- [ ] Task 57 (High, financial): Compute the amount payable on the server. `total_amount_payable` comes from the client and becomes the invoice amount, and it is never compared with `policy_premium.premium_amount`. A user can enter a total of 1 and mark it `PAID` for full cover. The frontend lets the user type the total (`EnrollmentPaymentFields.tsx`). Needs the business formula (premium per principal, per dependant, or per frequency period).
- [ ] Task 58 (High, financial): Enforce the package's `max_dependants`. `ErrTooManyCoveredDependants` is declared but never returned, so `dependants_covered` can be any number.
- [ ] Task 59 (Medium): Count dependant enrolments against the principal's `dependants_covered`. Today a principal can have any number of dependants enrolled under them.
- [ ] Task 60 (Medium): Restrict `WAIVED` payments to a privilege (for example `PAYMENT_REVERSE` or a new `PREMIUM_WAIVE`), require a reason, and audit it. Today any user can waive a premium, which leaves a zero balance.
- [ ] Task 61 (Medium): Stop accepting any client `effective_date`. Package creation already ignores client dates; enrolment allows back-dating, which extends cover into the past and selects whichever premium row was in force on that date, including an older, cheaper one.
- [ ] Task 62 (Medium): Validate or derive enrolment `status`. It is free text saved as sent, and eligibility treats `LOWER(status)='active'` as covered even when the premium is `UNPAID`.
- [ ] Task 63 (Low): When enrolling a dependant, require the principal's enrolment to be active and unexpired, and keep the dependant's dates within the principal's.
- [ ] Task 64 (Low): Return 404 instead of 500 when the member is not current. The insert succeeds and the later `UPDATE member ... RETURNING` finds no row; the transaction rolls back, so no data is damaged.
- [ ] Task 65 (Low): Reject enrolment of deceased or inactive members.

### RBAC and Hierarchy Tasks
Plan for closing the gaps in [docs/RBAC.md](docs/RBAC.md). Gap IDs (G1–G9, H1–H7) refer to that document. Do the phases in order: each one builds on the one before it. Existing tasks above are referenced, not repeated.

#### Phase 0: Quick fixes (no schema changes)
- [ ] Task 21: Match roles by `role_code` instead of `role_name`. Return role codes from login, refresh and `/auth/me`. Replace `model.RoleSchemeAdministrator` with the code `SCHEME_ADMINISTRATOR`. Update `frontend/src/utils/permissions.ts` and the `'imis administrator'` match in `backend/internal/repository/organisation_access.go`. (G4, H2)
- [ ] Task 22: Use one scope CTE. Merge `accessibleOrganisationUnits` and `AssignedOrganisationHierarchy` (`backend/internal/repository/organisation_access.go`) into one definition, with a single agreed rule for IMIS Administrator, and use it everywhere. (H2)
- [ ] Task 23: Do Task 14 (take `created_by` / `updated_by` / `assigned_by` from the logged-in user), starting with `POST /encounters`. (H6)
- [ ] Task 24: Do Task 16, and also reload the user's active roles in `RequireCurrentUser` so a revoked role stops working on the next request instead of when the token expires. (G3)

#### Phase 1: Close the open scoping holes with the current model
- [ ] Task 25: Do Tasks 8–13 (encounters, groups, policy members, users). Each one should use the single scope CTE from Task 22. (H1)
- [ ] Task 26: Scope `DELETE /group-members/{id}`, `DELETE /policy-members/{id}`, `DELETE /encounters/{id}` and `DELETE /service-utilizations/{id}` through their parent record's organisation in `backend/internal/repository/soft_delete.go`. (H1)
- [ ] Task 27: Scope `GET/POST /organisations` and `GET /group-types` to the caller's hierarchy. Make `POST /group-types` admin-only. (H1, G2)
- [ ] Task 28: Do Task 20 (in-depth review of `POST /group-members` and `POST /policy-members`) and add scope checks for whatever it finds. (H1)

#### Phase 2: Privilege-based authorization
- [ ] Task 29: Add a repository method that returns a user's active privilege codes through `user_role → role_privilege → privilege`, respecting effective dates on both join tables and `role.is_current`. (G1)
- [ ] Task 30: Add `middleware.RequirePrivilege(codes ...string)`. Load privileges per request, or cache them by user ID for a short time, so revocation applies immediately. Add unit tests for allow, deny, expired assignment and expired role-privilege. (G1, G3)
- [ ] Task 31: Write a migration that adds any missing privileges (for example `ENCOUNTER_DELETE`, `ADMIN_COST_MANAGE`, `GROUP_TYPE_MANAGE`, `GROUP_DELETE`) and grants them to the right roles in `role_privilege`. (G2)
- [ ] Task 32: Assign a privilege to every route in `backend/internal/server/server.go`, following the table in docs/RBAC.md G2. Replace `handleSchemeAdmin` with per-route privileges. (G1, G2)
- [ ] Task 33: Decide what IMIS Administrator can do (superuser, or an explicit set of privileges) and seed `role_privilege` to match. (G5)
- [ ] Task 34: Add a route-protection test that lists every registered route and its required privilege. It should fail when a new route has no explicit decision, including routes deliberately left public. (G9)

#### Phase 3: Frontend permissions
- [ ] Task 35: Return the user's privilege codes from `GET /auth/me` and from login and refresh responses. (G8)
- [ ] Task 36: Replace `isSchemeAdministrator` and `canAccessSection` with `hasPrivilege(code)` in `frontend/src/utils/permissions.ts`. Use it to hide or disable individual actions (delete, enrol, status changes, etc.), not just whole sections. Update `frontend/tests/permissions.test.tsx`. (G8)

#### Phase 4: Roles assigned per organisation unit
- [ ] Task 37: Write a migration that makes each role assignment carry an organisation unit. Either use `user_role.organization_id` pointing at `organisation_unit_hierrachy`, or add `user_role.organisation_unit_id`. Backfill each existing assignment from the user's primary `user_organization` unit. (H3)
- [ ] Task 38: Change the privilege check so that a user holds privilege P for a record only through an assignment at the record's owning unit or one of its ancestors. Add `accessible_units(user_id, privilege_code)` as the single scope primitive (a SQL function or Go helper) and move all scoped repositories to it. (H3, H7)
- [ ] Task 39: Grant national scope by assigning a role at *MOH - Uganda* (level 1). Remove the IMIS Administrator role-name special case. (H2, G5)
- [ ] Task 40: Update the user and role management API and UI to assign *role @ organisation unit* pairs. (H3)

#### Phase 5: Owning unit on records
- [ ] Task 41: Write a migration that adds `organisation_unit_id` to `member`, `group`, `encounter`, `policy_member` and `service_utilization` (plus any other scoped table). Backfill it with today's rules: the scheme's unit for enrolled members, the creator's unit otherwise, and the parent record's unit for child tables. Add indexes. (H5)
- [ ] Task 42: Set the owning unit when records are created, from the acting user's assignment or the selected facility. Replace the `created_by = username` member affiliation in `backend/internal/repository/member_access.go` and `backend/internal/repository/reports/dashboard.go` with the stored column. (H5)
- [ ] Task 43: Simplify scoped queries and reports to join on the owning unit. (H5, H7)

#### Phase 6: Policy rules and safeguards
- [ ] Task 44: Add `min_level` / `max_level` to `role`, seed sensible values (for example Receptionist 6–7, Scheme Administrator 2–4, IMIS Administrator 1), and reject assignments outside that range. (H4)
- [ ] Task 45: Decide and implement the write policy: read access flows down the tree, and write access applies only at the user's own level (or whatever is agreed). Express it through the privilege check from Task 38. (H3)
- [ ] Task 46: Prevent role escalation. A user may only grant roles whose privileges they already hold, within units they can access. Block changes to your own roles and removal of the last administrator. (G7)
- [ ] Task 47: Add endpoints to create and update roles and manage `role_privilege`, behind `ROLE_CREATE` / `ROLE_UPDATE` / `PRIVILEGE_ASSIGN`, to back the "Roles & Privileges" UI. (G7)
- [ ] Task 48: Write an audit log entry for every role assignment, unit assignment and role-privilege change: who, what, when, and before/after values. (G7)

#### Phase 7: Performance and verification
- [ ] Task 49: Store each unit's ancestry (an `ltree` path or a closure table) on `organisation_unit_hierrachy`, keep it up to date when units change, and use it for "is X under Y" checks instead of the recursive CTE. Measure the difference first. (Design step 6)
- [ ] Task 50: Add integration tests with a fixture tree (national → region → district → facility) and one user at each level. Assert what each user can list, read, write and delete for every scoped resource, including IDOR attempts on by-ID routes. (H1, H7, G9)
