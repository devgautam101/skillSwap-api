-- name: AdminCheckGuard :one
SELECT id, username, role
FROM users
WHERE id = $1 AND role = 'admin' AND status = 'active' AND is_email_verified;

-- name: AdminGetDashboardKPIs :one
SELECT
  (SELECT count(*) FROM users)                                                     AS total_users,
  (SELECT count(*) FROM users WHERE status = 'active')                             AS active_users,
  (SELECT count(*) FROM users WHERE status = 'suspended')                          AS suspended_users,
  (SELECT count(*) FROM users WHERE status = 'pending_deletion')                   AS pending_deletion_users,
  (SELECT count(*) FROM users WHERE is_email_verified)                             AS verified_users,
  (SELECT count(*) FROM users WHERE NOT is_email_verified)                         AS unverified_users,
  (SELECT count(*) FROM users WHERE created_at >= now() - interval '7 days')       AS new_users_last_7d,
  (SELECT count(*) FROM users WHERE last_active_at >= now() - interval '24 hours') AS daily_active_users,
  (SELECT count(DISTINCT user_id) FROM user_offered_skills)                        AS total_users_sharing_skills,
  (SELECT count(DISTINCT user_id) FROM user_wanted_skills)                         AS total_users_learning_skills,
  (SELECT count(*) FROM skills WHERE is_approved)                                  AS approved_skills_count,
  (SELECT count(*) FROM skills WHERE NOT is_approved)                              AS pending_skill_approvals,
  (SELECT count(*) FROM posts WHERE status = 'active')                             AS active_posts,
  (SELECT count(*) FROM skill_requests WHERE status = 'open')                      AS open_requests,
  (SELECT count(*) FROM skill_requests WHERE status = 'matched')                   AS matched_requests,
  (SELECT count(*) FROM skill_requests WHERE status = 'completed')                 AS completed_sessions,
  (SELECT COALESCE(sum(balance), 0)::bigint FROM wallets)                          AS total_spendable_credits,
  (SELECT COALESCE(sum(held), 0)::bigint FROM wallets)                             AS total_held_credits;

-- name: AdminListUsers :many
SELECT u.id, u.email, u.username, pr.full_name, pr.avatar_url, pr.city, pr.country,
       u.role, u.status, u.is_email_verified,
       COALESCE(round(u.rating_sum::numeric / NULLIF(u.rating_count, 0), 2), 0)::float8 AS rating_avg,
       u.rating_count, w.balance AS credits_balance, w.held AS credits_held,
       (SELECT count(*) FROM user_offered_skills o WHERE o.user_id = u.id) AS skills_shared_count,
       (SELECT count(*) FROM user_wanted_skills  x WHERE x.user_id = u.id) AS skills_wanted_count,
       (SELECT count(*) FROM posts p WHERE p.user_id = u.id AND p.status = 'active') AS active_posts_count,
       u.last_login_at, u.last_active_at, u.created_at
FROM users u
LEFT JOIN profiles pr ON pr.user_id = u.id
LEFT JOIN wallets  w  ON w.user_id  = u.id
WHERE (sqlc.narg('search')::text IS NULL
       OR u.email ILIKE '%' || sqlc.narg('search')::text || '%'
       OR u.username ILIKE '%' || sqlc.narg('search')::text || '%'
       OR pr.full_name ILIKE '%' || sqlc.narg('search')::text || '%')
  AND (sqlc.narg('status')::account_status IS NULL OR u.status = sqlc.narg('status')::account_status)
  AND (sqlc.narg('role')::user_role IS NULL OR u.role = sqlc.narg('role')::user_role)
ORDER BY u.created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: AdminUpdateUser :one
WITH upd_user AS (
  UPDATE users AS u
     SET role                  = COALESCE(sqlc.narg('role')::user_role, u.role),
         status                = COALESCE(sqlc.narg('status')::account_status, u.status),
         is_email_verified     = COALESCE(sqlc.narg('is_email_verified')::boolean, u.is_email_verified),
         email_verified_at     = CASE
           WHEN sqlc.narg('is_email_verified')::boolean = true THEN COALESCE(u.email_verified_at, now())
           WHEN sqlc.narg('is_email_verified')::boolean = false THEN NULL
           ELSE u.email_verified_at
         END,
         deletion_requested_at = CASE
           WHEN sqlc.narg('status')::account_status = 'active' THEN NULL
           WHEN sqlc.narg('status')::account_status = 'pending_deletion'
                AND u.status <> 'pending_deletion' THEN now()
           ELSE u.deletion_requested_at
         END
   WHERE u.id = sqlc.arg('target_user_id')
  RETURNING u.id, u.email, u.username, u.role, u.status, u.is_email_verified
), upd_profile AS (
  UPDATE profiles
     SET full_name = COALESCE(sqlc.narg('full_name')::text, profiles.full_name),
         city = COALESCE(sqlc.narg('city')::text, profiles.city),
         country = COALESCE(sqlc.narg('country')::text, profiles.country)
   WHERE profiles.user_id = sqlc.arg('target_user_id')
), revoke_if_not_active AS (
  UPDATE refresh_tokens AS rt SET revoked_at = now()
   WHERE rt.user_id IN (SELECT uu.id FROM upd_user AS uu WHERE uu.status <> 'active')
     AND rt.revoked_at IS NULL
), log_action AS (
  INSERT INTO admin_audit_logs (admin_id, target_user, action, details)
  SELECT sqlc.arg('admin_id'), uu.id, 'UPDATE_USER',
         jsonb_build_object(
           'role', uu.role, 'status', uu.status,
           'is_email_verified', uu.is_email_verified,
           'full_name', sqlc.narg('full_name'),
           'city', sqlc.narg('city'),
           'country', sqlc.narg('country')
         )
  FROM upd_user AS uu
)
SELECT uu.id, uu.email, uu.username, uu.role, uu.status, uu.is_email_verified
FROM upd_user AS uu;

-- name: AdminDeleteUser :exec
SELECT fn_admin_delete_user(sqlc.arg('target_user_id'), sqlc.arg('admin_id'));

-- name: AdminLockUser :one
SELECT id FROM users WHERE id = $1 FOR UPDATE;

-- name: AdminAdjustCredits :one
SELECT fn_admin_adjust_credits(sqlc.arg('target_user_id'), sqlc.arg('admin_id'), sqlc.arg('delta'), sqlc.arg('note'))::int AS new_balance;

-- name: AdminSkillStats :many
SELECT c.name AS category, s.id AS skill_id, s.name AS skill, s.is_approved,
       (SELECT count(*) FROM user_offered_skills o WHERE o.skill_id = s.id) AS users_sharing,
       (SELECT count(*) FROM user_wanted_skills  w WHERE w.skill_id = s.id) AS users_wanting,
       (SELECT count(*) FROM skill_requests      r WHERE r.skill_id = s.id AND r.status = 'completed') AS completed_swaps
FROM skills s
JOIN skill_categories c ON c.id = s.category_id
ORDER BY users_sharing DESC, users_wanting DESC;

-- name: AdminCreateSkillCategory :one
WITH created AS (
  INSERT INTO skill_categories (name)
  VALUES (sqlc.arg('name'))
  RETURNING id, name
), audit AS (
  INSERT INTO admin_audit_logs (admin_id, action, details)
  SELECT sqlc.arg('admin_id'), 'CREATE_SKILL_CATEGORY',
         jsonb_build_object('category_id', created.id, 'name', created.name)
  FROM created
)
SELECT created.id, created.name
FROM created;

-- name: AdminApproveSkill :one
WITH approved AS (
  UPDATE skills AS s SET is_approved = true WHERE s.id = sqlc.arg('skill_id')
  RETURNING s.id, s.name, s.is_approved
), audit AS (
  INSERT INTO admin_audit_logs (admin_id, action, details)
  SELECT sqlc.arg('admin_id'), 'APPROVE_SKILL', jsonb_build_object('skill_id', approved.id, 'name', approved.name)
  FROM approved
)
SELECT approved.id, approved.name, approved.is_approved FROM approved;

-- name: AdminDeleteSkillSuggestion :one
WITH removed AS (
  DELETE FROM skills AS s WHERE s.id = sqlc.arg('skill_id') AND NOT s.is_approved
  RETURNING s.id, s.name
), audit AS (
  INSERT INTO admin_audit_logs (admin_id, action, details)
  SELECT sqlc.arg('admin_id'), 'DELETE_SKILL_SUGGESTION',
         jsonb_build_object('skill_id', removed.id, 'name', removed.name)
  FROM removed
)
SELECT removed.id, removed.name FROM removed;

-- name: AdminRemovePost :one
WITH removed AS (
  UPDATE posts AS p SET status = 'removed'
  WHERE p.id = sqlc.arg('post_id') AND p.status <> 'removed'
  RETURNING p.id, p.status, p.user_id
), audit AS (
  INSERT INTO admin_audit_logs (admin_id, target_user, action, details)
  SELECT sqlc.arg('admin_id'), removed.user_id, 'REMOVE_POST',
         jsonb_build_object('post_id', removed.id)
  FROM removed
)
SELECT removed.id, removed.status FROM removed;

-- name: AdminGetUserDetail :one
SELECT u.id, u.email, u.username, u.role, u.status, u.is_email_verified,
       u.rating_sum, u.rating_count,
       COALESCE(round(u.rating_sum::numeric / NULLIF(u.rating_count, 0), 2), 0)::float8 AS rating_average,
       u.last_login_at, u.last_active_at, u.created_at,
       pr.full_name, pr.bio, pr.avatar_url, pr.city, pr.country, pr.timezone,
       COALESCE(w.balance, 0)::int AS credits_balance, COALESCE(w.held, 0)::int AS credits_held
FROM users u
LEFT JOIN profiles pr ON pr.user_id = u.id
LEFT JOIN wallets w ON w.user_id = u.id
WHERE u.id = sqlc.arg('user_id');

-- name: AdminGetUserMedia :many
SELECT avatar_url AS url FROM profiles
WHERE profiles.user_id = sqlc.arg('user_id') AND profiles.avatar_url IS NOT NULL AND profiles.avatar_url <> ''
UNION ALL
SELECT i.url
FROM post_images i
JOIN posts p ON p.id = i.post_id
WHERE p.user_id = sqlc.arg('user_id');

-- name: AdminListPosts :many
SELECT p.id, p.user_id, u.username, s.name AS skill, p.type, p.description, p.status,
       p.like_count, p.created_at,
       COALESCE(cover.url, '') AS cover_url
FROM posts p
JOIN users u ON u.id = p.user_id
JOIN skills s ON s.id = p.skill_id
LEFT JOIN LATERAL (
  SELECT i.url FROM post_images i WHERE i.post_id = p.id ORDER BY i.position LIMIT 1
) cover ON TRUE
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: AdminLeaderboard :many
(
  SELECT 'teacher'::text AS kind, u.id AS user_id, u.username,
         u.rating_score::float8 AS rating_score, count(r.id)::bigint AS completed_sessions
  FROM users u
  JOIN skill_requests r ON r.provider_id = u.id AND r.status = 'completed'
  WHERE u.status = 'active' AND u.is_email_verified
  GROUP BY u.id
  ORDER BY u.rating_score DESC, completed_sessions DESC, u.id
  LIMIT sqlc.arg('page_limit')
)
UNION ALL
(
  SELECT 'learner'::text AS kind, u.id AS user_id, u.username,
         u.rating_score::float8 AS rating_score, count(r.id)::bigint AS completed_sessions
  FROM users u
  JOIN skill_requests r ON r.requester_id = u.id AND r.status = 'completed'
  WHERE u.status = 'active' AND u.is_email_verified
  GROUP BY u.id
  ORDER BY u.rating_score DESC, completed_sessions DESC, u.id
  LIMIT sqlc.arg('page_limit')
)
ORDER BY kind, rating_score DESC, completed_sessions DESC, user_id;

-- name: AdminListAuditLogs :many
SELECT l.id, l.action, l.target_user, l.details, l.created_at, a.username AS admin_username
FROM admin_audit_logs l
LEFT JOIN users a ON a.id = l.admin_id
ORDER BY l.created_at DESC
LIMIT $1 OFFSET $2;