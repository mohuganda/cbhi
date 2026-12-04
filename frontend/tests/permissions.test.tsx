import { test } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { isSchemeAdministrator, canAccessSection } from '../src/utils/permissions';
import { AdminUsersPage } from '../src/pages/AdminUsersPage';
import { DashboardPage } from '../src/components/reports/DashboardPage';
import { OperationsConsole } from '../src/components/admin/OperationsConsole';

const h = React.createElement;
test('only the scheme administrator role grants restricted resource access', () => {
  // The display name "Scheme Administrator" is editable and no longer grants access.
  for (const roles of [[], ['Member'], ['Administrator'], ['SCHEME_ADMINISTRATOR_ASSISTANT'], ['Scheme Administrator']]) {
    assert.equal(isSchemeAdministrator(roles), false);
    for (const section of ['Schemes', 'Policies', 'Services', 'Users', 'Roles & Privileges']) assert.equal(canAccessSection(section, roles), false);
    assert.equal(canAccessSection('Members', roles), true);
  }
  assert.equal(isSchemeAdministrator(['MEMBER', 'SCHEME_ADMINISTRATOR']), true);
  assert.equal(isSchemeAdministrator([' scheme_administrator ']), true);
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

test('only scheme administrators are offered organisation registration', () => {
  // The API restricts POST /api/v1/organisations to scheme administrators.
  const page = (roles: string[]) => renderToStaticMarkup(h(AdminUsersPage, { currentUser: { user_id: 1, user_uuid: 'test', username: 'user', roles }, initialSection: 'Organisations' }));
  assert.doesNotMatch(page(['Data Entry Clerk']), />Add facility</);
  assert.match(page(['Scheme Administrator']), />Add facility</);
});
