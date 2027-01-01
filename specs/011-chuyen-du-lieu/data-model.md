# Mô hình dữ liệu: đặc tả 011 (migration 00034)

## sale_orders (thêm cột)

| Cột | Kiểu | Luật |
|-----|------|------|
| source | TEXT NOT NULL DEFAULT 'app' | IN ('app', 'kiotviet') |
| seller_name | TEXT | đơn kiotviet: tên người bán theo file (chữ, không nối nhân viên); app: NULL |
| price_list_name | TEXT | đơn kiotviet: tên bảng giá theo file; app: NULL |
| edited_from_id | BIGINT REFERENCES sale_orders | đơn `.NN`: đơn gốc (T2); chỉ đơn kiotviet |
| legacy_import_id | BIGINT REFERENCES legacy_imports | lần nhập đã ghi đơn; chỉ đơn kiotviet |

Đổi ràng buộc:

- `seller_id`, `price_list_id` bỏ NOT NULL; CHECK `source = 'kiotviet' OR (seller_id IS NOT NULL AND price_list_id IS NOT NULL)`.
- Mã: CHECK `(source = 'app' AND code ~ '^BH[0-9]{6,}$') OR (source = 'kiotviet' AND code ~ '^HDO?[0-9]{6,}(\.[0-9]{2})?$')`.
- `sale_orders_paid_check`: `source = 'kiotviet' OR paid_cash + paid_transfer <= amount_due`.
- CHECK `source = 'kiotviet' OR (edited_from_id IS NULL AND legacy_import_id IS NULL AND seller_name IS NULL)`.

Đơn kiotviet: `rounding_step` 1, `rounding_mode` 'nearest', `rounding_adj` = cần trả − (tiền hàng − giảm + thu
khác) (KiotViet có khi lệch vài đồng; công cụ báo nếu lệch quá 1.000 đ). `cash_given` = `paid_cash`. Đơn hủy:
`cancelled_by` = người nhập, `cancel_reason` 'Hủy trên KiotViet', `cancel_refund` 0, `cancelled_at` = thời gian bán.

## sale_lines

Không thêm cột. Đơn kiotviet: `list_price`, `floor_price` NULL; `cost` = giá vốn bình quân của món lúc nhập ×
số đơn vị cơ bản (T12), NULL khi món chưa có giá vốn.

## legacy_imports

| Cột | Kiểu | Luật |
|-----|------|------|
| id | BIGSERIAL PK | |
| created_at | TIMESTAMPTZ NOT NULL | |
| created_by | BIGINT NOT NULL REFERENCES users | |
| file_name | TEXT NOT NULL | |
| orders_added, orders_same, orders_diff | INT NOT NULL | số đơn thêm, giống, khác |
| expenses_added, returns_added, costs_set | INT NOT NULL | |

## legacy_diffs

| Cột | Kiểu | Luật |
|-----|------|------|
| id | BIGSERIAL PK | |
| import_id | BIGINT NOT NULL REFERENCES legacy_imports | |
| order_id | BIGINT NOT NULL REFERENCES sale_orders | |
| what | TEXT NOT NULL | IN ('status', 'paid', 'lines') |
| old_value, new_value | TEXT NOT NULL | hiện cho người xem (vd "đã trả 0 → 500.000") |

## legacy_expenses (phiếu chi cũ, T6)

| Cột | Kiểu | Luật |
|-----|------|------|
| id | BIGSERIAL PK | |
| code | TEXT NOT NULL UNIQUE | mã phiếu KiotViet |
| at | TIMESTAMPTZ NOT NULL | |
| category | TEXT NOT NULL | loại thu chi theo KiotViet (Xăng/Dầu, Chi phí nhân công…) |
| amount | BIGINT NOT NULL | > 0 |
| note | TEXT NOT NULL DEFAULT '' | không ghi tên người nhận (file chỉ đọc loại, số, ghi chú đã lọc) |
| import_id | BIGINT NOT NULL REFERENCES legacy_imports | |

Báo cáo chi phí (đặc tả 010) cộng thêm `legacy_expenses` theo `category` (dòng loại có nhãn "(KiotViet)").

## legacy_returns (phiếu trả hàng cũ, T6)

| Cột | Kiểu | Luật |
|-----|------|------|
| id | BIGSERIAL PK | |
| code | TEXT NOT NULL UNIQUE | |
| at | TIMESTAMPTZ NOT NULL | |
| customer_id | BIGINT REFERENCES customers | |
| product_code, unit_name | TEXT NOT NULL | |
| qty | NUMERIC NOT NULL | > 0 |
| amount | BIGINT NOT NULL | ≥ 0, tiền trả khách |
| import_id | BIGINT NOT NULL REFERENCES legacy_imports | |

Không đổi tồn, không vào quỹ, không vào nợ (đã hoàn tiền, nợ tính lại đã khớp).

## purchases (thêm cột)

| Cột | Kiểu | Luật |
|-----|------|------|
| opening | BOOLEAN NOT NULL DEFAULT false | nợ đầu kỳ NCC (T7): không dòng hàng, `goods_total` = số nợ, tiền xe 0 |

Mỗi NCC tối đa một phiếu `opening` chưa hủy (chỉ mục UNIQUE một phần). Mã chung bộ đếm PN.

## settings

`cutover.date` (YYYY-MM-DD): ngày chốt chuyển. Hóa đơn cũ phải có thời gian (giờ Việt Nam) trước ngày này. Sửa
được khi chưa có đơn app nào có `created_at` từ ngày đó.

## customers

Không đổi cột. `phone` lưu dạng đã chuẩn (`0` + 9 số) cho khách tạo, sửa từ bản này; khách cũ giữ như cũ tới
khi sửa. Luật trùng so `phone_digits` (đã có) sau khi chuẩn hóa.
