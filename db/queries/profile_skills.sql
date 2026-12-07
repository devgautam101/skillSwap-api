-- name: GetMyProfile :one
SELECT u.id, u.username, u.email, pr.full_name, pr.bio, pr.avatar_url, pr.city, pr.country, pr.timezone,
       COALESCE(round(u.rating_sum::numeric / NULLIF(u.rating_count, 0), 2), 0)::float8 AS rating_avg,
       u.rating_count, w.balance AS credits_available, w.held AS credits_held,
       (SELECT count(*) FROM posts p WHERE p.user_id = u.id AND p.status = 'active') AS post_count
FROM users u
JOIN profiles pr ON pr.user_id = u.id
JOIN wallets  w  ON w.user_id  = u.id
WHERE u.id = $1;

-- name: GetPublicProfile :one
SELECT u.id, u.username, pr.full_name, pr.bio, pr.avatar_url, pr.city, pr.country,
       COALESCE(round(u.rating_sum::numeric / NULLIF(u.rating_count, 0), 2), 0)::float8 AS rating_avg,
       u.rating_count,
       (SELECT count(*) FROM posts p WHERE p.user_id = u.id AND p.status = 'active') AS post_count
FROM users u
JOIN profiles pr ON pr.user_id = u.id
WHERE u.id = $1 AND u.status = 'active' AND u.is_email_verified;

-- name: GetOfferedSkillsForUser :many
SELECT s.id AS skill_id, s.name, s.slug, o.level, o.years_experience, o.description
FROM user_offered_skills o
JOIN skills s ON s.id = o.skill_id AND s.is_approved
WHERE o.user_id = $1
ORDER BY s.name;

-- name: GetWantedSkillsForUser :many
SELECT s.id AS skill_id, s.name, s.slug, w.note
FROM user_wanted_skills w
JOIN skills s ON s.id = w.skill_id AND s.is_approved
WHERE w.user_id = $1
ORDER BY s.name;

-- name: UpdateProfile :one
UPDATE profiles
   SET full_name  = COALESCE(sqlc.narg('full_name'), full_name),
       bio        = COALESCE(sqlc.narg('bio'), bio),
       avatar_url = COALESCE(sqlc.narg('avatar_url'), avatar_url),
       city       = COALESCE(sqlc.narg('city'), city),
       country    = COALESCE(sqlc.narg('country'), country),
       timezone   = COALESCE(sqlc.narg('timezone'), timezone)
 WHERE user_id = sqlc.arg('user_id')
RETURNING *;

-- name: ReplaceAvatar :one
WITH previous AS (
  SELECT p.avatar_url FROM profiles AS p WHERE p.user_id = $1 FOR UPDATE
), updated AS (
  UPDATE profiles AS p SET avatar_url = $2 WHERE p.user_id = $1 RETURNING p.avatar_url
)
SELECT previous.avatar_url AS previous_avatar_url, updated.avatar_url AS avatar_url
FROM previous, updated;

-- name: ClearAvatar :one
WITH previous AS (
  SELECT p.avatar_url FROM profiles AS p WHERE p.user_id = $1 FOR UPDATE
), updated AS (
  UPDATE profiles AS p SET avatar_url = NULL WHERE p.user_id = $1 RETURNING p.avatar_url
)
SELECT previous.avatar_url AS previous_avatar_url, updated.avatar_url AS avatar_url
FROM previous, updated;

-- name: UpsertOfferedSkill :one
INSERT INTO user_offered_skills (user_id, skill_id, level, years_experience, description)
SELECT $1, $2, $3, $4, $5
WHERE EXISTS (SELECT 1 FROM skills WHERE id = $2 AND is_approved)
ON CONFLICT (user_id, skill_id) DO UPDATE
  SET level = EXCLUDED.level,
      years_experience = EXCLUDED.years_experience,
      description = EXCLUDED.description
RETURNING *;

-- name: DeleteOfferedSkill :exec
DELETE FROM user_offered_skills WHERE user_id = $1 AND skill_id = $2;

-- name: UpsertWantedSkill :one
INSERT INTO user_wanted_skills (user_id, skill_id, note)
SELECT $1, $2, $3
WHERE EXISTS (SELECT 1 FROM skills WHERE id = $2 AND is_approved)
ON CONFLICT (user_id, skill_id) DO UPDATE SET note = EXCLUDED.note
RETURNING *;

-- name: DeleteWantedSkill :exec
DELETE FROM user_wanted_skills WHERE user_id = $1 AND skill_id = $2;

-- name: ListApprovedSkills :many
SELECT s.id, s.name, s.slug, c.id AS category_id, c.name AS category_name
FROM skills s
JOIN skill_categories c ON c.id = s.category_id
WHERE s.is_approved
ORDER BY c.name, s.name;

-- name: ListSkillCategories :many
SELECT id, name
FROM skill_categories
ORDER BY name;

-- name: SearchSkillsAutocomplete :many
SELECT id, name, slug FROM skills
WHERE is_approved AND (name ILIKE sqlc.arg('query')::text || '%' OR name::text % sqlc.arg('query')::text)
ORDER BY similarity(name::text, sqlc.arg('query')::text) DESC, name
LIMIT 8;

-- name: SuggestSkill :one
INSERT INTO skills (category_id, name, slug, is_approved)
VALUES ($1, $2, $3, false)
ON CONFLICT (slug) DO NOTHING
RETURNING id;