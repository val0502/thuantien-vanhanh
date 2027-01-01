# Dữ liệu: Báo cáo (010, migration 00033)

## report_sales (bảng tính sẵn, chỉ trigger và report_rebuild ghi)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| id | BIGSERIAL | |
| day | DATE NOT NULL | ngày giờ Việt Nam của lúc bán (dòng bán) hoặc lúc trả (dòng trả) |
| order_id | BIGINT NOT NULL → sale_orders | đơn gốc (dòng trả cũng ghi đơn gốc) |
| sale_line_id | BIGINT NOT NULL → sale_lines | |
| return_line_id | BIGINT → return_lines | NULL = dòng bán; có = dòng trả |
| product_id | BIGINT NOT NULL → products | |
| category_id | BIGINT | nhóm hàng của món lúc tính (lọc nhóm) |
| customer_id | BIGINT | NULL = khách lẻ |
| contractor_id | BIGINT | NULL = không thầu |
| seller_id | BIGINT NOT NULL → users | người lập đơn gốc |
| base_qty | NUMERIC NOT NULL | số lượng quy về đơn vị cơ bản, âm với dòng trả |
| revenue | BIGINT NOT NULL | dòng bán: amount − order_discount_share; dòng trả: −return_lines.amount |
| cost | BIGINT | NULL = chưa có giá vốn; dòng trả: −(cost dòng gốc × qty trả ÷ qty bán), làm tròn đồng |

Ràng buộc: UNIQUE (sale_line_id, return_line_id) NULLS NOT DISTINCT; CHECK ((return_line_id IS NULL) = (revenue >= 0)).
Chỉ mục: (day), (day, product_id), (day, customer_id), (day, contractor_id), (order_id).

## report_charges

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| order_id | BIGINT → sale_orders | |
| return_id | BIGINT → sale_returns | NULL = của đơn; có = của phiếu trả; UNIQUE (order_id, return_id) |
| day, customer_id, contractor_id, seller_id | như report_sales | |
| amount | BIGINT NOT NULL CHECK (<> 0) | đơn: charges_total + rounding_adj; phiếu trả: fee_amount − rounding_adj + extra_rounding_adj |

## Hàm, trigger

- `report_refresh_order(p_order BIGINT)`: DELETE dòng của đơn ở hai bảng; nếu đơn `completed` thì INSERT lại dòng
  bán, dòng trả (mọi phiếu trả của đơn), dòng thu khác.
- Trigger FOR EACH ROW chạy ngay: `sale_lines`, `return_lines` AFTER INSERT thêm một dòng; `sale_orders` AFTER
  INSERT, `sale_returns` AFTER INSERT thêm dòng thu khác; `sale_orders` AFTER UPDATE OF status (hủy) xóa dòng đơn.
- `report_rebuild()`: xóa hết, gọi `report_refresh_order` cho mọi đơn. Lần chạy migration gọi một lần (dữ liệu có
  sẵn từ 0.2–0.10).

## Quyền

- `view_reports` ("Xem báo cáo"), nhóm "Báo cáo"; thêm vào role_perms của Giám đốc, Quản lý.

## Đọc lại (không đổi)

cash_entries, cash_categories (chi phí theo loại; loại `supplier`, `freight` không là chi phí; T7), other_receipts,
sale_order_balances và nợ nhà cung cấp (công nợ 009), product_stock (âm kho), deliveries/parts (chờ giao), bookings
(ship_date), stock_counts (chờ duyệt), cash_closings (đã chốt hôm qua chưa).
