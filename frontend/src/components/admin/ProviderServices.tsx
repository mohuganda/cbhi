import { RegistrationHeader, useGuardedClose } from "../layout/Registration";
import { RegistrationForm } from "../layout/Registration";
import { useConfirm } from "../layout/AppLayout";
import { ListPage, ListPageFooter, PageHeading, TableSearch, usePagination } from "../layout/ListPage";
import { RegistrationModal } from "../layout/Registration";
import { FormActions, FormSection } from "../layout/Registration";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Button, Checkbox, ComboBox, InlineNotification, Select, SelectItem, TextInput, TextArea } from "@carbon/react";
import { Add, ArrowRight, Close, Filter, Hospital, Information, Plan } from "@carbon/icons-react";
import { deleteRecords } from "../../api/delete";
import { getJSON } from "../../api/client";
import { listServices, type ServiceOption } from "../../api/resources";
import "./ProviderServices.css";
import { FormattedNumberInput } from "../layout/FormattedNumberInput";
import { formatAmount } from "../../utils/numberFormat";

function currentDate() {
 const now = new Date();
 return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
}

const serviceLabel = (service: ServiceOption | null) => service ? `${service.service_name} (${service.service_code})` : "";

type Provider = { id: number; organisation_unit_id: number; name: string; code: string };
type PricedService = { id: number; provider_id: number; service_id: number; provider_name: string; service_name: string; service_code: string; service_cost: number; effective_from: string; effective_to: string | null; status: string };
export function ProviderServices({ searchQuery, onSearchChange }: { searchQuery: string; onSearchChange: (value: string) => void }) {
 const guardClose = useGuardedClose();
 const [providers, setProviders] = useState<Provider[]>([]);
 const [services, setServices] = useState<ServiceOption[]>([]);
 const [items, setItems] = useState<PricedService[]>([]);
 const [loading, setLoading] = useState(true);
 const [error, setError] = useState("");
 const [formError, setFormError] = useState("");
 const [success, setSuccess] = useState("");
 const [open, setOpen] = useState(false);
 const [saving, setSaving] = useState(false);
 const [deleting, setDeleting] = useState(false);
 const [mode, setMode] = useState("existing");
 const [selectedIDs, setSelectedIDs] = useState<number[]>([]);
 const [statusFilter, setStatusFilter] = useState("all");
 const [serviceID, setServiceID] = useState<number | null>(null);
 const [costText, setCostText] = useState("");
 const load = useCallback(async () => {
  setLoading(true); setError("");
  try {
   const [p, s, rows] = await Promise.all([getJSON<Provider[]>("/api/v1/providers"), listServices(), getJSON<PricedService[]>("/api/v1/provider-services")]);
   setProviders(p); setServices(s); setItems(rows);
  } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not load services."); }
  finally { setLoading(false); }
 }, []);
 useEffect(() => { void load(); }, [load]);
 const confirm = useConfirm();
 async function deleteSelected() {
  const count = selectedItems.length;
  if (!count || deleting || !(await confirm({ title: `Delete ${count} provider service${count === 1 ? "" : "s"}?`, body: "Records will be retained in the database.", confirmLabel: "Delete", danger: true }))) return;
  setDeleting(true); setError(""); setSuccess("");
  try {
   const result = await deleteRecords("provider-services", selectedItems.map((item) => item.id));
   setSelectedIDs([]);
   if (result.deleted) setSuccess(`${result.deleted} provider service${result.deleted === 1 ? "" : "s"} deleted.`);
   if (result.errors.length) setError(`${result.errors.length} deletion(s) failed: ${result.errors[0]}`);
   await load();
  } finally { setDeleting(false); }
 }
 async function submit(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); if (saving || !provider) return; setFormError(""); setSaving(true);
  const data = new FormData(event.currentTarget); const value = (key: string) => String(data.get(key) ?? "").trim();
  try {
   if (mode === "existing" && !serviceID) throw new Error("Select a service.");
   if (mode === "existing" && serviceID && addedServiceIDs.has(serviceID)) throw new Error("This service has already been added for this provider.");
   const serviceCost = Number(costText);
   if (!costText || Number.isNaN(serviceCost)) throw new Error("Enter a valid service cost.");
   if (value("effective_to") && value("effective_to") < value("effective_from")) throw new Error("End date cannot precede start date.");
   await getJSON("/api/v1/provider-services", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({
    provider_id: provider.id, service_cost: serviceCost, effective_from: value("effective_from"), effective_to: value("effective_to") || null, remarks: value("remarks") || null,
    ...(mode === "existing" ? { service_id: serviceID } : { service_code: value("service_code"), service_name: value("service_name"), service_type: value("service_type"), description: value("description") || null })
   }) });
   setOpen(false); setSuccess("Service and cost saved."); await load();
  } catch (cause) { setFormError(cause instanceof Error ? cause.message : "Could not save service."); }
  finally { setSaving(false); }
 }
 // The current provider is the one for the user's primary organisation, listed first.
 const provider = providers[0];
 // Services this provider already has are greyed out so they are not added twice.
 const addedServiceIDs = new Set(items.filter((item) => item.provider_id === provider?.id).map((item) => item.service_id));
 const serviceChoices = services.map((service) => ({ ...service, disabled: addedServiceIDs.has(service.id) }));
 const query = searchQuery.toLowerCase();
 const visible = items.filter((item) => `${item.service_name} ${item.service_code} ${item.provider_name}`.toLowerCase().includes(query) && (statusFilter === "all" || item.status.toLowerCase() === statusFilter));
 const { pageItems, pager } = usePagination(visible, `${searchQuery}|${statusFilter}`);
 const selectedItems = visible.filter((item) => selectedIDs.includes(item.id));
 const selected = selectedItems.length === 1 ? selectedItems[0] : undefined;
 const allPageSelected = pageItems.length > 0 && pageItems.every((item) => selectedIDs.includes(item.id));
 const toggle = (id: number, checked: boolean) => setSelectedIDs((current) => checked ? [...new Set([...current, id])] : current.filter((item) => item !== id));
 const toggleAll = (checked: boolean) => { const ids = pageItems.map((item) => item.id); setSelectedIDs((current) => checked ? [...new Set([...current, ...ids])] : current.filter((id) => !ids.includes(id))); };
 useEffect(() => { setSelectedIDs([]); }, [searchQuery, statusFilter]);
 const cost = formatAmount;
 return <ListPage className="actions-table-page">
  <PageHeading><div><h1>Services</h1><p>Manage services and costs under your organisation’s providers.</p></div><div className="users-heading-actions">
   <TableSearch id="provider-services-search" label="Search services" value={searchQuery} onChange={onSearchChange} />
   <div className="filter-control"><Filter size={16} /><Select id="provider-services-filter" labelText="Services filter" hideLabel value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)} size="md"><SelectItem value="all" text="Filter" /><SelectItem value="active" text="Active" /><SelectItem value="pending" text="Pending" /><SelectItem value="inactive" text="Inactive" /></Select></div>
   <Button className="diagram-primary-action" kind="primary" size="md" renderIcon={Add} disabled={loading || !!error || !providers.length} onClick={() => { setOpen(true); setFormError(""); setSuccess(""); setServiceID(null); setCostText(""); setMode(services.length ? "existing" : "new"); }}>Add service</Button>
  </div></PageHeading>
  {error && <><InlineNotification kind="error" title="Could not load services" subtitle={error} hideCloseButton /><Button kind="ghost" onClick={() => void load()}>Retry</Button></>}
  {success && <InlineNotification kind="success" title={success} onClose={() => setSuccess("")} />}
  {!loading && !error && !providers.length && <p className="resource-page-note">No active provider is linked to your assigned organisation. A provider must be linked before you can add services.</p>}
  {open && <RegistrationModal layout="entity" open={open} size="md" preventCloseOnClickOutside onClose={() => { if (!saving) setOpen(false); }}>
   <div className="member-create-panel entity-registration-panel">
    <RegistrationHeader eyebrow="Service management" title="Add service" description={`Capture service, cost, and validity information for ${provider?.name ?? "your organisation"}.`} busy={saving} onClose={() => setOpen(false)} />
    {formError && <InlineNotification kind="error" lowContrast title="Could not save service" subtitle={formError} onClose={() => setFormError("")} />}
    <RegistrationForm className="entity-registration-form" onSubmit={submit}>
     <div className="member-form-sections">
      <FormSection id="priced-service-section" title={<> Service information </>} icon={<Plan size={19} />}><div className="member-section-grid">
       <Select size="sm" id="priced-mode" labelText="Service" value={mode} onChange={(event) => setMode(event.target.value)} disabled={saving}><SelectItem value="existing" text="Use existing service" /><SelectItem value="new" text="Create new service" /></Select>
       {mode === "existing" ? <ComboBox<ServiceOption & { disabled: boolean }> size="sm" id="priced-service" titleText="Service name" placeholder="Search by service name or code" items={serviceChoices} itemToString={serviceLabel} helperText="Services already added for this provider are greyed out." selectedItem={serviceChoices.find((s) => s.id === serviceID) ?? null} onChange={({ selectedItem }) => setServiceID(selectedItem?.id ?? null)} shouldFilterItem={({ item, inputValue }) => serviceLabel(item).toLowerCase().includes((inputValue ?? "").trim().toLowerCase())} disabled={saving} /> : <>
        <TextInput size="sm" id="priced-name" name="service_name" labelText="Service name" required disabled={saving} />
        <TextInput size="sm" id="priced-code" name="service_code" labelText="Service code" required disabled={saving} />
        <TextInput size="sm" id="priced-type" name="service_type" labelText="Service type" required disabled={saving} />
        <TextArea id="priced-description" name="description" labelText="Description (optional)" rows={3} disabled={saving} />
       </>}
      </div></FormSection>
      <FormSection id="priced-validity-section" title={<> Cost and validity </>} icon={<Information size={19} />}><div className="member-section-grid">
       <FormattedNumberInput size="sm" id="priced-cost" labelText="Service cost (UGX / unit)" placeholder="0.00" value={costText} onValueChange={setCostText} required disabled={saving} />
       <TextInput size="sm" id="priced-from" name="effective_from" labelText="Effective from" type="date" defaultValue={currentDate()} required disabled={saving} />
       <TextInput size="sm" id="priced-to" name="effective_to" labelText="Effective to (optional)" type="date" disabled={saving} />
       <TextArea id="priced-remarks" name="remarks" labelText="Remarks (optional)" rows={3} disabled={saving} />
      </div></FormSection>
     </div>
     <FormActions><Button type="button" kind="secondary" disabled={saving} onClick={guardClose(() => setOpen(false))}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={saving || !provider}>{saving ? "Saving…" : "Save service and cost"}</Button></FormActions>
    </RegistrationForm>
   </div>
  </RegistrationModal>}
  {selectedItems.length > 0 && <div className="selection-toolbar resource-selection-toolbar resource-actions-bar">
   <strong>{selectedItems.length} service{selectedItems.length > 1 ? "s" : ""} selected</strong>
   {/* Delete is disabled for now. */}
   {/* <Button kind="danger--ghost" size="sm" disabled={deleting} onClick={() => void deleteSelected()}>{deleting ? "Deleting…" : "Delete"}</Button> */}
   <button className="toolbar-close" aria-label="Clear selection" onClick={() => setSelectedIDs([])}>×</button>
  </div>}
  <div className="resource-master-detail"><div className="resource-table-wrap"><table className="resource-table"><thead><tr><th>{/* Select all is hidden: no action follows it. */}{/* <Checkbox id="provider-services-select-all" labelText={allPageSelected ? "Unselect all" : "Select all"} hideLabel checked={allPageSelected} disabled={!pageItems.length} onChange={(_, data) => toggleAll(data.checked)} /> */}</th><th>Service code</th><th>Service</th><th>Organisation</th><th>Cost (UGX)</th><th>Effective from</th><th>Status</th></tr></thead><tbody>{!loading && !error && pageItems.map((item) => <tr key={item.id} className={selectedIDs.includes(item.id) ? "selected" : ""} onClick={() => toggle(item.id, !selectedIDs.includes(item.id))}>
   <td onClick={(event) => event.stopPropagation()}><Checkbox id={`provider-service-${item.id}`} labelText={`Select ${item.service_name}`} hideLabel checked={selectedIDs.includes(item.id)} onChange={(_, { checked }) => toggle(item.id, checked)} /></td>
   <td>{item.service_code}</td><td>{item.service_name}</td><td>{item.provider_name}</td><td>{cost(item.service_cost)}</td><td>{item.effective_from}</td><td>{item.status}</td>
  </tr>)}</tbody></table>
  {loading && <div className="resource-empty" role="status"><Hospital size={28} /><p>Loading services from the database…</p></div>}
  {!loading && !error && !visible.length && <div className="resource-empty"><Hospital size={28} /><p>{items.length ? "No services match your search or filter." : "No services found. Add a service to get started."}</p></div>}
  </div><aside className={`resource-context${selected ? " open" : ""}`} aria-hidden={!selected}>{selected ? <>
   <header><h2>{selected.service_name}</h2><button aria-label="Close details" onClick={() => setSelectedIDs([])}>×</button></header>
   <div className="resource-context-icon"><Hospital size={28} /></div>
   <dl>{[["Service code", selected.service_code], ["Organisation", selected.provider_name], ["Cost (UGX / unit)", cost(selected.service_cost)], ["Effective from", selected.effective_from], ["Effective to", selected.effective_to ?? "No end date"], ["Status", selected.status]].map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>
  </> : <div className="context-empty"><div><Hospital size={34} /></div><h2>No service selected</h2><p>Select a service to view its cost, provider and effective dates.</p></div>}</aside></div>
  <ListPageFooter>{pager}</ListPageFooter>
 </ListPage>;
}
