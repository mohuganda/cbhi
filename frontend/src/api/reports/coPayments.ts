import { getJSON } from "../client";
export type CoPaymentRow = {
  id: number; member_id: number; member_number: string | null; age: number | null; sex: string | null;
  household_id: string | null; co_payment: number; service_type: string; scheme: string; group_name: string;
  unit_id: number; facility_name: string; facility_type: string; facility_category: string; bureau: string;
  date: string; cover_period: string | null; payment_method: string | null; receipt_number: string | null;
};
export function getCoPayments(start: string, end: string, signal?: AbortSignal) {
  return getJSON<CoPaymentRow[]>(`/api/v1/dashboard/co-payments?${new URLSearchParams({ start, end })}`, { signal });
}
