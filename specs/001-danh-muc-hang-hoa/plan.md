# Kế hoạch thực hiện: Danh mục hàng hóa

**Nhánh**: `feat/danh-muc-hang-hoa` | **Ngày**: 2026-12-12 | **Đặc tả**: [spec.md](spec.md)

**Mã yêu cầu**: HH-01, HH-02, HH-03, HH-04, HH-06, HH-07, HH-08, HH-09 | **Bản**: 0.1.0

**Trạng thái**: Đã duyệt (anh Dũng, 13/12/2026); phần câu chuyện 6 duyệt 13/12/2026

## Tóm tắt

Làm danh mục hàng hóa và đường chuyển danh mục từ KiotViet sang:

1. Lệnh `kvconvert` đổi file "Danh sách sản phẩm" KiotViet sang mẫu nhập của hệ thống, áp luật tự
   động và bảng sửa tay, ra báo cáo.
2. Ứng dụng web Go: nhập, xuất theo mẫu (có xem trước, đủ cả hoặc không gì cả); xem, tìm không dấu,
   lọc; thêm, sửa, ngừng, xóa mềm (không khôi phục, sửa 16/12/2026), đổi mã; nhật ký mọi thay đổi; tài khoản chủ tối thiểu.

Đây là kế hoạch đầu tiên nên chốt luôn nền tảng cho cả dự án: Go + PostgreSQL, HTML dựng ở máy chủ +
htmx (anh Dũng chốt 12/12/2026, lý do ở [research.md](research.md)).

## Bối cảnh kỹ thuật

**Ngôn ngữ, phiên bản**: Go ≥ 1.25 (bản ổn định mới nhất lúc cài)

**Thư viện chính**: thư viện chuẩn (`net/http`, `html/template`, `math/big`, `encoding/csv`,
`embed`); pgx/v5, goose/v3, excelize/v2, golang.org/x/text, golang.org/x/crypto, golang.org/x/image
(sửa 14/12/2026, ảnh hàng); htmx 2.x (một file JS) + `static/app.js` tự viết (popup, dòng mở). Lý do từng thư viện: research.md, bảng cuối.

**Lưu trữ**: PostgreSQL ≥ 17

**Kiểm thử**: `go test`, PostgreSQL thật (`TEST_DATABASE_URL`), file mẫu thật trong
`docs/du-lieu-mau/`

**Nền tảng chạy**: 0.1.0 trên máy phát triển Windows, không Docker; staging và chạy thật trên
Cloud Run + Neon ở Singapore (chốt 13/12/2026, research R13). Người dùng mở bằng trình
duyệt (máy tính quầy, điện thoại Android)

**Loại dự án**: ứng dụng web một khối (máy chủ trả HTML) + một lệnh chuyển đổi

**Mục tiêu hiệu năng**: tìm hàng dưới 1 giây trên 2.356 hàng (SC-003); chuyển + nhập cả danh mục
dưới 10 phút (SC-001)

**Ràng buộc**: số lượng, quy đổi chính xác (không dùng số thực); nhập đủ cả hoặc không gì cả; kiểm
quyền ở máy chủ; chi phí chạy ≤ 250.000 đ/tháng (0.1.0: 0 đ)

**Quy mô**: 2.356 hàng, 174 đơn vị quy đổi, 100 nhóm, 65 nhóm cùng loại, 213 hàng chế biến; vài
người dùng cùng lúc

## Kiểm theo constitution

*Cổng: phải qua trước Phase 0. Kiểm lại sau Phase 1.* Kết quả: **Qua** (trước và sau thiết kế).

| # | Nguyên tắc | Kế hoạch đáp ứng |
| --- | --- | --- |
| I | Đặc tả là gốc | Đặc tả đã duyệt; thay đổi phát sinh (bỏ Mô tả) đã sửa và commit đặc tả trước (`7e72138`) |
| II | TDD | Mỗi tiêu chí nghiệm thu (37 cái) và SC-002, 003, 004 có test tên `TestUSx_ACy_…`, `TestSCxxx_…`; viết test, thấy đỏ rồi mới code (tasks sẽ xếp test trước code) |
| III | Số liệu thật | Test nghiệm thu đọc thẳng file KiotViet mẫu; mọi số trong test lấy từ đặc tả. Không có dữ liệu khách |
| IV | Toàn vẹn dữ liệu | Không xóa cứng (xóa mềm `deleted_at`); nhập file một giao dịch; nhật ký ghi cùng giao dịch; migration goose đánh số; chứng từ sau này chép mã, tên, đơn vị lúc lập (data-model.md) |
| V | Tiền, số lượng, đơn vị | `NUMERIC` + `big.Rat`, không `float`; mọi quy đổi nằm trong `internal/units`; đặc tả này không có tiền, không có làm tròn giá |
| VI | Mở rộng | Bảng "Chừa đường mở rộng" trong data-model.md: giá, tồn, lô, phần dư, hệ số hao, hàng nguyên/lẻ, công trình, người liên quan, chuyến giao, phân quyền đầy đủ; đều thêm bảng hoặc cột mới, không sửa dữ liệu cũ. Không làm trước màn hình của tính năng sau |
| VII | Thu ngân trước | Tìm không dấu dưới 1 giây có test đo. Chưa chạm màn hình bán |
| VIII | Mất mạng không mất đơn | Không áp dụng (chưa có bán hàng) |
| IX | Đơn giản | Một ứng dụng, không SPA, không bước build frontend; 5 thư viện Go + htmx, có lý do; 0 đ/tháng ở 0.1.0 |
| X | Bảo mật | `auth.Can` kiểm ở máy chủ trong mọi handler ghi; test gửi thẳng yêu cầu không qua giao diện (tiêu chí 4.8); mật khẩu bcrypt; khóa trong `.env`; không chuyển Mô tả có giá vốn |
| XI | Phát hành nhỏ | Bản 0.1.0, nghiệm thu bằng file xuất KiotViet (SC-002, SC-005) |
| XII | Luật từ tài liệu chốt | Không đặt luật giá; quyền "Sửa danh mục" theo phan-quyen.md (chủ ✓, còn lại chốt ở đặc tả #2) |
| XIII | Cấu hình được | Nhóm, thương hiệu, đơn vị, thuộc tính là dữ liệu sửa trên màn hình (FR-030); bảng sửa tay là file chủ giữ. Không thêm thiết lập hệ thống |

Chỗ tạm có chủ đích (không phải vi phạm): ở 0.1.0 `auth.Can` xét quyền theo `users.role` (chủ có mọi
quyền, nhân viên chỉ xem), đúng giả định trong đặc tả; đặc tả #2 thay bằng chức vụ và bộ quyền.

## Quyết định khi duyệt kế hoạch

Anh Dũng chốt 13/12/2026 (đã ghi vào spec.md, mục "Quyết định khi duyệt kế hoạch"):

1. **Mã không phân biệt hoa thường**, lưu và hiển thị **in hoa**. Công cụ đổi 20 mã hàng và 4 mã nhóm
   cùng loại chữ thường trong file mẫu sang in hoa.
2. **Xóa hàng giải phóng mọi mã của nó** (mã hiện tại, mã cũ, mã vạch); ~~khôi phục thì kiểm lại tất cả~~ (bỏ khôi phục, sửa 16/12/2026).
3. **Hàng cùng loại**: tên, nhóm, thương hiệu sửa chung ở nhóm cùng loại, đổi cho mọi hàng trong nhóm
   (nhật ký ghi từng hàng).
4. **Đơn vị tính viết thường hết**; gộp đơn vị khác hoa thường thành bản viết thường.
5. **Nơi chạy**: Cloud Run + Neon (research R13).
6. **Nhập file tự tạo mới** nhóm hàng, thương hiệu, đơn vị, tên thuộc tính chưa có; xem trước liệt kê
   các tên sẽ tạo để bắt tên gõ sai; sửa sau trên màn hình danh sách. Đặc tả đổi tiêu chí 2.6, thêm
   tiêu chí 2.9. Mẫu nhập còn 2 trang (`HangHoa`, `DonViQuyDoi`).

## Bổ sung 13/12/2026: câu chuyện 6, đăng nhập an toàn

- **Không thêm thư viện.** Băm mật khẩu vẫn bcrypt (`golang.org/x/crypto`, đã có); đếm lần sai từ
  bảng `login_events` (data-model.md), không dùng bộ đếm trong bộ nhớ vì Cloud Run có thể chạy nhiều
  máy và khởi động lại.
- `auth.Login(ctx, c, username, password, ip, now)` là đường đăng nhập duy nhất: kiểm khóa tạm, kiểm
  mật khẩu, ghi `login_events`, tạo phiên. `now` truyền vào để test khóa 15 phút, phiên 12 giờ / 7
  ngày không phải chờ.
- Danh sách mật khẩu hay bị đoán: file chữ nhúng vào chương trình (`internal/auth/common_passwords.txt`,
  vài trăm mật khẩu phổ biến + từ của cửa hàng như `thuantien`, `chauphu`).
- Địa chỉ mạng: `r.RemoteAddr`; khi `TRUST_PROXY=1` (chạy sau Cloud Run) lấy giá trị **cuối** của
  `X-Forwarded-For` (giá trị đầu do máy khách tự gửi, giả được). Kiểm lại cách Cloud Run ghi tiêu đề
  này khi triển khai staging.
- Tiêu đề bảo mật đặt ở một middleware trong `web`: `X-Frame-Options: DENY`,
  `Content-Security-Policy: frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`,
  `Referrer-Policy: same-origin`. Chống biểu mẫu giả: `http.CrossOriginProtection` (đã có).
- Lệnh `thuantien user passwd|disable|enable -username U` gọi `auth.SetPassword`, `auth.SetActive`
  (cả hai xóa phiên). Trang `/admin/login-log` cần quyền quản trị (chỉ chủ).
- Migration mới `00006_login_security.sql` (không sửa 00002).
- Sửa 13/12/2026 (spec.md tiêu chí 6.1, 6.2, 6.9–6.11): khóa theo cặp tên + địa chỉ, chặn máy lạ khi
  tài khoản bị dò; bỏ khóa theo địa chỉ. Máy quen: cookie `tt_device` (32 byte ngẫu nhiên, HttpOnly,
  1 năm), bảng `trusted_devices` lưu băm. `web` tạo mã máy nếu trình duyệt chưa có rồi truyền vào
  `auth.Login`. Migration `00007_trusted_devices.sql` (bảng mới, thêm `locked_account` vào ràng buộc
  `login_events.result`; không sửa 00006).
- Sửa 14/12/2026 (spec.md FR-004, tiêu chí 3.6, 3.7): SQL vẫn lọc như cũ (đủ hàng), không LIMIT; Go
  tính mức khớp từ tên (chữ thường, có dấu) và `search_text`, xếp ổn định theo mức rồi mã, rồi cắt
  `Limit`. Danh mục vài nghìn hàng nên đọc hết rồi xếp vẫn dưới 1 giây (SC-003). Dò mã dùng chữ đã bỏ dấu.
- Sửa 14/12/2026 (FR-037): log bằng `log/slog` (thư viện chuẩn, không thêm thư viện). Gói
  `internal/applog`: ghi đồng thời ra màn hình và file `<LOG_DIR>/YYYY-MM-DD.log` (`LOG_DIR` trống thì
  `logs`, `LOG_DIR=-` thì chỉ ra màn hình), đổi file khi qua ngày, xóa file quá 30 ngày lúc mở file mới.
  `web` có middleware ghi mỗi yêu cầu một dòng (tài khoản lấy từ phiên, không ghi cookie, không ghi
  thân yêu cầu).
- Sửa 14/12/2026 (tiêu chí 2.10–2.12, contracts/mau-nhap-danh-muc.md): mẫu 1 trang. `catalogfile` đọc
  một trang, gom dòng theo Mã hàng (dòng đầu là hàng, dòng sau là đơn vị), so ô thông tin hàng ở dòng
  đơn vị với dòng đầu; tên cột bỏ `*` cuối khi so. Cấu trúc `File` (Products, Units) giữ nguyên nên
  phần kiểm, so, ghi vào cơ sở dữ liệu không đổi. `kvconvert` ghi qua `catalogfile.Write` nên tự ra 1
  trang. File mẫu để điền: `catalogfile.Template()` dựng từ một `File` ví dụ viết trong code (không
  để file .xlsx trong repo), `GET /catalog/template` (quyền Sửa DM).
- Sửa 14/12/2026 (quyết định giao diện, tiêu chí 2.13, 2.14, 3.8–3.11, 4.9–4.11, FR-038):
  - **Kiểu dáng bản A**: viết lại `internal/web/static/style.css` và `layout.html` (menu ngang mảnh;
    "Nhập file" thành nút trên trang danh sách, bỏ khỏi menu). Trang danh sách: thanh tìm, lọc, nút;
    bảng Mã · Tên (ảnh nhỏ, thuộc tính dưới tên) · Đơn vị · Nhãn; dưới 600px ẩn cột phụ.
  - **Popup**: một `<dialog id="popup">` trong layout và `static/app.js` (JS tự viết, vài chục dòng,
    không thêm thư viện): nút có `hx-get` nạp mảnh vào popup rồi `showModal()`; `cancel` (phím Esc)
    vẫn đóng, bấm ra ngoài không đóng. Cùng một địa chỉ trả trang đủ khi mở thẳng, trả mảnh khi có
    `HX-Request` (như `productList`). Lưu, xác nhận thành công thì máy chủ trả header
    `HX-Trigger: catalog-changed`; app.js đóng popup, bảng `#rows` nghe `catalog-changed from:body`
    để tải lại. Lỗi thì trả lại mảnh form (mã 422) kèm lỗi từng ô; htmx được cấu hình cho thay mảnh
    với 422. Tải file lên qua `hx-encoding="multipart/form-data"`.
  - **Dòng mở chi tiết**: `GET /products/{id}/row` trả `<tr class="detail">` (các tab dựng sẵn ở máy
    chủ, đổi tab bằng app.js, không gọi lại máy chủ). app.js: bấm dòng đang mở thì xóa dòng chi tiết.
    Tab "Lịch sử thay đổi" nạp `GET /products/{id}/history` khi bấm; tới T070 mới có địa chỉ đó nên
    trước đó tab chưa hiện.
  - **Gom nhóm cùng loại** ở `catalog`: `Hit` thêm `FamilyID`, `FamilyCode`, `Attrs` (thuộc tính để
    hiện dưới tên); SQL dò thêm đúng mã nhóm cùng loại → mọi hàng của nhóm ở mức `rankCode`. Hàm mới
    `catalog.Group(hits, sizes, searching)` trả `[]ListRow` (dòng nhóm hoặc dòng hàng): không tìm thì
    mỗi nhóm một dòng gập ở vị trí hàng đầu tiên của nhóm (theo mã); có tìm thì dòng nhóm mở, đứng ở
    vị trí hàng khớp tốt nhất, con giữ thứ tự xếp, ghi "khớp k/n". Số hàng (`listLimit` 300) đếm hàng;
    khi không tìm thì dòng nhóm gập đếm là 1. `GET /families/{id}/rows?status=` trả các dòng con khi
    xổ nhóm gập (mảnh `<tr>`), "Xem cả n" gọi cùng địa chỉ.
  - **Thanh lọc bên trái** (sửa 14/12/2026, tiêu chí 3.12–3.14): một `<form>` ở cột trái, htmx gửi
    khi `change`, đích `#rows`, `hx-replace-url`. Lọc thuộc tính dùng bảng `product_attributes`
    (EXISTS mỗi thuộc tính được chọn); giá trị gợi ý lấy từ các giá trị đang dùng. Ngày thêm hàng theo
    `products.created_at` (giờ Việt Nam). Không thêm thư viện, không đổi cơ sở dữ liệu. Bỏ trang
    `/products/{id}`: phần chi tiết dòng thay thế, nút Sửa mở popup (Phase 6).
  - **Ảnh** (FR-038): gói mới `internal/images`:
    - `Process(data) (Image, error)`: nhận JPEG, PNG, WebP ≤ 10 MB (kiểm bằng nội dung, không tin đuôi
      file); khóa = SHA-256 nội dung gốc (hex); ra 2 JPEG chất lượng 82: `s` cạnh dài 200px, `l` cạnh
      dài ≤ 1200px (ảnh nhỏ hơn không phóng to). Thư viện mới `golang.org/x/image` (giải mã WebP, thu
      nhỏ ảnh `draw.CatmullRom`): phần mở rộng chính thức của Go, thư viện chuẩn không có hai việc này.
    - `Store`: thư mục `IMAGE_DIR` (trống thì `images`, git bỏ qua), tệp `<khóa>/s.jpg`, `<khóa>/l.jpg`,
      ghi tệp tạm rồi đổi tên. Chạy thật: gắn bucket Google Cloud Storage vào Cloud Run làm thư mục
      (Cloud Storage volume mount) và đặt `IMAGE_DIR` tới đó, nên **không cần thư viện Google**. Kiểm
      lại lúc dựng staging.
    - `Fetcher`: tải link ngoài bằng `net/http`, chờ tối đa 20 giây, đọc tối đa 10 MB, chạy 8 link
      cùng lúc. Test dùng `Fetcher` giả, không ra mạng.
    - `GET /images/{key}/{size}` (size `s` hoặc `l`, key 64 ký tự hex): cần đăng nhập,
      `Cache-Control: private, max-age=31536000, immutable`; không có thì 404.
    - Ô ảnh: `<span class="img-box">` kích thước cố định, nền là `static/no-image.svg` (hình giữ chỗ);
      `<img loading="lazy">` nằm trong, app.js nghe sự kiện `error` (bắt ở `document`, capture) thì gỡ
      ảnh để lộ hình giữ chỗ. Hàng không ảnh thì không có thẻ `<img>`.
    - Dữ liệu: migration `00008_product_images.sql` (data-model.md `images`, `product_images`), bỏ cột
      `products.image_urls` (0.1.0 chưa phát hành, dữ liệu máy phát triển nhập lại từ file là có ảnh).
    - Nhập file: cột Hình ảnh là danh sách "tham chiếu ảnh": link `…/images/<khóa>/l.jpg` (khóa đã có
      trong `images`) là ảnh của hệ thống; link khác là link ngoài. Ở bước **xem trước**, link ngoài
      chưa có trong `product_images.source_url` được tải, xử lý và cất vào kho (cất trước vô hại: tệp
      theo khóa nội dung, hủy thì chỉ dư tệp); link lỗi thành cảnh báo của dòng đó. **Xác nhận** mới
      ghi `images`, `product_images`. So khác theo danh sách khóa ảnh, nên nhập lại file xuất hoặc file
      công cụ KiotViet lần hai không báo sửa (tiêu chí 2.3, 2.14). Nhật ký trường "Hình ảnh" ghi danh
      sách khóa cũ, mới.
    - Xuất file: cột Hình ảnh ghi link đầy đủ `<địa chỉ trang>/images/<khóa>/l.jpg`.
    - Chi phí: Cloud Storage Singapore khoảng 0,02 USD/GB/tháng; 2.356 hàng × 2 cỡ ≈ 300–600 MB → dưới
      5.000 đ/tháng.

## Cấu trúc

### Tài liệu (tính năng này)

```text
specs/001-danh-muc-hang-hoa/
├── spec.md
├── plan.md              # file này
├── research.md          # Phase 0
├── data-model.md        # Phase 1
├── quickstart.md        # Phase 1
├── contracts/
│   ├── mau-nhap-danh-muc.md   # mẫu nhập, xuất xlsx
│   ├── cong-cu-chuyen-doi.md  # lệnh kvconvert, bảng sửa tay, báo cáo
│   └── man-hinh.md            # địa chỉ, quyền từng màn hình
├── checklists/requirements.md
└── tasks.md             # Phase 2 (/speckit-tasks)
```

### Mã nguồn (gốc repo)

```text
go.mod                      # module thuantien
.env.example
cmd/
├── thuantien/              # lệnh chính: serve, migrate, user add
└── kvconvert/              # công cụ chuyển KiotViet (HH-09)
internal/
├── units/                  # quy đổi đơn vị, chỗ duy nhất (constitution V, FR-008)
├── textnorm/               # chuẩn hóa chữ: bỏ dấu, chữ thường (FR-004)
├── db/                     # kết nối, giao dịch, NUMERIC ↔ big.Rat
│   └── migrations/         # 00001_….sql (goose, nhúng vào file chạy)
├── auth/                   # tài khoản, phiên, auth.Can
├── audit/                  # ghi nhật ký trong giao dịch
├── catalog/                # hàng, đơn vị, nhóm, cùng loại, chế biến, mã cũ: dịch vụ + SQL
├── catalogfile/            # đọc, ghi mẫu nhập xlsx; so khác; xem trước
├── kiotviet/               # đọc file KiotViet, luật tự động, bảng sửa tay, báo cáo
├── images/                 # ảnh hàng: kiểm, thu nhỏ, kho thư mục, tải link ngoài (FR-038)
└── web/                    # handler, template, static (htmx.min.js, app.js, style.css, no-image.svg)
data/kiotviet/bang-sua-tay.csv
```

Test nằm cạnh mã (kiểu Go: `xxx_test.go`). Test nghiệm thu từng câu chuyện:
`internal/kiotviet/acceptance_test.go` (câu chuyện 1), `internal/catalogfile/acceptance_test.go`
(câu chuyện 2), `internal/catalog/acceptance_test.go` (câu chuyện 3–5),
`internal/web/permission_test.go` (tiêu chí 4.8, qua HTTP thật).

**Quyết định cấu trúc**: một module Go, hai lệnh, gói theo việc. Không chia frontend, backend vì HTML
dựng ở máy chủ. `catalog` không biết Excel; `catalogfile` và `kiotviet` không viết SQL, chỉ gọi
`catalog`.

## Thứ tự làm (gợi ý cho /speckit-tasks)

Mẫu nhập và phần nhập làm **trước** công cụ chuyển đổi (research R12): công cụ ghi file qua chính
`catalogfile`.

1. Nền: `go.mod`, `units` (test SC-004, tiêu chí 4.2), `textnorm`, `db` + migration đầu, bộ khung
   test với PostgreSQL.
2. `catalogfile`: đọc, ghi, kiểm mẫu nhập (contracts/mau-nhap-danh-muc.md), chưa cần cơ sở dữ liệu.
3. Câu chuyện 2: `catalog` (ghi tối thiểu) + `audit` + nhập (xem trước, xác nhận), xuất.
4. Câu chuyện 1: `kiotviet` + `kvconvert`, ghi qua `catalogfile`; test nhập thẳng file kết quả.
5. Câu chuyện 3: tìm, lọc, xem chi tiết; `auth` + `web` tối thiểu.
6. Câu chuyện 4, 5: thêm, sửa, ngừng, xóa, đổi mã; kiểm quyền qua HTTP.
7. Đối chiếu SC-002, đo SC-001, SC-003.

## Theo dõi độ phức tạp

Không có vi phạm constitution cần giải trình.
