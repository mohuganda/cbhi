import { useCallback, useEffect, useMemo, useState } from "react";
import { Button, InlineNotification, NumberInput, Select, SelectItem, Tag } from "@carbon/react";
import { Download, UserMultiple } from "@carbon/icons-react";
import { ListPage, PageHeading, TableSearch } from "../layout/ListPage";
import { getAccessReview, type AccessReviewEntry, type AccessReviewFlag } from "../../api/users";

export const flagLabels: Record<AccessReviewFlag, string> = {
  dormant: "Dormant", never_signed_in: "No sign-in recorded", inactive_with_roles: "Inactive with roles", no_roles: "No roles",
};
const flagColours: Record<AccessReviewFlag, "red" | "gray" | "magenta" | "cool-gray"> = { dormant: "red", never_signed_in: "gray", inactive_with_roles: "magenta", no_roles: "cool-gray" };
const day = (value: string | null) => value ? new Date(value).toLocaleDateString() : "";

/** One row per role assignment (users with none get one row), for recertification sign-off. */
export function accessReviewCSV(users: AccessReviewEntry[]) {
  const escape = (value: string | number) => { const text = String(value); return /[",\r\n]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text; };
  const rows: (string | number)[][] = [["Username", "Full name", "Email", "Organisation unit", "Status", "Last sign-in", "Idle days", "Role", "Assigned", "Assigned by", "Ends", "Flags"]];
  for (const user of users) {
    const base = [user.username, user.full_name, user.email, user.organisation_unit_name, user.status, day(user.last_login_at), user.inactive_days];
    const flags = user.flags.map((flag) => flagLabels[flag]).join("; ");
    if (!user.assignments.length) rows.push([...base, "", "", "", "", flags]);
    for (const a of user.assignments) rows.push([...base, a.role_name, day(a.assigned_at), a.assigned_by, day(a.ends_at), flags]);
  }
  return "﻿" + rows.map((row) => row.map(escape).join(",")).join("\r\n");
}

/** Access Review: who holds which role in the administrator's units, and when they last signed in. */
export function AccessReview({ searchQuery, onSearchChange }: { searchQuery: string; onSearchChange: (value: string) => void }) {
  const [users, setUsers] = useState<AccessReviewEntry[]>([]);
  const [dormantDays, setDormantDays] = useState<number | undefined>();
  const [flag, setFlag] = useState<AccessReviewFlag | "">("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const load = useCallback(async (days?: number) => {
    setLoading(true); setError("");
    try { const result = await getAccessReview(days); setUsers(result.users); setDormantDays(result.dormant_days); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not load the access review."); }
    finally { setLoading(false); }
  }, []);
  useEffect(() => { void load(); }, [load]);
  const counts = useMemo(() => Object.fromEntries((Object.keys(flagLabels) as AccessReviewFlag[]).map((key) => [key, users.filter((user) => user.flags.includes(key)).length])) as Record<AccessReviewFlag, number>, [users]);
  const query = searchQuery.trim().toLowerCase();
  const shown = users.filter((user) => (!flag || user.flags.includes(flag)) && (!query || `${user.username} ${user.full_name} ${user.email}`.toLowerCase().includes(query)));
  function download() {
    const url = URL.createObjectURL(new Blob([accessReviewCSV(shown)], { type: "text/csv;charset=utf-8;" }));
    const anchor = document.createElement("a"); anchor.href = url; anchor.download = `access-review-${new Date().toISOString().slice(0, 10)}.csv`;
    document.body.appendChild(anchor); anchor.click(); anchor.remove(); URL.revokeObjectURL(url);
  }
  return <ListPage className="actions-table-page">
    <PageHeading><div><h1>Access Review</h1><p>Who holds which role in your organisation units, and when they last signed in. Download it to recertify access.</p></div><div className="users-heading-actions">
      <TableSearch id="access-review-search" label="Search users" placeholder="Search by user" value={searchQuery} onChange={onSearchChange} />
      <Select id="access-review-flag" labelText="Show" hideLabel size="md" value={flag} onChange={(event) => setFlag(event.target.value as AccessReviewFlag | "")}><SelectItem value="" text="All users" />{(Object.keys(flagLabels) as AccessReviewFlag[]).map((key) => <SelectItem key={key} value={key} text={`${flagLabels[key]} (${counts[key]})`} />)}</Select>
      {dormantDays !== undefined && <NumberInput id="access-review-days" label="Dormant after (days)" hideSteppers size="md" min={1} max={3650} value={dormantDays} onBlur={(event) => { const days = Number((event.target as HTMLInputElement).value); if (Number.isInteger(days) && days >= 1 && days <= 3650 && days !== dormantDays) void load(days); }} />}
      <Button kind="tertiary" size="md" renderIcon={Download} disabled={!shown.length} onClick={download}>Download CSV</Button>
    </div></PageHeading>
    {error && <><InlineNotification kind="error" title="Could not load the access review" subtitle={error} hideCloseButton /><Button kind="ghost" onClick={() => void load(dormantDays)}>Retry</Button></>}
    <div className="resource-table-wrap"><table className="resource-table access-review"><thead><tr><th>User</th><th>Organisation</th><th>Status</th><th>Last sign-in</th><th>Idle days</th><th>Roles</th><th>Flags</th></tr></thead><tbody>
      {shown.map((user) => <tr key={user.user_uuid}>
        <td><strong>{user.username}</strong>{user.full_name && <div>{user.full_name}</div>}</td>
        <td>{user.organisation_unit_name}</td>
        <td>{user.is_active && user.status.toLowerCase() === "active" ? "Active" : user.status || "Inactive"}</td>
        <td>{user.last_login_at ? new Date(user.last_login_at).toLocaleString() : "No sign-in recorded"}</td>
        <td>{user.inactive_days}</td>
        <td>{user.assignments.length ? <ul>{user.assignments.map((a, index) => <li key={index}>{a.role_name}</li>)}</ul> : "—"}</td>
        <td>{user.flags.map((key) => <Tag key={key} size="sm" type={flagColours[key]}>{flagLabels[key]}</Tag>)}</td>
      </tr>)}
    </tbody></table>
      {loading && <div className="resource-empty" role="status"><UserMultiple size={28} /><p>Loading the access review…</p></div>}
      {!loading && !error && !shown.length && <div className="resource-empty"><UserMultiple size={28} /><p>No users match these filters.</p></div>}
    </div>
  </ListPage>;
}
