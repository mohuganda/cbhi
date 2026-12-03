import { GroupMembershipFields, readGroupMembershipCounts } from "./GroupMembershipFields";
import { RegistrationForm } from "../layout/Registration";
import { FormActions, FormSection, RegistrationHeader } from "../layout/Registration";
import { FormEvent, useEffect, useState } from "react";
import { Button, FormGroup, InlineNotification, Select, SelectItem, TextInput } from "@carbon/react";
import { ArrowRight, Group, Location as LocationIcon, Phone } from "@carbon/icons-react";
import { listActiveGroupTypes, registerGroup } from "../../api/groups";
import { listLocations } from "../../api/locations";
import type { GroupType, Location } from "../../types/api";
import { apiErrorFields } from "../../api/client";
import { apiFieldErrors, checkContactFields, contactBlurHandler, type FieldErrors } from "../../validation";

const levels = ["country", "sub_region", "district", "county", "subcounty", "parish", "village"] as const;
type Level = typeof levels[number];
const emptyAddress = () => ({ ...Object.fromEntries(levels.map((level) => [level, ""])), country: "Uganda" }) as Record<Level, string>;

export function GroupCreatePanel({ createdBy, onClose, onCreated }: { createdBy: string; onClose: () => void; onCreated: () => void }) {
  const [groupTypes, setGroupTypes] = useState<GroupType[]>([]);
  const [loadingTypes, setLoadingTypes] = useState(true);
  const [locations, setLocations] = useState<Location[]>([]);
  const [loadingLocations, setLoadingLocations] = useState(true);
  const [address, setAddress] = useState(emptyAddress);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [activeSection, setActiveSection] = useState("group-information");
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const fieldProps = (name: string, kind: "phone" | "email", stored?: string | null) => ({ invalid: Boolean(fieldErrors[name]), invalidText: fieldErrors[name], onChange: () => setFieldErrors((current) => ({ ...current, [name]: "" })), onBlur: contactBlurHandler(name, kind, setFieldErrors, stored) });

  useEffect(() => {
    listActiveGroupTypes().then(setGroupTypes).catch((cause: Error) => setError(cause.message)).finally(() => setLoadingTypes(false));
    listLocations().then(setLocations).catch((cause: Error) => setError(cause.message)).finally(() => setLoadingLocations(false));
  }, []);

  function optionsFor(level: Level) {
    const position = levels.indexOf(level);
    const parents = levels.slice(0, position);
    if (parents.some((parent) => !address[parent])) return [];
    return [...new Set(locations.filter((location) => parents.every((parent) => location[parent] === address[parent])).map((location) => location[level]).filter((value): value is string => Boolean(value)))].sort();
  }

  function updateAddress(level: Level, value: string) {
    const position = levels.indexOf(level);
    setAddress((current) => ({ ...current, ...Object.fromEntries(levels.slice(position + 1).map((child) => [child, ""])), [level]: value }));
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    const form = event.currentTarget;
    const data = new FormData(form);
    const value = (name: string) => String(data.get(name) ?? "").trim();
    const contact = checkContactFields(data, [{ name: "phone_number", kind: "phone" }, { name: "email", kind: "email" }]);
    setFieldErrors(contact.errors);
    if (Object.keys(contact.errors).length > 0) return;
    setSubmitting(true);
    try {
      await registerGroup({
        ...readGroupMembershipCounts(data), group_number: value("group_number"), group_name: value("group_name"), group_type: value("group_type"),
        registration_date: new Date().toISOString().slice(0, 10), registration_number: value("registration_number") || null,
        phone_number: contact.values.phone_number, email: contact.values.email, status: "active",
        created_by: createdBy, is_current: true,
        address: { ...Object.fromEntries(levels.map((level) => [level, address[level] || null])), is_primary: true, status: "active", effective_start_date: new Date().toISOString() },
        members: [],
      });
      onCreated();
    } catch (cause) {
      setFieldErrors((current) => ({ ...current, ...apiFieldErrors(apiErrorFields(cause)) }));
      setError(cause instanceof Error ? cause.message : "Group registration failed.");
    } finally { setSubmitting(false); }
  }

  const steps = [["group-information", "Group information", "Registration and classification"], ["new-group-membership", "Group membership", "Total members and gender counts"], ["group-contact", "Contact information", "Phone and email details"], ["group-location", "Location details", "Group's primary location"], ["group-review", "Review and confirm", "Verify and submit"]];

  return <div className="member-create-panel group-registration-panel">
    <RegistrationHeader eyebrow={<> Group management </>} title={<> Register community group </>} description={<> Capture the group details, contact information, and primary location in one transaction. </>} onClose={onClose} />
    {error && <InlineNotification kind="error" lowContrast title="Could not register group" subtitle={error} onClose={() => setError("")} />}
    <RegistrationForm className=" group-registration-form" onSubmit={submit}>
      <aside className="member-step-rail" aria-label="Group registration sections"><ol>{steps.map(([id, title, description], index) => <li key={id} className={activeSection === id ? "active" : ""}><a href={`#${id}`} onClick={() => setActiveSection(id)}><span>{index + 1}</span><div><strong>{title}</strong><small>{description}</small></div></a></li>)}</ol><div className="member-help"><b>Need help?</b><p>Contact your system administrator if you need assistance registering a group.</p><button type="button">View help guide <span aria-hidden="true">↗</span></button></div></aside>
      <div className="member-form-sections">
        <FormSection id="group-information" title={<> Group information </>} icon={<Group size={19} />}><div className="member-section-grid">
          <TextInput size="sm" id="panel-group-number" name="group_number" labelText="Group number" placeholder="GRP-000124" required />
          <TextInput size="sm" id="panel-group-name" name="group_name" labelText="Group name" placeholder="Bukoto Traders Association" required />
          <Select size="sm" id="panel-group-type" name="group_type" labelText="Group type" disabled={loadingTypes} required><SelectItem value="" text={loadingTypes ? "Loading types…" : "Select group type"} />{groupTypes.map((type) => <SelectItem key={type.id} value={type.type_name} text={type.type_name} />)}</Select>
          <TextInput size="sm" id="panel-registration-number" name="registration_number" labelText="Registration number" />
        </div></FormSection>
        <GroupMembershipFields id="new-group-membership" />
      <FormSection id="group-contact" title={<> Contact information </>} icon={<Phone size={19} />}><div className="member-section-grid">
          <TextInput size="sm" id="panel-group-phone" name="phone_number" type="tel" labelText="Phone number" placeholder="07XX XXX XXX" {...fieldProps("phone_number", "phone")} />
          <TextInput size="sm" id="panel-group-email" name="email" type="email" labelText="Email address" maxLength={254} {...fieldProps("email", "email")} />
        </div></FormSection>
        <section className="member-form-section" id="group-location"><header><span><LocationIcon size={19} /></span><div><h3>Primary location</h3><small>Uganda</small></div></header><FormGroup className="member-section-grid" legendText="">{levels.slice(1).map((level, index) => { const options = optionsFor(level); const label = level === "sub_region" ? "Sub-region" : level === "subcounty" ? "Subcounty" : level[0].toUpperCase() + level.slice(1); return <Select size="sm" key={level} id={`panel-${level}`} labelText={label} value={address[level]} disabled={loadingLocations || !address[levels[index]]} onChange={(event) => updateAddress(level, event.target.value)} required={level === "sub_region"}><SelectItem value="" text={loadingLocations ? "Loading locations…" : `Select ${label.toLowerCase()}`} />{options.map((option) => <SelectItem key={option} value={option} text={option} />)}</Select>; })}</FormGroup></section>
      </div>
      <FormActions id="group-review"><Button type="button" kind="secondary" onClick={onClose}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={submitting || loadingTypes || loadingLocations}>{submitting ? "Registering…" : "Save and continue"}</Button></FormActions>
    </RegistrationForm>
  </div>;
}
