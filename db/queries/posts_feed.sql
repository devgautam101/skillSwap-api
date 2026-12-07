-- name: CreatePost :one
INSERT INTO posts (id, user_id, skill_id, type, description)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('skill_id'), sqlc.arg('type'), sqlc.arg('description'))
RETURNING *;

-- name: AddPostImage :exec
INSERT INTO post_images (post_id, url, position) VALUES ($1, $2, $3);

-- name: UpdatePost :one
UPDATE posts SET description = $1
WHERE id = $2 AND user_id = $3 AND status = 'active'
RETURNING id;

-- name: LockPostForOwner :one
SELECT id FROM posts WHERE id = $1 AND user_id = $2 AND status = 'active' FOR UPDATE;

-- name: CountPostImages :one
SELECT count(*)::int AS image_count FROM post_images WHERE post_id = $1;

-- name: NextAvailablePostImagePosition :one
SELECT available.position::smallint
FROM generate_series(0, 4) AS available(position)
WHERE NOT EXISTS (
  SELECT 1 FROM post_images i
  WHERE i.post_id = sqlc.arg('post_id') AND i.position = available.position
)
ORDER BY available.position
LIMIT 1;

-- name: ListPostImages :many
SELECT id, url, position FROM post_images WHERE post_id = $1 ORDER BY position;

-- name: EnsureActivePost :one
SELECT id FROM posts WHERE id = $1 AND status = 'active';

-- name: EnsureActiveUser :one
SELECT id FROM users WHERE id = $1 AND status = 'active' AND is_email_verified;

-- name: DeletePostImage :one
DELETE FROM post_images i
USING posts p
WHERE i.id = sqlc.arg('image_id') AND i.post_id = p.id
  AND p.id = sqlc.arg('post_id') AND p.user_id = sqlc.arg('user_id') AND p.status = 'active'
RETURNING i.url;

-- name: DeletePostImages :many
DELETE FROM post_images i
USING posts p
WHERE i.post_id = p.id AND p.id = $1 AND p.user_id = $2
RETURNING i.url;

-- name: ArchivePost :one
UPDATE posts SET status = 'archived'
WHERE id = $1 AND user_id = $2 AND status = 'active'
RETURNING id;

-- name: GetPost :one
SELECT p.id, p.user_id, u.username, pr.avatar_url, p.skill_id, s.name AS skill_name,
       p.type, p.description, p.status, p.like_count, p.created_at,
       COALESCE(round(u.rating_sum::numeric / NULLIF(u.rating_count, 0), 2), 0)::float8 AS author_rating,
       EXISTS (SELECT 1 FROM post_likes l WHERE l.post_id = p.id AND l.user_id = sqlc.arg('viewer_id')) AS liked_by_me
FROM posts p
JOIN users u ON u.id = p.user_id AND u.status = 'active' AND u.is_email_verified
JOIN profiles pr ON pr.user_id = u.id
JOIN skills s ON s.id = p.skill_id
WHERE p.id = sqlc.arg('post_id') AND p.status = 'active';

-- name: GetUserPosts :many
SELECT p.id, p.skill_id, s.name AS skill_name, p.type, p.description, p.like_count, p.created_at,
       COALESCE(cover.url, '') AS cover_url
FROM posts p
JOIN users u ON u.id = p.user_id AND u.status = 'active' AND u.is_email_verified
JOIN skills s ON s.id = p.skill_id
LEFT JOIN LATERAL (
  SELECT i.url FROM post_images i WHERE i.post_id = p.id ORDER BY i.position LIMIT 1
) cover ON TRUE
WHERE p.user_id = sqlc.arg('target_user') AND p.status = 'active'
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: SearchPosts :many
SELECT p.id, p.user_id, u.username, pr.avatar_url, p.skill_id, s.name AS skill_name,
       p.type, p.description, p.like_count, p.created_at, COALESCE(cover.url, '') AS cover_url
FROM posts p
JOIN users u ON u.id = p.user_id AND u.status = 'active' AND u.is_email_verified
JOIN profiles pr ON pr.user_id = u.id
JOIN skills s ON s.id = p.skill_id
LEFT JOIN LATERAL (
  SELECT i.url FROM post_images i WHERE i.post_id = p.id ORDER BY i.position LIMIT 1
) cover ON TRUE
WHERE p.status = 'active'
  AND (p.description ILIKE '%' || sqlc.arg('query')::text || '%'
       OR s.name::text ILIKE '%' || sqlc.arg('query')::text || '%')
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: ListPostLikes :many
SELECT u.id, u.username, pr.avatar_url, l.created_at
FROM post_likes l
JOIN users u ON u.id = l.user_id AND u.status = 'active' AND u.is_email_verified
JOIN profiles pr ON pr.user_id = u.id
WHERE l.post_id = sqlc.arg('post_id')
ORDER BY l.created_at DESC, u.id
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: LikePost :one
INSERT INTO post_likes (post_id, user_id)
SELECT sqlc.arg('post_id'), sqlc.arg('user_id')
WHERE EXISTS (SELECT 1 FROM posts WHERE id = sqlc.arg('post_id') AND status = 'active')
ON CONFLICT (post_id, user_id) DO UPDATE SET created_at = post_likes.created_at
RETURNING post_id;

-- name: UnlikePost :one
WITH active_post AS (
  SELECT id FROM posts WHERE id = sqlc.arg('post_id') AND status = 'active'
), removed AS (
  DELETE FROM post_likes l USING active_post p
  WHERE l.post_id = p.id AND l.user_id = sqlc.arg('user_id')
  RETURNING l.post_id
)
SELECT id FROM active_post;

-- name: GetReciprocalFeedPage :many
SELECT p.id, p.type, p.description, p.like_count, p.created_at,
       s.id AS skill_id, s.name AS skill_name,
       u.id AS author_id, u.username, pr.avatar_url,
       COALESCE(round(u.rating_sum::numeric / NULLIF(u.rating_count, 0), 2), 0)::float8 AS author_rating,
       u.rating_score::float8 AS rating_score,
       m.match_tier::int AS match_tier,
       EXISTS (SELECT 1 FROM post_likes l WHERE l.post_id = p.id AND l.user_id = sqlc.arg('me')) AS liked_by_me,
       COALESCE((SELECT json_agg(i.url ORDER BY i.position) FROM post_images i WHERE i.post_id = p.id), '[]'::json)::text AS images
FROM posts p
JOIN users    u  ON u.id = p.user_id AND u.status = 'active' AND u.is_email_verified
JOIN profiles pr ON pr.user_id = u.id
JOIN skills   s  ON s.id = p.skill_id
CROSS JOIN LATERAL (
  SELECT (EXISTS (SELECT 1 FROM user_offered_skills o WHERE o.user_id = u.id
                    AND o.skill_id IN (SELECT skill_id FROM user_wanted_skills WHERE user_id = sqlc.arg('me'))))::int
       + (EXISTS (SELECT 1 FROM user_wanted_skills x WHERE x.user_id = u.id
                    AND x.skill_id IN (SELECT skill_id FROM user_offered_skills WHERE user_id = sqlc.arg('me'))))::int AS match_tier
) m
WHERE p.status = 'active'
  AND p.user_id <> sqlc.arg('me')
  AND (sqlc.narg('skill_id')::integer IS NULL OR p.skill_id = sqlc.narg('skill_id')::integer)
  AND (sqlc.narg('post_type')::text IS NULL OR p.type::text = sqlc.narg('post_type')::text)
  AND (
    sqlc.narg('cursor_id')::uuid IS NULL
    OR (m.match_tier, u.rating_score, p.created_at, p.id)
       < (sqlc.narg('cursor_tier')::int, sqlc.narg('cursor_score')::numeric, sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY m.match_tier DESC, u.rating_score DESC, p.created_at DESC, p.id DESC
LIMIT sqlc.arg('page_limit');

-- name: GetMutualMatches :many
SELECT u.id, u.username, pr.avatar_url,
       COALESCE(round(u.rating_sum::numeric / NULLIF(u.rating_count, 0), 2), 0)::float8 AS rating_average,
       u.rating_score::float8 AS rating_score,
       COALESCE((
         SELECT json_agg(s.name::text ORDER BY s.name)
         FROM user_offered_skills o
         JOIN skills s ON s.id = o.skill_id
         WHERE o.user_id = u.id
           AND o.skill_id IN (SELECT wanted.skill_id FROM user_wanted_skills wanted WHERE wanted.user_id = sqlc.arg('me'))
       ), '[]'::json)::text AS can_teach_me,
       COALESCE((
         SELECT json_agg(s.name::text ORDER BY s.name)
         FROM user_wanted_skills w
         JOIN skills s ON s.id = w.skill_id
         WHERE w.user_id = u.id
           AND w.skill_id IN (SELECT offered.skill_id FROM user_offered_skills offered WHERE offered.user_id = sqlc.arg('me'))
       ), '[]'::json)::text AS wants_from_me
FROM users u
JOIN profiles pr ON pr.user_id = u.id
WHERE u.status = 'active'
  AND u.is_email_verified
  AND u.id <> sqlc.arg('me')
  AND EXISTS (
    SELECT 1 FROM user_offered_skills o
    WHERE o.user_id = u.id
      AND o.skill_id IN (SELECT wanted.skill_id FROM user_wanted_skills wanted WHERE wanted.user_id = sqlc.arg('me'))
  )
  AND EXISTS (
    SELECT 1 FROM user_wanted_skills w
    WHERE w.user_id = u.id
      AND w.skill_id IN (SELECT offered.skill_id FROM user_offered_skills offered WHERE offered.user_id = sqlc.arg('me'))
  )
ORDER BY u.rating_score DESC, u.id
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');