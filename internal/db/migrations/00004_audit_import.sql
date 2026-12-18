-- Lần nhập file và nhật ký (FR-026, FR-029, QT-02). data-model.md import_batches, audit_log.

-- +goose Up
CREATE TABLE import_batches (
    id              BIGSERIAL PRIMARY KEY,
    created_by      BIGINT NOT NULL REFERENCES users (id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    file_name       TEXT NOT NULL,
    file_content    BYTEA NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed', 'cancelled')),
    skip_error_rows BOOLEAN NOT NULL DEFAULT false,
    added           INT,
    updated         INT,
    unchanged       INT,
    skipped         INT,
    confirmed_at    TIMESTAMPTZ
);

CREATE TABLE audit_log (
    id              BIGSERIAL PRIMARY KEY,
    at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor_id        BIGINT NOT NULL REFERENCES users (id),
    action          TEXT NOT NULL CHECK (action IN (
                        'create', 'update', 'discontinue', 'reactivate', 'delete', 'restore',
                        'change_code', 'import')),
    entity_type     TEXT NOT NULL CHECK (entity_type IN (
                        'product', 'product_unit', 'product_family', 'category', 'brand', 'unit',
                        'attribute', 'import_batch')),
    entity_id       BIGINT NOT NULL,
    field           TEXT,
    old_value       JSONB, -- {"id": 12, "text": "SẮT HỘP"} hoặc {"value": "6", "text": "6"}
    new_value       JSONB,
    import_batch_id BIGINT REFERENCES import_batches (id)
);
CREATE INDEX audit_log_entity_idx ON audit_log (entity_type, entity_id, at);
CREATE INDEX audit_log_batch_idx ON audit_log (import_batch_id) WHERE import_batch_id IS NOT NULL;

-- Nhật ký chỉ thêm, không sửa, không xóa (constitution IV).
-- +goose StatementBegin
CREATE FUNCTION audit_log_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'nhật ký chỉ được thêm, không được sửa hoặc xóa'
        USING ERRCODE = 'insufficient_privilege';
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER audit_log_append_only BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION audit_log_append_only();

-- +goose Down
DROP TABLE audit_log;
DROP FUNCTION audit_log_append_only();
DROP TABLE import_batches;
