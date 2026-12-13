-- Máy quen (câu chuyện 6, tiêu chí 6.9–6.11; data-model.md trusted_devices, login_events.result).

-- +goose Up
CREATE TABLE trusted_devices (
    device_hash BYTEA NOT NULL,
    user_id     BIGINT NOT NULL REFERENCES users (id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (device_hash, user_id)
);
CREATE INDEX trusted_devices_user_idx ON trusted_devices (user_id);

ALTER TABLE login_events DROP CONSTRAINT login_events_result_check;
ALTER TABLE login_events ADD CONSTRAINT login_events_result_check
    CHECK (result IN ('ok', 'bad_password', 'locked_user', 'locked_ip', 'locked_account'));

-- +goose Down
ALTER TABLE login_events DROP CONSTRAINT login_events_result_check;
ALTER TABLE login_events ADD CONSTRAINT login_events_result_check
    CHECK (result IN ('ok', 'bad_password', 'locked_user', 'locked_ip'));
DROP TABLE trusted_devices;
