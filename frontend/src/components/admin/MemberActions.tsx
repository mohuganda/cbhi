import { useState } from "react";
import { Button } from "@carbon/react";
import { Edit, Group, UserFollow, UserMultiple } from "@carbon/icons-react";
import { RegistrationModal } from "../layout/Registration";
import type { MemberRecord } from "../../api/resources";
import { GroupMemberAssignPanel } from "./GroupMemberAssignPanel";
import { MemberCreatePanel } from "./MemberCreatePanel";
import { MemberEditPanel } from "./MemberEditPanel";
import { PolicyMemberEditPanel } from "./PolicyMemberEditPanel";
import { PolicyMemberEnrollPanel } from "./PolicyMemberEnrollPanel";

type MemberAction = "edit" | "enroll" | "editEnrollment" | "dependant" | "group";

/** Action buttons for a single member, with the forms they open. */
export function MemberActions({ member, createdBy, hasEnrollment, onChanged }: { member: MemberRecord; createdBy: string; hasEnrollment: boolean | null; onChanged: (message: string) => void }) {
  const [open, setOpen] = useState<MemberAction | null>(null);
  const close = () => setOpen(null);
  const done = (message: string) => { setOpen(null); onChanged(message); };

  return <>
    <div className="member-action-bar" role="toolbar" aria-label="Member actions">
      <Button kind="ghost" size="sm" renderIcon={Edit} onClick={() => setOpen("edit")}>Edit</Button>
      {hasEnrollment === false && <Button kind="ghost" size="sm" renderIcon={UserFollow} onClick={() => setOpen("enroll")}>Enroll in package</Button>}
      {hasEnrollment === true && <Button kind="ghost" size="sm" renderIcon={Edit} onClick={() => setOpen("editEnrollment")}>Edit enrollment</Button>}
      {member.is_principal && <Button kind="ghost" size="sm" renderIcon={UserMultiple} onClick={() => setOpen("dependant")}>Add dependant</Button>}
      <Button kind="ghost" size="sm" renderIcon={Group} onClick={() => setOpen("group")}>{member.group_membership ? "Edit Group" : "Assign to group"}</Button>
    </div>
    <RegistrationModal layout="member" open={open === "edit"} onClose={close} size="lg">
      {open === "edit" && <MemberEditPanel member={member} updatedBy={createdBy} onClose={close} onUpdated={() => done("Member updated successfully.")} />}
    </RegistrationModal>
    <RegistrationModal layout="edit" open={open === "enroll"} onClose={close} size="md" aria-label="Enroll member in package">
      {open === "enroll" && <PolicyMemberEnrollPanel member={member} createdBy={createdBy} onClose={close} onEnrolled={() => done("Member enrolled in package successfully.")} />}
    </RegistrationModal>
    <RegistrationModal layout="edit" open={open === "editEnrollment"} onClose={close} size="md">
      {open === "editEnrollment" && <PolicyMemberEditPanel member={member} updatedBy={createdBy} onClose={close} onUpdated={() => done("Member enrollment updated successfully.")} />}
    </RegistrationModal>
    <RegistrationModal open={open === "dependant"} onClose={close} size="lg">
      {open === "dependant" && <MemberCreatePanel dependentOf={member} createdBy={createdBy} onClose={close} onCreated={() => done("Dependant registered and linked successfully.")} />}
    </RegistrationModal>
    <RegistrationModal layout="edit" open={open === "group"} onClose={close} size="md">
      {open === "group" && <GroupMemberAssignPanel member={member} createdBy={createdBy} onClose={close} onAssigned={() => done(member.group_membership ? "Group membership updated." : "Member assigned to group successfully.")} />}
    </RegistrationModal>
  </>;
}
