// Shared form validation for National ID numbers, phone numbers and email.
// Each validator returns an error message, or undefined when the value is
// acceptable. Empty values are acceptable; callers enforce "required".

export type FieldErrors = Record<string, string>;

export const UGANDA = "UGANDA";

/** True for the location table's UGANDA and for legacy "Ugandan" values. */
export function isUgandan(nationality?: string | null) {
  const value = (nationality ?? "").trim().toUpperCase();
  return value === UGANDA || value === "UGANDAN";
}

// ---- National ID ---------------------------------------------------------

const ugandanNINPattern = /^C[MF][0-9A-Z]{12}$/;
const foreignIDPattern = /^[0-9A-Z]{5,20}$/;

export const normalizeNationalID = (value: string) => value.replace(/\s+/g, "").toUpperCase();

export function nationalIDLabel(nationality?: string | null) {
  return isUgandan(nationality) ? "National ID number (NIN)" : "National ID / Passport number";
}

export function validateNationalID(value: string, nationality?: string | null): string | undefined {
  const id = normalizeNationalID(value);
  if (!id) return undefined;
  if (isUgandan(nationality)) {
    if (ugandanNINPattern.test(id)) return undefined;
    if (/^A[MF]/.test(id)) return "NINs starting with A are issued to foreign residents. Select the member's nationality instead of UGANDA.";
    return "Enter a valid 14-character NIN starting with CM or CF, for example CM9001234567AB.";
  }
  return foreignIDPattern.test(id) ? undefined : "Enter 5 to 20 letters or digits.";
}

/** Warning (not an error) when a Ugandan NIN's sex letter contradicts the selected sex. */
export function nationalIDSexWarning(value: string, gender?: string | null): string | undefined {
  const id = normalizeNationalID(value);
  const sex = (gender ?? "").trim().toLowerCase();
  if (!ugandanNINPattern.test(id) || (sex !== "male" && sex !== "female")) return undefined;
  const ninSex = id[1] === "M" ? "male" : "female";
  return ninSex === sex ? undefined : `This NIN indicates ${ninSex}, but the selected sex is ${sex}. Check both fields.`;
}

// ---- Phone ---------------------------------------------------------------

// Mobile (07…), 03… and 04… landlines; 9 digits after the +256 country code.
const ugandanPhonePattern = /^\+256[347]\d{8}$/;

/** Strips separators and converts Ugandan numbers to E.164 (+256…). */
export function normalizePhone(value: string) {
  const digits = value.trim().replace(/[\s().-]/g, "");
  if (/^0[347]\d{8}$/.test(digits)) return `+256${digits.slice(1)}`;
  if (/^256[347]\d{8}$/.test(digits)) return `+${digits}`;
  return digits;
}

export function validatePhone(value: string): string | undefined {
  const phone = normalizePhone(value);
  if (!phone) return undefined;
  return ugandanPhonePattern.test(phone) ? undefined : "Enter a valid Ugandan phone number, for example 0772123456 or +256772123456.";
}

// ---- Email ---------------------------------------------------------------

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@.]{2,}$/;

export const normalizeEmail = (value: string) => value.trim().toLowerCase();

export function validateEmail(value: string): string | undefined {
  const email = normalizeEmail(value);
  if (!email) return undefined;
  if (email.length > 254) return "Email address must be 254 characters or fewer.";
  return emailPattern.test(email) && !email.includes("..") ? undefined : "Enter a valid email address, for example name@example.com.";
}

// ---- Form helpers --------------------------------------------------------

export type ContactField = { name: string; kind: "phone" | "email"; required?: boolean };

/**
 * Validates and normalises phone/email inputs from a form. When `original`
 * values are given (edit forms), a field the user left unchanged is not
 * validated and is returned as stored, so legacy data never blocks a save.
 */
export function checkContactFields(data: FormData, fields: ContactField[], original: Record<string, string | null | undefined> = {}) {
  const errors: FieldErrors = {};
  const values: Record<string, string | null> = {};
  for (const { name, kind, required } of fields) {
    const raw = String(data.get(name) ?? "").trim();
    const normalize = kind === "phone" ? normalizePhone : normalizeEmail;
    const stored = original[name];
    if (stored != null && raw === stored.trim()) { values[name] = stored || null; continue; }
    if (!raw) {
      if (required) errors[name] = kind === "phone" ? "Enter a phone number." : "Enter an email address.";
      values[name] = null;
      continue;
    }
    const message = kind === "phone" ? validatePhone(raw) : validateEmail(raw);
    if (message) errors[name] = message;
    values[name] = normalize(raw);
  }
  return { errors, values };
}

/** Warning for a stored value that predates validation, shown on edit forms. */
export function legacyFormatWarning(kind: "phone" | "email" | "nin", value?: string | null, nationality?: string | null) {
  if (!value) return undefined;
  const invalid = kind === "phone" ? validatePhone(value) : kind === "email" ? validateEmail(value) : validateNationalID(value, nationality);
  return invalid ? "This saved value doesn't match the expected format. Correct it if you can." : undefined;
}

/** Friendly messages for field errors returned by the API. */
export function apiFieldErrors(fields: Record<string, string> | undefined): FieldErrors {
  if (!fields) return {};
  const errors: FieldErrors = {};
  for (const [name, message] of Object.entries(fields)) {
    if (/already exists/i.test(message)) {
      errors[name] = name === "national_id_number" ? "This National ID is already registered to another member." : name === "email" ? "This email is already used by another account." : message;
    } else errors[name] = message.replace(/^[^:]+:\s*/, "");
  }
  return errors;
}

// ---- Raw API request bodies (Operations console) -------------------------

const phoneKeys = new Set(["phone_number", "primary_phone_number", "alternate_phone_number"]);

/**
 * Applies the form rules to any phone, email or National ID keys in a JSON
 * request body, at any depth. Returns the body with those values normalised,
 * plus one message per invalid value (e.g. "address.email: …").
 */
export function checkRequestBody(body: unknown): { body: unknown; errors: string[] } {
  const errors: string[] = [];
  const visit = (value: unknown, path: string): unknown => {
    if (Array.isArray(value)) return value.map((item, index) => visit(item, `${path}[${index}]`));
    if (!value || typeof value !== "object") return value;
    const record = value as Record<string, unknown>;
    const nationality = typeof record.nationality === "string" ? record.nationality : undefined;
    return Object.fromEntries(Object.entries(record).map(([key, item]) => {
      const at = path ? `${path}.${key}` : key;
      if (typeof item !== "string" || !item.trim()) return [key, visit(item, at)];
      if (phoneKeys.has(key)) { const message = validatePhone(item); if (message) errors.push(`${at}: ${message}`); return [key, message ? item : normalizePhone(item)]; }
      if (key === "email") { const message = validateEmail(item); if (message) errors.push(`${at}: ${message}`); return [key, message ? item : normalizeEmail(item)]; }
      // Without a nationality in the same object the stricter Ugandan rule applies.
      if (key === "national_id_number") { const message = validateNationalID(item, nationality ?? UGANDA); if (message) errors.push(`${at}: ${message}`); return [key, message ? item : normalizeNationalID(item)]; }
      return [key, visit(item, at)];
    }));
  };
  const checked = visit(body, "");
  return { body: checked, errors };
}

// ---- Validate on blur (as the NIN field does) ----------------------------

/**
 * Returns an onBlur handler that shows a phone/email message under the field
 * as soon as the user leaves it. A valid phone number is rewritten in place
 * to +256… (from a leading 0 or a bare 256). On edit forms pass the stored
 * value: an unchanged value is not checked, matching checkContactFields.
 */
export function contactBlurHandler(name: string, kind: "phone" | "email", setErrors: (update: (current: FieldErrors) => FieldErrors) => void, stored?: string | null) {
  return (event: { target: { value: string } }) => {
    const raw = event.target.value.trim();
    if (stored != null && raw === stored.trim()) return;
    const message = kind === "phone" ? validatePhone(raw) : validateEmail(raw);
    if (message) { setErrors((current) => ({ ...current, [name]: message })); return; }
    if (kind === "phone" && raw) event.target.value = normalizePhone(raw);
  };
}
