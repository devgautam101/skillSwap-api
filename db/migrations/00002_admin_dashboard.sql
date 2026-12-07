-- +goose Up
CREATE TABLE admin_audit_logs (
  id          bigserial PRIMARY KEY,
  admin_id    uuid REFERENCES users(id) ON DELETE SET NULL,
  target_user uuid,
  action      text NOT NULL,
  details     jsonb,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_admin_logs_created ON admin_audit_logs (created_at DESC);
CREATE INDEX idx_admin_logs_target  ON admin_audit_logs (target_user) WHERE target_user IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION fn_admin_delete_user(p_target_user uuid, p_admin_id uuid)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE v_target_email text;
BEGIN
  IF p_target_user = p_admin_id THEN RAISE EXCEPTION 'CANNOT_DELETE_SELF'; END IF;
  IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_admin_id AND role = 'admin' AND status = 'active') THEN
    RAISE EXCEPTION 'UNAUTHORIZED_ADMIN';
  END IF;

  SELECT email::text INTO v_target_email FROM users WHERE id = p_target_user FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'USER_NOT_FOUND'; END IF;

  UPDATE skill_requests
     SET status = 'open', provider_id = NULL, matched_at = NULL
   WHERE status = 'matched' AND provider_id = p_target_user;

  INSERT INTO admin_audit_logs (admin_id, target_user, action, details)
  VALUES (p_admin_id, p_target_user, 'DELETE_USER', jsonb_build_object('email', v_target_email));

  DELETE FROM users WHERE id = p_target_user;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION fn_admin_adjust_credits(
  p_target_user uuid, p_admin_id uuid, p_delta integer, p_note text
) RETURNS integer LANGUAGE plpgsql AS $$
DECLARE v_new_balance integer;
BEGIN
  IF p_delta = 0 THEN RAISE EXCEPTION 'DELTA_CANNOT_BE_ZERO'; END IF;
  IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_admin_id AND role = 'admin' AND status = 'active') THEN
    RAISE EXCEPTION 'UNAUTHORIZED_ADMIN';
  END IF;

  UPDATE wallets
     SET balance = balance + p_delta, updated_at = now()
   WHERE user_id = p_target_user AND (balance + p_delta) >= 0
  RETURNING balance INTO v_new_balance;
  IF NOT FOUND THEN RAISE EXCEPTION 'USER_NOT_FOUND_OR_INSUFFICIENT_BALANCE'; END IF;

  INSERT INTO credit_transactions (user_id, type, delta_balance, delta_held, note)
  VALUES (p_target_user, 'admin_adjust', p_delta, 0, COALESCE(NULLIF(p_note, ''), 'Admin credit adjustment'));

  INSERT INTO admin_audit_logs (admin_id, target_user, action, details)
  VALUES (p_admin_id, p_target_user, 'ADJUST_CREDITS', jsonb_build_object('delta', p_delta, 'new_balance', v_new_balance, 'note', p_note));

  RETURN v_new_balance;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS fn_admin_adjust_credits(uuid, uuid, integer, text) CASCADE;
DROP FUNCTION IF EXISTS fn_admin_delete_user(uuid, uuid) CASCADE;
DROP TABLE IF EXISTS admin_audit_logs CASCADE;