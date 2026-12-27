# Việc: Tài khoản, phân quyền, nhân viên, nhật ký, thiết lập

**Đầu vào**: spec.md, plan.md, research.md, data-model.md

**Trạng thái**: Đã duyệt 27/12/2026 (anh Dũng cho thay test cũ khi đổi hành vi theo đặc tả, ghi trong commit)

Luật chung: mỗi việc test trước, chạy thấy đỏ, rồi code (constitution II). Tên test ghi mã câu chuyện, tiêu chí
(`TestQT<câu chuyện>_<tiêu chí>_…`). Test phải bắt được cách làm sai hợp lý (biên ghi trong từng việc). Test không
dùng số CCCD, tài khoản ngân hàng, tên thật (chỉ số giả như `0000…`). Mỗi việc xong: test xanh, thử phá code thấy
test đỏ, commit, push. Test cũ phải thay vì đổi hành vi theo đặc tả: ghi tên và lý do trong nội dung commit.

## Phase 1: Nền

- [x] T001 Migration `internal/db/migrations/00030_accounts.sql` theo data-model.md: `roles` (data-model.md
  roles.name, roles.is_director), `role_perms`, `user_perms` (user_perms.allow), `jobs` (jobs.name,
  jobs.suggest_role_id), `users` (users.role_id, users.employee_id, users.note, users.must_change_password,
  users.last_login_at; bỏ `role`), đổi tên `couriers` → `employees` + cột (data-model.md employees.code,
  employees.job_id, employees.gender, employees.contract_kind, employees.contract_from/contract_to,
  employees.license_*, employees.left_on và các cột chữ), `employee_private` (data-model.md
  employee_private.*), audit entity/action mới, doc_counters `NV`; chuyển đổi theo research R10. Test
  `internal/db`: owner → Giám đốc, staff → Thu ngân; người đi giao từng là `driver_id` (chuyến 004 hoặc xe đi
  005) → Tài xế, chỉ là phụ → Phụ xe, ngưng → đã nghỉ; mã NV theo id, `doc_counters.NV` đúng; chuyến cũ vẫn trỏ
  đúng người; hai vai trò `is_director` bị chặn; một nhân viên hai tài khoản bị chặn; `contract_to < contract_from`
  bị chặn; xóa vai trò còn tài khoản bị chặn; Down trả lại `role`, `couriers`.
  - Quyết định: mã NV đặt bằng trigger từ bộ đếm (mọi chỗ thêm nhân viên đều có mã). Để cả bộ test xanh ngay, T001
    đổi luôn tên bảng trong SQL (`couriers` → `employees`, phần đổi tên của T004) và nối tạm `auth` qua `role_id`
    (Giám đốc = owner, vai trò khác = staff; T002 thay). Thêm người ở Thiết lập giao hàng tạm lấy chức vụ Phụ xe
    (T014 chuyển sang trang Nhân viên). Test cũ chỉ đổi câu SQL theo bảng mới.
- [x] T002 `internal/auth`: danh sách quyền `Perms` (FR-503: mã, tên, nhóm, thứ tự), `User{RoleID, RoleName,
  Director, Perms, MustChange}`, `Can` đọc `Perms`, `UserBySession` nạp quyền vai trò + quyền riêng (research R2),
  `EndSessions(userID, exceptToken)`, ghi `last_login_at`. Test: quyền mặc định từng vai trò đúng bảng FR-504; bật
  riêng thắng vai trò không có, tắt riêng thắng vai trò có; Giám đốc có cả quyền không có dòng nào; tài khoản khóa
  không có quyền nào; đổi `role_perms` thì lần đọc phiên kế tiếp thấy ngay (đề xuất 19); mã quyền lạ trong bảng bị
  test đọc bảng bắt.
  - Quyết định: `Role` thành tên vai trò; hằng `RoleOwner`/`RoleStaff` đổi tên luôn ở T002 thành `RoleDirector`
    (Giám đốc), `RoleCashier` (Thu ngân) + 3 vai trò còn lại; `-role` của lệnh tạo tài khoản nhận tên vai trò (phần
    này của T003 đã xong).
- [x] T003 Bỏ `RoleOwner`/`RoleStaff`: helper test tạo tài khoản theo tên vai trò (`newTestServer`, `testkit`,
  `chuUser`), `cmd/thuantien -role` nhận tên vai trò (mặc định Giám đốc). Đổi quyền theo bảng "Quyền cũ → mới"
  của plan ở `s.route` và `auth.Require` trong `purchasing`, `stockcount`, `delivery` (`manage_delivery_setup` →
  `manage_staff`; nhập hàng → `purchase`; hủy phiếu nhập → `cancel_purchase`; phiếu kiểm → `count`). Test: Thu ngân
  không lập được phiếu nhập, phiếu kiểm (403 web, ForbiddenError gói); Thủ kho lập được; cả bộ test xanh.
  - Quyết định: hai việc trước "chỉ chủ" mượn quyền xe (lùi thẻ đã giao từ ngày trước ở đơn đặt; sửa thông tin giao
    của chuyến đã giao) đổi sang quyền **Hủy đơn** (cùng loại "sửa chứng từ đã xong"; Quản lý vẫn có) — hỏi lại anh
    Dũng. Xem danh sách, xem phiếu nhập: Lập phiếu nhập **hoặc** Hủy phiếu nhập; xem kiểm kho: Lập phiếu kiểm hoặc
    Duyệt phiếu kiểm (`s.routeAny`, menu `Or`). Nút "+ Phiếu nhập mới", khối Hủy phiếu ẩn theo quyền; các nút còn lại
    theo quyền làm ở T012.
- [x] T004 Đổi `couriers` → `employees` trong `delivery`, `booking`, `sales/payment.go`, `web/delivery_setup.go`,
  `web/booking_board.go`; ô chọn tài xế, phụ, người chở chỉ nhân viên đang làm (`active`). Test: nhân viên đã nghỉ
  không có trong ô chọn nhưng chuyến cũ vẫn hiện tên; cả bộ test `delivery`, `booking`, `sales`, `web` giao hàng
  xanh.
  - Đã có từ 004/005: bốn ô chọn (Chờ giao, xe đi, nháp, bảng đơn) lọc người còn làm, giữ người đã gán; gán người
    ngưng bị chặn (TestGH trips_test). Đổi tên bảng làm ở T001; không cần code thêm.
- [x] T005 `s.route` ghi `s.routes`; `s.public` cho danh sách cố định (đăng nhập, đăng xuất, tệp tĩnh,
  `/account/password`, `GET /products/{id}` NotFound). Test `internal/web/routes_test.go` (research R3): quét mã
  nguồn không có `s.mux.Handle*` ngoài `route`/`public`; mọi quyền trong `s.routes` có trong `auth.Perms`; với
  **mọi** đường dẫn: tài khoản có mọi quyền trừ quyền của đường dẫn gọi thẳng → 403 và số dòng `audit_log`,
  `sale_orders`, `stock_moves`, `purchases`, `users` không đổi; tài khoản không có quyền nào → 403 ở mọi đường dẫn.
  Biên: htmx nhận lời báo không vỡ trang.
  - Đã làm: `s.public` cho 5 đường dẫn (đổi mật khẩu của tôi thêm ở T007); htmx thiếu quyền nhận 403 chữ trơn,
    app.js hiện lời báo.

## Phase 2: Câu chuyện 1 - Tạo và quản lý tài khoản (P1)

**Kiểm độc lập**: spec câu chuyện 1.

- [x] T006 [US1] Gói `internal/access` phần tài khoản: `CreateUser`, `ResetPassword`, `Lock`, `Unlock`, `Users`,
  `User`; tên đăng nhập duy nhất không phân biệt hoa thường, bỏ dấu cách đầu cuối; mật khẩu ≥ 10 ký tự; tạo, đặt
  lại bật `must_change_password` (data-model.md users.must_change_password); đặt lại, khóa xóa phiên và máy quen;
  không tự khóa chính mình; không khóa Giám đốc đang dùng cuối cùng (research R5); nhật ký không có mật khẩu. Test
  `TestQT1_*` từng ý trên, kể cả "LAN" trùng "lan", nối nhân viên đã có tài khoản bị chặn.
  - Quyết định: chỉ Giám đốc đặt lại mật khẩu, khóa, mở khóa được tài khoản Giám đốc (không thì đặt lại mật khẩu rồi
    đăng nhập thay). Gán vai trò khi tạo theo đề xuất 17 (vai trò có quyền người tạo không có thì chặn). Còn hở: người
    có Sửa phân quyền đặt lại mật khẩu của người có quyền cao hơn (vd Quản lý có Xem giá vốn) rồi đăng nhập thay —
    hỏi anh Dũng. "Giám đốc cuối cùng" chỉ xảy ra khi hai Giám đốc khóa nhau cùng lúc (test hai giao dịch).
- [x] T007 [US1] Web: `GET/POST /accounts`, `GET /accounts/{id}`, `POST /accounts/{id}/password|lock|unlock`
  (quyền `manage_access`), `GET/POST /account/password` (mọi tài khoản), lớp phải-đổi-mật-khẩu đưa mọi trang về
  `/account/password`; trang login không có đăng ký. Mẫu `account_list.html`, `account_view.html`,
  `account_password.html`. Test `TestQT1_Web_*`: 422 giữ chữ đã gõ; đăng nhập mật khẩu tạm chỉ vào được trang đổi;
  tự đổi mật khẩu đăng xuất máy khác, giữ máy này.
  - Đã làm: lớp mật khẩu tạm nằm trong `s.route` (đường dẫn public không bị chặn); htmx nhận `HX-Redirect`. Mục ⚙ có
    Tài khoản (manage_access) và Đổi mật khẩu của tôi (mọi tài khoản, spec 1.7) — thay 5 test menu cũ ghi "nhân viên
    không có ⚙" (TestThanhMenu_NhanVien, TestMenu_NhanVien, TestMenu_Chu, TestMenu_BanHangDonHang, TestMenu_CheDoThu);
    bỏ trang ảo "Đổi mật khẩu", "Tài khoản nhân viên, phân quyền". Khung tạo gợi ý mật khẩu tạm 12 ký tự dễ đọc.
    Đổi mật khẩu của tôi ghi nhật ký `update` ô `password`, không ghi giá trị. Trang lỗi không ghi lại mật khẩu đã gõ.
- [x] T008 [US1] Test trình duyệt `TestTrinhDuyet_TaiKhoan_TaoVaDoiMatKhau`: Giám đốc tạo `lan` Thu ngân, đăng nhập
  `lan`, bị bắt đổi mật khẩu, vào Bán hàng được, menu không có Nhập hàng.

## Phase 3: Câu chuyện 2 - Vai trò và quyền riêng (P1)

**Kiểm độc lập**: spec câu chuyện 2.

- [x] T009 [US2] `access` phần vai trò: `CreateRole` (chép từ vai trò), `RenameRole`, `SetRolePerm`, `DeleteRole`,
  `Roles`, `Role` (kèm tài khoản có quyền riêng từng quyền), `SetRole` (bỏ quyền riêng, đăng xuất mọi máy),
  `SetOverride`, `ClearOverrides`, `CheckGrant` (đề xuất 17, 18). Test `TestQT2_*`: Giám đốc không sửa, không xóa
  được; tên trùng; xóa vai trò còn tài khoản bị chặn; Quản trị hệ thống không cấp được Xem giá vốn (cho vai trò hay
  quyền riêng), không gán vai trò Giám đốc; không sửa quyền, vai trò chính mình; đổi vai trò người Giám đốc cuối
  cùng bị chặn; hai lần đổi song song không làm mất Giám đốc cuối cùng; nhật ký "từ → sang".
  - Quyết định: không có `CheckGrant` riêng; kiểm cấp quyền nằm trong từng hàm (vai trò mới, chép quyền, bật riêng,
    trả về theo vai trò, Trả về quyền của vai trò: hễ tài khoản có thêm quyền người làm không có thì chặn; bớt quyền
    thì được). Sửa quyền vai trò của chính mình bị chặn (sửa vai trò mình là sửa quyền mình). Tài khoản Giám đốc
    không có quyền riêng (luôn đủ quyền). Đổi vai trò luôn đăng xuất mọi máy (bản vẽ 14), có quyền riêng hay không.
    "Giám đốc cuối cùng" khi đổi vai trò chỉ xảy ra khi hai Giám đốc đổi nhau cùng lúc (test song song).
- [x] T010 [US2] Web: `GET/POST /roles`, `GET /roles/{id}`, `POST /roles/{id}/perms|rename|delete`,
  `POST /accounts/{id}/role|perms|reset-perms`; mẫu `role_list.html`, `role_view.html`, bảng quyền trong
  `account_view.html` (Theo vai trò / Bật riêng / Tắt riêng, cột kết quả, dòng quyền riêng tô nền); `static/access.js`
  lưu từng ô, hỏi xác nhận khi đổi vai trò có quyền riêng. Test `TestQT2_Web_*`: ô mờ và máy chủ chặn đúng đề xuất 17.
  - Đã làm: ô mờ theo đúng luật máy chủ (bật riêng / theo vai trò mờ khi làm tài khoản có thêm quyền người xem không
    có; tắt riêng luôn được); vai trò không gán được thì mờ trong ô chọn. Trang tài khoản của chính mình, của Giám đốc
    (người xem không phải Giám đốc) mờ hết. Mục ⚙ thêm "Vai trò và quyền" (sửa TestMenu_Chu, TestMenu_BanHangDonHang
    của T007).
- [x] T011 [US2] Test trình duyệt `TestTrinhDuyet_PhanQuyen_QuyenRieng`: bật riêng Xem giá vốn cho `lan`, đăng nhập
  `lan` thấy cột Giá vốn; Trả về quyền của vai trò thì mất cột; đổi vai trò hỏi xác nhận.

## Phase 4: Câu chuyện 3 - Quyền áp đúng giao diện (P1)

**Kiểm độc lập**: spec câu chuyện 3.

- [x] T012 [US3] Menu, mục ⚙ lọc theo quyền (nhóm rỗng bỏ); nút, cột theo `$.Can` ở các trang có sẵn. Test bảng
  `TestQT3_GiaoDien_MoiQuyen` (`internal/web/perm_ui_test.go`): mỗi quyền của FR-503 → trang và selector phải ẩn
  với tài khoản thiếu quyền đó, phải hiện với tài khoản đủ quyền; test đỏ khi có quyền trong `auth.Perms` mà bảng
  không có dòng (không sót quyền khi thêm về sau). Dữ liệu giá vốn, hồ sơ riêng không có trong HTML, khối htmx, file
  xuất của tài khoản thiếu quyền.
  - Đã làm: bảng 18 dòng; mỗi dòng: vai trò có mọi quyền trừ một (thiếu) và vai trò đủ quyền (không phải Giám đốc).
    Bán dưới giá sàn, Trả hàng quá hạn không có nút riêng: dòng gửi thẳng lệnh (thiếu 403/422, đủ làm được). Sửa lỗi
    test tìm ra: trang Kiểm kho hiện khung "Phiếu kiểm mới" cho người chỉ có Duyệt phiếu kiểm. Quyết định: dòng Xem hồ
    sơ riêng, Xem nhật ký bỏ qua (Skip) tới T015, T018 — hai việc đó phải điền dòng. File xuất danh mục không có giá
    vốn (không có gì để ẩn); gửi thẳng cột Giá vốn đã có test của 006 (FR-413).

## Phase 5: Câu chuyện 4 - Hồ sơ nhân viên (P2)

**Kiểm độc lập**: spec câu chuyện 4.

- [x] T013 [US4] Gói `internal/staff`: `Create` (mã NV tự đặt), `Update` (ghi nhật ký từng ô), `List(tab)`, `Get`,
  `Jobs` (thêm; xóa chỉ khi không ai dùng), nhắc hết hạn (đề xuất 23: ≤ 30 ngày, đã hết), `Private`/`SetPrivate`
  (quyền `view_staff_private`; ghi nhật ký "xem" mỗi lần đọc; ô riêng ghi "đã đổi", không ghi số; data-model.md
  employee_private.*). Test `TestQT4_*`: ràng buộc độ dài, ngày hợp đồng; hợp đồng hết hạn sau 30 ngày không nhắc,
  29 ngày nhắc, hôm qua là đã hết; `Private` không quyền trả ForbiddenError, không ghi nhật ký xem; câu `List`,
  `Get` không trả số CCCD.
  - Quyết định: "còn ≤ 30 ngày" tính cả ngày hết hạn (hết hạn hôm nay = còn 1 ngày): hết hạn sau 29 ngày thì nhắc, sau
    30 ngày thì không — khớp cả đề xuất 23 lẫn test đã duyệt. Nhật ký ô riêng chỉ ghi "đã đổi" ở giá trị mới, không ghi
    giá trị cũ. Tên hàm đọc khối riêng là `Private`, kiểu là `PrivateInfo`.
- [x] T014 [US4] Web: `GET/POST /staff`, `GET /staff/{id}`, `POST /staff/{id}` (quyền `manage_staff`),
  `POST /staff/{id}/private` (quyền `view_staff_private`), `POST /jobs`; mẫu `staff_list.html`, `staff_view.html`
  (ba khối, khối tài khoản bên phải) theo bản vẽ 14; menu Nhân sự. Test `TestQT4_Web_*`: Quản lý không có khối riêng
  trong HTML, gửi thẳng ô riêng không đổi gì; tạo tài khoản từ hồ sơ gợi ý vai trò theo chức vụ.
  - Quyết định: khối Giấy tờ, ngân hàng có nút Lưu riêng (đường dẫn riêng cần quyền Xem hồ sơ riêng), không gộp vào nút
    Lưu hồ sơ như bản vẽ. Mở trang hồ sơ (người có quyền) là một lần "xem" ghi nhật ký. Chức vụ thêm, xóa ở cuối trang
    Nhân viên (bản vẽ không vẽ chỗ này). Trang "Xe, người đi giao" (004) vẫn thêm người được (máy ghi chức vụ Phụ xe),
    có dòng chỉ sang Nhân viên — hỏi anh Dũng có bỏ phần người đi giao ở trang đó không. Ô ngày dùng ô chọn ngày của
    trình duyệt. Dòng Xem hồ sơ riêng của bảng T012 đã điền. TestMenu_BanHangDonHang thêm nhóm Nhân sự (đặc tả 4.1).
- [x] T015 [US4] Test trình duyệt `TestTrinhDuyet_NhanVien_HoSo`: thêm nhân viên Tài xế, chọn được ở Chờ giao; Quản
  lý không thấy khối riêng; Giám đốc sửa số tài khoản ngân hàng, nhật ký ghi "đã đổi".

## Phase 6: Câu chuyện 5 - Ngưng làm việc (P2)

**Kiểm độc lập**: spec câu chuyện 5.

- [x] T016 [US5] `staff.PendingWork`, `StopWork`, `Rejoin` (research R7). Test `TestQT5_*`: chuyến 004 chưa giao,
  xe đi 005 chưa xong, nháp chưa xóa, phiếu kiểm đang kiểm đều được liệt kê; chuyến đã giao, phiếu kiểm đã gửi
  không liệt kê; chuyển cho người khác và bỏ gán đúng; một việc vừa đổi ở máy khác → lỗi, không đổi gì; tài khoản
  khóa, phiên xóa; không ngưng chính mình; không mất Giám đốc cuối cùng; Làm lại giữ tài khoản khóa.
  - Quyết định: việc dở thêm tài xế, phụ ghi sẵn ở đơn nháp giao sau (ô ship_driver_id, ship_helpers): không chuyển
    thì đơn nháp lúc thanh toán sẽ gán người đã nghỉ. Việc của tài khoản (nháp, phiếu kiểm) chọn "bỏ gán" = để nguyên
    (nháp, phiếu kiểm phải có người lập). Chỉ Giám đốc ngưng làm việc của Giám đốc (cùng luật T006). Phiếu kiểm đã gửi
    chờ duyệt không phải việc dở.
- [x] T017 [US5] Web: `GET /staff/{id}/stop` (khung), `POST /staff/{id}/stop`, `POST /staff/{id}/rejoin`; ô chọn
  người thay đúng loại. Test web và trình duyệt `TestTrinhDuyet_NhanVien_NgungLam`: tài xế có chuyến chờ soạn và
  tài khoản đang mở, ngưng làm việc, máy kia bị đăng xuất, ô chọn tài xế không còn tên.
  - Quyết định: Ngưng làm việc là trang riêng /staff/{id}/stop (không phải khung nổi như bản vẽ): bảng việc dở có thể
    dài, trang riêng tải lại được khi "vừa đổi ở máy khác". Làm lại hỏi xác nhận rồi về hồ sơ.

## Phase 7: Câu chuyện 6 - Nhật ký (P3)

**Kiểm độc lập**: spec câu chuyện 6.

- [x] T018 [US6] `GET /audit` (quyền `view_audit`): `audit_log` hợp `login_events`, lọc người, loại việc, khoảng
  ngày, ô tìm, 100 dòng một trang, mới nhất trước; mẫu `audit_log.html`. Test `TestQT6_*`: sửa giá rồi lọc ra đúng
  dòng; ô hồ sơ riêng hiện "đã đổi"; đăng nhập sai ở loại Đăng nhập; trang 2 đúng.
  - Quyết định: loại việc gom theo loại đối tượng (Hàng hóa, Bán hàng và khách, Giao hàng, Nhập hàng và kho…);
    "Quyền" là các dòng perm:* và đổi vai trò của tài khoản. Ô tìm tìm trong mã, tên đối tượng và tên ô; dòng đăng
    nhập tìm theo tên đăng nhập, IP. Trang cũ "Nhật ký đăng nhập" (quyền Hệ thống) giữ nguyên. Trang trước / trang
    sau thay số trang. Dòng view_audit của bảng T012 đã điền.

## Phase 8: Câu chuyện 7 - Thiết lập cửa hàng (P3)

**Kiểm độc lập**: spec câu chuyện 7.

- [x] T019 [US7] `GET/POST /settings/store` (tab Cửa hàng: các khóa `store.*`, `bank.*` có sẵn) và tab Bán hàng
  (trang có sẵn); mục ⚙ thật; bỏ trang ảo "Thông tin cửa hàng", "Tài khoản nhân viên, phân quyền"; nhóm ảo Nhân
  sự gộp với nhóm thật. Test: sửa số điện thoại, hóa đơn in số mới, nhật ký cũ → mới; menu thử không trùng mục.
  - Quyết định: một trang hai tab (/settings/store, /settings/sales), một mục ⚙ "Thiết lập cửa hàng" đánh dấu ở
    cả hai. Tab Cửa hàng xem được bằng quyền bán hàng như tab Bán hàng (giữ đặc tả 002 câu chuyện 8.1), lưu cần Sửa
    thiết lập; ô của tab kia gửi lên bị bỏ qua. Tên cửa hàng giữ mặc định "Cửa hàng VLXD Thuận Tiến" (có từ 0.2, là
    tên, không phải số liệu; các ô khác mặc định trống) — hỏi anh Dũng có muốn để trống không. Thay test cũ
    TestMenu_Chu, TestMenu_BanHangDonHang, TestThanhMenu_Chu, TestUS8_AC1_TrangThietLap (đọc cả hai tab), dòng
    PermAdmin của TestQT3_GiaoDien_MoiQuyen.

## Phase 9: Xong

- [ ] T020 Ảnh chụp so bản vẽ 14 (`TestTrinhDuyet_TaiKhoan_AnhChup` khi đặt SHOT_DIR), sửa lệch; `TestStyle`; mục
  "Tài khoản, nhân viên, phân quyền" trong docs/tai-lieu-chot/giao-dien.md; cập nhật phan-quyen.md trạng thái ĐÃ
  CHỐT. Review toàn nhánh (subagent), sửa theo review; cả bộ test trên CI; anh Dũng thử trên staging.
  - Review toàn nhánh (cea5407..bfaeb49): đã sửa (1) lọc ngày Nhật ký lệch 7 giờ khi cơ sở dữ liệu ở múi UTC
    (TestQT6_Web_NgayTheoGioVN), (2) ngưng làm việc giao chuyến cho người đang là phụ/tài xế chính chuyến đó
    (TestQT5_NguoiThayKhongTrungTaiXePhu). Chờ anh Dũng: (3) người có Sửa phân quyền đặt lại mật khẩu, mở khóa tài
    khoản có quyền cao hơn mình (đề xuất: chỉ khi quyền tài khoản kia nằm trong quyền của mình).
  - Anh Dũng trả lời 27/12/2026 (ghi vào spec.md, phan-quyen.md): (3) đồng ý đề xuất, đã làm (TakeoverError; Quản
    trị hệ thống không đặt lại được mật khẩu Thu ngân vì thiếu quyền Bán hàng); người đi giao chỉ quản lý ở Nhân sự
    (bỏ /settings/couriers, trang đổi tên "Xe giao hàng"); tên cửa hàng mặc định trống, không bắt buộc.
  - Lỗi nhỏ của review, anh cho sửa: tên đăng nhập quá 64 ký tự, NUL, byte hỏng, trùng lúc tạo cùng lúc → báo ô tên;
    StopWork khóa dòng tài khoản (FOR UPDATE) và người thay (FOR SHARE) — trường hợp ngưng chéo nhau đã được khóa
    khóa ngoại + phiên bản chặn sẵn (TestQT5_NgungCheoNhauCungLuc xanh ngay, giữ làm test hồi quy); 403 qua htmx ở
    trang tài khoản trả lời báo chữ; số trang Nhật ký tối đa 100.000; ngày nghỉ mặc định theo giờ Việt Nam.

## Phụ thuộc

T001 → T002 → T003 → T004 → T005 → (T006 → T007 → T008) → (T009 → T010 → T011) → T012 → (T013 → T014 → T015) →
(T016 → T017) → T018 → T019 → T020. T018, T019 làm song song được với Phase 5–6 sau T012 (tệp khác nhau).

## Cách làm

- Phần tối thiểu dùng được: Phase 1–3 (tài khoản thật, vai trò, quyền riêng, chặn đường dẫn).
- Mỗi phase xong là dùng thử được trên máy chạy thử; bản 0.8.0 khi xong T020 và anh nói "release".
