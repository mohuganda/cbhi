import { AccountPasswordModal } from "../components/admin/AccountPasswordModal";
import ministryLogo from "../assets/logo.png";
import { AdministrativeCosts } from "../components/admin/AdministrativeCosts";
import { canAccessSection, isSchemeAdministrator } from "../utils/permissions";
import { PageHeading } from "../components/layout/ListPage";
import { AppLayout } from "../components/layout/AppLayout";
import { RegistrationModal } from "../components/layout/Registration";
import { ProviderServices } from "../components/admin/ProviderServices";
import { useState } from "react";
import { Button, InlineNotification } from "@carbon/react";
import {
  Add, ChevronDown, Code, Dashboard, Edit, Folder, Group, Hospital, Location,
  Logout, Menu, Password, Security,
  Settings, UserMultiple, UserRole, Plan,
} from "@carbon/icons-react";
import type { AuthUser } from "../api/auth";
import { OperationsConsole } from "../components/admin/OperationsConsole";
import { ResourceBrowser } from "../components/admin/ResourceBrowser";
import { UserCreatePanel } from "../components/admin/UserCreatePanel";
import { DashboardPage } from "../components/reports/DashboardPage";
import { MemberDashboardPage } from "./MemberDashboardPage";

type NavigationItem = { label: string; section?: string; icon: typeof Dashboard; tree?: "root" | "child" | "grandchild"; systemParent?: boolean; systemChild?: boolean };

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
  { label: "System Config", icon: Settings, systemParent: true },
  { label: "Operations", icon: Code, systemChild: true },
  { label: "Audit Logs", icon: Edit, systemChild: true },
  { label: "Locations", icon: Location, systemChild: true },
  { label: "Security", icon: Security, systemChild: true },
  { label: "Integrations", icon: Dashboard, systemChild: true },
];

type AdminUsersPageProps = { currentUser: AuthUser | null; initialSection?: string; initialMemberNumber?: string };

export function AdminUsersPage({ currentUser, initialSection = "Dashboard", initialMemberNumber }: AdminUsersPageProps) {
  const [sectionQuery, setSectionQuery] = useState("");
  const [notice, setNotice] = useState("");
  const [creatingUser, setCreatingUser] = useState(false);
  const [requestedSection, setActiveSection] = useState(initialSection);
  const [memberNumber, setMemberNumber] = useState(initialMemberNumber ?? "");
  const [resettingPassword, setResettingPassword] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(() => { try { return localStorage.getItem("cbhi.sidebar") !== "closed"; } catch { return true; } });
  const toggleSidebar = () => setSidebarOpen((open) => { try { localStorage.setItem("cbhi.sidebar", open ? "closed" : "open"); } catch { /* storage unavailable */ } return !open; });
  const selectedSystem = systems[0];
  const sidebarToggle = <button type="button" className="admin-sidebar-toggle" aria-label={sidebarOpen ? "Collapse side navigation" : "Expand side navigation"} title={sidebarOpen ? "Collapse side navigation" : "Expand side navigation"} aria-expanded={sidebarOpen} onClick={toggleSidebar}><Menu size={20} /></button>;
  const roles = currentUser?.roles?.length ? currentUser.roles : [];
  const canAdminister = isSchemeAdministrator(roles);
  const activeSection = canAccessSection(requestedSection, roles) ? requestedSection : "Dashboard";
  const accountName = currentUser?.username ?? "Authenticated user";
  const accountFullName = [currentUser?.first_name, currentUser?.last_name].filter((part) => part?.trim()).join(" ") || accountName;
  const accountInitials = accountName.split(/[._\s-]+/).map((part) => part[0]).join("").slice(0, 2).toUpperCase() || "SA";
  const primaryRole = roles[0] ?? "No role assigned";

  function action(message: string) {
    setNotice(message);
  }

  function openSection(section: string) {
    if (!canAccessSection(section, roles)) return;
    setMemberNumber("");
    setActiveSection(section);
    setSectionQuery("");
    if (window.location.pathname.startsWith("/members/")) window.history.pushState({}, "", "/dashboard");
  }

  return (
    <AppLayout
      modals={<>
      {resettingPassword && <AccountPasswordModal onClose={() => setResettingPassword(false)} />}
      {canAdminister && (
      <RegistrationModal layout="user" open={creatingUser} onClose={() => setCreatingUser(false)} size="md"><UserCreatePanel createdBy={currentUser?.username ?? "portal"} onClose={() => setCreatingUser(false)} onCreated={() => { setCreatingUser(false); setNotice("User created successfully."); }} /></RegistrationModal>
      )}</>}
      sidebar={      <aside className={`admin-sidebar${sidebarOpen ? "" : " collapsed"}`}>
        <div className="admin-brand">{!sidebarOpen && sidebarToggle}<img className="admin-brand-logo" src={ministryLogo} alt="Ministry of Health Uganda" /><div className="admin-brand-text"><strong>{selectedSystem.name}</strong><small>{selectedSystem.description}</small></div></div>
        <nav className="admin-nav" aria-label="Membership"><small className="rail-heading">Membership</small>
          {selectedSystem.navigation.filter((item) => canAccessSection(item.section ?? item.label, roles)).map((item) => { const Icon = item.icon; const targetSection = item.section ?? item.label; return <div key={item.label}><button title={sidebarOpen ? undefined : item.label} aria-label={item.label} className={targetSection === activeSection ? "active" : ""} onClick={() => { if (["Dashboard", "Members", "Groups", "Organisations", "Schemes", "Policies", "Services", "Administrative costs"].includes(targetSection)) openSection(targetSection); else action(`${item.label} is coming next.`); }}><Icon size={17} /><span className="admin-nav-label">{item.label}</span></button></div>; })}
        </nav>
        {administrationNavigation.slice(0, 2).some(({ label }) => canAccessSection(label, roles)) && <nav className="admin-nav admin-nav-administration" aria-label="Administration"><small className="rail-heading">Administration</small>
          {administrationNavigation.slice(0, 2).filter(({ label }) => canAccessSection(label, roles)).map((item) => { const Icon = item.icon; const targetSection = item.section ?? item.label; return <div key={item.label}><button title={sidebarOpen ? undefined : item.label} aria-label={item.label} className={targetSection === activeSection ? "active" : ""} onClick={() => { if (targetSection === "Users") openSection("Users"); else action(`${item.label} is coming next.`); }}><Icon size={17} /><span className="admin-nav-label">{item.label}</span></button></div>; })}
        </nav>}
        <div className="admin-security"><Security size={19} /><span><strong>Secure national system</strong><small>Authorised personnel only</small></span></div>
      </aside>

}
      topbar={        <header className="admin-topbar">
          <div className="admin-topbar-spacer">{sidebarOpen && sidebarToggle}{!sidebarOpen && <div className="admin-topbar-brand"><img className="admin-brand-logo" src={ministryLogo} alt="Ministry of Health Uganda" /><div className="admin-brand-text"><strong>{selectedSystem.name}</strong><small>{selectedSystem.description}</small></div></div>}</div>
          <div className="admin-account">
            <button className="admin-account-button" aria-label={`${accountName}, ${primaryRole}. Account options`} aria-haspopup="menu" popoverTarget="account-options">
              <span className="admin-avatar" aria-hidden="true">{accountInitials}</span>
              <span className="admin-account-details"><strong>{accountName}</strong><small>{primaryRole}</small></span>
              <ChevronDown size={16} aria-hidden="true" />
            </button>
            <div id="account-options" popover="auto" className="account-popover" role="menu" aria-label="Your account">
              <div className="account-popover-profile"><div className="admin-avatar" aria-hidden="true">{accountInitials}</div><div><strong>{accountFullName}</strong><small>{primaryRole}</small></div></div>
              <button role="menuitem" onClick={() => { document.getElementById("account-options")?.hidePopover(); setResettingPassword(true); }}><Password size={16} />Reset password</button>
              <button role="menuitem" className="account-signout" onClick={() => { localStorage.removeItem("cbhi_access_token"); localStorage.removeItem("cbhi_user"); sessionStorage.removeItem("cbhi_access_token"); sessionStorage.removeItem("cbhi_user"); window.location.assign("/"); }}><Logout size={16} />Log out</button>
            </div>
          </div>
        </header>}
    >

        {memberNumber ? <MemberDashboardPage memberNumber={memberNumber} createdBy={currentUser?.username ?? "portal"} embedded onBack={() => openSection("Members")} /> : activeSection === "Dashboard" ? <DashboardPage key={String(canAdminister)} canAdminister={canAdminister} accountName={accountName} onNavigate={openSection} /> : activeSection === "Administrative costs" ? <AdministrativeCosts searchQuery={sectionQuery} onSearchChange={setSectionQuery} /> : activeSection === "Services" ? <ProviderServices searchQuery={sectionQuery} onSearchChange={setSectionQuery} /> : activeSection === "Operations" ? <div className="admin-content operations-page-layout"><section className="users-pane"><OperationsConsole key={String(canAdminister)} canAdminister={canAdminister} searchQuery={sectionQuery} onSearchChange={setSectionQuery} /></section><aside className="context-panel open"><div className="context-empty"><div><Code size={35} /></div><h2>Operations console</h2><p>Select an endpoint to prepare and execute an authenticated transaction.</p></div></aside></div> : ["Members", "Groups", "Organisations", "Schemes", "Policies", "Locations"].includes(activeSection) ? <ResourceBrowser resource={activeSection as "Members" | "Groups" | "Organisations" | "Schemes" | "Policies" | "Locations"} onOpenOperations={() => openSection("Operations")} onOpenMember={(selectedMemberNumber) => { setMemberNumber(selectedMemberNumber); setActiveSection("Members"); window.history.pushState({}, "", `/members/${encodeURIComponent(selectedMemberNumber)}`); }} createdBy={currentUser?.username ?? "portal"} createdByID={currentUser?.user_id ?? 0} searchQuery={sectionQuery} onSearchChange={setSectionQuery} /> : activeSection === "Users" && canAdminister ? <div className="admin-content">
          <section className="users-pane">
            <PageHeading>
              <div><h1>Users</h1><p>Register system users</p></div>
              <Button className="diagram-primary-action" kind="primary" renderIcon={Add} size="md" onClick={() => setCreatingUser(true)}>Add user</Button>
            </PageHeading>
            {notice && <InlineNotification className="admin-notice" kind="success" lowContrast title={notice} onClose={() => setNotice("")} />}
          </section>
        </div> : null}
      </AppLayout>
  );
}
