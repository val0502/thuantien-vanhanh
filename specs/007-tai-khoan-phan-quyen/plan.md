# Kế hoạch: Tài khoản, phân quyền, nhân viên, nhật ký, thiết lập

**Nhánh**: `feat/tai-khoan` · **Đặc tả**: [spec.md](spec.md) (duyệt 27/12/2026) · **Bản**: 0.8.0

## Tóm tắt

Thay vai trò tạm owner/staff bằng vai trò + quyền riêng theo từng quyền (R1, R2): `auth.User` mang sẵn bộ quyền
đã tính, `auth.Can` chỉ đọc. Gói mới `internal/access` (tài khoản, vai trò, quyền riêng, luật không tự nâng quyền)
và `internal/staff` (nhân viên, chức vụ, hồ sơ riêng, ngưng làm việc). Bảng người đi giao đổi tên thành nhân viên
(R6). Mọi đường dẫn khai quyền và có test tự sinh chặn gọi thẳng (R3). Trang mới theo bản vẽ 14.

## Bối cảnh kỹ thuật

- Go + PostgreSQL + htmx như các bản trước; **không thêm thư viện**.
- Migration mới `00030_accounts.sql` (data-model.md); không sửa migration cũ.
- Đăng nhập, phiên, máy quen, khóa khi sai, băm mật khẩu: dùng lại `internal/auth` (đặc tả 001), thêm mật khẩu
  tạm và đăng xuất mọi máy (R8).

## Kiểm theo constitution

- I đặc tả trước: spec duyệt 27/12/2026. II TDD: mỗi việc test trước (tasks.md). IV, XIII nhật ký và thiết lập:
  mọi đổi tài khoản, quyền, hồ sơ, thiết lập ghi `audit_log` (FR-511).
- X quyền kiểm ở máy chủ: R2, R3 (test tự sinh cho mọi đường dẫn), R5. Dữ liệu riêng tách bảng (R6, SC-505).
- Repo sạch: không số CCCD, tài khoản ngân hàng, tên thật trong code, test, migration (CLAUDE.md, PN-07).
- QT-09: tài khoản máy chưa mở (quyết định 13).

## Thiết kế

### Gói và chỗ nối

| Gói | Việc | Gọi ai |
|---|---|---|
| `auth` (sửa) | Danh sách quyền `Perms` (mã, tên, nhóm) thay các hằng rời; `User{…, RoleID, RoleName, Director, Perms, MustChange}`; `Can` đọc `Perms`; `UserBySession` nạp quyền; `EndSessions`; `SetPassword(…, mustChange)`. Bỏ `Role` owner/staff. | — |
| `access` (mới) | `CreateUser`, `ResetPassword`, `Lock`, `Unlock`, `SetRole`, `SetOverride`, `ClearOverrides`, `Users`, `User`; vai trò `CreateRole`, `RenameRole`, `SetRolePerm`, `DeleteRole`, `Roles`, `Role` (kèm tài khoản có quyền riêng từng quyền); `CheckGrant` (R5). | `auth`, `audit` |
| `staff` (mới) | `Create`, `Update`, `List(tab)`, `Get`, `Private`, `SetPrivate`, `Jobs` (thêm, xóa), `PendingWork`, `StopWork`, `Rejoin`; nhắc hết hạn. | `auth` (EndSessions), `audit` |
| `delivery`, `booking`, `sales` (sửa) | đọc `employees` thay `couriers`; ô chọn chỉ nhân viên đang làm; tên SQL đổi. | — |
| `web` | `route`/`public` + `s.routes` (R3); trang Nhân viên, chi tiết, Tài khoản, chi tiết (bảng quyền), Vai trò, chi tiết, Nhật ký, Thiết lập cửa hàng (tab), Đổi mật khẩu; lớp phải-đổi-mật-khẩu; menu lọc theo quyền; đổi mọi `auth.PermSell` của nhập hàng, kiểm kho, xe… sang quyền mới (FR-504). | các gói trên |
| `cmd/thuantien` | cờ `-role` nhận tên vai trò, mặc định Giám đốc. | `access` |

### Quyền cũ → mới

| Cũ | Mới |
|---|---|
| `view`, `edit_catalog`, `edit_price`, `view_cost`, `sell`, `sell_below_floor`, `return_any`, `cancel_sale`, `manage_customers`, `approve_count` | giữ mã |
| `admin` | `admin` (Sửa thiết lập) |
| `manage_delivery_setup` (xe, người đi giao) | `manage_staff` |
| nhập hàng, NCC, phiếu chi (đang `sell`) | `purchase` |
| hủy phiếu nhập (đang `sell`) | `cancel_purchase` |
| lập phiếu kiểm, số đếm, gửi (đang `sell`) | `count` |
| — | `view_staff_private`, `manage_access`, `view_audit` |

Đổi quyền của đường dẫn và của lời gọi `auth.Require` trong gói nghiệp vụ là đổi hành vi theo đặc tả (câu chuyện
3.6); test cũ nào giả định "nhân viên lập phiếu nhập được" được thay, ghi trong commit.

### Thứ tự khóa

Đổi vai trò, khóa, ngưng làm việc: khóa các dòng `users` Giám đốc đang dùng (FOR UPDATE, theo id) trước khi đếm
(R5). Ngưng làm việc: `employees` dòng đó → chuyến, xe đi (theo id) → nháp → phiếu kiểm → `users` → phiên.

## Cấu trúc tệp

```text
internal/db/migrations/00030_accounts.sql
internal/auth/{can.go, perms.go, sessions.go, users.go, password.go} (sửa) + *_test.go
internal/access/{users.go, roles.go, grant.go, *_test.go}
internal/staff/{employees.go, private.go, stop.go, jobs.go, *_test.go}
internal/delivery/*, internal/booking/*, internal/sales/payment.go (đổi couriers → employees)
internal/web/{server.go (route, public), routes_test.go (R3), staff.go, accounts.go, roles.go, audit_page.go,
  settings.go, account_password.go, menu.go} + templates staff_list, staff_view, account_list, account_view,
  role_list, role_view, audit_log, settings_store, account_password; static/access.js; style.css
cmd/thuantien/main.go
```

## Rủi ro

- Đổi tên bảng `couriers` chạm 8 tệp Go; làm trong một việc riêng, chạy cả bộ test giao hàng, đơn đặt.
- Test cũ tạo tài khoản bằng `auth.RoleOwner`/`RoleStaff` (newTestServer, testkit): thay bằng helper tạo theo tên
  vai trò; chủ → Giám đốc, nhân viên → Thu ngân giữ nghĩa cũ (Thu ngân = xem + bán như staff).
- Test tự sinh R3 cần dữ liệu cho đường dẫn có `{id}`: chỉ cần 403 trước khi đọc dữ liệu (lớp `route` chặn trước
  handler), nên id bất kỳ đều đúng.
- Chi phí chạy: thêm một phép nối mỗi lệnh (R2), không đổi hạ tầng.
