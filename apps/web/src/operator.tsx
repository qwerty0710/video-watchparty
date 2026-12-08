import { PremiumAccess } from "./premium-access";
import { ProductAnalytics } from "./product-analytics";
import { ServiceScenarios } from "./service-scenarios";
import { useAuth } from "./auth";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  Activity,
  Clock,
  RefreshCw,
  ShieldAlert,
  SlidersHorizontal,
} from "lucide-react";
import { api, errorText } from "./api";
import { Button, ErrorNote, Field, Pill } from "./ui";
const scenarios = [
  "clean-start",
  "welcome",
  "concurrent",
  "near-quota",
  "exhausted",
  "capacity",
  "unused",
  "used",
  "expiry",
  "rolling",
  "live",
  "steady-authority",
  "lost-buffer-pause",
  "premium-metrics",
  "title-switch-late",
];
const faults = [
  "host.transport.drop",
  "host.pause.drop",
  "authority.delivery.reorder",
  "measurement.delivery.delay",
  "playback.delivery.delay",
  "playback.delivery.reorder",
  "quota.renewal.fail",
  "quota.ack.drop",
  "outbox.pause",
  "retention.pause",
  "media.unavailable",
  "live.discontinuity",
];
type State = Record<string, unknown>;
function safe(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(safe);
  if (value && typeof value === "object")
    return Object.fromEntries(
      Object.entries(value)
        .filter(
          ([key]) =>
            !/email|token|secret|password|body|message|cookie|url/i.test(key),
        )
        .map(([key, val]) => [key, safe(val)]),
    );
  return value;
}
function StateTable({ value }: { value: unknown }) {
  const clean = safe(value);
  if (clean === undefined || clean === null)
    return <p className="muted">No records reported.</p>;
  const rows = Array.isArray(clean) ? clean : [clean];
  return (
    <div className="state-records">
      {rows.length === 0 ? (
        <p className="muted">No records reported.</p>
      ) : (
        rows.slice(0, 100).map((row, i) => (
          <div className="state-record" key={i}>
            {row && typeof row === "object" ? (
              Object.entries(row).map(([key, val]) => (
                <div key={key}>
                  <span>{key}</span>
                  {typeof val === "object" ? (
                    <pre>{JSON.stringify(val, null, 2)}</pre>
                  ) : (
                    <strong>{String(val ?? "—")}</strong>
                  )}
                </div>
              ))
            ) : (
              <strong>{String(row)}</strong>
            )}
          </div>
        ))
      )}
    </div>
  );
}
export function Operator() {
  const auth = useAuth();
  const [key, setKey] = useState("");
  const [draft, setDraft] = useState("");
  const [scenario, setScenario] = useState("welcome");
  const [fault, setFault] = useState(faults[0]);
  const [partyId, setPartyId] = useState("");
  const [milliseconds, setMilliseconds] = useState("10000");
  const [error, setError] = useState("");
  const [result, setResult] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [alias, setAlias] = useState("guestA");
  const [remaining, setRemaining] = useState("10000");
  const state = useQuery({
    queryKey: ["operator", key],
    queryFn: () =>
      api<State>("/demo/operator/state", undefined, { operatorKey: key }),
    enabled: !!key,
    refetchInterval: 2000,
    retry: false,
  });
  async function mutate(path: string, body: unknown) {
    setBusy(true);
    setError("");
    setResult("");
    try {
      const r = await api<State>("/demo/operator" + path, body, {
        operatorKey: key,
      });
      setResult(JSON.stringify(safe(r)));
      if (path === "/sessions/new") auth.refresh();
      await state.refetch();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  if (!key)
    return (
      <main className="narrow panel">
        <Pill>SANDBOX · LOOPBACK ONLY</Pill>
        <h1>The control room</h1>
        <p>
          Enter the local OPERATOR_KEY from your environment. The credential
          stays in memory for this page.
        </p>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setKey(draft);
            setDraft("");
          }}
        >
          <Field
            label="Local operator key"
            type="password"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            required
            autoComplete="off"
          />
          <Button>Unlock operator dashboard</Button>
        </form>
      </main>
    );
  const s = state.data;
  const quotaRows = Array.isArray(s?.quota)
    ? s.quota
    : Array.isArray(s?.quotas)
      ? s.quotas
      : [];
  const chart = quotaRows.map((x: Record<string, unknown>) => ({
    alias: x.accountAlias || x.alias || "account",
    confirmed: Number(x.confirmedMs || 0) / 1000,
    reserved: Number(x.reservedMs || 0) / 1000,
    uncertain: Number(x.uncertainMs || 0) / 1000,
  }));
  return (
    <main className="page operator-page">
      <div className="page-heading">
        <div>
          <p className="eyebrow">SANDBOX · LOCAL OPERATIONS</p>
          <h1>The control room</h1>
          <p>Inspect real authority, test boundaries, and observe recovery.</p>
        </div>
        <Button variant="secondary" onClick={() => void state.refetch()}>
          <RefreshCw size={16} />
          Refresh state
        </Button>
      </div>
      <div className="notice">
        <ShieldAlert size={20} />
        <span>
          <strong>SANDBOX</strong> · Time advance invalidates active permits and
          pauses playback. Scenario reset revokes existing sessions.
        </span>
      </div>
      <ErrorNote>{error || (state.error && errorText(state.error))}</ErrorNote>
      {result && (
        <div className="notice" role="status">
          Server result: {result}
        </div>
      )}
      <ProductAnalytics operatorKey={key} runId={String(s?.demoRunId || "")} />
      <ServiceScenarios
        operatorKey={key}
        activeFaults={state.isError ? undefined : s?.faults}
        onApplied={async () => { auth.refresh(); await state.refetch(); }}
      />
      <div className="operator-stats">
        <section className="panel">
          <Activity size={18} />
          <span>Scenario</span>
          <strong>{String(s?.scenario || "Awaiting server")}</strong>
          <small>Run {String(s?.demoRunId || "—")}</small>
        </section>
        <section className="panel">
          <Clock size={18} />
          <span>Domain time</span>
          <strong>
            {String(s?.domainTime || s?.serverTime || s?.time || "—")}
          </strong>
          <small>
            Real elapsed {String(s?.elapsedMs ?? s?.realElapsedMs ?? "—")} ms
          </small>
        </section>
        <section className="panel">
          <SlidersHorizontal size={18} />
          <span>Backend health & active faults</span>
          <StateTable value={s?.health} />
          <StateTable value={s?.faults} />
        </section>
      </div>
      <div className="operator-controls">
        <section className="panel">
          <h3>Scenario</h3>
          <select
            aria-label="Scenario"
            value={scenario}
            onChange={(e) => setScenario(e.target.value)}
          >
            {scenarios.map((x) => (
              <option key={x}>{x}</option>
            ))}
          </select>
          <label className="checkbox">
            <input
              type="checkbox"
              checked={confirm}
              onChange={(e) => setConfirm(e.target.checked)}
            />
            Reset dedicated demo data and revoke sessions
          </label>
          <Button
            disabled={!confirm || busy}
            variant="danger"
            onClick={() =>
              void mutate("/scenario", { name: scenario, confirmReset: true })
            }
          >
            Reset scenario
          </Button>
        </section>
        <section className="panel">
          <h3>Forward domain clock</h3>
          <Field
            label="Advance milliseconds"
            type="number"
            min="1"
            value={milliseconds}
            onChange={(e) => setMilliseconds(e.target.value)}
          />
          <Button
            disabled={busy || Number(milliseconds) <= 0}
            onClick={() =>
              void mutate("/clock/advance", {
                milliseconds: Number(milliseconds),
                reason: "Interview boundary demonstration",
              })
            }
          >
            Advance & pause
          </Button>
        </section>
        <section className="panel">
          <h3>Fault injection</h3>
          <select
            aria-label="Fault"
            value={fault}
            onChange={(e) => setFault(e.target.value)}
          >
            {faults.map((x) => (
              <option key={x}>{x}</option>
            ))}
          </select>
          <Field
            label="Party ID (optional)"
            value={partyId}
            onChange={(e) => setPartyId(e.target.value)}
          />
          <div className="button-row">
            <Button
              disabled={busy}
              variant="danger"
              onClick={() =>
                void mutate("/faults", {
                  name: fault,
                  enabled: true,
                  partyId: partyId || undefined,
                  latencyMs: 500,
                })
              }
            >
              Enable
            </Button>
            <Button
              disabled={busy}
              variant="secondary"
              onClick={() =>
                void mutate("/faults", {
                  name: fault,
                  enabled: false,
                  partyId: partyId || undefined,
                })
              }
            >
              Disable
            </Button>
          </div>
        </section>
        <PremiumAccess
          operatorKey={key}
          signedInEmail={auth.account?.email}
          onApplied={async () => { auth.refresh(); await state.refetch(); }}
        />
        <section className="panel">
          <h3>Identity & quota fixtures</h3>
          <Field
            label="Synthetic account alias"
            value={alias}
            onChange={(e) => setAlias(e.target.value)}
          />
          <p className="muted">Local shortcut · bypasses email verification</p>
          <Button
            disabled={busy}
            variant="secondary"
            onClick={() =>
              void mutate("/sessions/new", {
                accountAlias: alias,
                role: alias.startsWith("host") ? "HOST" : "GUEST",
              })
            }
          >
            Sign in as alias
          </Button>
          <Field
            label="Remaining milliseconds (paused only)"
            type="number"
            value={remaining}
            onChange={(e) => setRemaining(e.target.value)}
          />
          <Button
            disabled={busy}
            variant="secondary"
            onClick={() =>
              void mutate("/quota/fixture", {
                accountAlias: alias,
                remainingMs: Number(remaining),
                confirmPaused: true,
              })
            }
          >
            Apply paused quota fixture
          </Button>
        </section>
      </div>
      {chart.length > 0 && (
        <section className="panel chart-panel">
          <h2>Allowance accounting · seconds</h2>
          <ResponsiveContainer width="100%" height={240}>
            <BarChart data={chart}>
              <CartesianGrid stroke="#263044" />
              <XAxis dataKey="alias" stroke="#8794ad" />
              <YAxis stroke="#8794ad" />
              <Tooltip />
              <Bar dataKey="confirmed" fill="#8b7bf7" stackId="usage" />
              <Bar dataKey="reserved" fill="#40c9be" stackId="usage" />
              <Bar dataKey="uncertain" fill="#f5b752" stackId="usage" />
            </BarChart>
          </ResponsiveContainer>
        </section>
      )}
      <div className="operator-tables">
        {[
          ["Synthetic accounts", s?.accounts],
          ["Parties & lifecycle", s?.parties],
          ["Devices & authority", s?.devices || s?.leases],
          ["Canonical playback", s?.playback || s?.snapshots],
          ["Immutable viewing sessions", s?.playbackSessions || s?.sessions],
          ["Quota & reservations", s?.quota || s?.quotas],
          ["Recent redacted events", s?.events],
          ["Workers & outbox", s?.workers || s?.outbox || s?.counts],
        ].map(([title, value]) => (
          <section className="panel" key={String(title)}>
            <h3>{String(title)}</h3>
            <StateTable value={value} />
          </section>
        ))}
      </div>
      <section className="panel">
        <h3>Run one bounded worker batch</h3>
        <div className="button-row">
          {["outbox", "expiry", "retention"].map((worker) => (
            <Button
              disabled={busy}
              variant="secondary"
              key={worker}
              onClick={() => void mutate("/workers/run", { worker })}
            >
              {worker}
            </Button>
          ))}
        </div>
      </section>
      <p className="muted">
        Database and Redis outages are operated through Docker Compose. Fault
        controls above report their actual server result.
      </p>
    </main>
  );
}
