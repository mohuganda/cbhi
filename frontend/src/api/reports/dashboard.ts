import { getJSON } from "../client";
import type { OrganisationUnit } from "../users";
export type DemographicBucket = { dimension: "age" | "gender" | "education"; label: string; count: number };
export type DashboardMetric = { unit_id: number; demographics?: DemographicBucket[]; registered: number; enrolled: number; active: number; service_users: number; premiums: number; service_costs: number; cohort: number; retained: number; trend: { month: string; enrolled: number }[] };
type UnitCount = { unit_id: number; count: number };
export type DashboardReport = { units: OrganisationUnit[]; metrics: DashboardMetric[]; implementing_facilities: UnitCount[]; facility_groups: UnitCount[] };
export function getDashboard(start: string, end: string, signal?: AbortSignal) {
  return getJSON<DashboardReport>(`/api/v1/dashboard?${new URLSearchParams({ start, end })}`, { signal });
}

export type MembershipRow = {
  member_id: number; member_number: string; member_name: string; unit_id: number;
  status: string; enrollment_date: string | null; sex: string; age: number | null;
  group_name: string; household_id: string; scheme: string; facility_name: string;
  facility_category: string; facility_type: string; bureau: string;
};
export function getMembershipReport(signal?: AbortSignal) {
  return getJSON<MembershipRow[]>("/api/v1/dashboard/membership", { signal });
}
