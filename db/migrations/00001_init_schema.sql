-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS citext;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TYPE user_role       AS ENUM ('user', 'admin');
CREATE TYPE account_status  AS ENUM ('active', 'suspended', 'pending_deletion');
CREATE TYPE otp_purpose     AS ENUM ('email_verification', 'password_reset', 'email_change');
CREATE TYPE skill_level     AS ENUM ('beginner', 'intermediate', 'advanced', 'expert');
CREATE TYPE post_type       AS ENUM ('offer', 'request');
CREATE TYPE post_status     AS ENUM ('active', 'archived', 'removed');
CREATE TYPE request_status  AS ENUM ('open', 'matched', 'completed', 'expired', 'cancelled');
CREATE TYPE credit_txn_type AS ENUM ('signup_bonus', 'hold', 'refund', 'spend', 'earn', 'admin_adjust');

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN NEW.updated_at := now(); RETURN NEW; END $$;
-- +goose StatementEnd

CREATE TABLE users (
  id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email                 citext NOT NULL UNIQUE,
  username              citext NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9_]{3,30}$'),
  password_hash         text   NOT NULL,
  role                  user_role      NOT NULL DEFAULT 'user',
  status                account_status NOT NULL DEFAULT 'active',
  is_email_verified     boolean NOT NULL DEFAULT false,
  email_verified_at     timestamptz,
  last_login_at         timestamptz,
  last_active_at        timestamptz NOT NULL DEFAULT now(),
  deletion_requested_at timestamptz,
  rating_sum            integer NOT NULL DEFAULT 0,
  rating_count          integer NOT NULL DEFAULT 0,
  rating_score          numeric(5,3) GENERATED ALWAYS AS ((rating_sum + 17.5) / (rating_count + 5)) STORED,
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER trg_users_updated BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE INDEX idx_users_feed_rank  ON users (rating_score DESC) WHERE status = 'active' AND is_email_verified;
CREATE INDEX idx_users_inactive   ON users (last_active_at)    WHERE status = 'pending_deletion';
CREATE INDEX idx_users_unverified ON users (created_at)        WHERE NOT is_email_verified;

CREATE TABLE profiles (
  user_id    uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  full_name  text NOT NULL,
  bio        text,
  avatar_url text,
  city       text,
  country    text,
  timezone   text NOT NULL DEFAULT 'UTC',
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER trg_profiles_updated BEFORE UPDATE ON profiles FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE email_otps (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  purpose      otp_purpose NOT NULL,
  otp_hash     text NOT NULL,
  attempts     smallint NOT NULL DEFAULT 0,
  max_attempts smallint NOT NULL DEFAULT 5,
  expires_at   timestamptz NOT NULL,
  consumed_at  timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_otps_lookup ON email_otps (user_id, purpose, created_at DESC) WHERE consumed_at IS NULL;
CREATE INDEX idx_otps_expiry ON email_otps (expires_at);

CREATE TABLE refresh_tokens (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  family_id    uuid NOT NULL,
  token_hash   text NOT NULL UNIQUE,
  user_agent   text,
  ip           inet,
  expires_at   timestamptz NOT NULL,
  revoked_at   timestamptz,
  last_used_at timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_rt_user   ON refresh_tokens (user_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_rt_family ON refresh_tokens (family_id);
CREATE INDEX idx_rt_expiry ON refresh_tokens (expires_at);

CREATE TABLE skill_categories (
  id   smallserial PRIMARY KEY,
  name text NOT NULL UNIQUE
);

CREATE TABLE skills (
  id          serial PRIMARY KEY,
  category_id smallint NOT NULL REFERENCES skill_categories(id),
  name        citext NOT NULL UNIQUE,
  slug        text   NOT NULL UNIQUE,
  is_approved boolean NOT NULL DEFAULT true,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_skills_category  ON skills (category_id);
CREATE INDEX idx_skills_name_trgm ON skills USING gin ((name::text) gin_trgm_ops);

CREATE TABLE user_offered_skills (
  user_id          uuid    NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
  skill_id         integer NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
  level            skill_level NOT NULL DEFAULT 'intermediate',
  years_experience smallint CHECK (years_experience BETWEEN 0 AND 80),
  description      text,
  created_at       timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, skill_id)
);
CREATE INDEX idx_offered_skill ON user_offered_skills (skill_id);

CREATE TABLE user_wanted_skills (
  user_id    uuid    NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
  skill_id   integer NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
  note       text,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, skill_id)
);
CREATE INDEX idx_wanted_skill ON user_wanted_skills (skill_id);

CREATE TABLE posts (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid    NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
  skill_id    integer NOT NULL REFERENCES skills(id),
  type        post_type   NOT NULL,
  description text        NOT NULL CHECK (length(description) BETWEEN 1 AND 2000),
  status      post_status NOT NULL DEFAULT 'active',
  like_count  integer     NOT NULL DEFAULT 0 CHECK (like_count >= 0),
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER trg_posts_updated BEFORE UPDATE ON posts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE INDEX idx_posts_user   ON posts (user_id, created_at DESC);
CREATE INDEX idx_posts_skill  ON posts (skill_id) WHERE status = 'active';
CREATE INDEX idx_posts_active ON posts (created_at DESC, id DESC) WHERE status = 'active';

CREATE TABLE post_images (
  id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  post_id  uuid NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
  url      text NOT NULL,
  position smallint NOT NULL DEFAULT 0 CHECK (position BETWEEN 0 AND 4),
  UNIQUE (post_id, position)
);

CREATE TABLE post_likes (
  post_id    uuid NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (post_id, user_id)
);
CREATE INDEX idx_likes_user ON post_likes (user_id);

-- +goose StatementBegin
CREATE FUNCTION trg_like_counter() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN UPDATE posts SET like_count = like_count + 1 WHERE id = NEW.post_id;
  ELSE                     UPDATE posts SET like_count = GREATEST(like_count - 1, 0) WHERE id = OLD.post_id;
  END IF;
  RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_post_likes AFTER INSERT OR DELETE ON post_likes FOR EACH ROW EXECUTE FUNCTION trg_like_counter();

CREATE TABLE skill_requests (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  requester_id uuid    NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider_id  uuid    REFERENCES users(id) ON DELETE SET NULL,
  skill_id     integer NOT NULL REFERENCES skills(id),
  post_id      uuid    REFERENCES posts(id) ON DELETE SET NULL,
  message      text,
  credits_held integer NOT NULL DEFAULT 1 CHECK (credits_held > 0),
  status       request_status NOT NULL DEFAULT 'open',
  expires_at   timestamptz NOT NULL DEFAULT now() + interval '7 days',
  matched_at   timestamptz,
  completed_at timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  CHECK (provider_id IS DISTINCT FROM requester_id),
  CHECK (status <> 'matched' OR provider_id IS NOT NULL)
);
CREATE INDEX idx_req_requester  ON skill_requests (requester_id, created_at DESC);
CREATE INDEX idx_req_provider   ON skill_requests (provider_id) WHERE provider_id IS NOT NULL;
CREATE INDEX idx_req_open_skill ON skill_requests (skill_id, created_at DESC) WHERE status = 'open';
CREATE INDEX idx_req_open_expiry ON skill_requests (expires_at) WHERE status = 'open';
CREATE UNIQUE INDEX uq_req_live ON skill_requests (requester_id, skill_id) WHERE status IN ('open', 'matched');

CREATE TABLE wallets (
  user_id    uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  balance    integer NOT NULL DEFAULT 0 CHECK (balance >= 0),
  held       integer NOT NULL DEFAULT 0 CHECK (held >= 0),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE credit_transactions (
  id            bigserial PRIMARY KEY,
  user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  request_id    uuid REFERENCES skill_requests(id) ON DELETE SET NULL,
  type          credit_txn_type NOT NULL,
  delta_balance integer NOT NULL,
  delta_held    integer NOT NULL DEFAULT 0,
  note          text,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_txn_user ON credit_transactions (user_id, created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION trg_new_user_wallet() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO wallets (user_id, balance) VALUES (NEW.id, 3);
  INSERT INTO credit_transactions (user_id, type, delta_balance, note)
  VALUES (NEW.id, 'signup_bonus', 3, 'Welcome bonus');
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_users_wallet AFTER INSERT ON users FOR EACH ROW EXECUTE FUNCTION trg_new_user_wallet();

CREATE TABLE ratings (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  request_id uuid NOT NULL REFERENCES skill_requests(id) ON DELETE CASCADE,
  rater_id   uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  ratee_id   uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  score      smallint NOT NULL CHECK (score BETWEEN 1 AND 5),
  comment    text,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (request_id, rater_id),
  CHECK (rater_id <> ratee_id)
);
CREATE INDEX idx_ratings_ratee ON ratings (ratee_id, created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION trg_apply_rating() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r skill_requests%ROWTYPE;
BEGIN
  SELECT * INTO r FROM skill_requests WHERE id = NEW.request_id;
  IF r.status <> 'completed' THEN RAISE EXCEPTION 'REQUEST_NOT_COMPLETED'; END IF;
  IF NOT ((NEW.rater_id = r.requester_id AND NEW.ratee_id = r.provider_id)
       OR (NEW.rater_id = r.provider_id  AND NEW.ratee_id = r.requester_id)) THEN
    RAISE EXCEPTION 'RATER_NOT_PART_OF_REQUEST';
  END IF;
  UPDATE users SET rating_sum = rating_sum + NEW.score, rating_count = rating_count + 1 WHERE id = NEW.ratee_id;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_ratings_apply BEFORE INSERT ON ratings FOR EACH ROW EXECUTE FUNCTION trg_apply_rating();

-- +goose StatementBegin
CREATE FUNCTION fn_create_request(
  p_requester uuid, p_skill integer, p_post uuid, p_message text,
  p_request_id uuid DEFAULT gen_random_uuid()
) RETURNS uuid LANGUAGE plpgsql AS $$
BEGIN
  UPDATE wallets SET balance = balance - 1, held = held + 1, updated_at = now()
   WHERE user_id = p_requester AND balance >= 1;
  IF NOT FOUND THEN RAISE EXCEPTION 'INSUFFICIENT_CREDITS'; END IF;

  INSERT INTO skill_requests (id, requester_id, skill_id, post_id, message)
  VALUES (p_request_id, p_requester, p_skill, p_post, p_message);

  INSERT INTO credit_transactions (user_id, request_id, type, delta_balance, delta_held, note)
  VALUES (p_requester, p_request_id, 'hold', -1, 1, 'Credit held for skill request');

  UPDATE users SET last_active_at = now() WHERE id = p_requester;
  RETURN p_request_id;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION fn_accept_request(p_request uuid, p_provider uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE r skill_requests%ROWTYPE;
BEGIN
  SELECT * INTO r FROM skill_requests WHERE id = p_request FOR UPDATE;
  IF NOT FOUND                                   THEN RAISE EXCEPTION 'REQUEST_NOT_FOUND'; END IF;
  IF r.status <> 'open' OR r.expires_at <= now() THEN RAISE EXCEPTION 'REQUEST_NOT_OPEN'; END IF;
  IF r.requester_id = p_provider                 THEN RAISE EXCEPTION 'CANNOT_ACCEPT_OWN_REQUEST'; END IF;
  IF NOT EXISTS (SELECT 1 FROM user_offered_skills WHERE user_id = p_provider AND skill_id = r.skill_id)
                                                 THEN RAISE EXCEPTION 'PROVIDER_DOES_NOT_OFFER_SKILL'; END IF;
  IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_provider AND status = 'active' AND is_email_verified)
                                                 THEN RAISE EXCEPTION 'PROVIDER_NOT_ELIGIBLE'; END IF;
  UPDATE skill_requests SET status = 'matched', provider_id = p_provider, matched_at = now() WHERE id = p_request;
  UPDATE users SET last_active_at = now() WHERE id = p_provider;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION fn_complete_request(p_request uuid, p_requester uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE r skill_requests%ROWTYPE;
BEGIN
  SELECT * INTO r FROM skill_requests WHERE id = p_request AND requester_id = p_requester FOR UPDATE;
  IF NOT FOUND OR r.status <> 'matched' THEN RAISE EXCEPTION 'REQUEST_NOT_MATCHED'; END IF;

  UPDATE wallets SET held    = held - r.credits_held,    updated_at = now() WHERE user_id = r.requester_id;
  UPDATE wallets SET balance = balance + r.credits_held, updated_at = now() WHERE user_id = r.provider_id;

  INSERT INTO credit_transactions (user_id, request_id, type, delta_balance, delta_held, note) VALUES
    (r.requester_id, r.id, 'spend', 0,              -r.credits_held, 'Credit spent on completed session'),
    (r.provider_id,  r.id, 'earn',  r.credits_held,  0,              'Credit earned for teaching');

  UPDATE skill_requests SET status = 'completed', completed_at = now() WHERE id = r.id;
  UPDATE users SET last_active_at = now() WHERE id IN (r.requester_id, r.provider_id);
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION fn_cancel_request(p_request uuid, p_requester uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE r skill_requests%ROWTYPE;
BEGIN
  SELECT * INTO r FROM skill_requests WHERE id = p_request AND requester_id = p_requester FOR UPDATE;
  IF NOT FOUND OR r.status <> 'open' THEN RAISE EXCEPTION 'REQUEST_NOT_CANCELLABLE'; END IF;
  UPDATE wallets SET balance = balance + r.credits_held, held = held - r.credits_held, updated_at = now()
   WHERE user_id = r.requester_id;
  INSERT INTO credit_transactions (user_id, request_id, type, delta_balance, delta_held, note)
  VALUES (r.requester_id, r.id, 'refund', r.credits_held, -r.credits_held, 'Request cancelled');
  UPDATE skill_requests SET status = 'cancelled' WHERE id = r.id;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION fn_expire_requests() RETURNS integer LANGUAGE plpgsql AS $$
DECLARE n integer;
BEGIN
  WITH expired AS (
    UPDATE skill_requests SET status = 'expired'
     WHERE status = 'open' AND expires_at <= now()
    RETURNING id, requester_id, credits_held
  ), refunded AS (
    UPDATE wallets w SET balance = w.balance + e.total, held = w.held - e.total, updated_at = now()
      FROM (SELECT requester_id, sum(credits_held)::int AS total FROM expired GROUP BY requester_id) e
     WHERE w.user_id = e.requester_id
    RETURNING w.user_id
  ), ledger AS (
    INSERT INTO credit_transactions (user_id, request_id, type, delta_balance, delta_held, note)
    SELECT requester_id, id, 'refund', credits_held, -credits_held, 'No match within 7 days - refunded'
      FROM expired
    RETURNING 1
  )
  SELECT count(*) INTO n FROM expired;
  RETURN n;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION fn_purge_inactive_users(p_days integer DEFAULT 30) RETURNS integer LANGUAGE plpgsql AS $$
DECLARE n integer;
BEGIN
  UPDATE skill_requests r SET status = 'open', provider_id = NULL, matched_at = NULL
   WHERE r.status = 'matched'
     AND r.provider_id IN (SELECT id FROM users
                            WHERE status = 'pending_deletion'
                              AND last_active_at < now() - make_interval(days => p_days));
  DELETE FROM users
   WHERE status = 'pending_deletion'
     AND last_active_at < now() - make_interval(days => p_days);
  GET DIAGNOSTICS n = ROW_COUNT;
  RETURN n;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION fn_nightly_maintenance()
RETURNS TABLE (deleted_users int, expired_requests int, purged_unverified int, purged_otps int, purged_tokens int)
LANGUAGE plpgsql AS $$
BEGIN
  IF NOT pg_try_advisory_xact_lock(724001) THEN RETURN; END IF;

  deleted_users    := fn_purge_inactive_users(30);
  expired_requests := fn_expire_requests();

  DELETE FROM users WHERE NOT is_email_verified AND created_at < now() - interval '3 days';
  GET DIAGNOSTICS purged_unverified = ROW_COUNT;

  DELETE FROM email_otps WHERE expires_at < now() - interval '1 day' OR consumed_at < now() - interval '1 day';
  GET DIAGNOSTICS purged_otps = ROW_COUNT;

  DELETE FROM refresh_tokens WHERE expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days';
  GET DIAGNOSTICS purged_tokens = ROW_COUNT;

  RETURN NEXT;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS fn_nightly_maintenance() CASCADE;
DROP FUNCTION IF EXISTS fn_purge_inactive_users(integer) CASCADE;
DROP FUNCTION IF EXISTS fn_expire_requests() CASCADE;
DROP FUNCTION IF EXISTS fn_cancel_request(uuid, uuid) CASCADE;
DROP FUNCTION IF EXISTS fn_complete_request(uuid, uuid) CASCADE;
DROP FUNCTION IF EXISTS fn_accept_request(uuid, uuid) CASCADE;
DROP FUNCTION IF EXISTS fn_create_request(uuid, integer, uuid, text, uuid) CASCADE;

DROP TABLE IF EXISTS ratings CASCADE;
DROP TABLE IF EXISTS credit_transactions CASCADE;
DROP TABLE IF EXISTS wallets CASCADE;
DROP TABLE IF EXISTS skill_requests CASCADE;
DROP TABLE IF EXISTS post_likes CASCADE;
DROP TABLE IF EXISTS post_images CASCADE;
DROP TABLE IF EXISTS posts CASCADE;
DROP TABLE IF EXISTS user_wanted_skills CASCADE;
DROP TABLE IF EXISTS user_offered_skills CASCADE;
DROP TABLE IF EXISTS skills CASCADE;
DROP TABLE IF EXISTS skill_categories CASCADE;
DROP TABLE IF EXISTS refresh_tokens CASCADE;
DROP TABLE IF EXISTS email_otps CASCADE;
DROP TABLE IF EXISTS profiles CASCADE;
DROP TABLE IF EXISTS users CASCADE;

DROP FUNCTION IF EXISTS trg_apply_rating() CASCADE;
DROP FUNCTION IF EXISTS trg_new_user_wallet() CASCADE;
DROP FUNCTION IF EXISTS trg_like_counter() CASCADE;
DROP FUNCTION IF EXISTS set_updated_at() CASCADE;

DROP TYPE IF EXISTS credit_txn_type;
DROP TYPE IF EXISTS request_status;
DROP TYPE IF EXISTS post_status;
DROP TYPE IF EXISTS post_type;
DROP TYPE IF EXISTS skill_level;
DROP TYPE IF EXISTS otp_purpose;
DROP TYPE IF EXISTS account_status;
DROP TYPE IF EXISTS user_role;