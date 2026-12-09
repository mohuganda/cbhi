import { formatNumber } from "../../utils/numberFormat";
import { deleteRecords, type DeletableResource } from "../../api/delete";
import { PolicyEditPanel } from "./PolicyEditPanel";
import { useToast } from "../layout/AppLayout";
import { ListPage, ListPageFooter, PageHeading, TablePagination, TableSearch, TABLE_PAGE_SIZES, usePagination } from "../layout/ListPage";
import { RegistrationModal } from "../layout/Registration";
import { useConfirm } from "../layout/AppLayout";
import { useEffect, useMemo, useState } from "react";
import { Button, Checkbox, InlineNotification, Select, SelectItem } from "@carbon/react";
import { Add, Edit, Filter, Group, Location, Plan, Security, TrashCan, UserFollow, UserMultiple } from "@carbon/icons-react";
import { listGroups, listMembers, listMemberPolicyEnrollments, listOrganisationPage, listPolicies, listResourceLocations, listSchemes } from "../../api/resources";
import { GroupCreatePanel } from "./GroupCreatePanel";
import { GroupEditPanel } from "./GroupEditPanel";
import { MemberCreatePanel } from "./MemberCreatePanel";
import { MemberEditPanel } from "./MemberEditPanel";
import { OrganisationCreatePanel } from "./OrganisationCreatePanel";
import { SchemePackagesPanel } from "./SchemePackagesPanel";
import { PackageServicesPanel } from "./PackageServicesPanel";
import { SchemeCreatePanel } from "./SchemeCreatePanel";
import { PolicyCreatePanel } from "./PolicyCreatePanel";
import { PolicyMemberEnrollPanel } from "./PolicyMemberEnrollPanel";
import { PolicyMemberEditPanel } from "./PolicyMemberEditPanel";
import { MemberDependantsPanel } from "./MemberDependantsPanel";
import { GroupMemberAssignPanel } from "./GroupMemberAssignPanel";
import type { GroupRecord, MemberRecord, SchemeRecord } from "../../api/resources";

type ResourceName = "Members" | "Groups" | "Organisations" | "Schemes" | "Policies" | "Locations";
type Row = Record<string, unknown> & { id: number };

const configs: Record<ResourceName, { description: string; columns: [string, string][]; icon: typeof Group; action: string }> = {
  Members: { description: "View registered CBHF members and manage package enrollments.", icon: UserMultiple, action: "Add member", columns: [["number", "Member number"], ["name", "Full name"], ["gender", "Sex"], ["phone", "Phone"], ["group_name", "Group"], ["scheme_name", "Scheme"], ["organisation_name", "Organisation"]] },
  Groups: { description: "View community insurance groups and register new groups.", icon: Group, action: "Add group", columns: [["group_name", "Group name"], ["facility_name", "Facility"], ["total_members", "Total members"], ["registration_number", "Registration number"], ["phone_number", "Phone"]] },
  Organisations: { description: "View facilities participating in the CBHF programme.", icon: Group, action: "Add facility", columns: [["code", "Code"], ["name", "Facility"], ["type_name", "Type"], ["phone_number", "Phone"], ["email", "Email"]] },
  Schemes: { description: "Manage insurance schemes under participating facilities.", icon: Plan, action: "Add scheme", columns: [["scheme_code", "Scheme code"], ["name", "Scheme"], ["scheme_type", "Type"], ["organisation_name", "Facility"]] },
  Policies: { description: "Create and manage packages issued under insurance schemes.", icon: Security, action: "Add package", columns: [["policy_code", "Package code"], ["name", "Package"], ["scheme_name", "Scheme"], ["premium_summary", "Premium (UGX)"], ["effective_date", "Effective date"]] },
  Locations: { description: "Browse the administrative locations configured for enrolment and reporting.", icon: Location, action: "Location transaction", columns: [["code", "Code"], ["country", "Country"], ["sub_region", "Sub-region"], ["district", "District"], ["village", "Village"]] },
};

function formatCellValue(key: string, value: unknown) {
  if (typeof value === "number") return formatNumber(value);
  const text = String(value ?? "").trim();
  if (!text) return "—";
  if (key === "effective_date") return text.slice(0, 10);
  return key === "gender" ? text.charAt(0).toUpperCase() + text.slice(1).toLowerCase() : text;
}

export function ResourceBrowser({ resource, onOpenOperations, onOpenMember, createdBy, createdByID, searchQuery, onSearchChange }: { resource: ResourceName; onOpenOperations: () => void; onOpenMember?: (memberNumber: string) => void; createdBy: string; createdByID: number; searchQuery: string; onSearchChange: (value: string) => void }) {
  const [rows, setRows] = useState<Row[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [selected, setSelected] = useState<number[]>([]);
  const toast = useToast();
  // Action outcomes are toasts.
  const setNotice = (message: string) => toast.success(message);
  const [deleting, setDeleting] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(TABLE_PAGE_SIZES[0]);
  const [total, setTotal] = useState(0);
  const [schemePackages, setSchemePackages] = useState<{ id: number; name: string } | null>(null);
  const [packagesRevision, setPackagesRevision] = useState(0);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState(false);
  const [enrolling, setEnrolling] = useState(false);
  const [editingEnrollment, setEditingEnrollment] = useState(false);
  const [enrollmentCheck, setEnrollmentCheck] = useState<{ memberID: number; enrolled: boolean } | null>(null);
  const [addingDependant, setAddingDependant] = useState(false);
  const [assigningGroup, setAssigningGroup] = useState(false);
  const [statusFilter, setStatusFilter] = useState("all");
  const config = configs[resource];
  const Icon = config.icon;

  function load() {
    setLoading(true); setError("");
    let request: Promise<Row[]>;
    if (resource === "Members") {
      request = listMembers().then((records) => records.map((record) => ({ ...record, name: `${record.first_name} ${record.last_name}`, phone: record.primary_phone_number })));
    } else if (resource === "Groups") {
      request = listGroups().then((records) => records.map((record) => ({ ...record })));
    } else if (resource === "Organisations") {
      request = listOrganisationPage(page, pageSize).then((result) => { setTotal(result.total); return result.items.map((record) => ({ ...record })); });
    } else if (resource === "Schemes") {
      request = listSchemes().then((records) => records.map((record) => ({ ...record })));
    } else if (resource === "Policies") {
      request = listPolicies().then((records) => records.map((record) => ({
        ...record,
        premium_summary: record.premiums?.map((premium) => `${premium.premium_amount.toLocaleString("en-UG", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} / ${premium.payment_frequency.toLowerCase().replaceAll("_", "-")}`).join("; ") || "Not configured",
      })));
    } else {
      request = listResourceLocations(page, pageSize).then((result) => {
        setTotal(result.total);
        return result.items.map((record) => ({ ...record }));
      });
    }
    request.then(setRows).catch((cause: Error) => setError(cause.message)).finally(() => setLoading(false));
  }

  useEffect(() => { setPage(1); setSchemePackages(null); }, [resource]);
  useEffect(() => { setSelected([]); setEnrolling(false); setEditingEnrollment(false); setAssigningGroup(false); setStatusFilter("all"); load(); }, [resource, page, pageSize]);
  const visible = useMemo(() => rows.filter((row) => JSON.stringify(row).toLowerCase().includes(searchQuery.toLowerCase()) && (statusFilter === "all" || (resource === "Organisations" ? String(row.type_name ?? "").toLowerCase() === statusFilter : String(row.status ?? "").toLowerCase() === statusFilter))), [rows, searchQuery, statusFilter, resource]);
  const organisationTypes = useMemo(() => [...new Set(rows.map((row) => String(row.type_name ?? "")).filter(Boolean))].sort(), [rows]);
  const managed = true;
  const displayResource = resource === "Policies" ? "Packages" : resource === "Organisations" ? "Facilities" : resource;
  const singular = resource === "Organisations" ? "facility" : resource === "Policies" ? "package" : resource.toLowerCase().replace(/s$/, "");
  const selectedRows = rows.filter((row) => selected.includes(row.id));
  const selectedRow = selectedRows.length === 1 ? selectedRows[0] : null;
  const selectedMemberID = resource === "Members" ? selectedRow?.id : undefined;
  const enrollmentKnown = selectedMemberID !== undefined && enrollmentCheck?.memberID === selectedMemberID;
  const hasEnrollment = enrollmentKnown && enrollmentCheck.enrolled;
  const canEnroll = enrollmentKnown && !enrollmentCheck.enrolled;

  useEffect(() => {
    let cancelled = false;
    setEnrollmentCheck(null);
    if (selectedMemberID !== undefined) {
      listMemberPolicyEnrollments(selectedMemberID)
        .then((enrollments) => { if (!cancelled) setEnrollmentCheck({ memberID: selectedMemberID, enrolled: enrollments.length > 0 }); })
        .catch((cause: Error) => { if (!cancelled) setError(cause.message); });
    }
    return () => { cancelled = true; };
  }, [selectedMemberID, rows]);

  const serverPaged = ["Locations", "Organisations"].includes(resource);
  const clientPaging = usePagination(visible, `${resource}|${searchQuery}|${statusFilter}`);
  const shownRows = serverPaged ? visible : clientPaging.pageItems;
  const allVisibleSelected = shownRows.length > 0 && shownRows.every((row) => selected.includes(row.id));
  const usesPersistentActions = ["Members", "Groups", "Organisations", "Schemes", "Policies"].includes(resource);

  function toggle(id: number, checked: boolean) {
    setEditing(false);
    setEnrolling(false);
    setEditingEnrollment(false);
    setSelected((current) => checked ? [...new Set([...current, id])] : current.filter((item) => item !== id));
  }

  function toggleAll(checked: boolean) {
    const visibleIds = shownRows.map((row) => row.id);
    setSelected((current) => checked ? [...new Set([...current, ...visibleIds])] : current.filter((id) => !visibleIds.includes(id)));
  }

  function perform(message: string, openOperations = false) {
    setNotice(message);
    if (openOperations) onOpenOperations();
  }

  const confirm = useConfirm();
  async function deleteRows(records = selectedRows) {
    if (deleting || !records.length || !(await confirm({ title: `Delete ${records.length} ${singular}${records.length === 1 ? "" : "s"}?`, body: "Records will be retained in the database.", confirmLabel: "Delete", danger: true }))) return;
    setDeleting(true); setError("");
    try {
      const result = await deleteRecords(resource.toLowerCase() as DeletableResource, records.map((row) => row.id));
      setSelected([]); setEditing(false); setSchemePackages(null);
      if (result.deleted) setNotice(`${result.deleted} record${result.deleted === 1 ? "" : "s"} deleted.`);
      load();
      if (result.errors.length) toast.error(`${result.errors.length} deletion${result.errors.length === 1 ? "" : "s"} failed`, result.errors[0]);
    } finally { setDeleting(false); }
  }

  return <ListPage className={`resource-${resource.toLowerCase()}${usesPersistentActions ? " actions-table-page" : ""}`}>
    <PageHeading><div><h1>{displayResource}</h1><p>{config.description}</p></div><div className="users-heading-actions"><TableSearch id={`${resource}-search`} label={`Search ${displayResource.toLowerCase()}`} placeholder={resource === "Members" ? "Type here to search members" : undefined} value={searchQuery} onChange={onSearchChange} />{["Groups", "Members", "Organisations", "Schemes", "Policies"].includes(resource) ? <div className="filter-control"><Filter size={16} /><Select id={`${resource}-filter`} labelText={`${displayResource} filter`} hideLabel value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)} size="md"><SelectItem value="all" text="Filter" />{resource === "Organisations" ? organisationTypes.map((type) => <SelectItem key={type} value={type.toLowerCase()} text={type} />) : <><SelectItem value="active" text="Active" /><SelectItem value="pending" text="Pending" /><SelectItem value="inactive" text="Inactive" /></>}</Select></div> : <Button className="diagram-filter-button" kind="secondary" size="md" renderIcon={Filter} onClick={() => toast.info(`Use the search box to filter ${resource.toLowerCase()}.`)}>Filter</Button>}<Button className="diagram-primary-action" kind="primary" size="md" renderIcon={Add} onClick={["Groups", "Members", "Organisations", "Schemes", "Policies"].includes(resource) ? () => { setCreating(true); setEditing(false); setEnrolling(false); setSelected([]); } : onOpenOperations}>{config.action}</Button></div></PageHeading>
    {error && <InlineNotification kind="error" lowContrast title={`Could not load ${displayResource.toLowerCase()}`} subtitle={error} onClose={() => setError("")} />}
    <RegistrationModal layout="entity" open={resource === "Schemes" && !!schemePackages} onClose={() => setSchemePackages(null)} size="lg">
      {resource === "Schemes" && schemePackages && <PolicyCreatePanel key={schemePackages.id} scheme={schemePackages} createdBy={createdBy} onClose={() => setSchemePackages(null)} onCreated={() => { setSchemePackages(null); setPackagesRevision((value) => value + 1); setNotice("Package created successfully."); }} />}
    </RegistrationModal>
    <RegistrationModal  open={resource === "Members" && creating} onClose={() => setCreating(false)} size="lg">
      <MemberCreatePanel createdBy={createdBy} onClose={() => setCreating(false)} onCreated={() => { setCreating(false); setNotice("Member registered successfully."); load(); }} />
    </RegistrationModal>
    <RegistrationModal layout="group" open={resource === "Groups" && creating} onClose={() => setCreating(false)} size="md">
      <GroupCreatePanel createdBy={createdBy} onClose={() => setCreating(false)} onCreated={() => { setCreating(false); setNotice("Group registered successfully."); load(); }} />
    </RegistrationModal>
    <RegistrationModal layout="entity" open={resource === "Schemes" && creating} onClose={() => setCreating(false)} size="md">
      {resource === "Schemes" && creating && <SchemeCreatePanel createdBy={createdByID} onClose={() => setCreating(false)} onCreated={() => { setCreating(false); setNotice("Scheme registered successfully."); load(); }} onPackagesChanged={() => setPackagesRevision((value) => value + 1)} />}
    </RegistrationModal>
    <RegistrationModal layout="entity" open={resource === "Policies" && creating} onClose={() => setCreating(false)} size="md">
      {resource === "Policies" && creating && <PolicyCreatePanel createdBy={createdBy} onClose={() => setCreating(false)} onCreated={() => { setCreating(false); setNotice("Package created successfully."); load(); }} />}
    </RegistrationModal>
    <RegistrationModal layout="organisation" open={resource === "Organisations" && creating} onClose={() => setCreating(false)} size="md">
      <OrganisationCreatePanel createdBy={createdBy} onClose={() => setCreating(false)} onCreated={() => { setCreating(false); setNotice("Facility registered successfully."); load(); }} />
    </RegistrationModal>
    <RegistrationModal layout="entity" open={resource === "Schemes" && editing && Boolean(selectedRow)} onClose={() => setEditing(false)} size="md">
      {resource === "Schemes" && editing && selectedRow && <SchemeCreatePanel key={selectedRow.id} initial={selectedRow as unknown as SchemeRecord} createdBy={createdByID} onPackagesChanged={() => setPackagesRevision((value) => value + 1)} onClose={() => setEditing(false)} onCreated={() => { setEditing(false); setNotice("Scheme updated successfully."); load(); }} />}
    </RegistrationModal>
    <RegistrationModal layout="entity" open={resource === "Policies" && editing && Boolean(selectedRow)} onClose={() => setEditing(false)}>
      {resource === "Policies" && editing && selectedRow && <PolicyEditPanel key={selectedRow.id} id={selectedRow.id} updatedBy={createdBy} onClose={() => setEditing(false)} onUpdated={() => { setEditing(false); setNotice("Package updated successfully."); setPackagesRevision((value) => value + 1); load(); }} />}
    </RegistrationModal>
    <RegistrationModal layout="group" open={resource === "Groups" && editing && Boolean(selectedRow)} onClose={() => setEditing(false)} size="md">
      {selectedRow && <GroupEditPanel group={selectedRow as unknown as GroupRecord} updatedBy={createdBy} onClose={() => setEditing(false)} onUpdated={() => { setEditing(false); setNotice("Group updated successfully."); load(); }} />}
    </RegistrationModal>
    <RegistrationModal layout="member" open={resource === "Members" && editing && Boolean(selectedRow)} onClose={() => setEditing(false)} size="lg">
      {selectedRow && <MemberEditPanel member={selectedRow as unknown as MemberRecord} updatedBy={createdBy} onClose={() => setEditing(false)} onAddDependant={selectedRow.is_principal ? () => { setEditing(false); setAddingDependant(true); } : undefined} onUpdated={() => { setEditing(false); setNotice("Member updated successfully."); load(); }} />}
    </RegistrationModal>
    <RegistrationModal layout="edit" open={resource === "Members" && enrolling && Boolean(selectedRow)} onClose={() => setEnrolling(false)} size="md" aria-label="Enroll member in package">
      {resource === "Members" && enrolling && selectedRow && <PolicyMemberEnrollPanel key={selectedRow.id} member={selectedRow as unknown as MemberRecord} createdBy={createdBy} onClose={() => setEnrolling(false)} onEnrolled={() => { setEnrolling(false); setNotice("Member enrolled in package successfully."); load(); }} />}
    </RegistrationModal>
    <RegistrationModal layout="edit" open={resource === "Members" && editingEnrollment && hasEnrollment} onClose={() => setEditingEnrollment(false)} size="md">
      {selectedRow && <PolicyMemberEditPanel member={selectedRow as unknown as MemberRecord} updatedBy={createdBy} onClose={() => setEditingEnrollment(false)} onUpdated={() => { setEditingEnrollment(false); setNotice("Member enrollment updated successfully."); load(); }} />}
    </RegistrationModal>
    <RegistrationModal  open={resource === "Members" && addingDependant && Boolean(selectedRow)} onClose={() => setAddingDependant(false)} size="lg">
      {selectedRow && <MemberCreatePanel dependentOf={selectedRow as unknown as MemberRecord} createdBy={createdBy} onClose={() => setAddingDependant(false)} onCreated={() => { setAddingDependant(false); setNotice("Dependant registered and linked successfully."); load(); }} />}
    </RegistrationModal>
    <RegistrationModal layout="edit" open={resource === "Members" && assigningGroup && Boolean(selectedRow)} onClose={() => setAssigningGroup(false)} size="md">
      {selectedRow && <GroupMemberAssignPanel member={selectedRow as unknown as MemberRecord} createdBy={createdBy} onClose={() => setAssigningGroup(false)} onAssigned={() => { setAssigningGroup(false); setNotice("Member assigned to group successfully."); load(); }} />}
    </RegistrationModal>
    {managed && selected.length > 0 && <div className={`selection-toolbar resource-selection-toolbar${usesPersistentActions ? " resource-actions-bar" : ""}`}><strong>{selected.length} {singular}{selected.length > 1 ? "s" : ""} selected</strong>
      {selected.length === 1 && <Button kind="ghost" size="sm" renderIcon={Edit} onClick={() => ["Groups", "Members", "Policies", "Schemes"].includes(resource) ? setEditing(true) : perform(`Editing ${String(selectedRow?.name ?? selectedRow?.group_name)}.`)}>Edit</Button>}
      {resource === "Schemes" && selectedRow && <><Button kind="ghost" size="sm" renderIcon={Add} onClick={() => setSchemePackages({ id: selectedRow.id, name: String(selectedRow.name) })}>Add package</Button></>}
      {resource === "Members" && canEnroll && <Button kind="ghost" size="sm" renderIcon={UserFollow} onClick={() => { setEnrolling(true); setEditing(false); setEditingEnrollment(false); }}>Enroll in package</Button>}
      {resource === "Members" && selected.length === 1 && Boolean(selectedRow?.is_principal) && <Button kind="ghost" size="sm" renderIcon={UserFollow} onClick={() => { setAddingDependant(true); setEditing(false); setEnrolling(false); setEditingEnrollment(false); }}>Add dependant</Button>}
      {resource === "Members" && hasEnrollment && <Button kind="ghost" size="sm" renderIcon={Edit} onClick={() => { setEditingEnrollment(true); setEnrolling(false); setEditing(false); }}>Edit enrollment</Button>}
      {resource === "Members" && selected.length === 1 && <Button kind="ghost" size="sm" renderIcon={Group} onClick={() => { setAssigningGroup(true); setEditing(false); setEnrolling(false); setEditingEnrollment(false); setAddingDependant(false); }}>Assign to group</Button>}
      {/* Delete is disabled for now. */}
      {/* <Button kind="danger--ghost" size="sm" renderIcon={TrashCan} disabled={deleting} onClick={() => void deleteRows()}>{deleting ? "Deleting…" : "Delete"}</Button> */}
      {resource === "Groups" && <Button kind="ghost" size="sm" renderIcon={UserMultiple} onClick={() => perform("Opening member assignment transaction.", true)}>Add members</Button>}
      {resource === "Organisations" && <Button kind="ghost" size="sm" renderIcon={UserMultiple} onClick={() => perform("Facility users selected.")}>Manage users</Button>}
      {resource === "Locations" && <Button kind="ghost" size="sm" renderIcon={Group} onClick={() => perform("Related organisations selected.")}>View organisations</Button>}
      <button className="toolbar-close" aria-label="Clear selection" onClick={() => setSelected([])}>×</button>
    </div>}
        <div className={managed ? "resource-master-detail" : ""}><div className="resource-table-wrap"><table className="resource-table"><thead><tr>{managed && <th>{/* Select all is hidden: no action follows it. */}{/* <Checkbox id={`${resource}-all`} labelText={allVisibleSelected ? "Unselect all" : "Select all"} hideLabel checked={allVisibleSelected} onChange={(_, data) => toggleAll(data.checked)} /> */}</th>}{config.columns.map(([, label]) => <th key={label}>{label}</th>)}</tr></thead><tbody>{shownRows.map((row) => <tr key={row.id} className={`${selected.includes(row.id) ? "selected " : ""}${resource === "Members" ? "member-link-row" : ""}`} onClick={() => resource === "Members" && row.number && onOpenMember ? onOpenMember(String(row.number)) : managed && toggle(row.id, !selected.includes(row.id))}>{managed && <td onClick={(event) => event.stopPropagation()}><Checkbox id={`${resource}-${row.id}`} labelText={`Select record ${row.id}`} hideLabel checked={selected.includes(row.id)} onChange={(_, data) => toggle(row.id, data.checked)} /></td>}{config.columns.map(([key]) => <td key={key}>{formatCellValue(key, row[key])}</td>)}</tr>)}</tbody></table>
        {loading && <div className="resource-empty"><Icon size={28} /><p>Loading {displayResource.toLowerCase()} from the database…</p></div>}
        {!loading && !error && visible.length === 0 && <div className="resource-empty"><Icon size={28} /><p>No {displayResource.toLowerCase()} found.</p></div>}
      </div>
      {managed && <aside className={`resource-context${(editing && !["Members", "Groups", "Policies", "Schemes"].includes(resource)) ? " creating" : ""}${selectedRow ? " open" : ""}`} aria-hidden={!selectedRow}>
        {selectedRow ? <>
          <header><h2>{String(selectedRow.name ?? selectedRow.group_name ?? selectedRow.policy_code ?? selectedRow.code)}</h2><button aria-label="Close details" onClick={() => setSelected([])}>×</button></header>
          <div className="resource-context-icon"><Icon size={28} /></div>
          <dl>{config.columns.map(([key, label]) => <div key={key}><dt>{label}</dt><dd>{formatCellValue(key, selectedRow[key])}</dd></div>)}</dl>
          {resource === "Groups" && <dl>{[["male_members", "Male members"], ["female_members", "Female members"]].map(([key, label]) => <div key={key}><dt>{label}</dt><dd>{typeof selectedRow[key] === "number" ? formatNumber(selectedRow[key]) : String(selectedRow[key] ?? "—")}</dd></div>)}</dl>}
          {resource === "Schemes" && <><SchemePackagesPanel key={selectedRow.id} schemeID={selectedRow.id} refreshKey={packagesRevision} /></>}
          {resource === "Policies" && <PackageServicesPanel key={selectedRow.id} packageID={selectedRow.id} refreshKey={packagesRevision} />}
          {resource === "Members" && <MemberDependantsPanel memberID={selectedRow.id} />}
          {resource !== "Members" && resource !== "Schemes" && <Button kind="tertiary" size="sm" renderIcon={Edit} onClick={() => ["Groups", "Policies", "Schemes"].includes(resource) ? setEditing(true) : perform(`Editing ${String(selectedRow.name ?? selectedRow.group_name ?? selectedRow.policy_code ?? selectedRow.code)}.`)}>Edit {singular}</Button>}
        </> : <div className="context-empty"><div><Icon size={34} /></div><h2>{selected.length > 1 ? `${selected.length} ${displayResource.toLowerCase()} selected` : `No ${singular} selected`}</h2><p>{selected.length > 1 ? "Choose an action from the toolbar." : `Select a ${singular} to view details and available actions.`}</p></div>}
      </aside>}
    </div>
    <ListPageFooter>{serverPaged ? <TablePagination page={page} pageSize={pageSize} totalItems={total} onChange={(next, size) => { setPage(next); setPageSize(size); }} /> : clientPaging.pager}</ListPageFooter>
  </ListPage>;
}
