-- Dòng đơn chép câu quy đổi của đơn vị bán thay cho "số đơn vị cơ bản trong 1 đơn vị bán": "1 cây = 6 m"
-- cho 1 m = 1/6 cây, không lưu chính xác được dạng thập phân (anh Dũng chọn 18/12/2026;
-- specs/002-ban-hang-tai-quay/data-model.md sale_lines). Bảng còn trống khi đổi.

-- +goose Up
ALTER TABLE sale_lines DROP COLUMN base_qty_per_unit;
ALTER TABLE sale_lines
    ADD COLUMN unit_big_side TEXT CHECK (unit_big_side IN ('base', 'unit')),
    ADD COLUMN unit_factor   NUMERIC CHECK (unit_factor > 0),
    ADD CONSTRAINT sale_lines_conversion_check CHECK (
        (unit_big_side IS NULL) = (unit_factor IS NULL)
        AND (unit_big_side IS NULL) = (product_unit_id IS NULL));

-- +goose Down
-- Chỉ xuống được khi sale_lines còn trống: hệ số 1 điền vào không đúng cho đơn vị quy đổi.
ALTER TABLE sale_lines DROP CONSTRAINT sale_lines_conversion_check;
ALTER TABLE sale_lines DROP COLUMN unit_factor, DROP COLUMN unit_big_side;
ALTER TABLE sale_lines ADD COLUMN base_qty_per_unit NUMERIC NOT NULL DEFAULT 1 CHECK (base_qty_per_unit > 0);
ALTER TABLE sale_lines ALTER COLUMN base_qty_per_unit DROP DEFAULT;
