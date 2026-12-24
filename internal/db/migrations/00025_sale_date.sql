-- Chọn ngày bán để nhập đơn ngày cũ (specs/003-khach-hang câu chuyện 9, plan mục "Chọn ngày bán").
-- sale_orders.created_at vẫn là lúc bán; đơn lùi ngày có created_at = 23:59 ngày đã chọn và entered_at = lúc
-- nhập thật. entered_at trống = đơn thường (nhập lúc bán). Nháp giữ ngày đã chọn; trống = hôm nay.

-- +goose Up
ALTER TABLE sale_drafts ADD COLUMN sale_date DATE;
ALTER TABLE sale_orders
    ADD COLUMN entered_at TIMESTAMPTZ,
    ADD CONSTRAINT sale_orders_entered_after_sale CHECK (entered_at > created_at);
CREATE INDEX sale_orders_backdated_idx ON sale_orders (created_at) WHERE entered_at IS NOT NULL;

-- +goose Down
DROP INDEX sale_orders_backdated_idx;
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_entered_after_sale, DROP COLUMN entered_at;
ALTER TABLE sale_drafts DROP COLUMN sale_date;
