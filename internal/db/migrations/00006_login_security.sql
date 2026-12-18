-- Đăng nhập an toàn (câu chuyện 6; data-model.md login_events, sessions.last_seen_at).

-- +goose Up
ALTER TABLE sessions ADD COLUMN last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE TABLE login_events (
    id       BIGSERIAL PRIMARY KEY,
    at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    username TEXT NOT NULL,
    user_id  BIGINT NULL REFERENCES users (id),
    ip       TEXT NOT NULL,
    result   TEXT NOT NULL CHECK (result IN ('ok', 'bad_password', 'locked_user', 'locked_ip'))
);
CREATE INDEX login_events_username_idx ON login_events (username, at);
CREATE INDEX login_events_ip_idx ON login_events (ip, at);

-- Chỉ thêm, như audit_log.
CREATE TRIGGER login_events_append_only BEFORE UPDATE OR DELETE ON login_events
    FOR EACH ROW EXECUTE FUNCTION audit_log_append_only();
CREATE TRIGGER login_events_no_truncate BEFORE TRUNCATE ON login_events
    FOR EACH STATEMENT EXECUTE FUNCTION audit_log_append_only();

-- +goose Down
DROP TABLE login_events;
ALTER TABLE sessions DROP COLUMN last_seen_at;
