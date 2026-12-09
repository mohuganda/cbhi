import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from "react";
import { ToastNotification } from "@carbon/react";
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
