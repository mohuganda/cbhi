import { FormEvent, useEffect, useState } from "react";
import { Button, Checkbox, InlineNotification, RadioButton, RadioButtonGroup, Select, SelectItem, TextInput } from "@carbon/react";
import { Close, Save, UserFollow } from "@carbon/icons-react";
import { getMemberRegistrationDetails, listGroups, updateMember } from "../../api/resources";
import { listLocations } from "../../api/locations";
import type { GroupRecord, MemberRecord } from "../../api/resources";
import type { Location } from "../../types/api";
import { apiErrorFields } from "../../api/client";
import { NationalitySelect, nationalityOption } from "./NationalitySelect";
import { apiFieldErrors, checkContactFields, contactBlurHandler, legacyFormatWarning, nationalIDLabel, nationalIDSexWarning, normalizeNationalID, validateNationalID, type FieldErrors } from "../../validation";

const optional = (data: FormData, key: string) => String(data.get(key) ?? "").trim() || null;
const levels = ["country", "sub_region", "district", "county", "subcounty", "parish", "village"] as const;
type Level = typeof levels[number];

export function MemberEditPanel({ member, updatedBy, onClose, onUpdated, onAddDependant, onEditEnrollment }: { member: MemberRecord; updatedBy: string; onClose: () => void; onUpdated: () => void; onAddDependant?: () => void; onEditEnrollment?: () => void }) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [deceased, setDeceased] = useState(Boolean(member.deceased));
  const [locations, setLocations] = useState<Location[]>([]);
  const [groups, setGroups] = useState<GroupRecord[]>([]);
  const [address, setAddress] = useState<Record<Level, string>>({ country: "Uganda", sub_region: "", district: "", county: "", subcounty: "", parish: "", village: "" });
  const [addressType, setAddressType] = useState("RESIDENTIAL");
  const [affiliation, setAffiliation] = useState("household");
  const [groupNumber, setGroupNumber] = useState("");
  const [loadingDetails, setLoadingDetails] = useState(true);
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const [nationality, setNationality] = useState(nationalityOption(member.nationality));
  const [nationalID, setNationalID] = useState(member.national_id_number ?? "");
  const [gender, setGender] = useState(member.gender ?? "");
  const storedNationalID = member.national_id_number ?? "";
  const nationalIDChanged = normalizeNationalID(nationalID) !== normalizeNationalID(storedNationalID);
  const clearFieldError = (name: string) => setFieldErrors((current) => ({ ...current, [name]: "" }));
  const contactInputProps = (name: "primary_phone_number" | "alternate_phone_number" | "email", kind: "phone" | "email") => {
    const warning = legacyFormatWarning(kind, member[name]);
    return { invalid: Boolean(fieldErrors[name]), invalidText: fieldErrors[name], warn: !fieldErrors[name] && Boolean(warning), warnText: warning, onChange: () => clearFieldError(name), onBlur: contactBlurHandler(name, kind, setFieldErrors, member[name] ?? "") };
  };

  useEffect(() => {
    Promise.all([listLocations(), listGroups(), getMemberRegistrationDetails(member.id)]).then(([locationItems, groupItems, details]) => {
      setLocations(locationItems); setGroups(groupItems.filter((group) => group.is_current && group.status.toLowerCase() === "active"));
      if (details.address) {
        setAddress({ country: "Uganda", sub_region: details.address.sub_region ?? "", district: details.address.district ?? "", county: details.address.county ?? "", subcounty: details.address.subcounty ?? "", parish: details.address.parish ?? "", village: details.address.village ?? "" });
        setAddressType(details.address.address_type_code || "RESIDENTIAL");
      }
      if (details.group_assignment?.group_number) { setAffiliation("group"); setGroupNumber(details.group_assignment.group_number); }
    }).catch((cause: Error) => setError(cause.message)).finally(() => setLoadingDetails(false));
  }, [member.id]);

  function optionsFor(level: Level) { const position = levels.indexOf(level); const parents = levels.slice(0, position); if (parents.some((parent) => !address[parent])) return []; return [...new Set(locations.filter((location) => parents.every((parent) => location[parent] === address[parent])).map((location) => location[level]).filter((value): value is string => Boolean(value)))].sort(); }
  function updateAddress(level: Level, value: string) { const position = levels.indexOf(level); setAddress((current) => ({ ...current, ...Object.fromEntries(levels.slice(position + 1).map((child) => [child, ""])), [level]: value })); }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    const data = new FormData(event.currentTarget);
    const value = (key: string) => String(data.get(key) ?? "").trim();
    // Only values the user changed are validated, so legacy data never blocks a save.
    const contact = checkContactFields(data, [{ name: "primary_phone_number", kind: "phone" }, { name: "alternate_phone_number", kind: "phone" }, { name: "email", kind: "email" }], { primary_phone_number: member.primary_phone_number ?? "", alternate_phone_number: member.alternate_phone_number ?? "", email: member.email ?? "" });
    const validationErrors: FieldErrors = { ...contact.errors };
    const nin = normalizeNationalID(nationalID);
    const ninError = nationalIDChanged ? validateNationalID(nin, nationality) : undefined;
    if (ninError) validationErrors.national_id_number = ninError;
    setFieldErrors(validationErrors);
    if (Object.keys(validationErrors).length > 0) return;
    setSaving(true);
    try {
      await updateMember(member.id, {
        number: member.number ?? "",
        national_id_number: nin || null,
        first_name: value("first_name"), last_name: value("last_name"),
        gender: optional(data, "gender"), nationality, date_of_birth: value("date_of_birth"),
        deceased, date_of_death: deceased ? optional(data, "date_of_death") : null,
        primary_phone_number: contact.values.primary_phone_number,
        alternate_phone_number: contact.values.alternate_phone_number,
        email: contact.values.email, occupation: optional(data, "occupation"),
        level_of_education: optional(data, "level_of_education"),
        photo_url: member.photo_url ?? null, biometric_id: member.biometric_id ?? null,
        status: value("status"), is_current: member.is_current ?? true, updated_by: updatedBy,
        address: { ...Object.fromEntries(levels.map((level) => [level, address[level] || null])), address_type_code: addressType },
        group_assignment: { group_number: affiliation === "group" ? groupNumber : "" },
      });
      onUpdated();
    } catch (cause) { setFieldErrors((current) => ({ ...current, ...apiFieldErrors(apiErrorFields(cause)) })); setError(cause instanceof Error ? cause.message : "Member update failed."); }
    finally { setSaving(false); }
  }

  return <div className="group-create-panel member-create-panel member-edit-panel"><header><div><p className="eyebrow">Member management</p><h2>Edit member</h2></div><Button kind="ghost" hasIconOnly iconDescription="Close form" renderIcon={Close} onClick={onClose} /></header><p>Update all details captured during member registration.</p>{error && <InlineNotification kind="error" lowContrast title="Could not update member" subtitle={error} onClose={() => setError("")} />}<nav className="member-edit-nav" aria-label="Edit member sections"><a href="#edit-personal-information">Personal</a><a href="#edit-contact-information">Contact</a><a href="#edit-location-details">Location</a><a href="#edit-account-details">Account</a></nav><form onSubmit={submit}>
    <section id="edit-personal-information"><h3>Personal information</h3>
    <TextInput id="edit-member-nin" name="national_id_number" labelText={nationalIDLabel(nationality)} maxLength={20} value={nationalID} invalid={Boolean(fieldErrors.national_id_number)} invalidText={fieldErrors.national_id_number} warn={!fieldErrors.national_id_number && Boolean((!nationalIDChanged && legacyFormatWarning("nin", storedNationalID, nationality)) || nationalIDSexWarning(nationalID, gender))} warnText={(!nationalIDChanged && legacyFormatWarning("nin", storedNationalID, nationality)) || nationalIDSexWarning(nationalID, gender)} onChange={(event) => { setNationalID(event.target.value.toUpperCase()); clearFieldError("national_id_number"); }} onBlur={() => { const message = nationalIDChanged ? validateNationalID(nationalID, nationality) : undefined; if (message) setFieldErrors((current) => ({ ...current, national_id_number: message })); }} />
    <TextInput id="edit-member-first-name" name="first_name" labelText="First name" defaultValue={member.first_name} required />
    <TextInput id="edit-member-last-name" name="last_name" labelText="Last name" defaultValue={member.last_name} required />
    <Select id="edit-member-gender" name="gender" labelText="Sex" value={gender} onChange={(event) => setGender(event.target.value)}><SelectItem value="" text="Select sex" /><SelectItem value="female" text="Female" /><SelectItem value="male" text="Male" /></Select>
    <NationalitySelect id="edit-member-nationality" value={nationality} onChange={(next) => { setNationality(next); clearFieldError("national_id_number"); }} />
    <TextInput id="edit-member-dob" name="date_of_birth" type="date" labelText="Date of birth" defaultValue={member.date_of_birth?.slice(0, 10)} required />
    <TextInput id="edit-member-occupation" name="occupation" labelText="Occupation" defaultValue={member.occupation ?? ""} />
    <Select id="edit-member-education" name="level_of_education" labelText="Level of education" defaultValue={member.level_of_education ?? ""}>
      <SelectItem value="" text="Select level of education" />
      <SelectItem value="Primary" text="Primary" />
      <SelectItem value="Secondary" text="Secondary" />
      <SelectItem value="Certificate" text="Certificate" />
      <SelectItem value="Diploma" text="Diploma" />
      <SelectItem value="Undergraduate" text="Undergraduate" />
      <SelectItem value="Postgraduate" text="Postgraduate" />
    </Select>
    </section><section id="edit-contact-information"><h3>Contact information</h3>
    <TextInput id="edit-member-phone" name="primary_phone_number" type="tel" labelText="Primary phone number" defaultValue={member.primary_phone_number ?? ""} {...contactInputProps("primary_phone_number", "phone")} />
    <TextInput id="edit-member-alt-phone" name="alternate_phone_number" type="tel" labelText="Alternate phone number" defaultValue={member.alternate_phone_number ?? ""} {...contactInputProps("alternate_phone_number", "phone")} />
    <TextInput id="edit-member-email" name="email" type="email" labelText="Email address" maxLength={254} defaultValue={member.email ?? ""} {...contactInputProps("email", "email")} />
    </section><section id="edit-location-details"><h3>Affiliation and location</h3>
    <RadioButtonGroup legendText="Member affiliation" name="edit_member_affiliation" orientation="horizontal" valueSelected={affiliation} onChange={(value) => setAffiliation(String(value))}><RadioButton id="edit-affiliation-group" labelText="Group" value="group" /><RadioButton id="edit-affiliation-household" labelText="Household" value="household" /></RadioButtonGroup>
    {affiliation === "group" && <Select id="edit-member-group" labelText="Group" value={groupNumber} onChange={(event) => setGroupNumber(event.target.value)} required><SelectItem value="" text="Select group" />{groups.map((group) => <SelectItem key={group.id} value={group.group_number} text={`${group.group_name} (${group.group_number})`} />)}</Select>}
    <Select id="edit-member-address-type" labelText="Address type" value={addressType} onChange={(event) => setAddressType(event.target.value)} required><SelectItem value="RESIDENTIAL" text="Residential" /><SelectItem value="WORK" text="Work" /><SelectItem value="POSTAL" text="Postal" /></Select>
    {levels.slice(1).map((level, index) => { const label = level === "sub_region" ? "Sub-region" : level === "subcounty" ? "Subcounty" : level[0].toUpperCase() + level.slice(1); const options = optionsFor(level); return <Select key={level} id={`edit-member-${level}`} labelText={label} value={address[level]} disabled={loadingDetails || !address[levels[index]]} onChange={(event) => updateAddress(level, event.target.value)} required={level === "sub_region"}><SelectItem value="" text={`Select ${label.toLowerCase()}`} />{options.map((option) => <SelectItem key={option} value={option} text={option} />)}</Select>; })}
    </section><section id="edit-account-details"><h3>Account details</h3>
    <Select id="edit-member-status" name="status" labelText="Status" defaultValue={member.status}><SelectItem value="active" text="Active" /><SelectItem value="pending" text="Pending" /><SelectItem value="inactive" text="Inactive" /></Select>
    <Checkbox id="edit-member-deceased" labelText="Member is deceased" checked={deceased} onChange={(_, data) => setDeceased(data.checked)} />
    {deceased && <TextInput id="edit-member-date-of-death" name="date_of_death" type="date" labelText="Date of death" defaultValue={member.date_of_death?.slice(0, 10) ?? ""} />}
    {onEditEnrollment && <Button type="button" kind="tertiary" onClick={onEditEnrollment}>Edit package enrollment</Button>}
    </section>
    <footer className="member-edit-actions">{onAddDependant && <Button type="button" kind="tertiary" renderIcon={UserFollow} onClick={onAddDependant}>Add dependant</Button>}<Button type="submit" renderIcon={Save} disabled={saving || loadingDetails}>{saving ? "Saving…" : "Save changes"}</Button></footer>
  </form></div>;
}
