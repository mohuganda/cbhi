import { DEFAULT_TABLE_PAGE_SIZE, TABLE_PAGE_SIZES } from "../layout/ListPage";
import { REPORT_CATEGORY } from "./reportCategory";
import { useEffect, useImperativeHandle, useMemo, useState, type Ref } from "react";
import { DataTableSkeleton, InlineNotification, Pagination, Table, TableBody, TableCell, TableContainer, TableHead, TableHeader, TableRow } from "@carbon/react";
import { getServiceUtilizationReport, type ServiceUtilizationRow } from "../../api/reports/serviceUtilization";
import type { OrganisationUnit } from "../../api/users";
import { hierarchyMatcher } from "./dashboardData";

type DisplayRow = ServiceUtilizationRow & { category: string };
const columns: [keyof DisplayRow, string][] = [
  ["category", "Category"],
  ["member_number", "Member ID"], ["sex", "Sex"], ["age", "Age"],
  ["scheme", "Scheme"], ["group_name", "Group"], ["facility_name", "Health facility"],
  ["date", "Date"], ["treatment_cost", "Treatment cost (UGX)"], ["diagnosis", "Diagnosis"],
  ["service_type", "Health service type (OPD/IPD)"], ["service_category", "Health service category"], ["referral", "Referral (Yes/No)"]
];
function displayServiceDate(value: string | null) {
  if (!value) return "";
  const [year, month, day] = value.slice(0, 10).split("-");
  return `${day}-${month}-${year}`;
}

function displaySex(value: string) {
  switch (value.trim().toLowerCase()) {
    case "male": return "M";
    case "female": return "F";
    default: return value;
  }
}

function displayValue(row: DisplayRow, key: keyof DisplayRow) {
  if (row[key] == null || row[key] === "") return "Not recorded";
  if (key === "sex") return displaySex(row.sex);
  if (key === "date") return displayServiceDate(row.date);
  if (key === "treatment_cost") return row.treatment_cost.toLocaleString("en-UG", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  return row[key];
}
export type ServiceUtilizationReportHandle = { exportCSV: () => void };
export type ServiceUtilizationReportStatus = { loading: boolean; error: string; updated: Date | null };
export function ServiceUtilizationReport({ units, start, end, scope, revision, reportRef, onStatusChange }: {
  units: OrganisationUnit[]; start: string; end: string; scope: string; revision: number;
  reportRef: Ref<ServiceUtilizationReportHandle>; onStatusChange: (status: ServiceUtilizationReportStatus) => void;
}) {
  const [rows, setRows] = useState<ServiceUtilizationRow[]>([]), [loading, setLoading] = useState(true), [error, setError] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_TABLE_PAGE_SIZE);
  const [updated, setUpdated] = useState<Date | null>(null);
  const match = useMemo(() => hierarchyMatcher(units), [units]);
  useEffect(() => {
    const controller = new AbortController(); setLoading(true); setError(""); setRows([]);
    getServiceUtilizationReport(start, end, controller.signal).then(data => { if (!controller.signal.aborted) { setRows(data); setUpdated(new Date()); } })
      .catch((cause: Error) => { if (!controller.signal.aborted) setError(cause.message); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [start, end, revision]);
  useEffect(() => { setPage(1); }, [start, end, scope, revision]);
  useEffect(() => { onStatusChange({ loading, error, updated }); }, [loading, error, updated, onStatusChange]);
  const geography = (row: ServiceUtilizationRow, level: number) => units.find(unit => unit.hierarchy_level === level && match(row.unit_id, unit.id))?.org_unit_name ?? "";
  const filtered = rows.filter(row => (!scope || match(row.unit_id, Number(scope))) && !!row.date && row.date >= start && row.date <= end).map(row => ({ ...row, category: REPORT_CATEGORY }));
  const exportCSV = () => {
    const escape = (value: unknown) => `"${String(value ?? "").replace(/^[=+@\-]/, "'$&").replaceAll('"', '""')}"`;
    const records = [ [...columns.map(([, label]) => label), "Region", "District"], ...filtered.map(row => [...columns.map(([key]) => displayValue(row, key)), geography(row, 2), geography(row, 3)]) ];
    const url = URL.createObjectURL(new Blob(["\uFEFF" + records.map(record => record.map(escape).join(",")).join("\r\n")], { type: "text/csv;charset=utf-8;" }));
    const link = document.createElement("a"); link.href = url; link.download = "cbhf-service-utilization.csv"; link.click(); URL.revokeObjectURL(url);
  };
  useImperativeHandle(reportRef, () => ({ exportCSV }));
  return <section className="membership-report" aria-label="Service utilization report">
    <p className="premium-report-summary">One row per recorded service in completed encounters. Age is at service date; cost is the full service charge. Diagnosis and referral show “Not recorded” when unavailable.</p>
    {loading ? <div role="status" aria-label="Loading service utilization report"><DataTableSkeleton columnCount={columns.length + 2} rowCount={10} showHeader={false} showToolbar={false} /></div> : error ? <InlineNotification kind="error" title="Could not load service utilization report" subtitle={error} hideCloseButton /> : <>
      <TableContainer className="membership-table-container">
        <div className="membership-table-scroll" tabIndex={0} role="region" aria-label="Service utilization report table, scroll to see all columns">
          <Table size="md" useZebraStyles aria-label="Service utilization report results">
            <TableHead><TableRow>{columns.map(([key, label]) => <TableHeader key={key} scope="col">{label}</TableHeader>)}<TableHeader scope="col">Region</TableHeader><TableHeader scope="col">District</TableHeader></TableRow></TableHead>
            <TableBody>
              {filtered.slice((page - 1) * pageSize, page * pageSize).map((row, index) => <TableRow key={`${row.id}-${index}`}>{columns.map(([key]) => <TableCell key={key}>{displayValue(row, key)}</TableCell>)}<TableCell>{geography(row, 2)}</TableCell><TableCell>{geography(row, 3)}</TableCell></TableRow>)}
              {!filtered.length && <TableRow><TableCell colSpan={columns.length + 2}>No service utilization records match these filters.</TableCell></TableRow>}
            </TableBody>
          </Table>
        </div>
        <Pagination page={page} pageSize={pageSize} pageSizes={TABLE_PAGE_SIZES} totalItems={filtered.length} itemsPerPageText="Items per page:" backwardText="Previous page" forwardText="Next page" onChange={({ page, pageSize }) => { setPage(page); setPageSize(pageSize); }} />
      </TableContainer>
    </>}
  </section>;
}
