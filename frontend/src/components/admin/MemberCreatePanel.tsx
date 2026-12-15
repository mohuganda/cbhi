import { EnrollmentPaymentFields, enrollmentPayment } from "./EnrollmentPaymentFields";
import { DependantsEditor, dependantPayload, type DependantDraft } from "./DependantsEditor";
import { SearchPicker } from "../layout/ListPage";
import { FormActions, FormSection, RegistrationHeader, useGuardedClose } from "../layout/Registration";
import { FormEvent, useEffect, useState } from "react";
import { Button, Checkbox, InlineNotification, RadioButton, RadioButtonGroup, Select, SelectItem, TextInput } from "@carbon/react";
import { ArrowRight, Location as LocationIcon, Phone, Security, User } from "@carbon/icons-react";
import { listLocations } from "../../api/locations";
import { getMemberRegistrationDetails, listGroupPage, searchActiveGroups, listMemberPolicyEnrollments, listEnrollmentPolicies, listPolicyPrincipals, listRelationshipTypes, registerMember } from "../../api/resources";
import type { GroupRecord, MemberRecord, PolicyEnrollmentRecord, PolicyRecord, PrincipalPolicyMember, RelationshipTypeRecord } from "../../api/resources";
import type { Location } from "../../types/api";
import { apiErrorFields } from "../../api/client";
import { NationalitySelect } from "./NationalitySelect";
import { UGANDA, apiFieldErrors, checkContactFields, contactBlurHandler, nationalIDLabel, normalizeNationalID, validateNationalID } from "../../validation";

const levels = ["country", "sub_region", "district", "county", "subcounty", "parish", "village"] as const;
type Level = typeof levels[number];
const emptyAddress = () => ({ ...Object.fromEntries(levels.map((level) => [level, ""])), country: "Uganda" }) as Record<Level, string>;
const today = new Date().toISOString().slice(0, 10);

export function MemberCreatePanel({ createdBy, onClose, onCreated, dependentOf }: { createdBy: string; onClose: () => void; onCreated: () => void; dependentOf?: MemberRecord }) {
  const guardClose = useGuardedClose();
  const [locations, setLocations] = useState<Location[]>([]);
  const [group, setGroup] = useState<GroupRecord | null>(null);
  const [packages, setPackages] = useState<PolicyRecord[]>([]);
  const [relationshipTypes, setRelationshipTypes] = useState<RelationshipTypeRecord[]>([]);
  const [principals, setPrincipals] = useState<PrincipalPolicyMember[]>([]);
  const [loadingLocations, setLoadingLocations] = useState(true);
  const [address, setAddress] = useState(emptyAddress);
  const [addressType, setAddressType] = useState("RESIDENTIAL");
  const [loadedResidenceFor, setLoadedResidenceFor] = useState<number>();
  const [principalGroupNumber, setPrincipalGroupNumber] = useState("");
  const principalID = dependentOf?.id;
  const loadingResidence = principalID !== undefined && loadedResidenceFor !== principalID;
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [affiliation, setAffiliation] = useState(dependentOf ? "household" : "group");
  const [individualPackage, setIndividualPackage] = useState("");
  const [principal, setPrincipal] = useState(!dependentOf);
  const [selectedPrincipal, setSelectedPrincipal] = useState("");
  const [loadingPrincipals, setLoadingPrincipals] = useState(false);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [activeSection, setActiveSection] = useState("personal-information");
  const [gender, setGender] = useState("");
  const [nationality, setNationality] = useState(UGANDA);
  const [nationalID, setNationalID] = useState("");
  const [principalEnrollment, setPrincipalEnrollment] = useState<PolicyEnrollmentRecord>();
  const dependentEnrollment = principalEnrollment?.member_id === principalID ? principalEnrollment : undefined;
  const [enrollIndividually, setEnrollIndividually] = useState(false);
  const groupTerm = !dependentOf && affiliation === "group" ? group?.enrollment : undefined;
  const enrollNow = Boolean(dependentOf || groupTerm || enrollIndividually);
  const inheritedPolicyID = dependentEnrollment?.policy_id ?? groupTerm?.policy_id;
  const selectedPackage = inheritedPolicyID ? String(inheritedPolicyID) : individualPackage;
  const fundingID = dependentOf ? dependentEnrollment?.group_enrollment_id : groupTerm?.id;
  const fundedStart = dependentOf ? dependentEnrollment?.effective_date.slice(0, 10) : groupTerm?.start_date;
  const fundedEnd = dependentOf ? dependentEnrollment?.expiry_date?.slice(0, 10) : groupTerm?.end_date;
  const availablePrincipals = principals.filter((item) => item.group_enrollment_id === fundingID);
  const [dependants, setDependants] = useState<DependantDraft[]>([]);
  const [premiumCovers, setPremiumCovers] = useState<number>();
  // Dependants are only captured for a new principal; they are saved with the member in one request.
  const capturesDependants = !dependentOf && enrollNow && principal;
  // A self-funded principal's premium covers a set number of dependants; a group-funded one is not limited.
  const covered = fundingID ? undefined : premiumCovers;
  const controlPrefix = dependentOf ? `dependant-${dependentOf.id}` : "member-registration";

  useEffect(() => {
    listLocations().then(setLocations).catch((cause: Error) => setError(cause.message)).finally(() => setLoadingLocations(false));
    listEnrollmentPolicies().then((items) => setPackages(items.filter((item) => item.status.toLowerCase() === "active"))).catch((cause: Error) => setError(cause.message));
    listRelationshipTypes().then(setRelationshipTypes).catch((cause: Error) => setError(cause.message));
  }, []);
  useEffect(() => {
    if (principalID === undefined) return;
    let cancelled = false;
    listMemberPolicyEnrollments(principalID).then((items) => {
      if (cancelled) return;
      const enrollment = items.find((item) => item.is_principal && item.status.toLowerCase() === "active");
      setPrincipalEnrollment(enrollment);
      if (!enrollment) setError("The principal member has no active package enrollment.");
    }).catch((cause: Error) => { if (!cancelled) setError(cause.message); });
    return () => { cancelled = true; };
  }, [principalID]);
  useEffect(() => {
    setPrincipals([]);
    if (principalID !== undefined || principal || !selectedPackage) return;
    let cancelled = false;
    setLoadingPrincipals(true);
    listPolicyPrincipals(Number(selectedPackage))
      .then((items) => { if (!cancelled) setPrincipals(items); })
      .catch((cause: Error) => { if (!cancelled) setError(cause.message); })
      .finally(() => { if (!cancelled) setLoadingPrincipals(false); });
    return () => { cancelled = true; };
  }, [principalID, principal, selectedPackage]);
  useEffect(() => {
    if (principalID === undefined) return;
    let cancelled = false;
    setAddress(emptyAddress());
    setAddressType("RESIDENTIAL");
    getMemberRegistrationDetails(principalID).then(({ address: residence, group_assignment: principalGroup }) => {
      if (cancelled) return;
      // A dependant joins the principal member's group.
      const number = principalGroup?.group_number;
      setPrincipalGroupNumber(number ?? "");
      if (number) {
        setAffiliation("group");
        // A group outside the user's units is not found, but stays the principal's group: show it by number.
        const current: GroupRecord = { id: -1, group_number: number, facility_group_number: number, group_name: number, group_type_id: 0, status: "active", is_current: true };
        setGroup(current);
        listGroupPage({ q: number, page_size: 20 }).then((result) => { if (!cancelled) setGroup(result.items.find((item) => item.group_number === number) ?? current); }).catch((cause: Error) => setError(cause.message));
      }
      if (!residence) return;
      setAddress({
        country: residence.country || "Uganda",
        sub_region: residence.sub_region ?? "",
        district: residence.district ?? "",
        county: residence.county ?? "",
        subcounty: residence.subcounty ?? "",
        parish: residence.parish ?? "",
        village: residence.village ?? "",
      });
      if (["RESIDENTIAL", "WORK", "POSTAL"].includes(residence.address_type_code)) {
        setAddressType(residence.address_type_code);
      }
    }).catch(() => {
      if (!cancelled) setError("Could not load the principal member's residence. You can enter it manually.");
    }).finally(() => {
      if (!cancelled) setLoadedResidenceFor(principalID);
    });
    return () => { cancelled = true; };
  }, [principalID]);

  function optionsFor(level: Level) {
    const position = levels.indexOf(level);
    const parents = levels.slice(0, position);
    const options = new Set<string>();
    if (address[level]) options.add(address[level]);
    if (parents.every((parent) => address[parent])) {
      for (const location of locations) {
        const value = location[level];
        if (value && parents.every((parent) => location[parent] === address[parent])) options.add(value);
      }
    }
    return [...options].sort();
  }
  // A member who joins a group takes the group's address as their location.
  function selectGroup(item: GroupRecord | null) {
    setGroup(item);
    setSelectedPrincipal("");
    const location = item?.address;
    if (location) setAddress({ ...emptyAddress(), ...Object.fromEntries(levels.map((level) => [level, location[level] ?? ""])), country: location.country || "Uganda" } as Record<Level, string>);
  }
  function updateAddress(level: Level, value: string) { const position = levels.indexOf(level); setAddress((current) => ({ ...current, ...Object.fromEntries(levels.slice(position + 1).map((child) => [child, ""])), [level]: value })); }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (loadingResidence || (dependentOf && !dependentEnrollment)) return;
    setError("");
    const data = new FormData(event.currentTarget); const value = (key: string) => String(data.get(key) ?? "").trim();
    const contact = checkContactFields(data, [{ name: "primary_phone_number", kind: "phone" }, { name: "alternate_phone_number", kind: "phone" }, { name: "email", kind: "email" }]);
    const validationErrors: Record<string, string> = { ...contact.errors };
    const nin = normalizeNationalID(value("national_id_number"));
    const ninError = validateNationalID(nin, nationality);
    if (ninError) validationErrors.national_id_number = ninError;
    if (value("date_of_birth") > today) validationErrors.date_of_birth = "Date of birth cannot be in the future.";
    if (affiliation === "group" && !group) { setError("Select a group."); return; }
    if (enrollNow && value("expiry_date") && value("expiry_date") < value("effective_date")) validationErrors.expiry_date = "Expiry date cannot be before the effective date.";
    setFieldErrors(validationErrors);
    if (Object.keys(validationErrors).length > 0) return;
    if (capturesDependants && covered !== undefined && dependants.length > covered) { setError(`The premium covers ${covered} dependant${covered === 1 ? "" : "s"}, but ${dependants.length} are listed. Remove some or increase the number covered.`); return; }
    setSubmitting(true);
    try {
      const addressPayload = { ...Object.fromEntries(levels.map((level) => [level, address[level] || null])), address_type_code: value("address_type_code"), is_primary: true, status: "active", effective_start_date: new Date().toISOString() };
      const inheritsGroup = dependentOf && group?.group_number === principalGroupNumber;
      const groupAssignment = affiliation === "group" && !inheritsGroup ? { group_number: value("group_number"), member_role: "member", join_date: today, is_current: true, created_by: createdBy } : undefined;
      // Dependants live at the principal's address and join the principal's group.
      const household = { address: addressPayload };
      await registerMember({ national_id_number: nin || null, first_name: value("first_name").toUpperCase(), last_name: value("last_name").toUpperCase(), gender: value("gender") || null, nationality, date_of_birth: value("date_of_birth"), primary_phone_number: contact.values.primary_phone_number, alternate_phone_number: contact.values.alternate_phone_number, email: contact.values.email, occupation: value("occupation") || null, level_of_education: value("education") || null, status: "active", is_current: true, created_by: createdBy, address: addressPayload, ...(groupAssignment ? { group_assignment: groupAssignment } : {}), ...(enrollNow ? { policy_enrollment: { ...(fundingID ? { group_enrollment_id: fundingID } : principal ? { payment: enrollmentPayment(data) } : {}), policy_id: Number(selectedPackage), relationship_type: principal ? null : Number(value("relationship_type")), principal_policy_member_id: principal ? null : dependentEnrollment?.id ?? Number(value("principal_policy_member_id")), is_principal: principal, effective_date: value("effective_date"), expiry_date: value("expiry_date") || null, status: "active", created_by: createdBy } } : {}), ...(capturesDependants && dependants.length ? { dependants: dependants.map((item) => dependantPayload(item, household)) } : {}) });
      onCreated();
    } catch (cause) { const message = cause instanceof Error ? cause.message : "Member registration failed."; const serverErrors = apiFieldErrors(apiErrorFields(cause)); if (Object.keys(serverErrors).length) setFieldErrors((current) => ({ ...current, ...serverErrors })); setError(message); }
    finally { setSubmitting(false); }
  }


  const steps = [
    ["personal-information", "Personal information", "Basic details about the member"],
    ["contact-information", "Contact information", "Phone, email and address"],
    ["location-details", "Location details", "Member's place of residence"],
    ["enrollment-details", "Enrollment details", "Package and coverage"],
  ];

  return <div className="member-create-panel"><RegistrationHeader eyebrow={<> Member management </>} title={<> {dependentOf ? `Add dependant for ${dependentOf.first_name} ${dependentOf.last_name}` : "Register and enroll member"} </>} description={<> {dependentOf ? "Register and link a dependant to this principal member's package." : "Register the member, enroll them in a package with their dependants, and generate member numbers in one transaction."} </>} onClose={guardClose(onClose)} />{error && <InlineNotification kind="error" lowContrast title={dependentOf ? "Could not add dependant" : "Could not register and enroll member"} subtitle={error} onClose={() => setError("")} />}<form className="member-registration-form" onSubmit={submit}>
    <aside className="member-step-rail" aria-label="Registration sections"><ol>{steps.map(([id, title, description], index) => <li key={id} className={activeSection === id ? "active" : ""}><a href={`#${id}`} onClick={() => setActiveSection(id)}><span>{index + 1}</span><div><strong>{title}</strong><small>{description}</small></div></a></li>)}</ol><div className="member-help"><b>Need help?</b><p>If you need assistance registering a member, please contact your system administrator.</p><button type="button">View help guide <span aria-hidden="true">↗</span></button></div></aside>
    <div className="member-form-sections">
    <FormSection id="personal-information" title={<> Personal information </>} icon={<User size={19} />}><div className="member-section-grid">
    <RadioButtonGroup className="member-affiliation-options" legendText="Member affiliation" name="member_affiliation" orientation="horizontal" valueSelected={affiliation} onChange={(value) => { setAffiliation(String(value)); setSelectedPrincipal(""); }}>
      <RadioButton id={`${controlPrefix}-affiliation-group`} labelText="Group" value="group" />
      <RadioButton id={`${controlPrefix}-affiliation-household`} labelText="Individual" value="household" />
    </RadioButtonGroup>
    {affiliation === "group" && <div className="member-group-selection"><SearchPicker<GroupRecord> id="member-group" name="group_number" value={(item) => item.group_number} label="Group" placeholder={loadingResidence ? "Loading principal member's group…" : "Search active groups by name or number"} search={searchActiveGroups} itemToString={(item) => item.group_name.toUpperCase()} selected={group} onSelect={selectGroup} disabled={loadingResidence} /></div>}
    <NationalitySelect id="member-nationality" value={nationality} onChange={(next) => { setNationality(next); setFieldErrors((current) => ({ ...current, national_id_number: "" })); }} />
    <TextInput id="member-nin" name="national_id_number" labelText={nationalIDLabel(nationality)} placeholder={nationality === UGANDA ? "CM9001234567AB" : undefined} maxLength={20} value={nationalID} invalid={Boolean(fieldErrors.national_id_number)} invalidText={fieldErrors.national_id_number} onChange={(event) => { setNationalID(event.target.value.toUpperCase()); setFieldErrors((current) => ({ ...current, national_id_number: "" })); }} onBlur={() => { const message = validateNationalID(nationalID, nationality); if (message) setFieldErrors((current) => ({ ...current, national_id_number: message })); }} />
    <TextInput id="member-first-name" name="first_name" labelText="First name" required />
    <TextInput id="member-last-name" name="last_name" labelText="Last name" required />
    <RadioButtonGroup className="member-gender-options" legendText="Sex" name="gender" orientation="horizontal" valueSelected={gender} onChange={(value) => setGender(String(value))}>
      <RadioButton id={`${controlPrefix}-gender-female`} labelText="Female" value="female" />
      <RadioButton id={`${controlPrefix}-gender-male`} labelText="Male" value="male" />
    </RadioButtonGroup>
    <TextInput id="member-dob" name="date_of_birth" type="date" labelText="Date of birth" max={today} invalid={Boolean(fieldErrors.date_of_birth)} invalidText={fieldErrors.date_of_birth} onChange={() => setFieldErrors((current) => ({ ...current, date_of_birth: "" }))} required />
    <TextInput id="member-occupation" name="occupation" labelText="Occupation" />
    <Select id="member-level-of-education" name="education" labelText="Level of education" defaultValue="">
      <SelectItem value="" text="Select level of education" />
      <SelectItem value="Primary" text="Primary" />
      <SelectItem value="Secondary" text="Secondary" />
      <SelectItem value="Certificate" text="Certificate" />
      <SelectItem value="Diploma" text="Diploma" />
      <SelectItem value="Undergraduate" text="Undergraduate" />
      <SelectItem value="Postgraduate" text="Postgraduate" />
    </Select>
    </div></FormSection>
    <FormSection id="contact-information" title={<> Contact information </>} icon={<Phone size={19} />}><div className="member-section-grid">
    <TextInput id="member-phone" name="primary_phone_number" type="tel" labelText="Primary phone number" placeholder="07XX XXX XXX" invalid={Boolean(fieldErrors.primary_phone_number)} invalidText={fieldErrors.primary_phone_number} onChange={() => setFieldErrors((current) => ({ ...current, primary_phone_number: "" }))} onBlur={contactBlurHandler("primary_phone_number", "phone", setFieldErrors)} />
    <TextInput id="member-alt-phone" name="alternate_phone_number" type="tel" labelText="Alternate phone number" invalid={Boolean(fieldErrors.alternate_phone_number)} invalidText={fieldErrors.alternate_phone_number} onChange={() => setFieldErrors((current) => ({ ...current, alternate_phone_number: "" }))} onBlur={contactBlurHandler("alternate_phone_number", "phone", setFieldErrors)} />
    <TextInput id="member-email" name="email" type="email" labelText="Email address" maxLength={254} invalid={Boolean(fieldErrors.email)} invalidText={fieldErrors.email} onChange={() => setFieldErrors((current) => ({ ...current, email: "" }))} onBlur={contactBlurHandler("email", "email", setFieldErrors)} />
    <Select id="member-address-type" name="address_type_code" labelText="Address type" value={addressType} onChange={(event) => setAddressType(event.target.value)} disabled={loadingResidence} required><SelectItem value="RESIDENTIAL" text="Residential" /><SelectItem value="WORK" text="Work" /><SelectItem value="POSTAL" text="Postal" /></Select>
    </div></FormSection>
    <section className="member-form-section" id="location-details"><header><span><LocationIcon size={19} /></span><div><h3>Primary location</h3><small>{address.country}</small></div></header><div className="member-section-grid">{levels.slice(1).map((level, index) => { const options = optionsFor(level); const label = level === "sub_region" ? "Sub-region" : level === "subcounty" ? "Subcounty" : level[0].toUpperCase() + level.slice(1); const parentLevel = levels[index]; return <Select key={level} id={`member-${level}`} labelText={label} value={address[level]} disabled={loadingLocations || loadingResidence || (!address[parentLevel] && !address[level])} onChange={(event) => updateAddress(level, event.target.value)} required={level === "sub_region"}><SelectItem value="" text={loadingResidence ? "Loading principal residence…" : loadingLocations ? "Loading locations…" : `Select ${label.toLowerCase()}`} />{options.map((option) => <SelectItem key={option} value={option} text={option} />)}</Select>; })}</div></section>
    <FormSection id="enrollment-details" title="Package enrollment" icon={<Security size={19} />}><div className="member-section-grid">
      {!dependentOf && <div className="member-enrollment-options">
        {!groupTerm && <Checkbox id="register-with-enrollment" labelText="Enroll on package" checked={enrollIndividually} onChange={(_, data) => setEnrollIndividually(data.checked)} />}
        {enrollNow && <Checkbox id={`${controlPrefix}-principal`} labelText="Principal member" checked={principal} onChange={(_, data) => setPrincipal(data.checked)} />}
      </div>}
      {enrollNow && <>
      <div className="member-section-grid enrollment-payment-grid">
      <Select id="registration-package" name="policy_id" labelText="Package" value={selectedPackage} disabled={Boolean(dependentOf || fundingID)} onChange={(event) => { setIndividualPackage(event.target.value); setSelectedPrincipal(""); }} required><SelectItem value="" text={packages.length ? "Select package" : "No active packages available"} />{packages.map((item) => <SelectItem key={item.id} value={String(item.id)} text={`${item.policy_code} — ${item.name}`} />)}{inheritedPolicyID && !packages.some((item) => item.id === inheritedPolicyID) && <SelectItem value={selectedPackage} text={groupTerm?.package_name || dependentEnrollment?.policy_code || `Package ${selectedPackage}`} />}</Select>
      <TextInput id="registration-effective-date" name="effective_date" type="date" labelText="Start date" key={fundingID ?? "individual"} min={fundingID ? fundedStart : undefined} max={fundingID ? fundedEnd : undefined} defaultValue={fundingID && fundedStart && fundedStart > today ? fundedStart : today} required />
      <TextInput id="registration-expiry-date" name="expiry_date" type="date" labelText="End date" key={fundingID ?? "individual-end"} min={fundingID ? fundedStart : undefined} max={fundingID ? fundedEnd : undefined} defaultValue={fundingID ? fundedEnd : undefined} required={Boolean(fundingID)} invalid={Boolean(fieldErrors.expiry_date)} invalidText={fieldErrors.expiry_date} onChange={() => setFieldErrors((current) => ({ ...current, expiry_date: "" }))} />
      </div>
      {principal && !fundingID && <EnrollmentPaymentFields policyID={selectedPackage} onDependantsChange={setPremiumCovers} />}
      {capturesDependants && <DependantsEditor idPrefix="member-registration" drafts={dependants} onDraftsChange={setDependants} relationshipTypes={relationshipTypes} covered={covered} disabled={submitting} />}
      {!principal && <>
        {dependentOf ? <TextInput id="registration-principal-member" labelText="Principal member to link" readOnly
          value={`${dependentOf.first_name} ${dependentOf.last_name}${dependentOf.number ? ` (${dependentOf.number})` : ""}`} />
          : <Select id="registration-principal-member" name="principal_policy_member_id" labelText="Principal member to link" disabled={!selectedPackage || loadingPrincipals} value={selectedPrincipal} onChange={(event) => setSelectedPrincipal(event.target.value)} required><SelectItem value="" text={loadingPrincipals ? "Loading principal members…" : availablePrincipals.length ? "Select principal member" : "No principal member enrolled in this package"} />{availablePrincipals.map((item) => <SelectItem key={item.policy_member_id} value={String(item.policy_member_id)} text={`${item.member_name}${item.member_number ? ` (${item.member_number})` : ""}`} />)}</Select>}
        <Select id="registration-relationship" name="relationship_type" labelText="Relationship to principal" required><SelectItem value="" text="Select relationship type" />{relationshipTypes.map((item) => <SelectItem key={item.id} value={String(item.id)} text={`${item.code} — ${item.description}`} />)}</Select></>}
      </>}
    </div></FormSection></div>
    <FormActions id="review-confirm"><Button type="button" kind="secondary" onClick={guardClose(onClose)}>Cancel</Button><Button type="submit" renderIcon={ArrowRight} disabled={submitting || loadingLocations || loadingResidence || (enrollNow && !selectedPackage) || (affiliation === "group" && !group) || (dependentOf ? !dependentEnrollment : enrollNow && !principal && availablePrincipals.length === 0)}>{submitting ? "Registering…" : "Save member"}</Button></FormActions>
  </form></div>;
}
