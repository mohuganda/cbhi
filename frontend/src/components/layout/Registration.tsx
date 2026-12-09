import { createContext, useContext, useEffect, useRef, type ComponentProps, type ReactNode } from "react";
import { useUnsavedChanges } from "./AppLayout";
import { Button, ComposedModal, Form, ModalBody } from "@carbon/react";
import { Close } from "@carbon/icons-react";

const modalLayouts = {
 member: "member-registration-modal",
 entity: "member-registration-modal group-create-modal entity-create-modal",
 group: "member-registration-modal group-create-modal",
 user: "member-registration-modal user-registration-modal",
 organisation: "member-registration-modal group-create-modal organisation-create-modal",
 memberEdit: "member-registration-modal member-edit-modal",
 edit: "member-edit-modal",
};
type ModalProps = Omit<ComponentProps<typeof ComposedModal>, "children"> & { children: ReactNode; layout?: keyof typeof modalLayouts };
// Lets a form inside the modal close through the unsaved-changes check: onClick={useGuardedClose()(onClose)}.
const GuardedClose = createContext<(close: () => void) => () => void>((close) => close);
export function useGuardedClose() { return useContext(GuardedClose); }

/** A form in a modal. Closing it (×, Esc, Cancel) after typing asks before discarding what was entered. */
export function RegistrationModal({ children, className = "", size = "md", layout = "member", open, onClose, ...props }: ModalProps) {
 const { markDirty, reset, guard, isDirty } = useUnsavedChanges();
 useEffect(() => { if (open) reset(); }, [open, reset]);
 // Each opening starts with a fresh form, so closing really discards what was typed.
 const opening = useRef(0);
 const wasOpen = useRef(false);
 if (open && !wasOpen.current) opening.current += 1;
 wasOpen.current = Boolean(open);
 return <ComposedModal {...props} open={open} size={size} className={`${modalLayouts[layout]} ${className}`}
  onClose={(event) => { if (!isDirty()) return onClose?.(event); void guard(() => onClose?.(event))(); return false; }}>
  <ModalBody><GuardedClose.Provider value={guard}><div key={opening.current} className="registration-modal-content" onInput={markDirty} onChange={markDirty}>{children}</div></GuardedClose.Provider></ModalBody>
 </ComposedModal>;
}

export function RegistrationHeader({ eyebrow, title, description, onClose, busy = false }: { eyebrow: ReactNode; title: ReactNode; description: ReactNode; onClose: () => void; busy?: boolean }) {
 const guard = useGuardedClose();
 return <header className="member-form-header"><div><p className="eyebrow">{eyebrow}</p><h2>{title}</h2><p>{description}</p></div><Button kind="ghost" hasIconOnly iconDescription="Close form" renderIcon={Close} disabled={busy} onClick={guard(onClose)} /></header>;
}

export function FormSection({ id, title, icon, children }: { id: string; title: ReactNode; icon: ReactNode; children: ReactNode }) {
 return <section className="member-form-section" id={id}><header><span>{icon}</span><h3>{title}</h3></header>{children}</section>;
}

export function FormActions({ children, id }: { children: ReactNode; id?: string }) {
 return <footer className="member-form-actions" id={id}>{children}</footer>;
}

export function FormNavigation({ steps, activeSection, onSelect, label }: { steps: string[][]; activeSection: string; onSelect: (id: string) => void; label: string }) {
 return <nav className="entity-form-nav" aria-label={label}>{steps.map(([id, title]) => <a key={id} className={activeSection === id ? "active" : ""} href={`#${id}`} onClick={() => onSelect(id)}>{title}</a>)}</nav>;
}

export function RegistrationForm({ className = "", ...props }: ComponentProps<typeof Form>) {
 return <Form {...props} className={`member-registration-form ${className}`} />;
}
