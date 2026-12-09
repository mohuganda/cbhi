import { getJSON } from "./client";
import type {
  CreatedGroup,
  GroupRegistrationPayload,
  GroupType,
} from "../types/api";

export function listActiveGroupTypes() {
  return getJSON<GroupType[]>("/api/v1/group-types?status=active");
}

export function registerGroup(payload: GroupRegistrationPayload) {
  return getJSON<CreatedGroup>("/api/v1/groups", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
}

export type GroupUpdatePayload = {
  total_members?: number | null;
  male_members?: number | null;
  female_members?: number | null;

  group_name: string; group_type: string;
  registration_date?: string | null; registration_number?: string | null;
  phone_number?: string | null; email?: string | null; status: string;
  is_current: boolean; updated_by: string;
};

export function updateGroup(id: number, payload: GroupUpdatePayload) {
  return getJSON<CreatedGroup>(`/api/v1/groups/${id}`, {
    method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload),
  });
}
