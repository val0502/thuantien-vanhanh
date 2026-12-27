# Nghiên cứu: Tài khoản, phân quyền, nhân viên, nhật ký, thiết lập

Không thêm thư viện. Mỗi mục: quyết định, lý do, cách khác đã xét.

## R1. Quyền lưu thế nào

- **Quyết định**: danh sách quyền là hằng trong `internal/auth` (mã, tên, nhóm, thứ tự hiện); bảng `roles`,
  `role_perms (role_id, perm)`, `user_perms (user_id, perm, allow)`. `users.role` (owner/staff) thay bằng
  `users.role_id`. Vai trò Giám đốc có cờ `is_director`: luôn đủ mọi quyền, kể cả quyền thêm về sau, không có
  dòng `role_perms`.
- **Lý do**: thêm quyền mới chỉ cần sửa code + test (FR-503), không cần migration; quyền riêng theo từng quyền
  (quyết định 3) là một dòng `user_perms` có `allow` đúng/sai, bỏ dòng = theo vai trò.
- **Cách khác**: bộ quyền chép cả bộ (chốt 12/12/2026, anh Dũng đổi 27/12); cột boolean mỗi quyền trên `roles`
  (mỗi quyền mới một migration).

## R2. Tính quyền mỗi lần nhận lệnh

- **Quyết định**: câu đọc phiên (`auth.UserBySession`) đọc luôn vai trò, cờ Giám đốc, quyền vai trò và quyền
  riêng; `auth.User` có `Perms map[Perm]bool`; `auth.Can` chỉ đọc map. Không cache giữa các lệnh.
- **Lý do**: đổi quyền có hiệu lực ở lần bấm kế tiếp (đề xuất 19) mà không cần đăng xuất; thêm một phép nối nhỏ
  mỗi lệnh, dữ liệu cửa hàng nhỏ.
- **Cách khác**: cache theo phiên + xóa phiên khi đổi quyền (đăng xuất thừa, dễ sót).

## R3. Không sót đường dẫn (FR-505, SC-502)

- **Quyết định**: `s.route(pattern, perm, h)` ghi mọi đường dẫn vào `s.routes`; đường dẫn không cần quyền đi qua
  `s.public(pattern, h)` với danh sách cố định (đăng nhập, đăng xuất, tệp tĩnh, đổi mật khẩu của tôi). Test:
  1. Quét mã nguồn gói `web`: không có `s.mux.Handle`/`HandleFunc` ngoài `route` và `public`.
  2. Mọi `perm` trong `s.routes` nằm trong danh sách quyền.
  3. Với **mọi** đường dẫn trong `s.routes`: tài khoản có mọi quyền trừ quyền của đường dẫn đó gọi thẳng (thay
     `{id}` bằng số có thật hoặc 1) nhận 403, dữ liệu không đổi (đếm `audit_log`, `stock_moves`, `sale_orders`
     trước, sau).
  4. `GET /products/{id}` (NotFound cố ý) chuyển sang `public` có ghi lý do.
- **Lý do**: test tự sinh từ danh sách đường dẫn nên đường dẫn thêm về sau tự được kiểm; anh Dũng yêu cầu chặn gọi
  thẳng (quyết định 11).
- **Cách khác**: liệt kê tay từng đường dẫn trong test (dễ quên khi thêm tính năng).

## R4. Giao diện theo quyền

- **Quyết định**: mẫu trang dùng `$.Can "mã quyền"` (đã có); menu (`siteMenu`) lọc theo quyền của từng mục, nhóm
  rỗng thì bỏ. Test bảng: mỗi quyền → trang, các phần phải ẩn (selector); chạy với tài khoản thiếu quyền đó và
  tài khoản đủ quyền. Dữ liệu cần quyền (giá vốn, hồ sơ riêng) không đưa vào dữ liệu trang khi không có quyền
  (như FR-413 của 006).
- **Lý do**: một chỗ kiểm (Can) cho cả máy chủ và mẫu trang.

## R5. Không tự nâng quyền (đề xuất 17, 18)

- **Quyết định**: `auth.CheckGrant(actor, change)` trong gói `access`: chỉ cấp quyền actor có; chỉ actor Giám đốc
  gán vai trò Giám đốc, sửa quyền vai trò thêm quyền actor không có thì từ chối; không đổi vai trò, quyền riêng,
  khóa, ngưng làm việc chính mình; khóa, đổi vai trò, ngưng làm việc mà làm mất tài khoản Giám đốc đang dùng cuối
  cùng thì từ chối (đếm trong cùng giao dịch, khóa dòng `users` Giám đốc FOR UPDATE).
- **Lý do**: Quản trị hệ thống có Sửa phân quyền nhưng không xem giá vốn; không được tự cấp.

## R6. Nhân viên và người đi giao

- **Quyết định**: đổi tên bảng `couriers` → `employees` (khóa ngoại `driver_id`, `courier_id` ở chuyến, xe đi,
  nháp giữ nguyên vì Postgres đổi tên giữ ràng buộc), thêm cột hồ sơ. Khối giấy tờ, ngân hàng ở bảng riêng
  `employee_private (employee_id PK)`: câu đọc danh sách, chuyến không bao giờ nối bảng này; chỉ hàm
  `staff.Private(ctx, c, actor, id)` đọc, kiểm quyền Xem hồ sơ riêng và ghi nhật ký "xem".
- **Lý do**: không phải sửa khóa ngoại ở 5 bảng; tách bảng riêng để một câu đọc vô tình không lấy được CCCD
  (SC-505).
- **Cách khác**: bảng `employees` mới + nối `couriers` (hai danh sách người); mã hóa cột (khóa phải giữ ngoài cơ sở
  dữ liệu, phức tạp; Cloud SQL đã mã hóa ổ đĩa).

## R7. Ngưng làm việc (FR-510)

- **Quyết định**: `staff.PendingWork(ctx, c, id)` trả danh sách việc dở + một chuỗi phiên bản (băm các việc);
  `staff.StopWork(ctx, tx, actor, now, id, StopInput{Version, LeftOn, Reassign map[workKey]target})` trong một
  giao dịch: kiểm phiên bản (khác → "Việc vừa đổi ở máy khác", không làm gì), đổi người trên chuyến chưa xong
  (`delivery_trips`, `trip_helpers`, `runs`, `run_helpers`), chủ nhân nháp (`sale_drafts.created_by` chưa xóa),
  người lập phiếu kiểm đang kiểm (`stock_counts.created_by`), khóa tài khoản, xóa phiên, máy quen, đánh dấu nghỉ,
  ghi nhật ký.
- **Việc dở gồm**: chuyến chưa giao xong (004: chưa delivered; 005: xe đi chưa xong) có người là tài xế, phụ,
  người chở; nháp đơn chưa xóa của tài khoản; phiếu kiểm trạng thái đang kiểm của tài khoản.

## R8. Mật khẩu tạm, đăng xuất mọi máy

- **Quyết định**: `users.must_change_password`; lớp kiểm phiên đưa tài khoản đang phải đổi về `/account/password`
  (đường dẫn `public`, cần đăng nhập) cho mọi trang khác. `auth.EndSessions(ctx, tx, userID, except)` xóa phiên
  (trừ phiên hiện tại khi tự đổi mật khẩu); đặt lại mật khẩu xóa cả máy quen. Luật mật khẩu, khóa khi sai giữ như
  0.1.0 (`MinPasswordLen = 10`, `UserMaxFails`, `AccountMaxFails`).

## R9. Nhật ký

- **Quyết định**: dùng `audit_log` có sẵn, thêm loại thực thể `user`, `role`, `employee`, `job` và việc `lock`,
  `unlock`, `reset_password`, `stop_work`, `view`. Trang nhật ký đọc `audit_log` hợp với `login_events` (loại Đăng
  nhập), chữ hiện theo `old_value.text`/`new_value.text` đã có; khối hồ sơ riêng ghi `{"text":"đã đổi"}`.

## R10. Chuyển đổi khi lên bản (FR-512)

- **Quyết định**: migration `00030_accounts.sql`: tạo `roles` + 5 vai trò mặc định + `role_perms` theo FR-504;
  `users.role_id` = Giám đốc nếu `role='owner'`, Thu ngân nếu `staff`; bỏ cột `role`. Đổi tên `couriers`, thêm cột,
  `code` NV… theo thứ tự id, chức vụ Tài xế nếu từng là `driver_id` của chuyến hay xe đi, còn lại Phụ xe; `active
  = false` → đã nghỉ (ngày nghỉ trống). Down: trả lại cột `role` (Giám đốc → owner, còn lại → staff), đổi tên bảng
  về `couriers`.
- Lệnh tạo tài khoản đầu tiên (`cmd/thuantien` cờ `-role`) nhận tên vai trò, mặc định Giám đốc.

## R11. Menu

- Nhóm thật **Nhân sự** (Nhân viên) gộp với nhóm ảo cùng tên của chế độ thử (như nhóm Đơn hàng). Mục ⚙ thật: Tài
  khoản, Vai trò và quyền, Nhật ký, Thiết lập cửa hàng, Đổi mật khẩu của tôi; bỏ trang ảo "Tài khoản nhân viên,
  phân quyền" và "Thông tin cửa hàng" (đã có thật). Tên vai trò trên menu tài khoản lấy từ `roles.name`.
