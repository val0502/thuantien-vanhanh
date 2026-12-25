-- Giá lẻ, giá sàn theo đơn vị (specs/002-ban-hang-tai-quay/data-model.md price_lists, price_list_items,
-- products.allow_below_floor; FR-001, FR-002, HH-05 giá tay).

-- +goose Up
CREATE TABLE price_lists (
    id   BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE CHECK (code <> ''),
    name TEXT NOT NULL CHECK (name <> '')
);
INSERT INTO price_lists (code, name) VALUES ('retail', 'Giá lẻ');

CREATE TABLE price_list_items (
    id              BIGSERIAL PRIMARY KEY,
    price_list_id   BIGINT NOT NULL REFERENCES price_lists (id),
    product_id      BIGINT NOT NULL REFERENCES products (id),
    product_unit_id BIGINT REFERENCES product_units (id), -- NULL = đơn vị cơ bản
    price           BIGINT CHECK (price >= 0),            -- NULL = chưa có giá
    floor_price     BIGINT CHECK (floor_price >= 0),      -- NULL = không giới hạn
    CHECK (floor_price IS NULL OR price IS NULL OR floor_price <= price)
);
CREATE UNIQUE INDEX price_list_items_key
    ON price_list_items (price_list_id, product_id, COALESCE(product_unit_id, 0));
CREATE INDEX price_list_items_product_idx ON price_list_items (product_id);

ALTER TABLE products ADD COLUMN allow_below_floor BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE products DROP COLUMN allow_below_floor;
DROP TABLE price_list_items;
DROP TABLE price_lists;
