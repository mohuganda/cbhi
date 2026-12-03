/** Shows a number with thousands separators, e.g. 1234567.5 → "1,234,567.5". */
export function formatNumber(value: number | null | undefined, options: { decimals?: number } = {}): string {
  if (value == null || Number.isNaN(value)) return "";
  const { decimals } = options;
  return value.toLocaleString("en-UG", decimals === undefined ? { maximumFractionDigits: 2 } : { minimumFractionDigits: decimals, maximumFractionDigits: decimals });
}

/** Shows an amount with thousands separators and two decimal places, e.g. "1,500.00". */
export const formatAmount = (value: number | null | undefined) => formatNumber(value, { decimals: 2 });

/** Removes thousands separators from typed text, e.g. "1,234.5" → "1234.5". */
export const stripSeparators = (text: string) => text.replace(/,/g, "");

/**
 * Formats text as the user types: keeps digits and one decimal point, groups
 * thousands with commas, and limits the whole and decimal digits.
 */
export function formatTypedNumber(raw: string, { decimals = 2, maxDigits = 13 }: { decimals?: number; maxDigits?: number } = {}): string {
  const cleaned = raw.replace(decimals > 0 ? /[^\d.]/g : /\D/g, "");
  const dot = cleaned.indexOf(".");
  const whole = (dot === -1 ? cleaned : cleaned.slice(0, dot)).replace(/^0+(?=\d)/, "").slice(0, maxDigits);
  const grouped = whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return dot === -1 ? grouped : `${grouped || "0"}.${cleaned.slice(dot + 1).replace(/\./g, "").slice(0, decimals)}`;
}
