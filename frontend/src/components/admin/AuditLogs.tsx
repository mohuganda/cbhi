import { useCallback, useEffect, useState } from "react";
import { Button, InlineNotification, Pagination, Select, SelectItem, TextInput } from "@carbon/react";
import { Edit } from "@carbon/icons-react";
import { ListPage, PageHeading, TableSearch } from "../layout/ListPage";
import { listAuditLogs, type AuditEntry } from "../../api/users";

// Tables the audit log records, with readable names.
export const auditTables: Record<string, string> = {
  user_role: "Role assignments", user_organization: "Unit assignments", role_privilege: "Role privileges", role: "Roles", user: "Users",
  member: "Members", policy_member: "Enrolments", premium_invoice: "Invoices", premium_payment: "Payments", service_encounter: "Encounters",
  service_utilization: "Services used", group: "Groups", group_member: "Group memberships", scheme: "Schemes", policy: "Packages", organization: "Organisations",
};
const operations: Record<string, string> = { INSERT: "Added", UPDATE: "Changed", DELETE: "Removed" };
// Bookkeeping columns that change on every write and say nothing about the change.
const quiet = new Set(["updated_at", "updated_by", "created_at", "uuid"]);
const show = (value: unknown) => value === null || value === undefined || value === "" ? "—" : typeof value === "object" ? JSON.stringify(value) : String(value);

/** Fields that differ between before and after; an added or removed record lists every field it had. */
export function changedFields(entry: AuditEntry) {
  const before = entry.before ?? {}, after = entry.after ?? {};
  return [...new Set([...Object.keys(before), ...Object.keys(after)])]
    .filter((key) => !quiet.has(key) && JSON.stringify(before[key]) !== JSON.stringify(after[key]))
    .map((key) => ({ key, before: show(before[key]), after: show(after[key]) }));
}

/** Audit Logs: who changed what and when, inside the viewer's organisation units (needs AUDIT_LOG_VIEW). */
export function AuditLogs({ searchQuery, onSearchChange }: { searchQuery: string; onSearchChange: (value: string) => void }) {
  const [entries, setEntries] = useState<AuditEntry[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [table, setTable] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [selected, setSelected] = useState<AuditEntry | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    setLoading(true); setError("");
    try { const result = await listAuditLogs({ table, actor: searchQuery.trim(), from, to, page, page_size: pageSize }); setEntries(result.items); setTotal(result.total); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not load the audit log."); }
    finally { setLoading(false); }
  }, [table, searchQuery, from, to, page, pageSize]);
  useEffect(() => { void load(); }, [load]);
  useEffect(() => { setPage(1); }, [table, searchQuery, from, to]);
  const fields = selected ? changedFields(selected) : [];
  return <ListPage className="actions-table-page">
    <PageHeading><div><h1>Audit Logs</h1><p>Who changed what and when, in your organisation units. Entries cannot be edited or removed.</p></div><div className="users-heading-actions">
      <TableSearch id="audit-actor-search" label="Search by who made the change" placeholder="Search by user" value={searchQuery} onChange={onSearchChange} />
      <Select id="audit-table" labelText="Record type" hideLabel size="md" value={table} onChange={(event) => setTable(event.target.value)}><SelectItem value="" text="All records" />{Object.entries(auditTables).map(([key, label]) => <SelectItem key={key} value={key} text={label} />)}</Select>
      <TextInput id="audit-from" labelText="From" hideLabel type="date" size="md" value={from} onChange={(event) => setFrom(event.target.value)} />
      <TextInput id="audit-to" labelText="To" hideLabel type="date" size="md" value={to} min={from || undefined} onChange={(event) => setTo(event.target.value)} />
    </div></PageHeading>
    {error && <><InlineNotification kind="error" title="Could not load the audit log" subtitle={error} hideCloseButton /><Button kind="ghost" onClick={() => void load()}>Retry</Button></>}
    <div className="resource-master-detail"><div className="resource-table-wrap"><table className="resource-table"><thead><tr><th>When</th><th>Who</th><th>What</th><th>Record</th><th>Organisation unit</th></tr></thead><tbody>
      {entries.map((entry) => <tr key={entry.id} className={selected?.id === entry.id ? "selected" : ""} onClick={() => setSelected(entry)}>
        <td>{new Date(entry.occurred_at).toLocaleString()}</td><td>{entry.actor}</td><td>{operations[entry.operation]} {(auditTables[entry.table_name] ?? entry.table_name).toLowerCase()}</td><td>{entry.record_id ?? "—"}</td><td>{entry.organisation_unit_name || (entry.organisation_unit_id ? `#${entry.organisation_unit_id}` : "National")}</td>
      </tr>)}
    </tbody></table>
      {loading && <div className="resource-empty" role="status"><Edit size={28} /><p>Loading the audit log…</p></div>}
      {!loading && !error && !entries.length && <div className="resource-empty"><Edit size={28} /><p>No changes match these filters.</p></div>}
    </div><aside className={`resource-context${selected ? " open" : ""}`} aria-hidden={!selected}>{selected ? <>
      <header><h2>{operations[selected.operation]} {(auditTables[selected.table_name] ?? selected.table_name).toLowerCase()}</h2><button aria-label="Close details" onClick={() => setSelected(null)}>×</button></header>
      <dl>{[["When", new Date(selected.occurred_at).toLocaleString()], ["Who", selected.actor], ["Record", String(selected.record_id ?? "—")], ["Organisation unit", selected.organisation_unit_name || "National"]].map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>
      <table className="audit-changes"><thead><tr><th>Field</th><th>Before</th><th>After</th></tr></thead><tbody>
        {fields.map((field) => <tr key={field.key}><td>{field.key}</td><td>{field.before}</td><td>{field.after}</td></tr>)}
      </tbody></table>
      {!fields.length && <p>No field values changed.</p>}
    </> : <div className="context-empty"><div><Edit size={34} /></div><h2>No change selected</h2><p>Select a change to see the fields before and after.</p></div>}</aside></div>
    <Pagination page={page} pageSize={pageSize} pageSizes={[25, 50, 100]} totalItems={total} onChange={({ page: next, pageSize: size }) => { setPage(next); setPageSize(size); }} />
  </ListPage>;
}
