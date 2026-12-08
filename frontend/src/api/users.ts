import { getJSON } from "./client";

export type APIUser = {
 organisation_unit_id?: number;
 organisation_unit_name?: string;
  id: number;
  uuid: string;
  username: string;
  first_name?: string;
  middle_name?: string;
  last_name?: string;
  email: string;
  phone_number?: string;
  gender?: string;
  member_id?: number;
  location_id?: number;
  status: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
  roles: string[];
  role_assignments?: RoleAssignment[];
};

/** A role held at an organisation unit. */
export type RoleAssignment = { role_name: string; organisation_unit_id: number | null; organisation_unit_name?: string; role_status?: "ACTIVE" | "INACTIVE" };

export function listUsers() {
  return getJSON<APIUser[]>("/api/v1/users");
}

export type APIRole = { id: number; role_name: string; role_code?: string; description?: string; min_level?: number; max_level?: number; status?: "ACTIVE" | "INACTIVE" };
/** Inactive roles grant nothing and can't be newly assigned; roles saved before status existed count as active. */
export const roleIsActive = (role: { status?: string }) => (role.status ?? "ACTIVE") === "ACTIVE";
export function listRoles() { return getJSON<APIRole[]>("/api/v1/roles"); }

export type APIPrivilege = { id: number; privilege_code: string; privilege_name: string; description?: string };
export type RoleInput = { role_code?: string; role_name: string; description: string | null; min_level: number; max_level: number };
const json = (method: string, body: unknown) => ({ method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
export function listPrivileges() { return getJSON<APIPrivilege[]>("/api/v1/privileges"); }
export function getRolePrivileges(roleID: number) { return getJSON<{ privilege_codes: string[] }>(`/api/v1/roles/${roleID}/privileges`); }
export function createRole(input: RoleInput) { return getJSON<APIRole>("/api/v1/roles", json("POST", input)); }
export function updateRole(roleID: number, input: RoleInput) { return getJSON<APIRole>(`/api/v1/roles/${roleID}`, json("PUT", input)); }
export function setRoleStatus(roleID: number, status: "ACTIVE" | "INACTIVE") { return getJSON<APIRole>(`/api/v1/roles/${roleID}/status`, json("PUT", { status })); }
export function replaceRolePrivileges(roleID: number, codes: string[]) { return getJSON(`/api/v1/roles/${roleID}/privileges`, json("PUT", { privilege_codes: codes })); }

export type CreateUserPayload = {
  username: string; password: string; first_name: string | null; middle_name: string | null; last_name: string | null;
  email: string; phone_number: string | null; gender: string | null; status: string; is_active: boolean;
  created_by: string; role_name: string; is_primary: boolean; organisation_unit_id: number;
};

export type UpdateUserPayload = Omit<CreateUserPayload, "password" | "role_name" | "created_by" | "is_primary" | "organisation_unit_id"> & { updated_by: string; organisation_unit_id?: number };

export function createUser(payload: CreateUserPayload) {
  return getJSON<APIUser>("/api/v1/users", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) });
}

export function updateUser(uuid: string, payload: UpdateUserPayload) {
  return getJSON<APIUser>(`/api/v1/users/${uuid}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) });
}

export function assignUserRole(uuid: string, roleName: string, assignedBy: string) {
  return getJSON<{ role_name: string }>(`/api/v1/users/${uuid}/role`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ role_name: roleName, assigned_by: assignedBy }) });
}

export function replaceUserRoles(uuid: string, roles: RoleAssignment[], assignedBy: string) {
  return getJSON<{ roles: RoleAssignment[] }>(`/api/v1/users/${uuid}/roles`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ roles: roles.map(({ role_name, organisation_unit_id }) => ({ role_name, organisation_unit_id })), assigned_by: assignedBy }) });
}

export type OrganisationUnit = { id: number; org_unit_name: string; hierarchy_level: number; parent_id: number | null; selectable?: boolean };
export function listAccessibleOrganisationUnits() { return getJSON<OrganisationUnit[]>("/api/v1/organisation-units"); }

export function listSchemeOrganisationUnits() { return getJSON<OrganisationUnit[]>("/api/v1/schemes/organisation-units"); }

export type AuditEntry = { id: number; occurred_at: string; table_name: string; operation: "INSERT" | "UPDATE" | "DELETE"; record_id?: number; subject_user_id?: number; subject_role_id?: number; actor_user_id?: number; actor: string; organisation_unit_id?: number; organisation_unit_name?: string; before?: Record<string, unknown>; after?: Record<string, unknown> };
export type AuditFilter = { table?: string; actor?: string; record_id?: string; from?: string; to?: string; page?: number; page_size?: number };
export function listAuditLogs(filter: AuditFilter) {
  const query = new URLSearchParams(Object.entries(filter).filter(([, value]) => value !== undefined && value !== "").map(([key, value]) => [key, String(value)]));
  return getJSON<{ items: AuditEntry[]; total: number; page: number; page_size: number }>(`/api/v1/audit-logs?${query}`);
}
