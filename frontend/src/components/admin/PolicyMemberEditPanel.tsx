import { deleteRecord } from "../../api/delete";
import { EnrollmentPaymentFields, enrollmentPayment } from "./EnrollmentPaymentFields";
import { FormEvent, useEffect, useState } from "react";
import { Button, Checkbox, InlineNotification, Select, SelectItem, TextInput } from "@carbon/react";
import { Close, Save, UserFollow } from "@carbon/icons-react";
import { FormActions, useGuardedClose } from "../layout/Registration";
import { useConfirm } from "../layout/AppLayout";
import { enrollPolicyMember, listMemberPolicyEnrollments, listEnrollmentPolicies, listPolicyPrincipals, listRelationshipTypes, updatePolicyMember } from "../../api/resources";
import type { MemberRecord, PolicyEnrollmentRecord, PolicyRecord, PrincipalPolicyMember, RelationshipTypeRecord } from "../../api/resources";

const today = new Date().toISOString().slice(0, 10);

export function PolicyMemberEditPanel({ member, updatedBy, onClose, onUpdated }: { member: MemberRecord; updatedBy: string; onClose: () => void; onUpdated: () => void }) {
  const guardClose = useGuardedClose();
  const [enrollments, setEnrollments] = useState<PolicyEnrollmentRecord[]>([]);
  const [policies, setPolicies] = useState<PolicyRecord[]>([]);
  const [relationshipTypes, setRelationshipTypes] = useState<RelationshipTypeRecord[]>([]);
  const [selected, setSelected] = useState<PolicyEnrollmentRecord | null>(null);
  const [creating, setCreating] = useState(true);
  const [selectedPolicy, setSelectedPolicy] = useState("");
  const [principal, setPrincipal] = useState(false);
  const [principals, setPrincipals] = useState<PrincipalPolicyMember[]>([]);
  const [loadingPrincipals, setLoadingPrincipals] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    Promise.all([listMemberPolicyEnrollments(member.id), listEnrollmentPolicies(), listRelationshipTypes()])
      .then(([enrollmentItems, policyItems, typeItems]) => {
        setEnrollments(enrollmentItems); setPolicies(policyItems); setRelationshipTypes(typeItems);
        // Open on the member's current enrollment (active first, otherwise the most recent) so its details are prefilled.
        const current = enrollmentItems.find((item) => item.status.toLowerCase() === "active") ?? enrollmentItems[0];
        if (!current) return;
        setCreating(false); setSelected(current); setPrincipal(current.is_principal); setSelectedPolicy(String(current.policy_id)); loadPrincipals(current.policy_id);
      })
      .catch((cause: Error) => setError(cause.message))
      .finally(() => setLoading(false));
  }, [member.id]);

  function loadPrincipals(policyID: number) {
    setPrincipals([]);
    if (policyID <= 0) return;
    setLoadingPrincipals(true);
    listPolicyPrincipals(policyID).then(setPrincipals).catch((cause: Error) => setError(cause.message)).finally(() => setLoadingPrincipals(false));
  }

  function chooseEnrollment(value: string) {
    if (value === "new") {
      setCreating(true); setSelected(null); setSelectedPolicy(""); setPrincipal(false); setPrincipals([]);
      return;
    }
    const item = enrollments.find((entry) => entry.id === Number(value)) ?? null;
    setCreating(false); setSelected(item);
    if (!item) return;
    setPrincipal(item.is_principal); setSelectedPolicy(String(item.policy_id)); loadPrincipals(item.policy_id);
  }

  function choosePolicy(id: string) { setSelectedPolicy(id); loadPrincipals(Number(id)); }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    const data = new FormData(event.currentTarget); const value = (key: string) => String(data.get(key) ?? "").trim();
    const effectiveDate = value("effective_date"); const expiryDate = value("expiry_date");
    if (expiryDate && expiryDate < effectiveDate) { setError("Expiry date cannot precede effective date."); return; }
    setSaving(true);
    const enrollment = { policy_id: Number(value("policy_id")), relationship_type: principal ? null : Number(value("relationship_type")), principal_policy_member_id: principal ? null : Number(value("principal_policy_member_id")), is_principal: principal, effective_date: effectiveDate, expiry_date: expiryDate || null, status: value("status") };
    try {
      if (creating) await enrollPolicyMember({ ...enrollment, ...(principal ? { payment: enrollmentPayment(data) } : {}), member_id: member.id, created_by: updatedBy });
      else if (selected) await updatePolicyMember(selected.id, { ...enrollment, updated_by: updatedBy });
      onUpdated();
    } catch (cause) { setError(cause instanceof Error ? cause.message : creating ? "Member enrollment failed." : "Enrollment update failed."); }
    finally { setSaving(false); }
  }

  const confirm = useConfirm();
  async function deleteEnrollment() {
    if (!selected || saving || !(await confirm({ title: "Delete this enrollment?", body: "Its record will be retained in the database.", confirmLabel: "Delete enrollment", danger: true }))) return;
    setSaving(true); setError("");
    try { await deleteRecord("policy-members", selected.id); onUpdated(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Could not delete enrollment."); }
    finally { setSaving(false); }
  }

  const selectablePrincipals = principals.filter((item) => item.member_id !== member.id);
  const formKey = creating ? "new" : String(selected?.id ?? "none");

  return <div className="group-create-panel enrollment-manage-panel"><header><div><p className="eyebrow">Package enrollment</p><h2>Manage enrollment</h2></div><Button kind="ghost" hasIconOnly iconDescription="Close form" renderIcon={Close} onClick={onClose} /></header><p>Enroll <strong>{member.first_name} {member.last_name}</strong> or update an existing package enrollment.</p>{error && <InlineNotification kind="error" lowContrast title="Could not save enrollment" subtitle={error} onClose={() => setError("")} />}
    <Select id="edit-enrollment-record" labelText="Action or existing enrollment" disabled={loading} value={creating ? "new" : String(selected?.id ?? "")} onChange={(event) => chooseEnrollment(event.target.value)}>
      <SelectItem value="new" text="Create a new enrollment" />
      {enrollments.map((item) => <SelectItem key={item.id} value={String(item.id)} text={`Edit: ${item.policy_code} — ${item.scheme_name}`} />)}
    </Select>
    <form key={formKey} onSubmit={submit}>
      <Checkbox id="edit-enrollment-principal" labelText="Principal package member" checked={principal} onChange={(_, data) => setPrincipal(data.checked)} />
    <div className="member-section-grid enrollment-payment-grid">
      <Select id="edit-enrollment-policy" name="policy_id" labelText="Package" disabled={loading} value={selectedPolicy} onChange={(event) => choosePolicy(event.target.value)} required><SelectItem value="" text={loading ? "Loading packages…" : "Select package"} />{policies.map((item) => <SelectItem key={item.id} value={String(item.id)} text={`${item.policy_code} — ${item.name}`} />)}</Select>
      <TextInput id="edit-enrollment-effective-date" name="effective_date" type="date" labelText="Start date" defaultValue={selected?.effective_date.slice(0, 10) ?? today} readOnly={!creating} required />
      <TextInput id="edit-enrollment-expiry-date" name="expiry_date" type="date" labelText="End date" defaultValue={selected?.expiry_date?.slice(0, 10) ?? ""} />
    </div>
      {creating && principal && <EnrollmentPaymentFields policyID={selectedPolicy} payer={`${member.first_name} ${member.last_name}`} />}
      {!principal && <><Select id="edit-enrollment-principal-member" name="principal_policy_member_id" labelText="Principal member" disabled={!selectedPolicy || loadingPrincipals} defaultValue={selected?.principal_policy_member_id ? String(selected.principal_policy_member_id) : ""} required><SelectItem value="" text={loadingPrincipals ? "Loading principal members…" : selectablePrincipals.length ? "Select principal member" : "No principal member enrolled in this package"} />{selectablePrincipals.map((item) => <SelectItem key={item.policy_member_id} value={String(item.policy_member_id)} text={`${item.member_name}${item.member_number ? ` (${item.member_number})` : ""}`} />)}</Select><Select id="edit-enrollment-relationship" name="relationship_type" labelText="Relationship to principal" defaultValue={selected?.relationship_type ? String(selected.relationship_type) : ""} required><SelectItem value="" text="Select relationship type" />{relationshipTypes.map((item) => <SelectItem key={item.id} value={String(item.id)} text={`${item.code} — ${item.description}`} />)}</Select></>}
      <Select id="edit-enrollment-status" name="status" labelText="Status" defaultValue={selected?.status ?? "active"} required><SelectItem value="active" text="Active" /><SelectItem value="inactive" text="Inactive" /><SelectItem value="suspended" text="Suspended" /></Select>
      {!creating && selected?.is_principal && <TextInput id="enrollment-covered-dependants" labelText="Dependants covered" value={String(selected.dependants_covered ?? 0)} readOnly />}
      <FormActions>{!creating && selected && <Button type="button" kind="danger--ghost" className="form-action-start" disabled={saving} onClick={() => void deleteEnrollment()}>Delete enrollment</Button>}<Button type="button" kind="secondary" disabled={saving} onClick={guardClose(onClose)}>Cancel</Button><Button type="submit" renderIcon={creating ? UserFollow : Save} disabled={saving || loading || !selectedPolicy || (!principal && (loadingPrincipals || selectablePrincipals.length === 0))}>{saving ? "Saving…" : creating ? "Enroll member" : "Save enrollment"}</Button></FormActions>
    </form>
  </div>;
}
