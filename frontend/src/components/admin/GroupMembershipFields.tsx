import { useState } from "react";
import { FormattedNumberInput } from "../layout/FormattedNumberInput";
import { Group } from "@carbon/icons-react";
import { FormSection } from "../layout/Registration";
import "./GroupMembershipFields.css";

type GroupCounts = {
  total_members?: number | null;
  male_members?: number | null;
  female_members?: number | null;
};
type CountField = keyof GroupCounts;
export type CountValues = Record<CountField, string>;
const fields = [
  ["total_members", "Total group members"],
  ["male_members", "Male members"],
  ["female_members", "Female members"],
] as const;

function parseCount(value: string): number | null {
  return value.trim() === "" ? null : Number(value);
}

/**
 * When total membership is known, entering one gender count fills in the
 * other so the pair always adds up to the total. Editing the total fills any
 * single gender count that is already present. Invalid or out-of-range input
 * leaves the counterpart untouched.
 */
export function autoFillGroupCounts(values: CountValues, changed: CountField): CountValues {
  const next = { ...values };
  const total = parseCount(next.total_members);
  if (total === null || !Number.isInteger(total) || total < 0) return next;
  const fill = (from: CountField, to: CountField) => {
    const count = parseCount(next[from]);
    if (count !== null && Number.isInteger(count) && count >= 0 && count <= total) {
      next[to] = String(total - count);
    }
  };
  if (changed === "male_members") fill("male_members", "female_members");
  else if (changed === "female_members") fill("female_members", "male_members");
  else if (changed === "total_members") {
    const male = parseCount(next.male_members);
    const female = parseCount(next.female_members);
    if (male !== null && female === null) fill("male_members", "female_members");
    else if (female !== null && male === null) fill("female_members", "male_members");
  }
  return next;
}

export function readGroupMembershipCounts(data: FormData): Required<GroupCounts> {
  const values = Object.fromEntries(fields.map(([key]) => [key, String(data.get(key) ?? "").trim() === "" ? null : Number(data.get(key))])) as Required<GroupCounts>;
  if (fields.some(([key]) => (key === "total_members" && values[key] === null) || (values[key] !== null && (!Number.isInteger(values[key]) || values[key]! < 0 || values[key]! > 2147483647)))) {
    throw new Error("Enter a non-negative whole number for each membership count.");
  }
  return values;
}

export function GroupMembershipFields({ id, counts = {} }: { id: string; counts?: GroupCounts }) {
  const [values, setValues] = useState(() => Object.fromEntries(fields.map(([key]) => [key, counts[key]?.toString() ?? ""])) as CountValues);
  return <FormSection id={id} title="Group membership" icon={<Group size={19} />}>
    <div className="member-section-grid group-membership-grid">{fields.map(([key, label]) => <FormattedNumberInput
      key={key} id={`${id}-${key}`} name={key} labelText={label} decimals={0} maxDigits={10} maxValue={2147483647} required={key === "total_members"} size="sm"
      value={values[key]} onValueChange={value => setValues(current => autoFillGroupCounts({ ...current, [key]: value }, key))}
    />)}</div>
  </FormSection>;
}
