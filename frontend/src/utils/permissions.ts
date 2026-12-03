const restrictedSections = new Set(["Schemes", "Policies", "Services", "Users", "Roles & Privileges"]);

/** Stable role codes carried in the access token. Display names are not used for authorization. */
export const ROLE_SCHEME_ADMINISTRATOR = "SCHEME_ADMINISTRATOR";

function hasRole(roles: readonly string[], code: string) {
  return roles.some((role) => role.trim().toUpperCase() === code);
}

export function isSchemeAdministrator(roles: readonly string[] = []) {
  return hasRole(roles, ROLE_SCHEME_ADMINISTRATOR);
}

export function canAccessSection(section: string, roles: readonly string[] = []) {
  return !restrictedSections.has(section) || isSchemeAdministrator(roles);
}
