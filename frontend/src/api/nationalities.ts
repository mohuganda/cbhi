import { getJSON } from "./client";

/** Member Nationality options, configured on the API with NATIONALITIES. */
export function listNationalities() {
  return getJSON<string[]>("/api/v1/nationalities");
}
