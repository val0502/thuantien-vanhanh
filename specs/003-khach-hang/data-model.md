# Mô hình dữ liệu: Khách hàng, thầu

Migration mới `00024_customers.sql` (không sửa migration đã có). Tiền BIGINT đồng như 002.

## customers (mới)

| Cột | Kiểu | Luật |
| --- | --- | --- |
| id | BIGSERIAL PK | |
| code | TEXT NOT NULL UNIQUE | không trống, không khoảng trắng (`code ~ '^\S+$'`); máy cấp `KH` + 6 chữ số (R2); không đổi |
| name | TEXT NOT NULL | `btrim(name) <> ''`, tối đa 120 ký tự |
| phone | TEXT NOT NULL DEFAULT '' | tối đa 30 ký tự; cho trùng (quyết định 5) |
| name_fold | TEXT GENERATED ALWAYS AS (' ' \|\| vn_fold(name)) STORED | tìm tên theo đầu từ, không dấu (R3) |
| phone_digits | TEXT GENERATED ALWAYS AS (regexp_replace(phone, '\D', '', 'g')) STORED | dùng để tìm (R3) |
| address | TEXT NOT NULL DEFAULT '' | tối đa 300 ký tự |
| is_contractor | BOOLEAN NOT NULL DEFAULT false | |
| created_at | TIMESTAMPTZ NOT NULL | nhập file: ngày tạo theo file |
| created_by | BIGINT NOT NULL REFERENCES users | nhập file: người nhập |

Xóa khách (chỉ chủ, khách chưa có đơn, chưa có nháp): xóa hẳn dòng; nhật ký giữ bản chép (R10). Khóa
ngoại từ đơn, nháp chặn xóa khách đã có đơn ở cơ sở dữ liệu (8.2).

## doc_counters

Thêm dòng `('KH', 0)`. Nhập file đặt `last` = số lớn nhất của các mã `KH` + chữ số (R2).

## sale_orders (thêm cột)

| Cột | Kiểu | Luật |
| --- | --- | --- |
| customer_id | (đã có) | thêm `REFERENCES customers` |
| customer_code, customer_name, customer_phone, customer_address | TEXT | chép lúc thanh toán; cả bốn NULL khi khách lẻ; CHECK `(customer_id IS NULL) = (customer_code IS NULL)` |
| contractor_id | BIGINT REFERENCES customers | NULL được; CHECK `contractor_id <> customer_id` (NULL qua) |

Chỉ mục: `(customer_id, created_at)`, `(contractor_id)`.

Nợ của khách: tổng `sale_order_balances.balance` (view từ 002, đã trừ phiếu thu, trả hàng) của các đơn
`status = 'completed'` có `customer_id` là khách. Nợ của khách đã dẫn: như trên với `contractor_id`. Đơn
hủy không tính (trường hợp biên).

## sale_drafts (thêm cột)

| Cột | Kiểu | Luật |
| --- | --- | --- |
| customer_id | BIGINT REFERENCES customers | NULL = khách lẻ |
| contractor_id | BIGINT REFERENCES customers | CHECK khác customer_id |
| contractor_from | TEXT | mã hóa đơn đã tự điền thầu (R8), NULL khi người dùng đã sửa ô Thầu hoặc không tự điền |
| reserved_code | TEXT UNIQUE | mã BH giữ ở lần xem trước đầu (R5) |
| revision | INT NOT NULL DEFAULT 0 | tăng ở mọi lần sửa nháp (R5) |

Thanh toán: hóa đơn lấy `code = reserved_code` nếu có, không thì lấy mã mới như 002.

## audit_log

Ràng buộc `entity_type` thêm `'customer'`. Trường: `name`, `phone`, `address`, `is_contractor`.

## Bản ghi Go

- `customers.Customer{ID, Code, Name, Phone, Address, IsContractor, CreatedAt, CreatedBy}`; đọc kèm
  `Debt int64, DebtOrders int, Orders int, LastOrderAt *time.Time` cho danh sách.
- `sales.Draft` thêm `Customer, Contractor *customers.Ref`, `ContractorFrom string`, `ReservedCode
  string`, `Revision int`. `customers.Ref{ID, Code, Name, Phone, Address}`.
- `sales.Order` thêm `Customer *customers.Ref` (từ bản chép), `ContractorID *int64`.
