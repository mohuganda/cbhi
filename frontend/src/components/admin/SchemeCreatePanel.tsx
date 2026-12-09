import { RegistrationForm, useGuardedClose } from "../layout/Registration";
import { FormActions, FormSection, RegistrationHeader } from "../layout/Registration";
import { FormEvent, useCallback, useEffect, useState } from "react";
import { Button, Checkbox, InlineLoading, InlineNotification, Select, SelectItem, TextArea, TextInput } from "@carbon/react";
import { ArrowRight, Hospital, Plan as Security } from "@carbon/icons-react";
import { OrganisationHierarchyPicker } from "./OrganisationHierarchyPicker";
import { SchemePackagesManager, draftToPackagePayload, type PackageDraft } from "./SchemePackagesManager";
import { registerScheme, updateScheme, type SchemeRecord } from "../../api/resources";

import { listSchemeOrganisationUnits, type OrganisationUnit } from "../../api/users";

export function SchemeCreatePanel({ createdBy, onClose, onCreated, onPackagesChanged, initial }: { initial?: SchemeRecord; createdBy: number; onClose: () => void; onCreated: () => void; onPackagesChanged?: () => void }) {
  const guardClose = useGuardedClose();
  // Packages added to a new scheme wait here and are registered with it in one request.
  const [drafts, setDrafts] = useState<PackageDraft[]>([]);
  const [packageCardOpen, setPackageCardOpen] = useState(false);
  const [notice, setNotice] = useState("");
  const [organisations, setOrganisations] = useState<OrganisationUnit[]>([]); const [loading, setLoading] = useState(true); const [saving, setSaving] = useState(false); const [error, setError] = useState("");
  const [selectedUnit, setSelectedUnit] = useState<number | null>(initial?.organisation_id ?? null);
  const [isActive, setIsActive] = useState(initial?.is_active ?? true);
  const [unitsError, setUnitsError] = useState("");
  const loadUnits = useCallback(async () => {
    setLoading(true);
    setUnitsError("");
    try {
      const units = await listSchemeOrganisationUnits();
      setOrganisations(units);
      const ids = new Set(units.map((unit) => unit.id));
      const roots = units.filter((unit) => unit.parent_id == null || !ids.has(unit.parent_id));
      const defaultUnit = roots.length === 1 && roots[0].hierarchy_level === 6 ? roots[0].id : null;
      setSelectedUnit((selected) => units.some((unit) => unit.id === selected) ? selected : defaultUnit);
    } catch (cause) {
      setOrganisations([]);
      setSelectedUnit(null);
      setUnitsError(cause instanceof Error ? cause.message : "Could not load organisations.");
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => { void loadUnits(); }, [loadUnits]);
  async function submit(event: FormEvent<HTMLFormElement>) { event.preventDefault(); if (saving) return; setError(""); setNotice(""); if (packageCardOpen) { setError("Finish the package you are adding first: save it or cancel it."); document.getElementById("scheme-packages")?.scrollIntoView({ block: "start", behavior: "smooth" }); return; } if (loading || unitsError || selectedUnit == null || !organisations.some((unit) => unit.id === selectedUnit)) { setError("Select an available facility before saving the scheme."); return; } setSaving(true); const data = new FormData(event.currentTarget); const value = (key: string) => String(data.get(key) ?? "").trim(); try { await (initial ? (payload: Record<string, unknown>) => updateScheme(initial.id, payload) : registerScheme)({ organisation_unit_id: selectedUnit, scheme_code: value("scheme_code"), name: value("name"), scheme_type: value("scheme_type"), description: value("description") || null, registration_number: value("registration_number") || null, ...(initial ? { start_date: initial.start_date?.slice(0, 10) ?? null, end_date: initial.end_date?.slice(0, 10) ?? null } : {}), status: initial ? value("status") : "ACTIVE", is_active: isActive, created_by: createdBy, ...(initial || drafts.length === 0 ? {} : { packages: drafts.map(draftToPackagePayload) }) }); if (!initial && drafts.length) onPackagesChanged?.(); onCreated(); } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not save scheme."); } finally { setSaving(false); } }
  const unitIDs = new Set(organisations.map((unit) => unit.id));
  const roots = organisations.filter((unit) => unit.parent_id == null || !unitIDs.has(unit.parent_id));
  const assignedFacility = !loading && !unitsError && roots.length === 1 && roots[0].hierarchy_level === 6 && selectedUnit === roots[0].id ? roots[0] : null;
  const showFacilityPicker = !loading && !unitsError && !assignedFacility;
  return <div className="member-create-panel entity-registration-panel"><RegistrationHeader eyebrow={<> Scheme management </>} title={initial ? "Edit scheme" : "Register scheme"} description={assignedFacility ? "Capture scheme information." : "Capture facility and scheme information."} onClose={onClose} busy={saving} />{error && <InlineNotification kind="error" lowContrast title="Could not save scheme" subtitle={error} onClose={() => setError("")} />}{notice && <InlineNotification kind="success" lowContrast title={notice} onClose={() => setNotice("")} />}<RegistrationForm className=" entity-registration-form" onSubmit={submit}>
    <div className="member-form-sections">
      {loading && <InlineLoading description="Loading assigned facility…" />}
      {unitsError && <><InlineNotification kind="error" lowContrast title="Could not load facilities" subtitle={unitsError} hideCloseButton /><Button kind="ghost" size="sm" onClick={loadUnits}>Retry</Button></>}
      {showFacilityPicker && <FormSection id="scheme-facility" title={<> Facility </>} icon={<Hospital size={19} />}><div className="member-section-grid"><OrganisationHierarchyPicker units={organisations} selectedID={selectedUnit} onSelect={setSelectedUnit} loading={loading} error={unitsError} onRetry={loadUnits} /></div></FormSection>}
      <FormSection id="scheme-information" title={<> Scheme information </>} icon={<Security size={19} />}><div className="member-section-grid"><TextInput size="sm" id="scheme-code" name="scheme_code" defaultValue={initial?.scheme_code ?? ""} labelText="Scheme code" required /><TextInput size="sm" id="scheme-name" name="name" defaultValue={initial?.name ?? ""} labelText="Scheme name" required />{initial ? (
        <TextInput size="sm" id="scheme-type" name="scheme_type" defaultValue={initial.scheme_type} labelText="Scheme type" required />
      ) : (
        <Select size="sm" id="scheme-type" name="scheme_type" defaultValue="" labelText="Scheme type" required>
          <SelectItem value="" text="Select scheme type" disabled hidden />
          <SelectItem value="FACILITY" text="FACILITY TYPE" />
          <SelectItem value="COMMUNITY" text="COMMUNITY TYPE" />
        </Select>
      )}<TextInput size="sm" id="scheme-registration-number" name="registration_number" defaultValue={initial?.registration_number ?? ""} labelText="Registration number" /><TextArea id="scheme-description" name="description" defaultValue={initial?.description ?? ""} labelText="Description" rows={3} />{initial && <><Select size="sm" id="scheme-status" name="status" labelText="Status" defaultValue={initial.status}><SelectItem value="ACTIVE" text="Active" /><SelectItem value="PENDING" text="Pending" /><SelectItem value="INACTIVE" text="Inactive" />{!["ACTIVE", "PENDING", "INACTIVE"].includes(initial.status) && <SelectItem value={initial.status} text={initial.status} />}</Select><Checkbox id="scheme-active" labelText="Scheme is active" checked={isActive} onChange={(_, { checked }) => setIsActive(checked)} /></>}</div></FormSection>
      <SchemePackagesManager key={initial?.id ?? "new"} schemeID={initial?.id} organisationUnitID={selectedUnit} drafts={drafts} onDraftsChange={setDrafts} disabled={saving} onCardOpenChange={setPackageCardOpen} onChanged={(message) => { setNotice(message); onPackagesChanged?.(); }} /></div>
    <FormActions><Button type="button" kind="secondary" disabled={saving} onClick={guardClose(onClose)}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={saving || loading || !!unitsError || selectedUnit == null}>{saving ? "Saving…" : initial ? "Save changes" : drafts.length ? `Register scheme and ${drafts.length} package${drafts.length === 1 ? "" : "s"}` : "Register scheme"}</Button></FormActions>
  </RegistrationForm></div>;
}
