import { useState } from "react";
import { api, errorText } from "./api";
import { Button, ErrorNote, Pill } from "./ui";

const faults = [
 {name: "outbox.pause", title: "Delayed analytics delivery", service: "Worker / Kafka",
  description: "Pause outbox publication. Create a room or make a sandbox purchase while paused.",
  expected: "Core requests still commit; pending events grow. Restore delivery and each event is counted once."},
 {name: "quota.renewal.fail", title: "Quota service unavailable", service: "Account authority",
  description: "Reject new sponsored quota grants with a real 503 response.",
  expected: "Existing permits expire and sponsored playback stops safely. Chat stays available. Restore, then retry playback."},
 {name: "host.transport.drop", title: "Host connection lost", service: "Gateway / authority",
  description: "Drop host application traffic and renewals for active rooms.",
  expected: "After the host lease deadline, guests pause. Restore traffic and explicitly resume as host."},
 {name: "media.unavailable", title: "Media delivery failure", service: "Protected media",
  description: "Return temporary errors from the sample-media gateway.",
  expected: "Playback buffers or fails once buffered media runs out. Stopped media must not add confirmed viewing. Restore, then retry playback."},
] as const;
const fixtures = [
 {name:"expiry", title:"Expired room", service:"Party lifecycle / expiry worker",
  description:"Create a room at its expiry boundary, advance the sandbox clock by 11 seconds, and run expiry.",
  expected:"The room becomes EXPIRED and admission is denied. An unused room releases its creation cooldown."},
 {name:"near-quota", title:"Last ten seconds of quota", service:"Quota concurrency",
  description:"Prepare two rooms and guestA with ten seconds of shared sponsored allowance.",
  expected:"Sign in as guestA in separate browser contexts and play both rooms. Their combined grants stay within the shared allowance."},
 {name:"capacity", title:"Full invitation roster", service:"Party admission",
  description:"Prepare one host and a fixed roster of 99 guests.",
  expected:"The room has 100 roster slots. An outsider cannot join or expand the roster. This prepares data; it does not launch 100 players."},
 {name:"premium-metrics", title:"Premium viewing measurement", service:"Measurement / analytics",
  description:"Prepare a Premium host and Premium guest room.",
  expected:"Play as hostA and premiumGuest in separate contexts. Confirmed viewing and group overlap grow while sponsored debit stays zero."},
] as const;
type ActiveFault = {name: string; enabled?: boolean; partyId?: string | null};
export function ServiceScenarios({operatorKey, activeFaults, onApplied}: {
 operatorKey: string; activeFaults: unknown; onApplied: () => Promise<unknown>;
}) {
 const [consent, setConsent] = useState(false);
 const [busy, setBusy] = useState("");
 const [error, setError] = useState("");
 const [result, setResult] = useState("");
 const [preparedRoom, setPreparedRoom] = useState("");
 const current = Array.isArray(activeFaults) ? activeFaults as ActiveFault[] : [];
 async function simulate(name: string, title: string, fixture: boolean, enabled = true) {
  setBusy(name); setError(""); setResult("");
  try {
   if (fixture) {
    if (!consent) return;
    setPreparedRoom("");
    const seeded = await api<{partyId: string}>("/demo/operator/scenario", {name, confirmReset:true}, {operatorKey});
    setPreparedRoom(seeded.partyId);
    if (name === "expiry") {
     await api("/demo/operator/clock/advance", {milliseconds:11000, reason:"Expired room corner-case simulation"}, {operatorKey});
     await api("/demo/operator/workers/run", {worker:"expiry"}, {operatorKey});
    }
    setConsent(false);
   } else {
    await api("/demo/operator/faults", {name, enabled}, {operatorKey});
   }
   setResult(title + ": " + (fixture ? "Simulation applied. Inspect the actual state below." : enabled ? "Fault enabled. Apply the traffic described on the card and inspect the result." : "Service restored. Pending work can now recover."));
  } catch (e) {
   setError(errorText(e) + " Check current state before retrying; earlier steps may already have applied.");
  } finally {
   await onApplied().catch(() => {});
   setBusy("");
  }
 }
 return <section className="scenario-section" aria-labelledby="scenarios-title">
  <div className="section-heading"><div><p className="eyebrow">REAL FAILPOINTS · LOCAL SANDBOX</p><h2 id="scenarios-title">Service corner cases</h2></div><Pill>Interactive tests</Pill></div>
  <p className="muted">These buttons change actual sandbox behavior. An applied fault is not a passed test: observe the expected evidence, then restore the service.</p>
  <ErrorNote>{error}</ErrorNote>
  {result && <div className="notice" role="status">{result}</div>}
  <div className="scenario-grid">
   {faults.map(card => {
    const active = current.some(fault => fault.name === card.name && fault.enabled !== false && !fault.partyId);
    return <article className="panel scenario-card" key={card.name} aria-label={card.title}>
     <div className="scenario-card-heading"><Pill>{card.service}</Pill>{active && <Pill live>Active</Pill>}</div>
     <h3>{card.title}</h3><p>{card.description}</p>
     <p className="scenario-expected"><strong>Expected evidence:</strong> {card.expected}</p>
     <Button variant={active ? "secondary" : "default"} disabled={!!busy || activeFaults === undefined}
      onClick={() => void simulate(card.name, card.title, false, !active)}>
      {busy === card.name ? "Applying…" : active ? "Restore service" : "Simulate"}
     </Button>
    </article>;
   })}
  </div>
  <h3>Boundary fixtures</h3>
  <p className="muted">Each fixture clears the current demo, revokes sessions, and starts a new run. Sign in again using the alias controls below. Resetting also removes active faults.</p>
  <label className="checkbox"><input type="checkbox" checked={consent} disabled={!!busy} onChange={e => setConsent(e.target.checked)}/>
   Allow scenario reset (clears demo data and revokes sessions)
  </label>
  <div className="scenario-grid">{fixtures.map(card => <article className="panel scenario-card" key={card.name} aria-label={card.title}>
   <Pill>{card.service}</Pill><h3>{card.title}</h3><p>{card.description}</p>
   <p className="scenario-expected"><strong>Expected evidence:</strong> {card.expected}</p>
   <Button variant="danger" disabled={!consent || !!busy} onClick={() => void simulate(card.name, card.title, true)}>
    {busy === card.name ? "Applying…" : "Simulate"}
   </Button>
  </article>)}</div>
  {preparedRoom && <p className="muted">Prepared room ID: <code>{preparedRoom}</code>. Copy this into the room field after signing in. An expired room intentionally denies access.</p>}
 </section>;
}
