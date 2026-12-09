import { FormattedNumberInput } from "../layout/FormattedNumberInput";
import { RegistrationForm } from "../layout/Registration";
import { FormActions, FormSection, RegistrationHeader } from "../layout/Registration";
import { FormEvent, useEffect, useState } from "react";
import { Button, MultiSelect, InlineNotification, Select, SelectItem, TextArea, TextInput } from "@carbon/react";
import { ArrowRight, Close, Gift, Information, Plan as Security } from "@carbon/icons-react";
import "./PolicyCreatePanel.css";
import { listSchemes, listSchemeServices, registerPolicy, updatePackage, type PackageDetails, type ServiceOption, type SchemeRecord } from "../../api/resources";
import { formatAmount } from "../../utils/numberFormat";

/** A service's name, code and current cost, as shown in the service pickers. */
export function serviceOptionLabel(service: ServiceOption) {
  return `${service.service_name} (${service.service_code}) · ${service.service_cost == null ? "cost not set" : `UGX ${formatAmount(service.service_cost)}`}`;
}

/** The services picked for the package, each with a button to take it out again. */
export function SelectedServicesList({ services, onRemove, onClear, disabled = false }: { services: ServiceOption[]; onRemove: (id: number) => void; onClear: () => void; disabled?: boolean }) {
  const sorted = [...services].sort((a, b) => a.service_name.localeCompare(b.service_name));
  const priced = services.filter((service): service is ServiceOption & { service_cost: number } => typeof service.service_cost === "number" && Number.isFinite(service.service_cost));
  const total = priced.reduce((sum, service) => sum + service.service_cost, 0);
  const unpriced = services.length - priced.length;
  return <section className="selected-services" aria-labelledby="selected-services-heading">
    <header>
      <h4 id="selected-services-heading">Selected services <span>{services.length}</span></h4>
      {services.length > 0 && <Button kind="ghost" size="sm" type="button" disabled={disabled} onClick={onClear}>Clear all</Button>}
    </header>
    {sorted.length ? <>
      <ul tabIndex={0} aria-label="Selected services">
        {sorted.map((service) => <li key={service.id}>
          <div><strong>{service.service_name}</strong><small>{service.service_code}</small></div>
          <span className="service-cost">{service.service_cost == null ? "Cost not set" : `UGX ${formatAmount(service.service_cost)}`}</span>
          <Button kind="ghost" size="sm" type="button" hasIconOnly renderIcon={Close} iconDescription={`Remove ${service.service_name}`} tooltipPosition="left" disabled={disabled} onClick={() => onRemove(service.id)} />
        </li>)}
      </ul>
      <footer className="selected-services-total">
        <span>Total services cost{unpriced > 0 ? ` (excludes ${unpriced} without a set cost)` : ""}</span>
        <strong>UGX {formatAmount(total)}</strong>
      </footer>
    </> : <p>No services selected yet. Choose services from the list above.</p>}
  </section>;
}

/**
 * The services offered for the package's scheme plus any the package already
 * has, with the package's services picked from that same list so the menu
 * shows them ticked alongside every other service that can be added.
 */
export function mergeServiceCatalog(offered: ServiceOption[], existing: ServiceOption[]) {
  const catalog = [...offered, ...existing.filter((service) => !offered.some((item) => item.id === service.id))];
  const selected = existing.map((service) => catalog.find((item) => item.id === service.id) ?? service);
  return { catalog, selected };
}

function currentLocalDate() {
  const today = new Date();
  return `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, "0")}-${String(today.getDate()).padStart(2, "0")}`;
}

export function PolicyCreatePanel({ createdBy, onClose, onCreated, initial, scheme }: { scheme?: Pick<SchemeRecord, "id" | "name">; initial?: PackageDetails; createdBy: string; onClose: () => void; onCreated: () => void }) {
  const [schemes, setSchemes] = useState<Pick<SchemeRecord, "id" | "name">[]>(scheme ? [scheme] : []); const [loading, setLoading] = useState(!scheme); const [saving, setSaving] = useState(false); const [error, setError] = useState("");
  const [catalog, setCatalog] = useState<ServiceOption[]>([]);
  const [selectedServices, setSelectedServices] = useState<ServiceOption[]>([]);
  const [schemeID, setSchemeID] = useState(scheme ? String(scheme.id) : initial ? String(initial.scheme_id) : "");
  const [loadingServices, setLoadingServices] = useState(false);
  const [servicesError, setServicesError] = useState("");
  const [serviceRetry, setServiceRetry] = useState(0);
  useEffect(() => { if (scheme) return; listSchemes().then((items) => {
    const active = items.filter((item) => item.is_active);
    // Keep the edited package's own scheme selectable even when it is not one of the user's own schemes.
    setSchemes(initial && !active.some((item) => item.id === initial.scheme_id) ? [...active, { id: initial.scheme_id, name: initial.scheme_name }] : active);
  }).catch((cause: Error) => setError(cause.message)).finally(() => setLoading(false)); }, []);
  useEffect(() => {
    let cancelled = false;
    setCatalog([]); setSelectedServices([]); setServicesError("");
    if (!schemeID) { setLoadingServices(false); return; }
    setLoadingServices(true);
    listSchemeServices(Number(schemeID)).then((items) => { if (!cancelled) {
      const existing = initial && String(initial.scheme_id) === schemeID ? initial.services.map((s) => ({ id: s.service_id, service_name: s.service_name, service_code: s.service_code })) : [];
      const next = mergeServiceCatalog(items, existing);
      setCatalog(next.catalog); setSelectedServices(next.selected);
    } })
      .catch((cause: Error) => { if (!cancelled) setServicesError(cause.message); })
      .finally(() => { if (!cancelled) setLoadingServices(false); });
    return () => { cancelled = true; };
  }, [schemeID, serviceRetry]);
  async function submit(event: FormEvent<HTMLFormElement>) { event.preventDefault(); if (saving) return; setError(""); setSaving(true); const data = new FormData(event.currentTarget); const value = (key: string) => String(data.get(key) ?? "").trim(); const effectiveDate = value("effective_date"); const expiryDate = value("expiry_date"); if (expiryDate && expiryDate < effectiveDate) { setError("Expiry date cannot precede effective date."); setSaving(false); return; } try {
    if (loadingServices || servicesError || selectedServices.length === 0) throw new Error("Select at least one service for this package.");
    const services = selectedServices.map((service) => ({ service_id: service.id }));
    const premiums = [{ premium_amount: Number(value("premium")), payment_frequency: value("frequency"), status: "ACTIVE" }];
    const save = initial ? (payload: Record<string, unknown>) => updatePackage(initial.id, payload) : registerPolicy;
    await save({ services, premiums, policy_code: value("policy_code"), name: value("name"), description: value("description") || null, scheme_id: scheme?.id ?? Number(schemeID), effective_date: effectiveDate, expiry_date: expiryDate || null, status: "ACTIVE", created_by: createdBy }); onCreated(); } catch (cause) { setError(cause instanceof Error ? cause.message : "Package registration failed."); } finally { setSaving(false); } }
  return <div className="member-create-panel entity-registration-panel"><RegistrationHeader eyebrow={<> Package management </>} title={initial ? "Edit package" : "Create package"} description={<> Define the package, included services, and premium. </>} onClose={onClose} busy={saving} />{error && <InlineNotification kind="error" lowContrast title="Could not create package" subtitle={error} onClose={() => setError("")} />}<RegistrationForm className=" entity-registration-form" onSubmit={submit}>
    <div className="member-form-sections">
      <FormSection id="package-information" title="Package information" icon={<Gift size={19} />}>
        <div className="member-section-grid package-heading-grid">
          <Select size="sm" id="policy-scheme" name="scheme_id" labelText="Scheme" value={schemeID} onChange={(event) => { setSchemeID(event.target.value); setCatalog([]); setSelectedServices([]); }} disabled={!!scheme || loading || saving} required><SelectItem value="" text={loading ? "Loading schemes…" : "Select scheme"} />{schemes.map((item) => <SelectItem key={item.id} value={String(item.id)} text={item.name} />)}</Select>
          <TextInput size="sm" id="policy-name" name="name" labelText="Package name" defaultValue={initial?.name} required />
          <TextInput size="sm" id="policy-code" name="policy_code" labelText="Package code" defaultValue={initial?.policy_code} required />
          <MultiSelect<ServiceOption> id="package-included-services" titleText={<>Services<span className="required-mark" aria-hidden="true">*</span></>} label={loadingServices ? "Loading provider services…" : "Select services"} items={catalog} itemToString={(item) => item ? serviceOptionLabel(item) : ""} selectedItems={selectedServices} onChange={({ selectedItems }) => setSelectedServices(selectedItems ?? [])} disabled={loadingServices || saving || !schemeID || !!servicesError || catalog.length === 0} size="sm" />
          <TextInput size="sm" id="policy-effective-date" name="effective_date" type="date" labelText="Start date" defaultValue={initial?.effective_date?.slice(0,10) ?? currentLocalDate()} required />
          <TextInput size="sm" id="policy-expiry-date" name="expiry_date" type="date" labelText="Expiry date" defaultValue={initial?.expiry_date?.slice(0,10)} />
          <TextArea id="policy-description" name="description" labelText="Description" defaultValue={initial?.description ?? ""} rows={3} />
        </div>
        {schemeID && !loadingServices && !servicesError && catalog.length > 0 && <SelectedServicesList services={selectedServices} disabled={saving} onRemove={(id) => setSelectedServices((current) => current.filter((service) => service.id !== id))} onClear={() => setSelectedServices([])} />}
        {servicesError && <><InlineNotification kind="error" lowContrast title="Could not load provider services" subtitle={servicesError} hideCloseButton /><Button kind="ghost" size="sm" onClick={() => setServiceRetry((value) => value + 1)}>Retry</Button></>}
        {schemeID && !loadingServices && !servicesError && catalog.length === 0 && <p>No current provider services are available for this scheme. Add services under its provider before creating a package.</p>}
      </FormSection>
      <FormSection id="package-premiums" title="Premium" icon={<Information size={19} />}>
          <div className="member-section-grid package-premium-grid">
          <FormattedNumberInput size="sm" id="premium" name="premium" labelText="Premium amount" defaultValue={initial?.premiums?.[0]?.premium_amount} required />
          <Select size="sm" id={`frequency`} name={`frequency`} labelText="Payment frequency" defaultValue={initial?.premiums?.[0]?.payment_frequency ?? "ANNUALLY"} required><SelectItem value="MONTHLY" text="Monthly" /><SelectItem value="QUARTERLY" text="Quarterly" /><SelectItem value="SEMI_ANNUALLY" text="Semi-annually" /><SelectItem value="ANNUALLY" text="Annually" /></Select>
        </div>
      </FormSection></div>
    <FormActions><Button type="button" kind="secondary" disabled={saving} onClick={onClose}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={saving || loading || loadingServices || !!servicesError || schemes.length === 0 || selectedServices.length === 0}>{saving ? "Saving…" : initial ? "Save changes" : "Create package"}</Button></FormActions>
  </RegistrationForm></div>;
}
