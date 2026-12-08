import { useEffect, useRef, useState } from "react";
import { Button, FilterableMultiSelect, InlineLoading, InlineNotification, Select, SelectItem, Tag, TextArea, TextInput } from "@carbon/react";
import { Add, Edit, Gift, TrashCan } from "@carbon/icons-react";
import { listOrganisationServices, listPolicies, listSchemeServices, registerPolicy, type PolicyRecord, type ServiceOption } from "../../api/resources";
import { deleteRecord } from "../../api/delete";
import { FormSection } from "../layout/Registration";
import { FormattedNumberInput } from "../layout/FormattedNumberInput";
import { SelectedServicesList } from "./PolicyCreatePanel";
import { premiumSummary } from "./SchemePackagesPanel";
import "./SchemePackagesManager.css";

type PackageRow = Pick<PolicyRecord, "id" | "name" | "policy_code" | "premiums">;

/** A package typed into the scheme form, saved later with the scheme or straight away for an existing scheme. */
export type PackageDraft = {
  key: number; name: string; policy_code: string; description: string;
  effective_date: string; expiry_date: string; services: ServiceOption[];
  premium_amount: string; payment_frequency: string; max_dependants: string;
};

export const frequencies = [["MONTHLY", "Monthly"], ["QUARTERLY", "Quarterly"], ["SEMI_ANNUALLY", "Semi-annually"], ["ANNUALLY", "Annually"]] as const;

function today() {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
}

export function emptyDraft(key: number): PackageDraft {
  return { key, name: "", policy_code: "", description: "", effective_date: today(), expiry_date: "", services: [], premium_amount: "", payment_frequency: "ANNUALLY", max_dependants: "0" };
}

/** The package as the API takes it, without scheme_id (the scheme adds it). */
export function draftToPackagePayload(draft: PackageDraft) {
  return {
    policy_code: draft.policy_code.trim(), name: draft.name.trim(), description: draft.description.trim() || null,
    effective_date: draft.effective_date, expiry_date: draft.expiry_date || null, status: "ACTIVE",
    services: draft.services.map((service) => ({ service_id: service.id })),
    premiums: [{ premium_amount: Number(draft.premium_amount), payment_frequency: draft.payment_frequency, max_dependants: Number(draft.max_dependants), status: "ACTIVE" }],
  };
}

/** A draft's premium written like a saved package's, e.g. "50,000.00 / annually". */
function draftPremium(draft: PackageDraft) {
  return premiumSummary({ premiums: [{ premium_amount: Number(draft.premium_amount), payment_frequency: draft.payment_frequency, max_dependants: Number(draft.max_dependants) }] });
}

// The card's fields name a form that does not exist, so they have no form owner:
// the scheme form neither validates nor submits them, and they are checked on their own.
const CARD_FORM = "scheme-package-card";

/** Inline fields for one package, with its own Save and Cancel. */
export function PackageCard({ initial, catalog, loadingServices, servicesError, saving = false, saveLabel, onSave, onCancel }: {
  initial: PackageDraft; catalog: ServiceOption[]; loadingServices: boolean; servicesError: string; saving?: boolean;
  saveLabel: string; onSave: (draft: PackageDraft) => void; onCancel: () => void;
}) {
  const [draft, setDraft] = useState(initial);
  const [servicesInvalid, setServicesInvalid] = useState(false);
  const card = useRef<HTMLDivElement>(null);
  const prefix = `package-card-${initial.key}`;
  const set = (field: keyof PackageDraft) => (event: { target: { value: string } }) => setDraft((current) => ({ ...current, [field]: event.target.value }));
  // Services are picked from the catalog itself so the menu shows them ticked.
  const selected = draft.services.map((service) => catalog.find((item) => item.id === service.id) ?? service);
  const setServices = (services: ServiceOption[]) => { setDraft((current) => ({ ...current, services })); if (services.length) setServicesInvalid(false); };

  function save() {
    // checkValidity fires "invalid" on each bad field (the expiry date's min rejects one before
    // the start date); the app-wide feedback outlines them and focuses the first.
    const fields = Array.from(card.current?.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>("input, select, textarea") ?? []);
    const fieldsValid = fields.map((field) => field.checkValidity()).every(Boolean);
    setServicesInvalid(draft.services.length === 0);
    if (!fieldsValid) return;
    if (draft.services.length === 0) { card.current?.querySelector<HTMLElement>(`#${prefix}-services input`)?.focus(); return; }
    onSave({ ...draft, services: selected });
  }

  return <div className="scheme-package-card" ref={card} role="group" aria-labelledby={`${prefix}-title`}>
    <h4 id={`${prefix}-title`}>{initial.name ? `Edit ${initial.name}` : "New package"}</h4>
    <div className="scheme-package-card-grid">
      <TextInput size="sm" id={`${prefix}-name`} form={CARD_FORM} labelText="Package name" value={draft.name} onChange={set("name")} required disabled={saving} />
      <TextInput size="sm" id={`${prefix}-code`} form={CARD_FORM} labelText="Package code" value={draft.policy_code} onChange={set("policy_code")} required disabled={saving} />
      <TextInput size="sm" id={`${prefix}-start`} form={CARD_FORM} type="date" labelText="Start date" value={draft.effective_date} onChange={set("effective_date")} required disabled={saving} />
      <TextInput size="sm" id={`${prefix}-expiry`} form={CARD_FORM} type="date" labelText="Expiry date" value={draft.expiry_date} min={draft.effective_date || undefined} onChange={set("expiry_date")} disabled={saving} />
      <FormattedNumberInput size="sm" id={`${prefix}-premium`} form={CARD_FORM} labelText="Premium amount" value={draft.premium_amount} onValueChange={(premium_amount) => setDraft((current) => ({ ...current, premium_amount }))} required disabled={saving} />
      <Select size="sm" id={`${prefix}-frequency`} form={CARD_FORM} labelText="Payment frequency" value={draft.payment_frequency} onChange={set("payment_frequency")} required disabled={saving}>{frequencies.map(([value, text]) => <SelectItem key={value} value={value} text={text} />)}</Select>
      <TextInput size="sm" id={`${prefix}-max-dependants`} form={CARD_FORM} labelText="Number of dependants" type="number" min={0} max={2147483647} step={1} value={draft.max_dependants} onChange={set("max_dependants")} required disabled={saving} />
      <div className="scheme-package-card-wide" id={`${prefix}-services`}>
        {/* Searchable: type part of a service name or code to narrow the list. */}
        <FilterableMultiSelect<ServiceOption> id={`${prefix}-services-menu`} titleText="Services" placeholder={loadingServices ? "Loading provider services…" : catalog.length ? "Search services by name or code" : "No services available"} items={catalog} itemToString={(item) => item ? `${item.service_name} (${item.service_code})` : ""} selectedItems={selected} onChange={({ selectedItems }) => setServices(selectedItems ?? [])} selectionFeedback="fixed" disabled={saving || loadingServices || !!servicesError || catalog.length === 0} invalid={servicesInvalid} invalidText="Select at least one service." size="sm" />
        {servicesError && <p className="scheme-package-card-note error">Could not load services: {servicesError}</p>}
        {!loadingServices && !servicesError && catalog.length === 0 && <p className="scheme-package-card-note">The facility's provider offers no current services. Add services under the provider before adding packages.</p>}
      </div>
      <div className="scheme-package-card-wide"><SelectedServicesList services={selected} disabled={saving} onRemove={(id) => setServices(selected.filter((service) => service.id !== id))} onClear={() => setServices([])} /></div>
      <div className="scheme-package-card-wide"><TextArea id={`${prefix}-description`} form={CARD_FORM} labelText="Description (optional)" value={draft.description} onChange={set("description")} rows={2} disabled={saving} /></div>
    </div>
    <div className="scheme-package-card-actions">
      <Button kind="secondary" size="sm" type="button" disabled={saving} onClick={onCancel}>Cancel</Button>
      <Button kind="primary" size="sm" type="button" disabled={saving} onClick={save}>{saving ? "Saving…" : saveLabel}</Button>
    </div>
  </div>;
}

/** The scheme's saved packages, each with a remove button that asks to confirm first. */
export function SchemePackageList({ packages, confirmingID, removingID, disabled = false, onAskRemove, onCancelRemove, onRemove }: {
  packages: PackageRow[]; confirmingID: number | null; removingID: number | null; disabled?: boolean;
  onAskRemove: (id: number) => void; onCancelRemove: () => void; onRemove: (id: number) => void;
}) {
  if (!packages.length) return <p className="scheme-packages-empty">No packages have been added to this scheme.</p>;
  return <ul className="scheme-packages-list" tabIndex={0} aria-label="Scheme packages">
    {packages.map((item) => <li key={item.id}>
      <div><strong>{item.name}</strong><small>{item.policy_code} · {premiumSummary(item)}</small></div>
      {confirmingID === item.id ? <div className="scheme-package-confirm" role="group" aria-label={`Confirm removing ${item.name}`}>
        <span>Remove this package?</span>
        <Button kind="ghost" size="sm" type="button" disabled={removingID === item.id} onClick={onCancelRemove}>Cancel</Button>
        <Button kind="danger" size="sm" type="button" disabled={removingID === item.id} onClick={() => onRemove(item.id)}>{removingID === item.id ? "Removing…" : "Remove"}</Button>
      </div> : <Button kind="ghost" size="sm" type="button" hasIconOnly renderIcon={TrashCan} iconDescription={`Remove ${item.name}`} tooltipPosition="left" disabled={disabled || removingID != null} onClick={() => onAskRemove(item.id)} />}
    </li>)}
  </ul>;
}

/** Packages typed in for a scheme that is not registered yet. */
export function DraftPackageList({ drafts, catalog, disabled = false, onEdit, onRemove }: { drafts: PackageDraft[]; catalog?: ServiceOption[]; disabled?: boolean; onEdit: (key: number) => void; onRemove: (key: number) => void }) {
  if (!drafts.length) return <p className="scheme-packages-empty">No packages yet. Add the scheme's packages here; they are saved when you register the scheme.</p>;
  return <ul className="scheme-packages-list" tabIndex={0} aria-label="Packages to register with the scheme">
    {drafts.map((draft) => {
      const unavailable = catalog ? draft.services.filter((service) => !catalog.some((item) => item.id === service.id)) : [];
      return <li key={draft.key}>
        <div><strong>{draft.name} <Tag size="sm" type="warm-gray">Not saved yet</Tag></strong><small>{draft.policy_code} · {draftPremium(draft)} · {draft.services.length} service{draft.services.length === 1 ? "" : "s"}</small>
          {unavailable.length > 0 && <small className="scheme-package-warning">Not offered at the selected facility: {unavailable.map((service) => service.service_name).join(", ")}</small>}</div>
        <div className="scheme-package-row-actions">
          <Button kind="ghost" size="sm" type="button" hasIconOnly renderIcon={Edit} iconDescription={`Edit ${draft.name}`} tooltipPosition="left" disabled={disabled} onClick={() => onEdit(draft.key)} />
          <Button kind="ghost" size="sm" type="button" hasIconOnly renderIcon={TrashCan} iconDescription={`Remove ${draft.name}`} tooltipPosition="left" disabled={disabled} onClick={() => onRemove(draft.key)} />
        </div>
      </li>;
    })}
  </ul>;
}

/** Loads the services a package may include: by scheme once it exists, else by the chosen facility. */
function useServiceCatalog(schemeID: number | undefined, organisationUnitID: number | null) {
  const [catalog, setCatalog] = useState<ServiceOption[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    let cancelled = false;
    setCatalog([]); setError("");
    const request = schemeID != null ? listSchemeServices(schemeID) : organisationUnitID != null ? listOrganisationServices(organisationUnitID) : null;
    if (!request) { setLoading(false); return; }
    setLoading(true);
    request.then((items) => { if (!cancelled) setCatalog(items); })
      .catch((cause: Error) => { if (!cancelled) setError(cause.message); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [schemeID, organisationUnitID]);
  return { catalog, loading, error };
}

/**
 * Packages section of the scheme form, with an inline card to add a package.
 * For a new scheme the packages are kept as drafts and registered with it in
 * one request; for an existing scheme each package is saved when added.
 */
export function SchemePackagesManager({ schemeID, organisationUnitID, drafts, onDraftsChange, disabled = false, onCardOpenChange, onChanged }: {
  schemeID?: number; organisationUnitID: number | null; drafts: PackageDraft[]; onDraftsChange: (drafts: PackageDraft[]) => void;
  disabled?: boolean; onCardOpenChange?: (open: boolean) => void; onChanged: (message: string) => void;
}) {
  const isNew = schemeID == null;
  const { catalog, loading: loadingServices, error: servicesError } = useServiceCatalog(schemeID, organisationUnitID);
  const [packages, setPackages] = useState<PackageRow[]>([]);
  const [loading, setLoading] = useState(!isNew);
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);
  const [confirmingID, setConfirmingID] = useState<number | null>(null);
  const [removingID, setRemovingID] = useState<number | null>(null);
  const [actionError, setActionError] = useState("");
  const [card, setCard] = useState<PackageDraft | null>(null);
  const [savingCard, setSavingCard] = useState(false);
  const [nextKey, setNextKey] = useState(1);

  useEffect(() => { onCardOpenChange?.(card != null); }, [card]);
  useEffect(() => {
    if (isNew) return;
    let cancelled = false;
    setLoading(true); setError("");
    listPolicies().then((items) => {
      if (!cancelled) setPackages(items.filter((item) => item.scheme_id === schemeID).sort((a, b) => a.name.localeCompare(b.name)));
    }).catch((cause: Error) => { if (!cancelled) setError(cause.message); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [schemeID, revision]);

  function openNew() { setActionError(""); setCard(emptyDraft(nextKey)); setNextKey((key) => key + 1); }

  async function saveCard(draft: PackageDraft) {
    setActionError("");
    if (isNew) {
      const code = draft.policy_code.trim().toLowerCase();
      if (drafts.some((item) => item.key !== draft.key && item.policy_code.trim().toLowerCase() === code)) { setActionError(`Another package here already uses the code ${draft.policy_code.trim()}.`); return; }
      onDraftsChange(drafts.some((item) => item.key === draft.key) ? drafts.map((item) => item.key === draft.key ? draft : item) : [...drafts, draft]);
      setCard(null);
      return;
    }
    setSavingCard(true);
    try {
      await registerPolicy({ ...draftToPackagePayload(draft), scheme_id: schemeID });
      setCard(null);
      setRevision((value) => value + 1);
      onChanged(`Package ${draft.name.trim()} added to the scheme.`);
    } catch (cause) {
      setActionError(cause instanceof Error ? cause.message : "Could not add the package.");
    } finally {
      setSavingCard(false);
    }
  }

  async function remove(id: number) {
    setRemovingID(id); setActionError("");
    try {
      await deleteRecord("policies", id);
      setPackages((current) => current.filter((item) => item.id !== id));
      setConfirmingID(null);
      onChanged("Package removed from the scheme.");
    } catch (cause) {
      setActionError(cause instanceof Error ? cause.message : "Could not remove the package.");
    } finally {
      setRemovingID(null);
    }
  }

  const count = isNew ? drafts.length : loading || error ? null : packages.length;
  const needsFacility = isNew && organisationUnitID == null;
  return <FormSection id="scheme-packages" title={<>Packages{count != null && <span className="scheme-packages-count">{count}</span>}</>} icon={<Gift size={19} />}>
    <div className="scheme-packages">
      {actionError && <InlineNotification kind="error" lowContrast title={isNew ? "Could not add package" : "Package not saved"} subtitle={actionError} onClose={() => setActionError("")} />}
      {isNew ? <DraftPackageList drafts={drafts} catalog={loadingServices || servicesError || needsFacility ? undefined : catalog} disabled={disabled || card != null} onEdit={(key) => { setActionError(""); setCard(drafts.find((item) => item.key === key) ?? null); }} onRemove={(key) => onDraftsChange(drafts.filter((item) => item.key !== key))} />
        : loading ? <InlineLoading description="Loading packages…" />
        : error ? <><InlineNotification kind="error" lowContrast title="Could not load packages" subtitle={error} hideCloseButton /><Button kind="ghost" size="sm" type="button" onClick={() => setRevision((value) => value + 1)}>Retry</Button></>
        : <SchemePackageList packages={packages} confirmingID={confirmingID} removingID={removingID} disabled={disabled || card != null} onAskRemove={setConfirmingID} onCancelRemove={() => setConfirmingID(null)} onRemove={remove} />}
      {card ? <PackageCard key={card.key} initial={card} catalog={catalog} loadingServices={loadingServices} servicesError={servicesError} saving={savingCard} saveLabel={isNew ? (drafts.some((item) => item.key === card.key) ? "Update package" : "Add to scheme") : "Save package"} onSave={saveCard} onCancel={() => { setCard(null); setActionError(""); }} />
        : (isNew || (!loading && !error)) && <>
          <Button className="scheme-packages-add" kind="tertiary" size="sm" type="button" renderIcon={Add} disabled={disabled || needsFacility} onClick={openNew}>Add package</Button>
          {needsFacility && <p className="scheme-package-card-note">Choose the scheme's facility first; it decides which services packages can include.</p>}
        </>}
    </div>
  </FormSection>;
}
