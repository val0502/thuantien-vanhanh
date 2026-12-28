-- Báo cáo (specs/010-bao-cao plan mục 1–3, data-model.md; QT-03). Bảng số liệu bán hàng tính sẵn: mỗi dòng bán một
-- dòng, mỗi dòng trả một dòng âm; thu khác trên đơn (phí, làm tròn, phí trả hàng) ở report_charges. Đơn, dòng đơn,
-- phiếu trả không sửa được (chỉ hủy đơn), nên trigger thêm dòng lúc chèn và xóa lúc hủy là đủ đúng, chạy ngay trong
-- cùng giao dịch. report_rebuild() tính lại toàn bộ (lệnh thuantien reports rebuild).

-- +goose Up
CREATE TABLE report_sales (
    id             BIGSERIAL PRIMARY KEY,
    day            DATE NOT NULL,
    order_id       BIGINT NOT NULL REFERENCES sale_orders (id),
    sale_line_id   BIGINT NOT NULL REFERENCES sale_lines (id),
    return_line_id BIGINT REFERENCES return_lines (id),
    product_id     BIGINT NOT NULL REFERENCES products (id),
    category_id    BIGINT,
    customer_id    BIGINT,
    contractor_id  BIGINT,
    seller_id      BIGINT NOT NULL REFERENCES users (id),
    base_qty       NUMERIC NOT NULL,
    revenue        BIGINT NOT NULL,
    cost           BIGINT,
    UNIQUE NULLS NOT DISTINCT (sale_line_id, return_line_id),
    CHECK ((return_line_id IS NULL) = (revenue >= 0 AND base_qty > 0))
);
CREATE INDEX report_sales_day_idx ON report_sales (day);
CREATE INDEX report_sales_day_product_idx ON report_sales (day, product_id);
CREATE INDEX report_sales_day_customer_idx ON report_sales (day, customer_id);
CREATE INDEX report_sales_day_contractor_idx ON report_sales (day, contractor_id);
CREATE INDEX report_sales_order_idx ON report_sales (order_id);

CREATE TABLE report_charges (
    id            BIGSERIAL PRIMARY KEY,
    day           DATE NOT NULL,
    order_id      BIGINT NOT NULL REFERENCES sale_orders (id),
    return_id     BIGINT REFERENCES sale_returns (id),
    customer_id   BIGINT,
    contractor_id BIGINT,
    seller_id     BIGINT NOT NULL REFERENCES users (id),
    amount        BIGINT NOT NULL CHECK (amount <> 0),
    UNIQUE NULLS NOT DISTINCT (order_id, return_id)
);
CREATE INDEX report_charges_day_idx ON report_charges (day);

-- +goose StatementBegin
CREATE FUNCTION report_day(t TIMESTAMPTZ) RETURNS DATE AS $$
    SELECT (t AT TIME ZONE 'Asia/Ho_Chi_Minh')::date
$$ LANGUAGE sql IMMUTABLE;
-- +goose StatementEnd

-- Số lượng quy về đơn vị cơ bản (00017: 'unit' 1 đơn vị = factor cơ bản; 'base' 1 cơ bản = factor đơn vị).
-- +goose StatementBegin
CREATE FUNCTION report_base_qty(qty NUMERIC, side TEXT, factor NUMERIC) RETURNS NUMERIC AS $$
    SELECT CASE side WHEN 'unit' THEN qty * factor WHEN 'base' THEN round(qty / factor, 6) ELSE qty END
$$ LANGUAGE sql IMMUTABLE;
-- +goose StatementEnd

-- Dòng bán: dòng của đơn (ngày đơn) hoặc hàng mới của phiếu đổi trả (ngày phiếu).
-- +goose StatementBegin
CREATE FUNCTION report_add_sale_line(p_line BIGINT) RETURNS void AS $$
    INSERT INTO report_sales (day, order_id, sale_line_id, product_id, category_id, customer_id, contractor_id, seller_id,
        base_qty, revenue, cost)
    SELECT report_day(coalesce(r.created_at, o.created_at)), o.id, l.id, l.product_id, p.category_id, o.customer_id,
        o.contractor_id, o.seller_id, report_base_qty(l.qty, l.unit_big_side, l.unit_factor), l.amount - l.order_discount_share, l.cost
    FROM sale_lines l JOIN sale_orders o ON o.id = l.order_id JOIN products p ON p.id = l.product_id
    LEFT JOIN sale_returns r ON r.id = l.return_id
    WHERE l.id = p_line AND o.status = 'completed'
    ON CONFLICT DO NOTHING
$$ LANGUAGE sql;
-- +goose StatementEnd

-- Dòng trả: âm, ngày phiếu trả, khách, thầu, người bán của đơn gốc; giá vốn theo phần trả.
-- +goose StatementBegin
CREATE FUNCTION report_add_return_line(p_line BIGINT) RETURNS void AS $$
    INSERT INTO report_sales (day, order_id, sale_line_id, return_line_id, product_id, category_id, customer_id, contractor_id,
        seller_id, base_qty, revenue, cost)
    SELECT report_day(r.created_at), o.id, l.id, rl.id, l.product_id, p.category_id, o.customer_id, o.contractor_id, o.seller_id,
        -report_base_qty(rl.qty, l.unit_big_side, l.unit_factor), -rl.amount, -round(l.cost * rl.qty / l.qty)::bigint
    FROM return_lines rl JOIN sale_returns r ON r.id = rl.return_id JOIN sale_lines l ON l.id = rl.sale_line_id
    JOIN sale_orders o ON o.id = r.order_id JOIN products p ON p.id = l.product_id
    WHERE rl.id = p_line AND o.status = 'completed'
    ON CONFLICT DO NOTHING
$$ LANGUAGE sql;
-- +goose StatementEnd

-- Thu khác trên đơn: phí trên đơn + làm tròn; phiếu trả: phí trả hàng − làm tròn hoàn + làm tròn trả thêm.
-- +goose StatementBegin
CREATE FUNCTION report_add_charges(p_order BIGINT, p_return BIGINT) RETURNS void AS $$
    INSERT INTO report_charges (day, order_id, return_id, customer_id, contractor_id, seller_id, amount)
    SELECT report_day(coalesce(r.created_at, o.created_at)), o.id, r.id, o.customer_id, o.contractor_id, o.seller_id,
        CASE WHEN r.id IS NULL THEN o.charges_total + o.rounding_adj
             ELSE r.fee_amount - r.rounding_adj + r.extra_rounding_adj END
    FROM sale_orders o LEFT JOIN sale_returns r ON r.id = p_return AND r.order_id = o.id
    WHERE o.id = p_order AND o.status = 'completed' AND (p_return IS NULL OR r.id IS NOT NULL)
      AND CASE WHEN r.id IS NULL THEN o.charges_total + o.rounding_adj
               ELSE r.fee_amount - r.rounding_adj + r.extra_rounding_adj END <> 0
    ON CONFLICT DO NOTHING
$$ LANGUAGE sql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION report_refresh_order(p_order BIGINT) RETURNS void AS $$
BEGIN
    DELETE FROM report_sales WHERE order_id = p_order;
    DELETE FROM report_charges WHERE order_id = p_order;
    PERFORM report_add_charges(p_order, NULL);
    PERFORM report_add_sale_line(l.id) FROM sale_lines l WHERE l.order_id = p_order;
    PERFORM report_add_return_line(rl.id) FROM return_lines rl JOIN sale_returns r ON r.id = rl.return_id WHERE r.order_id = p_order;
    PERFORM report_add_charges(p_order, r.id) FROM sale_returns r WHERE r.order_id = p_order;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION report_rebuild() RETURNS void AS $$
BEGIN
    DELETE FROM report_sales;
    DELETE FROM report_charges;
    PERFORM report_refresh_order(id) FROM sale_orders;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION report_trg_sale_line() RETURNS trigger AS $$
BEGIN
    PERFORM report_add_sale_line(NEW.id);
    RETURN NULL;
END $$ LANGUAGE plpgsql;
CREATE FUNCTION report_trg_return_line() RETURNS trigger AS $$
BEGIN
    PERFORM report_add_return_line(NEW.id);
    RETURN NULL;
END $$ LANGUAGE plpgsql;
CREATE FUNCTION report_trg_order() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM report_add_charges(NEW.id, NULL);
    ELSIF NEW.status = 'cancelled' THEN
        DELETE FROM report_sales WHERE order_id = NEW.id;
        DELETE FROM report_charges WHERE order_id = NEW.id;
    END IF;
    RETURN NULL;
END $$ LANGUAGE plpgsql;
CREATE FUNCTION report_trg_return() RETURNS trigger AS $$
BEGIN
    PERFORM report_add_charges(NEW.order_id, NEW.id);
    RETURN NULL;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER report_sale_lines AFTER INSERT ON sale_lines FOR EACH ROW EXECUTE FUNCTION report_trg_sale_line();
CREATE TRIGGER report_return_lines AFTER INSERT ON return_lines FOR EACH ROW EXECUTE FUNCTION report_trg_return_line();
CREATE TRIGGER report_sale_orders AFTER INSERT OR UPDATE OF status ON sale_orders FOR EACH ROW EXECUTE FUNCTION report_trg_order();
CREATE TRIGGER report_sale_returns AFTER INSERT ON sale_returns FOR EACH ROW EXECUTE FUNCTION report_trg_return();

SELECT report_rebuild();

INSERT INTO role_perms (role_id, perm)
SELECT r.id, 'view_reports' FROM roles r WHERE r.name = 'Quản lý'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_perms WHERE perm = 'view_reports';
DROP TRIGGER report_sale_returns ON sale_returns;
DROP TRIGGER report_sale_orders ON sale_orders;
DROP TRIGGER report_return_lines ON return_lines;
DROP TRIGGER report_sale_lines ON sale_lines;
DROP FUNCTION report_trg_return(), report_trg_order(), report_trg_return_line(), report_trg_sale_line();
DROP FUNCTION report_rebuild(), report_refresh_order(BIGINT), report_add_charges(BIGINT, BIGINT),
    report_add_return_line(BIGINT), report_add_sale_line(BIGINT), report_base_qty(NUMERIC, TEXT, NUMERIC), report_day(TIMESTAMPTZ);
DROP TABLE report_charges;
DROP TABLE report_sales;
