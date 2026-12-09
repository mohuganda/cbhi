import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from "react";
import { InlineNotification, Modal } from "@carbon/react";
export function AppLayout({ modals, switcher, sidebar, topbar, administration, children }: { modals?: ReactNode; switcher?: ReactNode; sidebar: ReactNode; topbar: ReactNode; administration?: ReactNode; children: ReactNode }) {
 return <main className="admin-shell">{modals}{switcher}{sidebar}<section className="admin-workspace">{topbar}{children}</section>{administration}</main>;
}

export type ConfirmOptions = {
 title: string;
 body?: ReactNode;
 confirmLabel?: string;
 cancelLabel?: string;
 /** Red confirm button, for actions that remove or end something. */
 danger?: boolean;
 /** Runs when confirmed: the dialog stays open while it runs and shows its error if it fails. */
 action?: () => Promise<unknown>;
 busyLabel?: string;
};
type ConfirmRequest = { options: ConfirmOptions; resolve: (confirmed: boolean) => void };
// Without a provider (as in tests), nothing is confirmed.
const ConfirmContext = createContext<(options: ConfirmOptions) => Promise<boolean>>(async () => false);

/** One in-app confirmation dialog for the whole app, in place of the browser's window.confirm. */
export function ConfirmProvider({ children }: { children: ReactNode }) {
 const [request, setRequest] = useState<ConfirmRequest | null>(null);
 const [busy, setBusy] = useState(false);
 const [error, setError] = useState("");
 // Focus goes back where it was (such as the field being typed in) when the dialog closes.
 const returnFocus = useRef<HTMLElement | null>(null);
 const confirm = useCallback((options: ConfirmOptions) => new Promise<boolean>((resolve) => {
  returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  setError(""); setBusy(false);
  setRequest((current) => { current?.resolve(false); return { options, resolve }; });
 }), []);
 const close = (confirmed: boolean) => {
  request?.resolve(confirmed); setRequest(null);
  const target = returnFocus.current;
  if (target) setTimeout(() => { if (target.isConnected) target.focus(); }, 0);
 };
 async function accept() {
  if (!request || busy) return;
  if (!request.options.action) { close(true); return; }
  setBusy(true); setError("");
  try { await request.options.action(); close(true); }
  catch (cause) { setError(cause instanceof Error ? cause.message : "Something went wrong."); }
  finally { setBusy(false); }
 }
 const options = request?.options;
 return <ConfirmContext.Provider value={confirm}>{children}
  {options && <Modal open size="sm" className="confirm-dialog" danger={options.danger} modalHeading={options.title}
   primaryButtonText={busy ? options.busyLabel ?? "Working…" : options.confirmLabel ?? "Confirm"} secondaryButtonText={options.cancelLabel ?? "Cancel"}
   primaryButtonDisabled={busy} preventCloseOnClickOutside onRequestSubmit={() => void accept()} onRequestClose={() => { if (!busy) close(false); }}>
   {options.body && <div className="confirm-dialog-body">{options.body}</div>}
   {error && <InlineNotification kind="error" lowContrast hideCloseButton title="Could not complete this" subtitle={error} />}
  </Modal>}
 </ConfirmContext.Provider>;
}

/** Asks before an action: `if (!(await confirm({ title: "Delete this enrollment?", danger: true }))) return;` */
export function useConfirm() { return useContext(ConfirmContext); }

/**
 * Asks before closing a form that has unsaved changes. Call markDirty from the form's input and change
 * events, reset when it opens or saves, and wrap each way of closing it: onClick={guard(onClose)}.
 */
export function useUnsavedChanges() {
 const confirm = useConfirm();
 const dirty = useRef(false);
 const markDirty = useCallback(() => { dirty.current = true; }, []);
 const reset = useCallback(() => { dirty.current = false; }, []);
 const guard = useCallback((close: () => void) => async () => {
  if (dirty.current && !(await confirm({ title: "Discard your changes?", body: "What you entered in this form will be lost.", confirmLabel: "Discard changes", cancelLabel: "Keep editing", danger: true }))) return;
  dirty.current = false;
  close();
 }, [confirm]);
 return { markDirty, reset, guard, isDirty: () => dirty.current };
}
