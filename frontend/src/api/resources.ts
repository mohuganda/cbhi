import type { GroupEnrollmentInput } from "../types/api";
import { deleteRecord } from "./delete";
import { getJSON } from "./client";
import { listLocationPage } from "./locations";

export type CurrentGroupMembership = {
  id: number; inherited: boolean; group_id: number; group_name: string; group_number: string; member_role: string | null;
  membership_number: string | null; join_date: string; exit_date: string | null;
};
export type MemberRecord = { id: number; number: string; national_id_number?: string; first_name: string; last_name: string; gender?: string; nationality?: string; relationship_to_principal?: string; policy_member_id?: number; is_principal?: boolean; date_of_birth: string; deceased?: boolean; date_of_death?: string; primary_phone_number?: string; alternate_phone_number?: string; email?: string; occupation?: string; level_of_education?: string; photo_url?: string; biometric_id?: string; status: string; is_current?: boolean; group_name?: string; group_membership?: CurrentGroupMembership; scheme_name?: string; organisation_name?: string };
export type GroupRecord = {
  enrollment?: GroupEnrollmentInput & {
    id: number;
    package_name?: string;
    total_premium_amount?: number;
    amount_paid?: number;
    paid_as_of?: string;
  };
  total_members?: number | null;
  male_members?: number | null;
  female_members?: number | null;
 id: number; group_number: string; facility_group_number: string; group_name: string; organisation_unit_id?: number; facility_name?: string; group_type_id: number; registration_date?: string; registration_number?: string; phone_number?: string; email?: string; status: string; is_current: boolean; address?: { country?: string; sub_region?: string; district?: string; county?: string; subcounty?: string; parish?: string; village?: string } };
export type OrganisationRecord = { id: number; code: string; name: string; type_id: number; type_name: string; parent?: number; location?: number; registration_number?: string; tax_identification_number?: string; phone_number?: string; email?: string; registration_date?: string; created_by?: string; created_at?: string };
export type OrganisationType = { id: number; code: string; name: string };
export type SchemeRecord = { id: number; scheme_code: string; name: string; scheme_type: string; description?: string; registration_number?: string; start_date?: string; end_date?: string; status: string; is_active: boolean; organisation_id: number; organisation_name: string };
export type PolicyRecord = { premiums?: { premium_amount: number; payment_frequency: string; max_dependants?: number }[]; id: number; policy_code: string; name: string; description?: string; scheme_id: number; scheme_name: string; effective_date: string; expiry_date?: string; status: string };
export type RelationshipTypeRecord = { id: number; code: string; description: string; status: string };
export type PrincipalPolicyMember = { group_enrollment_id?: number; policy_member_id: number; member_id: number; member_number: string; member_name: string };
export type PolicyEnrollmentRecord = { group_enrollment_id?: number; dependants_covered: number; id: number; member_id: number; relationship_type?: number; principal_policy_member_id?: number; is_principal: boolean; effective_date: string; expiry_date?: string; status: string; policy_id: number; policy_code: string; scheme_name: string };
export type MemberRegistrationDetails = { address?: { address_type_code: string; country?: string; sub_region?: string; district?: string; county?: string; subcounty?: string; parish?: string; village?: string }; group_assignment?: { group_number: string } };
export type EligibleService = { policy_service_id: number; service_id: number; service_code: string; service_type: string; service_name: string; description?: string; coverage_percentage: number; service_cost: number | null; top_up_amount: number | null; quantity_limit?: number; amount_limit?: number; requires_authorization: boolean; waiting_period_days: number };
export type EligiblePolicy = { group_copayments?: GroupEnrollmentInput["copayments"]; id: number; policy_code: string; name: string; effective_date: string; expiry_date?: string; services: EligibleService[] };
export type MemberEligibility = { member_id: number; member_number: string; member_name: string; as_of_date: string; eligible: boolean; reason: "ELIGIBLE" | "MEMBER_INACTIVE" | "NO_ACTIVE_POLICY"; has_encounter_today: boolean; encounter_active: boolean; policies: EligiblePolicy[] };
export type EncounterCopaymentMethod = "CASH" | "MOBILE_MONEY" | "BANK_TRANSFER" | "CARD" | "CHEQUE";
export type ServiceEncounter = { id: number; encounter_number: string; policy_member_id: number; provider_id: number; provider_name: string; encounter_type: string; encounter_date: string; started_at: string; completed_at?: string; status: string; notes?: string; copayment_amount?: number; copayment_method?: EncounterCopaymentMethod; copayment_receipt_number?: string; created_at: string; created_by: string };
export type EncounterDetails = ServiceEncounter & { member_id: number; member_number: string; member_name: string; policy_id: number; policy_code: string; policy_name: string };
export type ServiceUtilization = { id: number; encounter_id: number; service_id: number; policy_service_id?: number; service_code: string; service_type: string; service_name: string; service_date: string; quantity: number; unit_amount: number; total_amount: number; coverage_percentage: number; covered_amount: number; member_amount: number; authorization_number?: string; status: string; notes?: string };
export type ResourcePage<T> = { items: T[]; page: number; page_size: number; total: number };
/** One page of a list: page, page_size (at most 100), q (search), status, plus list-specific filters. */
export type ListParams = { page?: number; page_size?: number; q?: string; status?: string; [filter: string]: string | number | undefined };
/** Builds a list URL, leaving out empty values and the "all" status. */
export function listPath(path: string, params: ListParams = {}) {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) if (value !== undefined && value !== "" && !(key === "status" && value === "all")) query.set(key, String(value).trim());
  return `${path}?${query}`;
}

export function listMemberPage(params: ListParams = {}) { return getJSON<ResourcePage<MemberRecord>>(listPath("/api/v1/members", params)); }
/** The member with this exact number, or undefined. */
export async function findMemberByNumber(number: string) { return (await listMemberPage({ number, page_size: 1 })).items[0]; }
export function getMemberEligibility(memberNumber: string) { return getJSON<MemberEligibility>(`/api/v1/eligibility/members/${encodeURIComponent(memberNumber)}`); }
export function startEncounter(payload: { member_number: string; policy_id: number; encounter_type: string; notes?: string | null; created_by: string; copayment_amount?: number; copayment_method?: string; copayment_receipt_number?: string }) { return getJSON<ServiceEncounter>("/api/v1/encounters", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function getCurrentMemberEncounter(memberNumber: string) { return getJSON<EncounterDetails>(`/api/v1/encounters/members/${encodeURIComponent(memberNumber)}/current`); }
export function listMemberEncounters(memberNumber: string) { return getJSON<EncounterDetails[]>(`/api/v1/encounters/members/${encodeURIComponent(memberNumber)}/history`); }
export function listServiceUtilization(encounterID: number) { return getJSON<ServiceUtilization[]>(`/api/v1/encounters/${encounterID}/utilization`); }
export function recordServiceUtilization(encounterID: number, payload: { policy_service_id: number; quantity: number; authorization_number?: string | null; notes?: string | null; created_by: string }) { return getJSON<ServiceUtilization>(`/api/v1/encounters/${encounterID}/utilization`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function updateEncounterStatus(encounterID: number, status: "COMPLETED" | "CANCELLED", updatedBy: string) { return getJSON<EncounterDetails>(`/api/v1/encounters/${encounterID}/status`, { method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ status, updated_by: updatedBy }) }); }
export async function downloadEncounterInvoice(encounterID: number, encounterNumber: string) { const token = localStorage.getItem("cbhi_access_token") ?? sessionStorage.getItem("cbhi_access_token"); const response = await fetch(`/api/v1/encounters/${encounterID}/invoice`, { headers: { Accept: "application/pdf", ...(token ? { Authorization: `Bearer ${token}` } : {}) } }); if (!response.ok) { const payload = await response.json().catch(() => null) as { error?: string } | null; throw new Error(payload?.error ?? "Could not generate invoice."); } const url = URL.createObjectURL(await response.blob()); const anchor = document.createElement("a"); anchor.href = url; anchor.download = `invoice-${encounterNumber}.pdf`; document.body.appendChild(anchor); anchor.click(); anchor.remove(); URL.revokeObjectURL(url); }
export function registerMember(payload: Record<string, unknown>) { return getJSON<MemberRecord>("/api/v1/members", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function updateMember(id: number, payload: Record<string, unknown>) { return getJSON<MemberRecord>(`/api/v1/members/${id}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function softDeleteMember(member: MemberRecord, _updatedBy: string) { return deleteRecord("members", member.id); }
export function getMemberRegistrationDetails(id: number) { return getJSON<MemberRegistrationDetails>(`/api/v1/members/${id}/registration-details`); }
export function listMemberDependants(id: number) { return getJSON<MemberRecord[]>(`/api/v1/members/${id}/dependants`); }
export function listGroupPage(params: ListParams = {}) { return getJSON<ResourcePage<GroupRecord>>(listPath("/api/v1/groups", params)); }
/** The first active groups matching the text, for pickers. */
export async function searchActiveGroups(text: string) { return (await listGroupPage({ q: text, status: "active", page_size: 20 })).items; }
/** How a group reads in pickers. */
export type GroupChoice = Pick<GroupRecord, "id" | "group_number" | "group_name"> & Partial<Pick<GroupRecord, "facility_group_number" | "facility_name">>;
export const groupLabel = (group: GroupChoice) => `${group.group_name} (${group.facility_group_number || group.group_number})${group.facility_name ? ` · ${group.facility_name}` : ""}`;
export function updateGroupMembership(memberID: number, membershipID: number, payload: Record<string, unknown>) {
  return getJSON(`/api/v1/members/${memberID}/group-memberships/${membershipID}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) });
}
export function assignGroupMember(payload: Record<string, unknown>) { return getJSON<Record<string, unknown>>("/api/v1/group-members", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function listOrganisationPage(params: ListParams = {}) { return getJSON<ResourcePage<OrganisationRecord>>(listPath("/api/v1/organisations", params)); }
export function listOrganisationTypes() { return getJSON<OrganisationType[]>("/api/v1/organisation-types"); }
export function registerOrganisation(payload: Record<string, unknown>) { return getJSON<OrganisationRecord>("/api/v1/organisations", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function listSchemePage(params: ListParams = {}) { return getJSON<ResourcePage<SchemeRecord>>(listPath("/api/v1/schemes", params)); }
export function registerScheme(payload: Record<string, unknown>) { return getJSON<SchemeRecord>("/api/v1/schemes", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function listPolicyPage(params: ListParams = {}) { return getJSON<ResourcePage<PolicyRecord>>(listPath("/api/v1/policies", params)); }
/** A scheme's packages; a scheme has few, so the first 100 are all of them. */
export async function listSchemePolicies(schemeID: number) { return (await listPolicyPage({ scheme_id: schemeID, page_size: 100 })).items; }
export function getPolicy(id: number) { return getJSON<PolicyRecord>(`/api/v1/policies/${id}`); }
export function registerPolicy(payload: Record<string, unknown>) { return getJSON<PolicyRecord>("/api/v1/policies", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function listRelationshipTypes() { return getJSON<RelationshipTypeRecord[]>("/api/v1/relationship-types"); }
export function enrollPolicyMember(payload: Record<string, unknown>) { return getJSON<Record<string, unknown>>("/api/v1/policy-members", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function listPolicyPrincipals(policyID: number) { return getJSON<PrincipalPolicyMember[]>(`/api/v1/policies/${policyID}/principal-members`); }
export function listMemberPolicyEnrollments(memberID: number) { return getJSON<PolicyEnrollmentRecord[]>(`/api/v1/members/${memberID}/policy-enrollments`); }
export function updatePolicyMember(id: number, payload: Record<string, unknown>) { return getJSON<PolicyEnrollmentRecord>(`/api/v1/policy-members/${id}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }
export function listResourceLocations(params: ListParams = {}) { return listLocationPage(params.page, params.page_size, params.q); }

export type ServiceOption = { id: number; service_code: string; service_name: string };
export function listServices() { return getJSON<ServiceOption[]>("/api/v1/services"); }

export function listSchemeServices(schemeID: number) { return getJSON<ServiceOption[]>(`/api/v1/schemes/${schemeID}/services`); }
/** Services a package may include when it is registered with a new scheme at this facility. */
export function listOrganisationServices(unitID: number) { return getJSON<ServiceOption[]>(`/api/v1/schemes/organisation-units/${unitID}/services`); }

export function listEnrollmentPolicies() { return getJSON<PolicyRecord[]>("/api/v1/enrollment-packages"); }

export type EncounterServiceOption = { policy_service_id: number; service_name: string; service_code: string; unit_amount: number };
export function listEncounterServices(id: number) { return getJSON<EncounterServiceOption[]>(`/api/v1/encounters/${id}/services`); }

export type PackageDetails = Omit<PolicyRecord, "premiums"> & { services: { service_id: number; service_name: string; service_code: string; coverage_percentage: number }[]; premiums: { id?: number; premium_amount: number; payment_frequency: string; max_dependants?: number; effective_date: string; expiry_date?: string }[] };
export function getPackage(id: number) { return getJSON<PackageDetails>(`/api/v1/policies/${id}`); }
export function updatePackage(id: number, payload: Record<string, unknown>) { return getJSON<PackageDetails>(`/api/v1/policies/${id}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }

export async function downloadInsuranceCard(memberID: number, memberNumber: string, policyID?: number) {
  const token = localStorage.getItem("cbhi_access_token") ?? sessionStorage.getItem("cbhi_access_token");
  const response = await fetch(`/api/v1/members/${memberID}/insurance-card${policyID ? `?policy_id=${policyID}` : ""}`, { headers: { Accept: "application/pdf", ...(token ? { Authorization: `Bearer ${token}` } : {}) } });
  if (!response.ok) {
    const payload = await response.json().catch(() => null) as { error?: string } | null;
    throw new Error(payload?.error ?? "Could not generate insurance card.");
  }
  const url = URL.createObjectURL(await response.blob());
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `insurance-card-${memberNumber.replace(/[^a-zA-Z0-9_-]/g, "_")}.pdf`;
  document.body.appendChild(anchor); anchor.click(); anchor.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function updateScheme(id: number, payload: Record<string, unknown>) { return getJSON<SchemeRecord>(`/api/v1/schemes/${id}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) }); }

export function getEnrollmentPremium(id: number) { return getJSON<{ premiums: PackageDetails["premiums"] }>(`/api/v1/enrollment-packages/${id}/premium`); }
