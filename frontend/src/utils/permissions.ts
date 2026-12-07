/** Privileges each restricted section needs (any one is enough), matching the API routes it calls. Other sections are open. */
const sectionPrivileges: Record<string, readonly string[]> = {
  Members: ["MEMBER_SEARCH"],
  Groups: ["GROUP_VIEW"],
  "Administrative costs": ["FINANCIAL_REPORT_VIEW", "ADMIN_COST_MANAGE"],
  Schemes: ["SCHEME_VIEW"],
  Services: ["PROVIDER_VIEW"],
  Policies: ["PRODUCT_VIEW"],
  Users: ["USER_VIEW"],
  "Roles & Privileges": ["ROLE_VIEW"],
  "Audit Logs": ["AUDIT_LOG_VIEW"],
};

/** True when the user holds any of codes. Privileges come from login, refresh and /auth/me. */
export function hasPrivilege(privileges: readonly string[] = [], ...codes: string[]) {
  const held = new Set(privileges.map((code) => code.trim().toUpperCase()));
  return codes.some((code) => held.has(code.toUpperCase()));
}

export function canAccessSection(section: string, privileges: readonly string[] = []) {
  const required = sectionPrivileges[section];
  return !required || hasPrivilege(privileges, ...required);
}
