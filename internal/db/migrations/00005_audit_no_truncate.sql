-- Chặn cả TRUNCATE nhật ký (00004 chỉ chặn UPDATE, DELETE từng dòng).

-- +goose Up
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log
    FOR EACH STATEMENT EXECUTE FUNCTION audit_log_append_only();

-- +goose Down
DROP TRIGGER audit_log_no_truncate ON audit_log;
