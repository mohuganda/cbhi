import { RegistrationForm } from "../layout/Registration";
import { FormActions, FormSection, RegistrationHeader } from "../layout/Registration";
import { FormEvent, useEffect, useState } from "react";
import { Button, InlineNotification, MultiSelect, RadioButton, RadioButtonGroup, Select, SelectItem, TextInput } from "@carbon/react";
import { ArrowRight, Email, Identification, Security, User } from "@carbon/icons-react";
import { OrganisationHierarchyPicker } from "./OrganisationHierarchyPicker";
import { apiErrorFields } from "../../api/client";
import { apiFieldErrors, checkContactFields, contactBlurHandler, type FieldErrors } from "../../validation";
import { createUser, listAccessibleOrganisationUnits, type OrganisationUnit, listRoles, replaceUserRoles, roleIsActive, type APIRole } from "../../api/users";

export function UserCreatePanel({ createdBy, onClose, onCreated }: { createdBy: string; onClose: () => void; onCreated: () => void }) {
  const [activeSection, setActiveSection] = useState("user-account");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [units, setUnits] = useState<OrganisationUnit[]>([]);
 const [roles, setRoles] = useState<APIRole[]>([]);
  const [loadingRoles, setLoadingRoles] = useState(true);
  const [loadingUnits, setLoadingUnits] = useState(true);
  const [unitsError, setUnitsError] = useState("");
  const [selectedUnit, setSelectedUnit] = useState<number | null>(null);
  const [selectedRoles, setSelectedRoles] = useState<string[]>([]);
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const fieldProps = (name: string, kind: "phone" | "email", stored?: string | null) => ({ invalid: Boolean(fieldErrors[name]), invalidText: fieldErrors[name], onChange: () => setFieldErrors((current) => ({ ...current, [name]: "" })), onBlur: contactBlurHandler(name, kind, setFieldErrors, stored) });
  const steps = [["user-account", "Account information", "Sign-in and access details"], ["user-personal", "Personal information", "Name and gender"], ["user-contact", "Contact information", "Email and phone details"]];

  function loadUnits() {
    setLoadingUnits(true);
    setUnitsError("");
    listAccessibleOrganisationUnits().then(setUnits)
      .catch((cause: Error) => setUnitsError(cause.message))
      .finally(() => setLoadingUnits(false));
  }
  useEffect(() => {
    listRoles().then((items) => setRoles(items.filter(roleIsActive))).catch((cause: Error) => setError(cause.message)).finally(() => setLoadingRoles(false));
    loadUnits();
  }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    if (selectedUnit == null) { setError("Select an organisation."); return; }
    const data = new FormData(event.currentTarget); const value = (key: string) => String(data.get(key) ?? "").trim(); const optional = (key: string) => value(key) || null;
    const contact = checkContactFields(data, [{ name: "email", kind: "email", required: true }, { name: "phone_number", kind: "phone" }]);
    setFieldErrors(contact.errors);
    if (Object.keys(contact.errors).length > 0) return;
    setSubmitting(true);
    try { const status = "active"; const created = await createUser({ username: value("username"), password: value("password"), first_name: optional("first_name"), middle_name: optional("middle_name"), last_name: optional("last_name"), email: contact.values.email ?? "", phone_number: contact.values.phone_number, gender: optional("gender"), status, is_active: status === "active", created_by: createdBy, organisation_unit_id: selectedUnit, role_name: selectedRoles[0], is_primary: true }); if (selectedRoles.length > 1) await replaceUserRoles(created.uuid, selectedRoles.map((role_name) => ({ role_name, organisation_unit_id: selectedUnit })), createdBy); onCreated(); }
    catch (cause) { setFieldErrors((current) => ({ ...current, ...apiFieldErrors(apiErrorFields(cause)) })); setError(cause instanceof Error ? cause.message : "User creation failed."); } finally { setSubmitting(false); }
  }

  return <div className="member-create-panel user-registration-panel"><RegistrationHeader eyebrow={<> User management </>} title={<> Create system user </>} description={<> Capture account, personal, contact, and access information in one transaction. </>} onClose={onClose} />{error && <InlineNotification kind="error" lowContrast title="Could not create user" subtitle={error} onClose={() => setError("")} />}<RegistrationForm className=" user-registration-form" onSubmit={submit}>
    <aside className="member-step-rail" aria-label="User creation sections"><ol>{steps.map(([id, title, description], index) => <li key={id} className={activeSection === id ? "active" : ""}><a href={`#${id}`} onClick={() => setActiveSection(id)}><span>{index + 1}</span><div><strong>{title}</strong><small>{description}</small></div></a></li>)}</ol><div className="member-help"><b>Need help?</b><p>Contact your system administrator for help assigning the correct role.</p></div></aside>
    <div className="member-form-sections">
      <FormSection id="user-account" title={<> Account information </>} icon={<Security size={19} />}><div className="member-section-grid"><TextInput size="sm" id="create-user-username" name="username" labelText="Username" autoComplete="username" required /><TextInput size="sm" id="create-user-password" name="password" type="password" labelText="Temporary password" autoComplete="new-password" required /><OrganisationHierarchyPicker units={units} selectedID={selectedUnit} onSelect={setSelectedUnit} loading={loadingUnits} error={unitsError} onRetry={loadUnits} /><MultiSelect<APIRole> className="user-role-dropdown" id="create-user-roles" titleText="Roles" label={loadingRoles ? "Loading roles…" : "Select roles"} items={roles} itemToString={(role) => role?.role_name ?? ""} selectedItems={roles.filter((role) => selectedRoles.includes(role.role_name))} onChange={({ selectedItems }) => setSelectedRoles((selectedItems ?? []).map((role) => role.role_name))} disabled={loadingRoles} size="sm" /></div></FormSection>
      <FormSection id="user-personal" title={<> Personal information </>} icon={<User size={19} />}><div className="member-section-grid"><TextInput size="sm" id="create-user-first-name" name="first_name" labelText="First name" /><TextInput size="sm" id="create-user-middle-name" name="middle_name" labelText="Middle name" /><TextInput size="sm" id="create-user-last-name" name="last_name" labelText="Last name" /><RadioButtonGroup className="member-gender-options" legendText="Sex" name="gender" orientation="horizontal"><RadioButton id="create-user-gender-female" labelText="Female" value="female" /><RadioButton id="create-user-gender-male" labelText="Male" value="male" /></RadioButtonGroup></div></FormSection>
      <FormSection id="user-contact" title={<> Contact information </>} icon={<Email size={19} />}><div className="member-section-grid"><TextInput size="sm" id="create-user-email" name="email" type="email" labelText="Email address" maxLength={254} required {...fieldProps("email", "email")} /><TextInput size="sm" id="create-user-phone" name="phone_number" type="tel" labelText="Phone number" placeholder="07XX XXX XXX" {...fieldProps("phone_number", "phone")} /></div></FormSection>
      
    </div><FormActions><Button type="button" kind="secondary" onClick={onClose}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={submitting || loadingRoles || loadingUnits || !!unitsError || selectedUnit == null || selectedRoles.length === 0}>{submitting ? "Creating…" : "Create user"}</Button></FormActions>
  </RegistrationForm></div>;
}
