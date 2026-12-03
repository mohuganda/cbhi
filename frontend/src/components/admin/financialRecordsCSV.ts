import { REPORT_CATEGORY } from "../reports/reportCategory";
import { administrativeCostEntries, administrativeCostTypeLabel, type AdministrativeCost } from "../../api/administrativeCosts";

const headers = [
  "Record ID", "Month", "Organisation", "Scheme ID", "Scheme", "Facility",
  "Cost type", "Administration costs (UGX)", "HR costs (UGX)",
  "Revenue type", "Revenue category", "Revenue source", "Revenue entity",
  "Revenue amount / value (UGX)", "Category",
];
const amount = (value: number | null | undefined) => value == null ? "" : value.toFixed(2);
const escapeCell = (value: string) => {
  // Quoting alone does not stop spreadsheet programs interpreting formulas.
  const safe = /^[\s]*[=+@\-\t\r\n]/.test(value) ? `'${value}` : value;
  return `"${safe.replaceAll('"', '""')}"`;
};

export function financialRecordsCSV(records: AdministrativeCost[]): string {
  const rows = records.flatMap(cost => {
    const costs = administrativeCostEntries(cost);
    const entries = Array.from({ length: Math.max(costs.length, cost.details?.revenues?.length ?? 0) }, (_, index) => cost.details?.revenues?.[index] ?? null);
    return entries.map((entry, index) => [
      String(cost.id), cost.month, cost.organisation_name, cost.details?.scheme_id ?? "",
      cost.details?.scheme_name ?? "", cost.details?.facility_name ?? "",
      // Each cost and revenue entry appears once, without multiplying shared HR costs.
      costs[index] ? administrativeCostTypeLabel(costs[index]) : "",
      amount(costs[index]?.amount),
      index === 0 ? amount(cost.details?.hr_cost) : "",
      entry?.type ?? "", entry?.category ?? "", entry?.source ?? "", entry?.entity_name ?? "",
      amount(entry?.amount), REPORT_CATEGORY,
    ]);
  });
  return "\uFEFF" + [headers, ...rows].map(row => row.map(escapeCell).join(",")).join("\r\n");
}

export function downloadFinancialRecordsCSV(records: AdministrativeCost[]) {
  const url = URL.createObjectURL(new Blob([financialRecordsCSV(records)], { type: "text/csv;charset=utf-8;" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = `cbhf-financial-records-${new Date().toISOString().slice(0, 10)}.csv`;
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}
