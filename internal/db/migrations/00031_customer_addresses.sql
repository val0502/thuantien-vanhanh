-- Sổ địa chỉ giao của khách (specs/008-so-dia-chi-giao, FR-801, FR-809).
-- addr_key so trùng: chữ thường, gộp khoảng trắng (như delivery.addrKey); một nguồn so trùng ở cơ sở dữ liệu.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION addr_key(s TEXT) RETURNS TEXT AS $$
    SELECT lower(regexp_replace(btrim(s), '\s+', ' ', 'g'))
$$ LANGUAGE sql IMMUTABLE STRICT;
-- +goose StatementEnd

CREATE TABLE customer_addresses (
    id          BIGSERIAL PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES customers (id) ON DELETE CASCADE,
    address     TEXT NOT NULL CHECK (btrim(address) <> '' AND char_length(address) <= 300),
    phone       TEXT NOT NULL DEFAULT '' CHECK (char_length(phone) <= 30),
    addr_key    TEXT GENERATED ALWAYS AS (addr_key(address)) STORED,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  BIGINT NOT NULL REFERENCES users (id),
    used_at     TIMESTAMPTZ,
    used_code   TEXT,
    CHECK ((used_at IS NULL) = (used_code IS NULL)),
    UNIQUE (customer_id, addr_key)
);
CREATE INDEX customer_addresses_recent_idx ON customer_addresses (customer_id, (coalesce(used_at, created_at)) DESC);

-- Chuyển các địa chỉ đã giao (câu chuyện 4): hóa đơn giao đã hoàn thành, đơn đặt trừ Khách không lấy; mỗi địa chỉ
-- lấy lần mới nhất; mỗi khách tối đa 100 địa chỉ mới nhất.
INSERT INTO customer_addresses (customer_id, address, phone, created_at, created_by, used_at, used_code)
SELECT customer_id, address, phone, at, by, at, code FROM (
    SELECT *, row_number() OVER (PARTITION BY customer_id ORDER BY at DESC, code DESC) AS n FROM (
        SELECT DISTINCT ON (customer_id, addr_key(address)) customer_id, regexp_replace(btrim(address), '\s+', ' ', 'g') AS address,
            left(btrim(phone), 30) AS phone, at, by, code
        FROM (
            SELECT o.customer_id, g.address, g.phone, o.created_at AS at, o.seller_id AS by, o.code
            FROM deliveries g JOIN sale_orders o ON o.id = g.order_id
            WHERE o.customer_id IS NOT NULL AND o.status = 'completed' AND btrim(g.address) <> ''
            UNION ALL
            SELECT b.customer_id, b.ship_address, b.ship_phone, b.created_at, b.created_by, b.code FROM bookings b
            WHERE b.customer_id IS NOT NULL AND b.status <> 'no_take' AND btrim(b.ship_address) <> ''
        ) src
        ORDER BY customer_id, addr_key(address), at DESC, code DESC
    ) uniq
) ranked
WHERE n <= 100;

-- +goose Down
DROP TABLE customer_addresses;
DROP FUNCTION addr_key(TEXT);
