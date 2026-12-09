import { FormattedNumberInput } from "../layout/FormattedNumberInput";
import { REPORT_CATEGORY } from "../reports/reportCategory";
import { useEffect, useState, type FormEvent } from "react";
import { Button, Checkbox, InlineNotification, TextInput, Select, SelectItem, Modal } from "@carbon/react";
import { Building, Calendar, Money, Wallet, Save, Add, TrashCan, Download, Edit, Filter, Tag } from "@carbon/icons-react";
import { FormActions, FormSection, RegistrationForm, RegistrationModal, RegistrationHeader } from "../layout/Registration";
import { ListPage, ListPageFooter, PageHeading, TableSearch, usePagination } from "../layout/ListPage";
import { administrativeCostEntries, listAdministrativeCosts, saveAdministrativeCost, deleteAdministrativeCost, type AdministrativeCost, type FinancialDetails } from "../../api/administrativeCosts";
import "./AdministrativeCosts.css";
import { costCategories, downloadFinancialLedgerCSV, formatMonth, ledgerLines } from "./financialRecordsCSV";

const addCostsTitle = "Additional Revenue and Administrative Costs";

const currentMonth = () => {
  const date = new Date();
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}`;
};
const currency = (amount: number) => amount.toLocaleString("en-UG", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

export function AdministrativeCosts({ searchQuery = "", onSearchChange }: { searchQuery?: string; onSearchChange: (value: string) => void }) {
  const [editing, setEditing] = useState<AdministrativeCost | null>(null);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [costs, setCosts] = useState<AdministrativeCost[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [selected, setSelected] = useState<number[]>([]);
  const [deleting, setDeleting] = useState<AdministrativeCost[]>([]);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState("");
  const [monthFilter, setMonthFilter] = useState("all");
  const [facilityFilter, setFacilityFilter] = useState("all");
  const [categoryFilter, setCategoryFilter] = useState("all");
  const [typeFilter, setTypeFilter] = useState("all");
  function load() {
    setLoading(true); setError("");
    listAdministrativeCosts().then(setCosts).catch((cause: Error) => setError(cause.message)).finally(() => setLoading(false));
  }
  useEffect(load, []);
  function saved(cost: AdministrativeCost) {
    setCosts(current => [...current.filter(row => row.id !== cost.id), cost].sort((a,b) => b.month.localeCompare(a.month) || a.organisation_name.localeCompare(b.organisation_name)));
    setNotice(`Costs for ${formatMonth(cost.month)} saved for ${cost.organisation_name}.`);
    setOpen(false); setEditing(null); setBusy(false); setSelected([]);
  }
  async function remove() {
    if (!deleting.length || deleteBusy) return;
    setDeleteBusy(true); setDeleteError("");
    const removed: number[] = [];
    try {
      for (const cost of deleting) { await deleteAdministrativeCost(cost.id); removed.push(cost.id); }
      setNotice(deleting.length === 1 ? `Costs for ${formatMonth(deleting[0].month)} deleted.` : `${deleting.length} financial records deleted.`);
      setDeleting([]); setSelected([]);
    } catch (cause) { setDeleteError(cause instanceof Error ? cause.message : "Could not delete costs."); }
    finally {
      setCosts(current => current.filter(cost => !removed.includes(cost.id)));
      setDeleting(current => current.filter(cost => !removed.includes(cost.id)));
      setDeleteBusy(false);
    }
  }
  const lines = costs.flatMap(ledgerLines);
  const months = [...new Set(lines.map(line => line.cost.month))].sort((a, b) => b.localeCompare(a));
  const facilities = [...new Set(lines.map(line => line.facility))].sort((a, b) => a.localeCompare(b));
  const typeOptions = [...new Set(lines.filter(line => categoryFilter === "all" || line.costCategory === categoryFilter).map(line => line.type))].sort((a, b) => a.localeCompare(b));
  const search = searchQuery.trim().toLowerCase();
  const visibleLines = lines.filter(line =>
    (monthFilter === "all" || line.cost.month === monthFilter)
    && (facilityFilter === "all" || line.facility === facilityFilter)
    && (categoryFilter === "all" || line.costCategory === categoryFilter)
    && (typeFilter === "all" || line.type === typeFilter)
    && (!search || `${line.month} ${line.cost.organisation_name} ${line.scheme} ${line.facility} ${line.costCategory} ${line.type} ${line.revenueCategory} ${line.revenueSource} ${line.amount} ${currency(line.amount)}`.toLowerCase().includes(search)));
  const filtersActive = monthFilter !== "all" || facilityFilter !== "all" || categoryFilter !== "all" || typeFilter !== "all";
  const clearFilters = () => { setMonthFilter("all"); setFacilityFilter("all"); setCategoryFilter("all"); setTypeFilter("all"); };
  const selectedCosts = costs.filter(cost => selected.includes(cost.id));
  const { pageItems, pager } = usePagination(visibleLines, `${searchQuery}|${monthFilter}|${facilityFilter}|${categoryFilter}|${typeFilter}`);
  const pageRecordIDs = [...new Set(pageItems.map(line => line.cost.id))];
  const allVisibleSelected = pageRecordIDs.length > 0 && pageRecordIDs.every(id => selected.includes(id));
  const toggle = (id: number, checked: boolean) => setSelected(current => checked ? [...new Set([...current, id])] : current.filter(item => item !== id));
  const toggleAll = (checked: boolean) => setSelected(current => checked ? [...new Set([...current, ...pageRecordIDs])] : current.filter(id => !pageRecordIDs.includes(id)));
  const openEditor = (cost: AdministrativeCost | null) => { setEditing(cost); setBusy(false); setOpen(true); };
  return <ListPage className="administrative-costs-page actions-table-page">
    <PageHeading><div><h1>Scheme Monthly Report</h1><p>Manage revenue and monthly costs for your assigned scheme and facility.</p></div></PageHeading>
    {error && <InlineNotification kind="error" title="Could not load financial records" subtitle={error} lowContrast onClose={() => setError("")} />}
    {notice && <InlineNotification kind="success" title="Financial records updated" subtitle={notice} lowContrast onClose={() => setNotice("")} />}
    {open && <RegistrationModal open size="lg" className="financial-cost-modal" preventCloseOnClickOutside aria-label={editing ? "Edit costs" : addCostsTitle} onClose={() => { if (!busy) setOpen(false); }}>
      <FinancialCostForm record={editing} onSaved={saved} onCancel={() => { if (!busy) setOpen(false); }} onBusyChange={setBusy} />
    </RegistrationModal>}
    {deleting.length > 0 && <Modal open danger size="sm" modalHeading={deleting.length === 1 ? "Delete financial record?" : `Delete ${deleting.length} financial records?`} primaryButtonText={deleteBusy ? "Deleting…" : "Delete"} secondaryButtonText="Cancel" primaryButtonDisabled={deleteBusy} preventCloseOnClickOutside onRequestClose={() => { if (!deleteBusy) setDeleting([]); }} onRequestSubmit={() => void remove()}>
      <p>{deleting.length === 1 ? `Delete costs for ${formatMonth(deleting[0].month)} at ${deleting[0].details?.facility_name ?? deleting[0].organisation_name}?` : `Delete the ${deleting.length} selected records?`} This removes the costs and revenue entries in {deleting.length === 1 ? "this record" : "these records"}.</p>
      {deleteError && <InlineNotification kind="error" title="Could not delete record" subtitle={deleteError} hideCloseButton />}
    </Modal>}
    <section className="financial-ledger-filters" aria-label="Filter and manage financial records">
      <div className="filter-control"><Calendar size={16} /><Select id="administrative-costs-month-filter" labelText="Month" hideLabel size="md" value={monthFilter} onChange={event => setMonthFilter(event.target.value)}><SelectItem value="all" text="All months" />{months.map(month => <SelectItem key={month} value={month} text={formatMonth(month)} />)}</Select></div>
      <div className="filter-control"><Building size={16} /><Select id="administrative-costs-facility-filter" labelText="Facility" hideLabel size="md" value={facilityFilter} onChange={event => setFacilityFilter(event.target.value)}><SelectItem value="all" text="All facilities" />{facilities.map(facility => <SelectItem key={facility} value={facility} text={facility} />)}</Select></div>
      <div className="filter-control"><Filter size={16} /><Select id="administrative-costs-category-filter" labelText="Cost category" hideLabel size="md" value={categoryFilter} onChange={event => { setCategoryFilter(event.target.value); setTypeFilter("all"); }}><SelectItem value="all" text="All categories" />{costCategories.map(category => <SelectItem key={category} value={category} text={category} />)}</Select></div>
      <div className="filter-control"><Tag size={16} /><Select id="administrative-costs-type-filter" labelText="Type" hideLabel size="md" value={typeFilter} onChange={event => setTypeFilter(event.target.value)}><SelectItem value="all" text="All types" />{typeOptions.map(type => <SelectItem key={type} value={type} text={type} />)}</Select></div>
      {filtersActive && <Button kind="ghost" size="md" onClick={clearFilters}>Clear filters</Button>}
      <div className="financial-ledger-actions users-heading-actions">
        <TableSearch id="administrative-costs-search" label="Search costs" value={searchQuery} onChange={onSearchChange} />
        <Button className="financial-export-button" kind="secondary" size="md" renderIcon={Download} disabled={loading || !visibleLines.length} onClick={() => downloadFinancialLedgerCSV(visibleLines)}>Export CSV</Button>
        <Button className="diagram-primary-action" kind="primary" size="md" renderIcon={Add} onClick={() => openEditor(null)}>Generate Report</Button>
      </div>
    </section>
    {selected.length > 0 && <div className="selection-toolbar resource-selection-toolbar resource-actions-bar">
      <strong>{selected.length} record{selected.length > 1 ? "s" : ""} selected</strong>
        {selectedCosts.length === 1 && <Button kind="ghost" size="sm" renderIcon={Edit} onClick={() => openEditor(selectedCosts[0])}>Edit</Button>}
        {/* Delete is disabled for now. */}
        {/* <Button kind="danger--ghost" size="sm" renderIcon={TrashCan} onClick={() => { setDeleting(selectedCosts); setDeleteError(""); }}>Delete</Button> */}
        <button className="toolbar-close" aria-label="Clear selection" onClick={() => setSelected([])}>×</button>

    </div>}
    <section className="resource-table-wrap administrative-cost-table" aria-label="Financial ledger" aria-busy={loading}>
      <table className="resource-table"><thead><tr><th>{/* Select all is hidden: no action follows it. */}{/* <Checkbox id="administrative-costs-select-all" labelText={allVisibleSelected ? "Unselect all" : "Select all"} hideLabel checked={allVisibleSelected} disabled={!visibleLines.length} onChange={(_, data) => toggleAll(data.checked)} /> */}</th><th>Month</th><th>Created at</th><th>Facility</th><th>Scheme</th><th>Health facility</th><th>Cost Category</th><th>Type</th><th>Revenue category</th><th>Revenue source</th><th>Category</th><th>Amount (UGX)</th></tr></thead>
        <tbody>{!loading && pageItems.map(line => {
          const isSelected = selected.includes(line.cost.id);
          return <tr key={line.key} className={`financial-ledger-row${isSelected ? " selected" : ""}`} onClick={() => toggle(line.cost.id, !isSelected)}>
            <td onClick={event => event.stopPropagation()}><Checkbox id={`administrative-cost-line-${line.key}`} labelText={`Select costs for ${formatMonth(line.cost.month)} at ${line.facility}`} hideLabel checked={isSelected} onChange={(_, data) => toggle(line.cost.id, data.checked)} /></td>
            <td>{line.month}</td><td>{line.createdAt}</td><td>{line.facility}</td><td>{line.scheme}</td><td>{line.cost.organisation_name}</td>
            <td><span className={`financial-entry-tag ${line.costCategory === "Revenue" ? "revenue" : "cost"}`}>{line.costCategory}</span></td>
            <td>{line.type}</td><td>{line.revenueCategory}</td><td>{line.revenueSource}</td><td>{REPORT_CATEGORY}</td>
            <td className="financial-amount">{currency(line.amount)}</td>
          </tr>;
        })}</tbody>
      </table>
      {loading && <div className="resource-empty" role="status"><Wallet size={28} /><p>Loading administrative costs…</p></div>}
      {!loading && !visibleLines.length && <div className="resource-empty"><Wallet size={28} /><p>{costs.length ? "No financial records match your search or filters." : "No administrative costs found. Select Generate Report to create a record."}</p></div>}
      {!loading && error && <Button size="sm" kind="ghost" onClick={load}>Reload records</Button>}
    </section>
    <ListPageFooter>{pager}</ListPageFooter>
  </ListPage>;
}

export function FinancialCostForm({ record: editing = null, onSaved, onCancel, onBusyChange }: { record?: AdministrativeCost | null; onSaved: (cost: AdministrativeCost) => void; onCancel: () => void; onBusyChange?: (busy: boolean) => void }) {
  const [revenueKeys, setRevenueKeys] = useState<number[]>(editing?.details?.revenues?.map((_, i) => i) ?? []);
  const [nextRevenueKey, setNextRevenueKey] = useState(editing?.details?.revenues?.length ?? 0);
  const [categories, setCategories] = useState<Record<number,string>>({});
  const [sources, setSources] = useState<Record<number,string>>({});
  const [month, setMonth] = useState(editing?.month ?? currentMonth());
  const initialCosts = editing ? administrativeCostEntries(editing) : [{ type: "", amount: undefined, description: "" }];
  const [costKeys, setCostKeys] = useState(() => initialCosts.map((_, index) => index));
  const [costTypes, setCostTypes] = useState<Record<number, string>>({});
  const [nextCostKey, setNextCostKey] = useState(initialCosts.length);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => { onBusyChange?.(saving); }, [saving, onBusyChange]);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    if (!event.currentTarget.reportValidity()) return;
    const data = new FormData(event.currentTarget);
    const value = (key: string) => String(data.get(key) ?? "").trim();
    const details: FinancialDetails = {
      record_id: editing?.id,
      costs: costKeys.map(key => ({ type: value(`cost-type-${key}`), amount: Number(value(`cost-amount-${key}`)), description: value(`cost-description-${key}`) || undefined })), hr_cost: Number(value("hr_cost")),
      revenues: revenueKeys.map(key => ({type:value(`type-${key}`),category:value(`category-${key}`),source:value(`source-${key}`),entity_name:value(`entity-${key}`),amount:Number(value(`revenue-amount-${key}`)),description:value(`description-${key}`)})),
    };
    setSaving(true);
    try {
      const saved = await saveAdministrativeCost(month, Math.round(details.costs!.reduce((sum, entry) => sum + Math.round(entry.amount * 100), 0)) / 100, details);
      onSaved(saved);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not save administrative cost."); }
    finally { setSaving(false); }
  }
  return <div className="member-create-panel financial-cost-panel">
    <RegistrationHeader eyebrow="Financial records" title={editing ? `Edit - ${addCostsTitle}` : addCostsTitle} description="Capture Revenue and Administrative monthly costs. Amounts are in UGX." busy={saving} onClose={onCancel} />
    {error && <InlineNotification kind="error" title="Could not save costs" subtitle={error} lowContrast onClose={() => setError("")} />}
    <RegistrationForm onSubmit={submit} className="administrative-cost-form">
      <div className="member-form-sections">
      <FormSection id="administrative-cost-period" title="Reporting Period" icon={<Calendar size={19} />}>
        <div className="member-section-grid administrative-cost-fields">
          <TextInput size="sm" id="administrative-cost-month" name="month" type="month" labelText="Month" value={month} max={currentMonth()} min="0001-01" onChange={event => setMonth(event.target.value)} required disabled={saving || !!editing} />
        </div>
      </FormSection>
      <FormSection id="administrative-cost-form-section" title="Additional Costs (excluding utilization)" icon={<Wallet size={19} />}>
        <div className="member-section-grid administrative-cost-fields">
          {[["hr_cost","HR costs (UGX)"]].map(([key,label]) => <FormattedNumberInput key={key} size="sm" id={key} name={key} labelText={label} maxDigits={12} defaultValue={Number(editing?.details?.[key as keyof FinancialDetails] ?? 0)} required disabled={saving} />)}
        </div>
        {costKeys.map((key, count) => {
          const type = costTypes[key] ?? initialCosts[key]?.type ?? "";
          return <fieldset key={key} className="financial-revenue-entry"><legend>{`Administrative costs entry ${count + 1}`}</legend>
            <div className="member-section-grid administrative-cost-fields">
              <Select size="sm" id={`cost-type-${key}`} name={`cost-type-${key}`} labelText="Cost type" value={type} onChange={event => setCostTypes(types => ({ ...types, [key]: event.target.value }))} required disabled={saving}>
                <SelectItem value="" text="Select cost type" disabled />
                {["Airtime", "Transport", "Mobilization", "Other"].map(type => <SelectItem key={type} value={type} text={type} />)}
              </Select>
              {type === "Other" && <TextInput size="sm" id={`cost-description-${key}`} name={`cost-description-${key}`} labelText="Specify other cost" defaultValue={initialCosts[key]?.description} maxLength={250} required disabled={saving} />}
              <FormattedNumberInput size="sm" id={`cost-amount-${key}`} name={`cost-amount-${key}`} labelText="Administration cost (UGX)" defaultValue={initialCosts[key]?.amount} maxDigits={12} required disabled={saving} />
            </div>
            <Button className="financial-entry-remove" kind="danger--ghost" size="sm" type="button" renderIcon={TrashCan} disabled={saving || costKeys.length === 1} onClick={() => setCostKeys(keys => keys.filter(k => k !== key))}>Remove cost entry</Button>
          </fieldset>;
        })}
        <Button className="financial-entry-add" kind="ghost" size="sm" type="button" renderIcon={Add} disabled={saving || costKeys.length >= 100} onClick={() => { setCostKeys(keys => [...keys, nextCostKey]); setNextCostKey(key => key + 1); }}>Add Administrative Cost entry</Button>
        <p className="administrative-cost-form-note">Add each administration cost separately. Scheme, facility and location information is linked automatically. Edit updates only the selected record.</p>
      </FormSection>
      <FormSection id="financial-revenues" title="Additional Revenue information" icon={<Money size={19} />}>
        {revenueKeys.map((key,index) => { const entry=editing?.details?.revenues?.[key];
          const source = sources[key] ?? (entry?.source === "Clients" ? "" : entry?.source) ?? "";
          const category = categories[key] ?? entry?.category ?? "Financial";
          return <fieldset key={key} className="financial-revenue-entry"><legend>Revenue entry {index+1}</legend><div className="member-section-grid administrative-cost-fields">
          <Select size="sm" id={`type-${key}`} name={`type-${key}`} labelText="Revenue type" defaultValue={entry?.type === "Copayments" || entry?.type === "Clients" ? "" : entry?.type ?? ""} required disabled={saving}><SelectItem value="" text="Select revenue type" disabled />{entry?.type === "Premiums" && <SelectItem value="Premiums" text="Premiums (existing entry)" />}{["Grants","Subsidies","Donations"].map(v=><SelectItem key={v} value={v} text={v}/>)}</Select>
          <Select size="sm" id={`category-${key}`} name={`category-${key}`} labelText="Revenue category" defaultValue={entry?.category ?? "Financial"} onChange={e=>setCategories(c=>({...c,[key]:e.target.value}))} disabled={saving}>{["Financial","In kind"].map(v=><SelectItem key={v} value={v} text={v}/>)}</Select>
          <Select size="sm" id={`source-${key}`} name={`source-${key}`} labelText="Revenue source" value={source} required onChange={e=>setSources(c=>({...c,[key]:e.target.value}))} disabled={saving}><SelectItem value="" text="Select revenue source" disabled />{["GoU","USG","Other"].map(v=><SelectItem key={v} value={v} text={v}/>)}</Select>
          {source === "Other" && <TextInput size="sm" id={`entity-${key}`} name={`entity-${key}`} labelText="Entity name (required for Other)" defaultValue={entry?.entity_name} maxLength={250} required disabled={saving}/>}
          <FormattedNumberInput size="sm" id={`revenue-amount-${key}`} name={`revenue-amount-${key}`} labelText="Amount / in-kind estimated value (UGX)" defaultValue={entry?.amount} maxDigits={12} required disabled={saving}/>
          {category === "In kind" && <TextInput size="sm" id={`description-${key}`} name={`description-${key}`} labelText="Contribution description (required for In kind)" defaultValue={entry?.description} maxLength={2000} required disabled={saving}/>}
        </div><Button className="financial-entry-remove" kind="danger--ghost" size="sm" type="button" renderIcon={TrashCan} disabled={saving} onClick={()=>setRevenueKeys(keys=>keys.filter(k=>k!==key))}>Remove revenue entry</Button></fieldset>; })}
        {!revenueKeys.length && <p className="administrative-cost-form-note">No revenue recorded for this month. Add an entry for grants, subsidies or donations.</p>}
        <Button className="financial-entry-add" kind="ghost" size="sm" type="button" renderIcon={Add} disabled={saving || revenueKeys.length>=100} onClick={()=>{setRevenueKeys(keys=>[...keys,nextRevenueKey]);setNextRevenueKey(key=>key+1);}}>Add revenue entry</Button>
      </FormSection>
      </div>
      <FormActions><Button kind="secondary" size="sm" type="button" disabled={saving} onClick={onCancel}>Cancel</Button><Button size="sm" type="submit" renderIcon={Save} disabled={saving}>{saving ? "Saving…" : "Save report"}</Button></FormActions>
    </RegistrationForm>
  </div>;
}
