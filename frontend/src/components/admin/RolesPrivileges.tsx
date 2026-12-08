import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { Button, Checkbox, InlineNotification, Select, SelectItem, Tag, TextArea, TextInput } from "@carbon/react";
import { Add, ArrowRight, Edit, UserRole } from "@carbon/icons-react";
import { ListPage, PageHeading, TableSearch } from "../layout/ListPage";
import { FormActions, FormSection, RegistrationForm, RegistrationHeader, RegistrationModal } from "../layout/Registration";
import { createRole, getRolePrivileges, listPrivileges, listRoles, replaceRolePrivileges, roleIsActive, setRoleStatus, updateRole, type APIPrivilege, type APIRole } from "../../api/users";

export const levelNames: Record<number, string> = { 1: "National", 2: "Region", 3: "District", 4: "Local government", 5: "Subcounty / division", 6: "Facility", 7: "Clinic" };
const levelRange = (role: APIRole) => `${levelNames[role.min_level ?? 1]} – ${levelNames[role.max_level ?? 7]}`;
// Privileges are grouped by the first word of their code, such as MEMBER_ or ROLE_.
const groupOf = (code: string) => code.split("_")[0];

type Editing = { role?: APIRole; codes: string[] };
type Permissions = { canCreate: boolean; canUpdate: boolean; canAssign: boolean };

/** Roles & Privileges: what each role may do and at which organisation levels it may be assigned (Tasks 44, 47). */
export function RolesPrivileges({ searchQuery, onSearchChange, canCreate, canUpdate, canAssign }: { searchQuery: string; onSearchChange: (value: string) => void } & Permissions) {
  const [roles, setRoles] = useState<APIRole[]>([]);
  const [privileges, setPrivileges] = useState<APIPrivilege[]>([]);
  const [selected, setSelected] = useState<APIRole | null>(null);
  const [selectedCodes, setSelectedCodes] = useState<string[]>([]);
  const [editing, setEditing] = useState<Editing | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [formError, setFormError] = useState("");
  const [success, setSuccess] = useState("");
  const load = useCallback(async () => {
    setLoading(true); setError("");
    try { const [r, p] = await Promise.all([listRoles(), listPrivileges()]); setRoles(r); setPrivileges(p); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not load roles."); }
    finally { setLoading(false); }
  }, []);
  useEffect(() => { void load(); }, [load]);
  async function toggleStatus(role: APIRole) {
    const next = roleIsActive(role) ? "INACTIVE" : "ACTIVE";
    if (next === "INACTIVE" && !window.confirm(`Deactivate ${role.role_name}? Users keep the role, but it grants nothing and can't be assigned until you activate it again.`)) return;
    setSaving(true); setError(""); setSuccess("");
    try { const updated = await setRoleStatus(role.id, next); setRoles((current) => current.map((item) => item.id === updated.id ? { ...item, status: updated.status } : item)); setSelected((current) => current && current.id === updated.id ? { ...current, status: updated.status } : current); setSuccess(`${role.role_name} is now ${next === "ACTIVE" ? "active" : "inactive"}.`); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not change the role status."); }
    finally { setSaving(false); }
  }
  const statusTag = (role: APIRole) => roleIsActive(role) ? <Tag size="sm" type="green">Active</Tag> : <Tag size="sm" type="gray">Inactive</Tag>;
  useEffect(() => {
    if (!selected) { setSelectedCodes([]); return; }
    let current = true;
    getRolePrivileges(selected.id).then((result) => { if (current) setSelectedCodes(result.privilege_codes); }).catch((cause: Error) => { if (current) setError(cause.message); });
    return () => { current = false; };
  }, [selected]);
  const groups = useMemo(() => {
    const byGroup = new Map<string, APIPrivilege[]>();
    for (const privilege of privileges) byGroup.set(groupOf(privilege.privilege_code), [...(byGroup.get(groupOf(privilege.privilege_code)) ?? []), privilege]);
    return [...byGroup.entries()];
  }, [privileges]);
  const query = searchQuery.trim().toLowerCase();
  const visible = roles.filter((role) => `${role.role_name} ${role.role_code ?? ""}`.toLowerCase().includes(query));

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editing || saving) return;
    const data = new FormData(event.currentTarget);
    const value = (key: string) => String(data.get(key) ?? "").trim();
    const input = { role_code: editing.role ? undefined : value("role_code"), role_name: value("role_name"), description: value("description") || null, min_level: Number(value("min_level")), max_level: Number(value("max_level")) };
    if (input.min_level > input.max_level) { setFormError("The lowest level must not be below the highest level."); return; }
    setSaving(true); setFormError("");
    try {
      const role = editing.role ? (canUpdate ? await updateRole(editing.role.id, input) : editing.role) : await createRole(input);
      if (canAssign) await replaceRolePrivileges(role.id, editing.codes);
      setEditing(null); setSuccess(`${input.role_name} saved.`); setSelected(null); await load();
    } catch (cause) { setFormError(cause instanceof Error ? cause.message : "Could not save the role."); }
    finally { setSaving(false); }
  }
  const toggleCode = (code: string, checked: boolean) => setEditing((current) => current && ({ ...current, codes: checked ? [...new Set([...current.codes, code])] : current.codes.filter((item) => item !== code) }));

  return <ListPage className="actions-table-page">
    <PageHeading><div><h1>Roles &amp; Privileges</h1><p>What each role may do, and the organisation levels it may be assigned at. Deactivate roles you are not using; users keep them until they are activated again.</p></div><div className="users-heading-actions">
      <TableSearch id="roles-search" label="Search roles" value={searchQuery} onChange={onSearchChange} />
      {canCreate && <Button className="diagram-primary-action" kind="primary" size="md" renderIcon={Add} disabled={loading} onClick={() => { setEditing({ codes: [] }); setFormError(""); setSuccess(""); }}>Add role</Button>}
    </div></PageHeading>
    {error && <><InlineNotification kind="error" title="Could not load roles" subtitle={error} hideCloseButton /><Button kind="ghost" onClick={() => void load()}>Retry</Button></>}
    {success && <InlineNotification kind="success" title={success} onClose={() => setSuccess("")} />}
    <div className="resource-master-detail"><div className="resource-table-wrap"><table className="resource-table"><thead><tr><th>Role</th><th>Code</th><th>Can be assigned at</th><th>Status</th></tr></thead><tbody>
      {visible.map((role) => <tr key={role.id} className={selected?.id === role.id ? "selected" : ""} onClick={() => setSelected(role)}><td>{role.role_name}</td><td>{role.role_code}</td><td>{levelRange(role)}</td><td>{statusTag(role)}</td></tr>)}
    </tbody></table>
      {loading && <div className="resource-empty" role="status"><UserRole size={28} /><p>Loading roles…</p></div>}
      {!loading && !error && !visible.length && <div className="resource-empty"><UserRole size={28} /><p>No roles match your search.</p></div>}
    </div><aside className={`resource-context${selected ? " open" : ""}`} aria-hidden={!selected}>{selected ? <>
      <header><h2>{selected.role_name} {statusTag(selected)}</h2><button aria-label="Close details" onClick={() => setSelected(null)}>×</button></header>
      {!roleIsActive(selected) && <p className="role-inactive-note">Inactive: users who hold it keep it, but it grants nothing and can't be assigned.</p>}
      <dl>{[["Code", selected.role_code ?? ""], ["Can be assigned at", levelRange(selected)], ["Description", selected.description || "—"], ["Privileges", String(selectedCodes.length)]].map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>
      <ul className="role-privilege-list">{selectedCodes.map((code) => <li key={code}>{privileges.find((item) => item.privilege_code === code)?.privilege_name ?? code}</li>)}</ul>
      <div className="role-actions">{(canUpdate || canAssign) && <Button kind="tertiary" size="sm" renderIcon={Edit} onClick={() => { setEditing({ role: selected, codes: selectedCodes }); setFormError(""); setSuccess(""); }}>Edit role</Button>}
      {canUpdate && <Button kind={roleIsActive(selected) ? "danger--tertiary" : "tertiary"} size="sm" disabled={saving} onClick={() => void toggleStatus(selected)}>{roleIsActive(selected) ? "Deactivate role" : "Activate role"}</Button>}</div>
    </> : <div className="context-empty"><div><UserRole size={34} /></div><h2>No role selected</h2><p>Select a role to see its privileges and where it may be assigned.</p></div>}</aside></div>
    {editing && <RegistrationModal layout="entity" open size="lg" preventCloseOnClickOutside onClose={() => { if (!saving) setEditing(null); }}>
      <div className="member-create-panel entity-registration-panel">
        <RegistrationHeader eyebrow="Roles & Privileges" title={editing.role ? `Edit ${editing.role.role_name}` : "Add role"} description="Changes apply to everyone who holds this role. You can only grant privileges you hold yourself." busy={saving} onClose={() => setEditing(null)} />
        {formError && <InlineNotification kind="error" lowContrast title="Could not save the role" subtitle={formError} onClose={() => setFormError("")} />}
        <RegistrationForm className="entity-registration-form" onSubmit={save}>
          <div className="member-form-sections">
            <FormSection id="role-details" title={<> Role details </>} icon={<UserRole size={19} />}><div className="member-section-grid">
              {!editing.role && <TextInput size="sm" id="role-code" name="role_code" labelText="Code" helperText="Upper-case letters, digits and underscores, e.g. FIELD_AGENT." required disabled={saving} />}
              <TextInput size="sm" id="role-name" name="role_name" labelText="Name" defaultValue={editing.role?.role_name} required disabled={saving || (!!editing.role && !canUpdate)} />
              <Select size="sm" id="role-min-level" name="min_level" labelText="Highest level it can be assigned at" defaultValue={String(editing.role?.min_level ?? 1)} disabled={saving || (!!editing.role && !canUpdate)}>{Object.entries(levelNames).map(([level, name]) => <SelectItem key={level} value={level} text={`${level} – ${name}`} />)}</Select>
              <Select size="sm" id="role-max-level" name="max_level" labelText="Lowest level it can be assigned at" defaultValue={String(editing.role?.max_level ?? 7)} disabled={saving || (!!editing.role && !canUpdate)}>{Object.entries(levelNames).map(([level, name]) => <SelectItem key={level} value={level} text={`${level} – ${name}`} />)}</Select>
              <TextArea id="role-description" name="description" labelText="Description (optional)" rows={2} defaultValue={editing.role?.description} disabled={saving || (!!editing.role && !canUpdate)} />
            </div></FormSection>
            <FormSection id="role-privileges" title={<> Privileges ({editing.codes.length}) </>} icon={<Edit size={19} />}><div className="role-privilege-groups">
              {groups.map(([group, items]) => <fieldset key={group} className="role-privilege-group"><legend className="cds--label">{group.charAt(0) + group.slice(1).toLowerCase()}</legend>
                {items.map((privilege) => <Checkbox key={privilege.privilege_code} id={`privilege-${privilege.privilege_code}`} labelText={privilege.privilege_name} title={privilege.privilege_code} checked={editing.codes.includes(privilege.privilege_code)} disabled={saving || !canAssign} onChange={(_, { checked }) => toggleCode(privilege.privilege_code, checked)} />)}
              </fieldset>)}
            </div></FormSection>
          </div>
          <FormActions><Button type="button" kind="secondary" disabled={saving} onClick={() => setEditing(null)}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={saving}>{saving ? "Saving…" : "Save role"}</Button></FormActions>
        </RegistrationForm>
      </div>
    </RegistrationModal>}
  </ListPage>;
}
