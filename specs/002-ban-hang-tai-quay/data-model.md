# Mô hình dữ liệu: Bán hàng tại quầy

**Đặc tả**: [spec.md](spec.md) | **Nghiên cứu**: [research.md](research.md)

Tiếp theo specs/001-danh-muc-hang-hoa/data-model.md. Thêm bằng migration mới (không sửa 00001–00011):

- `00012_prices.sql`: `price_lists`, `price_list_items`, `products.allow_below_floor`.
- `00013_settings.sql`: `settings`, `doc_counters`.
- `00014_sales.sql`: `sale_orders`, `sale_lines`, `sale_charges`, `receipts`, `sale_returns`,
  `return_lines`, view `sale_order_balances`, `sale_drafts`, `sale_draft_lines`, `sale_draft_charges`.
- `00015_audit_sales.sql`: nới ràng buộc `audit_log.action`, `audit_log.entity_type` (dưới cùng).
- `00016_sales_guards.sql` (thêm sau review): nháp `paid`, `deleted` không sửa được (cả dòng, thu khác);
  không lập phiếu thu, phiếu trả cho đơn đã hủy; view `sale_order_balances` trả `bigint`.
- `00017_sale_line_conversion.sql` (anh Dũng chọn 18/12/2026): `sale_lines` bỏ `base_qty_per_unit`, thay
  bằng `unit_big_side`, `unit_factor` (chép câu quy đổi, xem `sale_lines`).
- `00018_sale_unit_no_fk.sql` (anh Dũng chọn 18/12/2026): bỏ khóa ngoại `sale_lines.product_unit_id`,
  `sale_draft_lines.product_unit_id` tới `product_units`, để bỏ đơn vị quy đổi đã bán vẫn được (tiêu chí
  1.8; spec.md "Quyết định khi lập đơn"). Cột giữ mã số đơn vị lúc bán, có thể trỏ tới đơn vị đã bỏ.

Quy ước như 001: tiền `BIGINT` đồng (constitution V); số lượng, hệ số `NUMERIC` (Go `big.Rat`);
thời gian `TIMESTAMPTZ`; người làm `BIGINT REFERENCES users`. Chứng từ không có cột `updated_*`: lưu
xong không sửa (FR-016); chỉ phần hủy được ghi thêm một lần.

## Giá

### `price_lists`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `code` | TEXT UNIQUE | `retail` (Giá lẻ). Giá thầu thêm sau: `contractor` |
| `name` | TEXT | "Giá lẻ" |

Migration thêm sẵn dòng `retail`.

### `price_list_items`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `price_list_id` | BIGINT → `price_lists` | |
| `product_id` | BIGINT → `products` | |
| `product_unit_id` | BIGINT NULL → `product_units` | NULL = đơn vị cơ bản |
| `price` | BIGINT NULL, ≥ 0 | NULL = chưa có giá (R2) |
| `floor_price` | BIGINT NULL, ≥ 0 | NULL = không giới hạn (FR-001) |

- Duy nhất: (`price_list_id`, `product_id`, `COALESCE(product_unit_id, 0)`).
- `CHECK (floor_price IS NULL OR price IS NULL OR floor_price <= price)` (tiêu chí 1.5); hàm Go báo lời
  tiếng Việt trước khi tới ràng buộc.
- Không có dòng = chưa có giá, không giá sàn.
- Xóa đơn vị quy đổi khỏi hàng (sửa hàng): xóa luôn dòng giá của đơn vị đó trong cùng giao dịch, nhật
  ký ghi giá cũ. Đơn đã lập không bị ảnh hưởng (dòng đơn chép giá).

### `products` (thêm cột)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `allow_below_floor` | BOOLEAN NOT NULL DEFAULT false | "Cho bán dưới giá sàn" (FR-002), áp mọi đơn vị |

Nhật ký sửa giá: `audit_log` `entity_type = 'product_unit_price'`, `entity_id` = `products.id`,
`field` = `price:<tên đơn vị>` hoặc `floor_price:<tên đơn vị>`, cũ/mới `{"value": 209000, "text":
"209.000"}`. Dấu bán dưới giá sàn: `entity_type = 'product'`, `field = 'allow_below_floor'`.

## Thiết lập, đánh số

### `settings`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `key` | TEXT PK | Tên thiết lập, bảng dưới |
| `value` | JSONB | |
| `updated_at` | TIMESTAMPTZ | |
| `updated_by` | BIGINT → `users` | |

Khóa và mặc định (FR-030; mặc định viết trong code `internal/settings`, chưa có dòng thì dùng mặc định):

| Khóa | Giá trị | Mặc định |
| --- | --- | --- |
| `sales.rounding_step` | số đồng: 1, 100, 500, 1000 | 1 (từ 21/12/2026; trước là 100) |
| `sales.rounding_mode` | `down`, `up`, `nearest` | `down` |
| `sales.staff_below_floor` | true/false | false |
| `sales.return_days` | số ngày ≥ 0 | 7 |
| `sales.return_fee_pct` | 0–100, tối đa 2 chữ số lẻ | 0 |
| `sales.return_who` | `owner` (chỉ chủ), `sellers` (mọi tài khoản bán hàng) | `owner` |
| `print.paper` | `A4`, `A5` | `A4` |
| `print.copies` | 1–3 (FR-053, 21/12/2026) | 2 |
| `sales.draft_keep_days` | số ngày ≥ 1 (FR-075, 21/12/2026) | 7 |
| `store.name`, `store.address`, `store.phone` | chữ | "Cửa hàng VLXD Thuận Tiến", "", "" |
| `bank.name`, `bank.account`, `bank.holder` | chữ | "", "", "" (chủ nhập ở Thiết lập; sửa 23/12/2026) |

Nhật ký: `entity_type = 'setting'`, `entity_id` = 1 (cố định), `field` = khóa.

### `doc_counters`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `prefix` | TEXT PK | `BH`, `TN`, `TR` |
| `last` | BIGINT NOT NULL DEFAULT 0 | Số đã dùng gần nhất (R6) |

Mã = tiền tố + `last` 6 chữ số (`BH000001`); quá 999.999 thì in đủ số (`BH1000000`).

## Đơn bán

### `sale_orders`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `code` | TEXT UNIQUE | `BH000001` (FR-015) |
| `created_at` | TIMESTAMPTZ | Thời gian bán |
| `seller_id` | BIGINT → `users` | Người lập (FR-018) |
| `customer_id` | BIGINT NULL | Đợt này luôn NULL = "Khách lẻ"; khóa ngoại tới bảng khách thêm ở đặc tả #5 |
| `price_list_id` | BIGINT → `price_lists` | Bảng giá đã dùng (FR-005) |
| `note` | TEXT | Ghi chú đơn |
| `goods_total` | BIGINT | Σ thành tiền dòng |
| `discount_pct` | NUMERIC NULL | Giảm đơn theo %, nếu nhập theo % |
| `discount_amount` | BIGINT ≥ 0, ≤ `goods_total` | Giảm đơn ra đồng |
| `charges_total` | BIGINT ≥ 0 | Σ thu khác |
| `rounding_step`, `rounding_mode` | INT, TEXT | Thiết lập lúc lưu (FR-031) |
| `rounding_adj` | BIGINT | Khách cần trả − (tiền hàng − giảm + thu khác); vd −67 |
| `amount_due` | BIGINT ≥ 0 | Khách cần trả |
| `paid_cash` | BIGINT ≥ 0 | Tiền mặt tính vào đơn (đã trừ tiền thối) |
| `paid_transfer` | BIGINT ≥ 0 | Chuyển khoản |
| `cash_given` | BIGINT ≥ 0 | Tiền mặt khách đưa |
| `change_given` | BIGINT ≥ 0 | Tiền thối = `cash_given − paid_cash` |
| `status` | TEXT | `completed`, `cancelled` |
| `cancelled_at`, `cancelled_by`, `cancel_reason` | NULL | Hủy (FR-044) |
| `cancel_refund`, `cancel_refund_method` | BIGINT NULL, TEXT NULL | Tiền phải hoàn khi hủy; `cash`, `transfer` |

Ràng buộc: `amount_due = goods_total − discount_amount + charges_total + rounding_adj`; `paid_cash +
paid_transfer <= amount_due` (nên chuyển khoản không vượt khách cần trả, tiêu chí 4.3); `cash_given >=
paid_cash`, `change_given = cash_given − paid_cash`; hủy thì đủ các cột hủy, `cancel_reason` không trống.
Hủy chỉ được khi đơn chưa có phiếu đổi trả (FR-044).

Migration 00020 (20/12/2026, đổi hàng theo hướng phiếu đổi trả gắn đơn cũ): bỏ `paid_return_credit`,
`return_credit_id` (và chỉ mục của 00019); chưa phát hành nên không có dữ liệu thật phải chuyển.

Trigger chặn `UPDATE` đơn trừ khi chỉ đổi các cột hủy, từ `completed` sang `cancelled` (FR-016,
SC-004); chặn `DELETE` mọi chứng từ bán hàng (constitution IV).

### `sale_lines`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `order_id` | BIGINT → `sale_orders` | Đơn gốc (cả dòng hàng mới của phiếu đổi trả) |
| `return_id` | BIGINT NULL → `sale_returns` | NULL: dòng của đơn; có: hàng mới lấy ở phiếu đổi trả này (FR-042, 00020) |
| `position` | INT | Thứ tự dòng trong đơn hoặc trong phiếu |
| `product_id` | BIGINT → `products` | |
| `product_unit_id` | BIGINT NULL | Mã số `product_units` lúc bán, không khóa ngoại (đơn vị có thể đã bỏ, 00018); NULL = đơn vị cơ bản |
| `product_code`, `product_name`, `unit_name` | TEXT | Chép lúc lập (FR-017) |
| `unit_big_side`, `unit_factor` | TEXT NULL, NUMERIC NULL > 0 | Câu quy đổi của đơn vị bán lúc lập, chép đúng như `product_units.big_side`, `factor` (vd `base`, 6 = "1 cây = 6 m"); cả hai NULL = đơn vị cơ bản. Đặc tả #7 tính số đơn vị cơ bản qua `internal/units` |
| `qty` | NUMERIC > 0, ≤ 3 chữ số lẻ | R4 |
| `list_price` | BIGINT NULL | Giá lẻ lúc bán (NULL: hàng chưa có giá) |
| `floor_price` | BIGINT NULL | Giá sàn lúc bán |
| `unit_price` | BIGINT ≥ 0 | Giá bán (sau giảm dòng) |
| `discount_pct` | NUMERIC NULL | Giảm dòng theo % nếu nhập theo % |
| `discount_per_unit` | BIGINT ≥ 0 | Giảm trên đơn giá, = `list_price − unit_price` khi có giá lẻ |
| `amount` | BIGINT | `money.Round(qty × unit_price)` (FR-012) |
| `order_discount_share` | BIGINT ≥ 0 | Phần giảm đơn chia cho dòng (R5); dòng của phiếu đổi trả luôn 0 |
| `below_floor` | BOOLEAN | "Bán dưới giá sàn" (FR-021) |
| `note` | TEXT | Ghi chú dòng |

Vì sao chép câu quy đổi, không lưu một số "đơn vị cơ bản trong 1 đơn vị bán": "1 cây = 6 m" cho 1 m =
1/6 cây, không viết hết được dạng thập phân; làm tròn thì tồn lệch (constitution V). Câu quy đổi luôn
chính xác, giống cách danh mục lưu (anh Dũng chọn 18/12/2026).

Cùng hàng, cùng đơn vị hai lần: hai dòng (trường hợp biên). Giá vốn (đặc tả #7), lô (GĐ2) sau này là
cột hoặc bảng mới gắn `sale_lines.id`.

### `sale_charges`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `order_id` | BIGINT → `sale_orders` | |
| `name` | TEXT ≠ '' | Vd "Phụ xe" (không dùng "Phí giao", mau-in.md) |
| `amount` | BIGINT > 0 | |

## Đơn nháp (câu chuyện 10)

Nháp không phải chứng từ: sửa, xóa dòng thoải mái, không ghi nhật ký từng lần sửa (FR-070). Chỉ ghi
nhật ký khi xóa nháp và khi thanh toán (đơn bán có nhật ký `create`).

### `sale_drafts`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | Hiện là "Nháp #12" |
| `created_by` | BIGINT → `users` | Người lập; người lập và chủ được sửa, xóa (FR-074) |
| `created_at`, `updated_at` | TIMESTAMPTZ | |
| `note` | TEXT | Ghi chú đơn |
| `discount_pct` | NUMERIC NULL | Giảm đơn % |
| `discount_amount` | BIGINT NULL | Giảm đơn đồng (một trong hai) |
| `status` | TEXT | `open`, `paid`, `deleted` |
| `order_id` | BIGINT NULL UNIQUE → `sale_orders` | Hóa đơn tạo ra khi thanh toán (FR-073); UNIQUE nên một nháp tối đa một hóa đơn |
| `deleted_at`, `deleted_by` | NULL | Xóa nháp (giữ dòng, không xóa cứng) |

`CHECK ((status = 'paid') = (order_id IS NOT NULL))`. Nháp `paid`, `deleted` không sửa được (hàm Go
khóa nháp `FOR UPDATE` và kiểm `status = 'open'`).

### `sale_draft_lines`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `draft_id` | BIGINT → `sale_drafts` | |
| `position` | INT | |
| `product_id`, `product_unit_id` | như `sale_lines` | |
| `qty` | NUMERIC | Như data-model.md `sale_lines.qty` |
| `list_price` | BIGINT NULL | Giá lẻ lúc thêm (FR-071), không đổi theo giá mới |
| `unit_price` | BIGINT NULL | Giá bán nhập tay; NULL = giá lẻ trừ giảm |
| `discount_pct`, `discount_per_unit` | như `sale_lines` | |
| `note` | TEXT | |

Dòng nháp được xóa cứng khi người lập bỏ dòng (nháp chưa là chứng từ). Không chép mã, tên hàng: lúc
thanh toán đọc từ danh mục rồi chép vào `sale_lines` (FR-017).

### `sale_draft_charges`

Như `sale_charges`, gắn `draft_id`; xóa cứng được khi sửa nháp.

### Tài khoản `he_thong` (00021)

Người làm của việc máy tự làm (nhật ký cần người làm): dòng `users` tên `he_thong`, `active = false`, mật
khẩu băm `!` nên không đăng nhập được. Dùng cho xóa nháp hết hạn (FR-075): `sale_drafts.deleted_by` và
nhật ký "Hệ thống xóa nháp hết hạn".

### `line_pieces` (quy cách, 00022, FR-083)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `draft_line_id` | BIGINT NULL → `sale_draft_lines` ON DELETE CASCADE | Đoạn của dòng nháp |
| `sale_line_id` | BIGINT NULL → `sale_lines` | Đoạn của dòng hóa đơn hoặc hàng mới của phiếu đổi trả |
| `position` | INT | Thứ tự đoạn |
| `kind` | TEXT | `len` (dài × số tấm), `area` (dài × rộng × số tấm), `vol` (dài × rộng × cao × số), `text` (chữ × số lượng) |
| `length_m`, `width_m`, `height_m` | NUMERIC NULL > 0, ≤ 3 chữ số lẻ | Theo `kind` |
| `count` | NUMERIC > 0 | Số tấm, số lượng (`text` cho số lẻ) |
| `label` | TEXT NULL | Chữ quy cách khi `kind = 'text'` |

`CHECK` đúng một trong `draft_line_id`, `sale_line_id`. Số lượng dòng = Σ (tích kích thước × `count`),
làm tròn 3 chữ số lẻ; với `text` = Σ `count`. Thanh toán chép đoạn của dòng nháp sang dòng hóa đơn; đoạn
của `sale_lines` không sửa, không xóa (trigger như dòng đơn). Phiếu cắt GĐ2 (SX-01) đọc bảng này.

Kiểu đoạn suy từ tên đơn vị của dòng (`mét` → `len`, `m2` → `area`, `khối` → `vol`, còn lại `text`),
luật đặt ở một hàm trong `internal/units` để anh Dũng đổi được sau ("Còn để mở" của đặc tả).

## Thu tiền

### `receipts` (phiếu thu nợ)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `code` | TEXT UNIQUE | `TN000001` |
| `order_id` | BIGINT → `sale_orders` | Đúng một đơn (FR-027) |
| `method` | TEXT | `cash`, `transfer` |
| `amount` | BIGINT > 0 | ≤ còn nợ lúc lập (kiểm sau khi khóa đơn, R7) |
| `created_at`, `created_by` | | Người thu |

Khoản trả lúc bán nằm ngay trên `sale_orders` (mỗi đơn một lần trả lúc bán), không tạo phiếu thu.

## Trả hàng

### `sale_returns` (phiếu đổi trả)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `code` | TEXT UNIQUE | `TR000001` |
| `order_id` | BIGINT → `sale_orders` | Đơn gốc (FR-040) |
| `created_at`, `created_by` | | Ngày đổi |
| `goods_amount` | BIGINT | Σ tiền trả các dòng (R5) |
| `rounding_adj` | BIGINT ≤ 0 | Phần chặn: tổng tiền hàng trả không vượt (khách cần trả − thu khác) của đơn gốc + Σ tiền hàng mới của các phiếu (FR-041; trước 00020 là làm tròn) |
| `fee_pct` | NUMERIC | Phí trả hàng % lúc lập |
| `fee_amount` | BIGINT ≥ 0 | |
| `refund_total` | BIGINT ≥ 0 | Tiền trả = `goods_amount + rounding_adj − fee_amount` |
| `new_goods_total` | BIGINT ≥ 0 | Σ thành tiền dòng hàng mới (`sale_lines.return_id` = phiếu này); 0 khi chỉ trả (00020) |
| `extra_due` | BIGINT ≥ 0 | Khách trả thêm = làm tròn(`new_goods_total − refund_total`) khi dương, ngược lại 0 (00020) |
| `extra_rounding_step`, `extra_rounding_mode`, `extra_rounding_adj` | | Thiết lập làm tròn lúc lập, phần làm tròn (00020) |
| `paid_cash`, `paid_transfer` | BIGINT ≥ 0 | Khách trả thêm lúc lập; `paid_cash + paid_transfer ≤ extra_due` (00020) |
| `cash_given`, `change_given` | BIGINT ≥ 0 | Như đơn (FR-025) (00020) |
| `applied_to_debt` | BIGINT ≥ 0 | Số hoàn trừ vào nợ đơn gốc (trước tiên, FR-042) |
| `refund_cash`, `refund_transfer` | BIGINT ≥ 0 | Hoàn khách |
| `late` | BOOLEAN | Có dòng trả quá số ngày được trả |
| `reason` | TEXT | Bắt buộc khi `late` (FR-043) |

Chênh = `new_goods_total − refund_total`. Chênh > 0: `extra_due = chênh + extra_rounding_adj`, không
có hoàn (`applied_to_debt = refund_cash = refund_transfer = 0`). Chênh ≤ 0: `extra_due = 0`, không có
khách trả thêm, `applied_to_debt + refund_cash + refund_transfer = −chênh`. Bỏ `credit_amount` (00020).
Phiếu không sửa, không xóa (trigger như đơn).

### `return_lines`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL PK | |
| `return_id` | BIGINT → `sale_returns` | |
| `sale_line_id` | BIGINT → `sale_lines` | Dòng của đơn gốc hoặc hàng mới của phiếu đổi trả trước, cùng đơn gốc |
| `qty` | NUMERIC > 0 | Σ đã trả của dòng ≤ `sale_lines.qty` (kiểm sau khi khóa đơn) |
| `amount` | BIGINT | Tiền trả dòng (R5) |

Tồn (đặc tả #7) cộng lại theo `return_lines.qty` quy về đơn vị cơ bản bằng câu quy đổi của dòng đơn gốc.

## View `sale_order_balances`

Cho mỗi đơn: `order_id`, `amount_due`, `paid_at_sale` (= tiền mặt + chuyển khoản), `receipts_total`,
`exchange_unpaid` (Σ `extra_due − paid_cash − paid_transfer` của phiếu đổi trả), `returns_to_debt` (Σ
`applied_to_debt`), `debt` = `amount_due − paid_at_sale − receipts_total + exchange_unpaid −
returns_to_debt` (FR-026). Đơn hủy: `debt = 0`. Danh sách đơn còn nợ là `debt > 0` (FR-028, SC-005).

Số hoàn không trừ nợ quá số còn nợ: hàm lập phiếu tính `applied_to_debt = min(−chênh, debt)`.

Ngày bán của dòng (hạn trả, FR-043): `sale_orders.created_at` khi `return_id` NULL, ngược lại
`sale_returns.created_at` của phiếu đó.

## Nhật ký

`00015_audit_sales.sql` thay hai ràng buộc `CHECK` (thêm giá trị, không bỏ giá trị cũ):

- `action`: thêm `cancel`.
- `entity_type`: thêm `product_unit_price`, `setting`, `sale_order`, `receipt`, `sale_return`,
  `sale_draft`.

| Việc | `action` | `entity_type` | Giá trị mới |
| --- | --- | --- | --- |
| Thanh toán nháp (lưu đơn) | `create` | `sale_order` | Bản chụp đơn: mã, nháp gốc, tổng, khoản trả, số dòng |
| Xóa nháp | `delete` | `sale_draft` | Tổng, số dòng |
| Phiếu thu | `create` | `receipt` | Mã, đơn, hình thức, số tiền |
| Phiếu trả | `create` | `sale_return` | Mã, đơn gốc, dòng, tiền, cách hoàn, lý do |
| Hủy đơn | `cancel` | `sale_order` | Lý do, tiền phải hoàn, hình thức |
| Sửa giá, giá sàn | `update` | `product_unit_price` | Giá cũ, mới |
| Dấu bán dưới giá sàn | `update` | `product` | true/false |
| Đổi thiết lập | `update` | `setting` | Giá trị cũ, mới |

## Chừa đường mở rộng (constitution VI)

| Khái niệm | Nối vào đâu khi thêm | Đổi dữ liệu cũ? |
| --- | --- | --- |
| Khách, khách còn nợ (đặc tả #5) | Bảng khách; khóa ngoại `sale_orders.customer_id` (đã có cột, NULL = khách lẻ); cột `customer_id` mới trên `sale_drafts` | Không |
| Báo giá (BH-05, GĐ2) | Cột mã `BG`, hạn giữ giá trên `sale_drafts` (hoặc bảng báo giá trỏ tới nháp) | Không |
| Công trình, người liên quan, thông tin giao (đặc tả #5, #6) | Cột/bảng mới gắn `sale_orders.id` | Không |
| Giá thầu, bảng giá khác | Dòng mới `price_lists` + `price_list_items` | Không (đơn cũ ghi `price_list_id`) |
| Tồn kho (đặc tả #7) | Tính từ `sale_lines.qty` quy về đơn vị cơ bản bằng `unit_big_side`, `unit_factor` (`internal/units`), trừ `return_lines` | Không |
| Giá vốn, lãi (đặc tả #7) | Cột mới trên `sale_lines` hoặc bảng giá vốn theo dòng | Không |
| Lô hàng, phần dư sau cắt (GĐ2) | Bảng gắn `sale_lines.id` (dòng bán lấy từ lô nào, phần dư nào) | Không |
| Chuyến giao (đặc tả #6) | Bảng chuyến, dòng giao gắn `sale_lines.id` | Không |
| Đơn đặt, cọc, giao nhiều đợt (đặc tả #6) | Dựa trên `sale_orders`, `receipts` | Không |
| Sổ quỹ (đặc tả #9) | Tổng hợp tiền mặt, chuyển khoản của `sale_orders`, `receipts`, `sale_returns`, hủy đơn | Không |
| Nhập hóa đơn KiotViet cũ (đặc tả #11) | Đơn có mã `HD…` giữ mã gốc; `doc_counters` không dùng `HD` | Không |
| Phân quyền theo chức vụ (đặc tả #2) | Thay phần trong `auth.Can`; tên quyền giữ nguyên | Không |
