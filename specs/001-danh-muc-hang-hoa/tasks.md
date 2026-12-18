---
description: "Danh sách việc: Danh mục hàng hóa (đặc tả #1, bản 0.1.0)"
---

# Việc: Danh mục hàng hóa

**Đầu vào**: `specs/001-danh-muc-hang-hoa/` (spec.md, plan.md, research.md, data-model.md,
contracts/, quickstart.md)

**Mã yêu cầu**: HH-01, HH-02, HH-03, HH-04, HH-06, HH-07, HH-08, HH-09

**Trạng thái**: Đã duyệt (anh Dũng, 13/12/2026)

**Test**: bắt buộc (constitution II, CLAUDE.md "Quy trình bắt buộc" 3). Mỗi tiêu chí nghiệm thu có
test tên `TestUS<x>_AC<y>_…`; mỗi SC đo được có `TestSC00x_…`. Việc test đứng **trước** việc code
của cùng phần; chạy thấy đỏ rồi mới làm việc code.

## Cách đọc

- `[P]`: làm song song được (khác file, không chờ việc chưa xong).
- `[USx]`: thuộc câu chuyện x trong spec.md.
- Ràng buộc của cột ghi một chỗ ở data-model.md; việc trích dạng `data-model.md products.code`, không
  chép lại.
- Đường dẫn theo plan.md, mục "Mã nguồn". Thêm một gói ngoài plan: `internal/testkit/` (nối
  PostgreSQL test, nạp file mẫu) để test các gói dùng chung.
- Test có cơ sở dữ liệu thiếu `TEST_DATABASE_URL` thì **báo lỗi**, không tự bỏ qua (research R10).
- Mỗi việc xong (test xanh + review theo superpowers:requesting-code-review) thì commit và push
  (CLAUDE.md, mục Git).

## Thứ tự câu chuyện

Câu chuyện 1, 2, 3 cùng ưu tiên P1. Làm câu chuyện 2 (mẫu nhập, nhập, xuất) **trước** câu chuyện 1
(công cụ chuyển đổi) vì công cụ ghi file qua chính `catalogfile` (plan.md "Thứ tự làm", research
R12). Tiêu chí 2.1, 2.2 và số liệu của 2.9 cần file do công cụ tạo, nên test của chúng nằm ở phase
câu chuyện 1 (T050).

---

## Phase 1: Chuẩn bị

**Mục đích**: máy phát triển, module Go, file khung.

- [x] T001 Cài Go và PostgreSQL 17 trên Windows, tạo cơ sở dữ liệu `thuantien` và `thuantien_test`,
  tạo `.env` theo specs/001-danh-muc-hang-hoa/quickstart.md mục 1 (việc tay, không commit `.env`)
- [x] T002 Tạo module `thuantien` và thêm thư viện đã duyệt (pgx/v5, goose/v3, excelize/v2,
  golang.org/x/text, golang.org/x/crypto; research.md bảng cuối) trong go.mod
- [x] T003 [P] Tạo .env.example (`DATABASE_URL`, `TEST_DATABASE_URL`, `SESSION_SECRET`, không có giá
  trị thật) và thêm `.env`, `tmp/` vào .gitignore
- [x] T004 [P] Đặt htmx 2.x vào internal/web/static/htmx.min.js và một file CSS đơn giản
  internal/web/static/style.css (ghi phiên bản htmx trong comment đầu file CSS)
- [x] T005 [P] Tạo bảng sửa tay data/kiotviet/bang-sua-tay.csv theo contracts/cong-cu-chuyen-doi.md:
  tiêu đề `loai,ma,cu,moi,ghi_chu`; hai dòng cho `QUE-HAN-CAY` (`doi_don_vi` cây → que, `quy_doi`
  `1 hộp = 140 que`). Đổi 13/12/2026: bảng giờ là `gop_don_vi` m → mét và `quy_doi` `1 hộp = 140 cây`

---

## Phase 2: Nền tảng (chặn mọi câu chuyện)

**Mục đích**: quy đổi, chuẩn hóa chữ và mã, cơ sở dữ liệu, nhật ký, đăng nhập, khung web.

**⚠️ Chưa xong phase này thì chưa làm câu chuyện nào.**

### Quy đổi và chuẩn hóa (không cần cơ sở dữ liệu)

- [x] T006 [P] Viết test internal/units/units_test.go: quy đổi hai chiều cho cả hai kiểu câu
  (data-model.md product_units.big_side, product_units.factor); ví dụ `SH-2X4-12` (1 cây = 6 m),
  `GACH-8080-XO` (1 viên = 0,64 m2), `QUE-HAN` (1 hộp = 140 que); `TestUS4_AC2_SatOng12mRa2Cay`
  (12 m → 2 cây, 2 cây → 12 m, đúng tuyệt đối); quy đi rồi quy về ra đúng số ban đầu (FR-008); đọc
  và viết câu `1 hộp = 140 que`; trọng lượng một đơn vị quy đổi từ data-model.md products.weight_kg
  (5,94 kg/cây → 0,99 kg/m)
- [x] T007 Làm internal/units/units.go bằng `math/big.Rat` cho xanh T006 (không `float64`; chỗ duy
  nhất làm quy đổi, constitution V)
- [x] T008 [P] Viết test internal/textnorm/textnorm_test.go: bỏ dấu, chữ thường, `đ` → `d`, gộp khoảng
  trắng ("Sắt hộp  20x40" → "sat hop 20x40")
- [x] T009 Làm internal/textnorm/textnorm.go (golang.org/x/text) cho xanh T008
- [x] T010 [P] Viết test internal/catalog/normalize_test.go cho `NormalizeCode` (bỏ khoảng trắng đầu
  cuối, in hoa: `satD10-vas` → `SATD10-VAS`; data-model.md product_codes.code) và `NormalizeUnitName`
  (viết thường: `Cây` → `cây`, `M2` → `m2`; data-model.md units.name)
- [x] T011 Làm internal/catalog/normalize.go cho xanh T010

### Cơ sở dữ liệu

- [x] T012 Làm internal/db/db.go (nối pgx pool, `WithTx` chạy hàm trong một giao dịch) và
  internal/db/numeric.go (NUMERIC ↔ `big.Rat` không mất chữ số), kèm test
  internal/db/numeric_test.go viết trước
- [x] T013 Làm internal/testkit/db.go: đọc `TEST_DATABASE_URL` (thiếu thì `t.Fatal` nói rõ), chạy
  migration một lần, mỗi test một giao dịch rollback khi xong (research R10)
- [x] T014 Viết test internal/db/migrations_test.go cho các ràng buộc ở T015–T018: mã chữ thường bị
  từ chối (data-model.md products.code, product_families.code, product_codes.code); đơn vị chữ hoa bị
  từ chối (data-model.md units.name); trùng mã chưa giải phóng bị từ chối, trùng mã đã giải phóng
  được (data-model.md product_codes.released_at, barcodes.released_at); nguyên liệu là chính nó hoặc
  là hàng chế biến bị trigger chặn (data-model.md product_recipes.material_id); trùng thuộc tính
  trong nhóm cùng loại bị chặn (data-model.md products.attr_signature)
- [x] T015 Viết migration internal/db/migrations/00001_lists.sql: `categories`, `brands`, `units`,
  `attributes` (data-model.md categories.parent_id, categories.name, brands.name, units.name,
  attributes.name)
- [x] T016 Viết migration internal/db/migrations/00002_users.sql: `users`, `sessions` (data-model.md
  users.username, users.role, sessions.token_hash)
- [x] T017 Viết migration internal/db/migrations/00003_products.sql: `product_families`, `products`,
  `product_attributes`, `product_units`, `product_recipes` (kèm trigger), `product_codes`, `barcodes`
  (data-model.md product_families.code, products.code, products.name, products.category_id,
  products.base_unit_id, products.weight_kg, products.image_urls, products.family_id,
  products.attr_signature, products.is_made_to_order, products.status, products.deleted_at,
  products.search_text, product_attributes.attribute_id, product_units.unit_id,
  product_units.big_side, product_units.factor, product_recipes.product_id,
  product_recipes.material_id, product_recipes.material_qty, product_codes.code,
  product_codes.kind, product_codes.product_unit_id, product_codes.released_at, barcodes.barcode,
  barcodes.product_unit_id, barcodes.released_at)
- [x] T018 Viết migration internal/db/migrations/00004_audit_import.sql: `audit_log`,
  `import_batches` (data-model.md audit_log.action, audit_log.entity_type, audit_log.old_value,
  audit_log.new_value, audit_log.import_batch_id, import_batches.status,
  import_batches.file_content, import_batches.skip_error_rows), nhúng mọi migration bằng `embed`
  trong internal/db/migrate.go; chạy cho xanh T014

### Nhật ký

- [x] T019 [P] Viết test internal/audit/audit_test.go: dòng nhật ký ghi trong cùng giao dịch (rollback
  thì không còn dòng nào); giá trị cũ, mới dạng JSONB có `id` và `text` (data-model.md
  audit_log.old_value, audit_log.new_value); `create`, `delete`, `restore` chép toàn bộ hàng
- [x] T020 Làm internal/audit/audit.go (một hàm `Record(ctx, tx, Entry)` là đường ghi nhật ký duy
  nhất) cho xanh T019

### Tài khoản tối thiểu, khung web

- [x] T021 [P] Viết test internal/auth/auth_test.go: mật khẩu bcrypt; phiên lưu băm của token
  (data-model.md sessions.token_hash); `auth.Can`: chủ có mọi quyền, nhân viên chỉ "Xem"
  (data-model.md users.role; contracts/man-hinh.md mục quyền)
- [x] T022 Làm internal/auth/users.go, internal/auth/sessions.go, internal/auth/can.go cho xanh T021
- [x] T023 Viết test internal/web/login_test.go: chưa đăng nhập thì chuyển về `/login`; đăng nhập
  đúng, sai; đăng xuất; thiếu quyền thì `403` và trang "Anh/chị không có quyền …"
- [x] T024 Làm internal/web/server.go (định tuyến `net/http` Go 1.22+, middleware đăng nhập, gắn
  `http.CrossOriginProtection`, hàm `requirePerm`), internal/web/login.go, internal/web/templates/
  layout.html, login.html, forbidden.html cho xanh T023
- [x] T025 Làm cmd/thuantien/main.go: lệnh `serve`, `migrate`, `user add -username -role` (đọc
  `.env`; mật khẩu hỏi khi chạy, không nhận qua tham số)

### Danh sách chung và đọc hàng (dùng cho mọi câu chuyện)

- [x] T026 [P] Viết test internal/catalog/lists_test.go: tìm hoặc tạo nhóm theo đường dẫn
  `SẮT THÉP>>SẮT HỘP` (tạo cấp còn thiếu), thương hiệu, đơn vị, thuộc tính, so không phân biệt hoa
  thường (`hoa sen` dùng lại `Hoa Sen`); mỗi tên tạo mới có dòng nhật ký
- [x] T027 Làm internal/catalog/lists.go cho xanh T026 (data-model.md categories.parent_id,
  categories.name, brands.name, units.name, attributes.name)
- [x] T028 Làm internal/catalog/product.go (kiểu `Product` đầy đủ: đơn vị quy đổi, thuộc tính, mã cũ,
  mã vạch, công thức, nhóm cùng loại) và internal/catalog/store.go (đọc một hàng theo id, theo mã;
  đọc mọi hàng chưa xóa), kèm test internal/catalog/store_test.go viết trước; hàm tính
  `attr_signature` và `search_text` (data-model.md products.attr_signature, products.search_text)
  nằm ở đây

**Mốc**: nền xong, bắt đầu các câu chuyện.

---

## Phase 3: Câu chuyện 2 - Nhập và xuất theo mẫu của hệ thống (P1) 🎯 MVP

**Mục tiêu**: đọc, ghi, kiểm mẫu 2 trang (contracts/mau-nhap-danh-muc.md); xem trước; ghi đủ cả hoặc
không gì cả; xuất.

**Kiểm độc lập**: với file nhỏ dựng trong test, nhập vào hệ thống trống, xuất ra, nhập lại; số liệu
thật của 2.1, 2.2, 2.9 kiểm ở T050.

### Test câu chuyện 2 (viết trước, thấy đỏ)

- [x] T029 [P] [US2] Viết test internal/catalogfile/file_test.go (không cần cơ sở dữ liệu): ghi rồi đọc
  lại ra y hệt; đọc theo tên cột, thứ tự cột không quan trọng, cột thừa được báo; số đọc theo giá trị
  ô (`6` và `6.000` là một, `0.64` dạng chữ); cột Thuộc tính `TÊN:giá trị|…`; mã đổi in hoa, đơn vị
  đổi viết thường khi đọc (quy tắc 0); nhiều hình ảnh, nhiều mã cũ cách nhau dấu phẩy
- [x] T030 [P] [US2] Viết test internal/catalogfile/validate_test.go cho dòng lỗi kiểm được chỉ từ
  file (quy tắc 5): thiếu mã; mã trùng trong file; thiếu tên, nhóm, đơn vị cơ bản; cột Thuộc tính sai
  dạng; đơn vị quy đổi trùng đơn vị cơ bản; "Đơn vị lớn" không phải đơn vị cơ bản hay chính đơn vị
  dòng; N không phải số dương; hàng cùng mã nhóm khác tên, nhóm hoặc thương hiệu
- [x] T031 [US2] Viết test nghiệm thu internal/catalogfile/acceptance_test.go với file nhỏ dựng trong
  test (vài hàng sắt hộp, một hàng chế biến, một hàng có đơn vị quy đổi):
  `TestUS2_AC3_XuatNhapLai0Sua`, `TestUS2_AC4_SuaTrongLuong1Hang` (`SH-2X4-14` 6,87 → 6,9: 1 hàng
  sửa, chỉ rõ trường và giá trị cũ, mới), `TestUS2_AC5_HangKhongCoTrongFileGiuNguyen`,
  `TestUS2_AC6_DongLoiKhongGhi` (thiếu mã, mã trùng trong file, nguyên liệu không có, nguyên liệu là
  hàng chế biến; chọn "bỏ qua các dòng lỗi" thì ghi phần còn lại),
  `TestUS2_AC7_HuyHoacLoiGiuaChungDanhMucYNhuCu`, `TestUS2_AC8_NhatKyLanNhap`,
  `TestUS2_AC9_TuTaoTenMoi` (xem trước liệt kê từng tên sẽ tạo kèm số hàng, vd thương hiệu "Hoa Sem",
  1 hàng; xác nhận thì tạo)
- [x] T032 [P] [US2] Viết test internal/web/import_test.go: tải file lên → trang xem trước (số thêm,
  sửa, không đổi; từng trường sửa; "Sẽ tạo mới"; dòng lỗi) → xác nhận hoặc hủy; tải file xuất về có
  tên `DanhMucHangHoa_<yyyyMMdd-HHmm>.xlsx`

### Làm câu chuyện 2

- [x] T033 [US2] Làm internal/catalogfile/model.go và internal/catalogfile/read.go (excelize, đọc giá
  trị ô thô; áp quy tắc 0) cho phần đọc của T029
- [x] T034 [US2] Làm internal/catalogfile/write.go (2 trang `HangHoa`, `DonViQuyDoi`; sắp theo mã;
  số ghi dạng ô số, không làm tròn) cho xanh T029
- [x] T035 [US2] Làm internal/catalogfile/validate.go cho xanh T030
- [x] T036 [US2] Làm internal/catalogfile/diff.go: so file với danh mục đang có (đọc qua `catalog`)
  theo Mã hàng, hàng chưa xóa; đơn vị quy đổi, thuộc tính, mã cũ so như một phần của hàng (quy tắc
  1–4); kiểm thêm dòng lỗi cần danh mục: mã trùng mã, mã cũ, mã vạch của hàng khác; nguyên liệu không
  có, là hàng chế biến hoặc chính nó; trùng toàn bộ thuộc tính trong nhóm cùng loại; lập danh sách tên
  sẽ tạo mới kèm số hàng. Ra kiểu `Preview`
- [x] T037 [US2] Làm internal/catalog/import.go: ghi một `Preview` đã xác nhận trong **một** giao dịch,
  kiểm lại trong giao dịch (research R11); tạo tên còn thiếu qua `lists.go`; ghi hàng, nhóm cùng loại,
  thuộc tính, đơn vị quy đổi, mã cũ, mã vạch, công thức; nhật ký từng thay đổi qua `audit.Record` gắn
  `import_batch_id`; cập nhật bản ghi lần nhập (data-model.md import_batches.status,
  import_batches.skip_error_rows, import_batches.file_content; product_codes.kind) cho xanh T031
- [x] T038 [US2] Làm internal/catalog/export.go (mọi hàng chưa xóa, cả hàng đã ngừng; data-model.md
  products.deleted_at) và nối với `catalogfile.Write` cho xanh `TestUS2_AC3`
- [x] T039 [US2] Làm internal/web/catalog_import.go, internal/web/catalog_export.go và
  internal/web/templates/import_upload.html, import_preview.html theo contracts/man-hinh.md
  (`/catalog/import`, `/catalog/import/{batch}/confirm`, `/catalog/import/{batch}/cancel`,
  `/catalog/export`; ghi cần "Sửa DM", xuất cần "Xem") cho xanh T032

**Mốc**: nhập, xuất chạy được trên file mẫu nhỏ.

---

## Phase 4: Câu chuyện 1 - Chuyển danh mục từ KiotViet sang (P1) 🎯 MVP

**Mục tiêu**: lệnh `kvconvert` đổi file KiotViet sang mẫu nhập, áp luật tự động và bảng sửa tay, ra
báo cáo 7 trang (contracts/cong-cu-chuyen-doi.md).

**Kiểm độc lập**: chạy trên docs/du-lieu-mau/DanhSachSanPham_KV12122026-154332-781.xlsx, so với số
trong spec.md; nhập thẳng file kết quả vào hệ thống trống.

### Test câu chuyện 1 (viết trước, thấy đỏ)

- [x] T040 [P] [US1] Viết test internal/kiotviet/read_test.go: `TestUS1_AC8_ThieuCot` (file thiếu cột
  thì dừng, nêu từng cột thiếu, không tạo file); đọc đủ 15 cột cần có; bỏ cột `Mô tả`, giá, tồn
- [x] T041 [P] [US1] Viết test internal/kiotviet/fixes_test.go: đọc bảng sửa tay ba loại `gop_don_vi`,
  `doi_don_vi`, `quy_doi`; `ma`, `cu`, `moi` không phân biệt hoa thường; dòng không áp được thì vào
  báo cáo, không dừng
- [x] T042 [US1] Viết test nghiệm thu internal/kiotviet/acceptance_test.go trên file mẫu thật:
  `TestUS1_AC1_SoLieuTongHop` (2.356 hàng, 213 chế biến, 157 hàng có 174 đơn vị quy đổi, 100 nhóm
  dưới 15 nhóm cấp 1, 29 thương hiệu, 122 mã vạch), `TestUS1_AC2_SatHop6m` (`SH-2X4-12`: 1 cây = 6 mét sau sửa tay,
  `SH-2X4-12-MET` thành mã cũ; đủ 67 đơn vị), `TestUS1_AC3_GachVien` (1 viên = 0,64 m2),
  `TestUS1_AC4_ComboThanhCheBien` (`TON-HS-SV-4D` ← `TON-HS-PHANG-4D`, 1),
  `TestUS1_AC5_Gop23DonVi` (31 cách viết → 23 đơn vị viết thường, 22 sau sửa tay; báo cáo có số hàng mỗi đơn vị),
  `TestUS1_AC6_QueHan140` (với T005: `QUE-HAN` 1 hộp = 140 cây), `TestUS1_AC7_ChayLaiApLaiSuaTay`
  (chạy hai lần ra cùng nội dung; file gốc không đổi, FR-023); mã chữ thường thành in hoa (20 mã
  hàng, 4 mã nhóm cùng loại, trang `DoiMa`); không có cột Mô tả trong kết quả
- [x] T043 [P] [US1] Viết test cmd/kvconvert/main_test.go: mã thoát `0` (xong, kể cả có dòng lỗi),
  `1` (thiếu cột, không đọc được), `2` (sai tham số)

### Làm câu chuyện 1

- [x] T044 [US1] Làm internal/kiotviet/read.go (đọc theo tên cột, kiểm đủ cột) cho xanh T040
- [x] T045 [US1] Làm internal/kiotviet/convert.go: dòng hàng → `HangHoa`; dòng có `Mã ĐVT Cơ bản` →
  `DonViQuyDoi` (mã KiotViet thành Mã cũ, mã vạch đi theo); combo → Nguyên liệu, Số lượng; `Mã HH Liên
  quan` → Mã nhóm cùng loại; trọng lượng 0 hoặc trống → trống, trọng lượng dòng đơn vị bỏ; bỏ khoảng
  trắng đầu cuối và quanh `>>`; ra kiểu của `catalogfile`
- [x] T046 [US1] Làm internal/kiotviet/rules.go: ba luật tự động (đơn vị viết thường và gộp; mã in hoa;
  `m` 0.167 với `CHIỀU DÀI:6000mm` → 1 [đơn vị cơ bản] = 6 m)
- [x] T047 [US1] Làm internal/kiotviet/fixes.go: áp bảng sửa tay **sau** luật tự động, ghi đã áp vào
  đâu hoặc vì sao không áp cho xanh T041
- [x] T048 [US1] Làm internal/kiotviet/report.go: 7 trang `TongHop`, `QuyDoi`, `DonVi`, `DoiMa`,
  `NghiHangDat`, `SuaTay`, `Loi`; ghi file kết quả qua `catalogfile.Write`; cho xanh T042
- [x] T049 [US1] Làm cmd/kvconvert/main.go (`-in`, `-fixes`, `-out`, `-report`) cho xanh T043
- [x] T050 [US1] Viết test và làm internal/testkit/sample.go (chạy công cụ trên file mẫu rồi nhập vào
  cơ sở dữ liệu test, dùng lại cho câu chuyện 3–5) cùng test internal/kiotviet/import_e2e_test.go:
  `TestUS2_AC1_NhapFileMau2356Hang`, `TestUS2_AC2_SatHopSauKhiNhap` (đủ các trường của `SH-2X4-12`
  trong tiêu chí 2.2), `TestUS2_AC9_XemTruocTaoMoi100Nhom` (121 nhóm, 29 thương hiệu, 22 đơn vị, 23
  thuộc tính; đặc tả sửa 13/12/2026 sau khi đếm lại). Làm thành một test
  `TestUS2_AC1_AC2_AC9_NhapFileMau`

**Mốc**: từ file KiotViet tới danh mục trong hệ thống chạy được.

---

## Phase 4b: Câu chuyện 6 - Đăng nhập an toàn (P1)

**Mục tiêu**: khóa tạm khi đoán mật khẩu, mật khẩu đủ mạnh, phiên hết hạn và bị hủy đúng lúc, nhật ký
đăng nhập, tiêu đề bảo mật (spec.md câu chuyện 6, FR-031–FR-036; plan.md "Bổ sung 13/12/2026").

**Kiểm độc lập**: gửi thẳng yêu cầu đăng nhập qua `httptest`; thời gian truyền vào, không chờ thật.

### Test câu chuyện 6 (viết trước, thấy đỏ)

- [x] T077 [US6] Viết migration internal/db/migrations/00006_login_security.sql (data-model.md
  `sessions.created_at`, `sessions.last_seen_at`, `login_events`) cùng test trong
  internal/db/migrations_test.go: `login_events` không sửa, xóa, truncate được
- [x] T078 [P] [US6] Viết test internal/auth/password_test.go `TestUS6_AC5_MatKhauManh` (dưới 10 ký
  tự, trùng tên đăng nhập không phân biệt hoa thường, mật khẩu trong danh sách đều bị từ chối, có lý
  do). Sửa test cũ của `CreateUser` từ 8 lên 10 ký tự theo FR-032 (đặc tả đổi, không phải sửa test
  cho qua)
- [x] T079 [P] [US6] Viết test internal/auth/login_test.go: `TestUS6_AC1_Khoa5LanSai` (lần 6 gõ đúng
  vẫn bị chặn; sau 15 phút vào được; tên không có cũng cùng lời báo), `TestUS6_AC2_KhoaDiaChi20Lan`
  (20 tên khác nhau từ một địa chỉ; địa chỉ khác vẫn vào), `TestUS6_AC3_DungThiDemVe0`,
  `TestUS6_AC6_NhatKyDangNhap` (đủ 4 kết quả, không có mật khẩu)
- [x] T080 [P] [US6] Viết test internal/auth/sessions_test.go: `TestUS6_AC7_PhienHetHan` (12 giờ
  không thao tác; 7 ngày dù vẫn dùng), `TestUS6_AC4_DoiMatKhauKhoaTaiKhoanHuyPhien`
- [x] T081 [P] [US6] Viết test internal/web/login_security_test.go: khóa tạm qua HTTP (lời báo giống
  nhau), đăng nhập lại thì cookie cũ hết dùng (tiêu chí 6.3), `/admin/login-log` chỉ chủ xem,
  `TestUS6_AC8_TieuDeVaBieuMauGia` (đủ 4 tiêu đề trên mọi trang; POST có `Origin` khác bị 403);
  địa chỉ lấy từ `X-Forwarded-For` chỉ khi `TRUST_PROXY=1`

### Làm câu chuyện 6

- [x] T082 [US6] Làm internal/auth/password.go (+ common_passwords.txt nhúng) cho xanh T078
- [x] T083 [US6] Làm internal/auth/login.go (`Login`, đếm từ `login_events`), sửa
  internal/auth/sessions.go (hạn 12 giờ / 7 ngày, `last_seen_at`), `SetPassword`, `SetActive` trong
  internal/auth/users.go cho xanh T079, T080
- [x] T084 [US6] Sửa internal/web/login.go dùng `auth.Login`; middleware tiêu đề trong
  internal/web/server.go; internal/web/admin.go + templates/login_log.html (`/admin/login-log`) cho
  xanh T081
- [x] T085 [US6] Thêm `user passwd|disable|enable` vào cmd/thuantien/main.go (mật khẩu hỏi khi chạy,
  qua `auth.SetPassword`); cập nhật quickstart.md

- [x] T086 [US6] Viết migration internal/db/migrations/00007_trusted_devices.sql (data-model.md
  trusted_devices, login_events.result) cùng test trong internal/db/migrations_test.go
- [x] T087 [US6] Sửa test theo tiêu chí 6.1, 6.2 sửa 13/12/2026 và viết test 6.9–6.11 trong
  internal/auth/login_test.go: `TestUS6_AC1_*` (khóa cặp tên + địa chỉ), thay
  `TestUS6_AC2_KhoaDiaChi20Lan` bằng `TestUS6_AC2_KhoaChiDungTenVaDiaChi`, `TestUS6_AC9_ChanMayLa`,
  `TestUS6_AC10_MayQuen`, `TestUS6_AC11_NhatKyChanMayLa`; sửa internal/web/login_security_test.go
  (cookie `tt_device`; bỏ test khóa theo địa chỉ)
- [x] T088 [US6] Sửa internal/auth/login.go (hai lớp khóa, máy quen), internal/auth/users.go (bỏ máy
  quen khi đổi mật khẩu, khóa), internal/web/login.go (cookie `tt_device`) cho xanh T086, T087

**Mốc**: đăng nhập chịu được đoán mật khẩu; chủ đổi mật khẩu, khóa tài khoản được.

---

## Phase 5: Câu chuyện 3 - Xem và tìm hàng (P1) 🎯 MVP

**Mục tiêu**: danh sách, tìm không dấu, lọc, trang chi tiết.

**Kiểm độc lập**: trên danh mục nạp từ file mẫu (T050), tìm và lọc, so với file.

### Test câu chuyện 3 (viết trước, thấy đỏ)

- [x] T051 [P] [US3] Viết test nghiệm thu internal/catalog/acceptance_us3_test.go (gói `catalog_test`,
  dùng `testkit.LoadSample`): `TestUS3_AC1_TimSatHop20x40` (đúng 7 hàng, kể tên trong tiêu chí),
  `TestUS3_AC2_TimMaCuDonVi` (ghi chú "mã cũ của đơn vị m"), `TestUS3_AC3_LocNhomGomNhomCon`,
  `TestUS3_AC4_ChiTietVaHangCungLoai` (18 hàng cùng loại), `TestUS3_AC5_NguyenLieuCo3HangCheBien`;
  thêm: gõ mã chữ thường vẫn ra; hàng đã ngừng không có trong tìm mặc định
- [x] T052 [P] [US3] Viết test `TestSC003_TimDuoi1Giay` ("sat hop 20x40" trên 2.356 hàng dưới 1
  giây); đặt làm test con trong internal/catalog/acceptance_us3_test.go để khỏi nạp mẫu lần nữa
- [x] T053 [P] [US3] Viết test internal/web/products_view_test.go: `/products` trả trang đủ và trả
  mảnh bảng khi có header `HX-Request`; `/products/{id}`; mã hiện in hoa, đơn vị viết thường; nhân
  viên xem được

### Làm câu chuyện 3

- [x] T054 [US3] Làm internal/catalog/search.go: mọi từ gõ vào có trong data-model.md
  products.search_text, hợp với khớp đúng hoặc đầu mã, mã cũ, mã vạch (data-model.md
  product_codes.kind, product_codes.product_unit_id, barcodes.barcode), khớp mã xếp trước; lọc nhóm
  (đệ quy, data-model.md categories.parent_id), thương hiệu, trạng thái (data-model.md
  products.status, products.is_made_to_order; hàng chế biến là có dòng `product_recipes`); luôn lọc
  data-model.md products.deleted_at; cho xanh T051 phần tìm, lọc và T052
- [x] T055 [US3] Làm internal/catalog/detail.go: câu quy đổi và trọng lượng từng đơn vị qua
  `internal/units`; thuộc tính; hàng cùng loại; nguyên liệu, hoặc các hàng chế biến dùng nó; mã cũ;
  cho xanh T051 phần chi tiết
- [x] T056 [US3] Làm internal/web/products.go và internal/web/templates/product_list.html (mảnh bảng
  là block `rows` trong file này), product_detail.html (ô tìm `hx-trigger="input changed delay:200ms"`; nhãn "hàng
  đặt", "chế biến"; nút sửa chỉ hiện khi có quyền) cho xanh T053

**Mốc**: MVP xong: chuyển, nhập, xuất, xem, tìm. Có thể dừng ở đây để anh Dũng kiểm trên dữ liệu thật
(SC-005).

---

## Phase 5b: Sửa sau khi anh Dũng dùng thử MVP (14/12/2026)

- [x] T089 [US3] Viết test tiêu chí 3.6, 3.7 (thêm test con trong internal/catalog/acceptance_us3_test.go)
  và test mức khớp trên dữ liệu tự tạo trong internal/catalog/search_test.go
- [x] T090 [US3] Sửa internal/catalog/search.go theo FR-004 sửa 14/12/2026 (mức khớp, dò mã bỏ dấu)
  cho xanh T089
- [x] T091 Viết test internal/web: menu không có link `/lists/categories`, `/products/deleted` khi trang
  chưa có; sửa internal/web/templates/layout.html; sửa dòng báo khởi động in sai địa chỉ trong
  cmd/thuantien/main.go. Phase 6 thêm lại link "Nhóm, thương hiệu, đơn vị" (T064), Phase 7 thêm lại
  "Hàng đã xóa" (T070)
- [x] T092 Viết test và làm internal/applog (FR-037: ra màn hình và file theo ngày, xóa file quá 30
  ngày); thêm `logs/` vào .gitignore, `LOG_DIR` vào .env.example
- [x] T093 Viết test và làm middleware log yêu cầu trong internal/web (FR-037: không có cookie, mật khẩu
  trong log); đổi `log.Printf` sang `slog`; nối vào cmd/thuantien/main.go
- [x] T094 [US2] Sửa test internal/catalogfile theo mẫu 1 trang (contracts/mau-nhap-danh-muc.md sửa
  14/12/2026) và viết test tiêu chí 2.11, 2.12: dòng đơn vị trống hoặc chép y hệt, khác thì lỗi đúng
  dòng và cột; file 2 trang lỗi; tiêu đề bỏ `*` đọc được; thiếu cột báo tên cột; xuất rồi nhập lại 0
  thêm 0 sửa
- [x] T095 [US2] Sửa internal/catalogfile/model.go, read.go, write.go cho xanh T094; sửa test, mã của
  internal/kiotviet, cmd/kvconvert, internal/testkit, internal/web còn dùng trang `DonViQuyDoi`
- [x] T096 [US2] Viết test tiêu chí 2.10 (file mẫu 1 trang, có dấu `*`, đủ trường hợp, nhập 0 lỗi) và
  làm internal/catalogfile/template.go
- [x] T097 [US2] Viết test web và làm `GET /catalog/template`, nút "Tải file mẫu" ở
  internal/web/templates/import.html; sửa quickstart.md nếu lệch

---

## Phase 5c: Giao diện bản A, gom nhóm cùng loại, popup, ảnh hàng (14/12/2026)

**Mục tiêu**: theo "Quyết định giao diện (14/12/2026)" trong spec.md và plan.md "Sửa 14/12/2026"
(giao diện). Làm trước Phase 6 để form thêm, sửa làm thẳng trong popup.

**Kiểm độc lập**: mở danh sách trên máy tính và điện thoại; xổ nhóm, mở dòng, nhập file trong popup;
nhập file KiotViet có ảnh, xem ảnh và hình giữ chỗ.

### Khung giao diện

- [x] T098 Viết test internal/web (layout có `<dialog id="popup">`, nạp `/static/app.js`; menu không có
  "Nhập file"; trang danh sách có nút Nhập file, Xuất Excel, + Thêm hàng theo quyền) rồi làm
  internal/web/templates/layout.html, product_list.html, static/style.css (bản A), static/app.js
  (mở, đóng popup, `catalog-changed`, cho htmx thay mảnh với mã 422, dòng mở, đổi tab, ảnh lỗi);
  sửa internal/web/menu_test.go nếu lệch (báo anh Dũng nếu phải đổi điều test đang kiểm)

### Gom nhóm cùng loại, dòng mở chi tiết (câu chuyện 3)

- [x] T099 [P] [US3] Viết test nghiệm thu tiêu chí 3.8, 3.9, 3.10 trong
  internal/catalog/acceptance_us3_test.go (nhóm `SH-13X26-9` gập 18 hàng; "sat hop 20x40" ra 7 hàng
  dưới 4 nhóm, khớp 2/18 ×3 và 1/17, nhóm ở vị trí hàng khớp tốt nhất; gõ `SH-13X26-9` ra cả 18) và
  test `catalog.Group` trên dữ liệu tự tạo trong internal/catalog/group_test.go
- [x] T100 [US3] Làm internal/catalog/search.go (thêm `FamilyID`, `FamilyCode`, `Attrs` vào `Hit`; dò
  đúng mã nhóm cùng loại, data-model.md product_families.code) và internal/catalog/group.go
  (`Group`, số hàng mỗi nhóm) cho xanh T099; T089 vẫn xanh
- [x] T101 [P] [US3] Viết test internal/web/products_view_test.go: danh sách có dòng nhóm gập, tìm thì
  dòng nhóm mở "khớp k/n" và nút "Xem cả n"; `GET /families/{id}/rows`; `GET /products/{id}/row` trả
  `<tr class="detail">` có 4 tab (Thông tin, Đơn vị quy đổi, Hàng cùng loại, Chế biến) và nút "Mở
  trang riêng" (tiêu chí 3.11); số hàng đếm đúng với `listLimit`
- [x] T102 [US3] Làm internal/web/products.go, internal/web/families.go (phần xem) và templates
  product_list.html (khối `rows`, dòng nhóm, dòng hàng), product_row.html cho xanh T101

### Nhập file trong popup (câu chuyện 2)

- [x] T103 [P] [US2] Viết test internal/web/import_test.go tiêu chí 2.13: `GET /catalog/import` kèm
  `HX-Request` trả mảnh (không có `<html>`); tải file lên kèm `HX-Request` trả mảnh xem trước; xác
  nhận kèm `HX-Request` trả header `HX-Trigger: catalog-changed`; hủy trả mảnh đóng; mở thẳng vẫn ra
  trang đủ như cũ (test cũ vẫn xanh)
- [x] T104 [US2] Sửa internal/web/catalog_import.go, templates/import.html (tách khối dùng chung cho
  trang đủ và popup) cho xanh T103

### Ảnh hàng (FR-038)

- [x] T105 [P] Viết test internal/images/images_test.go: `Process` nhận JPEG, PNG, WebP (ảnh tạo trong
  test), ra `s` cạnh dài 200px và `l` ≤ 1200px, ảnh nhỏ không phóng to, khóa SHA-256 giống nhau cho
  cùng nội dung, từ chối file khác loại (kể cả đổi đuôi) và file > 10 MB; `Store` ghi rồi đọc lại;
  `HTTPFetcher` với `httptest.Server` (quá giờ, quá cỡ, mã 404 đều thành lỗi có lời báo tiếng Việt)
- [x] T106 Làm internal/images (images.go, store.go, fetch.go), thêm `golang.org/x/image` vào go.mod,
  `IMAGE_DIR` vào .env.example, `images/` vào .gitignore cho xanh T105
- [x] T107 Viết migration internal/db/migrations/00008_product_images.sql (data-model.md
  images.key, product_images.position, product_images.image_key, product_images.source_url; bỏ
  products.image_urls) kèm test trong internal/db/migrations_test.go viết trước
- [x] T108 [P] [US2] Viết test tiêu chí 2.14 trong internal/catalogfile/acceptance_test.go với
  `Fetcher` giả: link ngoài được chép (có dòng `product_images`, tệp trong kho); link lỗi thành cảnh
  báo ở xem trước, hàng vẫn nhập; xuất rồi nhập lại 0 sửa; nhập lại file công cụ KiotViet lần hai 0
  sửa, không tải lại; hủy thì không có dòng `product_images`. Sửa test cũ còn dùng `image_urls`
- [x] T109 [US2] Sửa internal/catalog (input.go, save.go, store.go, import.go: ảnh là danh sách khóa,
  so khác, nhật ký trường "Hình ảnh"), internal/catalogfile (import.go: giải tham chiếu ảnh ở xem
  trước; write.go: link ảnh đầy đủ), internal/testkit (`Fetcher` giả cho mẫu), internal/web (truyền
  `Store`, `Fetcher`, địa chỉ trang khi xuất), cmd/thuantien/main.go (đọc `IMAGE_DIR`) cho xanh T108
  và mọi test cũ
- [x] T110 [P] Viết test internal/web/images_test.go: `GET /images/{key}/s` cần đăng nhập (chưa đăng
  nhập bị từ chối, tiêu chí 4.10), header `Cache-Control`, key sai dạng hoặc không có thì 404; dòng
  hàng có ảnh có `<img>` trong `.img-box`, hàng không ảnh có `.img-box` không `<img>` (tiêu chí 4.11)
- [x] T111 Làm internal/web/images.go, static/no-image.svg, ô ảnh ở product_list.html,
  product_row.html, product_detail.html cho xanh T110; chạy thử trên trình duyệt: ảnh lỗi hiện hình
  giữ chỗ, dòng không lệch

**Mốc**: danh sách bản A, nhóm gập và mở, dòng mở chi tiết, nhập file trong popup, ảnh và hình giữ
chỗ chạy được. Anh Dũng dùng thử trước khi sang Phase 6.

---

## Phase 5d: Thanh lọc bên trái, bỏ trang riêng (sửa 14/12/2026)

**Mục tiêu**: tiêu chí 3.11 (sửa), 3.12–3.14; FR-004 (lọc thuộc tính, ngày thêm hàng). Làm trước Phase 6.

- [x] T112 [US3] Viết test internal/catalog: `SearchQuery` lọc nhiều thương hiệu (hoặc), giá trị thuộc
  tính (trong một thuộc tính là hoặc, giữa các thuộc tính là và), loại hàng (hàng đặt, chế biến),
  ngày thêm hàng (từ, đến), trạng thái `deleted`; `FilterOptions` trả thuộc tính và các giá trị đang
  dùng (tiêu chí 3.13, 3.14)
- [x] T113 [US3] Làm internal/catalog/search.go, internal/catalog/filters.go cho xanh T112
- [x] T114 [US3] Viết test internal/web: trang danh sách có thanh lọc bên trái đủ mục (3.12), không có
  nút áp dụng, form lọc gửi khi đổi, tham số ghi vào địa chỉ trang, "Bỏ lọc"; "Đã xóa" chỉ quản trị
  viên thấy và gửi thẳng tham số cũng không lộ hàng đã xóa (3.14); dòng mở chi tiết không còn "Mở
  trang riêng"; `GET /products/{id}` trả 404 (3.11 sửa); chi tiết hàng đã xóa ghi lúc xóa
- [x] T115 [US3] Làm internal/web/products.go, templates product_list.html (thanh lọc), product_row.html,
  static/style.css (hai cột cuộn riêng, thu vào nút "Bộ lọc" dưới 600px), bỏ product_detail.html và
  route `/products/{id}`; chuyển test cũ của trang riêng sang phần chi tiết dòng (cùng tiêu chí 3.4,
  3.5) cho xanh T114; chạy thử trên trình duyệt

**Mốc**: lọc ở thanh bên trái, đổi là lọc ngay. Anh Dũng dùng thử.

---

## Phase 6: Câu chuyện 4 - Thêm và sửa hàng (P2)

**Mục tiêu**: thêm, sửa từng hàng; sửa chung nhóm cùng loại; sửa danh sách chung; kiểm quyền ở máy
chủ.

**Kiểm độc lập**: thêm, sửa vài hàng rồi kiểm khi xem, khi tìm, trong nhật ký.

### Test câu chuyện 4 (viết trước, thấy đỏ)

- [x] T057 [P] [US4] Viết test nghiệm thu internal/catalog/acceptance_us4_test.go:
  `TestUS4_AC1_TrungMaHoacMaCu` (`SH-2X4-12`, `SH-2X4-12-MET`, cả gõ chữ thường; báo trùng với hàng
  nào), `TestUS4_AC2_ThemDonViMChoSatOng` (`SO-60-14`, qua dịch vụ, khác T006 ở chỗ ghi vào cơ sở dữ
  liệu), `TestUS4_AC3_ThemVaoNhomCungLoai` (dày 1.6mm), `TestUS4_AC4_TrungToanBoThuocTinh`,
  `TestUS4_AC5_NguyenLieuLaChinhNoHoacHangCheBien`, `TestUS4_AC6_HangDat` (`GACH-3060-POR`),
  `TestUS4_AC7_NhatKySua` (tên, nhóm, quy đổi, trọng lượng: ai, lúc nào, trường, cũ, mới); sửa
  tên, nhóm, thương hiệu ở nhóm cùng loại đổi cho mọi hàng, nhật ký từng hàng
- [x] T058 [P] [US4] Viết test internal/web/permission_test.go `TestUS4_AC8_KhongQuyenBiTuChoi`: phiên
  nhân viên gửi thẳng mọi địa chỉ ghi trong contracts/man-hinh.md (thêm, sửa, ngừng, kinh doanh lại,
  đổi mã, xóa, ~~khôi phục~~, nhập, xác nhận nhập, sửa nhóm cùng loại, sửa danh sách) → `403`, dữ liệu
  không đổi, nhật ký không có dòng mới. Địa chỉ của câu chuyện 5 chưa có thì test đỏ tới T069
  (14/12/2026: phần câu chuyện 4 và nhập file đã xanh; địa chỉ câu chuyện 5 thêm vào test khi làm T069,
  đánh dấu xong T058 lúc đó)
- [x] T059 [P] [US4] Viết test internal/web/products_edit_test.go: form thêm (cả `?family={id}` điền
  sẵn), sửa, sửa nhóm cùng loại, `/lists/{kind}` thêm và đổi tên; lỗi hiện trên form bằng tiếng Việt.
  Thêm (sửa 14/12/2026) tiêu chí 4.9: kèm `HX-Request` thì form là mảnh popup, lỗi trả `422` với lỗi
  dưới đúng ô và giữ chữ đã gõ, thành công trả `HX-Trigger: catalog-changed`; tiêu chí 4.10: tải ảnh
  JPEG, PNG, WebP lên `POST /products/{id}/images`, file khác loại hoặc > 10 MB báo lỗi ở ô ảnh, bỏ
  ảnh, nhật ký ghi thêm, bỏ ảnh; nút "Sửa" trong `/products/{id}/row`: chủ thấy, nhân viên không thấy,
  hàng đã xóa không có (chuyển từ test trang riêng cũ, tiêu chí 3.11 sửa 14/12/2026)

### Làm câu chuyện 4

- [x] T060 [US4] Làm internal/catalog/create.go: kiểm mã với mọi mã chưa giải phóng và mã vạch
  (data-model.md product_codes.code, product_codes.released_at, barcodes.barcode); kiểm trùng thuộc
  tính trong nhóm (data-model.md products.attr_signature); kiểm công thức (data-model.md
  product_recipes.material_id, product_recipes.material_qty); hàng vào nhóm cùng loại lấy tên, nhóm,
  thương hiệu của nhóm; nhật ký `create` chép toàn bộ hàng
- [x] T061 [US4] Làm internal/catalog/update.go: sửa trường, đơn vị quy đổi (data-model.md
  product_units.big_side, product_units.factor), thuộc tính, công thức, cờ hàng đặt (data-model.md
  products.is_made_to_order); tính lại `search_text`, `attr_signature`; nhật ký từng trường; cho
  xanh T057 trừ phần nhóm cùng loại
- [x] T062 [US4] Làm internal/catalog/family.go: sửa tên, nhóm, thương hiệu ở nhóm cùng loại, đổi mọi
  hàng trong cùng giao dịch, nhật ký từng hàng (data-model.md product_families.code) cho xanh phần
  còn lại của T057
- [x] T063 [US4] Thêm đổi tên vào internal/catalog/lists.go (tên trùng không phân biệt hoa thường bị
  từ chối; đơn vị viết thường; nhật ký) kèm test trong internal/catalog/lists_test.go viết trước
- [x] T064 [US4] Làm internal/web/products_edit.go, internal/web/families.go, internal/web/lists.go và
  templates product_form.html (dùng cho cả popup và trang đủ, có ô ảnh), family.html, lists.html; mọi
  handler ghi gọi `requirePerm` trước khi đọc form; nút "Sửa" trong dòng mở chi tiết mở popup (chỉ
  người có quyền sửa danh mục thấy, tiêu chí 3.11 sửa 14/12/2026); cho xanh T059 và phần câu chuyện 4
  của T058

**Mốc**: thêm, sửa trên màn hình chạy được.

---

## Phase 6b: Form theo loại hàng (sửa 15/12/2026, anh Dũng yêu cầu)

**Mục tiêu**: chọn loại hàng khi thêm (menu ở nút "+ Thêm hàng"), mỗi loại một form; đổi loại ở form
Sửa; một hàng chỉ một loại (spec.md mục "Form theo loại hàng", FR-039, tiêu chí 4.12–4.14).

- [x] T116 [US4] Viết test internal/catalog/acceptance_us4_test.go `TestUS4_AC14_MotHangMotLoai`
  (`CreateProduct`, `UpdateProduct` với nguyên liệu và `MadeToOrder` cùng lúc → `FieldErrors["material"]`)
  và internal/catalogfile/review_test.go `TestNhap_CheBienKhongLaHangDat` (dòng có Nguyên liệu và hàng
  đặt → dòng lỗi); làm kiểm ở `validate` (internal/catalog/create.go) và kiểm dòng ở
  internal/catalogfile/validate.go. Dữ liệu mẫu `sample()` của internal/catalogfile/file_test.go có
  `TON-HS-SV-4D` vừa chế biến vừa hàng đặt, trái FR-039: anh Dũng đồng ý (15/12/2026) chuyển dấu hàng
  đặt sang `GACH-8080-XO`
- [x] T117 [US4] Viết test internal/web/products_kind_test.go: `TestUS4_AC12_FormTheoLoai` (`?kind=processed`
  có `name="material"` và tiêu đề "Thêm hàng chế biến"; `normal`, `made_to_order` không có; không còn ô
  tick `made_to_order`; `kind` lạ → form hàng thường; chế biến thiếu nguyên liệu → 422 lỗi ô; lưu từ
  form hàng đặt → `MadeToOrder`; form hàng thường gửi kèm `material` vẫn không thành chế biến),
  `TestUS4_AC13_DoiLoaiKhiSua` (POST `/products/{id}/form` với `kind=processed` giữ chữ đã gõ, không ghi
  DB; lưu `TON-DASC-DD-SLP-35D` với `kind=normal` bỏ công thức, nhật ký có dòng `material`), menu 3 mục ở
  `/products` và ở popup nhóm cùng loại; thêm hai địa chỉ `/form` vào `TestUS4_AC8`. Làm trong
  internal/web/products_edit.go (`productKind`, đọc `kind`, `productReform`), templates
  product_form.html, product_list.html, family.html, app.js/style.css (menu). Theo spec mới, ba test cũ
  đổi điều kiện (báo anh Dũng 15/12/2026): `TestUS4_FormThem` bỏ đòi ô `material`, `made_to_order` ở form
  mặc định; `TestUS4_AC9_ThemQuaWeb` tạo hàng chế biến bằng `kind=processed`, không kèm hàng đặt
  (FR-039); `TestKhungBanA` đòi `hx-get="/products/new?kind=` thay `hx-get="/products/new"`

- [x] T118 [US4] Viết test internal/web/products_rows_test.go `TestUS4_AC15_DongThuocTinhDonVi` (form
  thêm: đúng 1 `name="attr_name"`, 1 `name="unit_name"`, nút `data-add-row`, `data-del-row` có
  `disabled`, không có cột "Mã cũ"; form sửa `SH-2X4-12` đúng số dòng đang có, có mã cũ; lưu lỗi vẽ lại
  đúng các dòng đã gửi). Làm `padRows` thành "ít nhất 1 dòng", template product_form.html, app.js (thêm,
  xóa dòng, bật tắt ✕)
- [x] T119 [US4] Viết test internal/catalog/acceptance_us4_test.go `TestUS4_AC16_ToiDa10Anh`
  (`CreateProduct` 11 ảnh → `FieldErrors["images"]`; `AddImage` khi đã 10 ảnh → `ErrTooManyImages`) và
  internal/web/products_images_test.go `TestUS4_AC16_AnhKhiThem` (tải nhiều tệp một lần ở form thêm
  và form sửa; tệp sai báo lỗi, tệp đúng vẫn nhận; lưu form thêm gắn ảnh; lưu lỗi giữ ảnh; khóa ảnh
  không có trong kho → lỗi ô ảnh; quá 10 ảnh); thêm `/products/new/images` vào `TestUS4_AC8`. Làm
  `catalog.MaxImages`, `ErrTooManyImages`, internal/web/products_edit.go (`newImageUpload`,
  `newImageRemove`, đọc `image` khi thêm), product_form.html (`multiple`)

- [x] T120 [US4] Viết test internal/web/products_pick_test.go `TestUS4_AC17_TimNguyenLieu`
  (`GET /products/materials?q=ton phang&exclude={id}`: có `TON-HS-PHANG-4D` kèm tên, không có hàng chế
  biến `TON-HS-SV-4D`, không có hàng `exclude`, tối đa 10, có `data-pick`; form chế biến có ô tìm
  `hx-get="/products/materials"` và tên nguyên liệu đang chọn; nhân viên 403). Làm handler trong
  internal/web/products_edit.go (dùng `catalog.Search`), template product_form.html (mảnh "matopts"),
  app.js (bấm chọn điền mã, hiện tên), style.css. Sửa chữ "không giữ tồn" ở form hàng đặt (FR-014 sửa)

**Mốc**: thêm, sửa theo loại chạy được.

## Phase 6c: Nhiều nguyên liệu, chế biến nhiều bước (sửa 15/12/2026, anh Dũng duyệt)

**Mục tiêu**: hàng chế biến có một hoặc nhiều nguyên liệu, nguyên liệu được là hàng chế biến, không
thành vòng (FR-012 sửa, tiêu chí 2.6, 2.15, 4.5, 4.17, 4.18). Tồn của hàng chế biến chỉ sửa chữ đặc tả
(làm ở đặc tả kho).

- [x] T121 [US4] Viết test internal/catalog/acceptance_us4_test.go: `TestUS4_AC5` đổi theo tiêu chí 4.5
  mới (nguyên liệu là hàng chế biến → được; chính nó, vòng 2 hàng, vòng 3 hàng → `FieldErrors["material"]`
  có các mã trong vòng), `TestUS4_AC18_NhieuNguyenLieu` (tạo 2 nguyên liệu, đọc lại đủ 2 theo mã; sửa
  còn 1, nhật ký `recipe` ghi cũ, mới; trùng nguyên liệu → lỗi), gợi ý `ExcludeUsersOf` (tiêu chí 4.17
  mới), trigger chặn vòng khi ghi SQL tay. Làm migration internal/db/migrations/00009_recipe_many.sql
  (khóa (`product_id`, `material_id`), trigger chặn vòng thay `product_recipes_one_step`), `ProductInput.Materials
  []MaterialLine{Code, Qty}` thay `MaterialCode`/`MaterialQty`, `Product.Recipes`, validate, save,
  store, `RecipeText` nhiều dòng (data-model.md `product_recipes`). Theo spec mới, hai test cũ đổi điều kiện (luật "một bước" bỏ):
  internal/db `TestMigrations_CongThucMotBuoc` thành `TestMigrations_CongThucKhongVong`; internal/web
  `TestUS4_AC17_TimNguyenLieu` đòi có hàng chế biến, bỏ hàng làm từ hàng đang sửa
- [x] T122 [US1] [US2] Viết test internal/catalogfile: `TestUS2_AC15_NhieuNguyenLieu` (dòng hàng + dòng
  chỉ có nguyên liệu → 2 nguyên liệu; xuất rồi nhập lại 0 sửa; vòng trong file → lỗi cả hai dòng; trùng
  nguyên liệu → lỗi), file mẫu có `VD-TON-HS-4D-MANG`, nhập nguyên file mẫu vẫn 0 lỗi; internal/kiotviet:
  combo `X:1,Y:2` thành 2 nguyên liệu. Làm read.go, write.go, validate.go, import.go, template.go,
  internal/kiotviet/convert.go (contracts/mau-nhap-danh-muc.md, cong-cu-chuyen-doi.md). Theo spec mới, ba test cũ đổi
  điều kiện: `TestUS2_AC6_DongLoiKhongGhi` và `TestValidate_DongLoiTuFile` không còn đòi lỗi "là hàng chế
  biến"; internal/kiotviet `TestComboLoiBiBo` không còn đòi lỗi "2 thành phần" (thay bằng thành phần
  viết sai), thêm `TestComboNhieuThanhPhan`
- [x] T123 [US4] Viết test internal/web/products_pick_test.go (`TestUS4_AC17_TimNguyenLieu` đổi theo tiêu chí 4.17 mới: có hàng
  chế biến; sửa `TON-HS-PHANG-4D` thì không có `TON-HS-SV-4D`) và internal/web/products_materials_test.go
  `TestUS4_AC18_BangNguyenLieu` (form chế biến có `#mat-rows`, nút "+ Thêm nguyên liệu", mỗi dòng ô tìm;
  lưu 2 dòng → 2 nguyên liệu; lưu lỗi vẽ lại đủ dòng; trùng → lỗi ô). Làm products_edit.go
  (`material`, `material_qty` nhiều giá trị), product_form.html, app.js (ô tìm theo dòng), style.css

**Mốc**: hàng chế biến nhiều nguyên liệu, nhiều bước chạy được.

---

## Phase 7: Câu chuyện 5 - Ngừng kinh doanh, xóa, đổi mã, đổi tên (P2)

**Mục tiêu**: ngừng, kinh doanh lại, đổi mã giữ mã cũ, xóa mềm giải phóng mã, ~~khôi phục~~, lịch sử (khôi phục bỏ 16/12/2026, xem T124).

**Kiểm độc lập**: ngừng, xóa, ~~khôi phục~~, đổi mã, đổi tên vài hàng; kiểm tìm, xem, nhật ký.

### Test câu chuyện 5 (viết trước, thấy đỏ)

- [x] T065 [P] [US5] Viết test nghiệm thu internal/catalog/acceptance_us5_test.go:
  `TestUS5_AC1_NgungVaKinhDoanhLai` (`SATD10-VAS`), `TestUS5_AC2_DoiMaGiuMaCu` (→ `SAT-VAN-VAS-D10`;
  tìm `satD10-vas` ra hàng, ghi "mã cũ"; không tạo được hàng mới với mã đó),
  `TestUS5_AC3_DoiTenTenCuTrongNhatKy` (phần chứng từ giữ tên lúc lập kiểm ở đặc tả #4),
  `TestUS5_AC4_XoaChiQuanTriThay`, `TestUS5_AC5_CoChungTuKhongXoaDuoc` (đăng ký một `UsageChecker` giả
  trong test, vì chưa có chứng từ thật), `TestUS5_AC6_NguyenLieuKhongXoaDuocVaCanhBaoKhiNgung`
  (`TON-HS-PHANG-4D`), ~~`TestUS5_AC7_XoaGiaiPhongMaKhoiPhucBatDoiMa`~~ `TestUS5_AC7_XoaGiaiPhongMa` (cả mã cũ, mã vạch) (khôi phục bỏ 16/12/2026, xem T124)
- [x] T066 [P] [US5] Viết test internal/web/products_status_test.go: ngừng (trang cảnh báo rồi gửi
  lại kèm `confirm=1`), kinh doanh lại, đổi mã, xóa (từ chối kèm lý do), `/products/deleted` và khôi
  phục chỉ cho "Quản trị", khôi phục đòi `new_code` khi mã đã bị dùng (khôi phục bỏ 16/12/2026, xem T124), `/products/{id}/history`

### Làm câu chuyện 5

- [x] T067 [US5] Làm internal/catalog/status.go: ngừng, kinh doanh lại (data-model.md
  products.status); ngừng nguyên liệu thì trả danh sách hàng chế biến còn kinh doanh để cảnh báo
- [x] T068 [US5] Làm internal/catalog/code.go: đổi mã trong một giao dịch, dòng `current` cũ thành
  `former`, thêm `current` mới, cập nhật data-model.md products.code (data-model.md
  product_codes.kind); nhật ký `change_code`
- [x] T069 [US5] Làm internal/catalog/delete.go: danh sách `UsageChecker` (0.1.0 có một: "là nguyên
  liệu của hàng chế biến"; data-model.md mục "Kiểm có chứng từ"); xóa đặt data-model.md
  products.deleted_at và giải phóng mọi mã, mã vạch (data-model.md product_codes.released_at,
  barcodes.released_at); khôi phục kiểm lại mọi mã, có `new_code` thì đổi mã trước; nhật ký `delete`,
  `restore` chép toàn bộ hàng; khôi phục hàng thuộc nhóm cùng loại thì lấy lại tên, nhóm, thương hiệu
  hiện tại của nhóm (nhóm có thể đã sửa khi hàng đang xóa, FR-009; review Phase 6) và kiểm trùng thuộc
  tính trong nhóm; cho xanh T065
  Phần khôi phục của T069 đã bỏ (khôi phục bỏ 16/12/2026, xem T124).
- [x] T070 [US5] Làm internal/web/products_status.go, internal/web/history.go và templates
  discontinue_warning.html, restore_form.html, history.html (sửa 14/12/2026: nút ngừng, cho bán lại,
  đổi mã, xóa, ~~khôi phục~~ đặt ở popup Sửa; hàng đã xóa xem bằng lọc trạng thái "Đã xóa", không có
  trang deleted_list.html riêng) (lịch sử hiện phần
  `text` của data-model.md audit_log.old_value, audit_log.new_value) cho xanh T066 và phần còn lại
  của T058; hiện tab "Lịch sử thay đổi" trong dòng mở chi tiết (nạp `/products/{id}/history`, tiêu
  chí 3.11)
  Làm xong: lịch sử nằm trong internal/web/products_status.go (không tách history.go).
  Sửa test cũ theo đặc tả (16/12/2026): `TestUS3_DongMoChiTiet` đếm 4 tab (trạng thái trước T070),
  tiêu chí 3.11 có 5 tab nên đổi thành 5 và kiểm thêm chữ "Lịch sử thay đổi".

**Mốc**: đủ 5 câu chuyện, đủ 37 tiêu chí nghiệm thu.

### Bỏ khôi phục (anh Dũng chốt 16/12/2026)

Hàng đã xóa chỉ xem lại (mục "Hàng đã xóa", lịch sử), không khôi phục; khôi phục tính ở bản sau.

- [x] T124 [US5] Bỏ `catalog.RestoreProduct`, `ErrNotDeleted`, `POST /products/{id}/restore`,
  restore_form.html, nút Khôi phục ở dòng chi tiết. Sửa test theo đặc tả mới: bỏ phần khôi phục ở
  `TestUS5_AC4`, `TestUS5_AC7`, các ca khôi phục ở `TestKhoiPhucBien` (internal/catalog/restore_test.go; ca đổi mã còn lại chuyển sang
  `TestDoiMaBien` ở internal/catalog/code_test.go),
  `TestUS5_ManHinh/XoaVaKhoiPhuc`, dòng restore ở `TestUS4_AC8`; thêm test: dòng hàng đã xóa không có
  nút khôi phục, `POST /products/{id}/restore` không có (404/405), mục "Hàng đã xóa" vẫn xem được

---

## Phase 8: Hoàn thiện và đối chiếu

**Mục đích**: tiêu chí thành công đo được, nhật ký đủ, kiểm từ đầu tới cuối.

- [x] T071 [P] Viết và cho xanh internal/kiotviet/sc002_test.go `TestSC002_DoiChieuTungTruong`: so từng
  trường FR-019 của 2.356 hàng (sau khi nhập) với file KiotViet; chỉ chấp nhận khác biệt có trong báo
  cáo của công cụ
- [x] T072 [P] Viết và cho xanh internal/catalog/sc004_test.go `TestSC004_QuyDoiQuaLaiLech0`: mọi đơn
  vị quy đổi của mọi hàng trong file mẫu, quy đi rồi quy về lệch 0
- [x] T073 [P] Viết và cho xanh internal/catalog/audit_coverage_test.go: mỗi hàm ghi của `catalog`
  (thêm, sửa, sửa nhóm cùng loại, danh sách, nhập, ngừng, kinh doanh lại, đổi mã, xóa, ~~khôi phục~~) đều
  sinh dòng nhật ký có `id` trong giá trị cũ, mới (data-model.md audit_log.old_value; giữ đường để
  thêm "quay lại giá trị cũ" sau)
  Làm 16/12/2026: test là `TestNhatKyDuMoiThaoTac`; "có `id`" hiểu là có phần máy đọc được: trường trỏ
  bản ghi khác có `id`, trường thường có `value`, thêm, xóa hàng có `snapshot`.
- [x] T074 Chạy specs/001-danh-muc-hang-hoa/quickstart.md mục 1–6 trên máy phát triển, đo SC-001 (từ
  chạy công cụ tới nhập xong dưới 10 phút), ghi kết quả đo vào cuối quickstart.md
- [x] T075 `gofmt`, `go vet ./...`, `go test ./...` xanh; review toàn nhánh theo
  superpowers:requesting-code-review (đúng đặc tả trước, chất lượng code sau)
  Làm 16/12/2026: review không có lỗi nghiêm trọng. Đã sửa (commit 4a58e79): sửa hàng khóa hàng trước khi
  đọc; nhập file khóa bảng hàng, đọc ảnh cũ trong cùng giao dịch; ảnh cũ không lấy từ hàng đã xóa.
  Để sau (anh Dũng quyết 16/12/2026, lỗi có thật, chưa cần làm ngay; ghi vào CHANGELOG khi release):
  - Xác nhận nhập trúng mã, mã vạch người khác vừa dùng: chỉ báo "lỗi hệ thống, chưa ghi gì" (không ghi
    gì, an toàn). Nên báo mã nào trùng và hiện lại xem trước.
  - Ai có quyền sửa danh mục cũng xác nhận, hủy được lần nhập của người khác (chưa kiểm `created_by`).
    Nay chỉ chủ cửa hàng sửa được; làm trước khi thêm vai trò có quyền sửa (đặc tả quyền).
  Điểm nhỏ của review, chưa xếp lịch: CSP chưa có `script-src 'self'`, chưa có HSTS, chưa có
  `Cache-Control: no-store` cho trang đã đăng nhập; `login_events` không giới hạn dòng; lọc SSRF chưa
  chặn 100.64/10, 0/8; `clientIP` lấy địa chỉ cuối trong `X-Forwarded-For` (kiểm lại trên Cloud Run); máy chủ
  chưa có `ReadTimeout`; chú thích cũ ở products_edit.go (materialOptions "một bước") và layout.html
  ("T070 thêm"); docs/du-lieu-mau/rustdesk-1.5.5-x86_64.msi (26 MB) không phải dữ liệu mẫu.
- [x] T076 Anh Dũng mở ngẫu nhiên 20 hàng trên hệ thống mới và trên KiotViet (SC-005); ghi kết quả vào
  specs/001-danh-muc-hang-hoa/quickstart.md

## Phase 9: Giao diện chung: chữ, màu, thanh menu (16/12/2026, anh Dũng yêu cầu)

Mục đích: spec.md "Giao diện chung" (tiêu chí 1–7), docs/tai-lieu-chot/giao-dien.md. Thanh lọc trái,
bảng hàng là phase sau, khi anh Dũng duyệt bản vẽ.

- [x] T077 Biến chung ở đầu internal/web/static/style.css: `--font`, `--fs-xs` … `--fs-xl`, `--c-*` theo
  giao-dien.md; thay mọi cỡ chữ, mã màu gõ thẳng bằng biến; nút chính, link, tab, dòng đang mở sang
  màu xanh rêu ngọc. Test internal/web/style_test.go `TestStyle_ChiDungBien`: ngoài khối `:root` không
  còn `font-size` số, mã màu `#…` (tiêu chí 7)
- [x] T078 Cây menu khai báo một chỗ: internal/web/menu.go (nhóm, trang, quyền; ⚙ Thiết lập; tài
  khoản). Lọc theo quyền, bỏ nhóm rỗng, nhóm còn một trang thành link thẳng, đánh dấu trang đang mở.
  Test internal/web/menu_test.go `TestMenu_Chu`, `TestMenu_NhanVien`, `TestMenu_NhomMotTrang`,
  `TestMenu_TrangDangMo` (tiêu chí 1, 2); giữ `TestMenu_KhongCoLinkChet`, `TestKhungBanA`
- [x] T079 layout.html dựng thanh menu từ cây menu: ô logo, nhóm (link thẳng hoặc ▾ + danh sách), ⚙,
  ảnh đại diện giữ chỗ + tên ▾ (tên, chức vụ, Đăng xuất), nút ☰ và danh sách cho điện thoại; CSS thanh
  menu theo giao-dien.md. Test HTML trong menu_test.go (tiêu chí 1, 2, 4)
- [x] T080 app.js: mở, đóng danh sách thả xuống (rê chuột, bấm, Esc, bấm ra ngoài, Tab + Enter), dồn mục
  vào "Thêm ▾" và tính lại khi đổi cỡ cửa sổ, nút ☰. Kiểm bằng ảnh chụp trình duyệt chạy ngầm ở rộng
  1280, 820, 360px với `UI_DEMO_MENU=1`; ghi kết quả vào quickstart.md (tiêu chí 3, 4, 5)
- [x] T081 Chế độ thử menu: `UI_DEMO_MENU=1` (internal/config) thêm nhóm, trang ảo vào cây menu và đăng
  ký `GET /demo/{trang}` (trang "Trang ảo để thử menu"); không bật thì không đăng ký. Test
  `TestMenu_CheDoThu` bật, tắt (tiêu chí 6)
- [x] T082 `gofmt`, `go vet ./...`, `go test ./...` xanh; review theo superpowers:requesting-code-review
  Làm 16/12/2026: không có lỗi nghiêm trọng. Đã sửa: danh sách ☰ ẩn khi rộng quá 600px (trước đó mở trên
  điện thoại rồi xoay ngang thì không đóng được); Esc, bấm ra ngoài đóng danh sách ☰; tính lại menu khi
  trang, font tải xong, giữ "Thêm" đang mở; không chạy khi bật UI_DEMO_MENU cùng COOKIE_SECURE=1.
  Để đó: rê chuột rồi bấm thì danh sách mở bằng cả hai cách (bấm lần hai như không có tác dụng, rời chuột
  vẫn mở tới khi bấm ra ngoài); dựng menu ở cả mảnh htmx (rẻ, chưa cần tối ưu); JS chưa có test tự
  động, kiểm bằng ảnh chụp và anh Dũng thử tay (quickstart.md "Thanh menu").


## Phase 10: Thanh lọc bên trái (17/12/2026, anh Dũng duyệt bản vẽ)

Mục đích: spec.md "Thanh lọc bên trái" (tiêu chí 1–8), giao-dien.md mục "Thanh lọc bên trái", bản vẽ
docs/tai-lieu-chot/giao-dien/ban-ve-3-thanh-loc.html. Không thêm thư viện: ô chọn có tìm viết bằng JS
thường trong app.js, danh sách vẫn là ô vuông thật trong form (không có JS vẫn lọc được).

- [x] T083 Lọc nhiều nhóm: `catalog.SearchQuery` đổi `CategoryID int64` thành `CategoryIDs []int64`, mỗi
  nhóm gồm nhóm con, các nhóm là "hoặc"; web đọc `category` lặp lại (bỏ mã sai như các tham số khác).
  Test trong internal/catalog/search_test.go: SẮT HỘP + SẮT ỐNG chỉ ra hàng hai nhóm; SẮT THÉP + SẮT HỘP
  bằng SẮT THÉP. acceptance_us3_test.go đổi `CategoryID: cat` thành `CategoryIDs: []int64{cat}`, giữ
  nguyên kết quả mong đợi (tiêu chí 3.3) (thanh lọc tiêu chí 2, 3)
- [x] T084 Thanh lọc dựng ở máy chủ theo bản vẽ: mỗi mục một ô chọn (danh sách ô vuông ẩn trong ô), nhãn
  đã chọn dưới ô (nhóm: gộp nhãn khi đã chọn cả nhóm lớn), "Bỏ chọn" từng mục; thuộc tính có tên trên ô,
  4 cái nhiều hàng nhất rồi "Thêm N thuộc tính ▾", cái đang chọn luôn hiện; trạng thái, loại hàng bày sẵn;
  ngày thêm hàng một ô chọn + 2 ô ngày. CSS theo giao-dien.md, chỉ dùng biến. Test HTML trong
  internal/web/products_test.go (tiêu chí 1, 2, 3, 5, 6, 7)
- [x] T085 app.js: mở, đóng ô chọn (bấm, Tab, Esc, bấm ra ngoài), gõ lọc danh sách không dấu, kèm đường
  dẫn nhóm khi tìm; tick nhóm lớn kéo nhóm con, ô (–); bỏ nhãn, "Bỏ chọn" thì bỏ tick rồi lọc lại; giữ ô
  đang mở khi danh sách hàng nạp lại. Kiểm bằng ảnh chụp trình duyệt chạy ngầm ở 1280×900 và 360px, ghi
  vào quickstart.md (tiêu chí 1, 3, 4, 5, 8)
- [x] T086 `gofmt`, `go vet ./...`, `go test ./...` xanh; review theo superpowers:requesting-code-review
  Làm 17/12/2026: không có lỗi nghiêm trọng. Đã sửa: bấm thẳng ô vuông trong danh sách bật ra không còn
  làm mất focus (Safari); nhóm không còn trong danh mục (link cũ) có nhãn để bỏ; danh sách bật ra không
  cao quá màn hình (điện thoại); dấu (–) chỉ tính lại khi thanh lọc nạp lại. Ghi vào đặc tả: tick đủ nhóm
  con thì như chọn nhóm lớn. Thêm danh sách thử tay vào quickstart.md. Để đó: Esc đóng ô chọn thì focus
  rời ô (người dùng bàn phím Tab lại từ đầu thanh); JS chưa có test tự động.


## Phase 11: Test JS tự động trên trình duyệt (17/12/2026, anh Dũng duyệt)

Mục đích: research.md R10 (thêm 17/12/2026). Thay các bước thử tay ở quickstart.md bằng test chạy trong
`go test ./...`. Test bắt được lỗi thì sửa code theo cách thường (không sửa test cho qua).

- [x] T087 Khung test trình duyệt: internal/web/browser_test.go (tìm trình duyệt theo `TEST_BROWSER`, Brave,
  Chrome, Edge; không có thì bỏ qua; máy chủ thử `httptest` với cơ sở dữ liệu test, đăng nhập sẵn).
  Test thanh lọc theo quickstart.md "Thanh lọc bên trái" bước 1–7 (ô bật ra, bấm ô vuông, tick nhóm lớn
  và địa chỉ gọn, (–), bỏ nhãn, Bỏ chọn, Tab/Esc/bấm ra ngoài, giữ ô mở khi danh sách nạp lại, nạp lại
  thanh lọc); bước 8 (điện thoại) chạy ở cửa sổ rộng 360px
- [x] T088 Test thanh menu theo spec.md "Giao diện chung" tiêu chí 3, 4, 5 và review T082: dồn mục vào
  "Thêm ▾" khi hẹp, trả lại khi rộng; ☰ ở 360px, Esc, bấm ra ngoài; Tab + Enter mở, Esc đóng; danh sách ☰
  ẩn khi rộng quá 600px. Xong thì `gofmt`, `go vet`, `go test ./...` xanh; review; quickstart.md ghi phần
  nào đã có test tự động
  Làm 17/12/2026: 5 test `TestTrinhDuyet_…` (khoảng 20 giây). Kiểm test bắt được lỗi: tắt rút gọn địa chỉ
  nhóm, tắt dồn mục, bỏ đóng menu bằng Esc, bỏ luật ẩn danh sách ☰ thì đúng test tương ứng đỏ. Chromedp
  v0.24 (API mới): gửi form, chuyển trang phải chờ sự kiện tải trang; Poll không thấy biến của trang nên
  tự hỏi lại bằng Evaluate. Test không tìm ra lỗi nào trong code.
  Review: không có lỗi nghiêm trọng. Đã sửa: `REQUIRE_BROWSER=1` để không có trình duyệt thì đỏ chứ không
  bỏ qua (bật khi kiểm trước release); kiểm "chỉ còn sắt thép" phải có ít nhất một dòng; ghi mức 60% chiều
  cao vào giao-dien.md; tìm trình duyệt qua PATH (Linux). Để đó: chạy trong Docker cần `--no-sandbox` (chưa
  có CI); thử nghiệm dồn mục ở 820px phụ thuộc font của máy.


## Phase 12: Bảng danh sách hàng (17/12/2026, anh Dũng duyệt bản vẽ)

Mục đích: spec.md "Bảng danh sách hàng" (tiêu chí 1–9), giao-dien.md mục "Bảng danh sách", bản vẽ
docs/tai-lieu-chot/giao-dien/ban-ve-4-bang-hang.html. Ba đợt, đợt sau làm khi đợt trước xong và review.
Không thêm thư viện. Mỗi việc có test Go (máy chủ) và test trình duyệt `TestTrinhDuyet_…` (phần JS).
Anh Dũng duyệt danh sách việc 17/12/2026; bắt đầu từ T089.

Đợt A

- [x] T089 Chia trang ở máy chủ: `catalog.List` trả tổng số dòng (dòng nhóm cùng loại tính 1) và một trang
  theo `page`, cỡ trang 20/50/100/Tất cả; bỏ giới hạn 300 dòng. Tham số `page`, `size` (contracts/
  man-hinh.md); đổi lọc, tìm thì về trang 1. Thanh trang dưới bảng ghi "1–20 / D dòng · N hàng" (anh Dũng
  17/12/2026). Test catalog (SẮT THÉP 275 hàng = 26 dòng: 2 trang 20 dòng, dòng nhóm tính 1), test web
  (tiêu chí 3; đợt A số dòng một trang chỉ nằm trong địa chỉ trang, nhớ theo tài khoản làm ở T091)
- [x] T090 Đứng yên, kéo ngang: CSS thanh nút + dòng tên cột `position: sticky`, khung bảng cuộn ngang,
  cột ô chọn + Mã hàng đứng yên trái. Test trình duyệt (tiêu chí 1, 2)

Đợt B

- [x] T091 Migration mới `user_list_prefs` (tài khoản, danh sách, cột hiện, thứ tự, độ rộng, số dòng một
  trang). Danh sách cột khai báo một chỗ trong Go (khóa, tên, nhóm, mặc định, luôn hiện), thuộc tính lấy
  từ danh mục; cột lạ trong cách bày đã lưu thì bỏ qua. `POST /prefs/products` lưu (kiểm khóa cột, độ rộng
  50–800, cỡ trang), bảng dựng theo cách bày của người đang đăng nhập. Test (tiêu chí 4, 6; tài khoản khác
  không đổi; giá trị sai bị từ chối)
- [x] T092 "Cột ▾", "Về mặc định"; app.js kéo đổi chỗ (theo chuột, vạch xanh, 5px, Esc, tự cuộn) và kéo đổi
  độ rộng, xong thì lưu rồi nạp lại bảng. Test trình duyệt (tiêu chí 4, 5, 6)
  Bảng rộng hơn chỗ: phần chi tiết mở dưới dòng hàng và dòng nhóm (ô `colspan` rộng bằng bảng) phải vẫn
  thấy, không trôi theo khi kéo ngang (review T090, 17/12/2026)
  Làm 17/12/2026: test Go TestBangDanhSach_MenuCot; 4 test `TestTrinhDuyet_…` (ChonCot, KeoDoiChoCot,
  KeoDoRongCot, ChiTietKhiKeoNgang). Cột mới bật đứng cuối bảng; đổi cột giữ trang đang xem. Mã hàng
  không có mép kéo độ rộng (cách bày không lưu cột này). "Cột ▾" ẩn trên điện thoại như "Xuất Excel".
  Phần chi tiết, chữ dòng nhóm đứng yên bằng `position: sticky` và `100cqw` (khung bảng là container);
  ô chi tiết lấy `colspan` theo số cột đang hiện (trước đây cố định 5). Kiểm test bắt lỗi: bỏ ngưỡng 5px,
  bỏ chặn change của menu thì đúng test đỏ.
  Review: không có lỗi nghiêm trọng. Đã sửa: tick, kéo liên tiếp khi bảng chưa nạp lại làm mất thay đổi
  (giữ cách bày đang chờ ở trình duyệt, lưu lần lượt, gửi hết mới nạp bảng; thêm test tick nhanh); lưu
  lỗi thì vẫn nạp lại bảng và ô tick theo máy chủ; chỉ kéo bằng chuột (chạm tay là cuộn bảng), có
  `pointercancel`; `colspan` của ô chi tiết đặt ngay lúc chèn. Để đó: số lề cố định của phần chi tiết
  đứng yên, chưa có cách đổi chỗ cột bằng bàn phím (đặc tả không yêu cầu).

Đợt C

- [x] T093 Chọn nhiều dòng: ô đầu dòng, ô cả trang, giữ khi chuyển trang, bỏ khi đổi lọc; thanh "Đã chọn
  N", "Chọn cả M hàng đang lọc". Test trình duyệt (tiêu chí 7, phần chọn)
  Làm 17/12/2026: ô chọn nằm trong ô Mã hàng (đứng yên cùng mã, như bản vẽ); "Chọn cả M" lấy mã qua
  `GET /products?part=ids`. Hàng đã chọn giữ khi chuyển trang, đổi số dòng một trang, đổi cột; bỏ khi đổi
  lọc, gõ tìm, và khi danh mục đổi (lưu, ngừng, xóa, nhập file) vì hàng đã chọn có thể không còn khớp.
  "Chọn cả trang" chỉ lấy dòng đang thấy (hàng con của nhóm đang gập thì không). Dòng nhóm không có ô chọn
  (đặc tả: ô ở mỗi dòng hàng). Test: TestBangDanhSach_ChonCaHangDangLoc, TestTrinhDuyet_ChonNhieu,
  TestTrinhDuyet_ChonNhieuNhomCotLoc; kiểm test bắt lỗi: bỏ "đổi lọc thì bỏ chọn" thì đỏ.
  Review: không có lỗi nghiêm trọng; đã sửa chọn cả trang lấy cả hàng ẩn, giữ chọn khi danh mục đổi, lượt
  "Chọn cả" về muộn sau khi đổi lọc. TestBangDanhSach_MenuCot (T092) đọc lẫn ô chọn của dòng hàng vì cắt
  "phần menu" tới hết trang: sửa cho cắt đúng thẻ menu, điều kiểm không đổi (báo anh Dũng 17/12/2026).
  Chạy cả bộ test thấy thêm lỗi của T092: tick cột đúng lúc bảng đang nạp lại sau lượt lưu trước thì mất
  cột vừa bật (máy chậm dễ gặp). Đã sửa (giữ cách bày đang chờ tới khi bảng nạp xong), thêm test
  TestTrinhDuyet_ChonCotKhiDangNap tái hiện chắc chắn.
  `go test ./...` chạy các gói song song trên cùng cơ sở dữ liệu test: thỉnh thoảng giành khóa (deadlock ở
  internal/catalog, test trình duyệt chậm quá hạn chờ). Kiểm bằng `go test -p 1 ./...` thì xanh; cách sửa
  hẳn (testkit) hỏi anh Dũng.
- [x] T094 Xuất theo bộ lọc và theo hàng đã chọn: `GET /catalog/export` nhận tham số lọc như danh sách và
  `id` lặp lại; không có gì thì cả danh mục như cũ. Test (tiêu chí 7; giữ tiêu chí 2.3)
  Làm 17/12/2026: catalog.ListProductsByID, catalogfile.ExportProducts; nút "Xuất các hàng đã chọn" ở
  thanh "Đã chọn". Lọc mà không ghi trạng thái thì như danh sách (chỉ hàng đang kinh doanh); không lọc gì
  thì cả danh mục như cũ (cả hàng đã ngừng). Test: TestXuatMotPhan_NhapLai0Sua (nhập lại file một phần 0
  thêm 0 sửa, hàng ngoài file còn nguyên), TestXuatTheoLocVaHangDaChon (SẮT HỘP 135 hàng, nhập lại 0 sửa),
  TestTrinhDuyet_XuatTheoChon. Kiểm test bắt lỗi: giữ `page` trong địa chỉ xuất, bỏ cập nhật link thì đỏ.
  Review: không có lỗi nghiêm trọng. Đã sửa: link xuất luôn theo hàng đã chọn, bộ lọc lúc này (mở tab mới,
  chuột giữa); chọn quá 200 hàng thì gửi `POST /catalog/export` (địa chỉ dài quá có thể bị chặn); thêm
  test hàng đã ngừng khi lọc, siết điều kiện test. Để đó: danh sách tham số lọc ghi hai chỗ (exportFilters
  và parseFilters); Quản trị lọc "Đã xóa" rồi xuất ra file rỗng (hàng đã xóa không bao giờ xuất).
- [x] T095 Ngừng, xóa nhiều: `POST /products/bulk/discontinue|delete` (quyền như từng hàng, kiểm ở máy
  chủ), bước hỏi lại liệt kê hàng làm được, hàng bị từ chối và lý do, hàng chế biến bị ảnh hưởng; làm
  trong một giao dịch theo từng hàng như làm từng hàng, nhật ký từng hàng. Test (tiêu chí 8, 9)
  Làm 17/12/2026: products_bulk.go, bulk_confirm.html; catalog.DeleteBlockers (tách từ DeleteProduct),
  catalog.Briefs. Lúc đồng ý xét lại từng hàng rồi làm, mỗi hàng một giao dịch; lỗi máy chủ giữa chừng thì
  dừng nhưng vẫn báo đã làm bao nhiêu, bảng nạp lại. Bước hỏi lại liệt kê tối đa 20 hàng mỗi danh sách.
  Ngừng cả nguyên liệu và hàng chế biến dùng nó trong một lượt thì không cảnh báo. Xóa nguyên liệu cùng
  hàng chế biến dùng nó: theo luật từng hàng lúc xét, nguyên liệu bị từ chối (xóa lại lần nữa thì được);
  anh Dũng chốt 18/12/2026 giữ như vậy (người dùng tự xóa lần lượt từ lớp trên; ghi ở spec). Sửa popup dùng chung: máy chủ trả `HX-Reswap: none`
  (lưu xong) thì không mở lại popup với nội dung cũ. Test: TestNgungXoaNhieuHang,
  TestNgungXoaNhieuHang_NguyenLieuVaDanhSachDai, TestTrinhDuyet_XoaNhieu,
  TestTrinhDuyet_NhanVienKhongThayNgungXoa; kiểm test bắt lỗi: bỏ phần bớt cảnh báo thì đỏ.
  Review: không có lỗi nghiêm trọng; đã sửa các điểm trên. Để đó: xét từng hàng chạy nhiều truy vấn (cả
  danh mục vài giây), hàng bị người khác ngừng giữa lúc hỏi và lúc đồng ý vẫn được đếm là đã ngừng. Cả bộ (`go test -p 1 ./...`, có
  trình duyệt) xanh 18/12/2026.
- [x] T096 `gofmt`, `go vet`, `go test ./...` xanh; review theo superpowers:requesting-code-review
  18/12/2026: gofmt sạch, go vet ổn, `go test -p 1 ./...` (có trình duyệt) xanh. Review cả đợt C: không có
  lỗi nghiêm trọng, quan trọng. Để đó (nhỏ): đọc `id` ở xuất Excel không bỏ trùng, không giới hạn như
  ngừng/xóa nhiều; danh sách bộ lọc viết hai chỗ (exportFilters, parseFilters); bấm Lùi/Tới của trình
  duyệt đổi bộ lọc mà không bỏ chọn; sau ngừng/xóa nhiều bỏ chọn cả hàng bị từ chối; lỗi máy chủ giữa
  chừng vẫn báo như lưu xong; yêu cầu ngừng/xóa nhiều đầu tiên lỗi thì popup không mở, không báo.
  18/12/2026, anh Dũng thử thấy thanh "Đã chọn" đẩy bảng xuống: đổi theo hướng 1 (spec a3d4105). Cụm
  "Đã chọn" chồng cùng ô với các nút Thêm hàng, Nhập file, Xuất Excel (CSS .bar-swap); giữ Bộ lọc, ô tìm,
  Cột ▾. Giá phải trả: thanh nút ở 1280px luôn hai dòng (ô ghép rộng bằng cụm "Đã chọn"). Test:
  TestTrinhDuyet_ThanhChonKhongDayBang (máy tính, điện thoại; 1 hàng, cả trang, cả hàng đang lọc; con trỏ
  bàn phím), TestTrinhDuyet_ThanhChonKhiDoiCo. Review: đã sửa link "Chọn cả" giữ chỗ khi ẩn, không bật
  bàn phím ảo khi bỏ chọn trên màn cảm ứng. Để đó: browser_export_test.go bấm link "Xuất Excel" (nay ẩn khi
  đang chọn) bằng script, vẫn kiểm đúng việc xuất theo hàng đã chọn.

---

## Phụ thuộc và thứ tự

### Giữa các phase

- Phase 1 → Phase 2 → các câu chuyện.
- Câu chuyện 2 (Phase 3) trước câu chuyện 1 (Phase 4): `kiotviet` ghi qua `catalogfile`.
- Câu chuyện 3 (Phase 5) cần `testkit.LoadSample` (T050) để test trên dữ liệu thật.
- Câu chuyện 4, 5 cần câu chuyện 3 (trang chi tiết là nơi đặt nút sửa, ngừng, xóa) và `LoadSample`.
  Câu chuyện 4 và 5 độc lập với nhau, trừ T058 (test quyền) chỉ xanh hẳn sau T070.
- Câu chuyện 6 (Phase 4b) chỉ cần Phase 2; làm sau Phase 4, trước Phase 5.
- Phase 8 sau mọi câu chuyện.

### Trong một phase

- Test trước, thấy đỏ; rồi code cho xanh.
- `catalog` (dịch vụ) trước `web` (handler).
- Migration (T015–T018) trước mọi việc chạm cơ sở dữ liệu.

### Đồ thị gọn

```text
T001–T005 → T006–T011 (song song) ─┐
           → T012–T018 → T019–T020 ─┼→ T021–T025 → T026–T028
                                     │
T026–T028 → Phase 3 (US2) → Phase 4 (US1, T050) → Phase 4b (US6) → Phase 5 (US3) → Phase 6 (US4) ┐
                                                                  → Phase 7 (US5) ┴→ Phase 8
```

## Làm song song

- Phase 1: T003, T004, T005 cùng lúc.
- Phase 2: T006, T008, T010 cùng lúc (không cần cơ sở dữ liệu); T019, T021, T026 cùng lúc sau T018.
- Câu chuyện 2: T029, T030, T032 cùng lúc; rồi T033–T035 (cùng gói, làm lần lượt).
- Câu chuyện 1: T040, T041, T043 cùng lúc.
- Câu chuyện 6: T078, T079, T080, T081 cùng lúc sau T077.
- Câu chuyện 3: T051, T052, T053 cùng lúc.
- Câu chuyện 4: T057, T058, T059 cùng lúc.
- Câu chuyện 5: T065, T066 cùng lúc. Phase 6 và Phase 7 chạy song song được nếu có hai người.
- Phase 8: T071, T072, T073 cùng lúc.

Ví dụ câu chuyện 1:

```text
Cùng lúc: T040 internal/kiotviet/read_test.go
          T041 internal/kiotviet/fixes_test.go
          T043 cmd/kvconvert/main_test.go
Sau đó:   T042 → T044 → T045 → T046 → T047 → T048 → T049 → T050
```

## Cách giao

### MVP (bản 0.1.0 dùng được để kiểm)

Phase 1–5: chuyển từ KiotViet, nhập, xuất, xem, tìm. Đủ để anh Dũng so danh mục với KiotViet
(SC-005) trước khi làm thêm, sửa trên màn hình. Dừng ở mốc Phase 5, anh Dũng kiểm.

### Tăng dần

1. Phase 1–2: nền.
2. Phase 3: nhập, xuất theo mẫu (thử bằng file nhỏ).
3. Phase 4: công cụ chuyển đổi; nhập được cả danh mục thật. Phase 4b: đăng nhập an toàn.
4. Phase 5: xem, tìm. **Mốc kiểm của anh Dũng.**
5. Phase 6: thêm, sửa.
6. Phase 7: ngừng, xóa, đổi mã.
7. Phase 8: đối chiếu, đo, review. Xong thì anh Dũng nói "release" cho 0.1.0.

## Ghi chú

- 45 tiêu chí nghiệm thu đều có test: câu chuyện 1 (8) ở T040, T042; câu chuyện 2 (9) ở T031, T050;
  câu chuyện 3 (5) ở T051; câu chuyện 4 (8) ở T006, T057, T058; câu chuyện 5 (7) ở T065; câu chuyện 6 (8) ở T078–T081.
- SC-002, SC-003, SC-004 có test (T071, T052, T072); SC-001 đo tay (T074); SC-005 anh Dũng kiểm
  (T076).
- Test sai so với đặc tả thì báo anh Dũng, không sửa test cho qua (CLAUDE.md).
