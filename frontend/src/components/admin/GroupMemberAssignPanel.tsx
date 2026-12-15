import { FormEvent, useState } from "react";
import { Button, Checkbox, InlineNotification, Select, SelectItem, TextInput } from "@carbon/react";
import { SearchPicker } from "../layout/ListPage";
import { Close, Group } from "@carbon/icons-react";
import { FormActions, useGuardedClose } from "../layout/Registration";
import { assignGroupMember, updateGroupMembership, groupLabel, listMemberPage, searchActiveGroups } from "../../api/resources";
import type { GroupChoice, GroupRecord, MemberRecord } from "../../api/resources";

const today = new Date().toISOString().slice(0, 10);

type AssignmentProps = ({ member: MemberRecord; group?: never } | { group: GroupRecord; member?: never }) & {
  createdBy: string;
  onClose: () => void;
  onAssigned: () => void;
};

export function GroupMemberAssignPanel({ member: fixedMember, group: fixedGroup, createdBy, onClose, onAssigned }: AssignmentProps) {
  const guardClose = useGuardedClose();
  const existing = fixedMember?.group_membership;
  const [group, setGroup] = useState<GroupChoice | null>(fixedGroup ?? (existing ? { ...existing, id: existing.group_id } : null));
  const [member, setMember] = useState<MemberRecord | null>(fixedMember ?? null);
  const [saving, setSaving] = useState(false);
  const [current, setCurrent] = useState(true);
  const [error, setError] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    if (!group) { setError("Select a group."); return; }
    if (!member) { setError("Select a member."); return; }
    setSaving(true);
    const data = new FormData(event.currentTarget); const value = (key: string) => String(data.get(key) ?? "").trim();
    const joinDate = value("join_date"); const exitDate = value("exit_date");
    if (exitDate && exitDate < joinDate) { setError("Exit date cannot precede join date."); setSaving(false); return; }
    try {
      const payload = { group_number: group.group_number, member_id: member.id, member_number: member.number || "", member_role: value("member_role") || null, membership_number: value("membership_number") || null, join_date: joinDate, exit_date: exitDate || null, is_current: current, created_by: createdBy };
      if (existing && !existing.inherited) await updateGroupMembership(member.id, existing.id, payload);
      else await assignGroupMember(payload);
      onAssigned();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Could not save group membership."); }
    finally { setSaving(false); }
  }

  return <div className="group-create-panel"><header><div><p className="eyebrow">Group membership</p><h2>{existing ? "Edit Group" : "Assign member to group"}</h2></div><Button kind="ghost" hasIconOnly iconDescription="Close form" renderIcon={Close} onClick={onClose} /></header>{fixedGroup
      ? <p>Group <strong>{groupLabel(fixedGroup)}</strong></p>
      : <p>{existing ? "Member" : "Assign"} <strong>{fixedMember.first_name} {fixedMember.last_name}</strong>{!existing && " to an active group."}</p>}
    {existing?.inherited && <p>This group comes from the principal. Saving creates a separate membership for this dependant.</p>}
    {error && <InlineNotification kind="error" lowContrast title="Could not save group membership" subtitle={error} onClose={() => setError("")} />}<form onSubmit={submit}>
    {fixedGroup ? (
      <SearchPicker<MemberRecord> id="assignment-member" label="Member" placeholder="Search members by name or number"
        search={async (q) => (await listMemberPage({ q, page_size: 20 })).items}
        itemToString={(item) => `${item.first_name} ${item.last_name} (${item.number})`}
        selected={member} onSelect={setMember} disabled={saving} size="md" />
    ) : (
      <SearchPicker<GroupChoice> id="assignment-group" disabled={saving} name="group_number" value={(item) => item.group_number} label="Group" placeholder="Search active groups by name or number" search={searchActiveGroups} itemToString={groupLabel} selected={group} onSelect={setGroup} size="md" />
    )}
    <Select id="assignment-member-role" name="member_role" labelText="Member role" defaultValue={existing ? existing.member_role ?? "" : "member"}>
      {existing && !existing.member_role && <SelectItem value="" text="Unspecified" />}
      {existing?.member_role && !["member", "leader", "secretary", "treasurer"].includes(existing.member_role) && <SelectItem value={existing.member_role} text={existing.member_role} />}
      <SelectItem value="member" text="Member" /><SelectItem value="leader" text="Group leader" /><SelectItem value="secretary" text="Secretary" /><SelectItem value="treasurer" text="Treasurer" /></Select>
    <TextInput id="assignment-membership-number" name="membership_number" labelText="Group membership number" defaultValue={existing?.membership_number ?? ""} />
    <TextInput id="assignment-join-date" name="join_date" type="date" labelText="Join date" defaultValue={existing?.inherited ? today : existing?.join_date ?? today} required />
    <TextInput id="assignment-exit-date" name="exit_date" type="date" labelText="Exit date" defaultValue={existing?.inherited ? "" : existing?.exit_date ?? ""} />
    <Checkbox id="assignment-current" labelText="Current group membership" checked={current} onChange={(_, data) => setCurrent(data.checked)} />
    <FormActions><Button type="button" kind="secondary" disabled={saving} onClick={guardClose(onClose)}>Cancel</Button><Button type="submit" renderIcon={Group} disabled={saving || !group || !member}>{saving ? "Saving…" : existing ? "Save changes" : "Assign to group"}</Button></FormActions>
  </form></div>;
}
