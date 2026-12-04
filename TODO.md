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
- [ ] Task 18: Set `ReadTimeout` and `WriteTimeout` on the HTTP server (`backend/internal/server/server.go`).
- [ ] Task 19: Make `UpdateEncounterStatus` (`backend/internal/handler/utilization.go`) reject unknown fields and trailing content, like the other handlers.

#### Follow-up
- [ ] Task 20: Review group-member assignment (`POST /group-members`) and policy-member enrolment (`POST /policy-members`) in depth. They only got a light look in this review.
