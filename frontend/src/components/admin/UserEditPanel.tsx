import { RegistrationForm } from "../layout/Registration";
import { FormActions, FormSection, RegistrationHeader } from "../layout/Registration";
import { FormEvent, useEffect, useState } from "react";
import { Button, InlineNotification, Select, SelectItem, TextInput } from "@carbon/react";
import { Add, ArrowRight, Email, Identification, Security, TrashCan, User } from "@carbon/icons-react";
import { OrganisationHierarchyPicker } from "./OrganisationHierarchyPicker";
import { apiErrorFields } from "../../api/client";
import { apiFieldErrors, checkContactFields, contactBlurHandler, legacyFormatWarning, type FieldErrors } from "../../validation";
import { listAccessibleOrganisationUnits, type OrganisationUnit, listRoles, replaceUserRoles, roleIsActive, updateUser, type APIRole, type RoleAssignment } from "../../api/users";

export type EditableUser = { organisationUnitID?: number; uuid: string; username: string; firstName: string; middleName: string; lastName: string; email: string; phoneNumber: string; gender: string; rawStatus: string; isActive: boolean; roles: string[]; roleAssignments?: RoleAssignment[] };

// isSelf locks roles and status: the API refuses changing your own.
export function UserEditPanel({ user, updatedBy, onClose, onUpdated, isSelf = false }: { user: EditableUser; updatedBy: string; onClose: () => void; onUpdated: () => void; isSelf?: boolean }) {
  const [activeSection, setActiveSection] = useState("edit-user-account");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [roles, setRoles] = useState<APIRole[]>([]);
  const [loadingRoles, setLoadingRoles] = useState(true);
  // Each row is a role at an organisation unit; users saved before units existed start at their own unit.
  const [assignments, setAssignments] = useState<RoleAssignment[]>(() => user.roleAssignments?.length ? user.roleAssignments : user.roles.map((role_name) => ({ role_name, organisation_unit_id: user.organisationUnitID ?? null })));
  const updateAssignment = (index: number, change: Partial<RoleAssignment>) => setAssignments((current) => current.map((item, i) => i === index ? { ...item, ...change } : item));
  const [units, setUnits] = useState<OrganisationUnit[]>([]);
  const [selectedUnit, setSelectedUnit] = useState<number | null>(user.organisationUnitID || null);
  const [unitsError, setUnitsError] = useState("");
  const [loadingUnits, setLoadingUnits] = useState(true);
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const fieldProps = (name: string, kind: "phone" | "email", stored?: string | null) => ({ invalid: Boolean(fieldErrors[name]), invalidText: fieldErrors[name], onChange: () => setFieldErrors((current) => ({ ...current, [name]: "" })), onBlur: contactBlurHandler(name, kind, setFieldErrors, stored) });
  function loadUnits() {
    setLoadingUnits(true); setUnitsError("");
    listAccessibleOrganisationUnits().then(setUnits).catch((cause: Error) => setUnitsError(cause.message)).finally(() => setLoadingUnits(false));
  }
  useEffect(() => { loadUnits(); }, []);
  const steps = [["edit-user-account", "Account information", "Username and access"], ["edit-user-personal", "Personal information", "Name and gender"], ["edit-user-contact", "Contact information", "Email and phone details"], ["edit-user-status", "Status and review", "Verify and save changes"]];

  useEffect(() => { listRoles().then(setRoles).catch((cause: Error) => setError(cause.message)).finally(() => setLoadingRoles(false)); }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (saving) return; setError(""); if (!selectedUnit || !units.some((unit) => unit.id === selectedUnit)) { setError("Select an available organisation."); return; }
    if (assignments.some((item) => !item.role_name || !item.organisation_unit_id)) { setError("Choose a role and an organisation for every role assignment."); return; }
    const data = new FormData(event.currentTarget); const value = (key: string) => String(data.get(key) ?? "").trim(); const optional = (key: string) => value(key) || null;
    // Unchanged values are not re-validated, so legacy data never blocks a save.
    const contact = checkContactFields(data, [{ name: "email", kind: "email", required: true }, { name: "phone_number", kind: "phone" }], { email: user.email, phone_number: user.phoneNumber });
    setFieldErrors(contact.errors);
    if (Object.keys(contact.errors).length > 0) return;
    setSaving(true);
    try {
      // A disabled field is not submitted, so your own status is kept as stored.
      const status = isSelf ? (user.rawStatus || (user.isActive ? "active" : "inactive")) : value("status");
      await updateUser(user.uuid, { username: value("username"), first_name: optional("first_name"), middle_name: optional("middle_name"), last_name: optional("last_name"), email: contact.values.email ?? "", phone_number: contact.values.phone_number, gender: optional("gender"), status, is_active: status === "active", updated_by: updatedBy, organisation_unit_id: selectedUnit });
      if (!isSelf) await replaceUserRoles(user.uuid, assignments, updatedBy);
      onUpdated();
    } catch (cause) { setFieldErrors((current) => ({ ...current, ...apiFieldErrors(apiErrorFields(cause)) })); setError(cause instanceof Error ? cause.message : "User update failed."); }
    finally { setSaving(false); }
  }

  return <div className="member-create-panel user-registration-panel">
    <RegistrationHeader eyebrow={<> User management </>} title={<> Edit system user </>} description={<> Update all captured account and profile details for {user.username}. </>} onClose={onClose} />
    {error && <InlineNotification kind="error" lowContrast title="Could not update user" subtitle={error} onClose={() => setError("")} />}
    <RegistrationForm className=" user-registration-form" onSubmit={submit}>
      <aside className="member-step-rail" aria-label="User edit sections"><ol>{steps.map(([id, title, description], index) => <li key={id} className={activeSection === id ? "active" : ""}><a href={`#${id}`} onClick={() => setActiveSection(id)}><span>{index + 1}</span><div><strong>{title}</strong><small>{description}</small></div></a></li>)}</ol></aside>
      <div className="member-form-sections">
        <FormSection id="edit-user-account" title={<> Account information </>} icon={<Security size={19} />}><div className="member-section-grid"><TextInput size="sm" id="edit-user-username" name="username" labelText="Username" defaultValue={user.username} required /><OrganisationHierarchyPicker units={units} selectedID={selectedUnit} onSelect={setSelectedUnit} loading={loadingUnits} error={unitsError} onRetry={loadUnits} /><fieldset className="user-role-assignments" disabled={isSelf}><legend className="cds--label">Roles and where they apply</legend>{isSelf && <p className="cds--form__helper-text">You can't change your own roles. Ask another administrator.</p>}
          {assignments.map((item, index) => item.role_status === "INACTIVE" ? <p key={index} className="user-role-inactive">{item.role_name} @ {item.organisation_unit_name || "National"} <span>Inactive role: kept, but grants nothing until it is activated.</span></p> : <div key={index} className="user-role-assignment">
            <Select size="sm" id={`edit-user-role-${index}`} labelText="Role" hideLabel value={item.role_name} onChange={(event) => updateAssignment(index, { role_name: event.target.value })} disabled={loadingRoles}><SelectItem value="" text={loadingRoles ? "Loading roles…" : "Select role"} />{roles.filter(roleIsActive).map((role) => <SelectItem key={role.id} value={role.role_name} text={role.role_name} />)}</Select>
            <Select size="sm" id={`edit-user-role-unit-${index}`} labelText="Organisation" hideLabel value={item.organisation_unit_id ? String(item.organisation_unit_id) : ""} onChange={(event) => updateAssignment(index, { organisation_unit_id: Number(event.target.value) || null })} disabled={loadingUnits}><SelectItem value="" text="Select organisation" />{units.map((unit) => <SelectItem key={unit.id} value={String(unit.id)} text={unit.org_unit_name} />)}</Select>
            <Button kind="ghost" size="sm" hasIconOnly renderIcon={TrashCan} iconDescription="Remove role" onClick={() => setAssignments((current) => current.filter((_, i) => i !== index))} />
          </div>)}
          <Button kind="ghost" size="sm" renderIcon={Add} onClick={() => setAssignments((current) => [...current, { role_name: "", organisation_unit_id: selectedUnit }])}>Add role</Button>
        </fieldset></div></FormSection>
        <FormSection id="edit-user-personal" title={<> Personal information </>} icon={<User size={19} />}><div className="member-section-grid"><TextInput size="sm" id="edit-user-first-name" name="first_name" labelText="First name" defaultValue={user.firstName} /><TextInput size="sm" id="edit-user-middle-name" name="middle_name" labelText="Middle name" defaultValue={user.middleName} /><TextInput size="sm" id="edit-user-last-name" name="last_name" labelText="Last name" defaultValue={user.lastName} /><Select size="sm" id="edit-user-gender" name="gender" labelText="Sex" defaultValue={user.gender}><SelectItem value="" text="Select sex" /><SelectItem value="male" text="Male" /><SelectItem value="female" text="Female" /></Select></div></FormSection>
        <FormSection id="edit-user-contact" title={<> Contact information </>} icon={<Email size={19} />}><div className="member-section-grid"><TextInput size="sm" id="edit-user-email" name="email" type="email" labelText="Email address" maxLength={254} defaultValue={user.email} required {...fieldProps("email", "email", user.email ?? "")} warn={!fieldErrors.email && Boolean(legacyFormatWarning("email", user.email))} warnText={legacyFormatWarning("email", user.email)} /><TextInput size="sm" id="edit-user-phone" name="phone_number" type="tel" labelText="Phone number" defaultValue={user.phoneNumber} {...fieldProps("phone_number", "phone", user.phoneNumber ?? "")} warn={!fieldErrors.phone_number && Boolean(legacyFormatWarning("phone", user.phoneNumber))} warnText={legacyFormatWarning("phone", user.phoneNumber)} /></div></FormSection>
        <FormSection id="edit-user-status" title={<> Account status </>} icon={<Identification size={19} />}><div className="member-section-grid"><Select size="sm" id="edit-user-status-value" name="status" labelText="Status" defaultValue={user.rawStatus || (user.isActive ? "active" : "inactive")} disabled={isSelf} helperText={isSelf ? "You can't deactivate your own account." : undefined}><SelectItem value="active" text="Active" /><SelectItem value="pending" text="Pending" /><SelectItem value="inactive" text="Inactive" /></Select></div></FormSection>
      </div>
      <FormActions><Button type="button" kind="secondary" onClick={onClose}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={saving || loadingRoles || loadingUnits || !!unitsError || !selectedUnit || assignments.length === 0}>{saving ? "Saving…" : "Save changes"}</Button></FormActions>
    </RegistrationForm>
  </div>;
}
