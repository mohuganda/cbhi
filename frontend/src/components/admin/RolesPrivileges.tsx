import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { Button, Checkbox, InlineNotification, TextArea, TextInput } from "@carbon/react";
import { Add, ArrowRight, Edit, TrashCan, UserRole } from "@carbon/icons-react";
import { useConfirm, useToast } from "../layout/AppLayout";
import { ListPage, PageHeading, TableSearch } from "../layout/ListPage";
import { FormActions, FormSection, RegistrationForm, RegistrationHeader, RegistrationModal, useGuardedClose } from "../layout/Registration";
import { createRole, deleteRole, getRolePrivileges, listPrivileges, listRoles, replaceRolePrivileges, updateRole, type APIPrivilege, type APIRole } from "../../api/users";

// Privileges are grouped by the first word of their code, such as MEMBER_ or ROLE_.
export const privilegeGroup = (code: string) => { const word = code.split("_")[0]; return word.charAt(0) + word.slice(1).toLowerCase(); };

/** Privileges you may add to a role: those granted by any role you hold. Keeping or removing is always allowed. */
export function heldPrivileges(roles: APIRole[], grants: Record<number, string[]>, myRoleCodes: readonly string[]) {
  const mine = new Set(myRoleCodes.map((code) => code.trim().toUpperCase()));
  return new Set(roles.filter((role) => mine.has((role.role_code ?? "").toUpperCase())).flatMap((role) => grants[role.id] ?? []));
}

/** Roles & Privileges: what each active role grants. Scheme Administrators create, edit and delete roles. */
export function RolesPrivileges({ searchQuery, onSearchChange, myRoleCodes }: { searchQuery: string; onSearchChange: (value: string) => void; myRoleCodes: readonly string[] }) {
  const toast = useToast();
  const confirm = useConfirm();
  const [roles, setRoles] = useState<APIRole[]>([]);
  const [privileges, setPrivileges] = useState<APIPrivilege[]>([]);
  const [grants, setGrants] = useState<Record<number, string[]>>({});
  const [selectedID, setSelectedID] = useState<number | null>(null);
  // A role being edited, or "new" while creating one.
  const [editing, setEditing] = useState<APIRole | "new" | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    setLoading(true); setError("");
    try {
      const [loadedRoles, loadedPrivileges] = await Promise.all([listRoles(), listPrivileges()]);
      const loadedGrants = await Promise.all(loadedRoles.map((role) => getRolePrivileges(role.id)));
      setRoles(loadedRoles); setPrivileges(loadedPrivileges);
      setGrants(Object.fromEntries(loadedRoles.map((role, index) => [role.id, loadedGrants[index].privilege_codes])));
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not load roles."); }
    finally { setLoading(false); }
  }, []);
  useEffect(() => { void load(); }, [load]);
  const names = useMemo(() => new Map(privileges.map((item) => [item.privilege_code, item.privilege_name])), [privileges]);
  const held = useMemo(() => heldPrivileges(roles, grants, myRoleCodes), [roles, grants, myRoleCodes]);
  const query = searchQuery.trim().toLowerCase();
  const visible = roles.filter((role) => `${role.role_name} ${role.role_code ?? ""} ${role.description ?? ""}`.toLowerCase().includes(query));
  const selected = roles.find((role) => role.id === selectedID) ?? null;
  const selectedCodes = selected ? grants[selected.id] ?? [] : [];
  const editingRole = editing === "new" ? null : editing;

  async function remove(role: APIRole) {
    if (deleting || !await confirm({ title: `Delete ${role.role_name}?`, body: "Users can no longer be given this role. A role can only be deleted once nobody holds it.", confirmLabel: "Delete", danger: true })) return;
    setDeleting(true);
    try { await deleteRole(role.id); setSelectedID(null); toast.success(`${role.role_name} deleted.`); void load(); }
    catch (cause) { toast.error(cause instanceof Error ? cause.message : "Could not delete the role."); }
    finally { setDeleting(false); }
  }

  return <ListPage className="actions-table-page">
    <PageHeading><div><h1>Roles &amp; Privileges</h1><p>What each role allows. A change applies to everyone who holds the role.</p></div><div className="users-heading-actions">
      <TableSearch id="roles-search" label="Search roles" value={searchQuery} onChange={onSearchChange} />
      <Button kind="primary" size="md" renderIcon={Add} disabled={loading} onClick={() => setEditing("new")}>New role</Button>
    </div></PageHeading>
    <InlineNotification kind="info" lowContrast hideCloseButton title="Privileges are not enforced yet." subtitle="Access still depends on the role: Scheme Administrators can use the administration pages, and every other role works like Scheme User." />
    {error && <><InlineNotification kind="error" title="Could not load roles" subtitle={error} hideCloseButton /><Button kind="ghost" onClick={() => void load()}>Retry</Button></>}
    <div className="resource-master-detail"><div className="resource-table-wrap"><table className="resource-table"><thead><tr><th>Role</th><th>Code</th><th>Privileges</th><th>Description</th></tr></thead><tbody>
      {!loading && visible.map((role) => <tr key={role.id} className={selectedID === role.id ? "selected" : ""} onClick={() => setSelectedID(role.id)}>
        <td>{role.role_name}</td><td>{role.role_code}</td><td>{(grants[role.id] ?? []).length}</td><td>{role.description || "—"}</td>
      </tr>)}
    </tbody></table>
      {loading && <div className="resource-empty" role="status"><UserRole size={28} /><p>Loading roles…</p></div>}
      {!loading && !error && !visible.length && <div className="resource-empty"><UserRole size={28} /><p>No roles match your search.</p></div>}
    </div><aside className={`resource-context${selected ? " open" : ""}`} aria-hidden={!selected}>{selected ? <>
      <header><h2>{selected.role_name}</h2><button aria-label="Close details" onClick={() => setSelectedID(null)}>×</button></header>
      <dl>{[["Code", selected.role_code ?? "—"], ["Description", selected.description || "—"], ["Privileges", String(selectedCodes.length)]].map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>
      {selectedCodes.length ? <ul className="role-privilege-list">{selectedCodes.map((code) => <li key={code} title={code}>{names.get(code) ?? code}</li>)}</ul> : <p>This role grants no privileges.</p>}
      <div className="role-actions"><Button kind="tertiary" size="sm" renderIcon={Edit} onClick={() => setEditing(selected)}>Edit role</Button>
        {!selected.is_system && <Button kind="danger--ghost" size="sm" renderIcon={TrashCan} disabled={deleting} onClick={() => void remove(selected)}>{deleting ? "Deleting…" : "Delete role"}</Button>}</div>
    </> : <div className="context-empty"><div><UserRole size={34} /></div><h2>No role selected</h2><p>Select a role to see the privileges it grants.</p></div>}</aside></div>
    <RegistrationModal layout="entity" open={!!editing} size="lg" preventCloseOnClickOutside onClose={() => setEditing(null)}>
      {editing && <RoleForm role={editingRole} privileges={privileges} codes={editingRole ? grants[editingRole.id] ?? [] : []} held={held} heldElsewhere={heldPrivileges(roles.filter((role) => role.id !== editingRole?.id), grants, myRoleCodes)}
        onClose={() => setEditing(null)} onSaved={(message) => { setEditing(null); toast.success(message); void load(); }} />}
    </RegistrationModal>
  </ListPage>;
}

/** Edits a role, or creates one when role is null. */
function RoleForm({ role, privileges, codes: initialCodes, held, heldElsewhere, onClose, onSaved }: { role: APIRole | null; privileges: APIPrivilege[]; codes: string[]; held: Set<string>; heldElsewhere: Set<string>; onClose: () => void; onSaved: (message: string) => void }) {
  const confirm = useConfirm();
  const guardClose = useGuardedClose();
  const [codes, setCodes] = useState(initialCodes);
  const [filter, setFilter] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const groups = useMemo(() => {
    const term = filter.trim().toLowerCase();
    const byGroup = new Map<string, APIPrivilege[]>();
    for (const item of privileges) {
      if (term && !`${item.privilege_name} ${item.privilege_code}`.toLowerCase().includes(term)) continue;
      byGroup.set(privilegeGroup(item.privilege_code), [...(byGroup.get(privilegeGroup(item.privilege_code)) ?? []), item]);
    }
    return [...byGroup.entries()];
  }, [privileges, filter]);
  const toggle = (code: string, checked: boolean) => setCodes((current) => checked ? [...new Set([...current, code])] : current.filter((item) => item !== code));

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (saving) return;
    const data = new FormData(event.currentTarget);
    const name = String(data.get("role_name") ?? "").trim();
    const description = String(data.get("description") ?? "").trim() || null;
    if (!name) { setError("Enter a name for the role."); return; }
    const removed = initialCodes.filter((code) => !codes.includes(code));
    const privilegesChanged = removed.length > 0 || codes.some((code) => !initialCodes.includes(code));
    // Your own grants come from your roles, so removing one here can take away your ability to give it back.
    const lost = removed.filter((code) => held.has(code) && !heldElsewhere.has(code));
    if (lost.length && !await confirm({ title: "Remove privileges you hold?", body: <>Your own role grants {lost.length === 1 ? "this privilege" : `these ${lost.length} privileges`}. Once removed, you will not be able to add {lost.length === 1 ? "it" : "them"} back to any role.</>, confirmLabel: "Remove", danger: true })) return;
    setSaving(true); setError("");
    try {
      if (!role) { await createRole({ role_name: name, description, privilege_codes: codes }); onSaved(`${name} created.`); return; }
      if (name !== role.role_name || description !== (role.description || null)) await updateRole(role.id, { role_name: name, description });
      if (privilegesChanged) await replaceRolePrivileges(role.id, codes);
      onSaved(`${name} saved.`);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not save the role."); }
    finally { setSaving(false); }
  }

  return <div className="member-create-panel entity-registration-panel">
    <RegistrationHeader eyebrow="Roles & Privileges" title={role ? `Edit ${role.role_name}` : "New role"} description={role ? "Changes apply to everyone who holds this role. You can only add privileges that one of your roles grants." : "Users can be given the role once it is created. You can only add privileges that one of your roles grants."} busy={saving} onClose={onClose} />
    {error && <InlineNotification kind="error" lowContrast title="Could not save the role" subtitle={error} onClose={() => setError("")} />}
    <RegistrationForm className="entity-registration-form" onSubmit={save}>
      <div className="member-form-sections">
        <FormSection id="role-details" title={<> Role details </>} icon={<UserRole size={19} />}><div className="member-section-grid">
          {role && <TextInput size="sm" id="role-code" labelText="Code" value={role.role_code ?? ""} readOnly helperText="The code identifies the role for sign-in and cannot change." />}
          <TextInput size="sm" id="role-name" name="role_name" labelText="Name" defaultValue={role?.role_name} maxLength={100} required disabled={saving} helperText={role ? undefined : "The role's code is made from its name and cannot change later."} />
          <TextArea id="role-description" name="description" labelText="Description (optional)" rows={2} defaultValue={role?.description} disabled={saving} />
        </div></FormSection>
        <FormSection id="role-privileges" title={<> Privileges ({codes.length}) </>} icon={<Edit size={19} />}>
          {/* Filtering is not an edit, so it stays out of the unsaved-changes check. */}
          <div className="role-privilege-filter" onInput={(event) => event.stopPropagation()} onChange={(event) => event.stopPropagation()}>
            <TextInput size="sm" id="role-privilege-filter" labelText="Filter privileges" placeholder="Search by name or code" value={filter} onChange={(event) => setFilter(event.target.value)} />
          </div>
          <div className="role-privilege-groups">
            {groups.map(([group, items]) => <fieldset key={group} className="role-privilege-group"><legend className="cds--label">{group}</legend>
              {items.map((item) => {
                const granted = codes.includes(item.privilege_code);
                const locked = !granted && !initialCodes.includes(item.privilege_code) && !held.has(item.privilege_code);
                return <Checkbox key={item.privilege_code} id={`privilege-${item.privilege_code}`} labelText={item.privilege_name} title={locked ? `${item.privilege_code}: none of your roles grants this` : item.privilege_code}
                  checked={granted} disabled={saving || locked} onChange={(_, { checked }) => toggle(item.privilege_code, checked)} />;
              })}
            </fieldset>)}
            {!groups.length && <p>No privileges match “{filter}”.</p>}
          </div>
        </FormSection>
      </div>
      <FormActions><Button type="button" kind="secondary" disabled={saving} onClick={guardClose(onClose)}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={saving}>{saving ? "Saving…" : role ? "Save role" : "Create role"}</Button></FormActions>
    </RegistrationForm>
  </div>;
}
