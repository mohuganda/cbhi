import { financialLedgerCSV, ledgerLines } from "../src/components/admin/financialRecordsCSV";
import { AdministrativeCosts, FinancialCostForm } from "../src/components/admin/AdministrativeCosts";
import { GroupMembershipFields, autoFillGroupCounts, readGroupMembershipCounts } from "../src/components/admin/GroupMembershipFields";
import { GroupCreatePanel } from "../src/components/admin/GroupCreatePanel";
import { GroupEditPanel } from "../src/components/admin/GroupEditPanel";
import { AdminUsersPage } from "../src/pages/AdminUsersPage";
import './dashboard.test';
import './coPayments.test';
import './premiumPayments.test';
import './permissions.test';
import './validation.test';
import './dependants.test';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { logout } from "../src/api/auth";
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { DashboardPage, DemographicsChart, FinancialSummary } from '../src/components/reports/DashboardPage';
import { AppLayout } from '../src/components/layout/AppLayout';
import { FormSection, FormNavigation, RegistrationHeader, RegistrationForm, FormActions } from '../src/components/layout/Registration';
import { ListPage, PageHeading } from '../src/components/layout/ListPage';
const h = React.createElement;
test('application shell keeps navigation and content in a consistent order', () => {
 const html = renderToStaticMarkup(h(AppLayout, { switcher: 'SWITCHER', sidebar: 'SIDEBAR', topbar: 'TOPBAR', administration: 'ADMIN' }, 'CONTENT'));
 assert.match(html, /class="admin-shell"/);
 assert.match(html, /class="admin-workspace"/);
 const order = ['SWITCHER','SIDEBAR','TOPBAR','CONTENT','ADMIN'].map(s => html.indexOf(s));
 assert.deepEqual(order, [...order].sort((a,b)=>a-b));
});
test('registration sections preserve anchors and field names', () => {
 const html = renderToStaticMarkup(h(RegistrationForm, { className: 'entity-registration-form' }, h(FormSection, { id: 'cost', title: 'Cost', icon: h('span', null, 'icon') }, h('input', { name: 'service_cost', defaultValue: '100' })), h(FormActions, null, h('button', { type: 'submit' }, 'Save'))));
 assert.match(html, /member-registration-form entity-registration-form/);
 assert.match(html, /id="cost"/);
 assert.match(html, /name="service_cost"/);
 assert.match(html, /member-form-actions/);
 assert.equal((html.match(/<form\b/g)||[]).length,1);
});
test('navigation links match sections and current selection', () => {
 const html = renderToStaticMarkup(h(FormNavigation, { steps: [['cost','Cost'],['dates','Dates']], activeSection: 'dates', onSelect: ()=>{}, label: 'Service sections' }));
 assert.match(html, /href="#cost"/);
 assert.match(html, /class="active" href="#dates"/);
});
test('header disables closing while saving', () => {
 const html = renderToStaticMarkup(h(RegistrationHeader, { eyebrow: 'Services', title: 'Add service', description: 'Details', busy: true, onClose: ()=>{} }));
 assert.match(html, /disabled/);
 assert.match(html, /member-form-header/);
});
test('list pages share existing CSS hooks', () => {
 const html = renderToStaticMarkup(h(ListPage, null, h(PageHeading, null, h('h1', null, 'Services'))));
 assert.match(html, /resource-browser/);
 assert.match(html, /users-heading/);
});

test('dashboard overview renders remaining panels without removed sections or sample totals', () => {
 const html = renderToStaticMarkup(h(DashboardPage, { accountName: 'reporter', onNavigate: () => {} }));
 assert.equal((html.match(/class="performance-stat tone-/g)||[]).length, 6);
 assert.doesNotMatch(html, /Implementing facilities/, "wait for account scope before showing the scope-specific card");
 assert.match(html, /Utilization ratio/);
 for (const title of ['Enrollment trend', 'Member demographics', 'Financial performance']) assert.ok(html.includes(title), title);
 assert.match(html, /Loading demographics/);
 const primary = html.slice(html.indexOf('class="overview-primary"'), html.indexOf('class="overview-bottom"'));
 assert.ok(primary.includes("Enrollment trend") && primary.includes("Member demographics"));
 assert.ok(primary.indexOf("Member demographics") < primary.indexOf("Enrollment trend"));
 assert.doesNotMatch(html, /Enrollment status|overview-donut|conic-gradient|Enrollment by package|Reporting target achievement|Claims|Membership cascade|Quick actions|Utilization overview|Regional enrollment|District enrollment|Facility enrollment|This Month|This Quarter|This Year|<h2>Registered members/);
 assert.doesNotMatch(html, /overview-export|Refresh dashboard/);
 assert.match(html, /aria-busy="true"/);
 for (const label of ["Current Month", "Current Quarter", "Current Year"]) assert.ok(html.includes(label), label);
 assert.doesNotMatch(html, /<strong>0<\/strong>/);
});

test('demographics render a vertical bar chart with breakdown controls and zero age buckets', () => {
 const html = renderToStaticMarkup(h(DemographicsChart, { metrics: [{unit_id:1,registered:2,enrolled:0,active:0,service_users:0,premiums:0,service_costs:0,cohort:0,retained:0,trend:[],demographics:[{dimension:'age',label:'25–29',count:2}]}] }));
 assert.match(html, /aria-label="Demographic breakdown"/);
 assert.match(html, /Age group/);
 assert.match(html, /Gender/);
 assert.match(html, /Education/);
 for (const band of ['0–4','5–9','10–14','15–19','20–24','30–34','35–39','40–44','45–49','50+']) assert.ok(html.includes(`${band}: 0`), band);
 assert.match(html, /25–29: 2/);
 assert.equal((html.match(/<rect /g) || []).length,11);
 assert.doesNotMatch(html, /min-width|demographics-chart-scroll/);
});

test('financial comparison uses a shared scale and handles costs above premiums', () => {
 const html = renderToStaticMarkup(h(FinancialSummary,{premiums:100,costs:200,available:true}));
 assert.match(html, /width:50%/);
 assert.match(html, /width:100%/);
 assert.match(html, /UGX -100/);
 assert.match(html, /200% of premiums/);
 assert.match(html, /financial-total negative/);
 const zero = renderToStaticMarkup(h(FinancialSummary,{premiums:0,costs:0,available:true}));
 assert.doesNotMatch(zero, /NaN|Infinity/);
 assert.match(zero, /No premiums collected/);
 const pending = renderToStaticMarkup(h(FinancialSummary,{premiums:0,costs:0,available:false}));
 assert.doesNotMatch(pending, /UGX 0|financial-comparison/);
});


test('group counts are compact and accept total membership without gender data', () => {
 const html = renderToStaticMarkup(h(GroupMembershipFields,{id:'counts'}));
 assert.match(html,/group-membership-grid/);
 assert.doesNotMatch(html,/other_members/);
 const data = new FormData();
 data.set('total_members','20');
 assert.deepEqual(readGroupMembershipCounts(data),{total_members:20,male_members:null,female_members:null});
 data.set('male_members','8');
 assert.deepEqual(readGroupMembershipCounts(data),{total_members:20,male_members:8,female_members:null});
 data.delete('male_members');
 data.set('female_members','12');
 assert.deepEqual(readGroupMembershipCounts(data),{total_members:20,male_members:null,female_members:12});
 data.set('male_members','8');
 data.set('total_members','19');
 assert.deepEqual(readGroupMembershipCounts(data),{total_members:19,male_members:8,female_members:12});
 data.set('male_members','-1');
 assert.throws(() => readGroupMembershipCounts(data),/whole number/);
});

test('group gender counts auto-fill from the total and vice versa', () => {
 const base = { total_members: '20', male_members: '', female_members: '' };
 // Entering male fills female so the pair sums to the total.
 assert.deepEqual(autoFillGroupCounts({ ...base, male_members: '8' }, 'male_members'), { total_members: '20', male_members: '8', female_members: '12' });
 // Entering female fills male (vice versa).
 assert.deepEqual(autoFillGroupCounts({ ...base, female_members: '5' }, 'female_members'), { total_members: '20', male_members: '15', female_members: '5' });
 // Editing the total fills the single gender count that is already present.
 assert.deepEqual(autoFillGroupCounts({ total_members: '30', male_members: '8', female_members: '' }, 'total_members'), { total_members: '30', male_members: '8', female_members: '22' });
 // No total yet: nothing is derived.
 assert.deepEqual(autoFillGroupCounts({ total_members: '', male_members: '8', female_members: '' }, 'male_members'), { total_members: '', male_members: '8', female_members: '' });
 // A count larger than the total leaves the counterpart untouched.
 assert.deepEqual(autoFillGroupCounts({ total_members: '20', male_members: '25', female_members: '' }, 'male_members'), { total_members: '20', male_members: '25', female_members: '' });
 // A valid auto-filled pair passes form validation.
 const data = new FormData();
 data.set('total_members', '20'); data.set('male_members', '8'); data.set('female_members', '12');
 assert.deepEqual(readGroupMembershipCounts(data), { total_members: 20, male_members: 8, female_members: 12 });
});

test('registration and edit forms include group membership fields', () => {
 const create = renderToStaticMarkup(h(GroupCreatePanel,{createdBy:'admin',onClose:()=>{},onCreated:()=>{}}));
 const edit = renderToStaticMarkup(h(GroupEditPanel,{group:{id:1,group_number:'G1',group_name:'Group',group_type_id:1,status:'active',is_current:true,total_members:20},updatedBy:'admin',onClose:()=>{},onUpdated:()=>{}}));
 for (const html of [create,edit]) for (const key of ['total_members','male_members','female_members']) assert.ok(html.includes(`name="${key}"`),key);
 assert.match(edit,/value="20"/);
});

test('administrative cost popup uses Carbon controls and shared form sections', () => {
 const html = renderToStaticMarkup(h(FinancialCostForm,{onSaved:()=>{},onCancel:()=>{}}));
 for (const text of ['Additional Revenue and Administrative Costs','Reporting Period','>Administrative costs entry 1</legend>','type="month"','name="month"','name="cost-amount-0"','inputMode="decimal"','Save report','Cancel','name="cost-type-0"','name="hr_cost"','Additional Revenue information','Add revenue entry','Add Administrative Cost entry','Remove cost entry','member-form-section','member-section-grid','cds--form']) assert.ok(html.includes(text),text);
 for (const name of ['type-0','category-0','source-0','revenue-amount-0']) assert.ok(!html.includes(`name="${name}"`));
 assert.ok(!html.includes('utilisation_cost'));
 assert.ok(!html.includes('name="period_date"'));
 for (const type of ['Airtime','Transport','Mobilization']) assert.ok(html.includes(type));
});

test('financial form omits registry information and the entire scheme section', () => {
 const html = renderToStaticMarkup(h(FinancialCostForm,{onSaved:()=>{},onCancel:()=>{}}));
 for (const key of ['scheme_id','scheme_name','district','region','facility_name','onboard_date']) assert.ok(!html.includes(`name="${key}"`),key);
 assert.ok(!html.includes('scheme-financial-details'));
 assert.ok(!html.includes('Scheme and health facility'));
});

test('administrative costs are reachable from the application navigation', () => {
 const html = renderToStaticMarkup(h(AdminUsersPage,{currentUser:{user_id:1,user_uuid:'test',username:'clerk',roles:['SCHEME_USER']},initialSection:'Administrative costs'}));
 assert.match(html,/Scheme Monthly Report/);
 assert.match(html,/Financial ledger/);
 assert.ok(!html.includes('Select all'));
 assert.match(html,/Generate Report/);
 assert.ok(!html.includes('name="month"'));
});

test('financial cost editor prepopulates saved records', () => {
 const record={id:12,month:'2026-01',amount:123.45,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31',details:{period_date:'2026-01-31',cost_type:"Transport",hr_cost:75,revenues:[{type:'Grants',category:'In kind',source:'Other',entity_name:'Partner',amount:500,description:'Medicine donation'}]}};
 const html=renderToStaticMarkup(h(FinancialCostForm,{record,onSaved:()=>{},onCancel:()=>{}}));
 for(const text of ['Edit - Additional Revenue and Administrative Costs','value="123.45"','value="Transport"','value="75"','value="Partner"','value="500"','value="Medicine donation"']) assert.ok(html.includes(text),text);
});

test('the financial ledger lists every cost, HR cost and revenue entry once', () => {
 const cost={id:12,month:'2026-01',amount:123.45,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31',details:{period_date:'2026-01-31',cost_type:"Transport",hr_cost:0,revenues:[{type:'Grants',category:'In kind',source:'Other',entity_name:'Partner',amount:500,description:'Medicines'},{type:'Premiums',category:'Financial',source:'Clients',entity_name:'',amount:1000,description:''}]}};
 const lines=ledgerLines(cost);
 assert.deepEqual(lines.map(line=>[line.costCategory,line.type,line.revenueCategory,line.revenueSource,line.amount]),[
  ['Administrative cost','Transport','—','—',123.45],['HR cost','HR costs','—','—',0],
  ['Revenue','Grants','In kind','Other: Partner',500],['Revenue','Premiums','Financial','Clients',1000]]);
 assert.ok(lines.every(line=>line.month==='January 2026'));
});

test('legacy financial records appear without inventing HR costs or revenues', () => {
 const cost={id:1,month:'2026-01',amount:0,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31'};
 assert.deepEqual(ledgerLines(cost).map(line=>[line.costCategory,line.type,line.scheme,line.amount]),[['Administrative cost','Not recorded','Legacy record',0]]);
});
test('financial CSV has the same columns and rows as the ledger table', () => {
 const record={id:12,month:'2026-01',amount:123.45,organisation_unit_id:6,organisation_name:'Facility, "Central"',created_at:'2026-01-31T12:00:00Z',updated_at:'2026-01-31',details:{scheme_id:'42',scheme_name:'Scheme',facility_name:'Clinic',period_date:'2026-01-31',cost_type:"Transport",hr_cost:0,revenues:[{type:'Grants',category:'In kind',source:'Other',entity_name:'Partner',amount:500,description:'Medicines'},{type:'Premiums',category:'Financial',source:'Clients',entity_name:'',amount:1000,description:''}]}};
 const csv=financialLedgerCSV(ledgerLines(record));
 assert.ok(csv.startsWith('\uFEFF"Month","Created at","Facility","Scheme","Health facility","Cost Category","Type","Revenue category","Revenue source","Category","Amount (UGX)"'));
 assert.equal(csv.split('\r\n').length,5);
 assert.ok(csv.includes('"January 2026","31 Jan 2026","Clinic","Scheme","Facility, ""Central""","Administrative cost","Transport","—","—","GoV","123.45"'));
 assert.ok(csv.includes('"HR cost","HR costs","—","—","GoV","0.00"'));
 assert.ok(csv.includes('"Revenue","Grants","In kind","Other: Partner","GoV","500.00"'));
 assert.ok(csv.includes('"Revenue","Premiums","Financial","Clients","GoV","1000.00"'));
});
test('financial CSV handles legacy records and protects formula-like text', () => {
 const csv=financialLedgerCSV(ledgerLines({id:1,month:'2026-01',amount:0,organisation_unit_id:6,organisation_name:'=SUM(A1:A2)',updated_at:'2026-01-31'}));
 assert.ok(csv.includes('"\'=SUM(A1:A2)"'));
 assert.ok(csv.includes('"Administrative cost","Not recorded","—","—","GoV","0.00"'));
 assert.equal(financialLedgerCSV([]).split('\r\n').length,1);
});

test('multiple cost entries appear in the editor, table and CSV before their amounts', () => {
 const cost={id:12,month:'2026-01',amount:70,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31',details:{costs:[{type:'Airtime',amount:30},{type:'Transport',amount:40}],hr_cost:0,revenues:[{type:'Premiums',category:'Financial',source:'Clients',entity_name:'',amount:100,description:''}]}};
 const form=renderToStaticMarkup(h(FinancialCostForm,{record:cost,onSaved:()=>{},onCancel:()=>{}}));
 for(const text of ['name="cost-type-0"','name="cost-amount-0"','name="cost-type-1"','name="cost-amount-1"','Add Administrative Cost entry']) assert.ok(form.includes(text),text);
 assert.ok(form.indexOf('name="cost-type-0"') < form.indexOf('name="cost-amount-0"'));
 const csv=financialLedgerCSV(ledgerLines(cost));
 assert.ok(csv.includes('"Airtime","—","—","GoV","30.00"')); assert.ok(csv.includes('"Transport","—","—","GoV","40.00"'));
 assert.equal((csv.match(/"100.00"/g) ?? []).length,1);
});

test('revenue options and conditional fields match the selected source and category', () => {
 const empty=renderToStaticMarkup(h(FinancialCostForm,{onSaved:()=>{},onCancel:()=>{}}));
 for (const removed of ['value="Clients"','value="Copayments"','value="Premiums"','name="entity-0"','name="description-0"']) assert.ok(!empty.includes(removed),removed);
 const record={id:1,month:'2026-01',amount:10,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31',details:{cost_type:'Airtime',hr_cost:0,revenues:[{type:'Grants',category:'In kind',source:'Other',entity_name:'Partner',amount:100,description:'Medicines'},{type:'Premiums',category:'Financial',source:'GoU',entity_name:'',amount:200,description:''}]}};
 const edit=renderToStaticMarkup(h(FinancialCostForm,{record,onSaved:()=>{},onCancel:()=>{}}));
 for (const source of ['GoU','USG','Other']) assert.ok(edit.includes(`value="${source}"`));
 assert.match(edit, /<option[^>]*value="Premiums"[^>]*selected/);
 assert.ok(edit.includes('name="entity-0"')); assert.ok(edit.includes('name="description-0"'));
 assert.ok(!edit.includes('name="entity-1"')); assert.ok(!edit.includes('name="description-1"'));
});

test('other administrative costs show their saved description in the editor, history and CSV', () => {
 const record = {id:13,month:'2026-01',amount:25,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31',details:{costs:[{type:'Other',amount:25,description:'Office supplies'}],hr_cost:0,revenues:[]}};
 const edit = renderToStaticMarkup(h(FinancialCostForm,{record,onSaved:()=>{},onCancel:()=>{}}));
 assert.match(edit, /name="cost-description-0"[^>]*value="Office supplies"/);
 const create = renderToStaticMarkup(h(FinancialCostForm,{onSaved:()=>{},onCancel:()=>{}}));
 assert.doesNotMatch(create, /name="cost-description-0"/);
 assert.equal(ledgerLines(record)[0].type, 'Other: Office supplies');
 assert.match(financialLedgerCSV(ledgerLines(record)), /"Other: Office supplies","—","—","GoV","25.00"/);
});

import { PackageServiceList } from '../src/components/admin/PackageServicesPanel';
test('package details list every service in a scrollable list', () => {
 const services = Array.from({ length: 30 }, (_, i) => ({ service_id: i + 1, service_name: `Service ${i + 1}`, coverage_percentage: 50, service_code: `SVC-${i + 1}` }));
 const html = renderToStaticMarkup(h(PackageServiceList, { services }));
 assert.match(html, /class="package-services-list"/);
 assert.match(html, /tabindex="0"/);
 assert.equal((html.match(/<li>/g) ?? []).length, 30);
 assert.match(html, /Service 30<\/strong><small>SVC-30 · 50% covered/);
 assert.match(renderToStaticMarkup(h(PackageServiceList, { services: [] })), /No services have been added/);
});

import { SelectedServicesList } from '../src/components/admin/PolicyCreatePanel';
test('package form lists the selected services with a way to remove each', () => {
 const services = [{ id: 2, service_name: 'X-ray', service_code: 'XR' }, { id: 1, service_name: 'Antenatal care', service_code: 'ANC' }];
 const html = renderToStaticMarkup(h(SelectedServicesList, { coverage: { 2: "50" }, onCoverage: () => {}, services, onRemove: () => {}, onClear: () => {} }));
 assert.match(html, /Selected services <span>2<\/span>/);
 assert.ok(html.indexOf('Antenatal care') < html.indexOf('X-ray'), 'sorted by name');
 assert.match(html, /cds--text-input/);
 assert.match(html, /Coverage for X-ray .*?value="50"/);
 assert.match(html, /Coverage for Antenatal care .*?value="100"/);
 assert.match(html, /Remove X-ray/);
 assert.match(html, /Clear all/);
 const empty = renderToStaticMarkup(h(SelectedServicesList, { coverage: {}, onCoverage: () => {}, services: [], onRemove: () => {}, onClear: () => {} }));
 assert.match(empty, /No services selected yet/);
 assert.ok(!empty.includes('Clear all'));
});

import { mergeServiceCatalog, solePackageScheme } from '../src/components/admin/PolicyCreatePanel';
test('editing a package offers every scheme service with the package services ticked', () => {
 const offered = [{ id: 1, service_name: 'Antenatal care', service_code: 'ANC' }, { id: 2, service_name: 'X-ray', service_code: 'XR' }, { id: 3, service_name: 'Lab', service_code: 'LAB' }];
 const existing = [{ id: 2, service_name: 'X-ray', service_code: 'XR' }, { id: 9, service_name: 'Retired service', service_code: 'OLD' }];
 const { catalog, selected } = mergeServiceCatalog(offered, existing);
 assert.deepEqual(catalog.map(s => s.id), [1, 2, 3, 9]);
 assert.equal(selected[0], catalog[1], 'selected item is the catalog entry itself');
 assert.deepEqual(selected.map(s => s.id), [2, 9]);
});

import { SchemePackageList, SchemePackagesManager } from '../src/components/admin/SchemePackagesManager';
test('scheme form lists its packages, each with a remove button', () => {
 const packages = [{ id: 1, name: 'Basic', policy_code: 'B-1', premiums: [{ premium_amount: 50000, payment_frequency: 'ANNUALLY' }] }, { id: 2, name: 'Plus', policy_code: 'P-1', premiums: [] }];
 const noop = () => {};
 const html = renderToStaticMarkup(h(SchemePackageList, { packages, onRemove: noop }));
 assert.match(html, /class="scheme-packages-list"/);
 assert.match(html, /B-1 · 50,000.00 \/ annually/);
 assert.match(html, /P-1 · Not configured/);
 assert.match(html, /Remove Basic/);
 assert.match(html, /Remove Plus/);
 const unsaved = renderToStaticMarkup(h(SchemePackagesManager, { organisationUnitID: null, drafts: [], onDraftsChange: noop, onChanged: noop }));
 assert.match(unsaved, /saved when you register the scheme/);
 assert.match(unsaved, /Choose the scheme&#x27;s facility first/);
});

import { DraftPackageList, PackageCard, draftToPackagePayload, emptyDraft } from '../src/components/admin/SchemePackagesManager';
test('a new scheme collects packages inline and sends them with the scheme', () => {
 const noop = () => {};
 const draft = { ...emptyDraft(1), name: ' Basic ', policy_code: ' PKG-1 ', expiry_date: '', premium_amount: '50000', coverage: { 3: '50' }, services: [{ id: 3, service_name: 'X-ray', service_code: 'XR' }] };
 assert.deepEqual(draftToPackagePayload(draft), { policy_code: 'PKG-1', name: 'Basic', description: null, effective_date: draft.effective_date, expiry_date: null, status: 'ACTIVE', services: [{ service_id: 3, coverage_percentage: 50 }], premiums: [{ premium_amount: 50000, payment_frequency: 'ANNUALLY', status: 'ACTIVE' }] });
 const list = renderToStaticMarkup(h(DraftPackageList, { drafts: [draft], catalog: [], onEdit: noop, onRemove: noop }));
 assert.match(list, /Not saved yet/);
 assert.match(list, /50,000.00 \/ annually · 1 service/);
 assert.match(list, /Not offered at the selected facility: X-ray/);
 const card = renderToStaticMarkup(h(PackageCard, { initial: emptyDraft(2), catalog: [], loadingServices: false, servicesError: '', saveLabel: 'Add to scheme', onSave: noop, onCancel: noop }));
 for (const id of ['name', 'code', 'start', 'premium']) assert.match(card, new RegExp(`id="package-card-2-${id}"[^>]*required|required[^>]*id="package-card-2-${id}"`), id);
 assert.equal((card.match(/form="scheme-package-card"/g) ?? []).length, 6, 'card fields stay out of the scheme form');
 assert.doesNotMatch(card, /Number of dependants/);
 assert.match(card, /New package/);
 assert.match(card, /Add to scheme/);
});

test("logging out clears the stored session and ends it on the server", async () => {
  const sent: { path: string; auth: string | null }[] = [];
  const store = new Map([["cbhi_access_token", "tok"], ["cbhi_user", "{}"]]);
  const storage = { getItem: (name: string) => store.get(name) ?? null, removeItem: (name: string) => { store.delete(name); } };
  const saved = { fetch: globalThis.fetch, localStorage: (globalThis as Record<string, unknown>).localStorage, sessionStorage: (globalThis as Record<string, unknown>).sessionStorage };
  Object.assign(globalThis, { localStorage: storage, sessionStorage: storage });
  globalThis.fetch = (async (path: string, init?: RequestInit) => {
    sent.push({ path, auth: new Headers(init?.headers).get("Authorization") });
    throw new Error("offline");
  }) as typeof fetch;
  try {
    await logout();
  } finally {
    Object.assign(globalThis, saved);
  }
  assert.deepEqual(sent, [{ path: "/api/v1/auth/logout", auth: "Bearer tok" }]);
  assert.equal(store.size, 0, "a network failure must not keep the user signed in locally");
});

import { changedFields } from '../src/components/admin/AuditLogs';

test('the audit log shows only fields that changed', () => {
 const changed = changedFields({id:1,occurred_at:'2026-12-07T10:00:00Z',table_name:'member',operation:'UPDATE',actor:'mutoni',before:{first_name:'Audit',last_name:'Member',updated_at:'a',updated_by:'x'},after:{first_name:'Audited',last_name:'Member',updated_at:'b',updated_by:'y'}});
 assert.deepEqual(changed, [{key:'first_name',before:'Audit',after:'Audited'}]);
 const added = changedFields({id:2,occurred_at:'2026-12-07T10:00:00Z',table_name:'role',operation:'INSERT',actor:'solema',after:{role_code:'FIELD_AGENT',min_level:5}});
 assert.deepEqual(added.map((f) => [f.key, f.before, f.after]), [['role_code','—','FIELD_AGENT'],['min_level','—','5']]);
});

test('the Audit Logs section is for Scheme Administrators', () => {
 const admin = renderToStaticMarkup(h(AdminUsersPage,{currentUser:{user_id:1,user_uuid:'u',username:'admin',roles:['SCHEME_ADMINISTRATOR']},initialSection:'Audit Logs'}));
 assert.ok(admin.includes('Who changed what and when'), 'audit page');
 assert.ok(admin.includes('aria-label="Audit Logs"'), 'navigation entry');
 const clerk = renderToStaticMarkup(h(AdminUsersPage,{currentUser:{user_id:2,user_uuid:'c',username:'clerk',roles:['SCHEME_USER']},initialSection:'Dashboard'}));
 assert.ok(!clerk.includes('aria-label="Audit Logs"'), 'menu hidden for scheme users');
});

import { listPath } from '../src/api/resources';

test('list URLs leave out empty values and the "all" status', () => {
 assert.equal(listPath('/api/v1/members', {page:2,page_size:30,q:'  jane ',status:'all',number:''}), '/api/v1/members?page=2&page_size=30&q=jane');
 assert.equal(listPath('/api/v1/policies', {status:'active',scheme_id:5}), '/api/v1/policies?status=active&scheme_id=5');
});

import { ToastProvider, TOAST_TIMEOUTS, useToast } from '../src/components/layout/AppLayout';

test('toasts render in one live region, close on their own, and are dropped without a provider', () => {
 const html = renderToStaticMarkup(h(ToastProvider, null, h('p', null, 'page')));
 assert.match(html, /<p>page<\/p><div class="toast-stack" aria-live="polite"><\/div>/);
 assert.ok(TOAST_TIMEOUTS.success > 0 && TOAST_TIMEOUTS.error > TOAST_TIMEOUTS.success, 'errors stay longer than successes');
 let api: ReturnType<typeof useToast> | undefined;
 const Probe = () => { api = useToast(); return null; };
 renderToStaticMarkup(h(Probe));
 assert.doesNotThrow(() => api!.success('saved'));
});

import { ConfirmProvider, useConfirm } from '../src/components/layout/AppLayout';

test('the shared confirmation renders nothing until asked, and confirms nothing without a provider', async () => {
 assert.equal(renderToStaticMarkup(h(ConfirmProvider, null, h('p', null, 'page'))), '<p>page</p>');
 let ask: ReturnType<typeof useConfirm> | undefined;
 const Probe = () => { ask = useConfirm(); return null; };
 renderToStaticMarkup(h(Probe));
 assert.equal(await ask!({ title: 'Delete?' }), false);
});

test('a breadcrumb leads back from each page, using the menu name for the section', () => {
 const admin = {user_id:1,user_uuid:'u',username:'admin',roles:['SCHEME_ADMINISTRATOR']};
 const packages = renderToStaticMarkup(h(AdminUsersPage,{currentUser:admin,initialSection:'Policies'}));
 assert.match(packages, /class="[^"]*admin-breadcrumb/);
 assert.match(packages, /<a href="#"[^>]*>Dashboard<\/a>/);
 assert.match(packages, /cds--breadcrumb-item--current"><span aria-current="true"[^>]*>Packages</);
 const member = renderToStaticMarkup(h(AdminUsersPage,{currentUser:admin,initialSection:'Members',initialMemberNumber:'KISE-000023-A'}));
 assert.match(member, /<a href="#"[^>]*>Members<\/a>/);
 assert.match(member, /cds--breadcrumb-item--current"><span aria-current="true"[^>]*>KISE-000023-A</);
 assert.ok(!renderToStaticMarkup(h(AdminUsersPage,{currentUser:admin,initialSection:'Dashboard'})).includes('admin-breadcrumb'), 'no breadcrumb on the dashboard');
});
import { login } from '../src/api/auth';
import { ApiError, SIGNED_OUT_REASON } from '../src/api/client';
import { LoginPage } from '../src/pages/LoginPage';

test('sign-in asks the API to replace the other session only when confirmed, and surfaces it', async () => {
  const storage = () => { const items = new Map<string, string>(); return { getItem: (k: string) => items.get(k) ?? null, setItem: (k: string, v: string) => void items.set(k, v), removeItem: (k: string) => void items.delete(k) }; };
  const realFetch = globalThis.fetch;
  Object.assign(globalThis, { localStorage: storage(), sessionStorage: storage() });
  const bodies: unknown[] = [];
  globalThis.fetch = (async (_: string, init?: RequestInit) => {
    bodies.push(JSON.parse(String(init?.body)));
    return new Response(JSON.stringify({ error: 'This account is already signed in on another device.', code: 'SESSION_ACTIVE', session: { device: 'Chrome on Windows', signed_in_at: '2026-12-10T09:12:00Z', last_active_at: '2026-12-10T10:41:00Z' } }), { status: 409 });
  }) as typeof fetch;
  try {
    const failure = await login('kisenyi', 'secret').catch((cause) => cause);
    assert.ok(failure instanceof ApiError && failure.status === 409);
    assert.equal(failure.body?.code, 'SESSION_ACTIVE');
    assert.equal((failure.body?.session as { device: string }).device, 'Chrome on Windows');
    await login('kisenyi', 'secret', true).catch(() => undefined);
    assert.deepEqual(bodies, [{ identifier: 'kisenyi', password: 'secret' }, { identifier: 'kisenyi', password: 'secret', replace_session: true }]);

    sessionStorage.setItem(SIGNED_OUT_REASON, 'You were signed out because your account was used to sign in on another device.');
    const html = renderToStaticMarkup(<LoginPage onLogin={() => undefined} />);
    assert.match(html, /Signed out/);
    assert.match(html, /used to sign in on another device/);
  } finally {
    globalThis.fetch = realFetch;
  }
});

test("package creation defaults only to a single accessible active scheme", () => {
  const active = { id: 1, is_active: true };
  const inactive = { id: 2, is_active: false };
  assert.equal(solePackageScheme([active], 1), active);
  assert.equal(solePackageScheme([inactive, active], 2), active);
  assert.equal(solePackageScheme([inactive], 1), null);
  assert.equal(solePackageScheme([active, { ...active, id: 3 }], 2), null);
  assert.equal(solePackageScheme([active], 2), null);
});

import { GroupMemberAssignPanel } from "../src/components/admin/GroupMemberAssignPanel";
test("group assignment keeps the selected group and offers member search", () => {
 const group = { id: 7, group_name: "Community Circle", group_number: "G7", facility_group_number: "F7", group_type_id: 1, status: "ACTIVE", is_current: true };
 const html = renderToStaticMarkup(<GroupMemberAssignPanel group={group} createdBy="admin" onClose={() => {}} onAssigned={() => {}} />);
 assert.match(html, /Community Circle \(F7\)/);
 assert.match(html, /id="assignment-member"/);
 assert.doesNotMatch(html, /id="assignment-group"/);
});

import { MemberActions } from "../src/components/admin/MemberActions";
test("member group action switches to editing the existing membership", () => {
 const member = { id: 4, number: "M4", first_name: "Test", last_name: "Member", date_of_birth: "1999-01-01", status: "ACTIVE" };
 const assigned = { ...member, group_name: "Community Circle", group_membership: { inherited: false, id: 17, group_id: 7, group_name: "Community Circle", group_number: "G7", member_role: "leader", membership_number: "GM123", join_date: "2026-01-03", exit_date: null } };
 const props = { createdBy: "admin", hasEnrollment: false, onChanged: () => {} };
 assert.match(renderToStaticMarkup(<MemberActions {...props} member={member} />), /Assign to group/);
 const actions = renderToStaticMarkup(<MemberActions {...props} member={assigned} />);
 assert.match(actions, /Edit Group/);
 assert.doesNotMatch(actions, /Assign to group/);
 const html = renderToStaticMarkup(<GroupMemberAssignPanel member={assigned} createdBy="admin" onClose={() => {}} onAssigned={() => {}} />);
 const inherited = { ...assigned, group_membership: { ...assigned.group_membership, inherited: true, id: 0, membership_number: null, member_role: "member" } };
 const inheritedHtml = renderToStaticMarkup(<GroupMemberAssignPanel member={inherited} createdBy="admin" onClose={() => {}} onAssigned={() => {}} />);
 assert.match(inheritedHtml, /group comes from the principal/);
 assert.doesNotMatch(inheritedHtml, /GM123/);
 for (const value of ["Community Circle", "GM123", "2026-01-03", "Save changes"]) assert.ok(html.includes(value), value);
});
