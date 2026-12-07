# Chat, reactions, security, and privacy

## Mandatory social experience

Chat is required, not an optional reactions-only MVP. Each accepted message is persisted with server ID, party, sender display identity, server time, and original room expiration. Only admitted authenticated members may read active history or send. A guest whose video allowance is exhausted may continue chatting until room ends/expires. A replaced device must reestablish its current lease before sending.

Text limit: 2,000 Unicode code points. Validate payload/frame bytes separately (16KiB socket limit) to avoid oversized multibyte input. Render as text, not HTML. No Markdown execution, embedded remote images, file uploads, or link preview fetches in v1. Test emoji, combining characters, RTL text, and empty/whitespace-only messages. Preserve normal Unicode; reject control payloads that break rendering/logging.

Rate: five accepted messages per ten seconds/account/party; deduplicated retry does not consume another slot. Use database-safe dedupe with Redis rate-limit convenience; on Redis failure use conservative per-process fallback only for local app, or temporarily disable sends rather than bypass production fleet-wide limits. Return retry information without silently accepting undeliverable input.

Persist first, acknowledge, then broadcast. Reconnect fetches <=50 recent messages in server-time/ID order. Client IDs dedupe acknowledgements and broadcasts. “Accepted” means stored, not every disconnected member has seen it. Do not promise exactly-once transport.

Reactions use allowlist `👍 ❤️ 😂 😮 😢 🔥`. Limit ten per ten seconds/account/party, aggregate into 250ms batches, expire visually after two seconds, and drop/coalesce during overload. Reaction transport is best effort; do not build a durable message ledger for animation events.

## Lifetime

At party expiration or end, clients stop sends/reads and hide history. Expiry filter is applied on every history query and socket authorization, even if cleanup has not run. Delete message bodies within 60s local target after expiration, retrying after worker failure. An early host end hides chat immediately and permits early deletion; never retain beyond original expiration.

Do not copy chat bodies into analytics, outbox payloads, traces, logs, browser diagnostic exports, or screenshots intended as reusable public fixtures. Chat events may contain lengths/counts, not content. A raw PostgreSQL backup containing messages would violate an unqualified deletion claim; exclude chat from local backups and specify production erasure policy.

## Scope of abuse controls

Authentication, membership checks, escaped rendering, message limits, frame limits, and rate limits are launch requirements. Automated moderation, reports, blocks, investigations, and parental controls were discussed but deferred by the owner. Document them as production recommendations, not implemented functionality. This demo does not assert suitability for unsupervised production social use.

## Identity and invitation security

- Generate 256-bit opaque invite tokens; store SHA-256 hash, not raw value.
- Bind token to frozen invite identity; verified email/account match is mandatory.
- HMAC canonical email for lookup; use a local encryption key if retaining deliverable address. Never expose raw invitee emails to other guests.
- Token reissue invalidates old token; never changes roster/expiration.
- Generic outsider errors and no private link previews prevent room existence/title leakage.
- HTTP-only session cookies; CSRF protection for writes; WebSocket Origin allowlist.
- Sign short-lived permits with versioned secret/claims; include party/account/device epoch/revision/deadline and unique reservation ID.
- Backend enforces every role check. Hiding guest player controls is not authorization.
- Rate-limit auth challenges and token redemption; do not echo guesses in logs.

## Local operator boundary

Enable operator endpoints only when `DEMO_MODE=true`, backend bound to loopback, and `X-Demo-Operator-Key` matches local secret. Browser UI session must obtain an operator credential only through local setup, not a hard-coded public bundle constant. Disable externally bound operator listener by default. All responses contain a SANDBOX watermark and `demoRunId`.

## Privacy and telemetry

Thirty-day identifiable feature-event retention is a maximum, not permission to collect arbitrary data. Use pseudonymous expiring IDs; pseudonymization alone is not anonymization. Collect only fields in the event dictionary. Avoid email/IP/device fingerprint in business event properties. Security diagnostics with IPs, if introduced, need an explicit shorter policy and redaction.

Account operational identity is separate from feature analytics. Do not delete a real user's platform account as a retention worker side effect. Do not preserve an indefinitely re-linkable per-account aggregate “after anonymization.” Anonymous cohorts require threshold suppression and no reversible mapping.

## Verification

Test TC-ID-003/004, TC-INV-002, TC-PAR-008, TC-SOC-001–004, TC-RET-001/002. Search generated logs and event payloads for seeded token/email/message strings. Any hit outside allowed source stores or Mailpit is a failed privacy test. Test blocked access over both HTTP and sockets.
