import { REPORT_CATEGORY, REPORT_BUREAU } from "./reportCategory";
import type { CoPaymentRow } from "../../api/reports/coPayments";
import type { OrganisationUnit } from "../../api/users";
import { hierarchyMatcher } from "./dashboardData";
import { premiumValue } from "./premiumPaymentsData";
export const coPaymentColumns = [
  ["household_id", "Household ID"], ["member_number", "Member ID"], ["age", "Age"], ["sex", "Sex"],
  ["co_payment", "Copayment (UGX)"],
  ["service_type", "Service type (IPD/OPD)"], ["scheme", "Scheme"], ["group_name", "Group"],
  ["facility_name", "Health facility"], ["facility_type", "Level of Care"],
   ["bureau", "Bureau"], ["category", "Category"],
  ["district", "District"], ["region", "Region"], ["date", "Date"],
  ["cover_period", "Cover period"], ["payment_method", "Payment method"], ["receipt_number", "Receipt number"],
] as const;
export function prepareCoPaymentRows(rows: CoPaymentRow[], units: OrganisationUnit[], scope: string) {
  const match = hierarchyMatcher(units);
  const geography = (id: number, level: number) => units.find(u => u.hierarchy_level === level && match(id, u.id))?.org_unit_name ?? "";
  return rows.filter(row => !scope || match(row.unit_id, Number(scope))).map(row => ({ ...row, category: REPORT_CATEGORY, bureau: REPORT_BUREAU,
    sex: row.sex?.toLowerCase() === "male" ? "M" : row.sex?.toLowerCase() === "female" ? "F" : row.sex,
    district: geography(row.unit_id, 3), region: geography(row.unit_id, 2),
  }));
}
export function coPaymentValue(key: string, value: unknown) {
  return premiumValue(key === "co_payment" ? "premium_paid" : key, value);
}
