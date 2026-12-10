import { formatNumber } from "../../utils/numberFormat";
import { REPORT_CATEGORY, REPORT_BUREAU } from "./reportCategory";
import type { PremiumPaymentRow } from "../../api/reports/premiumPayments";
import type { OrganisationUnit } from "../../api/users";
import { hierarchyMatcher } from "./dashboardData";

export const premiumColumns = [
  ["household_id", "Household ID"],["member_number", "Member ID"], ["age", "Age"], ["sex", "Sex"],
  ["payment_status", "Payment status"], ["premium_paid", "Premium paid per client (UGX)"], ["balance", "Balance per client (UGX)"],
  ["scheme", "Scheme"], ["group_name", "Group"], ["facility_name", "Health facility"],
  ["facility_type", "Level of Care"], /*["facility_category", "Health facility category"]*/
  ["bureau", "Bureau"], ["category", "Category"], ["district", "District"], ["region", "Region"], ["date", "Date of Payment"],
  ["cover_period", "Cover Period"], ["cover_start", "Cover Start"], ["cover_end", "Cover End"], ["payment_method", "Payment Method"],
] as const;
export type PremiumColumn = typeof premiumColumns[number][0];
export type PremiumDisplayRow = PremiumPaymentRow & { district: string; region: string; category: string };
export const groupingOptions = premiumColumns.filter(([key]) => !["premium_paid", "balance", "cover_start", "cover_end"].includes(key)).map(([id, label]) => ({ id, label }));

export function preparePremiumRows(rows: PremiumPaymentRow[], units: OrganisationUnit[], scope: string, status: string): PremiumDisplayRow[] {
  const match = hierarchyMatcher(units);
  const geography = (unitID: number, level: number) => units.find(unit => unit.hierarchy_level === level && match(unitID, unit.id))?.org_unit_name ?? "";
  return rows.filter(row => (!scope || match(row.unit_id, Number(scope))) && (status === "payments" ? row.household_payment > 0 : !status || row.payment_status === status))
    .map(row => ({ ...row, category: REPORT_CATEGORY, bureau: REPORT_BUREAU, sex: row.sex?.toLowerCase() === "male" ? "M" : row.sex?.toLowerCase() === "female" ? "F" : row.sex,
      district: geography(row.unit_id, 3), region: geography(row.unit_id, 2) }));
}

export function aggregatePremiumRows(rows: PremiumDisplayRow[], dimensions: PremiumColumn[]) {
  const groups = new Map<string, { values: (string | number | null)[]; members: Set<number>; payments: Set<string>; amount: number }>();
  for (const row of rows) {
    const values = dimensions.map(key => row[key]);
    const key = JSON.stringify(values);
    let group = groups.get(key);
    if (!group) { group = { values, members: new Set(), payments: new Set(), amount: 0 }; groups.set(key, group); }
    group.members.add(row.member_id);
    if (row.payment_id !== null) group.payments.add(`${row.invoice_id}:${row.payment_id}`);
    group.amount += row.premium_paid;
  }
  return [...groups.values()].map(group => [...group.values, group.members.size, group.payments.size, group.amount]);
}

/** The colour tone used for a premium payment status. */
export type PaymentStatusTone = "paid" | "partial" | "unpaid" | "overdue" | "waived";

export type PremiumSortDirection = "ASC" | "DESC";

// Status order used when sorting the payment status column, most urgent first.
const paymentStatusRank: Record<string, number> = {
  overdue: 0,
  unpaid: 1,
  partial: 2,
  paid: 3,
  "waived/free": 4,
  waived: 4,
};

function paymentStatusOrder(value: unknown) {
  const status = String(value ?? "").trim().toLowerCase();
  return status in paymentStatusRank ? paymentStatusRank[status] : Number.MAX_SAFE_INTEGER;
}

/** Sorts rows by the payment status order, leaving them alone when the column is not present. */
export function sortPremiumRowsByStatus(rows: (string | number | null)[][], statusColumn: number, direction: PremiumSortDirection) {
  if (statusColumn < 0) return rows;
  const factor = direction === "ASC" ? 1 : -1;
  return [...rows].sort((a, b) => {
    const rank = paymentStatusOrder(a[statusColumn]) - paymentStatusOrder(b[statusColumn]);
    if (rank !== 0) return factor * rank;
    return factor * String(a[statusColumn] ?? "").localeCompare(String(b[statusColumn] ?? ""));
  });
}

export function paymentStatusTone(status: string): PaymentStatusTone | "" {
  const normalized = status.trim().toLowerCase();
  if (normalized === "paid") return "paid";
  if (normalized === "partial") return "partial";
  if (normalized === "unpaid") return "unpaid";
  if (normalized === "overdue") return "overdue";
  if (normalized.startsWith("waived")) return "waived";
  return "";
}

export function premiumValue(key: string, value: unknown): string {
  if (value == null || value === "") return "";
  if (["date", "cover_start", "cover_end"].includes(key)) return String(value).slice(0, 10).split("-").reverse().join("-");
  if (key === "members" || key === "payments") return formatNumber(Number(value));
  if (key === "premium_paid" || key === "balance") return Number(value).toLocaleString("en-UG", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  if (key === "cover_period") return ({ MONTHLY: "Monthly", QUARTERLY: "Quarterly", SEMI_ANNUALLY: "Semi-annual", ANNUALLY: "Annual" } as Record<string, string>)[String(value).toUpperCase()] ?? String(value);
  if (key === "payment_method") return ({ CASH: "Cash", MOBILE_MONEY: "Mobile Money", BANK_TRANSFER: "Bank transfer", CARD: "Card", CHEQUE: "Cheque" } as Record<string, string>)[String(value).toUpperCase()] ?? String(value);
  return String(value);
}
