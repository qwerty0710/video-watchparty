import { useState } from "react";
import { Button, Field } from "./ui";

const faults = [
  {
    name: "host.transport.drop", title: "Host connection lost",
    simulation: "Discard host WebSocket controls, media reports and renewals. The socket itself may remain connected.",
    steps: "Start playback with a host and guest, enable this fault, and watch the guest after the current host authority deadline.",
    expected: "Host authority stops renewing and the guest pauses by its deadline. Guest chat does not renew host authority.",
    recovery: "Disable the fault, then explicitly resume playback as the host.",
  },
  {
    name: "host.pause.drop", title: "Lost host pause or buffering report",
    simulation: "Discard immediate host media reports and PAUSE commands, while allowing lease renewals with the latest host report.",
    steps: "Play a room, enable the fault, then pause or make the host player buffer.",
    expected: "The next valid host renewal repeats readiness and pause intent so guests stop. Becoming ready alone must not resume a paused room.",
    recovery: "Disable the fault, wait for the host player to be ready, then explicitly resume as host.",
  },
  {
    name: "authority.delivery.reorder", title: "Stale authority arrives after a newer update",
    simulation: "Send the previous snapshot to guests immediately after a newer snapshot.",
    steps: "Keep a guest connected while host renewals continue; enable the fault and inspect authority freshness.",
    expected: "The guest ignores older authority versions. Its accepted deadline must not regress just because a stale snapshot arrives.",
    recovery: "Disable the fault; normal snapshot delivery continues.",
  },
  {
    name: "measurement.delivery.delay", title: "Delayed viewing report across a title switch",
    simulation: "Reject viewing reports with MEASUREMENT_DELAYED while their session title still matches the room's current title.",
    steps: "Watch title A with the fault enabled, then switch to title B and retry the delayed A reports.",
    expected: "Accepted late A viewing remains attributed to A. It must not inflate B's viewing or charge the same interval twice.",
    recovery: "Disable the fault and retry pending reports. Changing title also lets the old-title reports reach normal validation.",
  },
  {
    name: "playback.delivery.delay", title: "Slow playback snapshot delivery",
    simulation: "Delay each authority or playback snapshot sent to guests by 500 ms. Host delivery is unchanged.",
    steps: "Enable the fault, then pause, resume or seek as the host while observing a guest.",
    expected: "The guest follows accepted host state after the delivery delay and still respects authority and allowance deadlines.",
    recovery: "Disable the fault and allow queued updates to settle.",
  },
  {
    name: "playback.delivery.reorder", title: "Old playback snapshot arrives late",
    simulation: "Replay the previous guest snapshot after the newest one; this uses the same replay mechanism as authority reordering.",
    steps: "Enable the fault and issue host play, pause or seek commands.",
    expected: "The guest keeps the newer accepted sequence and authority version; a replay must not undo a newer control.",
    recovery: "Disable the fault; reconnect or fetch current state if a client needs a fresh snapshot.",
  },
  {
    name: "quota.renewal.fail", title: "Sponsored allowance renewal unavailable",
    simulation: "Return 503 QUOTA_UNAVAILABLE for new sponsored playback permit requests.",
    steps: "Play as a non-Premium guest, enable the fault, and wait for the existing short permit to expire.",
    expected: "Sponsored playback stops when its permit expires. Premium playback and chat do not gain a new quota requirement.",
    recovery: "Disable the fault and retry playback to obtain a valid permit.",
  },
  {
    name: "quota.ack.drop", title: "Allowance committed but acknowledgement lost",
    simulation: "Commit a permit in core, then replace its first successful response per request ID with a 503 at the gateway.",
    steps: "Request sponsored playback while enabled, then retry the permit request with the same request ID.",
    expected: "The retry returns the existing reservation rather than allocating or charging the same request twice.",
    recovery: "Disable the fault and retry the original request ID. Disabling does not erase an already committed reservation.",
  },
  {
    name: "outbox.pause", title: "Queued email and analytics publication paused",
    simulation: "Pause the worker's SQL outbox publisher. Existing Kafka events can still be consumed.",
    steps: "Enable the fault, then create an invitation or make a sandbox purchase and inspect the pending outbox.",
    expected: "Core transactions still commit and share links remain usable, while new email and analytics events wait for publication.",
    recovery: "Disable the fault so the worker drains pending events; allow time for the dashboard and inbox to catch up.",
    scope: "This is a sandbox-wide worker fault. Entering a Party ID does not narrow its effect.",
  },
  {
    name: "retention.pause", title: "Expired-data cleanup paused",
    simulation: "Skip retention cleanup in the worker. Room-expiry processing and request authorization still run.",
    steps: "Enable the fault and cross a room expiry or data-retention boundary; inspect access and retained rows.",
    expected: "Expired access is denied even though physical cleanup is delayed. Retained data must not become readable again.",
    recovery: "Disable the fault, then wait for maintenance or run a retention batch.",
    scope: "This is a sandbox-wide worker fault. Entering a Party ID does not narrow its effect.",
  },
  {
    name: "media.unavailable", title: "Protected media requests fail",
    simulation: "Return temporary errors for protected sample manifests and segments at the gateway.",
    steps: "Play a room, enable the fault, and wait until already buffered media is exhausted.",
    expected: "The player buffers or reports a media error. Stopped playback must not add confirmed viewing; buffered video may continue briefly.",
    recovery: "Disable the fault, let the player retry, then resume as host if shared playback is paused.",
  },
  {
    name: "live.discontinuity", title: "Live timeline discontinuity",
    simulation: "Pause the selected room, increment its content revision, close viewing sessions and clear the shared live mapping. This does not restart FFmpeg.",
    steps: "Enter the Party ID of a live room, then enable the fault while host and guest are connected.",
    expected: "Old-revision reports cannot change the new timeline. The host must establish a current media mapping before guests follow it.",
    recovery: "Disable the fault, reload or reselect live content as host, and resume when ready. Disabling does not undo the revision change.",
    scope: "Party ID is required. Each Enable applies a new discontinuity to that room.",
  },
];

type FaultInput = { name: string; enabled: boolean; partyId?: string; latencyMs?: number };

export function FaultInjection({ busy, onApply }: {
  busy: boolean; onApply: (input: FaultInput) => void;
}) {
  const [name, setName] = useState(faults[0].name);
  const [partyId, setPartyId] = useState("");
  const selected = faults.find(fault => fault.name === name)!;
  return (
    <section className="panel fault-panel">
      <h3>Fault injection</h3>
      <select aria-label="Fault" aria-describedby="fault-details" value={name}
        onChange={event => setName(event.target.value)}>
        {faults.map(fault => <option key={fault.name} value={fault.name}>{fault.title}</option>)}
      </select>
      <div id="fault-details" className="fault-guide" role="region" aria-label="Selected fault details" aria-live="polite">
        <p><code>{selected.name}</code></p>
        <dl>
          <dt>What it simulates</dt><dd>{selected.simulation}</dd>
          <dt>How to test</dt><dd>{selected.steps}</dd>
          <dt>Expected result</dt><dd>{selected.expected}</dd>
          <dt>How to recover</dt><dd>{selected.recovery}</dd>
          <dt>Scope</dt><dd>{selected.scope || "Enter a Party ID to target one room, or leave it empty to affect all rooms in this sandbox."}</dd>
        </dl>
      </div>
      <Field label="Party ID (optional)" value={partyId} onChange={event => setPartyId(event.target.value)} />
      <div className="button-row">
        <Button disabled={busy} variant="danger"
          onClick={() => onApply({ name, enabled: true, partyId: partyId || undefined, latencyMs: 500 })}>Enable</Button>
        <Button disabled={busy} variant="secondary"
          onClick={() => onApply({ name, enabled: false, partyId: partyId || undefined })}>Disable</Button>
      </div>
      <p className="muted">Enabling a fault changes sandbox behavior. It does not run or pass an automated test.</p>
    </section>
  );
}

