-- name: CreateSkillRequest :one
SELECT fn_create_request(
  sqlc.arg('requester_id'), sqlc.arg('skill_id'),
  sqlc.narg('post_id')::uuid, sqlc.narg('message')::text
)::uuid AS request_id;

-- name: AcceptSkillRequest :exec
SELECT fn_accept_request($1, $2);

-- name: CompleteSkillRequest :exec
SELECT fn_complete_request($1, $2);

-- name: CancelSkillRequest :exec
SELECT fn_cancel_request($1, $2);

-- name: ListMyRequests :many
SELECT r.id, s.name AS skill, r.status, r.message, r.created_at, r.expires_at,
       GREATEST(EXTRACT(EPOCH FROM r.expires_at - now()), 0)::int AS time_left_to_match,
       pu.id AS matched_user_id, pu.username AS matched_username, ppr.avatar_url AS matched_avatar
FROM skill_requests r
JOIN skills s ON s.id = r.skill_id
LEFT JOIN users    pu  ON pu.id = r.provider_id
LEFT JOIN profiles ppr ON ppr.user_id = pu.id
WHERE r.requester_id = $1
ORDER BY r.created_at DESC;

-- name: ListTeachingRequests :many
SELECT r.id, s.name AS skill, r.status, r.message, r.created_at, r.matched_at,
       ru.id AS requester_id, ru.username AS requester_username, rpr.avatar_url AS requester_avatar
FROM skill_requests r
JOIN skills s ON s.id = r.skill_id
JOIN users ru ON ru.id = r.requester_id
LEFT JOIN profiles rpr ON rpr.user_id = ru.id
WHERE r.provider_id = sqlc.arg('provider_id')::uuid AND r.status = 'matched'
ORDER BY r.matched_at DESC NULLS LAST, r.created_at DESC;

-- name: ListRequestCandidates :many
SELECT u.id, u.username, pr.avatar_url,
       COALESCE(round(u.rating_sum::numeric / NULLIF(u.rating_count, 0), 2), 0)::float8 AS rating_average,
       u.rating_score::float8 AS rating_score,
       EXISTS (
         SELECT 1 FROM user_wanted_skills w
         JOIN user_offered_skills requester_offer
           ON requester_offer.user_id = r.requester_id AND requester_offer.skill_id = w.skill_id
         WHERE w.user_id = u.id
       ) AS reciprocal
FROM skill_requests r
JOIN user_offered_skills o ON o.skill_id = r.skill_id AND o.user_id <> r.requester_id
JOIN users u ON u.id = o.user_id AND u.status = 'active' AND u.is_email_verified
JOIN profiles pr ON pr.user_id = u.id
WHERE r.id = sqlc.arg('request_id')
  AND r.requester_id = sqlc.arg('requester_id')
  AND r.status = 'open' AND r.expires_at > now()
ORDER BY reciprocal DESC, u.rating_score DESC, u.id
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: ListOpenRequestsICanFulfil :many
SELECT r.id, s.name AS skill, r.message, r.expires_at, u.id AS requester_id, u.username AS requester, u.rating_score::float8 AS rating_score
FROM skill_requests r
JOIN skills s ON s.id = r.skill_id
JOIN users  u ON u.id = r.requester_id AND u.status = 'active' AND u.is_email_verified
WHERE r.status = 'open' AND r.expires_at > now() AND r.requester_id <> $1
  AND r.skill_id IN (SELECT skill_id FROM user_offered_skills WHERE user_id = $1)
ORDER BY r.created_at ASC;

-- name: GetWallet :one
SELECT balance, held FROM wallets WHERE user_id = $1;

-- name: ListCreditTransactions :many
SELECT id, type, delta_balance, delta_held, note, request_id, created_at
FROM credit_transactions
WHERE user_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: CreateRating :one
INSERT INTO ratings (request_id, rater_id, ratee_id, score, comment)
VALUES (sqlc.arg('request_id'), sqlc.arg('rater_id'), sqlc.arg('ratee_id'),
        sqlc.arg('score'), sqlc.narg('comment')::text)
RETURNING id;

-- name: ListPendingRatings :many
SELECT r.id AS request_id, s.name AS skill, r.completed_at,
       other.id AS other_user_id, other.username AS other_username, pr.avatar_url AS other_avatar
FROM skill_requests r
JOIN skills s ON s.id = r.skill_id
JOIN users other ON other.id = CASE
  WHEN r.requester_id = sqlc.arg('user_id') THEN r.provider_id
  ELSE r.requester_id
END AND other.status = 'active' AND other.is_email_verified
LEFT JOIN profiles pr ON pr.user_id = other.id
WHERE r.status = 'completed'
  AND (r.requester_id = sqlc.arg('user_id') OR r.provider_id = sqlc.arg('user_id'))
  AND NOT EXISTS (
    SELECT 1 FROM ratings rating
    WHERE rating.request_id = r.id AND rating.rater_id = sqlc.arg('user_id')
  )
ORDER BY r.completed_at DESC;

-- name: ListUserReviews :many
SELECT rating.id, rating.score, rating.comment, rating.created_at,
       reviewer.id AS reviewer_id, reviewer.username AS reviewer_username, pr.avatar_url AS reviewer_avatar,
       s.name AS skill
FROM ratings rating
JOIN users reviewer ON reviewer.id = rating.rater_id AND reviewer.status = 'active' AND reviewer.is_email_verified
LEFT JOIN profiles pr ON pr.user_id = reviewer.id
JOIN skill_requests r ON r.id = rating.request_id
JOIN skills s ON s.id = r.skill_id
WHERE rating.ratee_id = sqlc.arg('ratee_id')
ORDER BY rating.created_at DESC, rating.id DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: ListDeletionWarnings :many
SELECT email, username, (last_active_at + interval '30 days')::timestamptz AS delete_at
FROM users
WHERE status = 'pending_deletion'
  AND last_active_at <= now() - interval '27 days'
  AND last_active_at > now() - interval '30 days'
ORDER BY last_active_at;

-- name: ListExpiringRequests24h :many
SELECT u.email, u.username, s.name AS skill, r.expires_at
FROM skill_requests r
JOIN users u ON u.id = r.requester_id AND u.status = 'active' AND u.is_email_verified
JOIN skills s ON s.id = r.skill_id
WHERE r.status = 'open'
  AND r.expires_at > now()
  AND r.expires_at <= now() + interval '24 hours'
ORDER BY r.expires_at;

-- name: RunNightlyMaintenance :many
SELECT (to_jsonb(maintenance) ->> 'deleted_users')::integer AS deleted_users,
       (to_jsonb(maintenance) ->> 'expired_requests')::integer AS expired_requests,
       (to_jsonb(maintenance) ->> 'purged_unverified')::integer AS purged_unverified,
       (to_jsonb(maintenance) ->> 'purged_otps')::integer AS purged_otps,
       (to_jsonb(maintenance) ->> 'purged_tokens')::integer AS purged_tokens
FROM fn_nightly_maintenance() AS maintenance;