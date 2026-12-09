import { TableSearch } from "../layout/ListPage";
import { useConfirm } from "../layout/AppLayout";
import { useMemo, useState } from "react";
import { Button, InlineNotification, TextArea, TextInput } from "@carbon/react";
import { ArrowRight, Checkmark, Code, Renew } from "@carbon/icons-react";
import { deletableResources } from "../../api/delete";
import { requestJSON } from "../../api/client";
import { checkRequestBody } from "../../validation";

type Endpoint = {
  method: "GET" | "POST" | "PUT" | "DELETE";
  adminOnly?: boolean;
  path: string;
  name: string;
  group: string;
  description: string;
  body?: Record<string, unknown>;
};

const allEndpoints: Endpoint[] = [
  ...deletableResources.map((resource): Endpoint => ({ method: "DELETE", path: `/api/v1/${resource}/${resource === "users" ? "USER_UUID" : "1"}`, name: `Delete ${resource}`, group: "Delete records", description: "Delete the selected record while retaining it in the database. Enter its ID in the request path.", adminOnly: !["members", "groups", "group-members", "policy-members", "encounters", "service-utilizations"].includes(resource) })),
  { method: "GET", path: "/health", name: "Health check", group: "System", description: "Check whether the API is running." },
  { method: "GET", path: "/api/v1/status", name: "System status", group: "System", description: "Read the application and database status." },
  { method: "GET", path: "/api/v1/auth/me", name: "Current user", group: "Authentication", description: "Inspect the authenticated user and assigned roles." },
  { method: "POST", path: "/api/v1/auth/login", name: "Log in", group: "Authentication", description: "Create a new authenticated session.", body: { identifier: "username", password: "password" } },
  { method: "GET", path: "/api/v1/locations", name: "List locations", group: "Locations", description: "Retrieve the administrative location hierarchy." },
  { method: "GET", path: "/api/v1/organisations", name: "List organisations", group: "Organisations", description: "Retrieve organisations stored in the CBHF database." },
  { method: "GET", path: "/api/v1/organisation-types", name: "List organisation types", group: "Organisations", description: "Retrieve organisation types available for registration." },
  { method: "POST", path: "/api/v1/organisations", name: "Register organisation", group: "Organisations", description: "Register a new organisation.", body: { code: "ORG-001", name: "Example Organisation", type_id: 1, parent: null, location: null, registration_number: null, tax_identification_number: null, phone_number: "0700000000", email: "organisation@example.org", registration_date: "2026-08-17", created_by: "portal" } },
  { method: "GET", path: "/api/v1/schemes", name: "List schemes", group: "Schemes", description: "Retrieve schemes and their organisations." },
  { method: "POST", path: "/api/v1/schemes", name: "Register scheme", group: "Schemes", description: "Register a scheme under an organisation.", body: { scheme_code: "SCH-001", name: "Example Scheme", scheme_type: "COMMUNITY", description: null, registration_number: null, start_date: "2026-08-18", end_date: null, status: "ACTIVE", is_active: true, created_by: 1, organisation_id: 1 } },
  { method: "GET", path: "/api/v1/policies", name: "List packages", group: "Packages", description: "Retrieve packages and their schemes." },
  { method: "GET", path: "/api/v1/policies/1", name: "Get package", group: "Packages", description: "Retrieve one package by its numeric ID." },
  { method: "POST", path: "/api/v1/policies", name: "Create package", group: "Packages", description: "Create a package under a scheme.", body: { policy_code: "PKG-001", name: "Example package", description: null, scheme_id: 1, effective_date: "2026-08-18", expiry_date: "2027-08-17", status: "ACTIVE", created_by: "portal" } },
  { method: "GET", path: "/api/v1/relationship-types", name: "List relationship types", group: "Package enrollment", description: "Retrieve active relationship types for dependent enrollment." },
  { method: "POST", path: "/api/v1/policy-members", name: "Enroll package member", group: "Package enrollment", description: "Enroll a selected member into a package.", body: { member_id: 1, policy_id: 1, relationship_type: null, is_principal: true, effective_date: "2026-08-18", expiry_date: null, status: "active", created_by: "portal" } },
  { method: "GET", path: "/api/v1/members/1/policy-enrollments", name: "List member enrollments", group: "Package enrollment", description: "Retrieve a member's package enrollments." },
  { method: "PUT", path: "/api/v1/policy-members/1", name: "Update member enrollment", group: "Package enrollment", description: "Update an existing member package enrollment.", body: { policy_id: 1, relationship_type: null, principal_policy_member_id: null, is_principal: true, effective_date: "2026-08-18", expiry_date: null, status: "active", updated_by: "portal" } },
  { method: "GET", path: "/api/v1/users", name: "List users", group: "Users", description: "Retrieve users stored in the CBHF database." },
  { method: "POST", path: "/api/v1/users", name: "Create user", group: "Users", description: "Create a system user and assign their primary role.", body: { username: "new.user", password: "ChangeMe123!", first_name: "New", last_name: "User", email: "new.user@example.org", status: "active", is_active: true, created_by: "portal", role_name: "Scheme User", is_primary: true } },
  { method: "GET", path: "/api/v1/members", name: "List members", group: "Members", description: "Search and list enrolled CBHF members." },
  { method: "GET", path: "/api/v1/members/1", name: "Get member", group: "Members", description: "Retrieve a member by numeric ID." },
  { method: "POST", path: "/api/v1/members", name: "Register member", group: "Members", description: "Register a new CBHF member.", body: { number: "CBHI-0001", first_name: "Jane", last_name: "Doe", gender: "female", date_of_birth: "1990-01-01", primary_phone_number: "0700000000", status: "active", is_current: true, created_by: "portal", address: { country: "Uganda", district: "Kampala", address_type_code: "RESIDENTIAL", is_primary: true, status: "active", effective_start_date: "2026-08-17T00:00:00Z" } } },
  { method: "GET", path: "/api/v1/group-types", name: "List group types", group: "Groups", description: "Retrieve available community group types." },
  { method: "GET", path: "/api/v1/groups", name: "List groups", group: "Groups", description: "Retrieve registered community insurance groups." },
  { method: "POST", path: "/api/v1/group-types", name: "Create group type", group: "Groups", description: "Create a category for community groups.", body: { type_code: "COMMUNITY", type_name: "Community Association", description: "Community-managed health insurance group", status: "active", created_by: "portal" } },
  { method: "POST", path: "/api/v1/groups", name: "Register group", group: "Groups", description: "Register a new CBHF community group.", body: { group_name: "Example Community Group", total_members: 20, male_members: 8, female_members: 12, group_type: "Community Association", status: "active", created_by: "portal", is_current: true, address: { country: "Uganda", district: "Kampala", is_primary: true, status: "active", effective_start_date: "2026-08-17T00:00:00Z" }, members: [] } },
  { method: "POST", path: "/api/v1/group-members", name: "Assign group member", group: "Groups", description: "Assign an existing member to a registered group.", body: { group_number: "GRP-0001", member_number: "CBHI-0001", member_role: "member", join_date: "2026-08-17", is_current: true, created_by: "portal" } },
];

export function OperationsConsole({ searchQuery, onSearchChange, canAdminister = false }: { searchQuery: string; onSearchChange: (value: string) => void; canAdminister?: boolean }) {
  const endpoints = useMemo(() => allEndpoints.filter((endpoint) => canAdminister || (!endpoint.adminOnly && !["Schemes", "Packages", "Services", "Users"].includes(endpoint.group))), [canAdminister]);
  const [selectedIndex, setSelectedIndex] = useState(1);
  const selected = endpoints[selectedIndex];
  const [path, setPath] = useState(selected.path);
  const [body, setBody] = useState(selected.body ? JSON.stringify(selected.body, null, 2) : "");
  const [response, setResponse] = useState("");
  const [status, setStatus] = useState<number | null>(null);
  const [error, setError] = useState("");
  const [running, setRunning] = useState(false);

  const groups = useMemo(() => [...new Set(endpoints.map((endpoint) => endpoint.group))], [endpoints]);
  const matchingEndpoints = useMemo(() => endpoints.map((endpoint, index) => ({ endpoint, index })).filter(({ endpoint }) => `${endpoint.method} ${endpoint.path} ${endpoint.name} ${endpoint.group} ${endpoint.description}`.toLowerCase().includes(searchQuery.toLowerCase())), [searchQuery, endpoints]);

  function chooseEndpoint(index: number) {
    const endpoint = endpoints[index];
    setSelectedIndex(index);
    setPath(endpoint.path);
    setBody(endpoint.body ? JSON.stringify(endpoint.body, null, 2) : "");
    setResponse("");
    setStatus(null);
    setError("");
  }

  const confirm = useConfirm();
  async function execute() {
    if (selected.method === "DELETE" && !(await confirm({ title: "Delete this record?", body: "It will be retained in the database.", confirmLabel: "Delete", danger: true }))) return;
    setRunning(true);
    setError("");
    setResponse("");
    setStatus(null);
    try {
      let parsedBody: unknown;
      if (selected.method === "POST" || selected.method === "PUT") {
        try { parsedBody = JSON.parse(body); } catch { throw new Error("The request body is not valid JSON."); }
        // Same phone, email and National ID rules as the registration forms.
        const checked = checkRequestBody(parsedBody);
        if (checked.errors.length > 0) throw new Error(checked.errors.join(" "));
        parsedBody = checked.body;
      }
      const result = await requestJSON<unknown>(path, selected.method === "POST" || selected.method === "PUT" ? {
        method: selected.method,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(parsedBody),
      } : { method: selected.method });
      setStatus(result.status);
      setResponse(JSON.stringify(result.data, null, 2));
    } catch (cause) {
      setStatus(null);
      setError(cause instanceof Error ? cause.message : "The transaction failed.");
    } finally {
      setRunning(false);
    }
  }

  return <div className="operations-console">
    <header className="operations-heading"><div><p className="eyebrow">Authenticated API</p><h1>Operations</h1><p>Run supported CBHF transactions using your current session.</p></div><div className="users-heading-actions"><TableSearch id="operations-search" label="Search operations" value={searchQuery} onChange={onSearchChange} /><span><Code size={18} />{endpoints.length} endpoints</span></div></header>
    <div className="operations-layout">
      <aside className="endpoint-catalog" aria-label="Available endpoints">
        {groups.map((group) => matchingEndpoints.some(({ endpoint }) => endpoint.group === group) && <section key={group}><h2>{group}</h2>{matchingEndpoints.map(({ endpoint, index }) => endpoint.group === group && <button key={`${endpoint.method}-${endpoint.path}`} className={selectedIndex === index ? "active" : ""} onClick={() => chooseEndpoint(index)}><b className={endpoint.method.toLowerCase()}>{endpoint.method}</b><span><strong>{endpoint.name}</strong><small>{endpoint.path}</small></span></button>)}</section>)}
        {matchingEndpoints.length === 0 && <div className="endpoint-empty">No operations match your search.</div>}
      </aside>
      <section className="transaction-panel">
        <header><div><span className={`method ${selected.method.toLowerCase()}`}>{selected.method}</span><h2>{selected.name}</h2></div><p>{selected.description}</p></header>
        <TextInput id="operation-path" labelText="Request path" value={path} onChange={(event) => setPath(event.target.value)} />
        {(selected.method === "POST" || selected.method === "PUT") && <TextArea id="operation-body" labelText="JSON request body" rows={12} value={body} onChange={(event) => setBody(event.target.value)} />}
        <Button className="execute-button" renderIcon={running ? Renew : ArrowRight} disabled={running || !path} onClick={execute}>{running ? "Running transaction…" : "Run transaction"}</Button>
        {error && <InlineNotification kind="error" lowContrast title="Transaction failed" subtitle={error} onClose={() => setError("")} />}
        {(response || status) && <div className="operation-response"><header><span><Checkmark size={16} />Request completed</span>{status && <b>HTTP {status}</b>}</header><pre>{response}</pre></div>}
      </section>
    </div>
  </div>;
}
