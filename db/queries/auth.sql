-- name: CheckAvailability :one
SELECT
  EXISTS (SELECT 1 FROM users WHERE email = sqlc.arg('email')::citext)       AS email_taken,
  EXISTS (SELECT 1 FROM users WHERE username = sqlc.arg('username')::citext) AS username_taken;

-- name: RegisterUserWithOTP :one
WITH u AS (
  INSERT INTO users (email, username, password_hash)
  VALUES (sqlc.arg('email'), sqlc.arg('username'), sqlc.arg('password_hash'))
  RETURNING id
), p AS (
  INSERT INTO profiles (user_id, full_name)
  SELECT id, sqlc.arg('full_name') FROM u
), o AS (
  INSERT INTO email_otps (user_id, purpose, otp_hash, expires_at)
  SELECT id, 'email_verification', sqlc.arg('otp_hash'), sqlc.arg('otp_expires_at') FROM u
)
SELECT id FROM u;

-- name: CanResendOTP :one
SELECT (count(*) < 3 AND coalesce(max(created_at) < now() - interval '60 seconds', true))::boolean AS can_resend
FROM email_otps
WHERE user_id = $1 AND purpose = $2 AND created_at > now() - interval '10 minutes';

-- name: CreateEmailOTP :one
INSERT INTO email_otps (user_id, purpose, otp_hash, expires_at)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: FinalizeEmailOTP :exec
UPDATE email_otps SET consumed_at = now()
WHERE user_id = $1 AND purpose = $2 AND consumed_at IS NULL AND id <> $3;

-- name: DiscardEmailOTP :exec
UPDATE email_otps SET consumed_at = now()
WHERE id = $1 AND user_id = $2 AND purpose = $3 AND consumed_at IS NULL;

-- name: VerifyEmailOTP :one
WITH candidate AS (
  SELECT o.id FROM email_otps o JOIN users u ON u.id = o.user_id
  WHERE u.email = sqlc.arg('email')::citext AND o.purpose = 'email_verification'
    AND o.consumed_at IS NULL AND o.expires_at > now() AND o.attempts < o.max_attempts
  ORDER BY (o.otp_hash = sqlc.arg('otp_hash')) DESC, o.created_at DESC
  LIMIT 1 FOR UPDATE OF o
), bump AS (
  UPDATE email_otps e
     SET attempts = e.attempts + 1,
         consumed_at = CASE WHEN e.otp_hash = sqlc.arg('otp_hash') THEN now() END
    FROM candidate c WHERE e.id = c.id
  RETURNING e.user_id, (e.consumed_at IS NOT NULL) AS ok
), verified AS (
  UPDATE users SET is_email_verified = true, email_verified_at = now()
  WHERE id IN (SELECT user_id FROM bump WHERE ok) RETURNING id
)
SELECT COALESCE((SELECT ok FROM bump), false)::boolean AS verified;

-- name: GetUserByEmail :one
SELECT id, email, username, is_email_verified
FROM users
WHERE email = $1;

-- name: GetUserForLogin :one
SELECT id, username, role, status, password_hash
FROM users
WHERE email = $1 AND is_email_verified AND status <> 'suspended';

-- name: GetUserForPasswordChange :one
SELECT id, email, username, password_hash
FROM users
WHERE id = $1;

-- name: UpdatePassword :exec
UPDATE users SET password_hash = $2 WHERE id = $1;

-- name: MarkUserLoggedIn :one
UPDATE users
   SET last_login_at = now(),
       last_active_at = now(),
       status = CASE WHEN status = 'pending_deletion' THEN 'active' ELSE status END,
       deletion_requested_at = CASE WHEN status = 'pending_deletion' THEN NULL ELSE deletion_requested_at END
 WHERE id = $1
RETURNING id, status, last_login_at;

-- name: StoreRefreshToken :one
INSERT INTO refresh_tokens (user_id, family_id, token_hash, user_agent, ip, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, family_id;

-- name: RotateRefreshToken :one
WITH old AS (
  UPDATE refresh_tokens AS rt SET revoked_at = now(), last_used_at = now()
  WHERE rt.token_hash = sqlc.arg('old_token_hash')
    AND rt.revoked_at IS NULL
    AND rt.expires_at > now()
  RETURNING rt.user_id, rt.family_id
), fresh AS (
  INSERT INTO refresh_tokens (user_id, family_id, token_hash, user_agent, ip, expires_at)
  SELECT user_id, family_id, sqlc.arg('new_token_hash'), sqlc.narg('user_agent'),
         sqlc.narg('ip')::inet, sqlc.arg('expires_at') FROM old
  RETURNING id
), touch AS (
  UPDATE users SET last_active_at = now() WHERE id IN (SELECT user_id FROM old) RETURNING id
)
SELECT o.user_id, f.id AS new_token_id FROM old o, fresh f;

-- name: RevokeTokenFamilyOnReuse :exec
UPDATE refresh_tokens AS current_token SET revoked_at = now()
WHERE current_token.revoked_at IS NULL
  AND current_token.family_id = (
    SELECT used_token.family_id
    FROM refresh_tokens AS used_token
    WHERE used_token.token_hash = $1 AND used_token.revoked_at IS NOT NULL
  );

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens SET revoked_at = now()
WHERE token_hash = $1 AND user_id = $2 AND revoked_at IS NULL;

-- name: RevokeAllUserTokens :exec
UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: GetAuthUserStatus :one
SELECT id, role FROM users WHERE id = $1 AND status = 'active' AND is_email_verified;

-- name: ResetPasswordWithOTP :one
WITH candidate AS (
  SELECT o.id FROM email_otps o JOIN users u ON u.id = o.user_id
  WHERE u.email = sqlc.arg('email')::citext AND o.purpose = 'password_reset'
    AND o.consumed_at IS NULL AND o.expires_at > now() AND o.attempts < o.max_attempts
  ORDER BY (o.otp_hash = sqlc.arg('otp_hash')) DESC, o.created_at DESC
  LIMIT 1 FOR UPDATE OF o
), bump AS (
  UPDATE email_otps e
     SET attempts = e.attempts + 1,
         consumed_at = CASE WHEN e.otp_hash = sqlc.arg('otp_hash') THEN now() END
    FROM candidate c WHERE e.id = c.id
  RETURNING e.user_id, (e.consumed_at IS NOT NULL) AS ok
), pw AS (
  UPDATE users SET password_hash = sqlc.arg('new_password_hash')
  WHERE id IN (SELECT user_id FROM bump WHERE ok) RETURNING id
), revoke AS (
  UPDATE refresh_tokens SET revoked_at = now()
  WHERE user_id IN (SELECT id FROM pw) AND revoked_at IS NULL RETURNING 1
)
SELECT COALESCE((SELECT ok FROM bump), false)::boolean AS password_reset;

-- name: RequestAccountDeletion :exec
WITH changed AS (
  UPDATE users AS u SET status = 'pending_deletion', deletion_requested_at = now()
  WHERE u.id = $1
  RETURNING u.id
)
UPDATE refresh_tokens AS rt SET revoked_at = now()
WHERE rt.user_id IN (SELECT changed.id FROM changed) AND rt.revoked_at IS NULL;