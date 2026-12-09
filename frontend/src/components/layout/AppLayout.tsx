import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from "react";
import { InlineNotification, Modal, ToastNotification } from "@carbon/react";
export function AppLayout({ modals, switcher, sidebar, topbar, administration, children }: { modals?: ReactNode; switcher?: ReactNode; sidebar: ReactNode; topbar: ReactNode; administration?: ReactNode; children: ReactNode }) {
 return <main className="admin-shell">{modals}{switcher}{sidebar}<section className="admin-workspace">{topbar}{children}</section>{administration}</main>;
}

type ToastKind = "success" | "error" | "info";
type Toast = { id: number; kind: ToastKind; title: string; subtitle?: string };
/** How long each kind of toast stays before closing itself; errors stay longer to be read. */
export const TOAST_TIMEOUTS: Record<ToastKind, number> = { success: 5000, info: 5000, error: 8000 };
const MAX_TOASTS = 4;
type ToastApi = Record<ToastKind, (title: string, subtitle?: string) => void>;
// Without a provider (as in tests), toasts are dropped.
const ToastContext = createContext<ToastApi>({ success: () => {}, error: () => {}, info: () => {} });

/** Shows what an action did, app-wide: success, error or info toasts that close on their own. */
export function ToastProvider({ children }: { children: ReactNode }) {
 const [toasts, setToasts] = useState<Toast[]>([]);
 const nextID = useRef(0);
 const remove = useCallback((id: number) => setToasts((current) => current.filter((toast) => toast.id !== id)), []);
 const api = useMemo<ToastApi>(() => {
  const push = (kind: ToastKind) => (title: string, subtitle?: string) => {
   const id = ++nextID.current;
   setToasts((current) => [...current.slice(-(MAX_TOASTS - 1)), { id, kind, title, subtitle }]);
  };
  return { success: push("success"), error: push("error"), info: push("info") };
 }, []);
 return <ToastContext.Provider value={api}>{children}
  <div className="toast-stack" aria-live="polite">{toasts.map((toast) => <ToastNotification key={toast.id} kind={toast.kind} lowContrast title={toast.title} subtitle={toast.subtitle}
   role={toast.kind === "error" ? "alert" : "status"} timeout={TOAST_TIMEOUTS[toast.kind]} onClose={() => { remove(toast.id); return false; }} />)}</div>
 </ToastContext.Provider>;
}

/** Toasts for the outcome of an action: useToast().success("Member updated."), .error(...), .info(...). */
export function useToast() { return useContext(ToastContext); }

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
