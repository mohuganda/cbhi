import { DEFAULT_TABLE_PAGE_SIZE, TABLE_PAGE_SIZES } from "../layout/ListPage";
import { REPORT_CATEGORY, REPORT_BUREAU } from "./reportCategory";
import { useEffect, useImperativeHandle, useMemo, useState, type Ref } from "react";
import { DataTableSkeleton, InlineNotification, Pagination, Table, TableBody, TableCell, TableContainer, TableHead, TableHeader, TableRow } from "@carbon/react";
import { getMembershipReport, type MembershipRow } from "../../api/reports/dashboard";
import type { OrganisationUnit } from "../../api/users";
import { hierarchyMatcher } from "./dashboardData";

type DisplayRow = MembershipRow & { category: string };
const columns: [keyof DisplayRow, string][] = [
  ["household_id", "Household ID"], ["member_number", "Member number"],/* ["member_name", "Member name"] */
  ["enrollment_date", "Enrollment date"], ["sex", "Sex"], ["age", "Age"], ["group_name", "Group"],
  ["scheme", "Scheme"], ["facility_name", "Health facility name"],
  /* ["facility_category", "Health facility category"], */ ["facility_type", "Level of Care"], ["bureau", "Bureau"], ["category", "Category"], ["status", "Status"]
];
function displayEnrollmentDate(value: string | null) {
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

export type MembershipReportHandle = { exportCSV: () => void };
export type MembershipReportStatus = { loading: boolean; error: string; updated: Date | null };
export function MembershipReport({ units, start, end, scope, revision, reportRef, onStatusChange }: {
  units: OrganisationUnit[]; start: string; end: string; scope: string; revision: number;
  reportRef: Ref<MembershipReportHandle>; onStatusChange: (status: MembershipReportStatus) => void;
}) {
  const [rows, setRows] = useState<MembershipRow[]>([]), [loading, setLoading] = useState(true), [error, setError] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_TABLE_PAGE_SIZE);
  const [updated, setUpdated] = useState<Date | null>(null);
  const match = useMemo(() => hierarchyMatcher(units), [units]);
  useEffect(() => {
    const controller = new AbortController(); setLoading(true); setError(""); setRows([]);
    getMembershipReport(controller.signal).then(data => { if (!controller.signal.aborted) { setRows(data); setUpdated(new Date()); } })
      .catch((cause: Error) => { if (!controller.signal.aborted) setError(cause.message); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [revision]);
  useEffect(() => { setPage(1); }, [start, end, scope, revision]);
  useEffect(() => { onStatusChange({ loading, error, updated }); }, [loading, error, updated, onStatusChange]);
  const geography = (row: MembershipRow, level: number) => units.find(unit => unit.hierarchy_level === level && match(row.unit_id, unit.id))?.org_unit_name ?? "";
  const filtered = rows.filter(row => (!scope || match(row.unit_id, Number(scope))) && !!row.enrollment_date && row.enrollment_date >= start && row.enrollment_date <= end).map(row => ({ ...row, category: REPORT_CATEGORY, bureau: REPORT_BUREAU }));
  const exportCSV = () => {
    const escape = (value: unknown) => `"${String(value ?? "").replace(/^[=+@\-]/, "'$&").replaceAll('"', '""')}"`;
    const records = [ [...columns.map(([, label]) => label), "Region", "District"], ...filtered.map(row => [...columns.map(([key]) => key === "sex" ? displaySex(row.sex) : key === "enrollment_date" ? displayEnrollmentDate(row.enrollment_date) : row[key]), geography(row, 2), geography(row, 3)]) ];
    const url = URL.createObjectURL(new Blob(["\uFEFF" + records.map(record => record.map(escape).join(",")).join("\r\n")], { type: "text/csv;charset=utf-8;" }));
    const link = document.createElement("a"); link.href = url; link.download = "cbhf-membership.csv"; link.click(); URL.revokeObjectURL(url);
  };
  useImperativeHandle(reportRef, () => ({ exportCSV }));
  return <section className="membership-report" aria-label="Membership report">
    {loading ? <div role="status" aria-label="Loading membership report"><DataTableSkeleton columnCount={columns.length + 2} rowCount={10} showHeader={false} showToolbar={false} /></div> : error ? <InlineNotification kind="error" title="Could not load membership report" subtitle={error} hideCloseButton /> : <>
      <TableContainer className="membership-table-container">
        <div className="membership-table-scroll" tabIndex={0} role="region" aria-label="Membership report table, scroll to see all columns">
          <Table size="md" useZebraStyles aria-label="Membership report results">
            <TableHead><TableRow>{columns.map(([key, label]) => <TableHeader key={key} scope="col">{label}</TableHeader>)}<TableHeader scope="col">Region</TableHeader><TableHeader scope="col">District</TableHeader></TableRow></TableHead>
            <TableBody>
              {filtered.slice((page - 1) * pageSize, page * pageSize).map((row, index) => <TableRow key={`${row.member_id}-${index}`}>{columns.map(([key]) => <TableCell key={key}>{row[key] == null || row[key] === "" ? "" : key === "sex" ? displaySex(row.sex) : key === "enrollment_date" ? displayEnrollmentDate(row.enrollment_date) : row[key]}</TableCell>)}<TableCell>{geography(row, 2)}</TableCell><TableCell>{geography(row, 3)}</TableCell></TableRow>)}
              {!filtered.length && <TableRow><TableCell colSpan={columns.length + 2}>No members match these filters.</TableCell></TableRow>}
            </TableBody>
          </Table>
        </div>
        <Pagination page={page} pageSize={pageSize} pageSizes={TABLE_PAGE_SIZES} totalItems={filtered.length} itemsPerPageText="Items per page:" backwardText="Previous page" forwardText="Next page" onChange={({ page, pageSize }) => { setPage(page); setPageSize(pageSize); }} />
      </TableContainer>
    </>}
  </section>;
}
