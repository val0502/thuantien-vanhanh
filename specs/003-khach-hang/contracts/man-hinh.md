# Hợp đồng: địa chỉ (route) của khách hàng, thầu, bước xem trước

Như 002: thiếu quyền `403`, không ghi gì; lỗi dữ liệu `422` kèm mảnh báo lỗi tiếng Việt; chưa đăng nhập về
`/login`. Quyền: research.md R9. Giao diện: bản vẽ 8.

| Phương thức, địa chỉ | Quyền | Việc | Tiêu chí |
| --- | --- | --- | --- |
| `GET /customers/search?q=&thau=1` | sell | Danh sách chọn cho ô Khách / ô Thầu (`thau=1`: chỉ người là thầu): tối đa 20 dòng (mã, tên, điện thoại, địa chỉ, còn nợ), dòng cuối "+ Khách mới" / "+ Thầu mới" | 1.4, 1.5, 2.2, 2.6 |
| `GET /customers/new?ten=&thau=1` | sell | Mảnh khung Khách mới; chữ đã gõ điền vào Tên, hoặc Điện thoại nếu là số từ 6 chữ số | 2.4 |
| `POST /customers` | sell | Tạo khách: `name`, `phone`, `address`, `is_contractor`, `confirm_phone=1`. Số điện thoại trùng mà chưa có `confirm_phone`: `422` kèm lời nhắc "Số này đã có ở KH…" và nút Vẫn lưu. Được: `201` kèm mảnh khách vừa tạo | 1.1–1.3, 1.6 |
| `GET /customers?q=&no=1&page=` | sell | Trang Khách hàng (bản vẽ 8 tab B); `no=1`: lọc còn nợ | 4.1 |
| `GET /contractors?q=&page=` | sell | Trang Thầu (tab C) | 5.1 |
| `GET /customers/{id}` | sell | `HX-Request`: mảnh khung chi tiết (thông tin, đơn còn nợ, đơn đã dẫn nếu là thầu, nhật ký). Không: `303` về `/customers?xem={id}` | 4.2, 5.2, 8.1 |
| `POST /customers/{id}` | sell | Sửa `name`, `phone`, `address`, `is_contractor` (luật trùng số như tạo) | 8.1 |
| `POST /customers/{id}/delete` | manage_customers | Xóa khách chưa có đơn, nháp; đã có: `422` "Khách đã có đơn, không xóa được" | 8.2, 8.3 |
| `POST /customers/{id}/receipts/plan` | sell | Tính "Sẽ trừ: BH… X · BH… Y" cho `amount`, `order` (lặp); không ghi | 4.3, 4.4 |
| `POST /customers/{id}/receipts` | sell | Thu nợ theo khách: `amount`, `method`, `order` (lặp, trống = cũ trước). Mỗi đơn được trừ một phiếu TN | 4.3–4.5 |
| `GET /customers/import`, `POST /customers/import` | manage_customers | Trang nhập file danh sách khách KiotViet; POST nhận file, báo lỗi từng dòng hoặc số khách đã nhập | 6.1–6.6 |
| `POST /drafts/{id}/customer` | sell (người lập hoặc chủ) | Đặt khách của nháp: `customer` (id, trống = khách lẻ). Ô Thầu tự điền (R8). Trả mảnh cột phải | 2.1, 2.5, 2.7, 2.8 |
| `POST /drafts/{id}/contractor` | như trên | Đặt thầu: `contractor` (id, trống = không thầu); trùng khách của đơn: `422` "Thầu trùng khách của đơn" | 2.6, 2.7 |
| `POST /drafts/{id}/preview` | như trên | Khung hóa đơn xem trước cho `cash`, `transfer`: giữ mã BH lần đầu, tính thử, QR, `revision`. Khách lẻ trả thiếu: khung không có Hoàn thành, kèm lời báo 3.6 | 3.1–3.3, 3.6 |
| `POST /drafts/{id}/pay` | như trên | **Thay đổi**: thêm `revision`. Khác revision hiện tại: `409` kèm khung xem trước vẽ lại, "Nháp vừa đổi, xem lại". Khách lẻ trả thiếu: `422`. Không gửi `revision` (gọi cũ): thanh toán như 002 | 3.4, 3.8, FR-104 |
| `GET /sales?cust=…` | sell | (đã có trong 002) ô Khách, cột Khách hiện ra (9.12 hết ẩn); `cust` tìm theo mã, tên, số điện thoại của khách trên đơn | 4.6 |

## Màn hình bán hàng (sell.js)

- **F4**: tới ô Khách. Ô Khách, ô Thầu: gõ → danh sách chọn; ↑↓, Enter lấy, Esc đóng; ✕ bỏ chọn.
- **F9 / nút Thanh toán**: mở khung xem trước (thay luật 11.32 hai lần F9). Trong khung: **Enter / F9** =
  Hoàn thành, **Esc / bấm ra ngoài** = Hủy, con trỏ về ô tiền.
- Tên tab nháp: có khách thì tên khách, khách lẻ "Nháp <số>" (đặc tả 002 dòng tên tab, "đặc tả #5").

## Trang in

Hóa đơn, phiếu đổi trả: dòng Khách: `<mã> <tên> · <điện thoại> · <địa chỉ>` từ bản chép trên đơn; khách lẻ
"Khách lẻ". Không in thầu (câu chuyện 7).

## Thanh menu

Thêm "Khách hàng", "Thầu" sau "Đơn hàng" (bản vẽ 8). Thứ tự khai báo một chỗ (giao-dien.md mục Thanh menu);
sửa giao-dien.md trước code.
