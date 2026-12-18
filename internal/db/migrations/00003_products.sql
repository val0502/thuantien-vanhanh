-- Hàng hóa (HH-01..08). data-model.md product_families, products, product_attributes,
-- product_units, product_recipes, product_codes, barcodes.

-- +goose Up
CREATE TABLE product_families (
    id          BIGSERIAL PRIMARY KEY,
    code        TEXT NOT NULL UNIQUE CHECK (code <> '' AND code = upper(btrim(code))),
    name        TEXT NOT NULL CHECK (name <> ''),
    category_id BIGINT NOT NULL REFERENCES categories (id),
    brand_id    BIGINT REFERENCES brands (id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE products (
    id               BIGSERIAL PRIMARY KEY,
    code             TEXT NOT NULL CHECK (code <> '' AND code = upper(btrim(code))),
    name             TEXT NOT NULL CHECK (name <> ''),
    category_id      BIGINT NOT NULL REFERENCES categories (id),
    brand_id         BIGINT REFERENCES brands (id),
    base_unit_id     BIGINT NOT NULL REFERENCES units (id),
    weight_kg        NUMERIC CHECK (weight_kg > 0), -- NULL = chưa có trọng lượng
    description      TEXT NOT NULL DEFAULT '',
    image_urls       TEXT[] NOT NULL DEFAULT '{}',
    family_id        BIGINT REFERENCES product_families (id),
    attr_signature   TEXT NOT NULL DEFAULT '',
    is_made_to_order BOOLEAN NOT NULL DEFAULT false,
    status           TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'discontinued')),
    deleted_at       TIMESTAMPTZ,
    deleted_by       BIGINT REFERENCES users (id),
    search_text      TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by       BIGINT REFERENCES users (id),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by       BIGINT REFERENCES users (id)
);
-- Mã hiện tại duy nhất giữa các hàng chưa xóa (sổ đầy đủ ở product_codes).
CREATE UNIQUE INDEX products_code_live_key ON products (code) WHERE deleted_at IS NULL;
-- FR-011: trong một nhóm cùng loại không có hai hàng trùng toàn bộ thuộc tính.
CREATE UNIQUE INDEX products_family_attrs_key ON products (family_id, attr_signature)
    WHERE family_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX products_category_idx ON products (category_id);
CREATE INDEX products_family_idx ON products (family_id);

CREATE TABLE product_attributes (
    product_id   BIGINT NOT NULL REFERENCES products (id),
    attribute_id BIGINT NOT NULL REFERENCES attributes (id),
    value        TEXT NOT NULL CHECK (value <> ''),
    position     INT NOT NULL DEFAULT 0,
    PRIMARY KEY (product_id, attribute_id)
);

CREATE TABLE product_units (
    id         BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products (id),
    unit_id    BIGINT NOT NULL REFERENCES units (id),
    big_side   TEXT NOT NULL CHECK (big_side IN ('base', 'unit')),
    factor     NUMERIC NOT NULL CHECK (factor > 0),
    position   INT NOT NULL DEFAULT 0,
    UNIQUE (product_id, unit_id)
);

-- +goose StatementBegin
CREATE FUNCTION product_units_not_base() RETURNS trigger AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM products WHERE id = NEW.product_id AND base_unit_id = NEW.unit_id) THEN
        RAISE EXCEPTION 'đơn vị quy đổi trùng đơn vị cơ bản của hàng %', NEW.product_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER product_units_not_base BEFORE INSERT OR UPDATE ON product_units
    FOR EACH ROW EXECUTE FUNCTION product_units_not_base();

-- Hàng chế biến một bước (FR-012): một nguyên liệu, không phải hàng chế biến, không là chính nó.
CREATE TABLE product_recipes (
    product_id   BIGINT PRIMARY KEY REFERENCES products (id),
    material_id  BIGINT NOT NULL REFERENCES products (id),
    material_qty NUMERIC NOT NULL CHECK (material_qty > 0),
    CHECK (product_id <> material_id)
);
CREATE INDEX product_recipes_material_idx ON product_recipes (material_id);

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

-- Sổ mọi mã dùng để tra một hàng (FR-018).
CREATE TABLE product_codes (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL CHECK (code <> '' AND code = upper(btrim(code))),
    product_id      BIGINT NOT NULL REFERENCES products (id),
    product_unit_id BIGINT REFERENCES product_units (id) ON DELETE SET NULL,
    kind            TEXT NOT NULL CHECK (kind IN ('current', 'former', 'kiotviet_unit')),
    released_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX product_codes_live_key ON product_codes (code) WHERE released_at IS NULL;
CREATE UNIQUE INDEX product_codes_one_current_key ON product_codes (product_id)
    WHERE kind = 'current' AND released_at IS NULL;
CREATE INDEX product_codes_product_idx ON product_codes (product_id);

CREATE TABLE barcodes (
    id              BIGSERIAL PRIMARY KEY,
    barcode         TEXT NOT NULL CHECK (barcode <> '' AND barcode = btrim(barcode)),
    product_id      BIGINT NOT NULL REFERENCES products (id),
    product_unit_id BIGINT REFERENCES product_units (id) ON DELETE SET NULL,
    released_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX barcodes_live_key ON barcodes (barcode) WHERE released_at IS NULL;
CREATE INDEX barcodes_product_idx ON barcodes (product_id);

-- +goose Down
DROP TABLE barcodes;
DROP TABLE product_codes;
DROP TABLE product_recipes;
DROP FUNCTION product_recipes_one_step();
DROP TABLE product_units;
DROP FUNCTION product_units_not_base();
DROP TABLE product_attributes;
DROP TABLE products;
DROP TABLE product_families;
