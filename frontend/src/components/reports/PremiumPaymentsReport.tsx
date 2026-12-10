import { DEFAULT_TABLE_PAGE_SIZE, TABLE_PAGE_SIZES } from "../layout/ListPage";
import { useEffect, useImperativeHandle, useMemo, useState, type Ref } from "react";
import { DataTableSkeleton, InlineNotification, Pagination, Table, TableBody, TableCell, TableContainer, TableHead, TableHeader, TableRow } from "@carbon/react";
import { getPremiumPayments, type PremiumPaymentRow } from "../../api/reports/premiumPayments";
import type { OrganisationUnit } from "../../api/users";
import type { MembershipReportHandle, MembershipReportStatus } from "./MembershipReport";
import { aggregatePremiumRows, groupingOptions, paymentStatusTone, premiumColumns, premiumValue, preparePremiumRows, sortPremiumRowsByStatus } from "./premiumPaymentsData";

/** A payment status rendered as a colour-coded pill. */
function PaymentStatusCell({ status }: { status: string }) {
  const tone = paymentStatusTone(status);
  return <span className={`payment-status${tone ? ` payment-status--${tone}` : ""}`}>{status}</span>;
}

export function PremiumPaymentsReport({ units, start, end, scope, revision, reportRef, onStatusChange }: {
  units: OrganisationUnit[]; start: string; end: string; scope: string; revision: number;
  reportRef: Ref<MembershipReportHandle>; onStatusChange: (status: MembershipReportStatus) => void;
}) {
  const [rows, setRows] = useState<PremiumPaymentRow[]>([]);
  const [loading, setLoading] = useState(true), [error, setError] = useState("");
  const [updated, setUpdated] = useState<Date | null>(null);
  const [grouping, setGrouping] = useState<typeof groupingOptions>([]);
  const [statusSort, setStatusSort] = useState<"NONE" | "ASC" | "DESC">("NONE");
  const [page, setPage] = useState(1), [pageSize, setPageSize] = useState(DEFAULT_TABLE_PAGE_SIZE);
  useEffect(() => {
    const controller = new AbortController(); setLoading(true); setError(""); setRows([]);
    getPremiumPayments(start, end, controller.signal).then(data => { if (!controller.signal.aborted) { setRows(data); setUpdated(new Date()); } })
      .catch((cause: Error) => { if (!controller.signal.aborted) setError(cause.message); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [start, end, revision]);
  useEffect(() => { onStatusChange({ loading, error, updated }); }, [loading, error, updated, onStatusChange]);
  useEffect(() => { setPage(1); }, [start, end, scope, revision, grouping, statusSort]);
  const filtered = useMemo(() => preparePremiumRows(rows, units, scope, ""), [rows, units, scope]);
  const dimensions = grouping.length ? [...grouping.filter(item => item.id !== "category"), {id: "category" as const, label: "Category"}] : [];
  const headers = grouping.length ? [...dimensions.map(item => [item.id, item.label]), ["members", "Members"], ["payments", "Payments"], ["premium_paid", "Premium paid (UGX)"]] : premiumColumns;
  const statusColumn = headers.findIndex(([key]) => key === "payment_status");
  const baseRecords = grouping.length ? aggregatePremiumRows(filtered, dimensions.map(item => item.id)) : filtered.map(row => premiumColumns.map(([key]) => row[key]));
  const records = statusColumn >= 0 && statusSort !== "NONE" ? sortPremiumRowsByStatus(baseRecords, statusColumn, statusSort) : baseRecords;
  const formatted = records.map(row => row.map((value, index) => premiumValue(headers[index][0], value)));
  useImperativeHandle(reportRef, () => ({ exportCSV: () => {
    const escape = (value: string) => `"${value.replace(/^[=+@\-]/, "'$&").replaceAll('"', '""')}"`;
    const csv = [headers.map(([, label]) => label), ...formatted].map(row => row.map(escape).join(",")).join("\r\n");
    const url = URL.createObjectURL(new Blob(["\uFEFF" + csv], { type: "text/csv;charset=utf-8;" }));
    const link = document.createElement("a"); link.href = url; link.download = `cbhf-premium-payments-${end}.csv`; link.click(); URL.revokeObjectURL(url);
  } }));
  return <section aria-label="Premium payments report">
    {loading ? <div role="status" aria-label="Loading premium payments report"><DataTableSkeleton columnCount={headers.length} rowCount={10} showHeader={false} showToolbar={false} /></div> : error ? <InlineNotification kind="error" title="Could not load premium payments report" subtitle={error} hideCloseButton /> : <>
      <p className="premium-report-summary" role="status">{new Set(filtered.map(row => row.member_id)).size.toLocaleString()} members · {filtered.reduce((total, row) => total + row.premium_paid, 0).toLocaleString("en-UG", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} UGX paid</p>
      <p className="overview-detail-note">Premium paid per client = total premium payment ÷ number of clients covered on the household’s package. Each payment is shown separately; grouped amounts show the sum of client allocations.</p>
      <TableContainer className="membership-table-container"><div className="membership-table-scroll" tabIndex={0} role="region" aria-label="Premium payments table, scroll to see all columns">
        <Table size="md" useZebraStyles aria-label="Premium payments report results">
          <TableHead><TableRow>{headers.map(([key, label]) => key === "payment_status"
            ? <TableHeader key={key} scope="col" isSortable isSortHeader sortDirection={statusSort} onClick={() => setStatusSort(current => current === "ASC" ? "DESC" : "ASC")}>{label}</TableHeader>
            : <TableHeader key={key} scope="col">{label}</TableHeader>)}</TableRow></TableHead>
          <TableBody>{formatted.slice((page - 1) * pageSize, page * pageSize).map((row, index) => <TableRow key={index}>{row.map((value, cell) => { const key = headers[cell][0]; return <TableCell key={key}>{key === "payment_status" && value ? <PaymentStatusCell status={value} /> : value}</TableCell>; })}</TableRow>)}
            {!records.length && <TableRow><TableCell colSpan={headers.length}>No premium records match these filters.</TableCell></TableRow>}
          </TableBody>
        </Table>
      </div><Pagination page={page} pageSize={pageSize} pageSizes={TABLE_PAGE_SIZES} totalItems={records.length} itemsPerPageText="Items per page:" backwardText="Previous page" forwardText="Next page" onChange={({ page, pageSize }) => { setPage(page); setPageSize(pageSize); }} /></TableContainer>
    </>}
  </section>;
}
