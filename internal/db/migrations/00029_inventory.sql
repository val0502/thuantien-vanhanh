-- Nhập hàng, tồn kho, nhà cung cấp, kiểm kho (specs/006-nhap-hang/data-model.md, research R1–R7).
-- Tồn của hàng ở product_stock; mọi lần đổi tồn ghi một dòng stock_moves (chỉ thêm), tồn = Σ sổ (FR-407).
-- Phiếu nhập là purchases (receipts đã là phiếu thu từ 00014). Số quy về đơn vị cơ bản không làm tròn.

-- +goose Up
CREATE TABLE suppliers (
    id         BIGSERIAL PRIMARY KEY,
    code       TEXT NOT NULL UNIQUE CHECK (code ~ '^NCC[0-9]{6,}$'),
    name       TEXT NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 120),
    phone      TEXT NOT NULL DEFAULT '' CHECK (char_length(phone) <= 30),
    address    TEXT NOT NULL DEFAULT '' CHECK (char_length(address) <= 300),
    note       TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by BIGINT NOT NULL REFERENCES users (id)
);

-- Hàng chế biến không có dòng ở đây (FR-405: trừ nguyên liệu). avg_cost NULL = chưa có giá vốn.
CREATE TABLE product_stock (
    product_id BIGINT PRIMARY KEY REFERENCES products (id),
    qty        NUMERIC NOT NULL DEFAULT 0,
    avg_cost   NUMERIC(18,4) CHECK (avg_cost >= 0),
    counted_on DATE
);

CREATE TABLE purchases (
    id               BIGSERIAL PRIMARY KEY,
    code             TEXT NOT NULL UNIQUE CHECK (code ~ '^PN[0-9]{6,}$'),
    supplier_id      BIGINT NOT NULL REFERENCES suppliers (id),
    received_on      DATE NOT NULL,
    supplier_invoice TEXT NOT NULL DEFAULT '' CHECK (char_length(supplier_invoice) <= 60),
    note             TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    freight_mode     TEXT NOT NULL CHECK (freight_mode IN ('kg', 'total')),
    freight_per_kg   BIGINT NOT NULL DEFAULT 0 CHECK (freight_per_kg >= 0),
    freight_total    BIGINT NOT NULL DEFAULT 0 CHECK (freight_total >= 0),
    goods_total      BIGINT NOT NULL CHECK (goods_total >= 0),
    status           TEXT NOT NULL DEFAULT 'done' CHECK (status IN ('done', 'cancelled')),
    cancel_reason    TEXT NOT NULL DEFAULT '',
    cancelled_at     TIMESTAMPTZ,
    cancelled_by     BIGINT REFERENCES users (id),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by       BIGINT NOT NULL REFERENCES users (id),
    CHECK ((status = 'cancelled') = (cancelled_at IS NOT NULL)),
    CHECK ((cancelled_at IS NULL) = (cancelled_by IS NULL)),
    CHECK (status <> 'cancelled' OR btrim(cancel_reason) <> '')
);
CREATE INDEX purchases_supplier_idx ON purchases (supplier_id);

-- Dòng phiếu nhập: đơn vị chép lúc lưu như sale_lines (00017); base_qty là số quy về đơn vị cơ bản.
CREATE TABLE purchase_lines (
    id              BIGSERIAL PRIMARY KEY,
    purchase_id     BIGINT NOT NULL REFERENCES purchases (id),
    position        INT NOT NULL CHECK (position >= 1),
    product_id      BIGINT NOT NULL REFERENCES products (id),
    product_unit_id BIGINT, -- như sale_lines: không khóa ngoại, xóa đơn vị không hỏng chứng từ
    product_code    TEXT NOT NULL CHECK (product_code <> ''),
    product_name    TEXT NOT NULL CHECK (product_name <> ''),
    unit_name       TEXT NOT NULL CHECK (unit_name <> ''),
    unit_big_side   TEXT CHECK (unit_big_side IN ('base', 'unit')),
    unit_factor     NUMERIC CHECK (unit_factor > 0),
    qty             NUMERIC NOT NULL CHECK (qty > 0 AND qty = round(qty, 3)),
    base_qty        NUMERIC NOT NULL CHECK (base_qty > 0),
    kg              NUMERIC CHECK (kg >= 0),
    kg_edited       BOOLEAN NOT NULL DEFAULT false,
    amount          BIGINT NOT NULL CHECK (amount >= 0),
    freight_share   BIGINT NOT NULL DEFAULT 0 CHECK (freight_share >= 0),
    unit_cost       NUMERIC(18,4) NOT NULL CHECK (unit_cost >= 0),
    UNIQUE (purchase_id, position),
    CHECK ((unit_big_side IS NULL) = (unit_factor IS NULL)
        AND (unit_big_side IS NULL) = (product_unit_id IS NULL))
);
CREATE INDEX purchase_lines_product_idx ON purchase_lines (product_id);

-- Phiếu chi: trả NCC (chia vào phiếu nhập bằng payout_allocations) hoặc tiền xe của một phiếu nhập.
CREATE TABLE payouts (
    id          BIGSERIAL PRIMARY KEY,
    code        TEXT NOT NULL UNIQUE CHECK (code ~ '^PC[0-9]{6,}$'),
    kind        TEXT NOT NULL CHECK (kind IN ('supplier', 'freight')),
    supplier_id BIGINT REFERENCES suppliers (id),
    purchase_id BIGINT REFERENCES purchases (id),
    payee       TEXT NOT NULL DEFAULT '' CHECK (char_length(payee) <= 120),
    amount      BIGINT NOT NULL CHECK (amount > 0),
    method      TEXT NOT NULL CHECK (method IN ('cash', 'transfer')),
    note        TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  BIGINT NOT NULL REFERENCES users (id),
    CHECK (kind <> 'supplier' OR (supplier_id IS NOT NULL AND purchase_id IS NULL)),
    CHECK (kind <> 'freight' OR purchase_id IS NOT NULL)
);
CREATE INDEX payouts_supplier_idx ON payouts (supplier_id);
CREATE INDEX payouts_purchase_idx ON payouts (purchase_id);

CREATE TABLE payout_allocations (
    payout_id   BIGINT NOT NULL REFERENCES payouts (id),
    purchase_id BIGINT NOT NULL REFERENCES purchases (id),
    amount      BIGINT NOT NULL CHECK (amount > 0),
    PRIMARY KEY (payout_id, purchase_id)
);
CREATE INDEX payout_allocations_purchase_idx ON payout_allocations (purchase_id);

CREATE TABLE stock_counts (
    id          BIGSERIAL PRIMARY KEY,
    code        TEXT NOT NULL UNIQUE CHECK (code ~ '^KK[0-9]{6,}$'),
    scope       TEXT NOT NULL CHECK (btrim(scope) <> '' AND char_length(scope) <= 200),
    status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'waiting', 'approved')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  BIGINT NOT NULL REFERENCES users (id),
    sent_at     TIMESTAMPTZ,
    sent_by     BIGINT REFERENCES users (id),
    approved_at TIMESTAMPTZ,
    approved_by BIGINT REFERENCES users (id),
    CHECK ((sent_at IS NULL) = (sent_by IS NULL)),
    CHECK ((approved_at IS NULL) = (approved_by IS NULL)),
    CHECK ((status = 'open') = (sent_at IS NULL)),
    CHECK ((status = 'approved') = (approved_at IS NOT NULL))
);

-- Dòng kiểm: qty NULL = chưa đếm; đếm theo đơn vị (product_unit_id, NULL = cơ bản) hoặc theo kg; system_qty là tồn
-- máy lúc gõ số đếm; lệch thì phải có lý do (đặc tả 5.4).
CREATE TABLE stock_count_lines (
    id              BIGSERIAL PRIMARY KEY,
    count_id        BIGINT NOT NULL REFERENCES stock_counts (id),
    product_id      BIGINT NOT NULL REFERENCES products (id),
    product_unit_id BIGINT,
    by_kg           BOOLEAN NOT NULL DEFAULT false,
    qty             NUMERIC CHECK (qty >= 0 AND qty = round(qty, 3)),
    base_qty        NUMERIC CHECK (base_qty >= 0),
    estimate        BOOLEAN NOT NULL DEFAULT false,
    system_qty      NUMERIC,
    reason          TEXT NOT NULL DEFAULT '' CHECK (char_length(reason) <= 200),
    UNIQUE (count_id, product_id),
    CHECK (NOT (by_kg AND product_unit_id IS NOT NULL)),
    CHECK ((qty IS NULL) = (base_qty IS NULL) AND (qty IS NULL) = (system_qty IS NULL)),
    CHECK (base_qty IS NULL OR base_qty = system_qty OR btrim(reason) <> '')
);
CREATE INDEX stock_count_lines_product_idx ON stock_count_lines (product_id);

-- Sổ kho: dương nhập, âm xuất; đúng một chứng từ, khớp loại. avg_before, qty_before chỉ ở dòng nhập (để hủy,
-- đề xuất 17).
CREATE TABLE stock_moves (
    id               BIGSERIAL PRIMARY KEY,
    product_id       BIGINT NOT NULL REFERENCES products (id),
    kind             TEXT NOT NULL CHECK (kind IN ('purchase', 'purchase_cancel', 'sale', 'sale_cancel', 'return', 'count')),
    qty              NUMERIC NOT NULL CHECK (qty <> 0),
    qty_after        NUMERIC NOT NULL,
    unit_cost        NUMERIC(18,4) CHECK (unit_cost >= 0),
    avg_before       NUMERIC(18,4),
    qty_before       NUMERIC,
    purchase_line_id BIGINT REFERENCES purchase_lines (id),
    sale_line_id     BIGINT REFERENCES sale_lines (id),
    return_line_id   BIGINT REFERENCES return_lines (id),
    count_line_id    BIGINT REFERENCES stock_count_lines (id),
    at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor_id         BIGINT NOT NULL REFERENCES users (id),
    CHECK (num_nonnulls(purchase_line_id, sale_line_id, return_line_id, count_line_id) = 1),
    CHECK ((kind IN ('purchase', 'purchase_cancel')) = (purchase_line_id IS NOT NULL)),
    CHECK ((kind IN ('sale', 'sale_cancel')) = (sale_line_id IS NOT NULL)),
    CHECK ((kind = 'return') = (return_line_id IS NOT NULL)),
    CHECK ((kind = 'count') = (count_line_id IS NOT NULL)),
    CHECK (kind = 'purchase' OR (avg_before IS NULL AND qty_before IS NULL))
);
CREATE INDEX stock_moves_product_idx ON stock_moves (product_id, id);
CREATE INDEX stock_moves_sale_line_idx ON stock_moves (sale_line_id);
CREATE INDEX stock_moves_purchase_line_idx ON stock_moves (purchase_line_id);

-- Sổ kho, dòng phiếu nhập, phiếu chi không sửa, không xóa (chung hàm của 00014).
CREATE TRIGGER stock_moves_immutable BEFORE UPDATE OR DELETE ON stock_moves
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER stock_moves_truncate BEFORE TRUNCATE ON stock_moves
    FOR EACH STATEMENT EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER purchase_lines_immutable BEFORE UPDATE OR DELETE ON purchase_lines
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER payouts_immutable BEFORE UPDATE OR DELETE ON payouts
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();
CREATE TRIGGER payout_allocations_immutable BEFORE UPDATE OR DELETE ON payout_allocations
    FOR EACH ROW EXECUTE FUNCTION sales_doc_immutable();

-- Giá vốn cả dòng lúc xuất (NULL = chưa có giá vốn hoặc hóa đơn trước 0.7.0).
ALTER TABLE sale_lines ADD COLUMN cost BIGINT;

-- Mã NCC có tiền tố ba chữ.
ALTER TABLE doc_counters DROP CONSTRAINT doc_counters_prefix_check;
ALTER TABLE doc_counters ADD CONSTRAINT doc_counters_prefix_check CHECK (prefix ~ '^[A-Z]{2,3}$');
INSERT INTO doc_counters (prefix) VALUES ('PN'), ('PC'), ('KK'), ('NCC');

ALTER TABLE audit_log DROP CONSTRAINT audit_log_action_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_action_check CHECK (action IN (
    'create', 'update', 'discontinue', 'reactivate', 'delete', 'restore', 'change_code', 'import',
    'cancel', 'approve'));
ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer',
    'delivery', 'trip', 'vehicle', 'courier', 'booking', 'part', 'run', 'booking_payment',
    'supplier', 'purchase', 'payout', 'stock_count'));

-- +goose Down
-- Chỉ chạy được khi nhật ký chưa có dòng nào dùng giá trị mới (máy phát triển).
ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer',
    'delivery', 'trip', 'vehicle', 'courier', 'booking', 'part', 'run', 'booking_payment'));
ALTER TABLE audit_log DROP CONSTRAINT audit_log_action_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_action_check CHECK (action IN (
    'create', 'update', 'discontinue', 'reactivate', 'delete', 'restore', 'change_code', 'import',
    'cancel'));
DELETE FROM doc_counters WHERE prefix IN ('PN', 'PC', 'KK', 'NCC');
ALTER TABLE doc_counters DROP CONSTRAINT doc_counters_prefix_check;
ALTER TABLE doc_counters ADD CONSTRAINT doc_counters_prefix_check CHECK (prefix ~ '^[A-Z]{2}$');
ALTER TABLE sale_lines DROP COLUMN cost;
DROP TABLE stock_moves;
DROP TABLE stock_count_lines;
DROP TABLE stock_counts;
DROP TABLE payout_allocations;
DROP TABLE payouts;
DROP TABLE purchase_lines;
DROP TABLE purchases;
DROP TABLE product_stock;
DROP TABLE suppliers;
