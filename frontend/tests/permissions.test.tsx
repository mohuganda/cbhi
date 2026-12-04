import { test } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { hasPrivilege, canAccessSection } from '../src/utils/permissions';
import { AdminUsersPage } from '../src/pages/AdminUsersPage';
import { DashboardPage } from '../src/components/reports/DashboardPage';
import { OperationsConsole } from '../src/components/admin/OperationsConsole';
import { UserEditPanel } from '../src/components/admin/UserEditPanel';

const h = React.createElement;
test('sections and actions follow privileges, not role names', () => {
  for (const privileges of [[], ['MEMBER_VIEW'], ['SCHEME_ADMINISTRATOR']]) {
    for (const section of ['Schemes', 'Policies', 'Services', 'Users', 'Roles & Privileges', 'Members', 'Groups']) assert.equal(canAccessSection(section, privileges), false);
    assert.equal(canAccessSection('Dashboard', privileges), true);
  }
  assert.equal(canAccessSection('Members', ['MEMBER_SEARCH']), true);
  assert.equal(canAccessSection('Users', [' user_view ']), true);
  assert.equal(canAccessSection('Administrative costs', ['ADMIN_COST_MANAGE']), true);
  assert.equal(hasPrivilege(['CLAIM_VIEW'], 'CLAIM_SUBMIT', 'CLAIM_VIEW'), true);
  assert.equal(hasPrivilege(['CLAIM_VIEW'], 'CLAIM_SUBMIT'), false);
});

test('user management actions need their own privileges', () => {
  const html = renderToStaticMarkup(h(AdminUsersPage, { currentUser: { user_id: 1, user_uuid: 'test', username: 'hf', roles: ['HF_ADMINISTRATOR'], privileges: ['USER_VIEW'] }, initialSection: 'Users' }));
  assert.ok(html.includes('>Users</'));
  assert.doesNotMatch(html, /Add user/);
});

test('restricted initial pages fall back to the dashboard and hide navigation', () => {
  for (const initialSection of ['Schemes', 'Policies', 'Services', 'Users']) {
    const html = renderToStaticMarkup(h(AdminUsersPage, { currentUser: { user_id: 1, user_uuid: 'test', username: 'clerk', roles: ['Data Entry Clerk'] }, initialSection }));
    assert.match(html, /aria-label="CBHF overview for clerk"/);
    for (const label of ['Schemes', 'Packages', 'Services', 'Users', 'Roles &amp; Privileges']) assert.ok(!html.includes(`>${label}</`), label);
    assert.doesNotMatch(html, /Create scheme|Create package|Add user|Register scheme/);
  }
});

test('dashboard hides configuration cards and shortcuts from non-administrators', () => {
  const html = renderToStaticMarkup(h(DashboardPage, { accountName: 'clerk', onNavigate: () => {}, canAdminister: false }));
  assert.doesNotMatch(html, /View all schemes|Create scheme|Create package|>Packages<|>Schemes</);
  assert.doesNotMatch(html, /Register member|Create group|Quick actions/);
  const admin = renderToStaticMarkup(h(DashboardPage, { accountName: 'admin', onNavigate: () => {}, canAdminister: true }));
  assert.doesNotMatch(admin, /Create scheme|Create package|Quick actions/);
  assert.doesNotMatch(admin, /View packages|Enrollment by package|Reporting target achievement/);
});

test('operations catalog hides configuration endpoints while retaining enrollment', () => {
  const html = renderToStaticMarkup(h(OperationsConsole, { searchQuery: '', canAdminister: false }));
  assert.doesNotMatch(html, /List schemes|Create package|List users|Create user/);
  assert.match(html, /Enroll package member/);
  const admin = renderToStaticMarkup(h(OperationsConsole, { searchQuery: '', canAdminister: true }));
  assert.match(admin, /List schemes/);
  assert.match(admin, /List users/);
});

test('user edit panel lists each role with the organisation it applies to', () => {
  const user = { uuid: 'u', username: 'clerk', firstName: '', middleName: '', lastName: '', email: 'c@example.org', phoneNumber: '', gender: '', rawStatus: 'active', isActive: true, organisationUnitID: 4, roles: ['Clerk', 'Manager'], roleAssignments: [{ role_name: 'Clerk', organisation_unit_id: 4, organisation_unit_name: 'Facility A' }, { role_name: 'Manager', organisation_unit_id: 2, organisation_unit_name: 'Region' }] };
  const html = renderToStaticMarkup(h(UserEditPanel, { user, updatedBy: 'admin', onClose: () => {}, onUpdated: () => {} }));
  assert.match(html, /Roles and where they apply/);
  assert.equal((html.match(/id="edit-user-role-unit-\d"/g) ?? []).length, 2);
  assert.match(html, /Add role/);
});
