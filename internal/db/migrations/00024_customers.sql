-- Khách hàng, thầu (specs/003-khach-hang/data-model.md): khách và thầu chung một bảng (research R1); đơn
-- giữ bản chép khách lúc bán (R4); nháp giữ khách, thầu, mã BH đã giữ, số lần sửa (R5).

-- +goose Up
CREATE TABLE customers (
    id            BIGSERIAL PRIMARY KEY,
    code          TEXT NOT NULL UNIQUE CHECK (code ~ '^\S+$'),
    name          TEXT NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 120),
    name_fold     TEXT GENERATED ALWAYS AS (' ' || vn_fold(name)) STORED, -- tìm theo đầu từ (research R3)
    phone         TEXT NOT NULL DEFAULT '' CHECK (char_length(phone) <= 30),
    phone_digits  TEXT GENERATED ALWAYS AS (regexp_replace(phone, '\D', '', 'g')) STORED,
    address       TEXT NOT NULL DEFAULT '' CHECK (char_length(address) <= 300),
    is_contractor BOOLEAN NOT NULL DEFAULT false,
    created_at    TIMESTAMPTZ NOT NULL,
    created_by    BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX customers_contractor_idx ON customers (id) WHERE is_contractor;

INSERT INTO doc_counters (prefix) VALUES ('KH');

ALTER TABLE sale_orders
    ADD CONSTRAINT sale_orders_customer_fk FOREIGN KEY (customer_id) REFERENCES customers (id),
    ADD COLUMN contractor_id    BIGINT REFERENCES customers (id),
    ADD COLUMN customer_code    TEXT,
    ADD COLUMN customer_name    TEXT,
    ADD COLUMN customer_phone   TEXT,
    ADD COLUMN customer_address TEXT,
    ADD CONSTRAINT sale_orders_customer_snapshot CHECK (
        (customer_id IS NULL) = (customer_code IS NULL)
        AND (customer_code IS NULL) = (customer_name IS NULL)
        AND (customer_code IS NULL) = (customer_phone IS NULL)
        AND (customer_code IS NULL) = (customer_address IS NULL)),
    ADD CONSTRAINT sale_orders_contractor_not_customer CHECK (contractor_id <> customer_id);
CREATE INDEX sale_orders_customer_idx ON sale_orders (customer_id, created_at);
CREATE INDEX sale_orders_contractor_idx ON sale_orders (contractor_id);

-- Nháp đã xóa không giữ khách lại: xóa khách tạo nhầm thì nháp đã xóa mất khách (đặc tả 8.2 tính "có nháp"
-- là nháp đang mở hoặc đã thanh toán; nháp đã thanh toán có hóa đơn nên vẫn chặn).
ALTER TABLE sale_drafts
    ADD COLUMN customer_id     BIGINT REFERENCES customers (id) ON DELETE SET NULL,
    ADD COLUMN contractor_id   BIGINT REFERENCES customers (id) ON DELETE SET NULL,
    ADD COLUMN contractor_from TEXT,
    ADD COLUMN reserved_code   TEXT UNIQUE CHECK (reserved_code ~ '^BH[0-9]{6,}$'),
    ADD COLUMN revision        INT NOT NULL DEFAULT 0,
    ADD CONSTRAINT sale_drafts_contractor_not_customer CHECK (contractor_id <> customer_id);
CREATE INDEX sale_drafts_customer_idx ON sale_drafts (customer_id);
CREATE INDEX sale_drafts_contractor_idx ON sale_drafts (contractor_id);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sale_drafts_open_only() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'nháp không xóa cứng được, chỉ đánh dấu đã xóa'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.status <> 'open' THEN
        -- Ngoại lệ duy nhất: nháp đã xóa bỏ khách, thầu khi khách bị xóa (ON DELETE SET NULL).
        IF OLD.status = 'deleted' AND (NEW.customer_id IS NULL OR NEW.contractor_id IS NULL)
           AND (to_jsonb(NEW) - 'customer_id' - 'contractor_id') = (to_jsonb(OLD) - 'customer_id' - 'contractor_id') THEN
            RETURN NEW;
        END IF;
        RAISE EXCEPTION 'nháp đã thanh toán hoặc đã xóa, không sửa được'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Khách còn trên nháp đang mở thì không xóa được (ON DELETE SET NULL chỉ để dọn nháp đã xóa).
-- +goose StatementBegin
CREATE FUNCTION customers_not_on_open_draft() RETURNS trigger AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM sale_drafts WHERE status = 'open'
               AND (customer_id = OLD.id OR contractor_id = OLD.id)) THEN
        RAISE EXCEPTION 'khách đang có trên nháp, không xóa được' USING ERRCODE = 'foreign_key_violation';
    END IF;
    RETURN OLD;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER customers_not_on_open_draft BEFORE DELETE ON customers
    FOR EACH ROW EXECUTE FUNCTION customers_not_on_open_draft();

ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer'));

-- +goose Down
-- Chỉ chạy được khi chưa có khách nào (máy phát triển).
ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft'));
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sale_drafts_open_only() RETURNS trigger AS $$
BEGIN
    IF OLD.status <> 'open' THEN
        RAISE EXCEPTION 'nháp đã thanh toán hoặc đã xóa, không sửa được'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'nháp không xóa cứng được, chỉ đánh dấu đã xóa'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
ALTER TABLE sale_drafts DROP COLUMN revision, DROP COLUMN reserved_code, DROP COLUMN contractor_from,
    DROP COLUMN contractor_id, DROP COLUMN customer_id;
ALTER TABLE sale_orders DROP COLUMN customer_address, DROP COLUMN customer_phone, DROP COLUMN customer_name,
    DROP COLUMN customer_code, DROP COLUMN contractor_id, DROP CONSTRAINT sale_orders_customer_fk;
DELETE FROM doc_counters WHERE prefix = 'KH';
DROP TABLE customers;
DROP FUNCTION customers_not_on_open_draft();
