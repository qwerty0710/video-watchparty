CREATE DATABASE IF NOT EXISTS watchparty;
CREATE TABLE IF NOT EXISTS watchparty.events (
 event_id UUID,
 kind LowCardinality(String),
 occurred_at DateTime64(3, 'UTC'),
 expires_at DateTime64(3, 'UTC'),
 account_key String,
 party_key String,
 payload String,
 version UInt64,
 demo_generation String,
 collected_at DateTime64(3, 'UTC') DEFAULT now64(3)
) ENGINE = ReplacingMergeTree(version)
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (kind,event_id)
TTL toDateTime(collected_at)+INTERVAL 30 DAY DELETE
SETTINGS index_granularity=8192;
ALTER TABLE watchparty.events ADD COLUMN IF NOT EXISTS demo_generation String DEFAULT '';
ALTER TABLE watchparty.events ADD COLUMN IF NOT EXISTS collected_at DateTime64(3, 'UTC') DEFAULT now64(3);
ALTER TABLE watchparty.events MODIFY TTL toDateTime(collected_at)+INTERVAL 30 DAY DELETE;
CREATE TABLE IF NOT EXISTS watchparty.runtime_state (
 slot UInt8,
 domain_offset_ms Int64,
 demo_generation String,
 version UInt64
) ENGINE = ReplacingMergeTree(version) ORDER BY slot;
-- Logical filtering is immediate after the worker sync; physical retention is also
-- explicitly pruned using app_now, in addition to the real-clock ClickHouse TTL.
CREATE OR REPLACE VIEW watchparty.current_events AS
 WITH (SELECT argMax(tuple(domain_offset_ms,demo_generation),version) FROM watchparty.runtime_state WHERE slot=1) AS runtime
 SELECT * FROM watchparty.events FINAL
 WHERE expires_at > now64(3)+toIntervalMillisecond(tupleElement(runtime,1))
   AND demo_generation=tupleElement(runtime,2);
-- Replays and higher corrections replace the same logical interval contribution.
CREATE OR REPLACE VIEW watchparty.playback_intervals AS
 SELECT JSONExtractString(payload,'playbackSessionId') AS session_id,
        JSONExtractUInt(payload,'ordinal') AS ordinal,
        argMax(payload,tuple(JSONExtractUInt(payload,'correctionVersion'),occurred_at,event_id)) AS latest
 FROM watchparty.current_events
 WHERE kind IN ('playback.interval','playback.interval.corrected')
 GROUP BY session_id,ordinal;

