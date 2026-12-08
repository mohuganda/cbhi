import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  apiFieldErrors, checkContactFields, checkRequestBody, contactBlurHandler, isUgandan, legacyFormatWarning, nationalIDLabel, nationalIDSexWarning,
  normalizeEmail, normalizeNationalID, normalizePhone, validateEmail, validateNationalID, validatePhone,
} from '../src/validation';

const form = (values: Record<string, string>) => {
  const data = new FormData();
  for (const [name, value] of Object.entries(values)) data.set(name, value);
  return data;
};

test('isUgandan accepts the location country and legacy demonym', () => {
  for (const value of ['UGANDA', 'Uganda', ' ugandan ', 'Ugandan']) assert.equal(isUgandan(value), true, value);
  for (const value of ['KENYA', '', null, undefined]) assert.equal(isUgandan(value), false, String(value));
});

test('Ugandan NIN must be C, sex letter, then 12 letters or digits', () => {
  assert.equal(validateNationalID('CM9001234567AB', 'UGANDA'), undefined);
  assert.equal(validateNationalID(' cf 9001234567ab ', 'UGANDA'), undefined, 'normalized before checking');
  assert.equal(validateNationalID('', 'UGANDA'), undefined, 'empty is allowed; callers enforce required');
  assert.match(validateNationalID('CM900123456', 'UGANDA')!, /14-character/, 'too short');
  assert.match(validateNationalID('CX9001234567AB', 'UGANDA')!, /14-character/, 'bad sex letter');
  assert.match(validateNationalID('12345678901234', 'UGANDA')!, /14-character/, 'all digits');
  assert.match(validateNationalID('AM9001234567AB', 'UGANDA')!, /foreign residents/, 'alien NIN with Ugandan nationality');
});

test('non-Ugandan IDs accept 5 to 20 letters or digits', () => {
  assert.equal(validateNationalID('AM9001234567AB', 'KENYA'), undefined);
  assert.equal(validateNationalID('P1234567', 'KENYA'), undefined);
  assert.match(validateNationalID('P12', 'KENYA')!, /5 to 20/);
  assert.match(validateNationalID('P1234-567', 'KENYA')!, /5 to 20/);
  assert.match(validateNationalID('A'.repeat(21), 'KENYA')!, /5 to 20/);
});

test('National ID label and normalization follow nationality', () => {
  assert.equal(normalizeNationalID(' cm 9001 234567ab '), 'CM9001234567AB');
  assert.match(nationalIDLabel('UGANDA'), /NIN/);
  assert.match(nationalIDLabel('KENYA'), /Passport/);
});

test('NIN sex letter mismatch is a warning only', () => {
  assert.match(nationalIDSexWarning('CM9001234567AB', 'female')!, /indicates male/);
  assert.equal(nationalIDSexWarning('CF9001234567AB', 'female'), undefined);
  assert.equal(nationalIDSexWarning('CM9001234567AB', ''), undefined, 'no sex selected');
  assert.equal(nationalIDSexWarning('P1234567', 'female'), undefined, 'not a Ugandan NIN');
});

test('phones normalize to E.164 and must be Ugandan mobile or landline (03, 04, 07)', () => {
  assert.equal(normalizePhone('0772 123-456'), '+256772123456');
  assert.equal(normalizePhone('256 414 123456'), '+256414123456');
  assert.equal(normalizePhone('+256 (772) 123456'), '+256772123456');
  for (const ok of ['0772123456', '+256772123456', '256772123456', '0392123456', '0414123456']) assert.equal(validatePhone(ok), undefined, ok);
  for (const bad of ['0214123456', '0872123456', '077212345', '+254712345678', 'phone']) assert.ok(validatePhone(bad), bad);
  assert.equal(validatePhone(''), undefined);
});

test('email uses a practical format check and lowercases', () => {
  assert.equal(normalizeEmail('  Jane.Doe@Example.ORG '), 'jane.doe@example.org');
  for (const ok of ['jane@example.org', 'j.doe+cbhi@health.go.ug']) assert.equal(validateEmail(ok), undefined, ok);
  for (const bad of ['jane', 'jane@', 'jane@example', 'ja ne@example.org', 'jane@@example.org', 'jane..doe@example.org', 'jane@example.c']) assert.ok(validateEmail(bad), bad);
  assert.match(validateEmail(`${'a'.repeat(250)}@example.org`)!, /254/);
});

test('checkContactFields validates, normalizes and enforces required', () => {
  const { errors, values } = checkContactFields(form({ phone_number: '0772 123 456', email: ' Jane@Example.org ', alt: 'nope' }), [
    { name: 'phone_number', kind: 'phone' }, { name: 'email', kind: 'email' }, { name: 'alt', kind: 'phone' }, { name: 'missing', kind: 'email', required: true },
  ]);
  assert.deepEqual(values, { phone_number: '+256772123456', email: 'jane@example.org', alt: 'nope', missing: null });
  assert.deepEqual(Object.keys(errors).sort(), ['alt', 'missing']);
});

test('checkContactFields skips unchanged legacy values on edit', () => {
  const { errors, values } = checkContactFields(form({ phone_number: '12345', email: 'new@' }), [
    { name: 'phone_number', kind: 'phone' }, { name: 'email', kind: 'email' },
  ], { phone_number: '12345', email: 'old@example.org' });
  assert.equal(values.phone_number, '12345', 'unchanged legacy value is sent back as stored');
  assert.deepEqual(Object.keys(errors), ['email'], 'only the changed field is validated');
});

test('legacy values that fail validation get a warning', () => {
  assert.ok(legacyFormatWarning('phone', '12345'));
  assert.equal(legacyFormatWarning('phone', '+256772123456'), undefined);
  assert.ok(legacyFormatWarning('nin', '12345678901', 'UGANDA'));
  assert.equal(legacyFormatWarning('email', null), undefined);
});

test('API field errors become friendly messages', () => {
  assert.deepEqual(apiFieldErrors({ national_id_number: 'a member with this National ID already exists', email: 'a user with this email already exists' }), {
    national_id_number: 'This National ID is already registered to another member.',
    email: 'This email is already used by another account.',
  });
  assert.deepEqual(apiFieldErrors({ primary_phone_number: 'invalid member registration: primary_phone_number must be a valid Ugandan phone number' }), {
    primary_phone_number: 'primary_phone_number must be a valid Ugandan phone number',
  });
  assert.deepEqual(apiFieldErrors(undefined), {});
});

test('checkRequestBody validates and normalizes nested phone, email and NIN keys', () => {
  const { body, errors } = checkRequestBody({
    email: ' New.User@Example.org ', primary_phone_number: '0772 123 456', national_id_number: 'cm9001234567ab',
    address: { email: 'bad@' }, members: [{ phone_number: '123' }], note: 'email me',
  });
  assert.deepEqual(errors.map((message) => message.split(':')[0]), ['address.email', 'members[0].phone_number']);
  const record = body as Record<string, unknown>;
  assert.equal(record.email, 'new.user@example.org');
  assert.equal(record.primary_phone_number, '+256772123456');
  assert.equal(record.national_id_number, 'CM9001234567AB');
  assert.equal(record.note, 'email me', 'other keys are untouched');
});

test('checkRequestBody uses the nationality in the same object for NINs', () => {
  assert.equal(checkRequestBody({ nationality: 'KENYA', national_id_number: 'P1234567' }).errors.length, 0);
  assert.equal(checkRequestBody({ national_id_number: 'P1234567' }).errors.length, 1, 'defaults to the Ugandan rule');
  assert.equal(checkRequestBody({ email: null, phone_number: '' }).errors.length, 0, 'empty values are allowed');
});

test('contactBlurHandler shows a message when leaving an invalid field', () => {
  let errors: Record<string, string> = {};
  const setErrors = (update: (current: Record<string, string>) => Record<string, string>) => { errors = update(errors); };
  contactBlurHandler('phone_number', 'phone', setErrors)({ target: { value: '0772' } });
  contactBlurHandler('email', 'email', setErrors)({ target: { value: 'jane@' } });
  assert.match(errors.phone_number, /Ugandan phone number/);
  assert.match(errors.email, /valid email/);

  errors = {};
  contactBlurHandler('phone_number', 'phone', setErrors)({ target: { value: '0772 123 456' } });
  contactBlurHandler('email', 'email', setErrors)({ target: { value: '' } });
  contactBlurHandler('email', 'email', setErrors, 'legacy@')({ target: { value: 'legacy@' } });
  assert.deepEqual(errors, {}, 'valid, empty and unchanged stored values show nothing');
});

test('contactBlurHandler prefixes +256 to valid Ugandan phone numbers', () => {
  const noErrors = () => assert.fail('valid phone should not set an error');
  for (const [typed, shown] of [['0772123456', '+256772123456'], ['0772 123 456', '+256772123456'], ['256772123456', '+256772123456'], ['256 414 123456', '+256414123456'], ['+256772123456', '+256772123456']]) {
    const target = { value: typed };
    contactBlurHandler('primary_phone_number', 'phone', noErrors)({ target });
    assert.equal(target.value, shown, typed);
  }
  // Invalid numbers and unchanged stored values are left as typed.
  const invalid = { value: '0772' };
  contactBlurHandler('primary_phone_number', 'phone', () => undefined)({ target: invalid });
  assert.equal(invalid.value, '0772');
  const unchanged = { value: '0772123456' };
  contactBlurHandler('primary_phone_number', 'phone', noErrors, '0772123456')({ target: unchanged });
  assert.equal(unchanged.value, '0772123456');
});

import { validationMessage } from '../src/validation/formFeedback';

test('form feedback names the missing field and explains other problems', () => {
  const validity = (flags: Partial<Record<'valueMissing' | 'typeMismatch' | 'customError', boolean>>) => ({ valueMissing: false, typeMismatch: false, customError: false, ...flags });
  assert.equal(validationMessage({ validity: validity({ valueMissing: true }), validationMessage: '' }, 'Group name *'), 'Group name is required.');
  assert.equal(validationMessage({ validity: validity({ valueMissing: true }), validationMessage: '' }, ''), 'This field is required.');
  assert.equal(validationMessage({ type: 'email', validity: validity({ typeMismatch: true }), validationMessage: 'x' }, 'Email'), 'Enter a valid email address.');
  assert.equal(validationMessage({ validity: validity({ customError: true }), validationMessage: 'Enter 100 or more.' }, 'Amount'), 'Enter 100 or more.');
});

import { opensPickerOnClick } from '../src/utils/datePicker';

test('clicking a date field opens its calendar unless it cannot be edited', () => {
  for (const type of ['date', 'datetime-local', 'month']) assert.equal(opensPickerOnClick({ type, disabled: false, readOnly: false }), true, type);
  assert.equal(opensPickerOnClick({ type: 'text', disabled: false, readOnly: false }), false);
  assert.equal(opensPickerOnClick({ type: 'date', disabled: true, readOnly: false }), false);
  assert.equal(opensPickerOnClick({ type: 'date', disabled: false, readOnly: true }), false);
});
