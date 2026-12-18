# Mô hình dữ liệu (Phase 1): Danh mục hàng hóa

**Đặc tả**: [spec.md](spec.md) | **Nghiên cứu**: [research.md](research.md)

Tên bảng, cột bằng tiếng Anh (CLAUDE.md). Mọi bảng có `id BIGSERIAL` làm khóa chính, trừ khi ghi
khác. `NUMERIC` không giới hạn độ chính xác (lưu đúng số người nhập). Không xóa cứng dữ liệu nghiệp
vụ (constitution IV).

## Danh sách chung (FR-030: do người có quyền sửa danh mục chỉnh)

### `categories` (Nhóm hàng, FR-002)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `parent_id` | BIGINT NULL → categories | NULL = nhóm cấp 1 |
| `name` | TEXT | Đã bỏ khoảng trắng đầu cuối |

- Duy nhất: (`parent_id`, `lower(name)`) trong cùng một cha.
- Không giới hạn số cấp (đặc tả: ít nhất 3). Lọc theo nhóm gồm mọi nhóm con: truy vấn đệ quy
  (`WITH RECURSIVE`); 100 nhóm nên không cần cột đường dẫn.
- Viết trong file mẫu nhập dạng đường dẫn `SẮT THÉP>>SẮT HỘP` (như KiotViet).

### `brands` (Thương hiệu, FR-003)

`name` TEXT, duy nhất theo `lower(name)`.

### `units` (Đơn vị tính, FR-006)

`name` TEXT, luôn **viết thường** (CHECK `name = lower(name)`; dịch vụ đổi sang viết thường trước
khi ghi), duy nhất. Sau công cụ chuyển đổi còn 23 đơn vị (tiêu chí 1.5): bao, bịch, bộ, chai, cuộn,
cái, cây, g, gói, hộp, kg, khối, lon, m, m2, mét, sợi, thùng, tuýp, tấm, tờ, viên, xấp ("mét" gộp
vào "m" bằng bảng sửa tay nếu chủ muốn).

### `attributes` (Tên thuộc tính, FR-010)

`name` TEXT, duy nhất theo `lower(name)` (ĐỘ DÀY, MÀU, CHIỀU DÀI…; file mẫu có 23).

## Hàng

### `products` (Hàng, FR-001)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `code` | TEXT | Mã hiện tại, **in hoa** (CHECK `code = upper(code)`); duy nhất xem `product_codes` |
| `name` | TEXT | Bắt buộc |
| `category_id` | BIGINT → categories | Bắt buộc |
| `brand_id` | BIGINT NULL → brands | |
| `base_unit_id` | BIGINT → units | Đơn vị cơ bản, bắt buộc |
| `weight_kg` | NUMERIC NULL | kg trên 1 đơn vị cơ bản (FR-013). NULL = chưa có; 0 trong file KiotViet thành NULL |
| `description` | TEXT NULL | Công cụ không chuyển (quyết định 12/12/2026) |
| ~~`image_urls`~~ | ~~TEXT[]~~ | Bỏ ở migration 00008 (sửa 14/12/2026): ảnh ở `product_images` |
| `family_id` | BIGINT NULL → product_families | Nhóm cùng loại (FR-009) |
| `attr_signature` | TEXT | Chuẩn hóa thuộc tính đã sắp xếp, để kiểm trùng trong nhóm cùng loại |
| `is_made_to_order` | BOOLEAN | Hàng đặt (FR-014) |
| `status` | TEXT | `active` / `discontinued` (FR-015) |
| `deleted_at`, `deleted_by` | TIMESTAMPTZ NULL, BIGINT NULL → users | Xóa mềm (FR-016) |
| `search_text` | TEXT | Tên + giá trị thuộc tính đã chuẩn hóa (research R8) |
| `created_at`, `created_by`, `updated_at`, `updated_by` | | |

- Duy nhất: (`family_id`, `attr_signature`) với hàng chưa xóa, khi `family_id` không NULL (FR-011).
- Hàng chế biến: có dòng trong `product_recipes` (không có cột cờ riêng, tránh hai nguồn lệch).

**Trạng thái**:

```text
active ⇄ discontinued          (ngừng / kinh doanh lại, FR-015)
active | discontinued → deleted (đặt deleted_at; chỉ khi không có chứng từ và không là nguyên liệu, FR-016, FR-017)
~~deleted → trạng thái trước khi xóa (khôi phục; phải đổi mã nếu mã đã có hàng khác dùng, tiêu chí 5.7)~~
deleted là trạng thái cuối (Sửa 16/12/2026 (anh Dũng chốt): 0.1.0 không khôi phục)
```

"Đã xóa" là `deleted_at` không NULL, độc lập với `status` (giữ trạng thái lúc xóa để xem lại; khôi phục, nếu bản sau làm, về đúng trạng thái cũ). Mọi
truy vấn cho người dùng thường lọc `deleted_at IS NULL`; chỉ trang "đã xóa" cho quản trị viên thì
không lọc.

Lịch sử mọi thao tác nằm ở `audit_log` (bên dưới); màn hình chỉ hiện bản mới nhất. Nút "quay lại giá
trị cũ" cho quản trị viên chưa làm ở 0.1.0 (anh Dũng chốt 13/12/2026), nhưng nhật ký được thiết kế
đủ để thêm sau mà không đổi bảng: xem "Chừa đường mở rộng".

### `product_families` (Nhóm hàng cùng loại, FR-009)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `code` | TEXT | Duy nhất, in hoa. Từ KiotViet: mã ở cột "Mã HH Liên quan" (vd `SH-13X26-9`) |
| `name`, `category_id`, `brand_id` | | Chung cho mọi hàng trong nhóm |

- Tên, nhóm, thương hiệu sửa ở nhóm cùng loại và áp cho mọi hàng trong nhóm trong cùng giao dịch,
  nhật ký ghi từng hàng (anh Dũng chốt 13/12/2026).
- Hàng vẫn giữ bản sao `name`, `category_id`, `brand_id` để tìm, lọc, xuất không phải nối bảng; dịch
  vụ giữ chúng khớp với nhóm.
- File mẫu: 65 nhóm, 840 hàng; 6 nhóm chỉ có 1 hàng.

### `images` (Ảnh trong kho, FR-038; migration 00008, sửa 14/12/2026)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `key` | TEXT PK | SHA-256 nội dung gốc, 64 ký tự hex; tệp `<key>/s.jpg`, `<key>/l.jpg` trong kho |
| `width`, `height` | INT | Kích thước bản `l` |
| `created_at` | TIMESTAMPTZ | |

- Ảnh trùng nội dung chỉ một dòng, một bộ tệp. Không xóa dòng, không xóa tệp (ảnh bỏ khỏi hàng vẫn
  giữ để nhật ký còn xem được).

### `product_images` (Ảnh của hàng, FR-001, FR-038)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `product_id` | BIGINT → products | |
| `position` | INT | Thứ tự, từ 1; ảnh 1 là ảnh hiện ở danh sách |
| `image_key` | TEXT → images | |
| `source_url` | TEXT NULL | Link gốc nếu chép từ ngoài (nhập file); NULL khi tải lên từ máy |
| `created_at`, `created_by` | | |

- Khóa chính (`product_id`, `position`); một hàng không có hai lần cùng một ảnh (`product_id`,
  `image_key` duy nhất).
- Nhập lại link đã có ở `source_url` thì dùng lại `image_key`, không tải lại.

### `product_attributes` (Thuộc tính của hàng, FR-010)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `product_id` | BIGINT → products | |
| `attribute_id` | BIGINT → attributes | |
| `value` | TEXT | Chữ tự do, vd `20x40mm` |
| `position` | INT | Giữ thứ tự như KiotViet để xuất ra giống |

- Khóa chính (`product_id`, `attribute_id`): một hàng không có hai giá trị cùng một thuộc tính.

### `product_units` (Đơn vị quy đổi, FR-005, FR-007)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `product_id` | BIGINT → products | |
| `unit_id` | BIGINT → units | Khác đơn vị cơ bản |
| `big_side` | TEXT | `base` hoặc `unit`: bên nào là "1" trong câu quy đổi |
| `factor` | NUMERIC | N > 0 |

Câu quy đổi: `big_side = base` → "1 [đơn vị cơ bản] = N [đơn vị này]";
`big_side = unit` → "1 [đơn vị này] = N [đơn vị cơ bản]".

| Ví dụ | Đơn vị cơ bản | Đơn vị | `big_side` | `factor` |
| --- | --- | --- | --- | --- |
| `SH-2X4-12` (tiêu chí 1.2) | cây | m | base | 6 |
| `GACH-8080-XO` (tiêu chí 1.3) | m2 | viên | unit | 0.64 |
| `QUE-HAN` (tiêu chí 1.6) | hộp | que | base | 140 |

- Duy nhất (`product_id`, `unit_id`).
- Không có mã riêng (anh Dũng chốt). Mã vạch riêng và mã KiotViet cũ của đơn vị nằm ở `barcodes`
  và `product_codes`.
- Trọng lượng của đơn vị quy đổi không lưu, tính từ `products.weight_kg` qua `internal/units`
  (FR-013).
- Mọi phép quy đổi đi qua `internal/units` bằng `big.Rat` (FR-008, research R6).

### `product_recipes` (Công thức chế biến, FR-012)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `product_id` | BIGINT → products | Hàng chế biến; ~~mỗi hàng tối đa một nguyên liệu~~ một hoặc nhiều dòng (sửa 15/12/2026) |
| `material_id` | BIGINT → products | Nguyên liệu |
| `material_qty` | NUMERIC | Số đơn vị cơ bản nguyên liệu cho 1 đơn vị cơ bản hàng chế biến, > 0 |

- Khóa chính (`product_id`, `material_id`): một nguyên liệu không ghi hai lần cho một hàng
  (migration 00009 đổi từ khóa `product_id`; công thức đang có giữ nguyên).
- `product_id <> material_id` (CHECK). ~~Nguyên liệu không được là hàng chế biến~~ Sửa 15/12/2026:
  nguyên liệu được là hàng chế biến, nhưng không thành vòng: kiểm ở dịch vụ trong giao dịch (tiêu chí
  4.5); trigger (thay trigger "một bước") đi ngược theo `product_recipes` để chặn cả khi sửa SQL tay.
- Thứ tự hiện: theo mã nguyên liệu. Nhật ký ghi cả công thức như một trường ("A × 1; B × 0,2").
- File mẫu: 213 hàng chế biến, vd `TON-HS-SV-4D` → `TON-HS-PHANG-4D`, 1.

### `product_codes` (Mã và mã cũ, FR-018)

Sổ đăng ký mọi mã dùng để tra một hàng.

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `code` | TEXT | In hoa (CHECK `code = upper(code)`) |
| `product_id` | BIGINT → products | |
| `product_unit_id` | BIGINT NULL → product_units | Có khi là mã KiotViet của một đơn vị (vd `SH-2X4-12-MET` → đơn vị m) |
| `kind` | TEXT | `current` (mã hiện tại), `former` (mã đã đổi), `kiotviet_unit` (mã đơn vị KiotViet) |
| `released_at` | TIMESTAMPTZ NULL | Đặt khi hàng bị xóa: mã được dùng lại (FR-016) |

- **Mã không phân biệt hoa thường, lưu in hoa** (anh Dũng chốt 13/12/2026): mọi mã người dùng gõ
  (thêm, sửa, tìm, nhập file) được đổi sang in hoa bằng **một hàm** (`catalog.NormalizeCode`) trước
  khi so hoặc ghi. `satD10-vas` lưu thành `SATD10-VAS`.
- Duy nhất `code` với các dòng `released_at IS NULL`: mã hiện tại, mã cũ và mã đơn vị của mọi hàng
  chưa xóa không trùng nhau (tiêu chí 4.1, 5.2).
- Đổi mã: dòng `current` cũ thành `former`, thêm dòng `current` mới, cập nhật `products.code`, trong
  một giao dịch. Dòng `former` không bao giờ được giải phóng khi hàng còn (mã cũ không cấp cho hàng
  khác).
- Xóa hàng: đặt `released_at` cho mọi mã của hàng (cả mã cũ, mã vạch; anh Dũng chốt 13/12/2026).
  ~~Khôi phục: bỏ `released_at`; nếu mã nào đã có hàng khác dùng thì từ chối, bắt đổi mã trước
  (tiêu chí 5.7).~~ Sửa 16/12/2026 (anh Dũng chốt): không khôi phục; mã giải phóng lúc xóa có `released_at` bằng
  `products.deleted_at`, để bản sau làm khôi phục biết dòng nào của lần xóa.
- Công thức của hàng đã xóa giữ nguyên trong `product_recipes` (để xem lại). Không thành vòng
  được qua hàng đã xóa: hàng đã xóa không chọn làm nguyên liệu được và nguyên liệu không xóa được,
  nên hàng đã xóa không có cạnh đi vào. Kiểm "là nguyên liệu" chỉ tính hàng chế biến chưa xóa. Lưu
  công thức khóa dòng nguyên liệu (FOR SHARE) để xóa nguyên liệu cùng lúc phải chờ rồi thấy hàng dùng nó.

### `barcodes` (Mã vạch, FR-001, FR-005)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `barcode` | TEXT | Giữ nguyên chữ (số 0 đầu không mất) |
| `product_id` | BIGINT → products | |
| `product_unit_id` | BIGINT NULL → product_units | Mã vạch riêng của đơn vị quy đổi |
| `released_at` | TIMESTAMPTZ NULL | Như `product_codes` |

- Duy nhất `barcode` với dòng chưa giải phóng. File mẫu: 122 mã vạch, 1 cái của đơn vị quy đổi.

## Tài khoản tối thiểu (0.1.0, đặc tả #2 mở rộng)

### `users`

`username` (duy nhất), `password_hash`, `role` (`owner` / `staff`), `active`, `created_at`.

### `sessions`

`token_hash` (khóa chính, lưu băm của token, không lưu token), `user_id`, `expires_at`,
`created_at`, `last_seen_at` (migration 00006, câu chuyện 6).

- Còn hiệu lực khi `last_seen_at > now() - 12 giờ` và `created_at > now() - 7 ngày` (FR-033).
  `expires_at` = `created_at` + 7 ngày. `last_seen_at` cập nhật khi đã cũ hơn 1 phút (không ghi mỗi
  lần bấm).
- Đổi mật khẩu, khóa tài khoản: xóa mọi phiên của tài khoản đó (tiêu chí 6.4).

### `login_events` (FR-031, FR-035)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `id` | BIGSERIAL | |
| `at` | TIMESTAMPTZ | |
| `username` | TEXT | Tên đã gõ, viết thường (có thể không phải tài khoản nào) |
| `user_id` | BIGINT NULL → users | Có khi tên đăng nhập đúng một tài khoản |
| `ip` | TEXT | Địa chỉ mạng của máy gõ |
| `result` | TEXT | `ok`, `bad_password` (sai mật khẩu, tên không có, tài khoản đã khóa), `locked_user` (cặp tên + địa chỉ đang khóa), `locked_account` (máy lạ bị chặn vì tài khoản đang bị dò; migration 00007). `locked_ip` có trong ràng buộc nhưng không dùng nữa (khóa theo địa chỉ bỏ 13/12/2026) |

- Chỉ thêm (trigger chặn UPDATE, DELETE, TRUNCATE như `audit_log`). Chỉ mục (`username`, `at`),
  (`ip`, `at`).
- Khóa tạm tính từ bảng này, không có cột trạng thái riêng: cặp (`username`, `ip`) bị khóa tới (lần
  sai thứ 5 trong chuỗi sai liên tiếp của cặp đó, 5 lần trong 15 phút) + 15 phút. Lần đúng của cặp đó
  đếm lại từ 0. Lần bị chặn không tính là lần sai, nên khóa không kéo dài mãi.
- Chặn máy lạ: tên đăng nhập có 10 lần `bad_password` trong 1 giờ (mọi địa chỉ, lần đúng không đếm
  lại) thì tới (lần sai thứ 10) + 1 giờ, máy không phải máy quen của tài khoản bị chặn.

### `trusted_devices` (máy quen, FR-031; migration 00007)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `device_hash` | BYTEA | Băm sha256 của mã máy (cookie `tt_device`, 32 byte ngẫu nhiên); không lưu mã gốc |
| `user_id` | BIGINT → users | |
| `created_at` | TIMESTAMPTZ | |
| `expires_at` | TIMESTAMPTZ | Lần đăng nhập đúng gần nhất + 1 năm |

- Khóa chính (`device_hash`, `user_id`): một máy có thể là máy quen của nhiều tài khoản (máy chung ở
  quầy), mỗi tài khoản tính riêng.
- Đổi mật khẩu, khóa tài khoản: xóa mọi dòng của tài khoản đó.
- Giữ mãi, không tự xóa (quyết định 13/12/2026).

### `user_list_prefs` (cách bày bảng danh sách theo tài khoản, T091; migration 00011)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `user_id` | BIGINT → users (xóa tài khoản thì xóa theo) | |
| `list_key` | TEXT | Danh sách nào: `products` (sau này `customers`, `orders`…) |
| `columns` | JSONB NULL | Các cột hiện theo thứ tự, mỗi cột `{"key": "brand", "width": 300}`; `width` bỏ trống là tự co. NULL = mặc định |
| `page_size` | INT NULL | 20, 50, 100 hoặc 0 (Tất cả); NULL = mặc định 20 |
| `updated_at` | TIMESTAMPTZ | |

- Khóa chính (`user_id`, `list_key`): mỗi người một cách bày cho mỗi danh sách (spec "Bảng danh sách
  hàng", đợt B).
- Danh sách cột chọn được khai báo một chỗ trong Go (khóa, tên, nhóm, mặc định, luôn hiện); cột thuộc
  tính có khóa `attr:<mã thuộc tính>`. Cột mã luôn hiện, đứng đầu, không lưu trong `columns`.
- Đọc cách bày đã lưu: cột không còn (vd thuộc tính đã bỏ) thì bỏ qua, không báo lỗi.

## Nhật ký và nhập file

### `audit_log` (FR-029, QT-02)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `at` | TIMESTAMPTZ | |
| `actor_id` | BIGINT → users | |
| `action` | TEXT | `create`, `update`, `discontinue`, `reactivate`, `delete`, `restore`, `change_code`, `import` |
| `entity_type` | TEXT | `product`, `product_unit`, `product_family`, `category`, `brand`, `unit`, `attribute`, `import_batch` |
| `entity_id` | BIGINT | |
| `field` | TEXT NULL | Tên trường đổi (NULL nếu thao tác cả bản ghi) |
| `old_value`, `new_value` | JSONB NULL | Giá trị máy đọc được kèm chữ hiển thị, vd `{"id": 12, "text": "SẮT HỘP"}`; trường thường: `{"value": "6", "text": "6"}` |
| `import_batch_id` | BIGINT NULL → import_batches | Thay đổi thuộc lần nhập nào |

- Ghi trong **cùng giao dịch** với thay đổi (constitution IV). Chỉ thêm, không sửa, không xóa.
- Đổi tên: tên cũ nằm ở `old_value` (tiêu chí 5.3). Trang lịch sử hiện phần `text`.
- `create`, `delete`, `restore` (`restore` chưa dùng ở 0.1.0): `new_value` / `old_value` chép **toàn bộ hàng** (mã, tên, nhóm,
  thương hiệu, đơn vị, quy đổi, thuộc tính, mã vạch, mã cũ, công thức, trạng thái), để dựng lại được
  hàng ở mọi thời điểm chỉ từ nhật ký.
- Mọi đường ghi (màn hình, nhập file, sửa chung nhóm cùng loại, tên tự tạo) đi qua một hàm ghi nhật
  ký của gói `audit`; test kiểm mỗi thao tác đều có dòng nhật ký.

### `import_batches` (Lần nhập file, tiêu chí 2.8)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| `created_by`, `created_at` | | Ai tải lên, lúc nào |
| `file_name` | TEXT | |
| `image_map` | JSONB | Kết quả chép ảnh ở bước xem trước: link → khóa ảnh hoặc lời báo lỗi; xác nhận dùng lại, không tải lại (migration 00008, FR-038) |
| `file_content` | BYTEA | Để xác nhận đọc lại đúng file đã xem trước |
| `status` | TEXT | `pending` → `confirmed` / `cancelled` |
| `skip_error_rows` | BOOLEAN | Người nhập chọn "bỏ qua các dòng lỗi" |
| `added`, `updated`, `unchanged`, `skipped` | INT | Kết quả khi xác nhận |
| `confirmed_at` | TIMESTAMPTZ NULL | |

## Kiểm "có chứng từ" (FR-017)

Đặc tả này chưa có chứng từ. Gói `catalog` khai báo một danh sách hàm kiểm
`UsageChecker(ctx, tx, productID) (inUse bool, reason string, err error)`. 0.1.0 có một hàm: "là nguyên liệu
của hàng chế biến". Mỗi đặc tả có chứng từ (#4 bán hàng, #7 nhập hàng, #11 hóa đơn cũ) thêm một
hàm kiểm của mình; dòng chứng từ còn có khóa ngoại tới `products` để cơ sở dữ liệu cũng chặn.

## Chừa đường mở rộng (constitution VI)

| Khái niệm | Nối vào đâu khi thêm | Dữ liệu cũ có phải sửa không |
| --- | --- | --- |
| Giá theo bảng giá (đặc tả #3) | Bảng mới `price_list_items` (`product_id`, `product_unit_id` NULL = đơn vị cơ bản, giá `BIGINT` đồng) | Không |
| Tồn kho (đặc tả #7) | Bảng chứng từ kho mới, dòng trỏ `product_id` + đơn vị; ~~hàng chế biến không giữ tồn~~ hàng chế biến có tồn, hết tồn thì trừ nguyên liệu theo `product_recipes`, làm sẵn thì phiếu chế biến (FR-012 sửa 15/12/2026); hàng đặt có tồn, hết tồn vẫn bán được (`is_made_to_order`, FR-014 sửa 15/12/2026) | Không |
| Lô hàng (GĐ2, KH-01) | Bảng `lots` (`product_id`, số lô, tông màu…); dòng chứng từ thêm `lot_id` NULL | Không |
| Phần dư sau khi cắt (GĐ2, SX-03) | Bảng `remnants` trỏ `product_id` hàng gốc + kích thước còn lại | Không |
| Hệ số hao (trước bản cho nhân viên, FR-012) | Thêm cột `waste_factor` vào `product_recipes` (mỗi nguyên liệu một hệ số), mặc định 0 | Không (cột mới có mặc định) |
| Hàng nguyên / lẻ (GĐ2, KH-07) | Thêm cột cờ vào `product_units` | Không |
| Vị trí kho, tồn tối thiểu (HH-10) | Bảng `product_stock_settings` (`product_id`) | Không |
| Công trình, người liên quan, chuyến giao (đặc tả #5, GĐ2) | Gắn vào chứng từ bán, không gắn vào hàng | Không đụng danh mục |
| Chứng từ giữ giá trị lúc lập (HH-08, constitution IV) | Dòng chứng từ chép `code`, `name`, tên đơn vị, quy đổi lúc lập, ngoài `product_id` | Không |
| Quay lại giá trị cũ (quản trị viên, khi cần) | Nút trên trang lịch sử: đọc `old_value` (id) rồi gọi hàm sửa sẵn có, kiểm luật như sửa thường, ghi nhật ký `revert` | Không (nhật ký đã lưu id và bản chụp đủ) |
| Phân quyền đầy đủ (đặc tả #2) | Thay `users.role` bằng chức vụ, bộ quyền; `auth.Can` đổi bên trong | Migration mới chuyển `owner` → chức vụ chủ |
