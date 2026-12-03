import type { ReactNode } from "react";
export function AppLayout({ modals, switcher, sidebar, topbar, administration, children }: { modals?: ReactNode; switcher?: ReactNode; sidebar: ReactNode; topbar: ReactNode; administration?: ReactNode; children: ReactNode }) {
 return <main className="admin-shell">{modals}{switcher}{sidebar}<section className="admin-workspace">{topbar}{children}</section>{administration}</main>;
}
