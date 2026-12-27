# Mô hình dữ liệu: đặc tả 006 (migration 00029_inventory.sql)

Số gõ (`qty`) `NUMERIC` bội 0,001; số quy về đơn vị cơ bản (tồn, sổ, `base_qty`) `NUMERIC` không làm tròn (quy đổi
`unit_big_side`/`unit_factor` như `sale_lines` từ 00017: 1 cây = 6 m thì 1 m = 1/6 cây, để 6 lần 1 m = đúng 1 cây),
hiện 3 chữ số; tiền `BIGINT` đồng; giá vốn đơn vị `NUMERIC(18,4)`. Phiếu nhập là `purchases` (tên `receipts` đã là
phiếu thu từ đặc tả 002).

## suppliers

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| id | BIGSERIAL | PK |
| code | TEXT | UNIQUE, `NCC` + 6 số, cấp bằng dãy chung `nextCode` |
| name | TEXT | NOT NULL, ≠ '' |
| phone, address, note | TEXT | NOT NULL DEFAULT '' |
| created_at, created_by | | NOT NULL |

## product_stock

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| product_id | BIGINT | PK, FK products |
| qty | NUMERIC | NOT NULL DEFAULT 0; được âm |
| avg_cost | NUMERIC(18,4) | NULL = chưa có giá vốn; ≥ 0 |
| counted_on | DATE | NULL = chưa kiểm |

Hàng chế biến không có dòng ở đây (FR-405: trừ nguyên liệu).

## stock_moves (chỉ thêm, không sửa, không xóa: trigger như `sales_doc_immutable`)

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| id | BIGSERIAL | PK |
| product_id | BIGINT | FK |
| kind | TEXT | `purchase`, `purchase_cancel`, `sale`, `sale_cancel`, `return`, `count` |
| qty | NUMERIC | ≠ 0 (dương nhập, âm xuất) |
| qty_after | NUMERIC | tồn sau dòng này |
| unit_cost | NUMERIC(18,4) | giá vốn đơn vị của dòng (nhập: vốn lần nhập; xuất: avg lúc xuất); NULL = chưa có |
| avg_before, qty_before | | chỉ dòng `purchase` (để hủy, đề xuất 17) |
| purchase_line_id / sale_line_id / return_line_id / count_line_id | BIGINT | đúng một cột khác NULL theo kind |
| at, actor_id | | NOT NULL |

Kiểm tự động (FR-407): `product_stock.qty = Σ stock_moves.qty` theo hàng.

## purchases

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| id, code | | code `PN` + 6 số, UNIQUE |
| supplier_id | BIGINT | FK, NOT NULL |
| received_on | DATE | NOT NULL |
| supplier_invoice | TEXT | DEFAULT '' |
| freight_mode | TEXT | `kg` \| `total` |
| freight_per_kg, freight_total | BIGINT | ≥ 0; `freight_total` là tiền xe cả phiếu (theo kg thì = round(giá × tổng kg)) |
| goods_total | BIGINT | = Σ dòng.amount |
| status | TEXT | `done` \| `cancelled` |
| cancel_reason, cancelled_at, cancelled_by | | khi hủy |
| created_at, created_by | | |

## purchase_lines

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| id, purchase_id, position | | UNIQUE (purchase_id, position) |
| product_id | BIGINT | không phải hàng chế biến (kiểm ở code) |
| product_unit_id | BIGINT | NULL = đơn vị cơ bản |
| unit_name, unit_big_side, unit_factor | | chép lúc lưu như `sale_lines` (00017) |
| qty | NUMERIC | > 0, bội 0,001 |
| base_qty | NUMERIC | = qty quy về đơn vị cơ bản (như `bookedBase` của 005) |
| kg | NUMERIC | ≥ 0; NULL khi không có kg và tiền xe 0 |
| kg_edited | BOOLEAN | true = người gõ, false = theo barem |
| amount | BIGINT | ≥ 0 |
| freight_share | BIGINT | ≥ 0; Σ = purchases.freight_total (FR-403) |
| unit_cost | NUMERIC(18,4) | (amount + freight_share) / base_qty |

## payouts (phiếu chi)

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| id, code | | `PC` + 6 số |
| kind | TEXT | `supplier` \| `freight` |
| supplier_id | BIGINT | NOT NULL khi `supplier` |
| purchase_id | BIGINT | NOT NULL khi `freight` (phiếu nhập có tiền xe) |
| payee | TEXT | người nhận (tiền xe), DEFAULT '' |
| amount | BIGINT | > 0 |
| method | TEXT | `cash` \| `transfer` |
| note | TEXT | |
| created_at, created_by | | |

## payout_allocations

`payout_id`, `purchase_id`, `amount > 0`; Σ theo payout = payouts.amount (kind supplier). Nợ phiếu nhập =
goods_total − Σ allocations (FR-408). Phiếu nhập đã hủy không nhận phiếu chi.

## stock_counts, stock_count_lines

- `stock_counts`: id, code `KK` + 6 số, scope (TEXT mô tả: "Nhóm Sắt" hoặc "Hàng chọn"), status `open` \| `waiting`
  \| `approved`, created_by/at, sent_at, approved_by/at. Bỏ phiếu `open` = xóa phiếu (chưa đổi tồn).
- `stock_count_lines`: id, count_id, product_id (UNIQUE trong phiếu), qty NULL (chưa đếm), unit (`product_unit_id`
  hoặc `kg`), base_qty, estimate BOOLEAN, system_qty (tồn máy lúc nhập số đếm), reason TEXT (một trong 6 lý do
  của đặc tả 5.4; bắt buộc khi base_qty ≠ system_qty).
- Một hàng không ở hai phiếu `open`/`waiting` (FR-412): kiểm trong giao dịch, khóa `product_stock` hàng đó.

## Sửa bảng cũ

- `sale_lines.cost BIGINT NULL`: giá vốn cả dòng lúc xuất (NULL = chưa có giá vốn hoặc hóa đơn trước 0.7.0).
- `product_recipes.material_qty` đã có (đặc tả 001): là **hệ số**; giao diện đổi nhãn, mặc định 1.
