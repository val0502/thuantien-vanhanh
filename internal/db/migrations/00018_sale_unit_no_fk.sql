-- Bỏ đơn vị quy đổi đã có trên đơn bán, nháp vẫn được (tiêu chí 1.8; anh Dũng chọn 18/12/2026, tạm thời,
-- xem specs/002-ban-hang-tai-quay/spec.md "Quyết định khi lập đơn"). Dòng đơn đã chép tên đơn vị, câu quy
-- đổi; product_unit_id chỉ giữ mã số đơn vị lúc bán, có thể trỏ tới đơn vị đã bỏ.

-- +goose Up
ALTER TABLE sale_lines DROP CONSTRAINT sale_lines_product_unit_id_fkey;
ALTER TABLE sale_draft_lines DROP CONSTRAINT sale_draft_lines_product_unit_id_fkey;

-- +goose Down
-- Lên lại chỉ được khi mọi mã số đơn vị còn trong product_units.
ALTER TABLE sale_draft_lines ADD CONSTRAINT sale_draft_lines_product_unit_id_fkey
    FOREIGN KEY (product_unit_id) REFERENCES product_units (id);
ALTER TABLE sale_lines ADD CONSTRAINT sale_lines_product_unit_id_fkey
    FOREIGN KEY (product_unit_id) REFERENCES product_units (id);
