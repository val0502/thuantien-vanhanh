-- Đơn bán, phiếu thu, phiếu trả, đơn nháp (specs/002-ban-hang-tai-quay/data-model.md). Tiền BIGINT
-- đồng, số lượng NUMERIC tối đa 3 chữ số lẻ (research R4). Chứng từ không sửa, không xóa; đơn chỉ
-- được chuyển sang "đã hủy" một lần (FR-016, FR-044, constitution IV).

-- +goose Up
CREATE TABLE sale_orders (
    id                   BIGSERIAL PRIMARY KEY,
    code                 TEXT NOT NULL UNIQUE CHECK (code ~ '^BH[0-9]{6,}$'),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    seller_id            BIGINT NOT NULL REFERENCES users (id),
    customer_id          BIGINT, -- NULL = khách lẻ; khóa ngoại thêm ở đặc tả #5
    price_list_id        BIGINT NOT NULL REFERENCES price_lists (id),
    note                 TEXT NOT NULL DEFAULT '',
    goods_total          BIGINT NOT NULL CHECK (goods_total >= 0),
    discount_pct         NUMERIC CHECK (discount_pct >= 0 AND discount_pct <= 100),
    discount_amount      BIGINT NOT NULL DEFAULT 0 CHECK (discount_amount >= 0 AND discount_amount <= goods_total),
    charges_total        BIGINT NOT NULL DEFAULT 0 CHECK (charges_total >= 0),
    rounding_step        INT NOT NULL CHECK (rounding_step > 0),
    rounding_mode        TEXT NOT NULL CHECK (rounding_mode IN ('down', 'up', 'nearest')),
    rounding_adj         BIGINT NOT NULL,
    amount_due           BIGINT NOT NULL CHECK (amount_due >= 0),
    paid_cash            BIGINT NOT NULL DEFAULT 0 CHECK (paid_cash >= 0),
    paid_transfer        BIGINT NOT NULL DEFAULT 0 CHECK (paid_transfer >= 0),
    paid_return_credit   BIGINT NOT NULL DEFAULT 0 CHECK (paid_return_credit >= 0),
    return_credit_id     BIGINT UNIQUE, -- khóa ngoại tới sale_returns thêm bên dưới
    cash_given           BIGINT NOT NULL DEFAULT 0 CHECK (cash_given >= paid_cash),
    change_given         BIGINT NOT NULL DEFAULT 0 CHECK (change_given = cash_given - paid_cash),
    status               TEXT NOT NULL DEFAULT 'completed' CHECK (status IN ('completed', 'cancelled')),
    cancelled_at         TIMESTAMPTZ,
    cancelled_by         BIGINT REFERENCES users (id),
    cancel_reason        TEXT,
    cancel_refund        BIGINT CHECK (cancel_refund >= 0),
    cancel_refund_method TEXT CHECK (cancel_refund_method IN ('cash', 'transfer')),
    CHECK (amount_due = goods_total - discount_amount + charges_total + rounding_adj),
    CHECK (paid_cash + paid_transfer + paid_return_credit <= amount_due),
    CHECK ((paid_return_credit > 0) = (return_credit_id IS NOT NULL)),
    CHECK ((status = 'cancelled') = (cancelled_at IS NOT NULL AND cancelled_by IS NOT NULL
        AND cancel_reason IS NOT NULL AND btrim(cancel_reason) <> '' AND cancel_refund IS NOT NULL)),
    CHECK (cancel_refund IS NULL OR cancel_refund = 0 OR cancel_refund_method IS NOT NULL)
);
CREATE INDEX sale_orders_created_idx ON sale_orders (created_at);
CREATE INDEX sale_orders_seller_idx ON sale_orders (seller_id);

CREATE TABLE sale_lines (
    id                   BIGSERIAL PRIMARY KEY,
    order_id             BIGINT NOT NULL REFERENCES sale_orders (id),
    position             INT NOT NULL CHECK (position >= 1),
    product_id           BIGINT NOT NULL REFERENCES products (id),
    product_unit_id      BIGINT REFERENCES product_units (id), -- NULL = đơn vị cơ bản
    product_code         TEXT NOT NULL CHECK (product_code <> ''),
    product_name         TEXT NOT NULL CHECK (product_name <> ''),
    unit_name            TEXT NOT NULL CHECK (unit_name <> ''),
    base_qty_per_unit    NUMERIC NOT NULL CHECK (base_qty_per_unit > 0),
    qty                  NUMERIC NOT NULL CHECK (qty > 0 AND qty = round(qty, 3)),
    list_price           BIGINT CHECK (list_price >= 0),
    floor_price          BIGINT CHECK (floor_price >= 0),
    unit_price           BIGINT NOT NULL CHECK (unit_price >= 0),
    discount_pct         NUMERIC CHECK (discount_pct >= 0 AND discount_pct <= 100),
    discount_per_unit    BIGINT NOT NULL DEFAULT 0 CHECK (discount_per_unit >= 0),
    amount               BIGINT NOT NULL CHECK (amount >= 0),
    order_discount_share BIGINT NOT NULL DEFAULT 0 CHECK (order_discount_share >= 0 AND order_discount_share <= amount),
    below_floor          BOOLEAN NOT NULL DEFAULT false,
    note                 TEXT NOT NULL DEFAULT '',
    UNIQUE (order_id, position)
);
CREATE INDEX sale_lines_product_idx ON sale_lines (product_id);

CREATE TABLE sale_charges (
    id       BIGSERIAL PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES sale_orders (id),
    name     TEXT NOT NULL CHECK (btrim(name) <> ''),
    amount   BIGINT NOT NULL CHECK (amount > 0)
);
CREATE INDEX sale_charges_order_idx ON sale_charges (order_id);

CREATE TABLE receipts (
    id         BIGSERIAL PRIMARY KEY,
    code       TEXT NOT NULL UNIQUE CHECK (code ~ '^TN[0-9]{6,}$'),
    order_id   BIGINT NOT NULL REFERENCES sale_orders (id),
    method     TEXT NOT NULL CHECK (method IN ('cash', 'transfer')),
    amount     BIGINT NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX receipts_order_idx ON receipts (order_id);

CREATE TABLE sale_returns (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE CHECK (code ~ '^TR[0-9]{6,}$'),
    order_id        BIGINT NOT NULL REFERENCES sale_orders (id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by      BIGINT NOT NULL REFERENCES users (id),
    goods_amount    BIGINT NOT NULL CHECK (goods_amount >= 0),
    rounding_adj    BIGINT NOT NULL,
    fee_pct         NUMERIC NOT NULL CHECK (fee_pct >= 0 AND fee_pct <= 100),
    fee_amount      BIGINT NOT NULL CHECK (fee_amount >= 0),
    refund_total    BIGINT NOT NULL CHECK (refund_total >= 0),
    applied_to_debt BIGINT NOT NULL DEFAULT 0 CHECK (applied_to_debt >= 0),
    refund_cash     BIGINT NOT NULL DEFAULT 0 CHECK (refund_cash >= 0),
    refund_transfer BIGINT NOT NULL DEFAULT 0 CHECK (refund_transfer >= 0),
    credit_amount   BIGINT NOT NULL DEFAULT 0 CHECK (credit_amount >= 0),
    late            BOOLEAN NOT NULL DEFAULT false,
    reason          TEXT NOT NULL DEFAULT '',
    CHECK (refund_total = goods_amount + rounding_adj - fee_amount),
    CHECK (applied_to_debt + refund_cash + refund_transfer + credit_amount = refund_total),
    CHECK (NOT late OR btrim(reason) <> '')
);
CREATE INDEX sale_returns_order_idx ON sale_returns (order_id);

ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_return_credit_fk
    FOREIGN KEY (return_credit_id) REFERENCES sale_returns (id);

CREATE TABLE return_lines (
    id           BIGSERIAL PRIMARY KEY,
    return_id    BIGINT NOT NULL REFERENCES sale_returns (id),
    sale_line_id BIGINT NOT NULL REFERENCES sale_lines (id),
    qty          NUMERIC NOT NULL CHECK (qty > 0 AND qty = round(qty, 3)),
    amount       BIGINT NOT NULL CHECK (amount >= 0)
);
CREATE INDEX return_lines_return_idx ON return_lines (return_id);
CREATE INDEX return_lines_sale_line_idx ON return_lines (sale_line_id);

-- Chứng từ không sửa, không xóa.
-- +goose StatementBegin
CREATE FUNCTION sales_doc_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'chứng từ bán hàng đã lưu không sửa, không xóa được (%)', TG_TABLE_NAME
        USING ERRCODE = 'insufficient_privilege';
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Đơn: chỉ được chuyển completed → cancelled một lần, chỉ đổi các cột hủy.
-- +goose StatementBegin
CREATE FUNCTION sale_orders_cancel_only() RETURNS trigger AS $$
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

CREATE TRIGGER sale_orders_update BEFORE UPDATE ON sale_orders
    FOR EACH ROW EXECUTE FUNCTION sale_orders_cancel_only();
CREATE TRIGGER sale_orders_delete BEFORE DELETE ON sale_orders
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER sale_orders_truncate BEFORE TRUNCATE ON sale_orders
    FOR EACH STATEMENT EXECUTE FUNCTION sales_doc_immutable();

CREATE TRIGGER sale_lines_immutable BEFORE UPDATE OR DELETE ON sale_lines
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER sale_lines_truncate BEFORE TRUNCATE ON sale_lines
    FOR EACH STATEMENT EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER sale_charges_immutable BEFORE UPDATE OR DELETE ON sale_charges
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER sale_charges_truncate BEFORE TRUNCATE ON sale_charges
    FOR EACH STATEMENT EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER receipts_immutable BEFORE UPDATE OR DELETE ON receipts
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER receipts_truncate BEFORE TRUNCATE ON receipts
    FOR EACH STATEMENT EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER sale_returns_immutable BEFORE UPDATE OR DELETE ON sale_returns
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER sale_returns_truncate BEFORE TRUNCATE ON sale_returns
    FOR EACH STATEMENT EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER return_lines_immutable BEFORE UPDATE OR DELETE ON return_lines
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER return_lines_truncate BEFORE TRUNCATE ON return_lines
    FOR EACH STATEMENT EXECUTE FUNCTION sales_doc_immutable();

-- Còn nợ tính từ chứng từ (FR-026, research R7). Đơn hủy: không còn nợ.
CREATE VIEW sale_order_balances AS
SELECT o.id AS order_id,
       o.amount_due,
       o.paid_cash + o.paid_transfer + o.paid_return_credit AS paid_at_sale,
       COALESCE(r.total, 0) AS receipts_total,
       COALESCE(sr.total, 0) AS returns_to_debt,
       CASE WHEN o.status = 'cancelled' THEN 0
            ELSE o.amount_due - o.paid_cash - o.paid_transfer - o.paid_return_credit
                 - COALESCE(r.total, 0) - COALESCE(sr.total, 0)
       END AS debt
FROM sale_orders o
LEFT JOIN (SELECT order_id, sum(amount) AS total FROM receipts GROUP BY order_id) r ON r.order_id = o.id
LEFT JOIN (SELECT order_id, sum(applied_to_debt) AS total FROM sale_returns GROUP BY order_id) sr ON sr.order_id = o.id;

-- Đơn nháp (câu chuyện 10): không phải chứng từ, sửa tự do.
CREATE TABLE sale_drafts (
    id              BIGSERIAL PRIMARY KEY,
    created_by      BIGINT NOT NULL REFERENCES users (id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    note            TEXT NOT NULL DEFAULT '',
    discount_pct    NUMERIC CHECK (discount_pct >= 0 AND discount_pct <= 100),
    discount_amount BIGINT CHECK (discount_amount >= 0),
    status          TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'paid', 'deleted')),
    order_id        BIGINT UNIQUE REFERENCES sale_orders (id),
    deleted_at      TIMESTAMPTZ,
    deleted_by      BIGINT REFERENCES users (id),
    CHECK ((status = 'paid') = (order_id IS NOT NULL)),
    CHECK ((status = 'deleted') = (deleted_at IS NOT NULL AND deleted_by IS NOT NULL)),
    CHECK (discount_pct IS NULL OR discount_amount IS NULL)
);
CREATE INDEX sale_drafts_open_idx ON sale_drafts (updated_at) WHERE status = 'open';

CREATE TABLE sale_draft_lines (
    id                BIGSERIAL PRIMARY KEY,
    draft_id          BIGINT NOT NULL REFERENCES sale_drafts (id),
    position          INT NOT NULL CHECK (position >= 1),
    product_id        BIGINT NOT NULL REFERENCES products (id),
    product_unit_id   BIGINT REFERENCES product_units (id),
    qty               NUMERIC NOT NULL CHECK (qty > 0 AND qty = round(qty, 3)),
    list_price        BIGINT CHECK (list_price >= 0),
    unit_price        BIGINT CHECK (unit_price >= 0),
    discount_pct      NUMERIC CHECK (discount_pct >= 0 AND discount_pct <= 100),
    discount_per_unit BIGINT CHECK (discount_per_unit >= 0),
    note              TEXT NOT NULL DEFAULT ''
);
CREATE INDEX sale_draft_lines_draft_idx ON sale_draft_lines (draft_id);

CREATE TABLE sale_draft_charges (
    id       BIGSERIAL PRIMARY KEY,
    draft_id BIGINT NOT NULL REFERENCES sale_drafts (id),
    name     TEXT NOT NULL CHECK (btrim(name) <> ''),
    amount   BIGINT NOT NULL CHECK (amount > 0)
);
CREATE INDEX sale_draft_charges_draft_idx ON sale_draft_charges (draft_id);

-- +goose Down
DROP TABLE sale_draft_charges;
DROP TABLE sale_draft_lines;
DROP TABLE sale_drafts;
DROP VIEW sale_order_balances;
DROP TABLE return_lines;
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_return_credit_fk;
DROP TABLE sale_returns;
DROP TABLE receipts;
DROP TABLE sale_charges;
DROP TABLE sale_lines;
DROP TABLE sale_orders;
DROP FUNCTION sale_orders_cancel_only();
DROP FUNCTION sales_doc_immutable();
