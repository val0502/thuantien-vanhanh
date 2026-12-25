-- Giao hàng phần thêm 2 (specs/004-giao-hang câu chuyện 7, 9; plan.md "Phần thêm 2"): người đi giao chọn lúc bán
-- (lưu trên nháp), Khách lấy · Hẹn lấy (nháp 'later', thông tin giao 'pickup': không cần địa chỉ, số điện thoại).
-- Chuyến hẹn lấy dùng lại các bước sẵn có: Khách đã lấy là 'delivered' (lúc xe đi = lúc lấy).

-- +goose Up
ALTER TABLE sale_drafts
    ADD COLUMN ship_vehicle_id BIGINT REFERENCES vehicles (id),
    ADD COLUMN ship_driver_id  BIGINT REFERENCES couriers (id),
    ADD COLUMN ship_helpers    BIGINT[] NOT NULL DEFAULT '{}';
ALTER TABLE sale_drafts DROP CONSTRAINT sale_drafts_ship_method_check;
ALTER TABLE sale_drafts ADD CONSTRAINT sale_drafts_ship_method_check CHECK (ship_method IN ('pickup', 'later', 'own', 'outside'));

ALTER TABLE deliveries DROP CONSTRAINT deliveries_method_check;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_address_check;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_phone_check;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_method_check CHECK (method IN ('own', 'outside', 'pickup'));
ALTER TABLE deliveries ADD CONSTRAINT deliveries_address_check CHECK (char_length(address) <= 300
    AND (method = 'pickup' OR btrim(address) <> ''));
ALTER TABLE deliveries ADD CONSTRAINT deliveries_phone_check CHECK (char_length(phone) <= 30
    AND (method = 'pickup' OR btrim(phone) <> ''));

-- +goose Down
ALTER TABLE deliveries DROP CONSTRAINT deliveries_method_check;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_address_check;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_phone_check;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_method_check CHECK (method IN ('own', 'outside'));
ALTER TABLE deliveries ADD CONSTRAINT deliveries_address_check CHECK (btrim(address) <> '' AND char_length(address) <= 300);
ALTER TABLE deliveries ADD CONSTRAINT deliveries_phone_check CHECK (btrim(phone) <> '' AND char_length(phone) <= 30);
ALTER TABLE sale_drafts DROP CONSTRAINT sale_drafts_ship_method_check;
UPDATE sale_drafts SET ship_method = 'pickup' WHERE ship_method = 'later';
ALTER TABLE sale_drafts ADD CONSTRAINT sale_drafts_ship_method_check CHECK (ship_method IN ('pickup', 'own', 'outside'));
ALTER TABLE sale_drafts DROP COLUMN ship_vehicle_id, DROP COLUMN ship_driver_id, DROP COLUMN ship_helpers;
