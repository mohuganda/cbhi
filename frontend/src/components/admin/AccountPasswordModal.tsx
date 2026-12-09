import { useState } from "react";
import { Button, InlineNotification, PasswordInput } from "@carbon/react";
import { changePassword } from "../../api/auth";
import { RegistrationModal, RegistrationHeader, useGuardedClose } from "../layout/Registration";

export function AccountPasswordModal({ onClose }: { onClose: () => void }) {
  const guardClose = useGuardedClose();
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState(false);

  return <RegistrationModal layout="user" open onClose={() => { if (!busy) onClose(); }} size="sm">
    <div className="group-create-panel">
      <RegistrationHeader eyebrow="Your account" title="Reset password" description="Enter your current password and choose a new password." onClose={onClose} busy={busy} />
      {success ? <><InlineNotification kind="success" title="Password updated successfully." hideCloseButton /><Button onClick={onClose}>Done</Button></> : <form onSubmit={async (event) => {
        event.preventDefault();
        if (busy) return;
        setError("");
        if (newPassword !== confirmation) { setError("New passwords do not match."); return; }
        if (new TextEncoder().encode(newPassword).length > 72) { setError("New password must be at most 72 bytes."); return; }
        setBusy(true);
        try { await changePassword(currentPassword, newPassword); setCurrentPassword(""); setNewPassword(""); setConfirmation(""); setSuccess(true); }
        catch (failure) { setError(failure instanceof Error ? failure.message : "Could not update password."); }
        finally { setBusy(false); }
      }}>
        {error && <InlineNotification kind="error" title="Could not reset password" subtitle={error} hideCloseButton />}
        <PasswordInput id="account-current-password" labelText="Current password" autoComplete="current-password" required value={currentPassword} disabled={busy} onChange={(event) => setCurrentPassword(event.target.value)} />
        <PasswordInput id="account-new-password" labelText="New password" helperText="Use at least 8 characters." autoComplete="new-password" minLength={8} required value={newPassword} disabled={busy} onChange={(event) => setNewPassword(event.target.value)} />
        <PasswordInput id="account-confirm-password" labelText="Confirm new password" autoComplete="new-password" required value={confirmation} disabled={busy} onChange={(event) => setConfirmation(event.target.value)} />
        <div className="member-form-actions"><Button kind="secondary" disabled={busy} onClick={guardClose(onClose)}>Cancel</Button><Button type="submit" disabled={busy}>{busy ? "Saving…" : "Reset password"}</Button></div>
      </form>}
    </div>
  </RegistrationModal>;
}
