import { useEffect, useState } from "react";
import { Select, SelectItem } from "@carbon/react";
import { listNationalities } from "../../api/nationalities";
import { UGANDA, isUgandan } from "../../validation";

/** Maps a stored nationality to its dropdown value; legacy "Ugandan" becomes UGANDA. */
export const nationalityOption = (stored?: string | null) => (isUgandan(stored) || !stored ? UGANDA : stored);

/**
 * Nationality dropdown whose options come from the API's NATIONALITIES setting
 * (East African Community countries by default).
 * A stored value missing from that list is kept as an option so editing a
 * member never silently changes it.
 */
export function NationalitySelect({ id, value, onChange }: { id: string; value: string; onChange: (value: string) => void }) {
  const [countries, setCountries] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  useEffect(() => {
    listNationalities().then(setCountries).catch((cause: Error) => setError(cause.message)).finally(() => setLoading(false));
  }, []);
  const options = countries.includes(value) || !value ? countries : [value, ...countries];
  return <Select id={id} name="nationality" labelText="Nationality" value={value} onChange={(event) => onChange(event.target.value)} disabled={loading} invalid={Boolean(error)} invalidText={error ? `Could not load countries: ${error}` : undefined} required>
    {loading && <SelectItem value={value} text="Loading countries…" />}
    {!loading && options.map((country) => <SelectItem key={country} value={country} text={country} />)}
  </Select>;
}
