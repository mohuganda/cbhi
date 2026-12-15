# CBHF API inventory

The development server uses `http://localhost:8080`. Paths below include the full prefix. All protected routes require `Authorization: Bearer <access_token>`. Handlers may enforce additional permissions.

Source [Go router](../backend/internal/server/server.go). The group premium action accepts `payments`.

## Public

| Method | Path |
|---|---|
| POST | `/api/v1/auth/login` |
| GET | `/health` |

## Authenticated

| Method | Path |
|---|---|
| GET | `/api/v1/administrative-costs` |
| POST | `/api/v1/administrative-costs` |
| DELETE | `/api/v1/administrative-costs/{id}` |
| GET | `/api/v1/auth/me` |
| POST | `/api/v1/auth/password` |
| POST | `/api/v1/auth/refresh` |
| GET | `/api/v1/dashboard` |
| GET | `/api/v1/dashboard/co-payments` |
| GET | `/api/v1/dashboard/membership` |
| GET | `/api/v1/dashboard/premium-payments` |
| GET | `/api/v1/dashboard/service-utilization` |
| POST | `/api/v1/encounters` |
| DELETE | `/api/v1/encounters/{id}` |
| GET | `/api/v1/encounters/{id}/invoice` |
| GET | `/api/v1/encounters/{id}/services` |
| PATCH | `/api/v1/encounters/{id}/status` |
| GET | `/api/v1/encounters/{id}/utilization` |
| POST | `/api/v1/encounters/{id}/utilization` |
| GET | `/api/v1/enrollment-packages` |
| GET | `/api/v1/enrollment-packages/{id}/premium` |
| GET | `/api/v1/group-enrollments/{id}/premium` |
| POST | `/api/v1/group-enrollments/{id}/premium` |
| POST | `/api/v1/group-enrollments/{id}/premium/payments` |
| POST | `/api/v1/group-members` |
| DELETE | `/api/v1/group-members/{id}` |
| POST | `/api/v1/group-types` |
| GET | `/api/v1/group-types` |
| POST | `/api/v1/groups` |
| GET | `/api/v1/groups` |
| PUT | `/api/v1/groups/{id}` |
| DELETE | `/api/v1/groups/{id}` |
| GET | `/api/v1/locations` |
| POST | `/api/v1/members` |
| GET | `/api/v1/members` |
| DELETE | `/api/v1/members/{id}` |
| GET | `/api/v1/nationalities` |
| GET | `/api/v1/organisation-types` |
| GET | `/api/v1/organisation-units` |
| GET | `/api/v1/organisations` |
| POST | `/api/v1/organisations` |
| GET | `/api/v1/policies/{id}/principal-members` |
| POST | `/api/v1/policy-members` |
| PUT | `/api/v1/policy-members/{id}` |
| DELETE | `/api/v1/policy-members/{id}` |
| GET | `/api/v1/relationship-types` |
| DELETE | `/api/v1/service-utilizations/{id}` |
| GET | `/api/v1/status` |

## Authenticated with member access

| Method | Path |
|---|---|
| GET | `/api/v1/eligibility/members/{member_number}` |
| GET | `/api/v1/encounters/members/{member_number}/current` |
| GET | `/api/v1/encounters/members/{member_number}/history` |
| GET | `/api/v1/members/{id}` |
| PUT | `/api/v1/members/{id}` |
| GET | `/api/v1/members/{id}/dependants` |
| GET | `/api/v1/members/{id}/insurance-card` |
| GET | `/api/v1/members/{id}/policy-enrollments` |
| GET | `/api/v1/members/{id}/registration-details` |

## Scheme administrator

| Method | Path |
|---|---|
| GET | `/api/v1/audit-logs` |
| DELETE | `/api/v1/group-types/{id}` |
| DELETE | `/api/v1/locations/{id}` |
| DELETE | `/api/v1/organisation-types/{id}` |
| DELETE | `/api/v1/organisation-units/{id}` |
| DELETE | `/api/v1/organisations/{id}` |
| GET | `/api/v1/policies` |
| POST | `/api/v1/policies` |
| GET | `/api/v1/policies/{id}` |
| PUT | `/api/v1/policies/{id}` |
| DELETE | `/api/v1/policies/{id}` |
| DELETE | `/api/v1/policy-premiums/{id}` |
| DELETE | `/api/v1/policy-services/{id}` |
| GET | `/api/v1/provider-services` |
| POST | `/api/v1/provider-services` |
| DELETE | `/api/v1/provider-services/{id}` |
| GET | `/api/v1/providers` |
| DELETE | `/api/v1/providers/{id}` |
| DELETE | `/api/v1/relationship-types/{id}` |
| GET | `/api/v1/roles` |
| GET | `/api/v1/schemes` |
| POST | `/api/v1/schemes` |
| GET | `/api/v1/schemes/organisation-units` |
| GET | `/api/v1/schemes/organisation-units/{id}/services` |
| PUT | `/api/v1/schemes/{id}` |
| DELETE | `/api/v1/schemes/{id}` |
| GET | `/api/v1/schemes/{id}/services` |
| GET | `/api/v1/services` |
| DELETE | `/api/v1/services/{id}` |
| POST | `/api/v1/users` |
| GET | `/api/v1/users` |
| PUT | `/api/v1/users/{uuid}` |
| DELETE | `/api/v1/users/{uuid}` |
| POST | `/api/v1/users/{uuid}/password-reset` |
| PUT | `/api/v1/users/{uuid}/role` |
| PUT | `/api/v1/users/{uuid}/roles` |

