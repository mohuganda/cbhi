import { useEffect, useState } from "react";
import { Button, InlineLoading } from "@carbon/react";
import { Security } from "@carbon/icons-react";
import { listPolicies, type PolicyRecord } from "../../api/resources";

/** A package's premiums as "1,000.00 / monthly", or "Not configured". */
export function premiumSummary(item: Pick<PolicyRecord, "premiums">) {
  return item.premiums?.map((premium) => `${premium.premium_amount.toLocaleString("en-UG", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} / ${premium.payment_frequency.toLowerCase().replaceAll("_", "-")}`).join("; ") || "Not configured";
}

export function SchemePackagesPanel({ schemeID, refreshKey }: { schemeID: number; refreshKey: number }) {
  const [packages, setPackages] = useState<PolicyRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError("");
    listPolicies().then((items) => {
      if (!cancelled) setPackages(items.filter((item) => item.scheme_id === schemeID));
    }).catch((cause: Error) => {
      if (!cancelled) setError(cause.message);
    }).finally(() => {
      if (!cancelled) setLoading(false);
    });
    return () => { cancelled = true; };
  }, [schemeID, refreshKey, revision]);

  return <section className="member-dependants">
    <header><Security size={18} /><h3>Packages</h3><span>{loading || error ? "—" : packages.length}</span></header>
    {loading ? <InlineLoading description="Loading packages…" /> : error ? <>
      <p className="dependants-error" role="alert">{error}</p>
      <Button kind="ghost" size="sm" onClick={() => setRevision((value) => value + 1)}>Retry</Button>
    </> : packages.length ? <div className="dependants-table-wrap"><table>
      <thead><tr><th>Package</th><th>Premium (UGX)</th></tr></thead>
      <tbody>{packages.map((item) => <tr key={item.id}>
        <td><strong>{item.name}</strong><small>{item.policy_code}</small></td>
        <td>{premiumSummary(item)}</td>
      </tr>)}</tbody>
    </table></div> : <p>No packages have been added to this scheme.</p>}
  </section>;
}
