import { useEffect, useImperativeHandle, useMemo, useState, type Ref } from "react";
import { DataTableSkeleton, InlineNotification, Pagination, Table, TableBody, TableCell, TableContainer, TableHead, TableHeader, TableRow } from "@carbon/react";
import { getCoPayments, type CoPaymentRow } from "../../api/reports/coPayments";
import type { OrganisationUnit } from "../../api/users";
import type { MembershipReportHandle, MembershipReportStatus } from "./MembershipReport";
import { coPaymentColumns, coPaymentValue, prepareCoPaymentRows } from "./coPaymentsData";

export function CoPaymentsReport({ units, start, end, scope, revision, reportRef, onStatusChange }: {
  units: OrganisationUnit[]; start: string; end: string; scope: string; revision: number;
  reportRef: Ref<MembershipReportHandle>; onStatusChange: (status: MembershipReportStatus) => void;
}) {
  const [rows, setRows] = useState<CoPaymentRow[]>([]);
  const [loading, setLoading] = useState(true), [error, setError] = useState("");
  const [updated, setUpdated] = useState<Date | null>(null);
  const [page, setPage] = useState(1), [pageSize, setPageSize] = useState(10);
  useEffect(() => {
    const controller = new AbortController(); setLoading(true); setError(""); setRows([]);
    getCoPayments(start, end, controller.signal).then(data => { if (!controller.signal.aborted) { setRows(data); setUpdated(new Date()); } })
      .catch((cause: Error) => { if (!controller.signal.aborted) setError(cause.message); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [start, end, revision]);
  useEffect(() => { onStatusChange({ loading, error, updated }); }, [loading, error, updated, onStatusChange]);
  useEffect(() => { setPage(1); }, [start, end, scope, revision]);
  const filtered = useMemo(() => prepareCoPaymentRows(rows, units, scope), [rows, units, scope]);
  const headers = coPaymentColumns;
  const records = filtered.map(row => coPaymentColumns.map(([key]) => row[key]));
  const formatted = records.map(row => row.map((value, index) => coPaymentValue(headers[index][0], value)));
  useImperativeHandle(reportRef, () => ({ exportCSV: () => {
    const escape = (value: string) => `"${value.replace(/^[=+@\-]/, "'$&").replaceAll('"', '""')}"`;
    const csv = [headers.map(([, label]) => label), ...formatted].map(row => row.map(escape).join(",")).join("\r\n");
    const url = URL.createObjectURL(new Blob(["\uFEFF" + csv], { type: "text/csv;charset=utf-8;" }));
    const link = document.createElement("a"); link.href = url; link.download = `cbhf-co-payments-${end}.csv`; link.click(); URL.revokeObjectURL(url);
  } }));
  return <section aria-label="Co-Payments report">
    {loading ? <div role="status" aria-label="Loading co-payments report"><DataTableSkeleton columnCount={headers.length} rowCount={10} showHeader={false} showToolbar={false} /></div> : error ? <InlineNotification kind="error" title="Could not load co-payments report" subtitle={error} hideCloseButton /> : <>
      <p className="premium-report-summary" role="status">{new Set(filtered.map(row => row.member_id)).size.toLocaleString()} members · {filtered.reduce((total, row) => total + row.co_payment, 0).toLocaleString("en-UG", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} UGX recorded co-payment income</p>
      <p className="overview-detail-note">One row per recorded service in a completed encounter. Amounts are member charges; receipt collection and payment methods are not recorded. Cover period is taken from the matching household invoice when available. Members without encounters are not included.</p>
      <TableContainer className="membership-table-container"><div className="membership-table-scroll" tabIndex={0} role="region" aria-label="Co-Payments table, scroll to see all columns">
        <Table size="md" useZebraStyles aria-label="Co-Payments report results">
          <TableHead><TableRow>{headers.map(([key, label]) => <TableHeader key={key} scope="col">{label}</TableHeader>)}</TableRow></TableHead>
          <TableBody>{formatted.slice((page - 1) * pageSize, page * pageSize).map((row, index) => <TableRow key={index}>{row.map((value, cell) => <TableCell key={headers[cell][0]}>{value}</TableCell>)}</TableRow>)}
            {!records.length && <TableRow><TableCell colSpan={headers.length}>No co-payment records match these filters.</TableCell></TableRow>}
          </TableBody>
        </Table>
      </div><Pagination page={page} pageSize={pageSize} pageSizes={[10, 20, 30, 40, 50]} totalItems={records.length} itemsPerPageText="Items per page:" backwardText="Previous page" forwardText="Next page" onChange={({ page, pageSize }) => { setPage(page); setPageSize(pageSize); }} /></TableContainer>
    </>}
  </section>;
}
