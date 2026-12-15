import { AccountPasswordModal } from "../components/admin/AccountPasswordModal";
import ministryLogo from "../assets/logo.png";
import { AdministrativeCosts } from "../components/admin/AdministrativeCosts";
import { deleteRecords } from "../api/delete";
import { canAccessSection, hasPrivilege, isSchemeAdministrator, roleLabel } from "../utils/permissions";
import { DEFAULT_TABLE_PAGE_SIZE, PageHeading, TablePagination, TableSearch, useDebouncedValue } from "../components/layout/ListPage";
import { AppLayout, useConfirm, useToast } from "../components/layout/AppLayout";
import { RegistrationModal } from "../components/layout/Registration";
import { ProviderServices } from "../components/admin/ProviderServices";
import { useEffect, useState } from "react";
import { Breadcrumb, BreadcrumbItem, Button, Checkbox, InlineNotification, Select, SelectItem } from "@carbon/react";
import {
  Add, ChevronDown, Code, Dashboard, Edit, Filter, Folder, Group, Hospital, Location,
  Locked, Logout, Menu, Password, Security,
  Settings, UserMultiple, UserRole, Plan, TrashCan,
} from "@carbon/icons-react";
import { logout, type AuthUser } from "../api/auth";
import { OperationsConsole } from "../components/admin/OperationsConsole";
import { ResourceBrowser } from "../components/admin/ResourceBrowser";
import { listUserPage, updateUser } from "../api/users";
import { UserCreatePanel } from "../components/admin/UserCreatePanel";
import { UserEditPanel } from "../components/admin/UserEditPanel";
import { AuditLogs } from "../components/admin/AuditLogs";
import { DashboardPage } from "../components/reports/DashboardPage";
import { MemberDashboardPage } from "./MemberDashboardPage";

type UserStatus = "Active" | "Inactive";
type AdminUser = {
  id: number;
  uuid: string;
  name: string;
  initials: string;
  username: string;
  email: string;
  role: string;
  roles: string[];
  status: UserStatus;
  lastLogin: string;
  organisation: string;
 organisationUnitID?: number;
  created: string;
  firstName: string;
  middleName: string;
  lastName: string;
  phoneNumber: string;
  gender: string;
  rawStatus: string;
  isActive: boolean;
};

type NavigationItem = { label: string; section?: string; icon: typeof Dashboard; tree?: "root" | "child" | "grandchild"; systemParent?: boolean; systemChild?: boolean };

const compactNavigationQuery = "(max-width: 860px)";

const membershipNavigation: NavigationItem[] = [
  { label: "Dashboard", icon: Dashboard },
  { label: "Members", icon: UserMultiple },
  { label: "Groups", icon: Group },
  { label: "Scheme Monthly Report", section: "Administrative costs", icon: Folder },
    //{ label: "Facilities", section: "Organisations", icon: Hospital },
  { label: "Schemes", icon: Plan },
  { label: "Services", icon: Hospital },
  { label: "Packages", section: "Policies", icon: Security },
  //{ label: "Enrollment", icon: UserRole },
  //{ label: "Reports", icon: Code },
];

const systems = [
  { id: "cbhi", shortCode: "CB", name: "CBHF", description: "Community  Based Health Financing", navigation: membershipNavigation },
];

const administrationNavigation: NavigationItem[] = [
  { label: "Users", icon: UserMultiple },
  { label: "Roles & Privileges", icon: UserRole },
  { label: "Audit Logs", icon: Edit },
  { label: "System Config", icon: Settings, systemParent: true },
  { label: "Operations", icon: Code, systemChild: true },
  { label: "Locations", icon: Location, systemChild: true },
  { label: "Security", icon: Security, systemChild: true },
  { label: "Integrations", icon: Dashboard, systemChild: true },
];

const sectionDescriptions: Record<string, string> = {
  Users: "Manage system users and their access",
  Members: "View enrolled CBHF members and registrations",
  Groups: "Manage community insurance groups",
  "Administrative costs": "Record monthly administrative spending",
  Organisations: "View participating CBHF organisations",
  Schemes: "Manage insurance schemes under participating organisations",
  Policies: "Create and manage scheme packages",
 Services: "Create services and manage provider costs",
  Locations: "Browse administrative locations",
  Operations: "Run authenticated CBHF transactions",
};

type AdminUsersPageProps = { currentUser: AuthUser | null; initialSection?: string; initialMemberNumber?: string };

export function AdminUsersPage({ currentUser, initialSection = "Dashboard", initialMemberNumber }: AdminUsersPageProps) {
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [loadingUsers, setLoadingUsers] = useState(true);
  const [usersError, setUsersError] = useState("");
  const [deletingUsers, setDeletingUsers] = useState(false);
  const [selected, setSelected] = useState<number[]>([]);
  const [sectionQuery, setSectionQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [usersPage, setUsersPage] = useState(1);
  const [usersPageSize, setUsersPageSize] = useState(DEFAULT_TABLE_PAGE_SIZE);
  const [usersTotal, setUsersTotal] = useState(0);
  const usersSearch = useDebouncedValue(sectionQuery.trim());
  const toast = useToast();
  const setNotice = (message: string) => toast.success(message);
  const [creatingUser, setCreatingUser] = useState(false);
  const [editingUser, setEditingUser] = useState(false);
  const [detailTab, setDetailTab] = useState("Overview");
  const [requestedSection, setActiveSection] = useState(initialSection);
  const [memberNumber, setMemberNumber] = useState(initialMemberNumber ?? "");
  const [resettingPassword, setResettingPassword] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(() => { try { return localStorage.getItem("cbhi.sidebar") !== "closed"; } catch { return true; } });
  // Phones and small tablets show the navigation as a drawer over the page instead of a side column.
  const [compact, setCompact] = useState(() => typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia(compactNavigationQuery).matches);
  const [drawerOpen, setDrawerOpen] = useState(false);
  useEffect(() => {
    if (typeof window.matchMedia !== "function") return;
    const query = window.matchMedia(compactNavigationQuery);
    const update = () => { setCompact(query.matches); setDrawerOpen(false); };
    query.addEventListener("change", update);
    return () => query.removeEventListener("change", update);
  }, []);
  useEffect(() => {
    if (!drawerOpen) return;
    const close = (event: KeyboardEvent) => { if (event.key === "Escape") setDrawerOpen(false); };
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [drawerOpen]);
  const toggleSidebar = () => compact ? setDrawerOpen((open) => !open) : setSidebarOpen((open) => { try { localStorage.setItem("cbhi.sidebar", open ? "closed" : "open"); } catch { /* storage unavailable */ } return !open; });
  const navigationShown = compact ? drawerOpen : sidebarOpen;
  const selectedSystem = systems[0];
  const sidebarToggle = <button type="button" className="admin-sidebar-toggle" aria-label={compact ? (drawerOpen ? "Close navigation" : "Open navigation") : sidebarOpen ? "Collapse side navigation" : "Expand side navigation"} title={compact ? (drawerOpen ? "Close navigation" : "Open navigation") : sidebarOpen ? "Collapse side navigation" : "Expand side navigation"} aria-expanded={navigationShown} onClick={toggleSidebar}><Menu size={20} /></button>;
  const roles = currentUser?.roles?.length ? currentUser.roles : [];
  const privileges = currentUser?.privileges;
  const canAdminister = isSchemeAdministrator(roles);
  // Each action needs its privilege; a session saved without privileges falls back to the role.
  const can = (code: string) => privileges ? hasPrivilege(privileges, code) : canAdminister;
  const canAccess = (section: string) => canAccessSection(section, roles, privileges);
  const activeSection = canAccess(requestedSection) ? requestedSection : "Dashboard";
  const canViewUsers = can("USER_VIEW");
  const canCreateUsers = can("USER_CREATE");
  const canUpdateUsers = can("USER_UPDATE");
  const canDisableUsers = can("USER_DEACTIVATE");
  const canManageRoles = canAdminister;
  const accountName = currentUser?.username ?? "Authenticated user";
  const accountFullName = [currentUser?.first_name, currentUser?.last_name].filter((part) => part?.trim()).join(" ") || accountName;
  const accountInitials = accountName.split(/[._\s-]+/).map((part) => part[0]).join("").slice(0, 2).toUpperCase() || "SA";
  const primaryRole = roles[0] ? roleLabel(roles[0]) : "No role assigned";

  function loadUsers() {
    if (!canViewUsers) return;
    setLoadingUsers(true);
    listUserPage({ page: usersPage, page_size: usersPageSize, q: usersSearch, status: statusFilter })
      .then((result) => {
        if (!result.items.length && usersPage > 1) { setUsersPage(1); return; }
        setUsersTotal(result.total);
        setUsers(result.items.map((user) => {
        const name = [user.first_name, user.middle_name, user.last_name].filter(Boolean).join(" ") || user.username;
        const initials = name.split(/\s+/).map((part) => part[0]).join("").slice(0, 2).toUpperCase();
        return {
          id: user.id,
          uuid: user.uuid,
          name,
          initials,
          username: user.username,
          email: user.email,
          role: user.roles?.length ? user.roles.join(", ") : "Not assigned",
          roles: user.roles ?? [],
          status: user.is_active && user.status.toLowerCase() === "active" ? "Active" : "Inactive",
          lastLogin: "Not recorded",
          organisationUnitID: user.organisation_unit_id,
          organisation: user.organisation_unit_name || "Not assigned",
          created: new Intl.DateTimeFormat("en-UG", { dateStyle: "medium", timeStyle: "short" }).format(new Date(user.created_at)),
          firstName: user.first_name ?? "",
          middleName: user.middle_name ?? "",
          lastName: user.last_name ?? "",
          phoneNumber: user.phone_number ?? "",
          gender: user.gender ?? "",
          rawStatus: user.status,
          isActive: user.is_active,
        };
      }));
      })
      .catch((cause: Error) => setUsersError(cause.message))
      .finally(() => setLoadingUsers(false));
  }

  // Users are paged, searched and filtered on the server.
  useEffect(() => { setUsersPage(1); }, [usersSearch, statusFilter]);
  useEffect(() => {
    if (canViewUsers) loadUsers();
    else { setUsers([]); setSelected([]); setCreatingUser(false); setEditingUser(false); setLoadingUsers(false); }
  }, [canViewUsers, usersPage, usersPageSize, usersSearch, statusFilter]);

  const selectedUsers = users.filter((user) => selected.includes(user.id));
  const selectedUser = selectedUsers.length === 1 ? selectedUsers[0] : null;
  const pageUsers = users;
  const usersPager = <TablePagination page={usersPage} pageSize={usersPageSize} totalItems={usersTotal} onChange={(next, size) => { setUsersPage(next); setUsersPageSize(size); }} />;
  const allVisibleSelected = pageUsers.length > 0 && pageUsers.every((user) => selected.includes(user.id));

  const confirm = useConfirm();
  async function deleteSelectedUsers() {
    if (deletingUsers || !selectedUsers.length || !(await confirm({ title: `Delete ${selectedUsers.length} user${selectedUsers.length === 1 ? "" : "s"}?`, body: "Records will be retained in the database.", confirmLabel: "Delete", danger: true }))) return;
    setDeletingUsers(true); setUsersError("");
    try {
      const result = await deleteRecords("users", selectedUsers.map((user) => user.uuid));
      setSelected([]); setEditingUser(false); loadUsers();
      if (result.deleted) setNotice(`${result.deleted} user(s) deleted.`);
      if (result.errors.length) toast.error(`${result.errors.length} deletion${result.errors.length === 1 ? "" : "s"} failed`, result.errors[0]);
    } finally { setDeletingUsers(false); }
  }

  function toggleUser(id: number, checked: boolean) {
    setSelected((current) => checked ? [...current, id] : current.filter((item) => item !== id));
    setDetailTab("Overview");
  }

  function toggleAll(checked: boolean) {
    const ids = pageUsers.map((user) => user.id);
    setSelected((current) => checked ? [...new Set([...current, ...ids])] : current.filter((id) => !ids.includes(id)));
  }

  // Saves the new status for each selected user, after confirming; your own account is never disabled here.
  async function setSelectedStatus(status: UserStatus) {
    const activating = status === "Active";
    const targets = selectedUsers.filter((user) => user.status !== status && (activating || user.uuid !== currentUser?.user_uuid));
    if (!targets.length) { toast.info(activating ? "The selected users are already active." : "There is nobody to disable: you can't disable your own account here."); return; }
    const names = targets.length === 1 ? targets[0].username : `${targets.length} users`;
    const saved: string[] = [];
    const confirmed = await confirm({
      title: `${activating ? "Activate" : "Disable"} ${names}?`,
      body: activating ? `${names} will be able to sign in again.` : `${names} will not be able to sign in until activated again.`,
      confirmLabel: activating ? "Activate" : "Disable", busyLabel: "Saving…", danger: !activating,
      action: async () => {
        try {
          for (const user of targets) {
            if (saved.includes(user.uuid)) continue;
            await updateUser(user.uuid, { username: user.username, first_name: user.firstName || null, middle_name: user.middleName || null, last_name: user.lastName || null, email: user.email, phone_number: user.phoneNumber || null, gender: user.gender || null, status: activating ? "active" : "inactive", is_active: activating, updated_by: currentUser?.username ?? "portal" });
            saved.push(user.uuid);
          }
        } catch (cause) {
          throw new Error(`${saved.length} of ${targets.length} saved. ${cause instanceof Error ? cause.message : ""}`.trim());
        } finally { if (saved.length) loadUsers(); }
      },
    });
    if (confirmed) setNotice(`${names} ${activating ? "activated" : "disabled"}.`);
  }

  function action(message: string) {
    toast.info(message);
  }

  function openSection(section: string) {
    if (!canAccess(section)) return;
    setMemberNumber("");
    setActiveSection(section);
    setSectionQuery("");
    setDrawerOpen(false);
    if (window.location.pathname.startsWith("/members/")) window.history.pushState({}, "", "/dashboard");
  }

  // Where you are: Dashboard › section › member. Earlier steps are links back; the dashboard itself shows none.
  const sectionLabel = [...membershipNavigation, ...administrationNavigation].find((item) => (item.section ?? item.label) === activeSection)?.label ?? activeSection;
  const crumbs: { label: string; open?: () => void }[] = [{ label: "Dashboard", open: () => openSection("Dashboard") }];
  if (activeSection !== "Dashboard") crumbs.push({ label: sectionLabel, open: () => openSection(activeSection) });
  if (memberNumber) crumbs.push({ label: memberNumber });
  const breadcrumb = <Breadcrumb noTrailingSlash className="admin-breadcrumb" aria-label="Breadcrumb">{crumbs.map((crumb, index) => {
    const current = index === crumbs.length - 1;
    return <BreadcrumbItem key={crumb.label} isCurrentPage={current}>{current || !crumb.open ? crumb.label : <a href="#" onClick={(event) => { event.preventDefault(); crumb.open?.(); }}>{crumb.label}</a>}</BreadcrumbItem>;
  })}</Breadcrumb>;

  return (
    <AppLayout
      modals={<>
      {resettingPassword && <AccountPasswordModal onClose={() => setResettingPassword(false)} />}
      {canViewUsers ? <>
      <RegistrationModal layout="user" open={creatingUser} onClose={() => setCreatingUser(false)} size="md">{creatingUser && <UserCreatePanel createdBy={currentUser?.username ?? "portal"} onClose={() => setCreatingUser(false)} onCreated={() => { setCreatingUser(false); setNotice("User created successfully."); loadUsers(); }} />}</RegistrationModal>
      <RegistrationModal layout="user" open={editingUser && Boolean(selectedUser)} onClose={() => setEditingUser(false)} size="md">{editingUser && selectedUser && <UserEditPanel key={selectedUser.id} user={selectedUser} canEndSessions={selectedUser.uuid !== currentUser?.user_uuid} updatedBy={currentUser?.username ?? "portal"} onClose={() => setEditingUser(false)} onUpdated={() => { setEditingUser(false); setNotice("User updated successfully."); loadUsers(); }} />}</RegistrationModal>
</> : null}</>}
      sidebar={<>{compact && drawerOpen && <div className="admin-nav-backdrop" aria-hidden="true" onClick={() => setDrawerOpen(false)} />}      <aside className={compact ? `admin-sidebar admin-nav-drawer${drawerOpen ? " open" : ""}` : `admin-sidebar${sidebarOpen ? "" : " collapsed"}`}>
        <nav className="admin-nav" aria-label="Membership"><small className="rail-heading">Membership</small>
          {selectedSystem.navigation.filter((item) => canAccess(item.section ?? item.label)).map((item) => { const Icon = item.icon; const targetSection = item.section ?? item.label; return <div key={item.label}><button title={sidebarOpen ? undefined : item.label} aria-label={item.label} className={targetSection === activeSection ? "active" : ""} onClick={() => { if (["Dashboard", "Members", "Groups", "Organisations", "Schemes", "Policies", "Services", "Administrative costs"].includes(targetSection)) openSection(targetSection); else action(`${item.label} is coming next.`); }}><Icon size={17} /><span className="admin-nav-label">{item.label}</span></button></div>; })}
        </nav>
        {administrationNavigation.slice(0, 3).some(({ label }) => canAccess(label)) && <nav className="admin-nav admin-nav-administration" aria-label="Administration"><small className="rail-heading">Administration</small>
          {administrationNavigation.slice(0, 3).filter(({ label }) => canAccess(label)).map((item) => { const Icon = item.icon; const targetSection = item.section ?? item.label; return <div key={item.label}><button title={sidebarOpen ? undefined : item.label} aria-label={item.label} className={targetSection === activeSection ? "active" : ""} onClick={() => { if (targetSection === "Users" || targetSection === "Audit Logs") openSection(targetSection); else action(`${item.label} is coming next.`); }}><Icon size={17} /><span className="admin-nav-label">{item.label}</span></button></div>; })}
        </nav>}
        <div className="admin-security"><Security size={19} /><span><strong>Secure national system</strong><small>Authorised personnel only</small></span></div>
      </aside></>}
      topbar={        <header className="admin-topbar">
          <div className="admin-topbar-spacer">{sidebarToggle}<div className="admin-topbar-brand"><img className="admin-brand-logo" src={ministryLogo} alt="Ministry of Health Uganda" /><div className="admin-brand-text"><strong>{selectedSystem.name}</strong><small>{selectedSystem.description}</small></div></div></div>
          <div className="admin-account">
            <button className="admin-account-button" aria-label={`${accountName}, ${primaryRole}. Account options`} aria-haspopup="menu" popoverTarget="account-options">
              <span className="admin-avatar" aria-hidden="true">{accountInitials}</span>
              <span className="admin-account-details"><strong>{accountName}</strong><small>{primaryRole}</small></span>
              <ChevronDown size={16} aria-hidden="true" />
            </button>
            <div id="account-options" popover="auto" className="account-popover" role="menu" aria-label="Your account">
              <div className="account-popover-profile"><div className="admin-avatar" aria-hidden="true">{accountInitials}</div><div><strong>{accountFullName}</strong><small>{primaryRole}</small></div></div>
              <button role="menuitem" onClick={() => { document.getElementById("account-options")?.hidePopover(); setResettingPassword(true); }}><Password size={16} />Reset password</button>
              <button role="menuitem" className="account-signout" onClick={() => { void logout().finally(() => window.location.assign("/")); }}><Logout size={16} />Log out</button>
            </div>
          </div>
        </header>}
    >

        {crumbs.length > 1 && breadcrumb}
        {memberNumber ? <MemberDashboardPage memberNumber={memberNumber} createdBy={currentUser?.username ?? "portal"} embedded /> : activeSection === "Dashboard" ? <DashboardPage key={String(canAdminister)} canAdminister={canAdminister} accountName={accountName} onNavigate={openSection} /> : activeSection === "Administrative costs" ? <AdministrativeCosts searchQuery={sectionQuery} onSearchChange={setSectionQuery} /> : activeSection === "Services" ? <ProviderServices searchQuery={sectionQuery} onSearchChange={setSectionQuery} /> : activeSection === "Audit Logs" ? <AuditLogs searchQuery={sectionQuery} onSearchChange={setSectionQuery} /> : activeSection === "Operations" ? <div className="admin-content operations-page-layout"><section className="users-pane"><OperationsConsole key={String(canAdminister)} canAdminister={canAdminister} searchQuery={sectionQuery} onSearchChange={setSectionQuery} /></section><aside className="context-panel open"><div className="context-empty"><div><Code size={35} /></div><h2>Operations console</h2><p>Select an endpoint to prepare and execute an authenticated transaction.</p></div></aside></div> : ["Members", "Groups", "Organisations", "Schemes", "Policies", "Locations"].includes(activeSection) ? <ResourceBrowser resource={activeSection as "Members" | "Groups" | "Organisations" | "Schemes" | "Policies" | "Locations"} onOpenOperations={() => openSection("Operations")} onOpenMember={(selectedMemberNumber) => { setMemberNumber(selectedMemberNumber); setActiveSection("Members"); window.history.pushState({}, "", `/members/${encodeURIComponent(selectedMemberNumber)}`); }} createdBy={currentUser?.username ?? "portal"} createdByID={currentUser?.user_id ?? 0} searchQuery={sectionQuery} onSearchChange={setSectionQuery} /> : <div className="admin-content">
          <section className="users-pane">
            {!canViewUsers ? <div className="restricted-landing"><Security size={36} /><p className="eyebrow">CBHF administration</p><h1>Welcome, {accountName}</h1><p>Your {primaryRole} account is ready. The navigation only shows areas permitted for your assigned role. Contact a system administrator if you need additional access.</p></div> : <>
            <PageHeading>
              <div><h1>Users</h1><p>{sectionDescriptions.Users}</p></div>
              <div className="users-heading-actions">
                <TableSearch id="users-search" label="Search users" value={sectionQuery} onChange={setSectionQuery} />
                <div className="filter-control"><Filter size={16} /><Select id="status-filter" labelText="Status filter" hideLabel value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)} size="md"><SelectItem value="all" text="Filter" /><SelectItem value="active" text="Active" /><SelectItem value="inactive" text="Inactive" /></Select></div>
                {canCreateUsers && <Button className="diagram-primary-action" kind="primary" renderIcon={Add} size="md" onClick={() => setCreatingUser(true)}>Add user</Button>}
              </div>
            </PageHeading>

            {usersError && <InlineNotification className="admin-notice" kind="error" lowContrast title="Could not load users" subtitle={usersError} onClose={() => setUsersError("")} />}

            {selected.length > 0 && <div className="selection-toolbar user-actions-bar">
              <strong>{selected.length} user{selected.length > 1 ? "s" : ""} selected</strong>
              {selected.length === 1 && canUpdateUsers && <Button kind="ghost" size="sm" renderIcon={Edit} onClick={() => setEditingUser(true)}>Edit</Button>}
              {canDisableUsers && <Button kind="ghost" size="sm" renderIcon={selectedUsers.every((user) => user.status === "Inactive") ? Security : Locked} onClick={() => setSelectedStatus(selectedUsers.every((user) => user.status === "Inactive") ? "Active" : "Inactive")}>{selectedUsers.every((user) => user.status === "Inactive") ? "Activate" : "Disable"}</Button>}
              {selected.length === 1 && canUpdateUsers && <Button kind="ghost" size="sm" renderIcon={Password} onClick={() => action(`Password reset instructions sent to ${selectedUser?.email}.`)}>Reset password</Button>}
              {selected.length === 1 && canManageRoles && <Button kind="ghost" size="sm" renderIcon={UserRole} onClick={() => setDetailTab("Roles")}>Manage roles</Button>}
              {/* Delete is disabled for now. */}
              {/* <Button kind="danger--ghost" size="sm" renderIcon={TrashCan} disabled={deletingUsers} onClick={() => void deleteSelectedUsers()}>{deletingUsers ? "Deleting…" : "Delete"}</Button> */}
              <button className="toolbar-close" aria-label="Clear selection" onClick={() => setSelected([])}>×</button>

            </div>}

            <div className="users-table-wrap">
              <table className="users-table">
                <thead><tr><th>{/* Select all is hidden: no action follows it. */}{/* <Checkbox id="user-toolbar-select-all" labelText={allVisibleSelected ? "Unselect all" : "Select all"} hideLabel checked={allVisibleSelected} onChange={(_, data) => toggleAll(data.checked)} /> */}</th><th>Full name</th><th>Username</th><th>Email</th><th>Role</th><th>Status</th><th>Last login</th></tr></thead>
                <tbody>{pageUsers.map((user) => <tr key={user.id} className={selected.includes(user.id) ? "selected" : ""} onClick={() => toggleUser(user.id, !selected.includes(user.id))}>
                  <td onClick={(event) => event.stopPropagation()}><Checkbox id={`user-${user.id}`} labelText={`Select ${user.name}`} hideLabel checked={selected.includes(user.id)} onChange={(_, data) => toggleUser(user.id, data.checked)} /></td>
                  <td title={user.name}>{user.name}</td><td title={user.username}>{user.username}</td><td title={user.email}>{user.email}</td><td title={user.role}>{user.role}</td>
                  <td><span className={`status ${user.status.toLowerCase()}`}>{user.status}</span></td><td>{user.lastLogin}</td>
                </tr>)}</tbody>
              </table>
              {loadingUsers && <div className="empty-table">Loading users from the database…</div>}
              {!loadingUsers && users.length === 0 && <div className="empty-table">No users match your search and filters.</div>}
            </div>

            <div className="table-pager">{usersPager}</div>
            </>}
          </section>

          <aside className={`context-panel${selectedUser ? " open" : ""}`} aria-hidden={!selectedUser}>
            {selectedUser ? <>
              <header><h2>{selectedUser.name}</h2><button aria-label="Close details" onClick={() => setSelected([])}>×</button></header>
              <div className="user-summary"><span>{selectedUser.initials}</span><div><strong>{selectedUser.name}</strong><small className={`status ${selectedUser.status.toLowerCase()}`}>{selectedUser.status}</small><small>{selectedUser.role}</small></div></div>
              <div className="detail-tabs">{["Overview", "Roles", "Activity", "Details"].map((tab) => <button key={tab} className={detailTab === tab ? "active" : ""} onClick={() => setDetailTab(tab)}>{tab}</button>)}</div>
              {detailTab === "Overview" && <dl className="user-details"><div><dt>Email</dt><dd>{selectedUser.email}</dd></div><div><dt>Last login</dt><dd>{selectedUser.lastLogin}</dd></div><div><dt>Organisation</dt><dd>{selectedUser.organisation}</dd></div><div><dt>Account created</dt><dd>{selectedUser.created}</dd></div></dl>}
              {detailTab === "Roles" && <div className="detail-message"><UserRole size={24} /><strong>{selectedUser.role}</strong><p>Primary role assigned through {selectedUser.organisation}.</p></div>}
              {detailTab === "Activity" && <div className="detail-message"><Edit size={24} /><strong>Recent activity</strong><p>Last signed in on {selectedUser.lastLogin}.</p></div>}
              {detailTab === "Details" && <div className="detail-message"><UserMultiple size={24} /><strong>Account details</strong><p>Username: {selectedUser.username}<br />Status: {selectedUser.status}</p></div>}
              {canUpdateUsers && <Button kind="tertiary" size="sm" renderIcon={Edit} onClick={() => setEditingUser(true)}>Edit user</Button>}
            </> : <div className="context-empty"><div><UserMultiple size={35} /></div><h2>{selected.length > 1 ? `${selected.length} users selected` : "No user selected"}</h2><p>{selected.length > 1 ? "Choose an action from the toolbar." : "Select a user to view details and available actions."}</p></div>}
          </aside>
        </div>}
      </AppLayout>
  );
}
