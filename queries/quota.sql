-- name: RollingUsage :one
SELECT COALESCE(sum(CASE WHEN u.certainty='CONFIRMED' THEN EXTRACT(epoch FROM(LEAST(u.end_at,$2::timestamptz)-GREATEST(u.start_at,$2::timestamptz-interval '30 days')))*1000 ELSE 0 END),0)::bigint AS confirmed_ms,
       COALESCE(sum(CASE WHEN u.certainty='UNCERTAIN' THEN LEAST(u.charged_ms,EXTRACT(epoch FROM(LEAST(u.end_at,$2::timestamptz)-GREATEST(u.start_at,$2::timestamptz-interval '30 days')))*1000) ELSE 0 END),0)::bigint AS uncertain_ms
FROM usage_intervals u JOIN playback_sessions s ON s.id=u.playback_session_id
WHERE u.account_id=$1::uuid AND s.billing_class='SPONSORED' AND u.end_at>$2::timestamptz-interval '30 days' AND u.start_at<$2::timestamptz;
