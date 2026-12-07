import { financialRecordsCSV } from "../src/components/admin/financialRecordsCSV";
import { AdministrativeCosts, FinancialCostForm, FinancialRecordRows } from "../src/components/admin/AdministrativeCosts";
import { GroupMembershipFields, readGroupMembershipCounts } from "../src/components/admin/GroupMembershipFields";
import { GroupCreatePanel } from "../src/components/admin/GroupCreatePanel";
import { GroupEditPanel } from "../src/components/admin/GroupEditPanel";
import { AdminUsersPage } from "../src/pages/AdminUsersPage";
import './reports/dashboard.test';
import './reports/premiumPayments.test';
import './permissions.test';
import './validation.test';
import { test } from 'node:test';
import assert from 'node:assert/strict';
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
 assert.equal((html.match(/class="performance-stat tone-/g)||[]).length, 7);
 assert.match(html, /Utilization ratio/);
 for (const title of ['Enrollment trend', 'Member demographics', 'Financial performance']) assert.ok(html.includes(title), title);
 assert.match(html, /Loading demographics/);
 const primary = html.slice(html.indexOf('class="overview-primary"'), html.indexOf('class="overview-bottom"'));
 assert.ok(primary.includes("Enrollment trend") && primary.includes("Member demographics"));
 assert.ok(primary.indexOf("Member demographics") < primary.indexOf("Enrollment trend"));
 assert.doesNotMatch(html, /Enrollment status|overview-donut|conic-gradient|Enrollment by package|Reporting target achievement|Claims|Membership cascade|Quick actions|Utilization overview|Regional enrollment|District enrollment|Facility enrollment|This Month|This Quarter|This Year|<h2>Registered members/);
 assert.match(html, /class="overview-export" disabled/);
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
 assert.throws(() => readGroupMembershipCounts(data),/both male and female/);
 data.set('female_members','12');
 assert.equal(readGroupMembershipCounts(data).total_members,20);
 data.set('total_members','19');
 assert.throws(() => readGroupMembershipCounts(data),/add up/);
 data.set('male_members','-1');
 assert.throws(() => readGroupMembershipCounts(data),/whole number/);
});

test('registration and edit forms include group membership fields', () => {
 const create = renderToStaticMarkup(h(GroupCreatePanel,{createdBy:'admin',onClose:()=>{},onCreated:()=>{}}));
 const edit = renderToStaticMarkup(h(GroupEditPanel,{group:{id:1,group_number:'G1',group_name:'Group',group_type_id:1,status:'active',is_current:true,total_members:20},updatedBy:'admin',onClose:()=>{},onUpdated:()=>{}}));
 for (const html of [create,edit]) for (const key of ['total_members','male_members','female_members']) assert.ok(html.includes(`name="${key}"`),key);
 assert.match(edit,/value="20"/);
});

test('administrative cost popup uses Carbon controls and shared form sections', () => {
 const html = renderToStaticMarkup(h(FinancialCostForm,{onSaved:()=>{},onCancel:()=>{}}));
 for (const text of ['Additional Revenue and Costs','>Administrative costs</legend>','type="month"','name="month"','name="cost-amount-0"','step="0.01"','Save financial details','Cancel','name="cost-type-0"','name="hr_cost"','Revenue information (optional)','Add revenue entry','Add cost entry','Remove cost entry','member-form-section','member-section-grid','cds--form']) assert.ok(html.includes(text),text);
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
 const html = renderToStaticMarkup(h(AdminUsersPage,{currentUser:{user_id:1,user_uuid:'test',username:'user',roles:['SCHEME_USER']},initialSection:'Administrative costs'}));
 assert.match(html,/Administrative costs/);
 assert.match(html,/Saved financial records/);
 assert.match(html,/Select all/);
 assert.match(html,/Add costs/);
 assert.ok(!html.includes('name="month"'));
});

test('financial cost editor prepopulates saved records', () => {
 const record={id:12,month:'2026-01',amount:123.45,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31',details:{period_date:'2026-01-31',cost_type:"Transport",hr_cost:75,revenues:[{type:'Grants',category:'In kind',source:'Other',entity_name:'Partner',amount:500,description:'Medicine donation'}]}};
 const html=renderToStaticMarkup(h(FinancialCostForm,{record,onSaved:()=>{},onCancel:()=>{}}));
 for(const text of ['Edit costs','value="123.45"','value="Transport"','value="75"','value="Partner"','value="500"','value="Medicine donation"']) assert.ok(html.includes(text),text);
});

test('financial record rows align multiple revenues without repeating costs or the record selection', () => {
 const cost={id:12,month:'2026-01',amount:123.45,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31',details:{period_date:'2026-01-31',cost_type:"Transport",hr_cost:0,revenues:[{type:'Grants',category:'In kind',source:'Other',entity_name:'Partner',amount:500,description:'Medicines'},{type:'Premiums',category:'Financial',source:'Clients',entity_name:'',amount:1000,description:''}]}};
 const html=renderToStaticMarkup(h(FinancialRecordRows,{cost,onToggle:()=>{}}));
 assert.match(html,/rowspan="2"/i);
 for(const text of ['123.45','Transport','0.00','Grants','In kind','Other: Partner','500.00','Premiums','Clients','1,000.00']) assert.ok(html.includes(text),text);
 assert.equal((html.match(/123\.45/g) ?? []).length,1);
 assert.equal((html.match(/type="checkbox"/g) ?? []).length,1);
 assert.doesNotMatch(html,/>Edit<|>Delete</);
});
test('legacy financial records display missing costs and revenues without inventing zero amounts', () => {
 const cost={id:1,month:'2026-01',amount:0,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31'};
 const html=renderToStaticMarkup(h(FinancialRecordRows,{cost,onToggle:()=>{}}));
 assert.ok(html.includes('Not recorded'));assert.equal((html.match(/0\.00/g) ?? []).length,1);
});

test('financial CSV preserves revenue entries and counts shared costs once', () => {
 const record={id:12,month:'2026-01',amount:123.45,organisation_unit_id:6,organisation_name:'Facility, "Central"',updated_at:'2026-01-31',details:{scheme_id:'42',scheme_name:'Scheme',period_date:'2026-01-31',cost_type:"Transport",hr_cost:0,revenues:[{type:'Grants',category:'In kind',source:'Other',entity_name:'Partner',amount:500,description:'Medicines'},{type:'Premiums',category:'Financial',source:'Clients',entity_name:'',amount:1000,description:''}]}};
 const csv=financialRecordsCSV([record]);
 assert.ok(csv.startsWith('\uFEFF"Record ID"'));
 assert.equal(csv.split('\r\n').length,3);
 assert.ok(csv.includes('"Facility, ""Central"""'));
 assert.equal((csv.match(/"123\.45"/g) ?? []).length,1);
 assert.ok(csv.includes('"Transport","123.45","0.00"'));
 assert.ok(csv.includes('"Grants","In kind","Other","Partner","500.00"'));
 assert.ok(csv.includes('"","","","Premiums","Financial","Clients","","1000.00"'));
});
test('financial CSV handles legacy records and protects formula-like text', () => {
 const csv=financialRecordsCSV([{id:1,month:'2026-01',amount:0,organisation_unit_id:6,organisation_name:'=SUM(A1:A2)',updated_at:'2026-01-31'}]);
 assert.ok(csv.includes('"\'=SUM(A1:A2)"'));
 assert.ok(csv.includes('"","0.00","","","","","",""'));
 assert.equal(financialRecordsCSV([]).split('\r\n').length,1);
});

test('multiple cost entries appear in the editor, table and CSV before their amounts', () => {
 const cost={id:12,month:'2026-01',amount:70,organisation_unit_id:6,organisation_name:'Facility',updated_at:'2026-01-31',details:{costs:[{type:'Airtime',amount:30},{type:'Transport',amount:40}],hr_cost:0,revenues:[{type:'Premiums',category:'Financial',source:'Clients',entity_name:'',amount:100,description:''}]}};
 const form=renderToStaticMarkup(h(FinancialCostForm,{record:cost,onSaved:()=>{},onCancel:()=>{}}));
 for(const text of ['name="cost-type-0"','name="cost-amount-0"','name="cost-type-1"','name="cost-amount-1"','Add cost entry']) assert.ok(form.includes(text),text);
 assert.ok(form.indexOf('name="cost-type-0"') < form.indexOf('name="cost-amount-0"'));
 const rows=renderToStaticMarkup(h(FinancialRecordRows,{cost,onToggle:()=>{}}));
 for(const text of ['Airtime','30.00','Transport','40.00']) assert.ok(rows.includes(text),text);
 const csv=financialRecordsCSV([cost]);
 assert.ok(csv.includes('"Airtime","30.00"')); assert.ok(csv.includes('"Transport","40.00"'));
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
 const rows = renderToStaticMarkup(h(FinancialRecordRows,{cost:record,onToggle:()=>{}}));
 assert.match(rows, /Other: Office supplies/);
 assert.match(financialRecordsCSV([record]), /"Other: Office supplies","25.00"/);
});
