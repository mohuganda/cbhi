import { getJSON } from "./client";

export const deletableResources = ["users", "members", "groups", "group-types", "group-members", "organisations", "organisation-types", "organisation-units", "locations", "schemes", "policies", "policy-members", "policy-services", "policy-premiums", "providers", "provider-services", "services", "encounters", "service-utilizations", "relationship-types"] as const;
export type DeletableResource = typeof deletableResources[number];
export function deleteRecord(resource: DeletableResource, id: number | string) {
  return getJSON<{ is_current: false }>(`/api/v1/${resource}/${encodeURIComponent(id)}`, { method: "DELETE" });
}

// Report individual failures without hiding successful deletes in a batch.
export async function deleteRecords(resource: DeletableResource, ids: Array<number | string>) {
  const results = await Promise.allSettled(ids.map((id) => deleteRecord(resource, id)));
  return {
    deleted: results.filter((result) => result.status === "fulfilled").length,
    errors: results.flatMap((result) => result.status === "rejected" ? [result.reason instanceof Error ? result.reason.message : "Could not delete record."] : []),
  };
}
