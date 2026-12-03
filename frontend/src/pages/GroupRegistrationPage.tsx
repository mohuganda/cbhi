import { GroupMembershipFields, readGroupMembershipCounts } from "../components/admin/GroupMembershipFields";
import { FormEvent, useEffect, useMemo, useState } from "react";
import { listActiveGroupTypes, registerGroup } from "../api/groups";
import { listLocations } from "../api/locations";
import type { GroupMemberInput, GroupRegistrationPayload, GroupType, Location } from "../types/api";
import { apiErrorFields } from "../api/client";
import { apiFieldErrors, checkContactFields, contactBlurHandler, type FieldErrors } from "../validation";

const today = new Date().toISOString().slice(0, 10);
const localNow = new Date(Date.now() - new Date().getTimezoneOffset() * 60_000)
  .toISOString()
  .slice(0, 16);

const emptyMember = (): GroupMemberInput => ({
  member_number: "",
  member_role: "",
  membership_number: "",
  join_date: today,
  exit_date: null,
  is_current: true,
});

const optional = (data: FormData, key: string) => {
  const value = String(data.get(key) ?? "").trim();
  return value || null;
};

const timestamp = (value: FormDataEntryValue | null) =>
  value ? new Date(String(value)).toISOString() : null;

type AddressLevel = "country" | "sub_region" | "district" | "county" | "subcounty" | "parish" | "village";
const addressLevels: AddressLevel[] = ["country", "sub_region", "district", "county", "subcounty", "parish", "village"];
const emptyAddress = (): Record<AddressLevel, string> => ({ country: "", sub_region: "", district: "", county: "", subcounty: "", parish: "", village: "" });

function locationOptions(locations: Location[], selected: Record<AddressLevel, string>, level: AddressLevel) {
  const levelIndex = addressLevels.indexOf(level);
  const parents = addressLevels.slice(0, levelIndex);
  if (parents.some((parent) => !selected[parent])) return [];
  const matches = locations.filter((location) => parents.every((parent) => location[parent] === selected[parent]));
  return [...new Set(matches.map((location) => location[level]).filter((value): value is string => Boolean(value)))].sort((a, b) => a.localeCompare(b));
}

export function GroupRegistrationPage({ createdBy = "", onBack }: { createdBy?: string; onBack?: () => void }) {
  const [groupTypes, setGroupTypes] = useState<GroupType[]>([]);
  const [locations, setLocations] = useState<Location[]>([]);
  const [address, setAddress] = useState<Record<AddressLevel, string>>(emptyAddress);
  const [membershipRevision, setMembershipRevision] = useState(0);
  const [members, setMembers] = useState<GroupMemberInput[]>([]);
  const [loadingTypes, setLoadingTypes] = useState(true);
  const [loadingLocations, setLoadingLocations] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const clearFieldError = (name: string) => setFieldErrors((current) => ({ ...current, [name]: "" }));
  const [success, setSuccess] = useState<{ name: string; number: string } | null>(null);

  useEffect(() => {
    listActiveGroupTypes()
      .then(setGroupTypes)
      .catch((cause: Error) => setError(`Could not load group types: ${cause.message}`))
      .finally(() => setLoadingTypes(false));
  }, []);

  useEffect(() => {
    listLocations()
      .then(setLocations)
      .catch((cause: Error) => setError(`Could not load locations: ${cause.message}`))
      .finally(() => setLoadingLocations(false));
  }, []);

  const completion = useMemo(() => (members.length ? "3 sections + members" : "3 sections"), [members.length]);

  const options = useMemo(() => Object.fromEntries(addressLevels.map((level) =>
    [level, locationOptions(locations, address, level)])) as Record<AddressLevel, string[]>, [locations, address]);

  const selectAddressLevel = (level: AddressLevel, value: string) => {
    const levelIndex = addressLevels.indexOf(level);
    setAddress((current) => ({
      ...current,
      ...Object.fromEntries(addressLevels.slice(levelIndex + 1).map((child) => [child, ""])),
      [level]: value,
    }));
  };

  const updateMember = <K extends keyof GroupMemberInput>(index: number, key: K, value: GroupMemberInput[K]) => {
    setMembers((current) => current.map((member, position) =>
      position === index ? { ...member, [key]: value } : member));
  };

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setSuccess(null);
    const form = event.currentTarget;
    if (!form.reportValidity()) return;
    const data = new FormData(form);
    const contact = checkContactFields(data, [{ name: "phone_number", kind: "phone" }, { name: "email", kind: "email" }]);
    setFieldErrors(contact.errors);
    if (Object.keys(contact.errors).length > 0) return;

    try {
      const payload: GroupRegistrationPayload = {
        ...readGroupMembershipCounts(data),
        group_number: String(data.get("group_number")),
        group_name: String(data.get("group_name")),
        group_type: String(data.get("group_type")),
        registration_date: optional(data, "registration_date"),
        registration_number: optional(data, "registration_number"),
        phone_number: contact.values.phone_number,
        email: contact.values.email,
        status: String(data.get("status")),
        created_by: String(data.get("created_by")),
        is_current: data.get("is_current") === "on",
        address: {
          country: optional(data, "country"),
          sub_region: optional(data, "sub_region"),
          district: optional(data, "district"),
          county: optional(data, "county"),
          subcounty: optional(data, "subcounty"),
          parish: optional(data, "parish"),
          village: optional(data, "village"),
          plot_number: optional(data, "plot_number"),
          postal_address: optional(data, "postal_address"),
          latitude: optional(data, "latitude") ? Number(data.get("latitude")) : null,
          longitude: optional(data, "longitude") ? Number(data.get("longitude")) : null,
          is_primary: data.get("is_primary") === "on",
          status: String(data.get("address_status")),
          effective_start_date: timestamp(data.get("effective_start_date"))!,
          effective_end_date: timestamp(data.get("effective_end_date")),
        },
        members: members.map((member) => ({
          ...member,
          member_role: member.member_role || undefined,
          membership_number: member.membership_number || undefined,
          exit_date: member.exit_date || null,
        })),
      };

      setSubmitting(true);
      const created = await registerGroup(payload);
      setSuccess({ name: created.group_name, number: created.group_number });
      form.reset();
      setMembershipRevision(value => value + 1);
      setMembers([]);
      setAddress(emptyAddress());
    } catch (cause) {
      setFieldErrors((current) => ({ ...current, ...apiFieldErrors(apiErrorFields(cause)) }));
      setError(cause instanceof Error ? cause.message : "Group registration failed");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand-mark">CB</div>
        <div className="brand-copy"><strong>CBHF</strong><span>Operations portal</span></div>
        <nav aria-label="Primary navigation">
          <a href="#" className="nav-item"><span>⌂</span>Overview</a>
          <a href="#" className="nav-item"><span>♙</span>Members</a>
          <a href="#" className="nav-item active"><span>◎</span>Groups</a>
          <a href="#" className="nav-item"><span>▤</span>Packages</a>
          <a href="#" className="nav-item"><span>◇</span>Payments</a>
        </nav>
        <div className="sidebar-footer"><span className="avatar">SA</span><div><strong>System Admin</strong><small>Administrator</small></div></div>
      </aside>

      <main className="workspace">
        <header className="topbar">
          <div><span className="crumb">Groups</span><span className="crumb-divider">/</span><strong>New registration</strong></div>
          <div className="group-form-top-actions">{onBack && <button type="button" onClick={onBack}>← Back to groups</button>}<span className="environment"><i /> API connected</span></div>
        </header>

        <div className="page-content">
          <div className="page-heading">
            <div><p className="eyebrow">Group management</p><h1>Register a new group</h1><p>Create the group profile, record its primary address, and optionally attach existing members.</p></div>
            <div className="form-meta"><span>{completion}</span><strong>Draft registration</strong></div>
          </div>

          {error && <div className="alert error-alert" role="alert"><strong>Registration needs attention</strong><span>{error}</span><button onClick={() => setError(null)} aria-label="Dismiss">×</button></div>}
          {success && <div className="alert success-alert" role="status"><strong>Group registered</strong><span>{success.name} ({success.number}) was created successfully.</span><button onClick={() => setSuccess(null)} aria-label="Dismiss">×</button></div>}

          <form onSubmit={handleSubmit}>
            <FormSection number="01" title="Group details" description="Core identity and registration information.">
              <div className="form-grid">
                <Field label="Group number" required><input name="group_number" placeholder="e.g. GRP-000124" required /></Field>
                <Field label="Group name" required><input name="group_name" placeholder="e.g. Bukoto Traders Association" required /></Field>
                <Field label="Group type" required>
                  <select name="group_type" required disabled={loadingTypes}><option value="">{loadingTypes ? "Loading group types…" : "Select group type"}</option>{groupTypes.map((type) => <option key={type.id} value={type.type_name}>{type.type_name}</option>)}</select>
                </Field>
                <Field label="Status" required><select name="status" defaultValue="active"><option value="active">Active</option><option value="inactive">Inactive</option><option value="pending">Pending</option></select></Field>
                <Field label="Registration date"><input name="registration_date" type="date" defaultValue={today} /></Field>
                <Field label="Registration number"><input name="registration_number" placeholder="Official registration reference" /></Field>
                <Field label="Phone number" error={fieldErrors.phone_number}><input name="phone_number" type="tel" placeholder="07XX XXX XXX" aria-invalid={Boolean(fieldErrors.phone_number)} onChange={() => clearFieldError("phone_number")} onBlur={contactBlurHandler("phone_number", "phone", setFieldErrors)} /></Field>
                <Field label="Email address" error={fieldErrors.email}><input name="email" type="email" maxLength={254} placeholder="group@example.org" aria-invalid={Boolean(fieldErrors.email)} onChange={() => clearFieldError("email")} onBlur={contactBlurHandler("email", "email", setFieldErrors)} /></Field>
                <Field label="Created by" required><input name="created_by" defaultValue={createdBy} placeholder="Username or staff ID" readOnly={Boolean(createdBy)} required /></Field>
                <label className="toggle-field"><input name="is_current" type="checkbox" defaultChecked /><span className="toggle" /><span><strong>Current group</strong><small>Available for active enrolment</small></span></label>
              </div>
            </FormSection>

            <GroupMembershipFields key={membershipRevision} id="page-group-membership" />

            <FormSection number="02" title="Primary address" description="Physical location and contact address for this group.">
              <div className="form-grid address-grid">
                <LocationField label="Country" level="country" value={address.country} options={options.country} loading={loadingLocations} onChange={selectAddressLevel} required />
                <LocationField label="Sub-region" level="sub_region" value={address.sub_region} options={options.sub_region} loading={loadingLocations} onChange={selectAddressLevel} />
                <LocationField label="District" level="district" value={address.district} options={options.district} loading={loadingLocations} onChange={selectAddressLevel} />
                <LocationField label="County" level="county" value={address.county} options={options.county} loading={loadingLocations} onChange={selectAddressLevel} />
                <LocationField label="Subcounty" level="subcounty" value={address.subcounty} options={options.subcounty} loading={loadingLocations} onChange={selectAddressLevel} />
                <LocationField label="Parish" level="parish" value={address.parish} options={options.parish} loading={loadingLocations} onChange={selectAddressLevel} />
                <LocationField label="Village" level="village" value={address.village} options={options.village} loading={loadingLocations} onChange={selectAddressLevel} />
                <Field label="Plot number"><input name="plot_number" /></Field>
                <Field label="Postal address" wide><input name="postal_address" placeholder="P.O. Box or postal address" /></Field>
                <Field label="Latitude"><input name="latitude" type="number" step="0.0000001" placeholder="0.3475960" /></Field>
                <Field label="Longitude"><input name="longitude" type="number" step="0.0000001" placeholder="32.5825200" /></Field>
                <Field label="Address status" required><select name="address_status" defaultValue="active"><option value="active">Active</option><option value="inactive">Inactive</option></select></Field>
                <Field label="Effective from" required><input name="effective_start_date" type="datetime-local" defaultValue={localNow} required /></Field>
                <Field label="Effective to"><input name="effective_end_date" type="datetime-local" /></Field>
                <label className="toggle-field"><input name="is_primary" type="checkbox" defaultChecked /><span className="toggle" /><span><strong>Primary address</strong><small>Use as the main group address</small></span></label>
              </div>
            </FormSection>

            <FormSection number="03" title="Initial members" description="Optional — attach members who are already registered in CBHF.">
              {members.length === 0 ? <div className="empty-members"><div className="people-icon">♙</div><div><strong>No members added yet</strong><p>You can register the group now and add members later.</p></div><button type="button" className="secondary-button" onClick={() => setMembers([emptyMember()])}>+ Add member</button></div> : (
                <div className="member-list">{members.map((member, index) => <div className="member-row" key={index}>
                  <span className="member-index">{String(index + 1).padStart(2, "0")}</span>
                  <Field label="Member number" required><input value={member.member_number} onChange={(e) => updateMember(index, "member_number", e.target.value)} placeholder="MEM-000001" required /></Field>
                  <Field label="Role"><input value={member.member_role} onChange={(e) => updateMember(index, "member_role", e.target.value)} placeholder="Member" /></Field>
                  <Field label="Membership no."><input value={member.membership_number} onChange={(e) => updateMember(index, "membership_number", e.target.value)} /></Field>
                  <Field label="Join date" required><input type="date" value={member.join_date} onChange={(e) => updateMember(index, "join_date", e.target.value)} required /></Field>
                  <button type="button" className="icon-button" aria-label="Remove member" onClick={() => setMembers((current) => current.filter((_, position) => position !== index))}>×</button>
                </div>)}<button type="button" className="add-another" onClick={() => setMembers((current) => [...current, emptyMember()])}>+ Add another member</button></div>
              )}
            </FormSection>

            <div className="form-actions"><button type="reset" className="secondary-button" onClick={() => { setMembershipRevision(value => value + 1); setMembers([]); setAddress(emptyAddress()); setError(null); }}>Clear form</button><button className="primary-button" disabled={submitting || loadingTypes || loadingLocations}>{submitting ? "Registering group…" : "Register group"}<span>→</span></button></div>
          </form>
        </div>
      </main>
    </div>
  );
}

function FormSection({ number, title, description, children }: { number: string; title: string; description: string; children: React.ReactNode }) {
  return <section className="form-section"><header><span>{number}</span><div><h2>{title}</h2><p>{description}</p></div></header><div className="section-body">{children}</div></section>;
}

function Field({ label, required, wide, error, children }: { label: string; required?: boolean; wide?: boolean; error?: string; children: React.ReactNode }) {
  return <label className={`field${wide ? " wide" : ""}${error ? " has-error" : ""}`}><span>{label}{required && <em>*</em>}</span>{children}{error && <small className="field-error" role="alert">{error}</small>}</label>;
}

function LocationField({ label, level, value, options, loading, required, onChange }: {
  label: string;
  level: AddressLevel;
  value: string;
  options: string[];
  loading: boolean;
  required?: boolean;
  onChange: (level: AddressLevel, value: string) => void;
}) {
  const levelIndex = addressLevels.indexOf(level);
  const parentRequired = levelIndex > 0;
  const disabled = loading || (parentRequired && options.length === 0);
  return <Field label={label} required={required}>
    <select name={level} value={value} disabled={disabled} required={required} onChange={(event) => onChange(level, event.target.value)}>
      <option value="">{loading ? "Loading locations…" : options.length ? `Select ${label.toLowerCase()}` : "No options available"}</option>
      {options.map((option) => <option key={option} value={option}>{option}</option>)}
    </select>
  </Field>;
}
