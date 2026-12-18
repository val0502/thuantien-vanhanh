-- Thiết lập và bộ đếm mã chứng từ (specs/002-ban-hang-tai-quay/data-model.md settings, doc_counters;
-- research R6, R8). Giá trị mặc định của thiết lập nằm trong code (internal/settings).

-- +goose Up
CREATE TABLE settings (
    key        TEXT PRIMARY KEY CHECK (key <> ''),
    value      JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL REFERENCES users (id)
);

CREATE TABLE doc_counters (
    prefix TEXT PRIMARY KEY CHECK (prefix ~ '^[A-Z]{2}$'),
    last   BIGINT NOT NULL DEFAULT 0 CHECK (last >= 0)
);
INSERT INTO doc_counters (prefix) VALUES ('BH'), ('TN'), ('TR');

-- +goose Down
DROP TABLE doc_counters;
DROP TABLE settings;
