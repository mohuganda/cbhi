import { REPORT_CATEGORY } from "../reports/reportCategory";
import { administrativeCostEntries, administrativeCostTypeLabel, type AdministrativeCost } from "../../api/administrativeCosts";

export const costCategories = ["Administrative cost", "HR cost", "Revenue"] as const;
export type CostCategory = typeof costCategories[number];
export type LedgerLine = { key: string; cost: AdministrativeCost; month: string; createdAt: string; facility: string; scheme: string; costCategory: CostCategory; type: string; revenueCategory: string; revenueSource: string; amount: number };

// The day the record was first saved, e.g. "9 Dec 2026".
export const formatCreatedAt = (value?: string) => value ? new Date(value).toLocaleDateString("en-UG", { day: "numeric", month: "short", year: "numeric" }) : "—";

export const formatMonth = (month: string) => new Date(`${month}-01T12:00:00`).toLocaleDateString("en-UG", { month: "long", year: "numeric" });

// One ledger line per administrative cost, HR cost and revenue entry of a monthly record.
export function ledgerLines(cost: AdministrativeCost): LedgerLine[] {
  const shared = { cost, month: formatMonth(cost.month), createdAt: formatCreatedAt(cost.created_at), facility: cost.details?.facility_name ?? "—", scheme: cost.details?.scheme_name ?? "Legacy record", revenueCategory: "—", revenueSource: "—" };
  return [
    ...administrativeCostEntries(cost).map((entry, index) => ({ ...shared, key: `${cost.id}-cost-${index}`, costCategory: "Administrative cost" as const, type: administrativeCostTypeLabel(entry) || "Not recorded", amount: entry.amount })),
    ...(cost.details?.hr_cost == null ? [] : [{ ...shared, key: `${cost.id}-hr`, costCategory: "HR cost" as const, type: "HR costs", amount: cost.details.hr_cost }]),
    ...(cost.details?.revenues ?? []).map((entry, index) => ({ ...shared, key: `${cost.id}-revenue-${index}`, costCategory: "Revenue" as const, type: entry.type || "Not recorded", revenueCategory: entry.category || "—", revenueSource: entry.source ? `${entry.source}${entry.entity_name ? `: ${entry.entity_name}` : ""}` : "—", amount: entry.amount })),
  ];
}

// The export has the same columns, in the same order, as the Scheme Monthly Report table.
const headers = ["Month", "Created at", "Facility", "Scheme", "Health facility", "Cost Category", "Type", "Revenue category", "Revenue source", "Category", "Amount (UGX)"];
const escapeCell = (value: string) => {
  // Quoting alone does not stop spreadsheet programs interpreting formulas.
  const safe = /^[\s]*[=+@\-\t\r\n]/.test(value) ? `'${value}` : value;
  return `"${safe.replaceAll('"', '""')}"`;
};

export function financialLedgerCSV(lines: LedgerLine[]): string {
  const rows = lines.map(line => [
    line.month, line.createdAt, line.facility, line.scheme, line.cost.organisation_name, line.costCategory, line.type,
    line.revenueCategory, line.revenueSource, REPORT_CATEGORY, line.amount.toFixed(2),
  ]);
  return "﻿" + [headers, ...rows].map(row => row.map(escapeCell).join(",")).join("\r\n");
}

export function downloadFinancialLedgerCSV(lines: LedgerLine[]) {
  const url = URL.createObjectURL(new Blob([financialLedgerCSV(lines)], { type: "text/csv;charset=utf-8;" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = `scheme-monthly-report-${new Date().toISOString().slice(0, 10)}.csv`;
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}
