# Mô hình dữ liệu: 005 (migration `00028_bookings.sql`)

## bookings (đơn đặt)
id, code (BH……, UNIQUE, bộ đếm BH chung), created_at, created_by, customer_id (NULL = khách lẻ), price_list_id,
note, delivery info (method own/outside/pickup, address, phone, ship_date, note — như `deliveries`),
goods_total, discount_pct, discount_amount, charges_total, amount_due (tổng đơn đặt sau làm tròn),
status `open` | `done` | `no_take`, closed_at/by, close_reason, version (tăng mỗi lần đổi).
Nháp: `sale_drafts.booking_id` (UNIQUE) khi lưu đơn đặt; nháp sang `paid`.

## booking_lines
id, booking_id, position, product/unit snapshot như `sale_lines` (code, name, unit_name, unit_big_side, unit_factor; product_unit_id không khóa ngoại như 00018),
qty (đặt), unit_price, discount_pct, discount_per_unit, order_discount_share, amount, note.
`reduced_qty` (đã bớt, ≤ qty).

## line_pieces (đổi)
+ booking_line_id: quy cách của dòng đơn đặt; mỗi đoạn thuộc đúng một trong nháp, hóa đơn, đơn đặt.

## booking_charges — như `sale_charges` (đi vào hóa đơn phần đầu, R4).

## booking_reductions (bớt hàng chưa giao, Khách không lấy)
id, booking_id, created_at/by, reason (bắt buộc), kind `reduce` | `no_take`; dòng: booking_line_id, qty, amount.

## booking_payments
id, code (TN……, bộ đếm TN chung), booking_id, kind `in` | `refund`, method cash/transfer, amount > 0,
created_at/by, note. Trả trước lúc lưu là một dòng `in`.

## parts (phần giao = thẻ)
id, booking_id, col `order` | `prep` | `road` | `done` | `gone` (đã gộp/hủy, giữ lịch sử), ready_at/by,
run_id (NULL), sale_order_id (hóa đơn phần, có từ Xe đi / Khách đã lấy), delivered_at/by, signed_at/by,
created_at, version. Kiểm: `road`/`done` MUST có sale_order_id; `road` MUST có run_id (trừ hẹn lấy không có road).
## part_lines — part_id, booking_line_id, qty > 0. Tổng theo dòng qua mọi phần chưa `gone` = qty − reduced_qty (FR-305,
kiểm bằng test và hàm kiểm `booking_balance_ok`).

## runs (chuyến xe)
id, no (số chuyến hiển thị, tăng theo ngày), color (1..5), method own/outside, vehicle_id, driver_id, carrier,
carrier_fee (Xe thu), step `prep` | `road` | `done` | `broken`, departed_at/by, done_at/by, created_at/by, version.
## run_helpers — run_id, courier_id (như trip_helpers).

## sale_orders (đổi)
+ booking_id (NULL), part_no (NULL); code CHECK cho phép `^BH[0-9]{6,}(-[0-9]+)?$`; UNIQUE (booking_id, part_no).

## sale_order_balances (thay view, R3)
thêm `booking_applied`; `debt` trừ thêm. Thứ tự chia: hóa đơn phần chưa hủy của đơn đặt theo created_at, id.

## audit_log
entity_type thêm `booking`, `part`, `run`, `booking_payment`.

## Chuyển trạng thái phần
order → prep (tách/cả) · prep → order (lùi, bớt chọn) · prep(soạn xong, trên run prep) → road (Xe đi, ra hóa đơn) ·
road → done (Giao xong) · road → done + phần thiếu mới ở order (Giao thiếu, R2) · road → prep (Lùi chuyến, hủy
hóa đơn) · done → road (Lùi, trong ngày) · hẹn lấy: prep → done (Khách đã lấy, ra hóa đơn).
