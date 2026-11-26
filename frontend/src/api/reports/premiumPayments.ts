import { getJSON } from "../client";

export type PremiumPaymentRow = {
  invoice_id: number; payment_id: number | null; member_id: number; member_number: string | null;
  age: number | null; sex: string | null; household_id: string; household_size: number;
  household_payment: number; premium_paid: number; balance: number | null; payment_status: string;
  scheme: string; unit_id: number; group_name: string; facility_name: string;
  facility_type: string; facility_category: string; bureau: string; date: string;
  cover_start: string; cover_end: string; cover_period: string | null; payment_method: string | null;
};
export function getPremiumPayments(start: string, end: string, signal?: AbortSignal) {
  return getJSON<PremiumPaymentRow[]>(`/api/v1/dashboard/premium-payments?${new URLSearchParams({ start, end })}`, { signal });
}
