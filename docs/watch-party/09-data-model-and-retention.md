# Data model and retention

Use PostgreSQL in the local app. UUID primary keys, `timestamptz` timestamps, and integer milliseconds for durations prevent floating-point drift. All table/column names below are implementation contracts. Use migrations, foreign keys, check constraints, and unique indexes, not only application validation.

## Core tables

| Table | Main fields and constraints |
|---|---|
| `accounts` | `id`, `display_name`, `premium_until`, `entitlement_version`, `created_at`; synthetic emails via identities |
| `email_identities` | `id`, `account_id`, `email_key` unique, `email_ciphertext`, `verified_at`; HMAC normalized email using local secret |
| `auth_challenges` | `id`, `email_key`, `code_hash`, `expires_at`, `attempts`, `consumed_at`; delete expired quickly |
| `auth_sessions` | `id`, `account_id`, `token_hash` unique, `expires_at`, `revoked_at`; cookie raw token never stored |
| `notification_deliveries` | `id`, `kind`, `invitation_id`/`challenge_id`, `recipient_ciphertext`, `secret_payload_ciphertext`, `expires_at`, `delivered_at`, `attempts`; unique logical message/version; private short-lived channel, never analytics payload |
| `creator_guards` | `account_id` PK, `party_id`, `created_at`, `blocked_until`; lockable row exists for each creator |
| `parties` | `id`, `creator_id`, `created_at`, `expires_at`, `status`, `used_at`, `ended_at`; check expires=created+24h |
| `invitations` | `id`, `party_id`, `email_key`, `token_hash` unique, `claimed_account_id`, `expires_at`; unique party/email and party/claimed account where non-null |
| `memberships` | `party_id`, `account_id`, `role`, `admitted_at`; PK pair; creator has host membership |
| `device_leases` | `party_id`, `account_id`, `device_session_id`, `epoch`, `connection_generation`, `valid_until`; PK pair; one current playback connection generation |
| `playback_states` | `party_id` PK, `content_id`, `content_revision`, `host_epoch`, `authority_version`, `last_host_media_sequence`, `host_readiness`, `host_requested_state`, `sequence`, `state`, `anchor_position_ms`, `anchor_program_time`, `anchored_at`, `rate`, `reason`; persist report digest for same-sequence conflict checks |
| `playback_sessions` | `id`, `party_id`, `account_id`, `device_session_id`, `device_epoch`, `connection_generation`, `host_epoch`, `content_id`, `content_revision`, `billing_class` (`PREMIUM`/`SPONSORED`), `entitlement_version`, `started_at`, `ended_at`; immutable content/class/identity, server-recorded authorization/cutover bounds for late reports |
| `quota_accounts` | `account_id` PK, `version`; serialization lock, not only a cached remaining counter |
| `quota_reservations` | `id`, `playback_session_id`, `content_id`, `content_revision`, `account_id`, `party_id`, `device_session_id`, `device_epoch`, `connection_generation`, `host_epoch`, `entitlement_version`, `request_id`, `reserved_ms`, `settled_ms`, `issued_at`, `not_before`, `valid_until`, `status`; unique account/request; content/session binding immutable |
| `usage_intervals` | `id`, `playback_session_id`, nullable `reservation_id`, `ordinal`, `account_id`, `start_at`, `end_at`, `charged_ms`, `certainty` (`CONFIRMED`/`UNCERTAIN`), `correction_version`, `received_at`; universal validated viewing ledger, unique session/ordinal per interval (array item i uses request ordinal+i); Premium charged_ms=0, sponsored requires matching reservation; end>start |
| `chat_messages` | `id`, `party_id`, `account_id`, `device_epoch`, `client_message_id`, `body`, `sent_at`, `expires_at`; unique party/account/client_message_id |
| `outbox_events` | `event_id`, `kind`, `schema_version`, `aggregate_id`, `occurred_at`, `payload`, `delivered_at`, `attempts`, `expires_at` |
| `analytics_events` | `event_id` unique, pseudonymous account/party, `kind`, `occurred_at`, `collected_at`, bounded properties, `expires_at` |
| `idempotency_keys` | `account_id`, `scope`, `key`, `request_hash`, `result_reference`, `created_at`, `expires_at`; unique account/scope/key |
| `demo_purchases` | `id`, `account_id`, `idempotency_key` unique, `state`, `occurred_at`, `demo_run_id` |

Use a static allowlisted `content_catalog` configuration for sample media: ID, kind, title, URL, duration, eligibility flags, live timeline metadata, provenance. No arbitrary media URL from browser input.

## Additional constraints and indexes

- Check party status enum, membership role, nonnegative sequences/epochs, `reserved_ms > 0`, `0 <= settled_ms <= reserved_ms`.
- Check participant cap inside locked creation transaction; roster is frozen, so no competing insert path.
- Index `parties(expires_at)`, `invitations(party_id,email_key)`, `usage_intervals(account_id,end_at)`, `quota_reservations(account_id,status,valid_until)`, `chat_messages(party_id,sent_at,id)`, `outbox_events(delivered_at,occurred_at)`, `analytics_events(expires_at)`.
- Quota settlement and universal interval ingestion share `(playback_session_id, ordinal)` request-hash dedupe and recorded range coverage, including compatibility permit adapters; reject overlapping duplicate ranges, not just identical IDs. Both adapters in one race produce one ledger insertion/event/charge.
- Composite foreign-key/constraint checks bind reservation to the immutable session/content/revision/account; Premium sessions cannot acquire sponsored reservations and Premium intervals must have charged_ms=0. Only SPONSORED intervals enter the account quota calculation.
- Enforce `CREATE UNIQUE INDEX one_open_playback_segment ON playback_sessions(party_id, account_id) WHERE ended_at IS NULL`. Session-open locks the party/member/device authority and returns the existing matching segment even for different request keys. Close/open segments atomically at a server cutover; validate historical segment bounds do not overlap for one party/account. Different parties remain independent. Clip every report to its recorded segment bounds, so different session IDs cannot recount the same player's wall-clock interval.
- Store immutable contentId and billing class before issuing any permit/reportable session. Closing a segment may set ended_at, but cannot rewrite title/class. Content switch, entitlement transition and device replacement clip old authorization at server cutover; late settlements resolve original attribution without reading the current playback_states title.
- Do not cascade party deletion into creator guard release. Logical party tombstone remains until its restriction/usage references are safely expired.
- Redis holds gateway routing/presence/rate counters with TTL; a Redis loss cannot remove database authority.

## Private email delivery versus analytics outbox

Hash-only tokens cannot be reconstructed for an asynchronous email worker. Generate each invitation/verification secret once and put its encrypted, short-lived delivery payload in `notification_deliveries`, separate from the sanitized domain outbox. The outbox refers to delivery ID only. The email worker decrypts only for Mailpit delivery, redacts logs, and destroys secret payload after success or expiration. Failed sends reuse the same logical delivery ID until reissue rotates the token. Never put raw tokens/codes in analytics or error logs. Use purpose-derived encryption keys from the local encryption secret.

## Query/accounting shape

For each account, quota usage is overlap of **SPONSORED** intervals with current window, plus outstanding safe sponsored reservations. Premium intervals in the same universal viewing ledger contribute to analytics but never to this sum. Derive actual totals inside the account lock; a cached counter must reconcile. Clip sponsored intervals to reservation and original session authorization/cutover bounds, and Premium intervals to recorded session authority bounds. Prune data only after it can no longer affect a valid calculation or settlement.

Production may bucket historical intervals for efficiency. Minute buckets imply a declared error bound; do not silently replace exact rolling semantics. Retain precise boundary buckets and consolidate only fully interior data with equivalent sums.

## Retention schedule

| Data | Access / storage lifetime | Failure behavior |
|---|---|---|
| Chat | Inaccessible at party expiry; physical deletion target <=60s locally | Expiry filter works even when deletion worker down |
| Invitations/memberships | Active room lifetime; minimal tombstone/account usage references only as needed, <=30d | Erase emails/tokens after use window, do not retain in logs |
| Creator guard/used tombstone | Until cooldown and recovery/idempotency need ends; <=30d | Preserve used cooldown through party end |
| Usage intervals | Until interval falls outside rolling 30d and safe reconciliation complete | Exact rolling calculation cannot rely on already erased data |
| Playback sessions / immutable content mapping | <=30d identifiable feature retention, sufficient for still-valid interval attribution | Do not erase original title mapping while a report is accepted; reject reports beyond retention rather than resurrecting linkage |
| Reservations | Short active lifetime, settled records <=30d | Terminal summaries/pseudonyms not perpetual user history |
| Identifiable analytics/outbox/log correlations | <=30d after collection; avoid late-event resurrection | Reject/anonymize already expired linkage, alert backlog |
| Verification challenge | 10m valid; delete expired/consumed within 24h | Rate-limit counters separate short-lived HMAC key |
| Auth sessions | Local max 24h; revoked immediately on explicit signout | Does not extend party lifetime |
| Reactions/presence | Ephemeral seconds/minutes | No durable content retention required |
| Anonymous aggregates | Longer only if no individual reconstruction possible | Suppress small cohorts; no reversible user keys |

The 30d rule concerns feature-identifiable telemetry, not automatic deletion of the platform's entire account database. Local synthetic account fixtures persist until demo reset. Document that distinction in UI and production integration.

## Backups and deletion

Local demo backups must exclude chat content and secrets. Production snapshots containing identifiable data need expiry/cryptographic erasure or equivalent reviewed controls; an online row delete alone cannot claim erasure from immutable backups. Restores must reapply erasure/expiry before serving traffic. Keep a deletion audit with counts/time ranges, not message bodies or raw user identity.

## Migration rules

Migrations run through a project script with explicit local DSN; destructive demo resets require sandbox mode and matching database name. Add columns compatibly, backfill bounded batches, then constrain. Do not use migration rollback to revive expired invites or clear used-party cooldowns.
