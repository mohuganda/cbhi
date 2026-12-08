import { useEffect, useState } from "react";
import { Button, InlineLoading } from "@carbon/react";
import { Medication } from "@carbon/icons-react";
import { getPackage, type PackageDetails } from "../../api/resources";

type PackageService = PackageDetails["services"][number];

/** The services in a package, in a list that scrolls once it is taller than the panel allows. */
export function PackageServiceList({ services }: { services: PackageService[] }) {
  if (!services.length) return <p>No services have been added to this package.</p>;
  return <ul className="package-services-list" tabIndex={0} aria-label="Package services">
    {services.map((service) => <li key={service.service_id}><strong>{service.service_name}</strong><small>{service.service_code}</small></li>)}
  </ul>;
}

export function PackageServicesPanel({ packageID, refreshKey }: { packageID: number; refreshKey: number }) {
  const [services, setServices] = useState<PackageService[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError("");
    getPackage(packageID).then((item) => {
      if (!cancelled) setServices([...(item.services ?? [])].sort((a, b) => a.service_name.localeCompare(b.service_name)));
    }).catch((cause: Error) => {
      if (!cancelled) setError(cause.message);
    }).finally(() => {
      if (!cancelled) setLoading(false);
    });
    return () => { cancelled = true; };
  }, [packageID, refreshKey, revision]);

  return <section className="member-dependants package-services">
    <header><Medication size={18} /><h3>Services</h3><span>{loading || error ? "—" : services.length}</span></header>
    {loading ? <InlineLoading description="Loading services…" /> : error ? <>
      <p className="dependants-error" role="alert">{error}</p>
      <Button kind="ghost" size="sm" onClick={() => setRevision((value) => value + 1)}>Retry</Button>
    </> : <PackageServiceList services={services} />}
  </section>;
}
