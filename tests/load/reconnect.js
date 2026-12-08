import ws from 'k6/ws';
import { check, sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';
const identities = JSON.parse(__ENV.LOAD_IDENTITIES || '[]');
const received = new Counter('snapshots_received');
const reconnect = new Trend('reconnect_snapshot_ms', true);
export const options = {
 vus: Number(__ENV.VUS || 5), duration: __ENV.DURATION || '30s',
 thresholds: { checks: ['rate>0.99'], snapshots_received: ['count>0'], reconnect_snapshot_ms: ['p(95)<3000'] },
};
export function setup() {
 if (identities.length < options.vus) throw new Error('Provide one synthetic admitted identity/device proof per VU in LOAD_IDENTITIES; this script never bypasses admission.');
}
export default function () {
 const identity = identities[(__VU - 1) % identities.length];
 const base = (__ENV.BASE_URL || 'http://localhost:8080').replace(/^http/, 'ws');
 const started = Date.now(); let sawSnapshot = false;
 const response = ws.connect(`${base}/ws?partyId=${encodeURIComponent(identity.partyId)}`, {
 headers: { Origin: __ENV.APP_ORIGIN || 'http://localhost:8080', Cookie: identity.cookie }, tags: { scenario: 'reconnect' },
 }, socket => {
  socket.on('open', 
    () => socket.send(JSON.stringify({
         v: 1, 
         type: 
         'snapshot.request', 
         requestId: `load-${__VU}-${__ITER}`,
         partyId: identity.partyId,
         deviceSessionId: identity.deviceSessionId,
         deviceEpoch: identity.deviceEpoch, 
         connectionGeneration: identity.connectionGeneration, 
         payload: {} })));
  socket.on('open', 
    () => socket.send(JSON.stringify({ 
        v: 1,
        type: 'lease.renew', 
        requestId: `load-renew-${__VU}-${__ITER}`, 
        partyId: identity.partyId, 
        deviceSessionId: identity.deviceSessionId, 
        deviceEpoch: identity.deviceEpoch, 
        connectionGeneration: identity.connectionGeneration, 
        payload: {expectedEpoch: identity.deviceEpoch} 
    }))
);
  socket.on('message', raw => {
   const event = JSON.parse(raw);
   if (!sawSnapshot && ['playback.snapshot', 'party.authority'].includes(event.type)) { sawSnapshot = true; received.add(1); reconnect.add(Date.now() - started); }
  });
  socket.setTimeout(() => socket.close(), 2000);
 });
 check(response, { 'upgrade accepted': r => r && r.status === 101 });
 check(sawSnapshot, { 'fresh authority snapshot arrived': value => value });
 sleep(0.1);
}

