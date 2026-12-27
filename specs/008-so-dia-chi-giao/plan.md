# Kế hoạch: Sổ địa chỉ giao của khách

**Nhánh**: `feat/so-dia-chi` (từ `feat/tai-khoan`, 0.8.0 chưa phát hành) · **Đặc tả**: [spec.md](spec.md) · **Bản**: 0.9.0

## Tóm tắt

Thêm bảng `customer_addresses` (sổ địa chỉ giao). Gói `delivery` có các hàm đọc, thêm, sửa, xóa sổ và
`Remember` (đưa địa chỉ của đơn vào sổ, đánh dấu dùng). `PastAddresses` đọc từ sổ thay vì gom từ đơn cũ, nên các
chỗ đang gọi (màn bán hàng, Chờ giao, điền sẵn) giữ nguyên chỗ nối. Web đổi ô địa chỉ giao (khách có mã) thành ô bấm
mở **khung chọn địa chỉ** (popup: tìm, danh sách đủ chữ, + Thêm địa chỉ mới), thêm mục Địa chỉ giao ở khung chi tiết khách.

## Bối cảnh kỹ thuật

- Go + PostgreSQL + htmx như các bản trước; **không thêm thư viện**.
- Migration mới `00031_customer_addresses.sql` (00030 của 0.8.0 chưa phát hành nhưng không sửa thêm).
- So trùng: cột `addr_key` = chữ thường, gộp khoảng trắng (cùng luật `addrKey` hiện có), `UNIQUE (customer_id,
  addr_key)`; thêm dùng `INSERT … ON CONFLICT DO NOTHING` rồi đọc lại dòng (hai người thêm cùng lúc chỉ có một
  dòng, trường hợp biên 4).

## Kiểm theo constitution

- I đặc tả trước: bản vẽ 15 và spec duyệt 27/12/2026. II TDD: mỗi việc test trước. III số liệu thật:
  khách chỉ qua mã khách (KH…), địa chỉ trong test là địa chỉ giả.
- X quyền: thêm, sửa, xóa cần `sell`, kiểm ở máy chủ (FR-807). XIII thiết lập: giới hạn 100 dòng là
  luật của đặc tả, không phải số liệu cửa hàng.

## Thiết kế

### Dữ liệu (`00031_customer_addresses.sql`)

`customer_addresses (id, customer_id → customers ON DELETE CASCADE, address text ≤300, phone text ≤30, addr_key
text, created_at, created_by → users, used_at timestamptz NULL, used_code text NULL, UNIQUE (customer_id,
addr_key))`, chỉ mục `(customer_id, coalesce(used_at, created_at) DESC)`.

Chuyển dữ liệu (FR-809, câu chuyện 4): gom địa chỉ không trống từ `deliveries` của hóa đơn `completed` và
`bookings` trừ `no_take`, theo khách; mỗi `addr_key` lấy dòng mới nhất (địa chỉ, SĐT, lúc, mã đơn) làm `used_at`,
`used_code`, `created_at`; `created_by` = người lập đơn đó. Khách quá 100 địa chỉ thì giữ 100 dòng mới nhất.

### Gói `delivery` (file mới `book.go`)

| Hàm | Việc |
|---|---|
| `Book(ctx, c, custID, q string) ([]Address, error)` | sổ, mới trước theo `coalesce(used_at, created_at)`, lọc `addr_key LIKE %q%` (q đã chuẩn hóa), cả sổ; thêm dòng địa chỉ khách (`FromCustomer`) nếu chưa trùng; `PastAddresses` gọi `Book(…, "")`. |
| `AddAddress(ctx, c, actor, now, custID, addr, phone) (Address, bool, error)` | `auth.Require(sell)`; kiểm ô (`*InputError` "Ghi địa chỉ và số điện thoại người nhận", độ dài); quá 100 dòng thì `*InputError`; bool = đã có (trùng); ghi nhật ký khách khi thêm mới. |
| `UpdateAddress(ctx, c, actor, now, id, addr, phone) error` | như trên, trùng dòng khác thì `*InputError` "Địa chỉ này đã có trong sổ"; nhật ký từ → sang. |
| `DeleteAddress(ctx, c, actor, now, id) error` | xóa, nhật ký. |
| `Remember(ctx, tx, custID, addr, phone, at, code) error` | không kiểm quyền (gọi trong giao dịch đã kiểm): có thì cập nhật `phone`, `used_at`, `used_code` (chỉ khi mới hơn), chưa có thì thêm (bỏ qua nếu sổ đã đủ 100); khách nil, địa chỉ trống thì thôi. |
| `LastUsed(ctx, c, custID) (Address, bool, error)` | dòng có `used_at` mới nhất (điền sẵn, FR-804). |

Chỗ gọi `Remember`: `delivery.CreateForOrder` (hóa đơn có giao), `booking` lập đơn đặt (`book.go:110`),
`delivery` khung Sửa (`edit_info.go`, khi địa chỉ đổi). `sales.suggestShipping` đổi sang `LastUsed` (dòng vừa
thêm chưa dùng không đổi điền sẵn, FR-805).

Nhật ký: `audit.Customer`, trường `delivery_address` (nhãn "Địa chỉ giao"), chữ "địa chỉ · SĐT".

### Web

| Đường dẫn | Quyền | Việc |
|---|---|---|
| `GET /customers/{id}/addresses?q=` | sell | đã có; trả danh sách từ `Book` + dòng `+ Thêm địa chỉ mới` (`data-addr-add`). |
| `POST /customers/{id}/addresses` | sell | thêm; trả JSON `address`, `phone` (dòng cũ nếu trùng), `dup`, `message`; lỗi 422 lời báo chữ. Có `sec=1` (khung chi tiết khách): trả lại khung, lỗi 422 giữ chữ đã gõ. |
| `POST /customers/{id}/addresses/{aid}` | sell | sửa (khung chi tiết khách), trả lại khung chi tiết (mục Địa chỉ giao, nhật ký mới). |
| `POST /customers/{id}/addresses/{aid}/delete` | sell | xóa, trả lại khung chi tiết. |

- `sell.html` ô giao: khách có mã → nút `data-addr-box` hiện đủ địa chỉ (ô ẩn `address` giữ giá trị), bấm hoặc Enter mở (F2 là Nháp mới);
  khách lẻ → `textarea name=address`. Khung chọn là `<dialog id="addr-pick">` (như khung xem trước): ô tìm, danh sách
  `addr_list` (tải bằng `GET …/addresses?q=`, lọc khi gõ trễ 150 ms), phần thêm (textarea, SĐT, Lưu và chọn). Chọn
  xong gửi `POST /drafts/{id}/shipping` như hiện nay. JS dùng chung ở `static/addr_pick.js`.
- `customers.html` `cust_detail`: mục Địa chỉ giao sau Đơn còn nợ (bảng, Sửa tại chỗ, Xóa có hỏi, + Thêm).
- `deliveries.html` khung Sửa: thay ô gõ và hàng nút "Địa chỉ cũ:" bằng cùng ô bấm, khung chọn (`addr_pick.js`).

## Rủi ro

- Điền sẵn đổi nguồn (từ đơn sang sổ): test cũ `TestGH…` điền sẵn phải còn xanh; `LastUsed` giữ đúng "đơn giao gần
  nhất" vì mỗi đơn giao Hoàn thành gọi `Remember`.
- Đơn hủy: bản cũ bỏ địa chỉ của đơn hủy; sổ giữ dòng đã vào (người bán xóa được). Chấp nhận, ghi ở tasks.
