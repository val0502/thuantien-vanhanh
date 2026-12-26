-- Đơn đặt, giao nhiều đợt, gom chuyến, trả trước (specs/005-don-dat/data-model.md, research R1–R6).
-- Đơn đặt là bảng riêng; mỗi hóa đơn phần là một sale_orders thường (booking_id, part_no, mã BH……-n).
-- Trả trước chia vào hóa đơn phần bằng view sale_order_balances (R3), không có phiếu thu thứ hai.
-- Chuyến mới (runs) chở nhiều phần; delivery_trips của 004 chỉ còn cho đơn cũ (R5).

-- +goose Up
CREATE TABLE bookings (
    id               BIGSERIAL PRIMARY KEY,
    code             TEXT NOT NULL UNIQUE CHECK (code ~ '^BH[0-9]{6,}$'),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by       BIGINT NOT NULL REFERENCES users (id),
    customer_id      BIGINT REFERENCES customers (id),
    contractor_id    BIGINT REFERENCES customers (id),
    customer_code    TEXT,
    customer_name    TEXT,
    customer_phone   TEXT,
    customer_address TEXT,
    price_list_id    BIGINT NOT NULL REFERENCES price_lists (id),
    note             TEXT NOT NULL DEFAULT '',
    ship_method      TEXT NOT NULL CHECK (ship_method IN ('own', 'outside', 'pickup')),
    ship_address     TEXT NOT NULL DEFAULT '' CHECK (char_length(ship_address) <= 300
                         AND (ship_method = 'pickup' OR btrim(ship_address) <> '')),
    ship_phone       TEXT NOT NULL DEFAULT '' CHECK (char_length(ship_phone) <= 30
                         AND (ship_method = 'pickup' OR btrim(ship_phone) <> '')),
    ship_date        DATE NOT NULL,
    ship_note        TEXT NOT NULL DEFAULT '' CHECK (char_length(ship_note) <= 300),
    goods_total      BIGINT NOT NULL CHECK (goods_total >= 0),
    discount_pct     NUMERIC CHECK (discount_pct >= 0 AND discount_pct <= 100),
    discount_amount  BIGINT NOT NULL DEFAULT 0 CHECK (discount_amount >= 0 AND discount_amount <= goods_total),
    charges_total    BIGINT NOT NULL DEFAULT 0 CHECK (charges_total >= 0),
    rounding_step    INT NOT NULL CHECK (rounding_step > 0),
    rounding_mode    TEXT NOT NULL CHECK (rounding_mode IN ('down', 'up', 'nearest')),
    rounding_adj     BIGINT NOT NULL,
    amount_due       BIGINT NOT NULL CHECK (amount_due >= 0),
    status           TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'no_take')),
    closed_at        TIMESTAMPTZ,
    closed_by        BIGINT REFERENCES users (id),
    close_reason     TEXT NOT NULL DEFAULT '',
    version          INT NOT NULL DEFAULT 0,
    CHECK ((closed_at IS NULL) = (closed_by IS NULL)),
    CHECK ((status = 'open') = (closed_at IS NULL)),
    CHECK (status <> 'no_take' OR btrim(close_reason) <> ''),
    CHECK (contractor_id <> customer_id),
    CHECK ((customer_id IS NULL) = (customer_code IS NULL)
        AND (customer_code IS NULL) = (customer_name IS NULL)
        AND (customer_code IS NULL) = (customer_phone IS NULL)
        AND (customer_code IS NULL) = (customer_address IS NULL))
);
CREATE INDEX bookings_customer_idx ON bookings (customer_id);
CREATE INDEX bookings_open_idx ON bookings (status) WHERE status = 'open';

CREATE TABLE booking_lines (
    id                   BIGSERIAL PRIMARY KEY,
    booking_id           BIGINT NOT NULL REFERENCES bookings (id),
    position             INT NOT NULL CHECK (position >= 1),
    product_id           BIGINT NOT NULL REFERENCES products (id),
    product_unit_id      BIGINT, -- như sale_lines (00018): không khóa ngoại, xóa đơn vị không hỏng chứng từ
    product_code         TEXT NOT NULL CHECK (product_code <> ''),
    product_name         TEXT NOT NULL CHECK (product_name <> ''),
    unit_name            TEXT NOT NULL CHECK (unit_name <> ''),
    unit_big_side        TEXT CHECK (unit_big_side IN ('base', 'unit')),
    unit_factor          NUMERIC CHECK (unit_factor > 0),
    qty                  NUMERIC NOT NULL CHECK (qty > 0 AND qty = round(qty, 3)),
    reduced_qty          NUMERIC NOT NULL DEFAULT 0 CHECK (reduced_qty >= 0 AND reduced_qty <= qty
                             AND reduced_qty = round(reduced_qty, 3)),
    list_price           BIGINT CHECK (list_price >= 0),
    floor_price          BIGINT CHECK (floor_price >= 0),
    unit_price           BIGINT NOT NULL CHECK (unit_price >= 0),
    discount_pct         NUMERIC CHECK (discount_pct >= 0 AND discount_pct <= 100),
    discount_per_unit    BIGINT NOT NULL DEFAULT 0 CHECK (discount_per_unit >= 0),
    amount               BIGINT NOT NULL CHECK (amount >= 0),
    order_discount_share BIGINT NOT NULL DEFAULT 0 CHECK (order_discount_share >= 0 AND order_discount_share <= amount),
    below_floor          BOOLEAN NOT NULL DEFAULT false,
    note                 TEXT NOT NULL DEFAULT '',
    UNIQUE (booking_id, position),
    CHECK ((unit_big_side IS NULL) = (unit_factor IS NULL) AND (unit_big_side IS NULL) = (product_unit_id IS NULL))
);

CREATE TABLE booking_charges (
    id         BIGSERIAL PRIMARY KEY,
    booking_id BIGINT NOT NULL REFERENCES bookings (id),
    name       TEXT NOT NULL CHECK (btrim(name) <> ''),
    amount     BIGINT NOT NULL CHECK (amount > 0)
);
CREATE INDEX booking_charges_booking_idx ON booking_charges (booking_id);

CREATE TABLE booking_reductions (
    id         BIGSERIAL PRIMARY KEY,
    booking_id BIGINT NOT NULL REFERENCES bookings (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by BIGINT NOT NULL REFERENCES users (id),
    reason     TEXT NOT NULL CHECK (btrim(reason) <> ''),
    kind       TEXT NOT NULL CHECK (kind IN ('reduce', 'no_take'))
);
CREATE INDEX booking_reductions_booking_idx ON booking_reductions (booking_id);

CREATE TABLE booking_reduction_lines (
    reduction_id    BIGINT NOT NULL REFERENCES booking_reductions (id),
    booking_line_id BIGINT NOT NULL REFERENCES booking_lines (id),
    qty             NUMERIC NOT NULL CHECK (qty > 0 AND qty = round(qty, 3)),
    amount          BIGINT NOT NULL CHECK (amount >= 0),
    PRIMARY KEY (reduction_id, booking_line_id)
);

CREATE TABLE booking_payments (
    id         BIGSERIAL PRIMARY KEY,
    code       TEXT NOT NULL UNIQUE CHECK (code ~ '^TN[0-9]{6,}$'),
    booking_id BIGINT NOT NULL REFERENCES bookings (id),
    kind       TEXT NOT NULL CHECK (kind IN ('in', 'refund')),
    method     TEXT NOT NULL CHECK (method IN ('cash', 'transfer')),
    amount     BIGINT NOT NULL CHECK (amount > 0),
    note       TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX booking_payments_booking_idx ON booking_payments (booking_id);

CREATE TABLE runs (
    id          BIGSERIAL PRIMARY KEY,
    no          INT NOT NULL CHECK (no >= 1),
    run_date    DATE NOT NULL,
    color       INT NOT NULL CHECK (color BETWEEN 1 AND 5),
    method      TEXT NOT NULL CHECK (method IN ('own', 'outside')),
    vehicle_id  BIGINT REFERENCES vehicles (id),
    driver_id   BIGINT REFERENCES couriers (id),
    carrier     TEXT NOT NULL DEFAULT '' CHECK (char_length(carrier) <= 120),
    carrier_fee BIGINT CHECK (carrier_fee >= 0),
    step        TEXT NOT NULL DEFAULT 'prep' CHECK (step IN ('prep', 'road', 'done', 'broken')),
    departed_at TIMESTAMPTZ,
    departed_by BIGINT REFERENCES users (id),
    done_at     TIMESTAMPTZ,
    done_by     BIGINT REFERENCES users (id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  BIGINT NOT NULL REFERENCES users (id),
    version     INT NOT NULL DEFAULT 0,
    CHECK ((departed_at IS NULL) = (departed_by IS NULL)),
    CHECK ((done_at IS NULL) = (done_by IS NULL)),
    CHECK ((departed_at IS NOT NULL) = (step IN ('road', 'done'))),
    CHECK ((done_at IS NOT NULL) = (step = 'done'))
);
CREATE UNIQUE INDEX runs_day_no ON runs (run_date, no);
CREATE INDEX runs_step_idx ON runs (step);
CREATE INDEX runs_vehicle_idx ON runs (vehicle_id);
CREATE INDEX runs_driver_idx ON runs (driver_id);

CREATE TABLE run_helpers (
    run_id     BIGINT NOT NULL REFERENCES runs (id),
    courier_id BIGINT NOT NULL REFERENCES couriers (id),
    PRIMARY KEY (run_id, courier_id)
);
CREATE INDEX run_helpers_courier_idx ON run_helpers (courier_id);

ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_code_check;
ALTER TABLE sale_orders
    ADD CONSTRAINT sale_orders_code_check CHECK (code ~ '^BH[0-9]{6,}(-[0-9]+)?$'),
    ADD COLUMN booking_id BIGINT REFERENCES bookings (id),
    ADD COLUMN part_no    INT CHECK (part_no >= 1),
    ADD CONSTRAINT sale_orders_part_pair CHECK ((booking_id IS NULL) = (part_no IS NULL)),
    ADD CONSTRAINT sale_orders_part_unique UNIQUE (booking_id, part_no);

CREATE TABLE parts (
    id            BIGSERIAL PRIMARY KEY,
    booking_id    BIGINT NOT NULL REFERENCES bookings (id),
    col           TEXT NOT NULL DEFAULT 'order' CHECK (col IN ('order', 'prep', 'road', 'done', 'gone')),
    ready_at      TIMESTAMPTZ,
    ready_by      BIGINT REFERENCES users (id),
    run_id        BIGINT REFERENCES runs (id),
    sale_order_id BIGINT UNIQUE REFERENCES sale_orders (id),
    delivered_at  TIMESTAMPTZ,
    delivered_by  BIGINT REFERENCES users (id),
    signed_at     TIMESTAMPTZ,
    signed_by     BIGINT REFERENCES users (id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    version       INT NOT NULL DEFAULT 0,
    CHECK ((ready_at IS NULL) = (ready_by IS NULL)),
    CHECK ((delivered_at IS NULL) = (delivered_by IS NULL)),
    CHECK ((signed_at IS NULL) = (signed_by IS NULL)),
    CHECK (col <> 'order' OR (run_id IS NULL AND sale_order_id IS NULL)),
    CHECK (col <> 'prep' OR sale_order_id IS NULL),
    CHECK (col NOT IN ('road', 'done') OR sale_order_id IS NOT NULL),
    CHECK (col <> 'road' OR run_id IS NOT NULL),
    CHECK (col = 'gone' OR (delivered_at IS NOT NULL) = (col = 'done')),
    CHECK (signed_at IS NULL OR col = 'done')
);
CREATE INDEX parts_booking_idx ON parts (booking_id);
CREATE INDEX parts_run_idx ON parts (run_id);
CREATE INDEX parts_board_idx ON parts (col) WHERE col <> 'gone';
CREATE INDEX parts_done_idx ON parts (delivered_at) WHERE col = 'done'; -- Xong hôm nay (bảng không đọc thẻ cũ)

CREATE TABLE part_lines (
    part_id         BIGINT NOT NULL REFERENCES parts (id),
    booking_line_id BIGINT NOT NULL REFERENCES booking_lines (id),
    qty             NUMERIC NOT NULL CHECK (qty > 0 AND qty = round(qty, 3)),
    PRIMARY KEY (part_id, booking_line_id)
);
CREATE INDEX part_lines_line_idx ON part_lines (booking_line_id);

ALTER TABLE sale_drafts ADD COLUMN booking_id BIGINT UNIQUE REFERENCES bookings (id);
-- Nháp đã thanh toán thành hóa đơn hoặc đã lưu thành đơn đặt (một trong hai).
ALTER TABLE sale_drafts DROP CONSTRAINT sale_drafts_check;
ALTER TABLE sale_drafts ADD CONSTRAINT sale_drafts_paid_check CHECK (
    (status = 'paid') = (order_id IS NOT NULL OR booking_id IS NOT NULL) AND (order_id IS NULL OR booking_id IS NULL));

-- Quy cách (00022) của dòng đơn đặt: chép từ nháp lúc lưu, không sửa (như dòng hóa đơn).
ALTER TABLE line_pieces ADD COLUMN booking_line_id BIGINT REFERENCES booking_lines (id);
ALTER TABLE line_pieces DROP CONSTRAINT line_pieces_check;
ALTER TABLE line_pieces ADD CONSTRAINT line_pieces_owner_check CHECK (
    (draft_line_id IS NOT NULL)::int + (sale_line_id IS NOT NULL)::int + (booking_line_id IS NOT NULL)::int = 1);
CREATE UNIQUE INDEX line_pieces_booking_pos ON line_pieces (booking_line_id, position) WHERE booking_line_id IS NOT NULL;

-- Dòng hóa đơn phần nhớ dòng đơn đặt (research R4: số đã lập hóa đơn mỗi dòng).
ALTER TABLE sale_lines ADD COLUMN booking_line_id BIGINT REFERENCES booking_lines (id);
CREATE INDEX sale_lines_booking_line_idx ON sale_lines (booking_line_id) WHERE booking_line_id IS NOT NULL;

ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer',
    'delivery', 'trip', 'vehicle', 'courier', 'booking', 'part', 'run', 'booking_payment'));

-- R3: tiền đơn đặt (thu − hoàn) chia vào các hóa đơn phần chưa hủy, cũ trước; mỗi hóa đơn nhận tối đa phần nợ
-- còn lại sau tiền trả lúc lập, phiếu thu và đổi trả của nó. Không dùng CTE dùng hai lần (PostgreSQL tính trọn
-- CTE đó): sale_order_residuals là view thường, phiếu thu và đổi trả đọc theo từng đơn (chỉ mục order_id); phần chia trả trước
-- tính riêng cho từng hóa đơn phần, chỉ đọc các hóa đơn cùng đơn đặt (chỉ mục sale_orders_part_unique).
DROP VIEW sale_order_balances;
CREATE VIEW sale_order_residuals AS
SELECT o.id AS order_id, o.booking_id, o.created_at, o.status,
       o.amount_due,
       o.paid_cash + o.paid_transfer AS paid_at_sale,
       COALESCE(r.total, 0)::bigint AS receipts_total,
       COALESCE(sr.unpaid, 0)::bigint AS exchange_unpaid,
       COALESCE(sr.to_debt, 0)::bigint AS returns_to_debt,
       (CASE WHEN o.status = 'cancelled' THEN 0
             ELSE o.amount_due - o.paid_cash - o.paid_transfer - COALESCE(r.total, 0)
                  + COALESCE(sr.unpaid, 0) - COALESCE(sr.to_debt, 0)
        END)::bigint AS residual
FROM sale_orders o
CROSS JOIN LATERAL (SELECT sum(amount) AS total FROM receipts WHERE order_id = o.id) r
CROSS JOIN LATERAL (SELECT sum(extra_due - paid_cash - paid_transfer) AS unpaid, sum(applied_to_debt) AS to_debt
                    FROM sale_returns WHERE order_id = o.id) sr;

CREATE VIEW sale_order_balances AS
SELECT b.order_id,
       b.amount_due,
       b.paid_at_sale,
       b.receipts_total,
       b.exchange_unpaid,
       b.returns_to_debt,
       a.applied AS booking_applied,
       (b.residual - a.applied)::bigint AS debt
FROM sale_order_residuals b
CROSS JOIN LATERAL (
    SELECT (CASE WHEN b.booking_id IS NULL OR b.status = 'cancelled' THEN 0
                 ELSE LEAST(GREATEST(b.residual, 0), GREATEST(
                     COALESCE((SELECT sum(CASE WHEN kind = 'in' THEN amount ELSE -amount END) FROM booking_payments
                               WHERE booking_id = b.booking_id), 0)
                     - COALESCE((SELECT sum(GREATEST(p.residual, 0)) FROM sale_order_residuals p
                                 WHERE p.booking_id = b.booking_id AND p.status <> 'cancelled'
                                   AND (p.created_at, p.order_id) < (b.created_at, b.order_id)), 0), 0))
            END)::bigint AS applied
) a;

-- +goose Down
DROP VIEW sale_order_balances;
DROP VIEW sale_order_residuals;
CREATE VIEW sale_order_balances AS
SELECT o.id AS order_id,
       o.amount_due,
       o.paid_cash + o.paid_transfer AS paid_at_sale,
       COALESCE(r.total, 0)::bigint AS receipts_total,
       COALESCE(sr.unpaid, 0)::bigint AS exchange_unpaid,
       COALESCE(sr.to_debt, 0)::bigint AS returns_to_debt,
       (CASE WHEN o.status = 'cancelled' THEN 0
             ELSE o.amount_due - o.paid_cash - o.paid_transfer - COALESCE(r.total, 0)
                  + COALESCE(sr.unpaid, 0) - COALESCE(sr.to_debt, 0)
        END)::bigint AS debt
FROM sale_orders o
LEFT JOIN (SELECT order_id, sum(amount) AS total FROM receipts GROUP BY order_id) r ON r.order_id = o.id
LEFT JOIN (SELECT order_id, sum(extra_due - paid_cash - paid_transfer) AS unpaid, sum(applied_to_debt) AS to_debt
           FROM sale_returns GROUP BY order_id) sr ON sr.order_id = o.id;

ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer',
    'delivery', 'trip', 'vehicle', 'courier'));
ALTER TABLE sale_drafts DROP CONSTRAINT sale_drafts_paid_check;
ALTER TABLE sale_drafts DROP COLUMN booking_id;
ALTER TABLE sale_drafts ADD CONSTRAINT sale_drafts_check CHECK ((status = 'paid') = (order_id IS NOT NULL));
ALTER TABLE sale_lines DROP COLUMN booking_line_id;
DROP INDEX line_pieces_booking_pos;
ALTER TABLE line_pieces DROP CONSTRAINT line_pieces_owner_check;
ALTER TABLE line_pieces DROP COLUMN booking_line_id;
ALTER TABLE line_pieces ADD CONSTRAINT line_pieces_check CHECK ((draft_line_id IS NULL) <> (sale_line_id IS NULL));
DROP TABLE part_lines;
DROP TABLE parts;
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_part_unique, DROP CONSTRAINT sale_orders_part_pair,
    DROP COLUMN part_no, DROP COLUMN booking_id, DROP CONSTRAINT sale_orders_code_check;
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_code_check CHECK (code ~ '^BH[0-9]{6,}$');
DROP TABLE run_helpers;
DROP TABLE runs;
DROP TABLE booking_payments;
DROP TABLE booking_reduction_lines;
DROP TABLE booking_reductions;
DROP TABLE booking_charges;
DROP TABLE booking_lines;
DROP TABLE bookings;
