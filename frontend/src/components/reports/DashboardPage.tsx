import { CoPaymentsReport } from "./CoPaymentsReport";
import { ServiceUtilizationReport } from "./ServiceUtilizationReport";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { InlineNotification } from "@carbon/react";
import { UserMultiple, UserFollow, Renew, Umbrella, Hospital, ChartLine, Download, Information } from "@carbon/icons-react";
import { getDashboard, type DashboardReport } from "../../api/reports/dashboard";
import { hierarchyMatcher, percent, summarize, summarizeDemographics } from "./dashboardData";
import "./DashboardPage.css";
import { PremiumPaymentsReport } from "./PremiumPaymentsReport";
import { MembershipReport, type MembershipReportHandle, type MembershipReportStatus } from "./MembershipReport";
const empty: DashboardReport = { units: [], metrics: [], implementing_facilities: [] };
const number = (value: number) => value.toLocaleString("en-UG");
const dateString = (d: Date) => `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,"0")}-${String(d.getDate()).padStart(2,"0")}`;
const today = () => dateString(new Date());
const icons = [UserMultiple, UserFollow, UserMultiple, Renew, Umbrella, Hospital, ChartLine, ChartLine];
function IndicatorCard({ label, value, definition, note, index }: { label: string; value: string; definition: string; note: string; index: number }) {
  const [dismissed, setDismissed] = useState(false);
  const Icon = icons[index];
  const definitionID = `performance-definition-${index}`;
  return <article className={`performance-stat tone-${index}${dismissed ? " tooltip-dismissed" : ""}`} tabIndex={0} aria-describedby={definitionID}
    onMouseEnter={() => setDismissed(false)} onFocus={() => setDismissed(false)} onKeyDown={event => { if (event.key === "Escape") setDismissed(true); }}>
    <span className="performance-stat-icon" aria-hidden="true"><Icon size={26} /></span>
    <h2>{label}</h2><strong>{value}</strong><p className="performance-stat-note">{note}</p>
    <div className="performance-definition" id={definitionID} role="tooltip"><strong>{label}</strong><p>{definition}</p></div>
  </article>;
}
function Panel({ title, children, className = "", action }: { title: string; children: ReactNode; className?: string; action?: ReactNode }) {
  return <article className={`dashboard-card overview-panel ${className}`}><header><h2>{title}</h2>{action}</header>{children}</article>;
}
function EmptyReport({ children }: { children: ReactNode }) { return <div className="overview-unavailable"><Information size={22} /><p>{children}</p></div>; }
export function DemographicsChart({ metrics }: { metrics: DashboardReport["metrics"] }) {
  const [dimension, setDimension] = useState<"age" | "gender" | "education">("age");
  const tabs = [["age", "Age group"], ["gender", "Gender"], ["education", "Education"]] as const;
  const label = tabs.find(([key]) => key === dimension)![1];
  const values = summarizeDemographics(metrics, dimension);
  const ageGroups = ["0–4", "5–9", "10–14", "15–19", "20–24", "25–29", "30–34", "35–39", "40–44", "45–49", "50+"];
  const counts = new Map(values);
  const buckets: [string, number][] = dimension === "age" && values.length
    ? [...ageGroups.map(name => [name, counts.get(name) ?? 0] as [string, number]), ...values.filter(([name]) => !ageGroups.includes(name))]
    : values;
  const tick = Math.max(1, Math.ceil(Math.max(1, ...buckets.map(([, count]) => count)) / 4));
  const maximum = tick * 4;
  const width = Math.max(300, buckets.length * 48 + 40);
  const step = (width - 40) / Math.max(1, buckets.length);
  return <div className="overview-demographics">
    <div className="demographics-tabs" role="group" aria-label="Demographic breakdown">{tabs.map(([key, name]) => <button key={key} type="button" aria-pressed={key === dimension} className={key === dimension ? "selected" : ""} onClick={() => setDimension(key)}>{name}</button>)}</div>
    {buckets.length ? <div className="demographics-chart-container"><svg className="demographics-chart" viewBox={`0 0 ${width} 145`} role="img" aria-label={`${label} of registered members: ${buckets.map(([name, count]) => `${name}: ${number(count)}`).join(", ")}`}>
      {[0, 1, 2, 3, 4].map(index => <g key={index}><line x1="28" x2={width - 8} y1={112 - index * 23} y2={112 - index * 23} stroke="#e8edf3" /><text x="20" y={115 - index * 23} textAnchor="end">{number(index * tick)}</text></g>)}
      <line x1="28" x2="28" y1="20" y2="112" stroke="#d6e1ed" />
      {buckets.map(([name, count], index) => {
        const height = count / maximum * 92;
        const x = 28 + step * index + step / 2;
        return <g key={name}><rect x={x - step * .31} y={112 - height} width={step * .62} height={height} fill="#73b9ff"><title>{`${name}: ${number(count)} members`}</title></rect><text className="demographics-count" x={x} y={106 - height} textAnchor="middle">{number(count)}</text><text x={x} y="132" textAnchor="middle">{name}</text></g>;
      })}
    </svg></div> : <EmptyReport>No demographic breakdown available.</EmptyReport>}
  </div>;
}
export function FinancialSummary({ premiums, costs, available }: { premiums: number; costs: number; available: boolean }) {
  const difference = premiums - costs;
  const maximum = Math.max(1, premiums, costs);
  const currency = (value: number) => available ? `UGX ${number(value)}` : "—";
  return <div className="financial-summary">
    <div className="financial-totals">
      <div className="financial-total premiums"><span>Premiums collected</span><strong>{currency(premiums)}</strong></div>
      <div className="financial-total costs"><span>Utilization Costs</span><strong>{currency(costs)}</strong></div>
      <div className={`financial-total ${difference < 0 ? "negative" : "positive"}`}><span>Premiums less service costs</span><strong>{currency(difference)}</strong></div>
    </div>
    {available && <div className="financial-comparison" role="img" aria-label={`Premiums collected: ${currency(premiums)}. Utilization Costs: ${currency(costs)}.`}>
      {[["Premiums collected",premiums,"premiums"],["Covered service costs",costs,"costs"]].map(([label,value,tone]) => <div className="financial-bar-row" key={label}><span>{label}</span><div className="financial-bar-track"><i className={String(tone)} style={{width:`${Math.max(0,Number(value))/maximum*100}%`}} /></div><strong>{currency(Number(value))}</strong></div>)}
      <p className="financial-cost-share">{premiums > 0 ? `Service costs represent ${percent(costs,premiums)} of premiums collected.` : "No premiums collected in the selected period."}</p>
    </div>}
    <p className="overview-detail-note">Completed premium payments and recorded utilization Costs in the selected period and geography. The difference excludes other income and expenses.</p>
  </div>;
}
export function DashboardPage({ accountName, toolbarTarget }: { toolbarTarget?: HTMLElement | null; canAdminister?: boolean; accountName: string; onNavigate: (section: string) => void }) {
  const coPaymentsRef = useRef<MembershipReportHandle>(null);
  const [coPaymentsStatus, setCoPaymentsStatus] = useState<MembershipReportStatus>({ loading: true, error: "", updated: null });
  const utilizationRef = useRef<MembershipReportHandle>(null);
  const [utilizationStatus, setUtilizationStatus] = useState<MembershipReportStatus>({ loading: true, error: "", updated: null });
  const premiumsRef = useRef<MembershipReportHandle>(null);
  const [premiumsStatus, setPremiumsStatus] = useState<MembershipReportStatus>({ loading: true, error: "", updated: null });
  const membershipRef = useRef<MembershipReportHandle>(null);
  const [membershipStatus, setMembershipStatus] = useState<MembershipReportStatus>({ loading: true, error: "", updated: null });
  const [tab, setTab] = useState("overview");
  const [data, setData] = useState(empty), [loading, setLoading] = useState(true), [error, setError] = useState("");
  const [revision, setRevision] = useState(0), [start, setStart] = useState(`${today().slice(0,4)}-01-01`), [end, setEnd] = useState(today());
  const [period, setPeriod] = useState("Current Year");
  const [region, setRegion] = useState(""), [district, setDistrict] = useState(""), [facility, setFacility] = useState("");
  const [updated, setUpdated] = useState<Date | null>(null);
  useEffect(() => {
    const controller = new AbortController(); setLoading(true); setError("");
    getDashboard(start,end,controller.signal).then(report => { if (!controller.signal.aborted) { setData(report); setUpdated(new Date()); } }).catch((cause: Error) => { if (!controller.signal.aborted) { setData(empty); setError(cause.message); } }).finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [start,end,revision]);
  const inScope = useMemo(() => hierarchyMatcher(data.units), [data.units]);
  const scope = facility || district || region;
  const scoped = useMemo(() => data.metrics.filter(row => !scope || inScope(row.unit_id,Number(scope))), [data,scope,inScope]);
  const totals = summarize(scoped);
  const regions = data.units.filter(u => u.hierarchy_level === 2);
  const districts = data.units.filter(u => u.hierarchy_level === 3 && (!region || inScope(u.id,Number(region))));
  const facilities = data.units.filter(u => u.hierarchy_level === 6 && (!(district || region) || inScope(u.id,Number(district || region))));
  const implementing = data.implementing_facilities
    .filter(row => !scope || inScope(row.unit_id, Number(scope)))
    .reduce((sum, row) => sum + row.count, 0);
  const scopeName = data.units.find(u => u.id === Number(scope))?.org_unit_name ?? "All assigned facilities";
  const monthly = new Map<string,number>(); scoped.forEach(row => row.trend.forEach(p => monthly.set(p.month,(monthly.get(p.month) ?? 0)+p.enrolled)));
  const points = [...monthly].sort(([a],[b]) => a.localeCompare(b));
  const max = Math.max(1,...points.map(([,v]) => v));
  const available = !loading && !error;
  const cards = [
    ["Ever enrolled members",number(totals.enrolled),"Distinct current member records enrolled on or before the period end.",`${percent(totals.enrolled,totals.registered)} of registered members`],
    ["Currently enrolled members",number(totals.active),"Active, living members with an active package enrollment covering the period end. Uses current record statuses.",`${percent(totals.active,totals.registered)} of registered members`],
    ["Retention rate",percent(totals.active,totals.enrolled),"Currently enrolled members ÷ ever enrolled members × 100, using the selected reporting period end and organisation scope.","Currently enrolled / ever enrolled"],
    ["CBHF coverage","—","Active covered members ÷ target population for the selected geography × 100.","Target population not configured"],
    ["Implementing facilities",number(implementing),"Providers with an active scheme at their organisation unit, within your assigned scope and the selected geography.","Providers with active schemes"],
    ["Utilization rate",percent(totals.users,totals.active),"Distinct active members with services recorded in completed encounters during the period ÷ active members at period end × 100.","Active members accessing services"],
    ["Utilization ratio",percent(totals.costs,totals.premiums),"Utilization cost (covered service costs) ÷ premiums collected × 100 for the selected period and organisation scope. Undefined when no premiums are collected.","Utilization cost / premiums collected"],
  ];
  const changeScope = (update: () => void) => { update(); };
  const setPreset = (label: string) => {
    setPeriod(label); if (label === "Custom") return;
    const now = new Date(); let from = new Date(now.getFullYear(),0,1), to = now;
    if (label === "Current Month") from = new Date(now.getFullYear(),now.getMonth(),1);
    if (label === "Last Month") { from = new Date(now.getFullYear(),now.getMonth()-1,1); to = new Date(now.getFullYear(),now.getMonth(),0); }
    if (label === "Current Quarter") from = new Date(now.getFullYear(),Math.floor(now.getMonth()/3)*3,1);
    setStart(dateString(from)); setEnd(dateString(to));
  };
  const reportStatus = tab === "co-payments" ? coPaymentsStatus : tab === "utilization" ? utilizationStatus : tab === "premiums" ? premiumsStatus : tab === "membership" ? membershipStatus : { loading, error, updated };
  const navigation = (<div className="dashboard-report-tabs" role="group" aria-label="Dashboard reports">{["overview", "membership", "premiums", "co-payments", "utilization"].map(value => <button key={value} aria-pressed={tab === value} onClick={() => setTab(value)}>{value === "overview" ? "Overview" : value === "membership" ? "Membership" : value === "premiums" ? "Premiums" : value === "co-payments" ? "Top-ups" : "Utilization"}</button>)}</div>);
  const toolbar = (<header className="overview-toolbar"><div className="dashboard-header-navigation">{navigation}</div><div className="overview-toolbar-actions"><label>From<input type="date" value={start} max={end} onChange={e => { setStart(e.target.value); setPeriod("Custom"); }} /></label><span className="date-separator">–</span><label>To<input type="date" value={end} min={start} max={today()} onChange={e => { setEnd(e.target.value); setPeriod("Custom"); }} /></label>{tab !== "overview" && <button className="overview-export" onClick={() => tab === "co-payments" ? coPaymentsRef.current?.exportCSV() : tab === "utilization" ? utilizationRef.current?.exportCSV() : tab === "premiums" ? premiumsRef.current?.exportCSV() : tab === "membership" ? membershipRef.current?.exportCSV() : undefined} disabled={reportStatus.loading || !!reportStatus.error}><Download size={16} />Export</button>}</div></header>);
  const navigation = (<div className="dashboard-report-tabs" role="group" aria-label="Dashboard reports">{["overview", "membership", "premiums", "co-payments", "utilization"].map(value => <button key={value} aria-pressed={tab === value} onClick={() => setTab(value)}>{value === "overview" ? "Overview" : value === "membership" ? "Membership" : value === "premiums" ? "Premiums" : value === "co-payments" ? "Copayment" : "Utilization"}</button>)}</div>);
  const toolbar = (<header className="overview-toolbar"><div className="dashboard-header-navigation">{navigation}</div><div className="overview-toolbar-actions"><label>From<input type="date" value={start} max={end} onChange={e => { setStart(e.target.value); setPeriod("Custom"); }} /></label><span className="date-separator">–</span><label>To<input type="date" value={end} min={start} max={today()} onChange={e => { setEnd(e.target.value); setPeriod("Custom"); }} /></label><span className="overview-updated"><i />{reportStatus.loading ? "Updating…" : reportStatus.error ? "Update failed" : reportStatus.updated ? `Updated ${reportStatus.updated.toLocaleTimeString("en-UG",{hour:"2-digit",minute:"2-digit"})}` : "Not loaded"}</span><button className="overview-refresh" aria-label="Refresh dashboard" onClick={() => setRevision(v => v+1)} disabled={reportStatus.loading}><Renew size={17} /></button><button className="overview-export" onClick={() => tab === "co-payments" ? coPaymentsRef.current?.exportCSV() : tab === "utilization" ? utilizationRef.current?.exportCSV() : tab === "premiums" ? premiumsRef.current?.exportCSV() : tab === "membership" ? membershipRef.current?.exportCSV() : exportReport()} disabled={reportStatus.loading || !!reportStatus.error}><Download size={16} />Export</button></div></header>);
  return <div className="dashboard-page performance-dashboard" aria-label={`CBHF overview for ${accountName}`}>
    {toolbarTarget === undefined ? toolbar : toolbarTarget ? createPortal(toolbar,toolbarTarget) : null}
    <section className="performance-filters" aria-label="Dashboard filters">
      <label>Region<select value={region} onChange={e => changeScope(() => { setRegion(e.target.value); setDistrict(""); setFacility(""); })}><option value="">All assigned regions</option>{regions.map(u => <option key={u.id} value={u.id}>{u.org_unit_name}</option>)}</select></label>
      <label>District<select value={district} onChange={e => changeScope(() => { setDistrict(e.target.value); setFacility(""); })}><option value="">All assigned districts</option>{districts.map(u => <option key={u.id} value={u.id}>{u.org_unit_name}</option>)}</select></label>
      <label>Facility<select value={facility} onChange={e => changeScope(() => setFacility(e.target.value))}><option value="">All assigned facilities</option>{facilities.map(u => <option key={u.id} value={u.id}>{u.org_unit_name}</option>)}</select></label>
      <div className="overview-periods" aria-label="Reporting period">{["Current Month","Last Month","Current Quarter","Current Year","Custom"].map(label => <button key={label} className={period===label ? "selected" : ""} aria-pressed={period===label} onClick={() => setPreset(label)}>{label}</button>)}</div>
      {scope && <button className="overview-reset" onClick={() => changeScope(() => { setRegion(""); setDistrict(""); setFacility(""); })}>Reset geography</button>}
    </section>
    <div hidden={tab !== "co-payments"}><CoPaymentsReport units={data.units} start={start} end={end} scope={scope} revision={revision} reportRef={coPaymentsRef} onStatusChange={setCoPaymentsStatus} /></div>
    <div hidden={tab !== "utilization"}><ServiceUtilizationReport units={data.units} start={start} end={end} scope={scope} revision={revision} reportRef={utilizationRef} onStatusChange={setUtilizationStatus} /></div>
    <div hidden={tab !== "membership"}><MembershipReport units={data.units} start={start} end={end} scope={scope} revision={revision} reportRef={membershipRef} onStatusChange={setMembershipStatus} /></div>
    <div hidden={tab !== "premiums"}><PremiumPaymentsReport units={data.units} start={start} end={end} scope={scope} revision={revision} reportRef={premiumsRef} onStatusChange={setPremiumsStatus} /></div>
    <div className="overview-dashboard-content" hidden={tab !== "overview"}>
    {error && <div className="performance-error"><InlineNotification kind="error" lowContrast title="Could not load dashboard" subtitle={error} hideCloseButton /><button onClick={() => setRevision(v => v+1)}>Try again</button></div>}
    <section className="performance-stats" aria-label="Performance indicators" aria-busy={loading}>{cards.map(([label,value,definition,note],index) => <IndicatorCard key={label} label={label} value={available ? value : "—"} definition={definition} note={available ? note : "Awaiting dashboard data"} index={index+1} />)}</section>
    <section className="overview-primary">
      <Panel title="Member demographics"><p className="overview-detail-note">Registered members · age at period end</p>{loading ? <p className="performance-empty" role="status">Loading demographics…</p> : error ? <EmptyReport>Demographics could not be loaded.</EmptyReport> : !totals.registered ? <EmptyReport>No registered members in this scope.</EmptyReport> : <DemographicsChart metrics={scoped} />}</Panel>
      <Panel title="Enrollment trend" className="performance-enrollment"><div className="performance-legend"><i />Cumulative members</div>{loading ? <p className="performance-empty" role="status">Loading enrollment…</p> : points.length ? <svg viewBox="0 0 420 220" role="img" aria-label={`Cumulative enrollment: ${points.map(([m,v]) => `${m}: ${v}`).join(", ")}`}>
        {[0,.25,.5,.75,1].map(f => <g key={f}><line x1="35" x2="400" y1={175-f*140} y2={175-f*140} stroke="#e8edf3" /><text x="27" y={179-f*140} textAnchor="end">{number(Math.round(max*f))}</text></g>)}
        <polyline fill="none" stroke="#0869ad" strokeWidth="2.5" points={points.map(([,v],i) => `${35+i/Math.max(1,points.length-1)*365},${175-v/max*140}`).join(" ")} />
        {points.map(([m,v],i) => <g key={m}><circle cx={35+i/Math.max(1,points.length-1)*365} cy={175-v/max*140} r="4" fill="#0869ad"><title>{m}: {number(v)} members</title></circle><text x={35+i/Math.max(1,points.length-1)*365} y="199" textAnchor="middle">{new Date(`${m}-01T12:00:00`).toLocaleDateString("en-UG",{month:"short"})}</text></g>)}
      </svg> : <p className="performance-empty">No enrollment records for this scope.</p>}</Panel>

    </section>

    <section className="overview-bottom">
      <Panel title="Financial performance"><FinancialSummary premiums={totals.premiums} costs={totals.costs} available={available} /></Panel>

    </section>
    </div>
  </div>;
}
