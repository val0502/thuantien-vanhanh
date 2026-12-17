-- Cách bày bảng danh sách theo tài khoản (spec "Bảng danh sách hàng" đợt B, T091; data-model
-- user_list_prefs): cột hiện theo thứ tự kèm độ rộng, số dòng một trang. NULL = mặc định.

-- +goose Up
CREATE TABLE user_list_prefs (
    user_id    BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    list_key   TEXT NOT NULL,
    columns    JSONB CHECK (columns IS NULL OR jsonb_typeof(columns) = 'array'),
    page_size  INT CHECK (page_size IN (0, 20, 50, 100)),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, list_key)
);

-- +goose Down
DROP TABLE user_list_prefs;
