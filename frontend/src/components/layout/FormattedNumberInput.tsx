import { useEffect, useRef, useState, type ChangeEvent, type ComponentProps } from "react";
import { TextInput } from "@carbon/react";
import { formatTypedNumber, stripSeparators } from "../../utils/numberFormat";

type FormatOptions = { decimals?: number; maxDigits?: number };
type ValueOptions = FormatOptions & { value?: string; defaultValue?: string | number | null; onValueChange?: (value: string) => void; minValue?: number; maxValue?: number };

/**
 * Keeps a number field showing commas while the user types. `value` and
 * `onValueChange` use the plain number text without commas, e.g. "1234.5".
 */
export function useFormattedNumber({ value, defaultValue, onValueChange, minValue, maxValue, decimals = 2, maxDigits = 13 }: ValueOptions) {
  const initial = defaultValue == null || defaultValue === "" ? "" : stripSeparators(formatTypedNumber(String(defaultValue), { decimals, maxDigits }));
  const [ownValue, setOwnValue] = useState(initial);
  const raw = value ?? ownValue;
  const ref = useRef<HTMLInputElement>(null);
  // Blocks the form from submitting a value outside minValue–maxValue, as a number input's min and max did.
  useEffect(() => {
    const number = Number(raw);
    const message = raw === "" ? ""
      : minValue !== undefined && number < minValue ? `Enter ${minValue.toLocaleString("en-UG")} or more.`
      : maxValue !== undefined && number > maxValue ? `Enter ${maxValue.toLocaleString("en-UG")} or less.` : "";
    ref.current?.setCustomValidity(message);
  }, [raw, minValue, maxValue]);
  function onChange(event: ChangeEvent<HTMLInputElement>) {
    const { value: typed, selectionStart } = event.target;
    // Keep the caret after the same digit once commas are added or removed.
    const digitsBefore = typed.slice(0, selectionStart ?? typed.length).replace(/[^\d.]/g, "").length;
    const next = formatTypedNumber(typed, { decimals, maxDigits });
    const nextRaw = stripSeparators(next);
    if (value === undefined) setOwnValue(nextRaw);
    onValueChange?.(nextRaw);
    requestAnimationFrame(() => {
      const input = ref.current; if (!input || document.activeElement !== input) return;
      let caret = 0; for (let seen = 0; caret < next.length && seen < digitsBefore; caret++) if (next[caret] !== ",") seen++;
      input.setSelectionRange(caret, caret);
    });
  }
  return { raw, inputProps: { ref, value: formatTypedNumber(raw, { decimals, maxDigits }), onChange, inputMode: decimals > 0 ? "decimal" as const : "numeric" as const, autoComplete: "off" } };
}

type Props = Omit<ComponentProps<typeof TextInput>, "type" | "value" | "defaultValue" | "onChange" | "min" | "max" | "step"> & ValueOptions;

/**
 * A Carbon text input for amounts and counts that shows commas as the user
 * types. The form still submits the plain number under `name`.
 */
export function FormattedNumberInput({ name, value, defaultValue, onValueChange, minValue, maxValue, decimals, maxDigits, ...props }: Props) {
  const { raw, inputProps } = useFormattedNumber({ value, defaultValue, onValueChange, minValue, maxValue, decimals, maxDigits });
  return <>
    <TextInput {...props} {...inputProps} />
    {name && <input type="hidden" name={name} value={raw} />}
  </>;
}
