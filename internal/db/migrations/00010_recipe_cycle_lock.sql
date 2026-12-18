-- Chặn vòng an toàn khi hai giao dịch cùng ghi công thức (review 15/12/2026): trigger chỉ thấy dòng đã
-- commit, nên hai giao dịch ghi A→B và B→A cùng lúc đều qua được. Khóa theo giao dịch một khóa chung
-- trước khi kiểm: giao dịch sau chờ giao dịch trước xong, rồi kiểm lại thấy dòng đã commit.
-- Ghi chú 00009: Down của nó thất bại (trong giao dịch, không hỏng dữ liệu) nếu đã có hàng nhiều nguyên liệu.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION product_recipes_no_cycle() RETURNS trigger AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('product_recipes_no_cycle'));
    IF EXISTS (
        WITH RECURSIVE down(id) AS (
            SELECT NEW.material_id
            UNION
            SELECT r.material_id FROM product_recipes r JOIN down d ON r.product_id = d.id
        )
        SELECT 1 FROM down WHERE id = NEW.product_id
    ) THEN
        RAISE EXCEPTION 'nguyên liệu % của hàng % thành vòng', NEW.material_id, NEW.product_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION product_recipes_no_cycle() RETURNS trigger AS $$
BEGIN
    IF EXISTS (
        WITH RECURSIVE down(id) AS (
            SELECT NEW.material_id
            UNION
            SELECT r.material_id FROM product_recipes r JOIN down d ON r.product_id = d.id
        )
        SELECT 1 FROM down WHERE id = NEW.product_id
    ) THEN
        RAISE EXCEPTION 'nguyên liệu % của hàng % thành vòng', NEW.material_id, NEW.product_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
