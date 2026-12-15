import { SearchPicker } from "../layout/ListPage";
import { FormEvent, useEffect, useState } from "react";
import { Button, Checkbox, InlineNotification, RadioButton, RadioButtonGroup, Select, SelectItem, TextInput } from "@carbon/react";
import { Location as LocationIcon, Phone, Save, Security, User } from "@carbon/icons-react";
import { FormActions, FormSection, RegistrationHeader, useGuardedClose } from "../layout/Registration";
import { useConfirm } from "../layout/AppLayout";
import { enrollPolicyMember, getMemberRegistrationDetails, listEnrollmentPolicies, groupLabel, listGroupPage, searchActiveGroups, listMemberDependants, listMemberPolicyEnrollments, listPolicyPrincipals, listRelationshipTypes, updateMember, updatePolicyMember } from "../../api/resources";
import { DependantsEditor, dependantPayload, type DependantDraft, type ExistingDependant } from "./DependantsEditor";
import { EnrollmentPaymentFields, enrollmentPayment } from "./EnrollmentPaymentFields";
import { FormattedNumberInput } from "../layout/FormattedNumberInput";
import { listLocations } from "../../api/locations";
import type { GroupRecord, MemberRecord, PolicyEnrollmentRecord, PolicyRecord, PrincipalPolicyMember, RelationshipTypeRecord } from "../../api/resources";
import type { Location } from "../../types/api";
import { apiErrorFields } from "../../api/client";
import { NationalitySelect, nationalityOption } from "./NationalitySelect";
import { UGANDA, apiFieldErrors, checkContactFields, contactBlurHandler, legacyFormatWarning, nationalIDLabel, normalizeNationalID, validateNationalID, type FieldErrors } from "../../validation";

const optional = (data: FormData, key: string) => String(data.get(key) ?? "").trim() || null;
const levels = ["country", "sub_region", "district", "county", "subcounty", "parish", "village"] as const;
type Level = typeof levels[number];
const today = new Date().toISOString().slice(0, 10);

export function MemberEditPanel({ member, updatedBy, onClose, onUpdated }: { member: MemberRecord; updatedBy: string; onClose: () => void; onUpdated: () => void }) {
  const guardClose = useGuardedClose();
  const confirm = useConfirm();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [deceased, setDeceased] = useState(Boolean(member.deceased));
  const [locations, setLocations] = useState<Location[]>([]);
  const [group, setGroup] = useState<GroupRecord | null>(null);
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
  const [activeSection, setActiveSection] = useState("edit-personal-information");
  const [enrollment, setEnrollment] = useState<PolicyEnrollmentRecord | null>(null);
  const [packages, setPackages] = useState<PolicyRecord[]>([]);
  const [relationshipTypes, setRelationshipTypes] = useState<RelationshipTypeRecord[]>([]);
  const [principals, setPrincipals] = useState<PrincipalPolicyMember[]>([]);
  const [loadingPrincipals, setLoadingPrincipals] = useState(false);
  const [enrollNow, setEnrollNow] = useState(false);
  // The member's package is outside the packages this user may manage, so it is shown read-only and left unchanged on save.
  const [enrollmentLocked, setEnrollmentLocked] = useState(false);
  const [principal, setPrincipal] = useState(true);
  const [selectedPackage, setSelectedPackage] = useState("");
  const [selectedPrincipal, setSelectedPrincipal] = useState("");
  const [relationship, setRelationship] = useState("");
  const [enrollmentStatus, setEnrollmentStatus] = useState("active");
  const [effectiveDate, setEffectiveDate] = useState(today);
  const [expiryDate, setExpiryDate] = useState("");
  const [enrollmentError, setEnrollmentError] = useState("");
  const selectablePrincipals = principals.filter((item) => item.member_id !== member.id);
  const [existingDependants, setExistingDependants] = useState<ExistingDependant[]>([]);
  const [loadingDependants, setLoadingDependants] = useState(false);
  const [dependantsError, setDependantsError] = useState("");
  const [newDependants, setNewDependants] = useState<DependantDraft[]>([]);
  const [removedDependants, setRemovedDependants] = useState<number[]>([]);
  const [newEnrollmentCovered, setNewEnrollmentCovered] = useState<number>();
  // Dependants can be changed only for a principal whose package this user manages.
  const capturesDependants = enrollNow && !enrollmentLocked && principal;
  // The number of dependants an existing principal enrollment covers; editable here.
  const [coveredInput, setCoveredInput] = useState("");
  const coveredNumber = Number(coveredInput);
  const coveredValid = coveredInput !== "" && Number.isInteger(coveredNumber) && coveredNumber >= 0;
  const coveredChanged = Boolean(enrollment?.is_principal) && coveredValid && coveredNumber !== (enrollment?.dependants_covered ?? 0);
  const coveredPlaces = enrollment ? (coveredValid ? coveredNumber : undefined) : newEnrollmentCovered;
  const dependantChanges = newDependants.length + removedDependants.length;

  useEffect(() => {
    Promise.all([listLocations(), getMemberRegistrationDetails(member.id)]).then(([locationItems, details]) => {
      setLocations(locationItems);
      if (details.address) {
        setAddress({ country: "Uganda", sub_region: details.address.sub_region ?? "", district: details.address.district ?? "", county: details.address.county ?? "", subcounty: details.address.subcounty ?? "", parish: details.address.parish ?? "", village: details.address.village ?? "" });
        setAddressType(details.address.address_type_code || "RESIDENTIAL");
      }
      const number = details.group_assignment?.group_number;
      if (number) {
        setAffiliation("group"); setGroupNumber(number);
        listGroupPage({ q: number, page_size: 20 }).then((result) => setGroup(result.items.find((item) => item.group_number === number) ?? null)).catch((cause: Error) => setError(cause.message));
      }
    }).catch((cause: Error) => setError(cause.message)).finally(() => setLoadingDetails(false));
    Promise.all([listMemberPolicyEnrollments(member.id), listEnrollmentPolicies(), listRelationshipTypes()]).then(([enrollments, policyItems, typeItems]) => {
      setPackages(policyItems); setRelationshipTypes(typeItems);
      // Prefill from the member's current package: the active enrollment, otherwise the most recent one.
      const current = enrollments.find((item) => item.status.toLowerCase() === "active") ?? enrollments[0];
      if (!current) return;
      setEnrollment(current); setEnrollNow(true); setPrincipal(current.is_principal); setCoveredInput(String(current.dependants_covered ?? 0));
      setSelectedPackage(String(current.policy_id)); setSelectedPrincipal(current.principal_policy_member_id ? String(current.principal_policy_member_id) : "");
      setRelationship(current.relationship_type ? String(current.relationship_type) : ""); setEnrollmentStatus(current.status.toLowerCase());
      setEffectiveDate(current.effective_date.slice(0, 10)); setExpiryDate(current.expiry_date?.slice(0, 10) ?? "");
      if (!policyItems.some((item) => item.id === current.policy_id)) { setEnrollmentLocked(true); return; }
      loadPrincipals(current.policy_id);
      if (current.is_principal) {
        setLoadingDependants(true);
        listMemberDependants(member.id)
          .then((items) => setExistingDependants(items.filter((item) => item.policy_member_id).map((item) => ({ policyMemberID: item.policy_member_id!, name: `${item.first_name} ${item.last_name}`, number: item.number, relationship: item.relationship_to_principal, gender: item.gender }))))
          .catch((cause: Error) => setDependantsError(cause.message)).finally(() => setLoadingDependants(false));
      }
    }).catch((cause: Error) => setEnrollmentError(cause.message));
  }, [member.id]);

  function loadPrincipals(policyID: number) {
    setPrincipals([]);
    if (policyID <= 0) return;
    setLoadingPrincipals(true);
    listPolicyPrincipals(policyID).then(setPrincipals).catch((cause: Error) => setEnrollmentError(cause.message)).finally(() => setLoadingPrincipals(false));
  }
  function choosePackage(id: string) { setSelectedPackage(id); setSelectedPrincipal(""); loadPrincipals(Number(id)); }

  function optionsFor(level: Level) { const position = levels.indexOf(level); const parents = levels.slice(0, position); if (parents.some((parent) => !address[parent])) return []; return [...new Set(locations.filter((location) => parents.every((parent) => location[parent] === address[parent])).map((location) => location[level]).filter((value): value is string => Boolean(value)))].sort(); }
  function updateAddress(level: Level, value: string) { const position = levels.indexOf(level); setAddress((current) => ({ ...current, ...Object.fromEntries(levels.slice(position + 1).map((child) => [child, ""])), [level]: value })); }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError(""); setEnrollmentError("");
    const data = new FormData(event.currentTarget);
    const value = (key: string) => String(data.get(key) ?? "").trim();
    // Only values the user changed are validated, so legacy data never blocks a save.
    const contact = checkContactFields(data, [{ name: "primary_phone_number", kind: "phone" }, { name: "alternate_phone_number", kind: "phone" }, { name: "email", kind: "email" }], { primary_phone_number: member.primary_phone_number ?? "", alternate_phone_number: member.alternate_phone_number ?? "", email: member.email ?? "" });
    const validationErrors: FieldErrors = { ...contact.errors };
    const nin = normalizeNationalID(nationalID);
    const ninError = nationalIDChanged ? validateNationalID(nin, nationality) : undefined;
    if (ninError) validationErrors.national_id_number = ninError;
    if (value("date_of_birth") > today) validationErrors.date_of_birth = "Date of birth cannot be in the future.";
    if (deceased && value("date_of_death") && value("date_of_death") > today) validationErrors.date_of_death = "Date of death cannot be in the future.";
    if (deceased && value("date_of_death") && value("date_of_birth") && value("date_of_death") < value("date_of_birth")) validationErrors.date_of_death = "Date of death cannot be before the date of birth.";
    if (affiliation === "group" && !groupNumber) { setError("Select a group."); return; }
    if (enrollNow && !enrollmentLocked && expiryDate && expiryDate < effectiveDate) validationErrors.expiry_date = "End date cannot be before the start date.";
    if (enrollment?.is_principal && !enrollmentLocked && !coveredValid) validationErrors.dependants_covered = "Enter a whole number of dependants, 0 or more.";
    setFieldErrors(validationErrors);
    if (Object.keys(validationErrors).length > 0) return;
    const dependantsUsed = existingDependants.filter((item) => !removedDependants.includes(item.policyMemberID)).length + newDependants.length;
    if (capturesDependants && coveredPlaces !== undefined && dependantsUsed > coveredPlaces) { showEnrollmentError(`The premium covers ${coveredPlaces} dependant${coveredPlaces === 1 ? "" : "s"}, but ${dependantsUsed} are listed. Remove some dependants.`); return; }
    // Recording a death is sensitive and hard to undo, so it is confirmed first.
    if (deceased && !member.deceased && !(await confirm({ title: `Record ${member.first_name} ${member.last_name} as deceased?`, body: "Check the member and the date of death before saving. This is hard to undo.", confirmLabel: "Record as deceased", danger: true }))) return;
    setSaving(true);
    try {
      const addressPayload = { ...Object.fromEntries(levels.map((level) => [level, address[level] || null])), address_type_code: addressType };
      const policyEnrollment = enrollNow && !enrollmentLocked ? {
        id: enrollment?.id ?? 0, policy_id: Number(selectedPackage), relationship_type: principal ? null : Number(relationship), principal_policy_member_id: principal ? null : Number(selectedPrincipal),
        is_principal: principal, effective_date: effectiveDate, expiry_date: expiryDate || null, status: enrollmentStatus,
        ...(!enrollment && principal ? { payment: enrollmentPayment(data) } : {}),
        ...(coveredChanged && principal ? { dependants_covered: coveredNumber } : {}),
      } : undefined;
      // New dependants live at the member's address and join the member's group.
      const household = { address: { ...addressPayload, is_primary: true, status: "active", effective_start_date: new Date().toISOString() } };
      // One request: the member, their enrollment and dependant changes are saved together or not at all.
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
        address: addressPayload,
        ...(member.group_membership?.inherited && groupNumber === member.group_membership.group_number
          ? {} : { group_assignment: { group_number: affiliation === "group" ? groupNumber : "" } }),
        ...(policyEnrollment ? { policy_enrollment: policyEnrollment } : {}),
        ...(capturesDependants && dependantChanges ? { dependants: { add: newDependants.map((item) => dependantPayload(item, household)), remove: removedDependants } } : {}),
      });
      onUpdated();
    } catch (cause) { setFieldErrors((current) => ({ ...current, ...apiFieldErrors(apiErrorFields(cause)) })); setError(`${cause instanceof Error ? cause.message : "Member update failed."} No changes were saved.`); }
    finally { setSaving(false); }
  }

  function showEnrollmentError(message: string) {
    setEnrollmentError(message);
    setActiveSection("edit-enrollment-details");
    document.getElementById("edit-enrollment-details")?.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  // Nothing is saved before "Save changes", so closing only needs to confirm losing dependant changes.
  // Removing a dependant is a click, not typing, so the modal's unsaved-changes
  // check does not see it; ask here when dependants were changed.
  function close() {
    if (!dependantChanges && !coveredChanged) { guardClose(onClose)(); return; }
    void confirm({ title: "Discard your changes?", body: "This includes the dependants you added or removed. Nothing has been saved.", confirmLabel: "Discard changes", danger: true }).then((discard) => { if (discard) onClose(); });
  }

  const ninWarning = (!nationalIDChanged && legacyFormatWarning("nin", storedNationalID, nationality));
  const steps = [
    ["edit-personal-information", "Personal information", "Basic details about the member"],
    ["edit-contact-information", "Contact information", "Phone, email and address"],
    ["edit-location-details", "Location details", "Member's place of residence"],
    ["edit-enrollment-details", "Enrollment details", "Package and coverage"],
    ["edit-account-details", "Account details", "Status of the member"],
  ];

  return <div className="member-create-panel"><RegistrationHeader eyebrow={<> Member management </>} title={<> Edit member </>} description={<> Update all details captured during member registration. </>} onClose={close} busy={saving} />{error && <InlineNotification kind="error" lowContrast title="Could not update member" subtitle={error} onClose={() => setError("")} />}<form className="member-registration-form" onSubmit={submit}>
    <aside className="member-step-rail" aria-label="Edit member sections"><ol>{steps.map(([id, title, description], index) => <li key={id} className={activeSection === id ? "active" : ""}><a href={`#${id}`} onClick={() => setActiveSection(id)}><span>{index + 1}</span><div><strong>{title}</strong><small>{description}</small></div></a></li>)}</ol><div className="member-help"><b>Need help?</b><p>If you need assistance updating a member, please contact your system administrator.</p><button type="button">View help guide <span aria-hidden="true">↗</span></button></div></aside>
    <div className="member-form-sections">
    <FormSection id="edit-personal-information" title={<> Personal information </>} icon={<User size={19} />}><div className="member-section-grid">
    <RadioButtonGroup className="member-affiliation-options" legendText="Member affiliation" name="edit_member_affiliation" orientation="horizontal" valueSelected={affiliation} onChange={(value) => setAffiliation(String(value))}>
      <RadioButton id="edit-affiliation-group" labelText="Group" value="group" />
      <RadioButton id="edit-affiliation-household" labelText="Individual" value="household" />
    </RadioButtonGroup>
    {affiliation === "group" && <div className="member-group-selection"><SearchPicker<GroupRecord> id="edit-member-group" label="Group" placeholder="Search active groups by name or number" search={searchActiveGroups} itemToString={groupLabel} selected={group} onSelect={(item) => { setGroup(item); setGroupNumber(item?.group_number ?? ""); }} disabled={loadingDetails} /></div>}
    <NationalitySelect id="edit-member-nationality" value={nationality} onChange={(next) => { setNationality(next); clearFieldError("national_id_number"); }} />
    <TextInput id="edit-member-nin" name="national_id_number" labelText={nationalIDLabel(nationality)} placeholder={nationality === UGANDA ? "CM9001234567AB" : undefined} maxLength={20} value={nationalID} invalid={Boolean(fieldErrors.national_id_number)} invalidText={fieldErrors.national_id_number} warn={!fieldErrors.national_id_number && Boolean(ninWarning)} warnText={ninWarning} onChange={(event) => { setNationalID(event.target.value.toUpperCase()); clearFieldError("national_id_number"); }} onBlur={() => { const message = nationalIDChanged ? validateNationalID(nationalID, nationality) : undefined; if (message) setFieldErrors((current) => ({ ...current, national_id_number: message })); }} />
    <TextInput id="edit-member-first-name" name="first_name" labelText="First name" defaultValue={member.first_name} required />
    <TextInput id="edit-member-last-name" name="last_name" labelText="Last name" defaultValue={member.last_name} required />
    <RadioButtonGroup className="member-gender-options" legendText="Sex" name="gender" orientation="horizontal" valueSelected={gender} onChange={(value) => setGender(String(value))}>
      <RadioButton id="edit-gender-female" labelText="Female" value="female" />
      <RadioButton id="edit-gender-male" labelText="Male" value="male" />
    </RadioButtonGroup>
    <TextInput id="edit-member-dob" name="date_of_birth" type="date" labelText="Date of birth" max={today} defaultValue={member.date_of_birth?.slice(0, 10)} invalid={Boolean(fieldErrors.date_of_birth)} invalidText={fieldErrors.date_of_birth} onChange={() => clearFieldError("date_of_birth")} required />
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
    </div></FormSection>
    <FormSection id="edit-contact-information" title={<> Contact information </>} icon={<Phone size={19} />}><div className="member-section-grid">
    <TextInput id="edit-member-phone" name="primary_phone_number" type="tel" labelText="Primary phone number" placeholder="07XX XXX XXX" defaultValue={member.primary_phone_number ?? ""} {...contactInputProps("primary_phone_number", "phone")} />
    <TextInput id="edit-member-alt-phone" name="alternate_phone_number" type="tel" labelText="Alternate phone number" defaultValue={member.alternate_phone_number ?? ""} {...contactInputProps("alternate_phone_number", "phone")} />
    <TextInput id="edit-member-email" name="email" type="email" labelText="Email address" maxLength={254} defaultValue={member.email ?? ""} {...contactInputProps("email", "email")} />
    <Select id="edit-member-address-type" labelText="Address type" value={addressType} onChange={(event) => setAddressType(event.target.value)} required><SelectItem value="RESIDENTIAL" text="Residential" /><SelectItem value="WORK" text="Work" /><SelectItem value="POSTAL" text="Postal" /></Select>
    </div></FormSection>
    <section className="member-form-section" id="edit-location-details"><header><span><LocationIcon size={19} /></span><div><h3>Primary location</h3><small>Uganda</small></div></header><div className="member-section-grid">{levels.slice(1).map((level, index) => { const label = level === "sub_region" ? "Sub-region" : level === "subcounty" ? "Subcounty" : level[0].toUpperCase() + level.slice(1); const options = optionsFor(level); return <Select key={level} id={`edit-member-${level}`} labelText={label} value={address[level]} disabled={loadingDetails || !address[levels[index]]} onChange={(event) => updateAddress(level, event.target.value)} required={level === "sub_region"}><SelectItem value="" text={loadingDetails ? "Loading locations…" : `Select ${label.toLowerCase()}`} />{options.map((option) => <SelectItem key={option} value={option} text={option} />)}</Select>; })}</div></section>
    <FormSection id="edit-enrollment-details" title="Package enrollment" icon={<Security size={19} />}><div className="member-section-grid">
      {enrollmentError && <InlineNotification className="member-section-notification" kind="error" lowContrast title="Could not save package enrollment" subtitle={enrollmentError} onClose={() => setEnrollmentError("")} />}
      <div className="member-enrollment-options">
        {!enrollment && <Checkbox id="edit-member-enroll" labelText="Enroll on package" checked={enrollNow} onChange={(_, data) => setEnrollNow(data.checked)} />}
        {enrollNow && !enrollmentLocked && <Checkbox id="edit-member-principal" labelText="Principal member" checked={principal} onChange={(_, data) => setPrincipal(data.checked)} />}
      </div>
      {enrollmentLocked && enrollment && <>
      <InlineNotification className="member-section-notification" kind="info" lowContrast hideCloseButton title="Enrollment can't be changed here" subtitle={`${enrollment.policy_code} (${enrollment.scheme_name}) isn't one of the packages your account manages. Saving updates the member details only.`} />
      <TextInput id="edit-enrollment-package-locked" labelText="Package" value={`${enrollment.policy_code} — ${enrollment.scheme_name}`} readOnly />
      <TextInput id="edit-enrollment-role-locked" labelText="Membership" value={enrollment.is_principal ? "Principal member" : "Dependant"} readOnly />
      <TextInput id="edit-enrollment-start-locked" labelText="Start date" value={effectiveDate} readOnly />
      <TextInput id="edit-enrollment-end-locked" labelText="End date" value={expiryDate || "No end date"} readOnly />
      </>}
      {enrollNow && !enrollmentLocked && <>
      <div className="member-section-grid enrollment-payment-grid">
      <Select id="edit-enrollment-package" name="policy_id" labelText="Package" value={selectedPackage} onChange={(event) => choosePackage(event.target.value)} required><SelectItem value="" text={packages.length ? "Select package" : "No active packages available"} />{packages.map((item) => <SelectItem key={item.id} value={String(item.id)} text={`${item.policy_code} — ${item.name}`} />)}</Select>
      <TextInput id="edit-enrollment-effective-date" name="effective_date" type="date" labelText="Start date" value={effectiveDate} readOnly={Boolean(enrollment && !enrollment.group_enrollment_id)} onChange={(event) => { setEffectiveDate(event.target.value); clearFieldError("expiry_date"); }} required />
      <TextInput id="edit-enrollment-expiry-date" name="expiry_date" type="date" labelText="End date" value={expiryDate} invalid={Boolean(fieldErrors.expiry_date)} invalidText={fieldErrors.expiry_date} onChange={(event) => { setExpiryDate(event.target.value); clearFieldError("expiry_date"); }} />
      </div>
      {!enrollment && principal && <EnrollmentPaymentFields policyID={selectedPackage} payer={`${member.first_name} ${member.last_name}`} onDependantsChange={setNewEnrollmentCovered} />}
      {!principal && <><Select id="edit-enrollment-principal-member" name="principal_policy_member_id" labelText="Principal member to link" disabled={!selectedPackage || loadingPrincipals} value={selectedPrincipal} onChange={(event) => setSelectedPrincipal(event.target.value)} required><SelectItem value="" text={loadingPrincipals ? "Loading principal members…" : selectablePrincipals.length ? "Select principal member" : "No principal member enrolled in this package"} />{selectablePrincipals.map((item) => <SelectItem key={item.policy_member_id} value={String(item.policy_member_id)} text={`${item.member_name}${item.member_number ? ` (${item.member_number})` : ""}`} />)}</Select><Select id="edit-enrollment-relationship" name="relationship_type" labelText="Relationship to principal" value={relationship} onChange={(event) => setRelationship(event.target.value)} required><SelectItem value="" text="Select relationship type" />{relationshipTypes.map((item) => <SelectItem key={item.id} value={String(item.id)} text={`${item.code} — ${item.description}`} />)}</Select></>}
      {enrollment && <Select id="edit-enrollment-status" labelText="Enrollment status" value={enrollmentStatus} onChange={(event) => setEnrollmentStatus(event.target.value)} required><SelectItem value="active" text="Active" /><SelectItem value="inactive" text="Inactive" /><SelectItem value="suspended" text="Suspended" /></Select>}
      {enrollment?.is_principal && <FormattedNumberInput size="sm" id="edit-enrollment-dependants" labelText="Number of dependants to cover" decimals={0} maxDigits={10} maxValue={2147483647} value={coveredInput} onValueChange={(next) => { setCoveredInput(next); clearFieldError("dependants_covered"); }} invalid={Boolean(fieldErrors.dependants_covered)} invalidText={fieldErrors.dependants_covered} helperText="Must cover every dependant listed below." required />}
      {capturesDependants && <DependantsEditor idPrefix="edit-member" existing={enrollment?.is_principal ? existingDependants : []} removed={removedDependants} onRemovedChange={setRemovedDependants} drafts={newDependants} onDraftsChange={setNewDependants} relationshipTypes={relationshipTypes} covered={coveredPlaces} loading={loadingDependants} error={dependantsError} disabled={saving} />}
      </>}
    </div></FormSection>
    <FormSection id="edit-account-details" title={<> Account details </>} icon={<Security size={19} />}><div className="member-section-grid">
    <Select id="edit-member-status" name="status" labelText="Status" defaultValue={member.status}><SelectItem value="active" text="Active" /><SelectItem value="pending" text="Pending" /><SelectItem value="inactive" text="Inactive" /></Select>
    <Checkbox id="edit-member-deceased" labelText="Member is deceased" checked={deceased} onChange={(_, data) => setDeceased(data.checked)} />
    {deceased && <TextInput id="edit-member-date-of-death" name="date_of_death" type="date" labelText="Date of death" max={today} defaultValue={member.date_of_death?.slice(0, 10) ?? ""} invalid={Boolean(fieldErrors.date_of_death)} invalidText={fieldErrors.date_of_death} onChange={() => clearFieldError("date_of_death")} />}
    </div></FormSection></div>
    <FormActions id="edit-review-confirm"><Button type="button" kind="secondary" onClick={close}>Cancel</Button><Button type="submit" renderIcon={Save} disabled={saving || loadingDetails || (enrollNow && !enrollmentLocked && (!selectedPackage || (!principal && (loadingPrincipals || selectablePrincipals.length === 0))))}>{saving ? "Saving…" : "Save changes"}</Button></FormActions>
  </form></div>;
}
