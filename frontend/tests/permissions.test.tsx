import { test } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { isSchemeAdministrator, canAccessSection, hasPrivilege } from '../src/utils/permissions';
import { AdminUsersPage } from '../src/pages/AdminUsersPage';
import { DashboardPage } from '../src/components/reports/DashboardPage';
import { OperationsConsole } from '../src/components/admin/OperationsConsole';

const h = React.createElement;
test('only the scheme administrator role grants restricted resource access', () => {
  for (const roles of [[], ['Member'], ['Administrator'], ['SCHEME_ADMINISTRATOR_ASSISTANT'], ['Scheme Administrator']]) {
    assert.equal(isSchemeAdministrator(roles), false);
    for (const section of ['Schemes', 'Policies', 'Services', 'Users', 'Roles & Privileges']) assert.equal(canAccessSection(section, roles), false);
    assert.equal(canAccessSection('Members', roles), false);
  }
  assert.equal(isSchemeAdministrator(['SCHEME_USER']), false);
  assert.equal(canAccessSection('Members', ['SCHEME_USER']), true);
  assert.equal(canAccessSection('Users', ['SCHEME_USER']), false);
  assert.equal(canAccessSection('Members', ['SCHEME_ADMINISTRATOR']), true);
  assert.equal(isSchemeAdministrator([' scheme_administrator ']), true);
});

test('restricted initial pages fall back to the dashboard and hide navigation', () => {
  for (const initialSection of ['Schemes', 'Policies', 'Services', 'Users']) {
    const html = renderToStaticMarkup(h(AdminUsersPage, { currentUser: { user_id: 1, user_uuid: 'test', username: 'clerk', roles: ['SCHEME_USER'] }, initialSection }));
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

test('sections follow the privileges the API sends, not the role', () => {
  // A Scheme User whose role was narrowed to member work in Roles & Privileges.
  const memberWork = ['DASHBOARD_VIEW', 'MEMBER_SEARCH', 'MEMBER_VIEW'];
  assert.equal(canAccessSection('Members', ['SCHEME_USER'], memberWork), true);
  assert.equal(canAccessSection('Groups', ['SCHEME_USER'], memberWork), false);
  assert.equal(canAccessSection('Administrative costs', ['SCHEME_USER'], memberWork), false);
  // A role given USER_VIEW opens Users even though it is not Scheme Administrator.
  assert.equal(canAccessSection('Users', ['SCHEME_USER'], ['USER_VIEW']), true);
  // An administrator without AUDIT_LOG_VIEW no longer sees Audit Logs.
  assert.equal(canAccessSection('Audit Logs', ['SCHEME_ADMINISTRATOR'], ['USER_VIEW']), false);
  // Sections that only need a role, and no role at all.
  assert.equal(canAccessSection('Dashboard', ['SCHEME_USER'], []), true);
  assert.equal(canAccessSection('Members', [], ['MEMBER_SEARCH']), false);
  assert.equal(hasPrivilege([' member_view '], 'MEMBER_VIEW'), true);

  const html = renderToStaticMarkup(h(AdminUsersPage, { currentUser: { user_id: 1, user_uuid: 'test', username: 'clerk', roles: ['SCHEME_USER'], privileges: memberWork } }));
  assert.match(html, />Members</);
  for (const label of ['Groups', 'Scheme Monthly Report', 'Schemes', 'Users', 'Audit Logs']) assert.ok(!html.includes(`>${label}</`), label);
  const usersOnly = renderToStaticMarkup(h(AdminUsersPage, { currentUser: { user_id: 2, user_uuid: 'test2', username: 'helpdesk', roles: ['SCHEME_USER'], privileges: ['USER_VIEW'] }, initialSection: 'Users' }));
  assert.match(usersOnly, />Users</);
  assert.doesNotMatch(usersOnly, />Audit Logs</);
});
