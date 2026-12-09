import { getJSON } from "./client";

export type RevenueEntry = { type: string; category: string; source: string; entity_name: string; amount: number; description: string };
export type CostEntry = { type: string; amount: number; description?: string };
export const administrativeCostTypeLabel = (entry: CostEntry) => entry.type === "Other" && entry.description ? `Other: ${entry.description}` : entry.type;
export const administrativeCostEntries = (cost: AdministrativeCost): CostEntry[] => cost.details?.costs?.length ? cost.details.costs : [{ type: cost.details?.cost_type ?? "", amount: cost.amount }];
export type FinancialDetails = { record_id?: number; scheme_id?: string; scheme_name?: string; district?: string; region?: string; facility_name?: string; period_date?: string; onboard_date?: string; cost_type?: string; costs?: CostEntry[]; hr_cost: number; revenues?: RevenueEntry[] | null };
export type AdministrativeCost = {
  details?: FinancialDetails;
  id: number;
  organisation_unit_id: number;
  organisation_name: string;
  month: string;
  amount: number;
  /** Missing only from responses of older servers. */
  created_at?: string;
  updated_at: string;
};
export function listAdministrativeCosts() {
  return getJSON<AdministrativeCost[]>("/api/v1/administrative-costs");
}
export function saveAdministrativeCost(month: string, amount: number, details?: FinancialDetails) {
  return getJSON<AdministrativeCost>("/api/v1/administrative-costs", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ month, amount, details }),
  });
}

export function deleteAdministrativeCost(id: number) {
  return getJSON<{ deleted: boolean }>(`/api/v1/administrative-costs/${id}`, { method: "DELETE" });
}
