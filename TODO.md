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
- [ ] Task 14: Take "who did this" fields from the logged-in user. `created_by`, `updated_by` and `assigned_by` come from the request body on encounters, utilisation, members, groups, policy members and roles, so actions can be recorded under someone else's name. The dashboard report also decides a member's organisation from `created_by` (`backend/internal/repository/reports/dashboard.go`).
- [x] Task 15: Add rate limiting or lockout to `POST /auth/login`, and limit its request body size (`backend/internal/handler/auth.go`).
- [ ] Task 16: Make `RequireCurrentUser` (`backend/internal/handler/soft_delete.go`) also check `is_active` and `status`. Today a deactivated user's token keeps working, and removed roles stay in effect, until the token expires (15 minutes by default).

#### Low
- [ ] Task 17: Add request body size limits (`http.MaxBytesReader`) to the JSON handlers. Only 4 handlers have one today.
- [ ] Task 18: Set `ReadTimeout` and `WriteTimeout` on the HTTP server (`backend/internal/server/server.go`).
- [ ] Task 19: Make `UpdateEncounterStatus` (`backend/internal/handler/utilization.go`) reject unknown fields and trailing content, like the other handlers.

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
