const restrictedSections = new Set(["Schemes", "Policies", "Services", "Users", "Roles & Privileges", "Audit Logs"]);

/** Stable role codes carried in the access token. Display names are not used for authorization. */
export const ROLE_SCHEME_ADMINISTRATOR = "SCHEME_ADMINISTRATOR";
export const ROLE_SCHEME_USER = "SCHEME_USER";

function hasRole(roles: readonly string[], code: string) {
  return roles.some((role) => role.trim().toUpperCase() === code);
}

export function isSchemeAdministrator(roles: readonly string[] = []) {
  return hasRole(roles, ROLE_SCHEME_ADMINISTRATOR);
}

export function hasPrivilege(privileges: readonly string[] = [], code: string) {
  return privileges.some((privilege) => privilege.trim().toUpperCase() === code);
}

// The privileges each section's page loads with; any one is enough. Other sections need only a role.
const sectionPrivileges: Record<string, string[]> = {
  Members: ["MEMBER_SEARCH"], Groups: ["GROUP_VIEW"], "Administrative costs": ["FINANCIAL_REPORT_VIEW", "ADMIN_COST_MANAGE"],
  Schemes: ["SCHEME_VIEW"], Policies: ["PRODUCT_VIEW"], Services: ["PROVIDER_VIEW"],
  Users: ["USER_VIEW"], "Roles & Privileges": ["ROLE_VIEW"], "Audit Logs": ["AUDIT_LOG_VIEW"],
};

/** Whether the user may open a section. Without privileges (a session saved before they were sent), the role decides. */
export function canAccessSection(section: string, roles: readonly string[] = [], privileges?: readonly string[]) {
  const signedInWithRole = isSchemeAdministrator(roles) || hasRole(roles, ROLE_SCHEME_USER);
  if (!privileges) return isSchemeAdministrator(roles) || (!restrictedSections.has(section) && signedInWithRole);
  const needed = sectionPrivileges[section];
  return signedInWithRole && (!needed || needed.some((code) => hasPrivilege(privileges, code)));
}

export function roleLabel(code: string) {
  if (hasRole([code], ROLE_SCHEME_ADMINISTRATOR)) return "Scheme Administrator";
  if (hasRole([code], ROLE_SCHEME_USER)) return "Scheme User";
  return code;
}
