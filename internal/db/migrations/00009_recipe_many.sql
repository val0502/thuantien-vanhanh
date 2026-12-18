-- Hàng chế biến nhiều nguyên liệu, nhiều bước (FR-012 sửa 15/12/2026; data-model.md product_recipes).
-- Khóa chính (product_id, material_id): một hàng nhiều nguyên liệu, không ghi một nguyên liệu hai lần.
-- Bỏ luật "một bước"; thay bằng chặn vòng (hàng không được làm, trực tiếp hay qua nhiều bước, từ chính nó).
-- Công thức đang có giữ nguyên.

-- +goose Up
DROP TRIGGER product_recipes_one_step ON product_recipes;
DROP FUNCTION product_recipes_one_step();

ALTER TABLE product_recipes DROP CONSTRAINT product_recipes_pkey;
ALTER TABLE product_recipes ADD PRIMARY KEY (product_id, material_id);

-- +goose StatementBegin
CREATE FUNCTION product_recipes_no_cycle() RETURNS trigger AS $$
BEGIN
    -- Đi từ nguyên liệu mới xuống các nguyên liệu của nó; gặp lại hàng chế biến là vòng.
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
CREATE TRIGGER product_recipes_no_cycle BEFORE INSERT OR UPDATE ON product_recipes
    FOR EACH ROW EXECUTE FUNCTION product_recipes_no_cycle();

-- +goose Down
DROP TRIGGER product_recipes_no_cycle ON product_recipes;
DROP FUNCTION product_recipes_no_cycle();
ALTER TABLE product_recipes DROP CONSTRAINT product_recipes_pkey;
ALTER TABLE product_recipes ADD PRIMARY KEY (product_id);

-- +goose StatementBegin
CREATE FUNCTION product_recipes_one_step() RETURNS trigger AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM product_recipes WHERE product_id = NEW.material_id) THEN
        RAISE EXCEPTION 'nguyên liệu % là hàng chế biến', NEW.material_id
            USING ERRCODE = 'check_violation';
    END IF;
    IF EXISTS (SELECT 1 FROM product_recipes WHERE material_id = NEW.product_id) THEN
        RAISE EXCEPTION 'hàng % đang là nguyên liệu, không thành hàng chế biến được', NEW.product_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER product_recipes_one_step BEFORE INSERT OR UPDATE ON product_recipes
    FOR EACH ROW EXECUTE FUNCTION product_recipes_one_step();
