import { useState } from "react";
import { FormattedNumberInput } from "../layout/FormattedNumberInput";
import { Group } from "@carbon/icons-react";
import { FormSection } from "../layout/Registration";
import { formatNumber } from "../../utils/numberFormat";
import "./GroupMembershipFields.css";

type GroupCounts = {
  total_members?: number | null;
  male_members?: number | null;
  female_members?: number | null;
};
const fields = [
  ["total_members", "Total group members"],
  ["male_members", "Male members"],
  ["female_members", "Female members"],
] as const;

export function readGroupMembershipCounts(data: FormData): Required<GroupCounts> {
  const values = Object.fromEntries(fields.map(([key]) => [key, String(data.get(key) ?? "").trim() === "" ? null : Number(data.get(key))])) as Required<GroupCounts>;
  if (fields.some(([key]) => (key === "total_members" && values[key] === null) || (values[key] !== null && (!Number.isInteger(values[key]) || values[key]! < 0 || values[key]! > 2147483647)))) {
    throw new Error("Enter a non-negative whole number for each membership count.");
  }
  if ((values.male_members === null) !== (values.female_members === null)) {
    throw new Error("Enter both male and female counts, or leave both blank when unavailable.");
  }
  if (values.male_members !== null && values.total_members !== values.male_members + values.female_members!) {
    throw new Error("Gender counts must add up to total group members.");
  }
  return values;
}

export function GroupMembershipFields({ id, counts = {} }: { id: string; counts?: GroupCounts }) {
  const [values, setValues] = useState(() => Object.fromEntries(fields.map(([key]) => [key, counts[key]?.toString() ?? ""])) as Record<keyof GroupCounts, string>);
  const complete = fields.every(([key]) => values[key] !== "");
  const genderTotal = Number(values.male_members) + Number(values.female_members);
  const mismatch = complete && Number(values.total_members) !== genderTotal;
  return <FormSection id={id} title="Group membership" icon={<Group size={19} />}>
    <div className="member-section-grid group-membership-grid">{fields.map(([key, label]) => <FormattedNumberInput
      key={key} id={`${id}-${key}`} name={key} labelText={label} decimals={0} maxDigits={10} maxValue={2147483647} required={key === "total_members" || (key === "male_members" ? values.female_members !== "" : values.male_members !== "")} size="sm"
      value={values[key]} onValueChange={value => setValues(current => ({ ...current, [key]: value }))}
      invalid={key === "total_members" && mismatch} invalidText={`Gender counts currently add up to ${formatNumber(genderTotal)}.`}
    />)}</div>
  </FormSection>;
}
