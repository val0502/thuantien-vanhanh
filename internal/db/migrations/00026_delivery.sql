-- Giao hàng một chuyến (specs/004-giao-hang/data-model.md): xe, người đi giao, ô giao trên nháp, thông tin giao
-- của đơn (bảng riêng vì hóa đơn không sửa, research R1), chuyến và các bước (R2), phụ, phiếu thu theo chuyến (R7).

-- +goose Up
CREATE TABLE vehicles (
    id     BIGSERIAL PRIMARY KEY,
    plate  TEXT NOT NULL CHECK (btrim(plate) <> '' AND char_length(plate) <= 20),
    name   TEXT NOT NULL DEFAULT '' CHECK (char_length(name) <= 60),
    active BOOLEAN NOT NULL DEFAULT true
);
-- Biển số trùng khi giống nhau sau khi bỏ khoảng trắng, không phân biệt hoa thường.
CREATE UNIQUE INDEX vehicles_plate_key ON vehicles (upper(regexp_replace(plate, '\s', '', 'g')));

CREATE TABLE couriers (
    id     BIGSERIAL PRIMARY KEY,
    name   TEXT NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 80),
    phone  TEXT NOT NULL DEFAULT '' CHECK (char_length(phone) <= 30),
    active BOOLEAN NOT NULL DEFAULT true
);

ALTER TABLE sale_drafts
    ADD COLUMN ship_method      TEXT NOT NULL DEFAULT 'pickup' CHECK (ship_method IN ('pickup', 'own', 'outside')),
    ADD COLUMN ship_address     TEXT NOT NULL DEFAULT '' CHECK (char_length(ship_address) <= 300),
    ADD COLUMN ship_receiver    TEXT NOT NULL DEFAULT '' CHECK (char_length(ship_receiver) <= 120),
    ADD COLUMN ship_phone       TEXT NOT NULL DEFAULT '' CHECK (char_length(ship_phone) <= 30),
    ADD COLUMN ship_date        DATE,
    ADD COLUMN ship_note        TEXT NOT NULL DEFAULT '' CHECK (char_length(ship_note) <= 300),
    ADD COLUMN ship_carrier     TEXT NOT NULL DEFAULT '' CHECK (char_length(ship_carrier) <= 120),
    ADD COLUMN ship_carrier_fee BIGINT CHECK (ship_carrier_fee >= 0);

CREATE TABLE deliveries (
    order_id   BIGINT PRIMARY KEY REFERENCES sale_orders (id),
    method     TEXT NOT NULL CHECK (method IN ('own', 'outside')),
    address    TEXT NOT NULL CHECK (btrim(address) <> '' AND char_length(address) <= 300),
    receiver   TEXT NOT NULL DEFAULT '' CHECK (char_length(receiver) <= 120),
    phone      TEXT NOT NULL CHECK (btrim(phone) <> '' AND char_length(phone) <= 30),
    ship_date  DATE NOT NULL,
    note       TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX deliveries_ship_date_idx ON deliveries (ship_date);

CREATE TABLE delivery_trips (
    id                 BIGSERIAL PRIMARY KEY,
    order_id           BIGINT NOT NULL UNIQUE REFERENCES deliveries (order_id), -- GĐ1 một chuyến (đặc tả #6 bỏ UNIQUE)
    step               TEXT NOT NULL DEFAULT 'waiting' CHECK (step IN ('waiting', 'prepared', 'on_road', 'delivered')),
    vehicle_id         BIGINT REFERENCES vehicles (id),
    driver_id          BIGINT REFERENCES couriers (id),
    carrier            TEXT NOT NULL DEFAULT '' CHECK (char_length(carrier) <= 120),
    carrier_fee        BIGINT CHECK (carrier_fee >= 0),
    prepared_at        TIMESTAMPTZ,
    prepared_by        BIGINT REFERENCES users (id),
    departed_at        TIMESTAMPTZ,
    departed_by        BIGINT REFERENCES users (id),
    arrived_at         TIMESTAMPTZ,
    arrived_by         BIGINT REFERENCES users (id),
    delivered_at       TIMESTAMPTZ,
    delivered_by       BIGINT REFERENCES users (id),
    delivered_backfill BOOLEAN NOT NULL DEFAULT false,
    signed_at          TIMESTAMPTZ,
    signed_by          BIGINT REFERENCES users (id),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((prepared_at IS NULL) = (prepared_by IS NULL)),
    CHECK ((departed_at IS NULL) = (departed_by IS NULL)),
    CHECK ((arrived_at IS NULL) = (arrived_by IS NULL)),
    CHECK ((delivered_at IS NULL) = (delivered_by IS NULL)),
    CHECK ((signed_at IS NULL) = (signed_by IS NULL)),
    -- Bước nào thì có lúc của bước đó và các bước trước; bước chưa tới thì trống. Đơn lùi ngày bấm thẳng Giao
    -- xong (nhập bù): ghi đủ các lúc bằng lúc bấm.
    CHECK ((prepared_at IS NOT NULL) = (step IN ('prepared', 'on_road', 'delivered'))),
    CHECK ((departed_at IS NOT NULL) = (step IN ('on_road', 'delivered'))),
    CHECK ((delivered_at IS NOT NULL) = (step = 'delivered')),
    CHECK (arrived_at IS NULL OR step IN ('on_road', 'delivered')),
    CHECK (signed_at IS NULL OR step = 'delivered')
);
CREATE INDEX delivery_trips_step_idx ON delivery_trips (step);
CREATE INDEX delivery_trips_vehicle_idx ON delivery_trips (vehicle_id);
CREATE INDEX delivery_trips_driver_idx ON delivery_trips (driver_id);

CREATE TABLE trip_helpers (
    trip_id    BIGINT NOT NULL REFERENCES delivery_trips (id),
    courier_id BIGINT NOT NULL REFERENCES couriers (id),
    PRIMARY KEY (trip_id, courier_id)
);
CREATE INDEX trip_helpers_courier_idx ON trip_helpers (courier_id);

ALTER TABLE receipts ADD COLUMN trip_id BIGINT REFERENCES delivery_trips (id);

ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer',
    'delivery', 'trip', 'vehicle', 'courier'));

-- +goose Down
-- Chỉ chạy được khi chưa có nhật ký giao hàng (máy phát triển).
ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer'));
ALTER TABLE receipts DROP COLUMN trip_id;
DROP TABLE trip_helpers;
DROP TABLE delivery_trips;
DROP TABLE deliveries;
ALTER TABLE sale_drafts
    DROP COLUMN ship_method, DROP COLUMN ship_address, DROP COLUMN ship_receiver, DROP COLUMN ship_phone,
    DROP COLUMN ship_date, DROP COLUMN ship_note, DROP COLUMN ship_carrier, DROP COLUMN ship_carrier_fee;
DROP TABLE couriers;
DROP TABLE vehicles;
