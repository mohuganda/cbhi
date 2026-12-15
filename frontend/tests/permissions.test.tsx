import { test } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { isSchemeAdministrator, canAccessSection, roleLabel } from '../src/utils/permissions';
import { AdminUsersPage } from '../src/pages/AdminUsersPage';
import { DashboardPage } from '../src/components/reports/DashboardPage';
import { OperationsConsole } from '../src/components/admin/OperationsConsole';

const h = React.createElement;
test('only the scheme administrator role grants restricted resource access', () => {
  for (const roles of [[], ['Member'], ['Administrator'], ['SCHEME_ADMINISTRATOR_ASSISTANT'], ['Scheme Administrator']]) {
    assert.equal(isSchemeAdministrator(roles), false);
    for (const section of ['Schemes', 'Policies', 'Services', 'Users', 'Roles & Privileges']) assert.equal(canAccessSection(section, roles), false);
    // Any role the API sends works like Scheme User; the API only sends roles it assigns.
    assert.equal(canAccessSection('Members', roles), roles.length > 0);
  }
  assert.equal(canAccessSection('Members', ['DATA_CLERK']), true);
  assert.equal(canAccessSection('Users', ['DATA_CLERK']), false);
  assert.equal(roleLabel('DATA_CLERK'), 'Data Clerk');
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
