import { useQuery } from "@tanstack/react-query";
import {
 Bar, BarChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis,
} from "recharts";
import { RefreshCw } from "lucide-react";
import { api } from "./api";
import { useCatalog } from "./home";
import { Button, ErrorNote, Pill } from "./ui";

type Summary = {
 confirmedMs: number; premiumMs: number; sponsoredMs: number; chargedMs: number;
 groupMs: number; uniqueViewers: number; parties: number; simulatedPurchases: number;
 purchasingAccounts: number; partyCreations: number;
};
type Content = Pick<Summary, "confirmedMs" | "premiumMs" | "sponsoredMs" | "chargedMs" | "groupMs" | "uniqueViewers" | "parties"> & { contentId: string };
type Report = {
 source: string; sandbox: boolean; asOf: string; summary: Summary; content: Content[];
 daily: Array<{day: string; confirmedMs: number; chargedMs: number}>;
 pipeline: {pendingPublication: number; pendingAnalytics: number; oldestPendingSeconds: number; failedPublication: number; deadLetters: number};
 intervalCount: number; intervalLimit: number;
};
function duration(ms: number) {
 if (ms < 60000) return (ms / 1000).toFixed(1) + " s";
 if (ms < 3600000) return (ms / 60000).toFixed(2) + " min";
 return (ms / 3600000).toFixed(2) + " h";
}
export function ProductAnalytics({operatorKey, runId}: {operatorKey: string; runId: string}) {
 const catalog = useCatalog();
 const query = useQuery({
  queryKey: ["product-analytics", operatorKey, runId],
  queryFn: ({signal}) => api<Report>("/demo/operator/analytics", undefined, {operatorKey, signal}),
  refetchInterval: 5000, retry: false,
 });
 const report = query.isError ? undefined : query.data;
 const titles = new Map(catalog.data?.map(item => [item.id, item.title]));
 const content = report?.content.map(item => ({
  ...item, title: titles.get(item.contentId) || item.contentId,
  premiumMinutes: item.premiumMs / 60000, sponsoredMinutes: item.sponsoredMs / 60000,
 }));
 const daily = report?.daily.map(day => ({...day, viewerMinutes: day.confirmedMs / 60000, debitMinutes: day.chargedMs / 60000}));
 return <section className="analytics-section" aria-labelledby="analytics-title">
  <div className="section-heading">
   <div><p className="eyebrow">CURRENT SANDBOX RUN · CLICKHOUSE</p><h2 id="analytics-title">Product analytics</h2></div>
   <Button variant="secondary" disabled={query.isFetching} onClick={() => void query.refetch()}>
    <RefreshCw size={16}/> Refresh analytics
   </Button>
  </div>
  <p className="muted">Server-confirmed viewing for all entitlement classes. Updates every five seconds; queued events can arrive later.</p>
  {query.isPending && <p role="status">Loading analytics…</p>}
  <ErrorNote>{query.isError && <><strong>Analytics unavailable.</strong> Viewing authority remains independent. Restore the worker or ClickHouse and refresh. Query limits also fail visibly; partial totals are never shown.</>}</ErrorNote>
  {report && <>
   <div className="analytics-stats">
    <div className="panel"><span>Confirmed viewing</span><strong>{duration(report.summary.confirmedMs)}</strong><small>All viewers, including Premium</small></div>
    <div className="panel"><span>Unique viewers</span><strong>{report.summary.uniqueViewers}</strong><small>{report.summary.parties} viewed parties</small></div>
    <div className="panel"><span>Group overlap</span><strong>{duration(report.summary.groupMs)}</strong><small>≥2 distinct playing accounts per room/title</small></div>
    <div className="panel"><span>Sponsored quota debit</span><strong>{duration(report.summary.chargedMs)}</strong><small>Premium viewing has zero debit</small></div>
    <div className="panel"><span>Simulated purchases</span><strong data-testid="simulated-purchases">{report.summary.simulatedPurchases}</strong><small>{report.summary.purchasingAccounts} purchasing accounts · sandbox only</small></div>
   </div>
   <div className="notice"><Pill>SANDBOX</Pill><span>Purchases are simulated. Counts show observed events, without a causal conversion claim. Uninstrumented invitation/auth funnel steps are omitted.</span></div>
   <div className="panel analytics-pipeline" aria-label="Analytics delivery pipeline">
    <h3>Delivery pipeline</h3>
    <dl>
     <div><dt>Awaiting publication</dt><dd>{report.pipeline.pendingPublication}</dd></div>
     <div><dt>Awaiting analytics receipt</dt><dd>{report.pipeline.pendingAnalytics}</dd></div>
     <div><dt>Oldest pending event</dt><dd>{report.pipeline.oldestPendingSeconds.toFixed(1)} s</dd></div>
     <div><dt>Publication failures</dt><dd>{report.pipeline.failedPublication}</dd></div>
     <div><dt>Analytics dead letters</dt><dd>{report.pipeline.deadLetters}</dd></div>
    </dl>
    <p className="muted">{report.pipeline.pendingAnalytics > 0 ? "Events are pending; the charts may lag behind the app." : "No pending analytics receipts at the last check."}</p>
   </div>
   {report.summary.confirmedMs === 0 ? <div className="panel"><h3>No confirmed viewing yet.</h3><p>Play a room with real browser viewers, then wait for validated intervals and queued ingestion. Preparing a scenario alone does not create viewing.</p></div> : <>
    <div className="analytics-charts">
     <section className="panel chart-panel"><h3>Content popularity · viewer minutes</h3>
      <ResponsiveContainer width="100%" height={260}><BarChart data={content}>
       <CartesianGrid stroke="#263044"/><XAxis dataKey="title" stroke="#8794ad"/><YAxis stroke="#8794ad"/><Tooltip/>
       <Bar name="Premium minutes" dataKey="premiumMinutes" fill="#8b7bf7" stackId="viewing"/>
       <Bar name="Sponsored minutes" dataKey="sponsoredMinutes" fill="#40c9be" stackId="viewing"/>
      </BarChart></ResponsiveContainer>
     </section>
     <section className="panel chart-panel"><h3>Confirmed viewing and debit · UTC day</h3>
      <ResponsiveContainer width="100%" height={260}><LineChart data={daily}>
       <CartesianGrid stroke="#263044"/><XAxis dataKey="day" stroke="#8794ad"/><YAxis stroke="#8794ad"/><Tooltip/>
       <Line name="Viewer minutes" dataKey="viewerMinutes" stroke="#8b7bf7"/>
       <Line name="Debit minutes" dataKey="debitMinutes" stroke="#40c9be"/>
      </LineChart></ResponsiveContainer>
     </section>
    </div>
    <div className="panel analytics-table"><table>
     <caption>Content viewing · immutable title attribution</caption>
     <thead><tr><th scope="col">Title</th><th scope="col">Viewers</th><th scope="col">Parties</th><th scope="col">Confirmed</th><th scope="col">Group overlap</th><th scope="col">Quota debit</th></tr></thead>
     <tbody>{content?.map(item => <tr key={item.contentId}>
      <th scope="row">{item.title}</th><td>{item.uniqueViewers}</td><td>{item.parties}</td><td>{duration(item.confirmedMs)}</td><td>{duration(item.groupMs)}</td><td>{duration(item.chargedMs)}</td>
     </tr>)}</tbody>
    </table></div>
   </>}
   <p className="muted">{report.summary.partyCreations} recorded party creation events · {report.intervalCount.toLocaleString()} canonical confirmed intervals.
    {" "}Domain time: {new Date(report.asOf).toLocaleString()}. Current run, unexpired events only (up to 30 days). Sandbox query limit: {report.intervalLimit.toLocaleString()} intervals.
   </p>
  </>}
 </section>;
}
