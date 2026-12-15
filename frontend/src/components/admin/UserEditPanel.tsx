import { RegistrationForm, useGuardedClose } from "../layout/Registration";
import { useConfirm } from "../layout/AppLayout";
import { FormActions, FormSection, RegistrationHeader } from "../layout/Registration";
import { FormEvent, useEffect, useState } from "react";
import { Button, CodeSnippet, InlineNotification, RadioButton, RadioButtonGroup, Select, SelectItem, TextInput } from "@carbon/react";
import { ArrowRight, Email, Identification, Logout, Password, Security, User } from "@carbon/icons-react";
import { OrganisationHierarchyPicker } from "./OrganisationHierarchyPicker";
import { apiErrorFields } from "../../api/client";
import { apiFieldErrors, checkContactFields, contactBlurHandler, legacyFormatWarning, type FieldErrors } from "../../validation";
import { listAccessibleOrganisationUnits, type OrganisationUnit, listRoles, assignUserRole, updateUser, endUserSessions, resetUserPassword, type APIRole } from "../../api/users";

export type EditableUser = { organisationUnitID?: number; organisation?: string; uuid: string; username: string; firstName: string; middleName: string; lastName: string; email: string; phoneNumber: string; gender: string; rawStatus: string; isActive: boolean; roles: string[] };

export function UserEditPanel({ user, updatedBy, onClose, onUpdated, canEndSessions = false }: { user: EditableUser; updatedBy: string; onClose: () => void; onUpdated: () => void; canEndSessions?: boolean }) {
  const guardClose = useGuardedClose();
  const confirm = useConfirm();
  const [activeSection, setActiveSection] = useState("edit-user-account");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [sessionsNotice, setSessionsNotice] = useState("");
  const [endingSessions, setEndingSessions] = useState(false);
  async function signOutEverywhere() {
    if (!(await confirm({ title: `Sign ${user.username} out on every device?`, body: "They will need to sign in again on each device.", confirmLabel: "Sign out everywhere", danger: true }))) return;
    setEndingSessions(true); setSessionsNotice(""); setError("");
    endUserSessions(user.uuid).then(({ sessions_ended }) => setSessionsNotice(sessions_ended ? `Ended ${sessions_ended} session${sessions_ended === 1 ? "" : "s"}.` : "This user had no active sessions."))
      .catch((cause: Error) => setError(cause.message)).finally(() => setEndingSessions(false));
  }
  // Shown once; it is never stored in the browser and is gone when the panel closes.
  const [temporaryPassword, setTemporaryPassword] = useState("");
  const [resetting, setResetting] = useState(false);
  async function resetPassword() {
    if (!(await confirm({ title: `Reset ${user.username}'s password?`, body: "A temporary password will be shown once for you to give them. They must replace it when they next sign in, and they are signed out on every device.", confirmLabel: "Reset password", danger: true }))) return;
    setResetting(true); setTemporaryPassword(""); setSessionsNotice(""); setError("");
    resetUserPassword(user.uuid).then(({ temporary_password }) => setTemporaryPassword(temporary_password))
      .catch((cause: Error) => setError(cause.message)).finally(() => setResetting(false));
  }
  const [roles, setRoles] = useState<APIRole[]>([]);
  const [loadingRoles, setLoadingRoles] = useState(true);
  const [selectedRole, setSelectedRole] = useState(user.roles[0] ?? "");
  const [units, setUnits] = useState<OrganisationUnit[]>([]);
  const [selectedUnit, setSelectedUnit] = useState<number | null>(user.organisationUnitID || null);
  const organisationChanged = selectedUnit !== (user.organisationUnitID || null);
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
    event.preventDefault(); if (saving) return; setError(""); if (!selectedUnit || (organisationChanged && !units.some((unit) => unit.id === selectedUnit))) { setError("Select an available organisation."); return; }
    const data = new FormData(event.currentTarget); const value = (key: string) => String(data.get(key) ?? "").trim(); const optional = (key: string) => value(key) || null;
    // Unchanged values are not re-validated, so legacy data never blocks a save.
    const contact = checkContactFields(data, [{ name: "email", kind: "email", required: true }, { name: "phone_number", kind: "phone" }], { email: user.email, phone_number: user.phoneNumber });
    setFieldErrors(contact.errors);
    if (Object.keys(contact.errors).length > 0) return;
    const status = value("status");
    // Deactivating locks the user out, so it is confirmed first.
    if (user.isActive && user.rawStatus.toLowerCase() === "active" && status !== "active" && !(await confirm({ title: `Deactivate ${user.username}?`, body: `${user.username} will not be able to sign in until their status is set back to Active.`, confirmLabel: "Deactivate user", danger: true }))) return;
    setSaving(true);
    try {
      await updateUser(user.uuid, { username: value("username"), first_name: optional("first_name"), middle_name: optional("middle_name"), last_name: optional("last_name"), email: contact.values.email ?? "", phone_number: contact.values.phone_number, gender: optional("gender"), status, is_active: status === "active", updated_by: updatedBy, organisation_unit_id: organisationChanged ? selectedUnit : undefined });
      if (selectedRole !== user.roles[0]) await assignUserRole(user.uuid, selectedRole, updatedBy);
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
        <FormSection id="edit-user-account" title={<> Account information </>} icon={<Security size={19} />}><div className="member-section-grid"><TextInput size="sm" id="edit-user-username" name="username" labelText="Username" defaultValue={user.username} required /><OrganisationHierarchyPicker label="Organisation" helpText="Select a district, county, or facility." emptyText="No organisations in your scope have an active provider." units={units} selectedName={selectedUnit && !organisationChanged ? user.organisation : undefined} selectedID={selectedUnit} onSelect={setSelectedUnit} loading={loadingUnits} error={unitsError} onRetry={loadUnits} /><Select id="edit-user-role" labelText="Role" value={selectedRole} onChange={(event) => setSelectedRole(event.target.value)} disabled={loadingRoles} required><SelectItem value="" text={loadingRoles ? "Loading roles…" : "Select a role"} />{roles.map((role) => <SelectItem key={role.id} value={role.role_name} text={role.role_name} />)}</Select></div></FormSection>
        <FormSection id="edit-user-personal" title={<> Personal information </>} icon={<User size={19} />}><div className="member-section-grid"><TextInput size="sm" id="edit-user-first-name" name="first_name" labelText="First name" defaultValue={user.firstName} /><TextInput size="sm" id="edit-user-middle-name" name="middle_name" labelText="Middle name" defaultValue={user.middleName} /><TextInput size="sm" id="edit-user-last-name" name="last_name" labelText="Last name" defaultValue={user.lastName} /><RadioButtonGroup className="member-gender-options" legendText="Sex" name="gender" orientation="horizontal" defaultSelected={user.gender.toLowerCase() || undefined}><RadioButton id="edit-user-gender-female" labelText="Female" value="female" /><RadioButton id="edit-user-gender-male" labelText="Male" value="male" /></RadioButtonGroup></div></FormSection>
        <FormSection id="edit-user-contact" title={<> Contact information </>} icon={<Email size={19} />}><div className="member-section-grid"><TextInput size="sm" id="edit-user-email" name="email" type="email" labelText="Email address" maxLength={254} defaultValue={user.email} required {...fieldProps("email", "email", user.email ?? "")} warn={!fieldErrors.email && Boolean(legacyFormatWarning("email", user.email))} warnText={legacyFormatWarning("email", user.email)} /><TextInput size="sm" id="edit-user-phone" name="phone_number" type="tel" labelText="Phone number" defaultValue={user.phoneNumber} {...fieldProps("phone_number", "phone", user.phoneNumber ?? "")} warn={!fieldErrors.phone_number && Boolean(legacyFormatWarning("phone", user.phoneNumber))} warnText={legacyFormatWarning("phone", user.phoneNumber)} /></div></FormSection>
        <FormSection id="edit-user-status" title={<> Account status </>} icon={<Identification size={19} />}><div className="member-section-grid"><Select size="sm" id="edit-user-status-value" name="status" labelText="Status" defaultValue={user.rawStatus || (user.isActive ? "active" : "inactive")}><SelectItem value="active" text="Active" /><SelectItem value="pending" text="Pending" /><SelectItem value="inactive" text="Inactive" /></Select></div>
          {canEndSessions && <div className="user-sessions"><Button type="button" kind="tertiary" size="sm" renderIcon={Logout} disabled={endingSessions} onClick={signOutEverywhere}>{endingSessions ? "Signing out…" : "Sign out everywhere"}</Button><p className="cds--form__helper-text">Ends this user's sessions on every device. They can sign in again unless the account is inactive.</p>{sessionsNotice && <InlineNotification kind="success" lowContrast hideCloseButton title={sessionsNotice} />}
            <Button type="button" kind="tertiary" size="sm" renderIcon={Password} disabled={resetting} onClick={resetPassword}>{resetting ? "Resetting…" : "Reset password"}</Button><p className="cds--form__helper-text">Gives {user.username} a temporary password that they must change when they next sign in.</p>
            {temporaryPassword && <div className="temporary-password" role="status"><strong>Temporary password for {user.username}</strong>
              <CodeSnippet type="single" feedback="Copied" aria-label="Temporary password">{temporaryPassword}</CodeSnippet>
              <p className="cds--form__helper-text">Give it to {user.username} in person or by phone. It will not be shown again; reset again if it is lost.</p></div>}</div>}</FormSection>
      </div>
      <FormActions><Button type="button" kind="secondary" onClick={guardClose(onClose)}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={saving || loadingRoles || loadingUnits || !!unitsError || !selectedUnit || !selectedRole}>{saving ? "Saving…" : "Save changes"}</Button></FormActions>
    </RegistrationForm>
  </div>;
}
