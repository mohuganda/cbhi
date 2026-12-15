import { FormattedNumberInput } from "../components/layout/FormattedNumberInput";
import { formatNumber } from "../utils/numberFormat";
import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Currency, Locked, Renew, Search as SearchIcon, User } from "@carbon/icons-react";
import { FormSection } from "../components/layout/Registration";
import { MemberActions } from "../components/admin/MemberActions";
import { useConfirm, useToast, useUnsavedChanges } from "../components/layout/AppLayout";
import { Button, ComposedModal, Form, InlineNotification, ModalBody, ModalFooter, ModalHeader, Select, SelectItem, TextArea, TextInput } from "@carbon/react";
import { downloadInsuranceCard, listEncounterServices, type EncounterServiceOption, downloadEncounterInvoice, getCurrentMemberEncounter, getMemberEligibility, listMemberDependants, listMemberEncounters, listMemberPolicyEnrollments, findMemberByNumber, listServiceUtilization, recordServiceUtilization, startEncounter, updateEncounterStatus, type EncounterDetails, type MemberEligibility, type MemberRecord, type ServiceUtilization } from "../api/resources";

const encounterTypes = [["OUTPATIENT", "OPD (Outpatient)"], ["INPATIENT", "IPD (Inpatient)"]] as const;
const copaymentMethods = {
  CASH: "Cash",
  MOBILE_MONEY: "Mobile money",
  BANK_TRANSFER: "Bank transfer",
  CARD: "Card",
  CHEQUE: "Cheque",
};

function EncounterCopayment({ encounter }: { encounter: EncounterDetails }) {
  if (encounter.copayment_amount == null || !encounter.copayment_method) return null;
  return <p>Encounter copayment received · UGX {encounter.copayment_amount.toLocaleString("en-UG")} · {copaymentMethods[encounter.copayment_method]}{encounter.copayment_receipt_number && <> · Receipt {encounter.copayment_receipt_number}</>}</p>;
}

type Tab = "Overview" | "Coverage & eligibility" | "Utilization" | "Dependants";

// Insurance card download is hidden for now; set to true to show it again.
const SHOW_INSURANCE_CARD = false;

function yearsOld(dateOfBirth: string) {
  const birth = new Date(dateOfBirth);
  const today = new Date();
  let age = today.getFullYear() - birth.getFullYear();
  if (today.getMonth() < birth.getMonth() || (today.getMonth() === birth.getMonth() && today.getDate() < birth.getDate())) age--;
  return age;
}

export function MemberDashboardPage({ memberNumber, createdBy, embedded = false }: { memberNumber: string; createdBy: string; embedded?: boolean }) {
  const [cardPolicyID, setCardPolicyID] = useState("");
  const [generatingCard, setGeneratingCard] = useState(false);
  const [pricedServices, setPricedServices] = useState<EncounterServiceOption[]>([]);
  const [priceLoading, setPriceLoading] = useState(false);
  const [chosenService, setChosenService] = useState("");
  const [member, setMember] = useState<MemberRecord | null>(null);
  const [eligibility, setEligibility] = useState<MemberEligibility | null>(null);
  const [dependants, setDependants] = useState<MemberRecord[]>([]);
  const [hasEnrollment, setHasEnrollment] = useState<boolean | null>(null);
  const [tab, setTab] = useState<Tab>("Coverage & eligibility");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const toast = useToast();
  const confirm = useConfirm();
  // Closing either encounter form after typing asks before discarding it.
  const startForm = useUnsavedChanges();
  const serviceForm = useUnsavedChanges();
  const [serviceQuery, setServiceQuery] = useState("");
  const [encounterPolicyID, setEncounterPolicyID] = useState("");
  const [encounterType, setEncounterType] = useState("OUTPATIENT");
  const [startingEncounter, setStartingEncounter] = useState(false);
  const [savingEncounter, setSavingEncounter] = useState(false);
  const [encounterError, setEncounterError] = useState("");
  // A member can have several encounters a day; only one can be in progress at a time.
  const [encounterActive, setEncounterActive] = useState(false);
  const [encounter, setEncounter] = useState<EncounterDetails | null>(null);
  const [encounterHistory, setEncounterHistory] = useState<Array<{ encounter: EncounterDetails; services: ServiceUtilization[] }>>([]);
  const [utilizations, setUtilizations] = useState<ServiceUtilization[]>([]);
  const [addingService, setAddingService] = useState(false);
  useEffect(() => { if (startingEncounter) startForm.reset(); }, [startingEncounter]);
  useEffect(() => { if (addingService) serviceForm.reset(); }, [addingService]);
  const [savingService, setSavingService] = useState(false);
  const [utilizationError, setUtilizationError] = useState("");

  function load() {
    setLoading(true); setError("");
    Promise.all([findMemberByNumber(memberNumber), getMemberEligibility(memberNumber)])
      .then(async ([record, cover]) => {
        if (!record) throw new Error("Member record was not found.");
        setMember(record); setEligibility(cover); setEncounterActive(cover.encounter_active);
        void loadEncounter();
        const [dependantsResult, enrollmentsResult] = await Promise.allSettled([listMemberDependants(record.id), listMemberPolicyEnrollments(record.id)]);
        if (dependantsResult.status === "fulfilled") setDependants(dependantsResult.value);
        if (enrollmentsResult.status === "fulfilled") setHasEnrollment(enrollmentsResult.value.length > 0);
      })
      .catch((cause: Error) => setError(cause.message))
      .finally(() => setLoading(false));
  }

  useEffect(() => { setHasEnrollment(null); load(); }, [memberNumber]);
  const policies = eligibility?.policies ?? [];
  const activeTab: Tab = tab === "Dependants" && !member?.is_principal ? "Coverage & eligibility" : tab;
  const services = useMemo(() => policies.flatMap((policy) => policy.services.map((service) => ({ ...service, policyName: policy.name, policyID: policy.id }))), [policies]);
  const visibleServices = useMemo(() => {
    const query = serviceQuery.trim().toLowerCase();
    if (!query) return services;
    return services.filter((service) => `${service.service_name} ${service.service_code} ${service.service_type} ${service.description ?? ""} ${service.policyName}`.toLowerCase().includes(query));
  }, [services, serviceQuery]);
  const name = member ? `${member.first_name} ${member.last_name}` : eligibility?.member_name ?? memberNumber;
  const initials = name.split(/\s+/).map((part) => part[0]).join("").slice(0, 2).toUpperCase();
  const activePolicy = policies[0];
  const encounterPolicy = policies.find((policy) => String(policy.id) === encounterPolicyID) ?? activePolicy;
  const serviceType = encounterType === "INPATIENT" ? "IPD" : "OPD";
  const groupCopayment = encounterPolicy?.group_copayments?.find((item) => item.service_type === serviceType)?.copayment_amount;

  const paymentRequired = (groupCopayment ?? 0) > 0;

  function openStartEncounter() {
    const initial = policies.find((policy) => policy.group_copayments?.length) ?? activePolicy;
    setEncounterPolicyID(String(initial.id));
    setEncounterType("OUTPATIENT");
    setEncounterError("");
    setStartingEncounter(true);
  }

  async function loadEncounter() {
    const [currentResult, historyResult] = await Promise.allSettled([
      getCurrentMemberEncounter(memberNumber),
      listMemberEncounters(memberNumber),
    ]);
    if (historyResult.status === "fulfilled") {
      const serviceResults = await Promise.allSettled(historyResult.value.map((item) => listServiceUtilization(item.id)));
      setEncounterHistory(historyResult.value.map((item, index) => ({
        encounter: item,
        services: serviceResults[index].status === "fulfilled" ? serviceResults[index].value : [],
      })));
    } else setEncounterHistory([]);
    if (currentResult.status === "rejected") {
      setEncounter(null); setUtilizations([]); return;
    }
    setEncounter(currentResult.value);
    try { setUtilizations(await listServiceUtilization(currentResult.value.id)); }
    catch { setUtilizations([]); }
  }

  async function submitEncounter(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setSavingEncounter(true); setEncounterError("");
    try {
      const method = String(data.get("copayment_method") || "");
      const receipt = String(data.get("copayment_receipt_number") || "").trim();
      if (paymentRequired && (!method || !receipt)) {
        throw new Error("Collect the group copayment and enter the payment method and receipt number before starting the encounter.");
      }
      const enteredAmount = String(data.get("copayment_amount") || "");
      let copaymentAmount = enteredAmount ? Number(enteredAmount) : undefined;
      if (groupCopayment !== undefined) {
        copaymentAmount = paymentRequired ? groupCopayment : undefined;
      }
      const encounter = await startEncounter({
        member_number: memberNumber,
        policy_id: Number(data.get("policy_id")),
        encounter_type: String(data.get("encounter_type")),
        notes: null,
        created_by: createdBy,
        copayment_amount: copaymentAmount,
        copayment_method: method || undefined,
        copayment_receipt_number: receipt || undefined,
      });
      setStartingEncounter(false);
      setEncounterActive(true);
      toast.success(`Encounter started at ${encounter.provider_name}.`);
      await loadEncounter(); setTab("Utilization");
    } catch (cause) {
      setEncounterError(cause instanceof Error ? cause.message : "Could not start the encounter.");
    } finally { setSavingEncounter(false); }
  }

  useEffect(() => {
    if (!addingService || !encounter) return;
    let cancelled = false;
    setPriceLoading(true); setPricedServices([]); setChosenService("");
    listEncounterServices(encounter.id).then((items) => { if (!cancelled) { setPricedServices(items); setChosenService(items.length ? String(items[0].policy_service_id) : ""); } })
      .catch((cause: Error) => { if (!cancelled) setUtilizationError(cause.message); })
      .finally(() => { if (!cancelled) setPriceLoading(false); });
    return () => { cancelled = true; };
  }, [addingService, encounter?.id]);
  const selectedPricedService = pricedServices.find((service) => String(service.policy_service_id) === chosenService);
  async function submitUtilization(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!encounter) return;
    const data = new FormData(event.currentTarget);
    setSavingService(true); setUtilizationError("");
    try {
      await recordServiceUtilization(encounter.id, { policy_service_id: Number(data.get("policy_service_id")), quantity: Number(data.get("quantity")), authorization_number: String(data.get("authorization_number") || "").trim() || null, notes: String(data.get("notes") || "").trim() || null, created_by: createdBy });
      setAddingService(false); await loadEncounter();
    } catch (cause) { setUtilizationError(cause instanceof Error ? cause.message : "Could not record the service."); }
    finally { setSavingService(false); }
  }

  async function changeEncounterStatus(status: "COMPLETED" | "CANCELLED") {
    if (!encounter) return;
    const completing = status === "COMPLETED";
    const confirmed = await confirm(completing
      ? { title: "Complete this encounter?", confirmLabel: "Complete encounter",
          // An encounter with no services gives an empty invoice, so that is called out.
          body: utilizations.length ? "No more services can be added after it is completed, and the invoice becomes available." : <><p><strong>No services have been recorded.</strong> Completing it now gives an empty invoice.</p><p>No more services can be added after it is completed.</p></> }
      : { title: "Cancel this encounter?", body: "The encounter is closed without an invoice.", confirmLabel: "Cancel encounter", cancelLabel: "Keep it open", danger: true });
    if (!confirmed) return;
    try { const updated = await updateEncounterStatus(encounter.id, status, createdBy); setEncounter(updated); setEncounterActive(false); toast.success(`Encounter ${updated.encounter_number} ${status.toLowerCase()}.`); await loadEncounter(); }
    catch (cause) { toast.error("Could not update the encounter", cause instanceof Error ? cause.message : undefined); }
  }


  return <main className={`member-portal-page${embedded ? " embedded" : ""}`}>
    {loading ? <div className="member-portal-state"><Renew className="member-portal-spinner" size={28} /><p>Loading member coverage…</p></div> : error ? <div className="member-portal-state error"><h2>Unable to open member</h2><p>{error}</p><button onClick={load}>Try again</button></div> : member && eligibility && <div className="member-portal-canvas">
      <section className="member-banner" aria-label={`${name} summary`}>
      <div className="member-identity-card">
        <div className="member-portal-avatar">{initials}</div>
        <div className="member-identity-copy"><div><h1>{name}</h1><span className={`member-portal-status ${member.status.toLowerCase()}`}>{member.status}</span>
          {member.group_name && <span className="member-portal-status member-group-badge" aria-label={`Group: ${member.group_name}`}>{member.group_name.toUpperCase()}</span>}
        </div><p>Member ID · {member.number}</p><p>{member.gender ? member.gender.charAt(0).toUpperCase() + member.gender.slice(1).toLowerCase() : "Not specified"} · {yearsOld(member.date_of_birth)} years · {member.is_principal ? "Principal member" : "Dependant"}</p></div>
        <div className="member-identity-actions">{SHOW_INSURANCE_CARD && policies.length > 1 && <label className="member-card-package">Card package<select aria-label="Insurance card package" value={policies.some((policy) => String(policy.id) === cardPolicyID) ? cardPolicyID : String(activePolicy?.id ?? "")} onChange={(event) => setCardPolicyID(event.target.value)}>{policies.map((policy) => <option key={policy.id} value={policy.id}>{policy.name}</option>)}</select></label>}{SHOW_INSURANCE_CARD && <button disabled={generatingCard || !policies.length} onClick={async () => {
          setGeneratingCard(true);
          try { await downloadInsuranceCard(member.id, member.number, policies.some((policy) => String(policy.id) === cardPolicyID) ? Number(cardPolicyID) : activePolicy?.id); }
          catch (cause) { toast.error("Could not generate the insurance card", cause instanceof Error ? cause.message : undefined); }
          finally { setGeneratingCard(false); }
        }}>{generatingCard ? "Generating card…" : "Download insurance card"}</button>}<button className="member-portal-primary" disabled={!eligibility.eligible || !policies.length || encounterActive} title={encounterActive ? "Complete or cancel the encounter in progress before starting another" : undefined} onClick={openStartEncounter}>{encounterActive ? "Encounter in progress" : "Start encounter"}</button></div>
      </div>
      <MemberActions member={member} createdBy={createdBy} hasEnrollment={hasEnrollment} onChanged={(message) => { toast.success(message); load(); }} />
      <nav className="member-portal-tabs" aria-label="Member details">{(["Coverage & eligibility", "Utilization", ...(member.is_principal ? ["Dependants"] : [])] as Tab[]).map((item) => <button key={item} className={activeTab === item ? "active" : ""} onClick={() => setTab(item)}>{item}</button>)}</nav>
      </section>
      {startingEncounter && <ComposedModal open size="md" className="encounter-dialog start-encounter-dialog" preventCloseOnClickOutside onClose={() => { if (savingEncounter) return false; void startForm.guard(() => setStartingEncounter(false))(); return false; }}>
        <ModalHeader label="Service delivery" title="Start encounter" />
        <ModalBody hasForm>
          <Form id="start-encounter-form" className="start-encounter-form" onSubmit={submitEncounter} onInput={startForm.markDirty} onChange={startForm.markDirty}>
            <p className="start-encounter-member">{name}</p>
            {encounterError && <InlineNotification kind="error" lowContrast hideCloseButton title="Could not start the encounter" subtitle={encounterError} />}
            <FormSection id="start-encounter-details" title="Encounter details" icon={<User size={19} />}>
              <div className="member-section-grid">
                <Select size="sm" id="encounter-policy" name="policy_id" labelText="Package" helperText="The selected package determines the provider." value={encounterPolicy?.id ?? ""} onChange={(event) => setEncounterPolicyID(event.target.value)} required>{policies.map((policy) => <SelectItem key={policy.id} value={String(policy.id)} text={`${policy.name} · ${policy.policy_code}`} />)}</Select>
                <Select size="sm" id="encounter-type" name="encounter_type" labelText="Encounter type" value={encounterType} onChange={(event) => setEncounterType(event.target.value)} required>{encounterTypes.map(([value, label]) => <SelectItem key={value} value={value} text={label} />)}</Select>
              </div>
            </FormSection>
            <FormSection id="start-encounter-copayment" title="Copayment" icon={<Currency size={19} />} key={JSON.stringify([encounterPolicy?.id, serviceType])}>
              <div className="member-section-grid">
                {groupCopayment === undefined
                  ? <FormattedNumberInput size="sm" id="encounter-copayment" name="copayment_amount" labelText="Amount received (UGX)" minValue={0.01} maxValue={9999999999.99} />
                  : <TextInput size="sm" id="encounter-copayment" className="start-encounter-fixed-amount"
                      labelText={<span className="start-encounter-locked-label"><Locked size={12} aria-hidden="true" /> Group copayment (UGX) · {serviceType}</span>}
                      value={formatNumber(groupCopayment)} readOnly helperText={paymentRequired ? "Collect the full amount before starting the encounter." : "No payment required."} />}
                <Select size="sm" id="encounter-copayment-method" name="copayment_method" labelText="Payment method" defaultValue="" required={paymentRequired} disabled={groupCopayment === 0}>
                  <SelectItem value="" text={paymentRequired ? "Select payment method" : "Select if paid"} />
                  {Object.entries(copaymentMethods).map(([value, label]) => <SelectItem key={value} value={value} text={label} />)}
                </Select>
                <TextInput size="sm" id="encounter-receipt" name="copayment_receipt_number" labelText="Receipt number" maxLength={64} required={paymentRequired} disabled={groupCopayment === 0} helperText={paymentRequired ? "Enter the receipt for this payment." : groupCopayment === 0 ? undefined : "Required if a copayment was received."} />
              </div>
            </FormSection>
          </Form>
        </ModalBody>
        <ModalFooter><Button kind="secondary" disabled={savingEncounter} onClick={startForm.guard(() => setStartingEncounter(false))}>Cancel</Button><Button type="submit" form="start-encounter-form" disabled={savingEncounter}>{savingEncounter ? "Starting…" : "Start encounter"}</Button></ModalFooter>
      </ComposedModal>}
      {addingService && encounter && <ComposedModal open size="sm" className="encounter-dialog" preventCloseOnClickOutside onClose={() => { if (savingService) return false; void serviceForm.guard(() => setAddingService(false))(); return false; }}>
        <ModalHeader label="Service delivery" title="Add service" />
        <ModalBody hasForm>
          <Form id="add-service-form" className="encounter-dialog-form" onSubmit={submitUtilization} onInput={serviceForm.markDirty} onChange={serviceForm.markDirty}>
            <p>Record a covered service delivered to {name}.</p>
            {utilizationError && <InlineNotification kind="error" lowContrast hideCloseButton title="Could not record the service" subtitle={utilizationError} />}
            <Select id="service-choice" name="policy_service_id" labelText="Eligible service" required value={chosenService} disabled={priceLoading} onChange={(event) => setChosenService(event.target.value)}><SelectItem value="" text={priceLoading ? "Loading service costs…" : "Select service"} />{pricedServices.map((service) => <SelectItem key={service.policy_service_id} value={String(service.policy_service_id)} text={service.service_name} />)}</Select>
            <div className="encounter-dialog-row">
              <FormattedNumberInput id="service-quantity" name="quantity" labelText="Quantity" defaultValue="1" minValue={0.01} required />
              <TextInput id="service-unit-amount" labelText="Unit amount (UGX)" readOnly value={selectedPricedService ? selectedPricedService.unit_amount.toLocaleString("en-UG", { minimumFractionDigits: 2 }) : ""} />
            </div>
            <TextInput id="service-authorization" name="authorization_number" labelText="Authorization number" placeholder="Required only for authorized services" />
            <TextArea id="service-notes" name="notes" labelText="Notes" rows={2} placeholder="Optional service notes" />
          </Form>
        </ModalBody>
        <ModalFooter><Button kind="secondary" disabled={savingService} onClick={serviceForm.guard(() => setAddingService(false))}>Cancel</Button><Button type="submit" form="add-service-form" disabled={savingService || priceLoading || !selectedPricedService}>{savingService ? "Recording…" : "Record service"}</Button></ModalFooter>
      </ComposedModal>}
      {activeTab === "Utilization" && encounter?.status === "COMPLETED" && <div className="invoice-download-bar"><div><strong>Encounter completed</strong><span>The invoice is ready for download.</span></div><button className="member-portal-primary" onClick={() => downloadEncounterInvoice(encounter.id, encounter.encounter_number).catch((cause: Error) => toast.error("Could not download the invoice", cause.message))}>Download invoice PDF</button></div>}

      {activeTab === "Coverage & eligibility" && <>
        {/*<section className="member-portal-card eligibility-card"><small>Current eligibility</small><h2>{eligibility.eligible ? "Eligible" : "Not eligible"}</h2><p>{eligibility.eligible ? <>Member has an active enrollment under the <strong>{activePolicy?.name}</strong>.</> : eligibility.reason === "MEMBER_INACTIVE" ? "This member is inactive and cannot receive covered services." : "No active policy enrollment was found for this member."}</p><div className="eligibility-rules"><div><span>Enrollment</span><strong>{eligibility.eligible ? "Active" : "Inactive"}</strong></div><div><span>Policy</span><strong>{activePolicy ? "Active" : "Not active"}</strong></div><div><span>Waiting period</span><strong>{services.length ? "Satisfied" : eligibility.eligible ? "Pending or no services" : "—"}</strong></div></div></section>*/}
        <section className="member-portal-card eligible-services-card"><div className="eligible-services-heading"><div><h2>Eligible services</h2><p>Top-up is the member’s copayment for one unit of a service after package coverage.</p></div><span>{serviceQuery ? `${visibleServices.length} of ${services.length}` : services.length} service{services.length === 1 ? "" : "s"}</span></div>{services.length ? <><label className="eligible-services-search"><SearchIcon size={18} /><input type="search" value={serviceQuery} onChange={(event) => setServiceQuery(event.target.value)} placeholder="Search by service name, code or type" aria-label="Search eligible services" />{serviceQuery && <button aria-label="Clear service search" onClick={() => setServiceQuery("")}>×</button>}</label>{visibleServices.length ? <><div className="eligible-services-columns" aria-hidden="true"><span>Service</span><span>Service cost (UGX)</span><span>Coverage</span><span>Top-up (UGX)</span><span>Quantity limit</span><span>Amount limit</span><span>Authorization</span></div><div className="eligible-services-scroll" tabIndex={0} aria-label="Eligible services list"><div className="eligible-services-list">{visibleServices.map((service) => <article key={service.policy_service_id}><div className="eligible-service-main"><div><h3>{service.service_name}</h3></div><p>{service.description || service.service_type}</p></div><dl><div><dt>Service cost (UGX)</dt><dd>{service.service_cost?.toLocaleString("en-UG") ?? "Unavailable"}</dd></div><div><dt>Coverage</dt><dd>{service.coverage_percentage}%</dd></div><div><dt>Top-up (UGX)</dt><dd>{service.top_up_amount?.toLocaleString("en-UG") ?? "Unavailable"}</dd></div><div><dt>Quantity limit</dt><dd>{service.quantity_limit != null ? formatNumber(service.quantity_limit) : "Unlimited"}</dd></div><div><dt>Amount limit</dt><dd>{service.amount_limit != null ? service.amount_limit.toLocaleString("en-UG") : "Unlimited"}</dd></div><div><dt>Authorization</dt><dd>{service.requires_authorization ? "Required" : "Not required"}</dd></div></dl></article>)}</div></div></> : <div className="eligible-services-empty"><p>No eligible services match “{serviceQuery}”.</p></div>}</> : <div className="eligible-services-empty"><p>{eligibility.reason === "NO_ACTIVE_POLICY"
          ? "This member has no active package coverage today. Check the enrollment dates and premium payments."
          : eligibility.reason === "MEMBER_INACTIVE"
            ? "This member is inactive and cannot receive covered services."
            : "No services are currently available. A waiting period may still apply, or the active package has no configured services."}</p></div>}</section>
      </>}
      {/*{activeTab === "Overview" && <section className="member-portal-card overview-grid"><h2>Member overview</h2><dl><div><dt>Member number</dt><dd>{member.number}</dd></div><div><dt>Phone</dt><dd>{member.primary_phone_number || "—"}</dd></div><div><dt>Email</dt><dd>{member.email || "—"}</dd></div><div><dt>Date of birth</dt><dd>{new Date(member.date_of_birth).toLocaleDateString("en-UG", { dateStyle: "long" })}</dd></div><div><dt>Group</dt><dd>{member.group_name || "—"}</dd></div><div><dt>Scheme</dt><dd>{member.scheme_name || activePolicy?.name || "—"}</dd></div></dl></section>}*/}
      {activeTab === "Utilization" && <div className="utilization-workspace">{encounter ? <><section className="member-portal-card utilization-encounter-card"><div><h2>Encounter details</h2><span className={`utilization-status ${encounter.status.toLowerCase()}`}>{encounter.status.replace("_", " ")}</span><p>{new Date(encounter.encounter_date).toLocaleDateString("en-UG", { dateStyle: "medium" })} · {encounter.encounter_type.toLowerCase().replace(/^./, (value) => value.toUpperCase())} · {encounter.provider_name}</p><EncounterCopayment encounter={encounter} /></div></section><section className="member-portal-card utilization-services-card"><header><div><h2>Services provided</h2><p>Record each service delivered during this encounter.</p></div>{encounter.status === "IN_PROGRESS" && <button className="member-portal-primary" onClick={() => { setUtilizationError(""); setAddingService(true); }}>+ Add service</button>}</header><div className="utilization-table-scroll"><table><thead><tr><th>Service</th><th>Qty</th><th>Eligibility</th><th>Unit amount</th><th>Covered</th><th>Top-up</th></tr></thead><tbody>{utilizations.map((item) => <tr key={item.id}><td><strong>{item.service_name}</strong><small>{item.service_type}</small></td><td>{formatNumber(item.quantity)}</td><td><span>Eligible</span></td><td>UGX {item.unit_amount.toLocaleString("en-UG")}</td><td>UGX {item.covered_amount.toLocaleString("en-UG")}</td><td>UGX {item.member_amount.toLocaleString("en-UG")}</td></tr>)}</tbody></table>{!utilizations.length && <div className="utilization-empty">No services recorded yet.</div>}</div><footer><div><small>Services</small><strong>{utilizations.length}</strong></div><div><small>Total amount</small><strong>UGX {utilizations.reduce((sum, item) => sum + item.total_amount, 0).toLocaleString("en-UG")}</strong></div><div><small>Scheme covers</small><strong>UGX {utilizations.reduce((sum, item) => sum + item.covered_amount, 0).toLocaleString("en-UG")}</strong></div><div><small>Top-up</small><strong>UGX {utilizations.reduce((sum, item) => sum + item.member_amount, 0).toLocaleString("en-UG")}</strong></div></footer></section>{encounter.status === "IN_PROGRESS" && <section className="member-portal-card utilization-actions"><div><h2>Encounter in progress</h2><p>Add all services delivered before completing this encounter.</p></div><button onClick={() => changeEncounterStatus("CANCELLED")}>Cancel encounter</button><button className="member-portal-primary" onClick={() => changeEncounterStatus("COMPLETED")}>Complete encounter</button></section>}</> : <section className="member-portal-card member-empty-panel"><h2>No encounter today</h2><p>This member&apos;s previous encounters are still available below.</p></section>}<section className="member-portal-card encounter-history-card"><header><div><h2>Encounter history</h2><p>Services received and total cost for each visit.</p></div><span>{encounterHistory.length}</span></header>{encounterHistory.length ? <><div className="encounter-history-columns"><span>Encounter date</span><span>Services received</span><span>Total cost</span></div><div className="encounter-history-list">{encounterHistory.map(({ encounter: item, services: receivedServices }) => <article key={item.id}><strong>{new Date(item.encounter_date).toLocaleDateString("en-UG", { dateStyle: "medium" })}</strong><div>{receivedServices.length ? receivedServices.map((service) => <span key={service.id}>{service.service_name}{service.quantity !== 1 ? ` × ${formatNumber(service.quantity)}` : ""}</span>) : <span>No services recorded</span>}<EncounterCopayment encounter={item} /></div><strong>UGX {receivedServices.reduce((sum, service) => sum + service.total_amount, 0).toLocaleString("en-UG")}</strong></article>)}</div></> : <div className="utilization-empty">No encounters have been recorded for this member.</div>}</section></div>}
      {activeTab === "Dependants" && <section className="member-portal-card"><h2>Dependants</h2>{dependants.length ? <div className="dependant-list">{dependants.map((dependant) => <div key={dependant.id}><span>{`${dependant.first_name[0]}${dependant.last_name[0]}`}</span><div><strong>{dependant.first_name} {dependant.last_name}</strong><small>{dependant.number}</small>{dependant.group_name && <span className="member-portal-status">{dependant.group_name.toUpperCase()}</span>}</div><b>{dependant.status}</b></div>)}</div> : <p className="member-empty-copy">No dependants are linked to this member.</p>}</section>}
    </div>}
  </main>;
}

/** Service quantity that shows commas as the user types and submits the plain number as "quantity". */
