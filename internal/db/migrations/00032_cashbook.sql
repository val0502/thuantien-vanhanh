-- Sổ quỹ, tài khoản ngân hàng, phiếu chi, phiếu thu khác, chuyển quỹ, chốt quỹ (specs/009-so-quy, data-model.md).

-- +goose Up
CREATE TABLE bank_accounts (
    id         BIGSERIAL PRIMARY KEY,
    bank_code  TEXT NOT NULL CHECK (btrim(bank_code) <> '' AND char_length(bank_code) <= 20),
    account_no TEXT NOT NULL CHECK (account_no ~ '^[0-9]{6,19}$'),
    holder     TEXT NOT NULL CHECK (btrim(holder) <> '' AND char_length(holder) <= 80),
    label      TEXT NOT NULL DEFAULT '' CHECK (char_length(label) <= 60),
    is_default BOOLEAN NOT NULL DEFAULT false,
    active     BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by BIGINT NOT NULL REFERENCES users (id),
    CHECK (active OR NOT is_default)
);
CREATE UNIQUE INDEX bank_accounts_no_key ON bank_accounts (bank_code, account_no) WHERE active;
CREATE UNIQUE INDEX bank_accounts_one_default ON bank_accounts ((true)) WHERE is_default;

ALTER TABLE sale_orders ADD COLUMN bank_account_id BIGINT REFERENCES bank_accounts (id),
    ADD COLUMN cancel_refund_account_id BIGINT REFERENCES bank_accounts (id);
ALTER TABLE receipts ADD COLUMN bank_account_id BIGINT REFERENCES bank_accounts (id);
ALTER TABLE booking_payments ADD COLUMN bank_account_id BIGINT REFERENCES bank_accounts (id);
ALTER TABLE sale_returns ADD COLUMN bank_account_id BIGINT REFERENCES bank_accounts (id);

CREATE TABLE cash_categories (
    id     BIGSERIAL PRIMARY KEY,
    kind   TEXT NOT NULL CHECK (kind IN ('in', 'out')),
    name   TEXT NOT NULL CHECK (btrim(name) <> '' AND name = btrim(name) AND char_length(name) <= 60),
    needs  TEXT NOT NULL DEFAULT 'none' CHECK (needs IN ('none', 'vehicle', 'employee', 'contractor')),
    active BOOLEAN NOT NULL DEFAULT true,
    pos    INT NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX cash_categories_name_key ON cash_categories (kind, lower(name));
INSERT INTO cash_categories (kind, name, needs, pos) VALUES
    ('out', 'Xăng', 'vehicle', 1), ('out', 'Sửa xe', 'vehicle', 2), ('out', 'Lương', 'employee', 3),
    ('out', 'Tạm ứng lương', 'employee', 4), ('out', 'Hoa hồng', 'contractor', 5), ('out', 'Tiền xe ngoài', 'none', 6),
    ('out', 'Điện nước', 'none', 7), ('out', 'Ăn uống', 'none', 8), ('out', 'Khác', 'none', 99),
    ('in', 'Bán phế liệu', 'none', 1), ('in', 'Khác', 'none', 99);

-- Phiếu chi chung (T7: chung bộ đếm PC với phiếu chi trả nhà cung cấp).
ALTER TABLE payouts DROP CONSTRAINT payouts_kind_check;
ALTER TABLE payouts ADD CONSTRAINT payouts_kind_check CHECK (kind IN ('supplier', 'freight', 'expense')),
    ADD COLUMN bank_account_id BIGINT REFERENCES bank_accounts (id),
    ADD COLUMN category_id     BIGINT REFERENCES cash_categories (id),
    ADD COLUMN vehicle_id      BIGINT REFERENCES vehicles (id),
    ADD COLUMN employee_id     BIGINT REFERENCES employees (id),
    ADD COLUMN contractor_id   BIGINT REFERENCES customers (id),
    ADD CONSTRAINT payouts_expense_check CHECK ((kind = 'expense') = (category_id IS NOT NULL)
        AND (kind = 'expense' OR (vehicle_id IS NULL AND employee_id IS NULL AND contractor_id IS NULL))
        AND (kind <> 'expense' OR (supplier_id IS NULL AND purchase_id IS NULL)));
CREATE INDEX payouts_created_idx ON payouts (created_at);

CREATE TABLE other_receipts (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE CHECK (code ~ '^PT[0-9]{6,}$'),
    category_id     BIGINT NOT NULL REFERENCES cash_categories (id),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    method          TEXT NOT NULL CHECK (method IN ('cash', 'transfer')),
    bank_account_id BIGINT REFERENCES bank_accounts (id),
    payer           TEXT NOT NULL DEFAULT '' CHECK (char_length(payer) <= 120),
    note            TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by      BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX other_receipts_created_idx ON other_receipts (created_at);

-- Quỹ NULL = tiền mặt.
CREATE TABLE fund_transfers (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE CHECK (code ~ '^CQ[0-9]{6,}$'),
    from_account_id BIGINT REFERENCES bank_accounts (id),
    -- Chuyển đi từ quỹ "chuyển khoản chưa rõ tài khoản" (câu chuyện 4.4): from_account_id trống nhưng không phải két.
    from_unknown    BOOLEAN NOT NULL DEFAULT false CHECK (NOT from_unknown OR from_account_id IS NULL),
    to_account_id   BIGINT REFERENCES bank_accounts (id),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    note            TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by      BIGINT NOT NULL REFERENCES users (id),
    CHECK (from_unknown OR from_account_id IS DISTINCT FROM to_account_id)
);
CREATE INDEX fund_transfers_created_idx ON fund_transfers (created_at);

-- Hủy phiếu (T2): chứng từ không sửa, lần hủy ghi riêng.
CREATE TABLE cash_voids (
    doc_type  TEXT NOT NULL CHECK (doc_type IN ('payout', 'other_receipt', 'fund_transfer')),
    doc_id    BIGINT NOT NULL,
    reason    TEXT NOT NULL CHECK (btrim(reason) <> '' AND char_length(reason) <= 300),
    voided_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    voided_by BIGINT NOT NULL REFERENCES users (id),
    PRIMARY KEY (doc_type, doc_id)
);

CREATE TABLE fund_openings (
    account_id BIGINT REFERENCES bank_accounts (id),
    amount     BIGINT NOT NULL CHECK (amount >= 0),
    as_of      TIMESTAMPTZ NOT NULL,
    set_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    set_by     BIGINT NOT NULL REFERENCES users (id)
);
CREATE UNIQUE INDEX fund_openings_fund_key ON fund_openings ((coalesce(account_id, 0)));

CREATE TABLE cash_closings (
    day         DATE PRIMARY KEY,
    book_amount BIGINT NOT NULL,
    counted     BIGINT NOT NULL CHECK (counted >= 0),
    diff        BIGINT GENERATED ALWAYS AS (counted - book_amount) STORED,
    reason      TEXT NOT NULL DEFAULT '' CHECK (char_length(reason) <= 300),
    closed_at   TIMESTAMPTZ NOT NULL,
    closed_by   BIGINT NOT NULL REFERENCES users (id),
    CHECK (counted = book_amount OR btrim(reason) <> '')
);

-- +goose StatementBegin
CREATE FUNCTION cash_doc_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'chứng từ quỹ đã lưu không sửa, không xóa được (%)', TG_TABLE_NAME
        USING ERRCODE = 'insufficient_privilege';
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER other_receipts_immutable BEFORE UPDATE OR DELETE ON other_receipts
    FOR EACH ROW EXECUTE FUNCTION cash_doc_immutable();
CREATE TRIGGER fund_transfers_immutable BEFORE UPDATE OR DELETE ON fund_transfers
    FOR EACH ROW EXECUTE FUNCTION cash_doc_immutable();
CREATE TRIGGER cash_voids_immutable BEFORE UPDATE OR DELETE ON cash_voids
    FOR EACH ROW EXECUTE FUNCTION cash_doc_immutable();

-- Chốt chặn (plan mục 2): có chuyển khoản mà không ghi tài khoản thì lấy tài khoản mặc định (chưa có thì để trống,
-- T5); ghi tài khoản đã thôi dùng thì báo lỗi; không chuyển khoản thì bỏ tài khoản.
-- +goose StatementBegin
CREATE FUNCTION fill_bank_account() RETURNS trigger AS $$
DECLARE
    j    jsonb := to_jsonb(NEW);
    xfer boolean;
BEGIN
    xfer := CASE TG_TABLE_NAME
        WHEN 'sale_orders' THEN (j ->> 'paid_transfer')::bigint > 0
        WHEN 'sale_returns' THEN (j ->> 'paid_transfer')::bigint > 0 OR (j ->> 'refund_transfer')::bigint > 0
        ELSE j ->> 'method' = 'transfer' END;
    IF NOT xfer THEN
        NEW.bank_account_id := NULL;
    ELSIF NEW.bank_account_id IS NULL THEN
        NEW.bank_account_id := (SELECT id FROM bank_accounts WHERE is_default);
    ELSIF NOT EXISTS (SELECT 1 FROM bank_accounts WHERE id = NEW.bank_account_id AND active) THEN
        RAISE EXCEPTION 'tài khoản ngân hàng % đã thôi dùng', NEW.bank_account_id USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER sale_orders_bank_account BEFORE INSERT ON sale_orders FOR EACH ROW EXECUTE FUNCTION fill_bank_account();
CREATE TRIGGER receipts_bank_account BEFORE INSERT ON receipts FOR EACH ROW EXECUTE FUNCTION fill_bank_account();
CREATE TRIGGER booking_payments_bank_account BEFORE INSERT ON booking_payments FOR EACH ROW EXECUTE FUNCTION fill_bank_account();
CREATE TRIGGER sale_returns_bank_account BEFORE INSERT ON sale_returns FOR EACH ROW EXECUTE FUNCTION fill_bank_account();
CREATE TRIGGER payouts_bank_account BEFORE INSERT ON payouts FOR EACH ROW EXECUTE FUNCTION fill_bank_account();
CREATE TRIGGER other_receipts_bank_account BEFORE INSERT ON other_receipts FOR EACH ROW EXECUTE FUNCTION fill_bank_account();

-- Hủy đơn: thêm cột tài khoản hoàn (cùng luật như trên).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sale_orders_cancel_only() RETURNS trigger AS $$
BEGIN
    IF OLD.status = 'completed' AND NEW.status = 'cancelled'
       AND (to_jsonb(NEW) - ARRAY['status', 'cancelled_at', 'cancelled_by', 'cancel_reason', 'cancel_refund', 'cancel_refund_method', 'cancel_refund_account_id'])
         = (to_jsonb(OLD) - ARRAY['status', 'cancelled_at', 'cancelled_by', 'cancel_reason', 'cancel_refund', 'cancel_refund_method', 'cancel_refund_account_id']) THEN
        IF NEW.cancel_refund_method IS DISTINCT FROM 'transfer' OR coalesce(NEW.cancel_refund, 0) = 0 THEN
            NEW.cancel_refund_account_id := NULL;
        ELSIF NEW.cancel_refund_account_id IS NULL THEN
            NEW.cancel_refund_account_id := (SELECT id FROM bank_accounts WHERE is_default);
        ELSIF NOT EXISTS (SELECT 1 FROM bank_accounts WHERE id = NEW.cancel_refund_account_id AND active) THEN
            RAISE EXCEPTION 'tài khoản ngân hàng % đã thôi dùng', NEW.cancel_refund_account_id USING ERRCODE = 'check_violation';
        END IF;
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'đơn bán đã lưu không sửa được, chỉ hủy được một lần'
        USING ERRCODE = 'insufficient_privilege';
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Sổ quỹ (plan mục 4): mỗi đồng vào ra một dòng. account_id NULL: tiền mặt khi is_cash, không thì chưa rõ tài khoản.
CREATE VIEW cash_entries AS
SELECT o.created_at AS at, NULL::bigint AS account_id, true AS is_cash, o.paid_cash AS amount, 'sale'::text AS kind,
       'sale_order'::text AS doc_type, o.id AS doc_id, o.code, NULL::bigint AS category_id,
       coalesce(o.customer_code, '')::text AS detail, o.seller_id AS actor_id, false AS voided
  FROM sale_orders o WHERE o.paid_cash > 0
UNION ALL
SELECT o.created_at, o.bank_account_id, false, o.paid_transfer, 'sale', 'sale_order', o.id, o.code, NULL,
       coalesce(o.customer_code, ''), o.seller_id, false
  FROM sale_orders o WHERE o.paid_transfer > 0
UNION ALL
SELECT o.cancelled_at, o.cancel_refund_account_id, o.cancel_refund_method = 'cash', -o.cancel_refund, 'cancel', 'sale_order',
       o.id, o.code, NULL, coalesce(o.cancel_reason, ''), o.cancelled_by, false
  FROM sale_orders o WHERE o.status = 'cancelled' AND o.cancel_refund > 0
UNION ALL
SELECT r.created_at, r.bank_account_id, r.method = 'cash', r.amount, 'receipt', 'receipt', r.id, r.code, NULL,
       o.code || coalesce(' · ' || o.customer_code, ''), r.created_by, false
  FROM receipts r JOIN sale_orders o ON o.id = r.order_id
UNION ALL
SELECT p.created_at, p.bank_account_id, p.method = 'cash', CASE p.kind WHEN 'in' THEN p.amount ELSE -p.amount END,
       CASE p.kind WHEN 'in' THEN 'booking' ELSE 'booking_refund' END, 'booking_payment', p.id, p.code, NULL,
       b.code || coalesce(' · ' || b.customer_code, ''), p.created_by, false
  FROM booking_payments p JOIN bookings b ON b.id = p.booking_id
UNION ALL
SELECT r.created_at, NULL, true, r.paid_cash, 'return', 'sale_return', r.id, r.code, NULL, o.code, r.created_by, false
  FROM sale_returns r JOIN sale_orders o ON o.id = r.order_id WHERE r.paid_cash > 0
UNION ALL
SELECT r.created_at, r.bank_account_id, false, r.paid_transfer, 'return', 'sale_return', r.id, r.code, NULL, o.code, r.created_by, false
  FROM sale_returns r JOIN sale_orders o ON o.id = r.order_id WHERE r.paid_transfer > 0
UNION ALL
SELECT r.created_at, NULL, true, -r.refund_cash, 'return_refund', 'sale_return', r.id, r.code, NULL, o.code, r.created_by, false
  FROM sale_returns r JOIN sale_orders o ON o.id = r.order_id WHERE r.refund_cash > 0
UNION ALL
SELECT r.created_at, r.bank_account_id, false, -r.refund_transfer, 'return_refund', 'sale_return', r.id, r.code, NULL, o.code, r.created_by, false
  FROM sale_returns r JOIN sale_orders o ON o.id = r.order_id WHERE r.refund_transfer > 0
UNION ALL
SELECT p.created_at, p.bank_account_id, p.method = 'cash', -p.amount, p.kind, 'payout', p.id, p.code, p.category_id,
       btrim(concat_ws(' · ', nullif(p.payee, ''), nullif(p.note, ''))), p.created_by,
       EXISTS (SELECT 1 FROM cash_voids v WHERE v.doc_type = 'payout' AND v.doc_id = p.id)
  FROM payouts p
UNION ALL
SELECT x.created_at, x.bank_account_id, x.method = 'cash', x.amount, 'other_in', 'other_receipt', x.id, x.code, x.category_id,
       btrim(concat_ws(' · ', nullif(x.payer, ''), nullif(x.note, ''))), x.created_by,
       EXISTS (SELECT 1 FROM cash_voids v WHERE v.doc_type = 'other_receipt' AND v.doc_id = x.id)
  FROM other_receipts x
UNION ALL
SELECT t.created_at, t.from_account_id, t.from_account_id IS NULL AND NOT t.from_unknown, -t.amount, 'transfer_out', 'fund_transfer', t.id, t.code, NULL,
       t.note, t.created_by, EXISTS (SELECT 1 FROM cash_voids v WHERE v.doc_type = 'fund_transfer' AND v.doc_id = t.id)
  FROM fund_transfers t
UNION ALL
SELECT t.created_at, t.to_account_id, t.to_account_id IS NULL, t.amount, 'transfer_in', 'fund_transfer', t.id, t.code, NULL,
       t.note, t.created_by, EXISTS (SELECT 1 FROM cash_voids v WHERE v.doc_type = 'fund_transfer' AND v.doc_id = t.id)
  FROM fund_transfers t;

CREATE INDEX receipts_created_idx ON receipts (created_at);
CREATE INDEX booking_payments_created_idx ON booking_payments (created_at);
CREATE INDEX sale_returns_created_idx ON sale_returns (created_at);

INSERT INTO doc_counters (prefix) VALUES ('PT'), ('CQ');

-- Ngân hàng của nhà cung cấp (câu chuyện 7.1): mã trong danh sách VietQR, số, chủ tài khoản; trống là chưa có.
ALTER TABLE suppliers
    ADD COLUMN bank_code    TEXT NOT NULL DEFAULT '' CHECK (char_length(bank_code) <= 20),
    ADD COLUMN bank_account TEXT NOT NULL DEFAULT '' CHECK (bank_account = '' OR bank_account ~ '^[0-9]{6,19}$'),
    ADD COLUMN bank_holder  TEXT NOT NULL DEFAULT '' CHECK (char_length(bank_holder) <= 80),
    ADD CHECK (bank_account = '' OR bank_code <> '');

INSERT INTO role_perms (role_id, perm)
SELECT r.id, p.perm FROM roles r JOIN (VALUES
    ('Thu ngân', 'cash_slip'), ('Quản lý', 'cash_slip'), ('Quản lý', 'manage_cash'), ('Quản lý', 'view_debts')
) AS p (role, perm) ON p.role = r.name
ON CONFLICT DO NOTHING;

ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer',
    'delivery', 'trip', 'vehicle', 'courier', 'booking', 'part', 'run', 'booking_payment',
    'supplier', 'purchase', 'payout', 'stock_count', 'user', 'role', 'employee', 'job',
    'bank_account', 'cash_category', 'other_receipt', 'fund_transfer', 'fund_opening', 'cash_closing'));

-- +goose Down
-- Chỉ chạy được khi nhật ký chưa có dòng nào dùng giá trị mới (máy phát triển).
ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer',
    'delivery', 'trip', 'vehicle', 'courier', 'booking', 'part', 'run', 'booking_payment',
    'supplier', 'purchase', 'payout', 'stock_count', 'user', 'role', 'employee', 'job'));
DELETE FROM role_perms WHERE perm IN ('cash_slip', 'manage_cash', 'view_debts');
DELETE FROM doc_counters WHERE prefix IN ('PT', 'CQ');
ALTER TABLE suppliers DROP COLUMN bank_holder, DROP COLUMN bank_account, DROP COLUMN bank_code;
DROP INDEX sale_returns_created_idx;
DROP INDEX booking_payments_created_idx;
DROP INDEX receipts_created_idx;
DROP VIEW cash_entries;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sale_orders_cancel_only() RETURNS trigger AS $$
BEGIN
    IF OLD.status = 'completed' AND NEW.status = 'cancelled'
       AND (to_jsonb(NEW) - ARRAY['status', 'cancelled_at', 'cancelled_by', 'cancel_reason', 'cancel_refund', 'cancel_refund_method'])
         = (to_jsonb(OLD) - ARRAY['status', 'cancelled_at', 'cancelled_by', 'cancel_reason', 'cancel_refund', 'cancel_refund_method']) THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'đơn bán đã lưu không sửa được, chỉ hủy được một lần'
        USING ERRCODE = 'insufficient_privilege';
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
DROP TRIGGER other_receipts_bank_account ON other_receipts;
DROP TRIGGER payouts_bank_account ON payouts;
DROP TRIGGER sale_returns_bank_account ON sale_returns;
DROP TRIGGER booking_payments_bank_account ON booking_payments;
DROP TRIGGER receipts_bank_account ON receipts;
DROP TRIGGER sale_orders_bank_account ON sale_orders;
DROP FUNCTION fill_bank_account();
DROP TABLE cash_closings;
DROP TABLE fund_openings;
DROP TABLE cash_voids;
DROP TABLE fund_transfers;
DROP TABLE other_receipts;
DROP FUNCTION cash_doc_immutable();
DROP INDEX payouts_created_idx;
ALTER TABLE payouts DROP CONSTRAINT payouts_expense_check, DROP COLUMN contractor_id, DROP COLUMN employee_id,
    DROP COLUMN vehicle_id, DROP COLUMN category_id, DROP COLUMN bank_account_id, DROP CONSTRAINT payouts_kind_check;
ALTER TABLE payouts ADD CONSTRAINT payouts_kind_check CHECK (kind IN ('supplier', 'freight'));
DROP TABLE cash_categories;
ALTER TABLE sale_returns DROP COLUMN bank_account_id;
ALTER TABLE booking_payments DROP COLUMN bank_account_id;
ALTER TABLE receipts DROP COLUMN bank_account_id;
ALTER TABLE sale_orders DROP COLUMN cancel_refund_account_id, DROP COLUMN bank_account_id;
DROP TABLE bank_accounts;
