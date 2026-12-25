# Mô hình dữ liệu: Giao hàng (migration `00026_delivery.sql`)

## vehicles
| Cột | Kiểu | Luật |
| --- | --- | --- |
| id | BIGSERIAL | |
| plate | TEXT | bắt buộc, không trùng (so không phân biệt hoa thường, bỏ khoảng trắng) |
| name | TEXT | để trống được ("xe tải nhỏ") |
| active | BOOLEAN | mặc định true |

## couriers (người đi giao)
| id | BIGSERIAL | |
| --- | --- | --- |
| name | TEXT | bắt buộc, ≤ 80 ký tự |
| phone | TEXT | để trống được |
| active | BOOLEAN | mặc định true |

Xóa xe, người: chỉ khi chưa có chuyến nào (khóa ngoại chặn; FR-209).

## sale_drafts (thêm cột)
`ship_method` TEXT `pickup|own|outside` mặc định `pickup`; `ship_address`, `ship_receiver`, `ship_phone`,
`ship_note`, `ship_carrier` TEXT mặc định ''; `ship_date` DATE NULL (NULL = ngày bán); `ship_carrier_fee`
BIGINT NULL ≥ 0. Đổi về `pickup` không xóa các ô (tiêu chí 1.8).

## deliveries (một đơn có giao)
| Cột | Kiểu | Luật |
| --- | --- | --- |
| order_id | BIGINT PK → sale_orders | |
| method | TEXT | `own` hoặc `outside` |
| address | TEXT | bắt buộc, ≤ 300 |
| receiver | TEXT | để trống được |
| phone | TEXT | bắt buộc, ≤ 30 |
| ship_date | DATE | bắt buộc |
| note | TEXT | |
| updated_at | TIMESTAMPTZ | |

## delivery_trips
| Cột | Kiểu | Luật |
| --- | --- | --- |
| id | BIGSERIAL | |
| order_id | BIGINT → deliveries, UNIQUE (GĐ1) | |
| step | TEXT | `waiting`, `prepared`, `on_road`, `delivered` |
| vehicle_id, driver_id | BIGINT NULL → vehicles, couriers | Xe nhà: bắt buộc trước `on_road` |
| carrier | TEXT | Xe ngoài: bắt buộc trước `on_road` |
| carrier_fee | BIGINT NULL ≥ 0 | Xe thu; nội bộ, sửa được cả sau `delivered` |
| prepared_at/by, departed_at/by, arrived_at/by, delivered_at/by, signed_at/by | TIMESTAMPTZ, BIGINT → users | cột của bước chưa tới là NULL |
| delivered_backfill | BOOLEAN | đơn lùi ngày bấm thẳng Giao xong ("nhập bù") |
| updated_at | TIMESTAMPTZ | phiên bản cho trang Chờ giao (R3) |

CHECK: bước nào thì có đủ lúc/ai của bước đó và các bước trước (trừ `arrived`, không bắt buộc).

## trip_helpers
`trip_id` → delivery_trips, `courier_id` → couriers, PK (trip_id, courier_id); trùng tài xế bị chặn ở gói
`delivery` (FR-206).

## receipts (thêm cột)
`trip_id` BIGINT NULL → delivery_trips (phiếu thu lập từ trang Chờ giao, R7).

## Nhật ký
`audit_log` với `entity_type` mới: `delivery` (sửa thông tin giao), `trip` (bước, lùi, gán, Xe thu, liên ký),
`vehicle`, `courier`.

## Chuyển bước
`waiting → prepared → on_road → delivered`; `arrived` ghi thêm khi `on_road`; lùi một bước được ở mọi bước;
đơn hủy: chuyến giữ nguyên, rời trang Chờ giao (lọc `status = 'completed'`).
