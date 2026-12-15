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

// Any assigned role, including ones made in Roles & Privileges, works like Scheme User until privileges are enforced.
export function canAccessSection(section: string, roles: readonly string[] = []) {
  return isSchemeAdministrator(roles) || (!restrictedSections.has(section) && roles.some((role) => role.trim() !== ""));
}

export function roleLabel(code: string) {
  if (hasRole([code], ROLE_SCHEME_ADMINISTRATOR)) return "Scheme Administrator";
  if (hasRole([code], ROLE_SCHEME_USER)) return "Scheme User";
  // Roles made in Roles & Privileges: DATA_CLERK reads as "Data Clerk".
  return code.trim().toLowerCase().split("_").filter(Boolean).map((word) => word.charAt(0).toUpperCase() + word.slice(1)).join(" ");
}
