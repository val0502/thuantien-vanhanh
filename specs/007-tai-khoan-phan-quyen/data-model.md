# Mô hình dữ liệu: Tài khoản, phân quyền, nhân viên

Migration `00030_accounts.sql`. Tên cột tiếng Anh; chữ hiện tiếng Việt. Không có số liệu thật trong migration
(tên vai trò, chức vụ mặc định là chữ chung, không phải dữ liệu cửa hàng).

## roles

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| id | BIGSERIAL PK | |
| name | TEXT | không rỗng, ≤ 60 ký tự, duy nhất (không phân biệt hoa thường) |
| is_director | BOOLEAN | mặc định false; đúng một dòng true (chỉ mục duy nhất một phần) |
| created_at | TIMESTAMPTZ | |

Dữ liệu đầu: Giám đốc (is_director), Quản lý, Thu ngân, Thủ kho, Quản trị hệ thống. Không xóa dòng is_director;
xóa vai trò khác chỉ khi không có `users.role_id` trỏ tới (khóa ngoại RESTRICT).

## role_perms

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| role_id | BIGINT FK roles ON DELETE CASCADE | |
| perm | TEXT | không rỗng; PK (role_id, perm) |

Mã quyền hợp lệ kiểm ở code (danh sách FR-503) và bằng test đọc bảng; vai trò Giám đốc không có dòng.

## users (sửa)

| Cột | Thay đổi |
|---|---|
| role | bỏ (chuyển sang role_id) |
| role_id | BIGINT NOT NULL FK roles RESTRICT |
| employee_id | BIGINT NULL FK employees, duy nhất khi khác NULL (một nhân viên tối đa một tài khoản) |
| note | TEXT ≤ 200, mặc định '' (vd "tài khoản quản trị đứng tên công ty") |
| must_change_password | BOOLEAN mặc định false |
| last_login_at | TIMESTAMPTZ NULL (ghi khi đăng nhập đúng) |

`active` giữ nguyên nghĩa (false = đã khóa).

## user_perms (quyền riêng)

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| user_id | BIGINT FK users ON DELETE CASCADE | |
| perm | TEXT | PK (user_id, perm) |
| allow | BOOLEAN | true = bật riêng, false = tắt riêng |

Đổi vai trò, Trả về quyền của vai trò: xóa mọi dòng của tài khoản.

## jobs (chức vụ)

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| id | BIGSERIAL PK | |
| name | TEXT | không rỗng, ≤ 60, duy nhất (không phân biệt hoa thường) |
| suggest_role_id | BIGINT NULL FK roles SET NULL | vai trò gợi ý khi tạo tài khoản |

Dữ liệu đầu: Giám đốc→Giám đốc, Quản lý→Quản lý, Thu ngân→Thu ngân, Thủ kho→Thủ kho, Tài xế, Phụ xe, Công nhân.
Xóa chỉ khi không nhân viên nào dùng.

## employees (đổi tên từ couriers)

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| id, name, phone, active | có sẵn | name ≤ 80; phone ≤ 30; active false = đã nghỉ |
| code | TEXT | NV + số ít nhất 3 chữ số (NV001; đề xuất 21), duy nhất, máy đặt (doc_counters 'NV'), không đổi |
| job_id | BIGINT NOT NULL FK jobs RESTRICT | |
| gender | TEXT | '', 'female', 'male' |
| birth_date | DATE NULL | |
| zalo | TEXT ≤ 30 | '' = cùng số điện thoại |
| address_now | TEXT ≤ 200 | chỗ ở hiện nay |
| contact_name, contact_relation, contact_phone | TEXT ≤ 80 / 40 / 30 | người liên hệ khi cần |
| joined_on | DATE NULL | ngày vào làm |
| contract_kind | TEXT | '', 'probation', 'official', 'seasonal', 'none' |
| contract_from, contract_to | DATE NULL | to NULL = không thời hạn; to ≥ from |
| license_class | TEXT ≤ 10 | '' = không có |
| license_no | TEXT ≤ 30 | |
| license_until | DATE NULL | |
| note | TEXT ≤ 300 | |
| left_on | DATE NULL | ngày nghỉ; active = false ⇔ đã nghỉ (left_on có thể NULL với người đi giao cũ) |
| created_at, updated_at | TIMESTAMPTZ | |

## employee_private (khối giấy tờ, ngân hàng)

| Cột | Kiểu | Ràng buộc |
|---|---|---|
| employee_id | BIGINT PK FK employees ON DELETE CASCADE | |
| id_no | TEXT ≤ 20 | số CCCD |
| id_issued_on | DATE NULL | |
| id_issued_by | TEXT ≤ 120 | |
| address_home | TEXT ≤ 200 | địa chỉ thường trú |
| tax_no | TEXT ≤ 20 | |
| insurance_no | TEXT ≤ 20 | số sổ BHXH |
| bank_name | TEXT ≤ 80 | |
| bank_account | TEXT ≤ 30 | |
| bank_holder | TEXT ≤ 80 | |
| updated_at, updated_by | | |

Chỉ đọc qua `staff.Private` (kiểm quyền, ghi nhật ký "xem"). Không câu danh sách nào nối bảng này.

## audit_log (sửa ràng buộc)

- `entity_type` thêm: `user`, `role`, `employee`, `job`; `courier` giữ cho dòng cũ.
- `action` thêm: `lock`, `unlock`, `reset_password`, `stop_work`, `view`.
- Ô hồ sơ riêng: `old_value`/`new_value` = `{"text":"đã đổi"}`, không có số.

## doc_counters

Thêm `NV`; migration đặt `last` = số người đi giao đã chuyển.

## Trạng thái

- Tài khoản: đang dùng ⇄ đã khóa (khóa, mở khóa, ngưng làm việc). `must_change_password` bật khi tạo, đặt lại;
  tắt khi tự đổi.
- Nhân viên: đang làm → đã nghỉ (Ngưng làm việc, ghi left_on) → đang làm (Làm lại; tài khoản vẫn khóa).
