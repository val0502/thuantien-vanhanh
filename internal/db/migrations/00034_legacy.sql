-- Chuyển dữ liệu KiotViet (specs/011-chuyen-du-lieu/data-model.md): hóa đơn cũ nằm trong sale_orders với
-- source = 'kiotviet' (không người bán, bảng giá; mã HD/HDO; trả dư được); tiền đã trả của hóa đơn cũ không vào
-- sổ quỹ (FR-1107); lần nhập, danh sách lệch, phiếu chi cũ, trả hàng cũ; nợ đầu kỳ nhà cung cấp (T7).

-- +goose Up
ALTER TABLE sale_orders
    ADD COLUMN source           TEXT NOT NULL DEFAULT 'app' CHECK (source IN ('app', 'kiotviet')),
    ADD COLUMN seller_name      TEXT CHECK (char_length(seller_name) <= 120),
    ADD COLUMN price_list_name  TEXT CHECK (char_length(price_list_name) <= 120),
    ADD COLUMN edited_from_id   BIGINT REFERENCES sale_orders (id);
ALTER TABLE sale_orders ALTER COLUMN seller_id DROP NOT NULL, ALTER COLUMN price_list_id DROP NOT NULL;
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_code_check;
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_code_check CHECK (
    (source = 'app' AND code ~ '^BH[0-9]{6,}(-[0-9]+)?$') OR (source = 'kiotviet' AND code ~ '^(HD[0-9]{6,}|HDO[0-9]{6,}(_[0-9]+)?)(\.[0-9]{2})?$'));
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_paid_check;
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_paid_check CHECK (source = 'kiotviet' OR paid_cash + paid_transfer <= amount_due);
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_source_check2 CHECK (source = 'kiotviet' OR (seller_id IS NOT NULL
    AND price_list_id IS NOT NULL AND seller_name IS NULL AND price_list_name IS NULL AND edited_from_id IS NULL));
CREATE INDEX sale_orders_edited_from_idx ON sale_orders (edited_from_id) WHERE edited_from_id IS NOT NULL;

-- Báo cáo: dòng của hóa đơn cũ không có người bán.
ALTER TABLE report_sales ALTER COLUMN seller_id DROP NOT NULL;
ALTER TABLE report_charges ALTER COLUMN seller_id DROP NOT NULL;

CREATE TABLE legacy_imports (
    id             BIGSERIAL PRIMARY KEY,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     BIGINT NOT NULL REFERENCES users (id),
    file_name      TEXT NOT NULL CHECK (char_length(file_name) <= 200),
    orders_added   INT NOT NULL DEFAULT 0,
    orders_same    INT NOT NULL DEFAULT 0,
    orders_diff    INT NOT NULL DEFAULT 0,
    expenses_added INT NOT NULL DEFAULT 0,
    returns_added  INT NOT NULL DEFAULT 0,
    costs_set      INT NOT NULL DEFAULT 0
);
ALTER TABLE sale_orders ADD COLUMN legacy_import_id BIGINT REFERENCES legacy_imports (id);
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_source_check3 CHECK (source = 'kiotviet' OR legacy_import_id IS NULL);

CREATE TABLE legacy_diffs (
    id        BIGSERIAL PRIMARY KEY,
    import_id BIGINT NOT NULL REFERENCES legacy_imports (id),
    order_id  BIGINT NOT NULL REFERENCES sale_orders (id),
    what      TEXT NOT NULL CHECK (what IN ('status', 'paid', 'lines')),
    old_value TEXT NOT NULL,
    new_value TEXT NOT NULL
);
CREATE INDEX legacy_diffs_order_idx ON legacy_diffs (order_id);

CREATE TABLE legacy_expenses (
    id        BIGSERIAL PRIMARY KEY,
    code      TEXT NOT NULL UNIQUE CHECK (btrim(code) <> ''),
    at        TIMESTAMPTZ NOT NULL,
    category  TEXT NOT NULL CHECK (btrim(category) <> '' AND char_length(category) <= 120),
    amount    BIGINT NOT NULL CHECK (amount > 0),
    note      TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    import_id BIGINT NOT NULL REFERENCES legacy_imports (id)
);
CREATE INDEX legacy_expenses_at_idx ON legacy_expenses (at);

CREATE TABLE legacy_returns (
    id           BIGSERIAL PRIMARY KEY,
    code         TEXT NOT NULL CHECK (btrim(code) <> ''), -- một phiếu nhiều dòng
    at           TIMESTAMPTZ NOT NULL,
    customer_id  BIGINT REFERENCES customers (id),
    product_code TEXT NOT NULL CHECK (btrim(product_code) <> ''),
    unit_name    TEXT NOT NULL DEFAULT '',
    qty          NUMERIC NOT NULL CHECK (qty > 0),
    amount       BIGINT NOT NULL CHECK (amount >= 0),
    import_id    BIGINT NOT NULL REFERENCES legacy_imports (id)
);

CREATE INDEX legacy_returns_code_idx ON legacy_returns (code);

-- Nợ đầu kỳ nhà cung cấp (T7): phiếu nhập không dòng hàng; mỗi NCC một khoản chưa hủy.
ALTER TABLE purchases ADD COLUMN opening BOOLEAN NOT NULL DEFAULT false;
CREATE UNIQUE INDEX purchases_opening_one ON purchases (supplier_id) WHERE opening AND status = 'done';

-- Giờ đếm của dòng kiểm kê (câu chuyện 3: hóa đơn cũ sau giờ kiểm đầu tiên của món thì trừ tồn). Duyệt cộng
-- (đếm − tồn máy lúc đếm), nên giờ kiểm là lúc ghi số đếm, không phải lúc duyệt; đếm khớp cũng là đã kiểm.
ALTER TABLE stock_count_lines ADD COLUMN counted_at TIMESTAMPTZ;
UPDATE stock_count_lines l SET counted_at = coalesce(c.sent_at, c.created_at) FROM stock_counts c
    WHERE c.id = l.count_id AND l.qty IS NOT NULL;

-- Sổ quỹ: tiền trả lúc bán của hóa đơn cũ không vào quỹ (quỹ tính từ số dư đầu anh tự nhập).
CREATE OR REPLACE VIEW cash_entries AS
SELECT o.created_at AS at, NULL::bigint AS account_id, true AS is_cash, o.paid_cash AS amount, 'sale'::text AS kind,
       'sale_order'::text AS doc_type, o.id AS doc_id, o.code, NULL::bigint AS category_id,
       coalesce(o.customer_code, '')::text AS detail, o.seller_id AS actor_id, false AS voided
  FROM sale_orders o WHERE o.paid_cash > 0 AND o.source = 'app'
UNION ALL
SELECT o.created_at, o.bank_account_id, false, o.paid_transfer, 'sale', 'sale_order', o.id, o.code, NULL,
       coalesce(o.customer_code, ''), o.seller_id, false
  FROM sale_orders o WHERE o.paid_transfer > 0 AND o.source = 'app'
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

-- +goose Down
CREATE OR REPLACE VIEW cash_entries AS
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
ALTER TABLE stock_count_lines DROP COLUMN counted_at;
DROP INDEX purchases_opening_one;
ALTER TABLE purchases DROP COLUMN opening;
DROP TABLE legacy_returns;
DROP TABLE legacy_expenses;
DROP TABLE legacy_diffs;
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_source_check3;
ALTER TABLE sale_orders DROP COLUMN legacy_import_id;
DROP TABLE legacy_imports;
ALTER TABLE report_charges ALTER COLUMN seller_id SET NOT NULL;
ALTER TABLE report_sales ALTER COLUMN seller_id SET NOT NULL;
DROP INDEX sale_orders_edited_from_idx;
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_source_check2;
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_paid_check;
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_paid_check CHECK (paid_cash + paid_transfer <= amount_due);
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_code_check;
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_code_check CHECK (code ~ '^BH[0-9]{6,}(-[0-9]+)?$');
ALTER TABLE sale_orders ALTER COLUMN seller_id SET NOT NULL, ALTER COLUMN price_list_id SET NOT NULL;
ALTER TABLE sale_orders DROP COLUMN edited_from_id, DROP COLUMN price_list_name, DROP COLUMN seller_name, DROP COLUMN source;
