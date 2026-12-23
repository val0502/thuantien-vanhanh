---
description: "Danh sách việc: Bán hàng tại quầy, phần tính năng và máy chủ (đặc tả #4, bản 0.2.0)"
---

# Việc: Bán hàng tại quầy (phần tính năng, máy chủ)

**Đầu vào**: `specs/002-ban-hang-tai-quay/` (spec.md, plan.md, research.md, data-model.md,
contracts/, quickstart.md)

**Mã yêu cầu**: BH-01, BH-02, BH-07, BH-09, BH-12 (mẫu mặc định), TC-02, HH-05 (giá tay), HH-13

**Trạng thái**: Đã duyệt (anh Dũng, 18/12/2026, cùng plan.md); có câu chuyện 10 (đơn nháp)

**Test**: bắt buộc (constitution II). Mỗi tiêu chí nghiệm thu có test tên `TestUS<x>_AC<y>_…`; mỗi SC
đo được có `TestSC00x_…`. Việc test đứng **trước** việc code của cùng phần; chạy thấy đỏ rồi mới làm
việc code.

## Cách đọc

- `[P]`: làm song song được (khác file, không chờ việc chưa xong).
- `[USx]`: thuộc câu chuyện x trong spec.md.
- Ràng buộc của cột ghi một chỗ ở data-model.md; việc trích dạng `data-model.md sale_lines.qty`, không
  chép lại.
- Hàm và tham số theo contracts/man-hinh.md; trường in theo contracts/phieu-in.md; cột giá trong file
  theo contracts/mau-nhap-gia.md.
- Test có cơ sở dữ liệu dùng `testkit.Tx`; test trình duyệt tên `TestTrinhDuyet_…` (cần
  `REQUIRE_BROWSER=1`).
- Cả bộ test chạy tuần tự: `REQUIRE_BROWSER=1 go test -p 1 ./... -count=1 -timeout 30m`.
- Mỗi việc xong (test xanh + review theo superpowers:requesting-code-review) thì commit và push.
- Trang tạm (biểu mẫu trơn) chỉ đủ để kiểm; không trau chuốt (giao diện làm ở đợt riêng).

## Thứ tự câu chuyện

Câu chuyện 8 (thiết lập) có ưu tiên P2 nhưng làm **ngay sau nền tảng**: đơn (làm tròn), giá sàn, in,
trả hàng đều đọc thiết lập (plan.md "Thứ tự làm"). Sau đó 1 → 2 → 3 → 4 (P1), 9, 5, 7, 6.

---

## Phase 1: Chuẩn bị

- [x] T001 Thêm thư viện `github.com/skip2/go-qrcode` (research R9, đã ghi lý do ở bảng thư viện)
  vào go.mod, go.sum

---

## Phase 2: Nền tảng (chặn mọi câu chuyện)

**Mục đích**: tiền và làm tròn, dữ liệu, quyền, nhật ký, đọc thiết lập.

### Test nền tảng

- [x] T002 [P] Test `internal/money/money_test.go`: `Round` nửa lên (10,3 × 85.000 = 875.500;
  x,5 đồng lên); `RoundTo` bước 1/100/500/1000 với `down`, `up`, `nearest` (1.284.567 → 1.284.500
  xuống, 1.284.600 lên, 1.284.600 gần nhất; số đã tròn không đổi; 0 → 0); `Percent` (5% của 209.000
  = 10.450); `Allocate` chia giảm đơn theo tỷ lệ, tổng đúng bằng số giảm, dư lớn nhất nhận phần lẻ,
  dòng 0 đồng nhận 0 (research R3, R5)
- [x] T003 [P] Test `internal/db/migrations_test.go` (bổ sung): migrate lên tới 00015 rồi xuống về
  00011 và lên lại không lỗi; dòng `price_lists` `retail` có sẵn; dòng `doc_counters` `BH`, `TN`,
  `TR` có sẵn
- [x] T004 [P] Test `internal/auth/auth_test.go` (bổ sung): bảng quyền research R11 (nhân viên có
  `sell`, không có `edit_price`, `sell_below_floor`, `return_any`, `cancel_sale`, `admin`; chủ có
  tất cả; tài khoản khóa không có gì)
- [x] T005 [P] Test `internal/settings/settings_test.go`: chưa có dòng nào thì `Sales()` trả đủ mặc
  định FR-030 (data-model.md `settings`); `Set` giá trị sai (bước 7, kiểu `abc`, phí 101, khổ `A3`,
  số ngày âm) bị từ chối với lời báo tiếng Việt; `Set` đúng thì `Sales()` đọc ra giá trị mới và
  `audit_log` có dòng `update`/`setting` với cũ, mới; người làm không có `admin` bị từ chối

### Code nền tảng

- [x] T006 Gói `internal/money/money.go`: `Round`, `RoundTo`, `Mode`, `Percent`, `Allocate`; chỗ duy
  nhất làm tròn tiền (constitution V)
- [x] T007 Migration `internal/db/migrations/00012_prices.sql`: data-model.md `price_lists` (kèm dòng
  `retail`), `price_list_items` (`price`, `floor_price`, chỉ mục duy nhất với `COALESCE`),
  `products.allow_below_floor`
- [x] T008 Migration `internal/db/migrations/00013_settings.sql`: data-model.md `settings`,
  `doc_counters` (kèm `BH`, `TN`, `TR`)
- [x] T009 Migration `internal/db/migrations/00014_sales.sql`: data-model.md `sale_orders` (ràng buộc
  khoản trả, cột hủy), `sale_lines` (`qty` > 0 và tối đa 3 chữ số lẻ bằng `CHECK (qty = round(qty,
  3))`), `sale_charges`, `receipts`, `sale_returns` (ràng buộc tổng cách hoàn), `return_lines`, view
  `sale_order_balances`; trigger chặn `UPDATE` chứng từ (trừ chuyển `sale_orders` sang `cancelled`
  một lần) và chặn `DELETE`
- [x] T010 Migration `internal/db/migrations/00015_audit_sales.sql`: thay ràng buộc
  `audit_log.action`, `audit_log.entity_type` theo data-model.md "Nhật ký" (chỉ thêm giá trị)
- [x] T011 [P] Thêm quyền `sell`, `edit_price`, `sell_below_floor`, `return_any`, `cancel_sale` vào
  `internal/auth/can.go` (research R11); thêm hằng action `cancel` và các entity type mới vào
  `internal/audit/audit.go`
- [x] T012 Gói `internal/settings/settings.go`: struct `Sales` có kiểu, mặc định FR-030, `Sales(ctx,
  c)`, `Set(ctx, c, op, actor, key, value)` kiểm giá trị, kiểm quyền `admin`, ghi nhật ký cùng giao
  dịch (research R8)
- [x] T013 Hàm lấy mã chứng từ `internal/sales/codes.go`: `nextCode(ctx, tx, prefix)` theo research R6
  (`UPDATE … RETURNING`, 6 chữ số); test `internal/sales/codes_test.go` viết trước: hai giao dịch
  song song lấy `BH` không trùng, giao dịch hỏng không làm nhảy số

**Mốc**: nền tảng xong, bắt đầu các câu chuyện.

Ghi chú T002–T013 (18/12/2026): thêm `auth.ForbiddenError`, `auth.Require` (lỗi không có quyền dùng
chung, web đổi thành 403) và `money.Format` (viết tiền 1.284.500). Struct thiết lập tên
`settings.SalesConfig` (hàm đọc vẫn là `settings.Sales`). Sau review thêm migration
`00016_sales_guards.sql` (data-model.md).

---

## Phase 3: Câu chuyện 8 - Thiết lập bán hàng (P2, làm trước)

**Mục tiêu**: chủ đổi được 13 thiết lập, có nhật ký; nhân viên không đổi được.

**Kiểm độc lập**: đổi từng thiết lập qua trang, đọc lại, xem nhật ký; đăng nhập nhân viên gửi thẳng
yêu cầu thì bị từ chối.

- [x] T014 [P] [US8] Test `internal/web/settings_test.go`: `TestUS8_AC1` trang `/settings/sales` hiện
  giá trị mặc định; `TestUS8_AC2` chủ gửi `POST /settings/sales` đổi bước làm tròn 1.000 thì đọc ra
  1.000 và có nhật ký; `TestUS8_AC3` nhân viên gửi thẳng `POST` thì `403`, không đổi gì. (Tiêu chí 8.2
  phần "đơn cũ không đổi" kiểm ở T031)
- [x] T015 [US8] Trang `internal/web/settings.go` + `internal/web/templates/settings_sales.html`: biểu
  mẫu trơn các khóa ở data-model.md `settings`; route theo contracts/man-hinh.md (xem `sell`, sửa
  `admin`); lỗi `422` báo từng ô; thêm mục "Thiết lập bán hàng" vào menu cho chủ

---

Ghi chú T014–T015 (18/12/2026): trang tạm mở từ **trang chính** (mục "Bán hàng (trang tạm để kiểm)"),
chưa thêm vào thanh menu: test menu đang ghim menu theo docs/tai-lieu-chot/giao-dien.md; menu đổi ở đợt
giao diện cùng giao-dien.md. Áp cho mọi trang tạm của đặc tả này (T034, T045…).

---

## Phase 4: Câu chuyện 1 - Giá lẻ và giá sàn (P1)

**Mục tiêu**: mỗi đơn vị có giá lẻ, giá sàn; nhập từ KiotViet và file mẫu; chỉ chủ sửa; có nhật ký.

**Kiểm độc lập**: chuyển file KiotViet mẫu, nhập; xuất rồi nhập lại; sửa giá bằng chủ và nhân viên.

### Test

- [x] T016 [P] [US1] Test `internal/pricing/acceptance_test.go`: `TestUS1_AC3` chủ sửa giá lẻ
  `SH-3X6-12` cây 209.000 → 215.000 thì `Get` ra 215.000, nhật ký ghi người, cũ, mới; `TestUS1_AC4`
  nhân viên sửa thì bị từ chối, không đổi gì; `TestUS1_AC5` giá sàn 210.000 > giá lẻ 209.000 bị từ
  chối với lời báo nêu hai số; `TestUS1_AC6` bật dấu cho bán dưới giá sàn thì có nhật ký, áp mọi đơn
  vị; ô trống = xóa giá. (Phần "đơn đã lập giữ giá cũ" của 1.3 kiểm ở T027)
- [x] T017 [P] [US1] Test `internal/kiotviet/price_test.go`: `TestUS1_AC1_Gia` chuyển file sản phẩm
  mẫu: `SH-3X6-12` dòng hàng Giá lẻ 209.000, đơn vị m 41.000; `TON-DASV-SLP-3D` Giá lẻ trống (Giá bán
  0, research R2); báo cáo có "Đơn vị chưa có giá lẻ: 1035"
- [x] T018 [P] [US1] Test `internal/catalogfile/price_test.go`: đọc, ghi ba cột giá
  (contracts/mau-nhap-gia.md): `209.000`, `209,000`, `209000` đọc như nhau; số lẻ đồng, giá âm, giá
  sàn > giá lẻ là lỗi dòng; file không có cột giá thì không đổi giá đang có; `TestUS1_AC2` xuất rồi
  nhập lại báo 0 thêm, 0 sửa; xem trước liệt kê thay đổi giá; nhân viên (không `edit_price`) xác nhận
  file có đổi giá thì bị từ chối cả file
- [x] T019 [P] [US1] Test `internal/catalog/units_price_test.go`: sửa hàng bỏ một đơn vị quy đổi thì
  dòng giá của đơn vị đó bị xóa trong cùng giao dịch, nhật ký ghi giá cũ (data-model.md
  `price_list_items`)

### Code

- [x] T020 [US1] Gói `internal/pricing/pricing.go`: `UnitPrice`, `Get`, `Set` theo
  contracts/man-hinh.md; kiểm `edit_price`; data-model.md `price_list_items.price`,
  `price_list_items.floor_price`, `products.allow_below_floor`; nhật ký `product_unit_price`
- [x] T021 [US1] `internal/catalog/save.go`: bỏ đơn vị quy đổi thì xóa giá của nó + nhật ký (T019)
- [x] T022 [US1] `internal/catalogfile` (model.go, read.go, write.go, validate.go, import.go,
  template.go): ba cột giá, so khác, xem trước, kiểm quyền `edit_price` khi có đổi giá; ghi giá qua
  `pricing.Set` trong giao dịch nhập
- [x] T023 [US1] `internal/kiotviet` (read.go, convert.go, report.go): đọc cột "Giá bán", 0 → trống,
  báo cáo đơn vị chưa có giá
- [x] T024 [US1] Tab "Giá" trong dòng mở chi tiết (`internal/web/products.go`,
  `internal/web/templates/product_row.html`) và `POST /products/{id}/prices`
  (`internal/web/prices.go`); test `internal/web/prices_test.go` viết trước: chủ sửa được, nhân viên
  gửi thẳng thì `403`, mọi người xem được tab

Ghi chú T016–T024 (18/12/2026):
- Giá nhập file đi cùng `catalog.ProductInput.Prices` (nil = file không có cột giá, giữ giá đang có), nên
  so khác, xem trước, đếm "sửa", nhật ký dùng luồng nhập sẵn có; `catalog.SaveProduct` ghi giá qua
  `pricing.Apply` (như `pricing.Set` nhưng quyền đã kiểm ở `catalog.ApplyImport`: file có đổi giá cần
  `edit_price`, thiếu thì từ chối cả file). Kiểm giá sàn ≤ giá lẻ sau khi gộp với giá đang có (file chỉ có
  cột Giá lẻ, như file `kvconvert`, không xóa giá sàn).
- Ba cột giá ghi cuối file (sau "Mã cũ đơn vị"); file `kvconvert` chỉ có cột Giá lẻ.
- Báo cáo `kvconvert`: số và danh sách đơn vị chưa có giá lẻ ở trang TongHop (giữ 7 trang như cũ).
- Đơn vị mét của `SH-3X6-12` sau khi chuyển tên là "mét" (KiotViet ghi "m").
- Tiêu chí 1.7, 1.8 (thêm sau review, anh Dũng duyệt): test trong `internal/catalog/units_price_test.go`.
- Tab Giá: không dùng `<form>` lồng (dòng chi tiết nằm trong form danh sách); nút gửi đúng các ô giá.

---

## Phase 5: Câu chuyện 2 - Lập đơn bán tại quầy (P1)

**Mục tiêu**: lưu đơn có mã, tổng, làm tròn, chép giá trị lúc lập.

**Kiểm độc lập**: lập đơn nhiều đơn vị, số lượng lẻ, giảm dòng, giảm đơn, thu khác; kiểm dữ liệu đã lưu.

### Test

- [x] T025 [P] [US2] Test `internal/sales/acceptance_us2_test.go` (dữ liệu: nhập danh mục mẫu, đặt giá
  theo đặc tả): `TestUS2_AC2` 10,3 m × 85.000 = 875.500; `TestUS2_AC3` 22 cây, giảm 9.000 → giá bán
  200.000, thành tiền 4.400.000, lưu giá lẻ 209.000; `TestUS2_AC4` giảm 5% trên dòng và trên đơn lưu
  cả % và số tiền; `TestUS2_AC5` tiền hàng 1.234.567 + phí giao 50.000 → khách cần trả 1.284.500, làm
  tròn −67; `TestUS2_AC6` mã `BH000001`, `BH000002`; `TestUS2_AC7` đơn ghi người bán, thời gian, khách
  lẻ, bảng giá `retail`, ghi chú, mỗi dòng đủ trường data-model.md `sale_lines`; `TestUS2_AC9` hàng
  chưa có giá lẻ không có `price` thì từ chối, có `price` thì lưu; `TestUS2_AC10` lưu được dù chưa có
  tồn
- [x] T026 [P] [US2] Test `internal/sales/edge_test.go`: trường hợp biên của đặc tả: không dòng; số
  lượng 0, âm, 4 chữ số lẻ; giá âm; giảm lớn hơn giá; hàng ngừng kinh doanh, đã xóa; đơn vị không thuộc
  hàng; cùng hàng cùng đơn vị hai dòng giữ hai dòng; tổng 0 đồng chủ lưu được; mỗi lỗi không ghi gì
  (không có đơn, không tăng `doc_counters`)
- [x] T027 [P] [US2] Test `internal/sales/snapshot_test.go`: `TestUS2_AC8` + `TestUS1_AC3_DonCu` đổi
  tên, mã, giá hàng sau khi lập thì `sales.Get` vẫn trả giá trị lúc lập; `TestUS2_AC1` tìm "sat hop
  30x60", "tôn lạnh đông á" qua `sales.SearchProducts` ra như tìm danh mục, kèm đơn vị và giá, không có
  hàng ngừng kinh doanh
- [x] T028 [P] [US2] Test `internal/catalog` + `internal/sales/usage_test.go`: hàng đã có trên đơn bán
  không xóa được, lý do "đã có trên đơn bán BH000001" (FR-063)
- [x] T029 [P] [US2] Test `internal/sales/sc002_test.go`: `TestSC002_Don28Dong` và `TestUS2_AC11`
  lưu đơn 28 dòng dưới 1 giây

### Code

- [x] T030 [US2] `internal/sales/order.go`: `OrderInput`, `Create` (một giao dịch: đọc hàng, đơn vị,
  giá; chép câu quy đổi (migration `00017_sale_line_conversion.sql`, data-model.md `sale_lines`); tính tiền qua `internal/money`; chia giảm đơn; bản chụp thiết lập
  làm tròn; mã `BH`; ghi data-model.md `sale_orders`, `sale_lines`, `sale_charges`; nhật ký
  `create`/`sale_order`); kiểm quyền `sell`
- [x] T031 [US2] Test + code `internal/sales/settings_effect_test.go`: `TestUS8_AC2_DonCu` đổi bước làm
  tròn sau khi lập thì đơn cũ giữ số cũ, đơn mới dùng số mới (trường hợp biên "đổi thiết lập giữa lúc
  lập")
- [x] T032 [US2] `internal/sales/search.go`: `SearchProducts` gọi `catalog.Search` (chỉ hàng đang kinh
  doanh) rồi gắn đơn vị, giá
- [x] T033 [US2] `internal/sales/usage.go`: đăng ký `catalog.RegisterUsageChecker` (FR-063)
- [x] T034 [US2] `internal/web/sales.go`: `GET /sales/products` (tìm hàng để bán, mảnh HTML và JSON)
  theo contracts/man-hinh.md; hàm đọc số kiểu Việt Nam (`10,3`, `1.284.500`) dùng chung cho các trang
  tạm; test `internal/web/sales_test.go` viết trước

Ghi chú T025–T034 (18/12/2026):
- Dòng đơn chép câu quy đổi (`unit_big_side`, `unit_factor`) thay `base_qty_per_unit` (anh Dũng chọn, commit
  `68a9c6d`); migration `00017_sale_line_conversion.sql`; fixture `internal/db/migrations_test.go` bỏ cột cũ.
- Test nghiệm thu dùng `testkit.SampleTx`: danh mục mẫu nạp một lần vào schema `t_<gói>_mau`, nạp lại khi
  file mẫu đổi (nạp mỗi test mất khoảng 9 giây).
- Giá bán nhập tay cao hơn giá lẻ: lưu được, giảm trên đơn giá = 0 (đặc tả không cấm).
- `below_floor` chưa tính (câu chuyện 3, T036); khoản trả lúc bán chưa có (câu chuyện 4, T039).
- Đọc số lượng ở trang tạm: dấu phẩy là dấu thập phân; một dấu chấm không kèm dấu phẩy cũng là dấu thập
  phân (`10.3`); có cả hai thì chấm là ngăn nghìn (`1.284,5`).
- Sau review: bỏ khóa ngoại dòng đơn, dòng nháp tới `product_units` (`00018_sale_unit_no_fk.sql`; anh Dũng
  chọn tạm cho bỏ đơn vị đã bán, commit `db6f31c`), test `TestUS1_AC8_BoDonViDaBan`; chặn thành tiền, tổng
  quá 10^15 đồng (gõ nhầm số lượng, tránh tràn số).
- `TestUS3_DongMoChiTiet` (đặc tả 001) đếm 6 tab vì có tab Giá: đỏ từ `001e10c`, anh Dũng duyệt sửa test.

---

## Phase 6: Câu chuyện 3 - Giá sàn khi bán (P1)

**Mục tiêu**: thu ngân không bán dưới giá sàn khi không được phép; chủ luôn được.

**Kiểm độc lập**: đặt giá sàn, bật tắt thiết lập và dấu bán tháo, lập đơn bằng nhân viên và chủ.

- [x] T035 [P] [US3] Test `internal/sales/acceptance_us3_test.go`: `TestUS3_AC1` nhân viên bán
  `SH-3X6-12` 199.000 (giá sàn 200.000) bị từ chối, lời báo nêu hàng, 199.000, 200.000, không ghi gì;
  `TestUS3_AC2` chủ lưu được, dòng `below_floor`; `TestUS3_AC3` bật `sales.staff_below_floor` hoặc dấu
  hàng thì nhân viên lưu được, dòng `below_floor`; `TestUS3_AC4` giảm đơn đẩy giá bán thực dưới giá sàn
  thì xử lý như dưới giá sàn; `TestUS3_AC5` hàng không giá sàn không kiểm
- [x] T036 [US3] `internal/sales/floor.go`: kiểm giá bán thực theo research R5 (so `big.Rat`), quyền
  `sell_below_floor`, thiết lập, dấu hàng; gọi trong `Create` trước khi ghi; lời báo liệt kê mọi dòng

---

## Phase 7: Câu chuyện 4 - Thu tiền và bán nợ (P1)

**Mục tiêu**: tiền mặt, chuyển khoản, hỗn hợp, tiền thối; bán nợ; phiếu thu; danh sách đơn còn nợ.

**Kiểm độc lập**: lưu đơn với các cách trả; thu thêm; xem danh sách nợ.

- [x] T037 [P] [US4] Test `internal/sales/acceptance_us4_test.go`: `TestUS4_AC1` đưa 1.300.000 tiền
  mặt cho 1.284.500 → đã trả 1.284.500, thối 15.500, nợ 0; `TestUS4_AC2` 1.000.000 tiền mặt +
  284.500 chuyển khoản → hỗn hợp, nợ 0; `TestUS4_AC3` chuyển khoản vượt số cần trả bị từ chối;
  `TestUS4_AC4` trả 0 và 500.000 → nợ 1.284.500, 784.500, có trong danh sách nợ; `TestUS4_AC5` danh
  sách nợ có đủ cột, tổng, lọc ngày; `TestUS4_AC6` thu 300.000 → `TN000001`, nợ 484.500; thu quá nợ bị
  từ chối; `TestUS4_AC7` trả đủ thì ra khỏi danh sách; `TestUS4_AC8` phiếu ghi người thu, hình thức,
  thời gian
- [x] T038 [P] [US4] Test `internal/sales/concurrency_test.go`: hai giao dịch cùng thu hết nợ một đơn
  thì một cái bị từ chối, tổng thu không vượt nợ (research R7)
- [x] T039 [US4] `internal/sales/payment.go`: khoản trả lúc bán trong `Create` (data-model.md
  `sale_orders.paid_cash`, `sale_orders.paid_transfer`, `sale_orders.cash_given`,
  `sale_orders.change_given`); `AddReceipt` (khóa đơn `FOR UPDATE`, data-model.md `receipts.amount`,
  mã `TN`, nhật ký); `Debts(from, to)` đọc view `sale_order_balances`
- [x] T040 [US4] `internal/web/sales_debts.go` + templates: `GET /sales/debts`, `POST
  /sales/{id}/receipts`; test `internal/web/sales_debts_test.go` viết trước (gửi thẳng, `422` khi thu
  quá nợ)

Ghi chú T037–T040 (19/12/2026):
- `OrderInput.Cash` (tiền mặt khách đưa), `OrderInput.Transfer`; `Order.PaymentMethod()` trả `cash`,
  `transfer`, `mixed`, hoặc rỗng khi chưa trả đồng nào.
- Test đồng thời cho giao dịch 1 thu xong nhưng chưa commit rồi giao dịch 2 thu cùng lúc; đã thử bỏ
  `FOR UPDATE` thì test đỏ (2 phiếu, nợ âm).
- Lọc ngày danh sách nợ tính cả hai ngày, theo giờ Việt Nam. Trang tạm `/sales/debts` mở từ trang chính;
  thu thêm thành công hoặc bị từ chối đều về lại trang này (bộ lọc ngày không giữ khi bị từ chối).

---

## Phase 7b: Câu chuyện 10 - Đơn nháp, phiếu tạm tính, thanh toán (P1)

**Mục tiêu**: soạn nháp ở máy chủ, in tạm tính, thanh toán thành hóa đơn đúng một lần.

**Kiểm độc lập**: lập nháp, sửa, in tạm tính, thanh toán; nhiều nháp; xóa nháp; bấm thanh toán hai lần.

- [x] T041 [P] [US10] Test `internal/sales/acceptance_us10_test.go`: `TestUS10_AC1` thêm 22 cây vào nháp,
  đọc lại bằng kết nối khác vẫn còn, chưa có mã, tổng đúng; `TestUS10_AC2` sửa số lượng, giá, giảm,
  thu khác, ghi chú, bỏ dòng thì tổng tính lại, không có dòng nhật ký; `TestUS10_AC4` hai nháp cùng
  người, danh sách có người lập, lúc lập, lúc sửa, tổng; `TestUS10_AC5` đổi giá lẻ sau khi thêm thì
  nháp giữ giá cũ, hóa đơn ghi giá của nháp; `TestUS10_AC6` thanh toán ra `BH…` đúng dòng, nháp ra
  khỏi danh sách, thanh toán lần hai trả lại đúng hóa đơn đó (không tạo thêm); `TestUS10_AC7` dòng
  dưới giá sàn hiện tại, nhân viên thanh toán bị từ chối, nháp giữ nguyên; `TestUS10_AC8` hàng ngừng
  kinh doanh, đã xóa sau khi thêm thì không thanh toán được, lời báo nêu dòng; `TestUS10_AC9` nhân viên
  xóa nháp mình được, nháp người khác bị từ chối, chủ xóa mọi nháp; nhân viên sửa nháp người khác bị
  từ chối
- [x] T042 [P] [US10] Test `internal/sales/pay_concurrency_test.go`: hai giao dịch cùng thanh toán một
  nháp thì chỉ một hóa đơn (data-model.md `sale_drafts.order_id`)
- [x] T043 [US10] `internal/sales/drafts.go`: `New`, `Get`, `List`, `AddLine` (điền data-model.md
  `sale_draft_lines.list_price` lúc thêm), `UpdateLine`, `RemoveLine`, `UpdateOrder`, `Delete` (data-model.md
  `sale_drafts.status`, nhật ký `delete`/`sale_draft`); kiểm người lập hoặc chủ; tính tổng nháp bằng
  cùng hàm tính tiền với `Create`
- [x] T044 [US10] `internal/sales/pay.go`: `Pay` theo contracts/man-hinh.md (khóa nháp, dựng
  `OrderInput` với giá lẻ của nháp, đọc giá sàn hiện tại, gọi `Create`, gắn data-model.md
  `sale_drafts.order_id`)
- [x] T045 [US10] Trang tạm `internal/web/drafts.go` + `templates/draft_list.html`, `draft_edit.html`,
  `print_draft.html`: các địa chỉ `/drafts…` ở contracts/man-hinh.md; phiếu tạm tính theo
  contracts/phieu-in.md (`TestUS10_AC3`: có "PHIẾU TẠM TÍNH - CHƯA THANH TOÁN", không mã đơn, không
  QR, không phần đã trả); test `internal/web/drafts_test.go` viết trước (thanh toán chuyển tới
  `/sales/{id}`, lỗi `422`, nhân viên gửi thẳng sửa nháp người khác bị `403`); mở `/drafts` từ trang
  chính như các trang tạm khác (anh Dũng chọn 19/12/2026; "Bán hàng" vào menu ở đợt giao diện)

Ghi chú T041–T045 (19/12/2026):
- Hàm Go: `NewDraft`, `GetDraft`, `ListDrafts`, `AddDraftLine`, `UpdateDraftLine`, `RemoveDraftLine`,
  `UpdateDraftOrder`, `DeleteDraft`, `Pay` (gói `sales`). Tính tiền nháp và hóa đơn dùng chung `priceLine`,
  `orderDiscount`, `buildCharges`, `roundDue`.
- Hàng chưa có giá lẻ: thêm vào nháp được, dòng báo "phải nhập giá bán"; thanh toán bị từ chối tới khi nhập.
- "Chủ sửa, xóa mọi nháp": chưa có quyền riêng, tạm dùng quyền `admin` tới đặc tả phân quyền (#2).
- Thanh toán chuyển tới `/sales/{id}`; trang này làm ở T048 (câu chuyện 9), tới lúc đó trang tạm báo 404.
- Hai lần bấm thanh toán chồng nhau: test cho giao dịch 1 chưa commit; bỏ `FOR UPDATE` thì test đỏ.
- Thanh toán nháp: chỉ người lập hoặc chủ (như contracts/man-hinh.md). Review hỏi có cho thu ngân khác
  thanh toán nháp người khác không; anh Dũng chọn giữ như hiện tại (19/12/2026).

---

## Phase 8: Câu chuyện 9 - Xem đơn (P3, làm trước in vì trang in, thu nợ, trả hàng mở từ đây)

**Mục tiêu**: tìm, xem lại đơn.

- [x] T046 [P] [US9] Test `internal/sales/acceptance_us9_test.go`: `TestUS9_AC1` tìm theo mã, khoảng
  ngày, người bán, trạng thái (`completed`, `cancelled`, `debt`), mã hàng; mới nhất trước;
  `TestUS9_AC2` `Get` trả đủ dòng, khoản trả, phiếu thu, phiếu trả, trạng thái, nhật ký
- [x] T047 [US9] `internal/sales/query.go`: `List(ListQuery)`, `Get(id)`
- [x] T048 [US9] `internal/web/sales_view.go` + `templates/sale_list.html`, `sale_view.html`: `GET
  /sales`, `GET /sales/{id}` (có nút in, thu nợ, trả hàng, hủy theo quyền); test
  `internal/web/sales_view_test.go` viết trước


Ghi chú T046–T048 (19/12/2026):
- `List(ListQuery)` lọc mã đơn (một phần), ngày (cả hai đầu), người bán (tên đăng nhập), trạng thái, mã hàng
  (mã lúc bán hoặc mã hiện tại); `Get` thêm phiếu trả và nhật ký (đơn, phiếu thu, phiếu trả; cũ trước).
- Trang đơn có ô thu thêm (`back=order`: lỗi và kết quả về lại trang đơn). Nút in, trả hàng, hủy thêm khi
  làm câu chuyện 5, 6, 7 (T053, T05x…), vì các địa chỉ đó chưa có.
---

## Phase 9: Câu chuyện 5 - In hóa đơn (P2)

**Mục tiêu**: hóa đơn mẫu mặc định, A4/A5, QR VietQR khi còn nợ.

**Kiểm độc lập**: in A4, A5 ra PDF; so chuỗi QR; quét tay bằng ứng dụng ngân hàng (SC-003).

- [x] T049 [P] [US5] Test `internal/vietqr/vietqr_test.go`: `Payload(bin, account, amount, content)`
  đúng từng tag theo research R9, CRC-16 CCITT đúng với ví dụ có sẵn trong tài liệu VietQR (ghi nguồn
  trong test); BIN theo tên ngân hàng (Sacombank 970403); `SVG(payload)` ra SVG có `data-payload`
- [x] T050 [P] [US5] Test `internal/web/print_test.go`: `TestUS5_AC1` trang in có đủ trường
  contracts/phieu-in.md; `TestUS5_AC2` đơn còn nợ có SVG QR với `data-payload` bằng
  `vietqr.Payload(…)` (số tiền = còn nợ, nội dung = mã đơn); đơn trả đủ không có QR; thiếu tên tài
  khoản thì có dòng "Chưa có thông tin tài khoản…"; `TestUS5_AC4` `reprint=1` có "In lại", nợ theo lúc
  in
- [x] T051 [P] [US5] Test trình duyệt `internal/web/browser_print_test.go`: `TestTrinhDuyet_In`
  `TestUS5_AC3` in đơn 28 dòng ra PDF ở A4 và A5 (`page.PrintToPDF`): khổ trang đúng, đủ 28 mã hàng
  trong chữ PDF, các trường cuối phiếu có mặt
- [x] T052 [US5] Gói `internal/vietqr/vietqr.go`: `Payload`, CRC, bảng BIN nhỏ, `SVG` dùng go-qrcode
- [x] T053 [US5] `internal/web/print.go` + `templates/print_sale.html`, `static/print.js`, CSS in khổ
  theo `print.paper`: `GET /sales/{id}/print`

Ghi chú khi làm (19/12/2026):
- T049: ví dụ đối chiếu lấy từ README thư viện vietnam-qr-pay (mục "VietQR Động", CRC 53E6, đã tính
  lại); CRC kiểm thêm bằng giá trị chuẩn CRC-16/CCITT-FALSE ("123456789" → 29B1).
- T051: đọc chữ PDF bằng một hàm nhỏ trong test (`internal/web/pdf_test.go`, chỉ thư viện chuẩn),
  không thêm thư viện. Test thay `window.print` để PrintToPDF chạy được, và kiểm trang có tự gọi in.
- T053: phiếu tạm tính và hóa đơn dùng chung `templates/print_parts.html` (bảng dòng, phần tổng).
  "Tiền mặt" in số khách đưa, kèm "Tiền thối". Ngân hàng không có trong bảng mã BIN, hoặc thiếu số
  tài khoản, cũng in dòng "Chưa có thông tin tài khoản để tạo mã QR". Trang xem đơn có link "In hóa
  đơn", "In lại". Chữ "ĐÃ HỦY" đã có; lý do hủy thêm khi làm câu chuyện 7.

---

## Phase 10: Câu chuyện 7 - Hủy đơn (P2)

**Mục tiêu**: chủ hủy đơn có lý do; đơn không sửa được.

- [x] T054 [P] [US7] Test `internal/sales/acceptance_us7_test.go`: `TestUS7_AC1` chủ hủy có lý do →
  "Đã hủy", mã giữ, ra khỏi danh sách nợ; `TestUS7_AC2` nhân viên bị từ chối; `TestUS7_AC3` đơn có
  phiếu trả bị từ chối; `TestUS7_AC4` đơn đã thu (lúc bán + phiếu thu) ghi tiền phải hoàn, hình thức;
  `TestUS7_AC5` + `TestSC004_SuaDon` `UPDATE`, `DELETE` thẳng vào `sale_orders`, `sale_lines`,
  `receipts` bị cơ sở dữ liệu từ chối; không có route sửa đơn
- [x] T055 [US7] `internal/sales/cancel.go`: `Cancel` (khóa đơn, kiểm `cancel_sale`, lý do, data-model.md
  `sale_orders.cancel_refund`, `sale_orders.cancel_refund_method`, nhật ký `cancel`)
- [x] T056 [US7] `POST /sales/{id}/cancel` trong `internal/web/sales_view.go`; trang in đơn hủy có "ĐÃ
  HỦY"; test trong `internal/web/sales_view_test.go` viết trước (nhân viên gửi thẳng `403`)

Ghi chú khi làm (19/12/2026):
- Tiền phải hoàn = tiền thu lúc bán (tiền mặt sau thối, chuyển khoản) + phiếu thu. Chưa thu đồng nào
  thì không hỏi hình thức hoàn.
- "Không tính vào doanh số" (7.1): chưa có báo cáo doanh số; báo cáo (đặc tả sau) lọc bỏ đơn hủy.
- Trang đơn: ô hủy chỉ hiện cho người có quyền `cancel_sale`, đơn chưa hủy, chưa có phiếu trả. Đơn hủy
  hiện lý do, người hủy, tiền phải hoàn; phiếu in có "ĐÃ HỦY" kèm lý do.
- Câu chuyện 6 phải lưu ý (review T055): lập phiếu trả phải khóa đơn (`FOR UPDATE`) rồi kiểm lại trạng
  thái, để không lọt phiếu trả vào đơn đang bị hủy cùng lúc.
- Anh Dũng chốt 19/12/2026: hủy đơn trả một phần bằng tiền trả hàng (đổi hàng) thì phần đó không hoàn,
  phiếu trả cũ dùng lại được (FR-044). Tiền phải hoàn chỉ gồm tiền mặt, chuyển khoản lúc bán và phiếu
  thu. Migration cho dùng lại (bỏ `UNIQUE` của `return_credit_id`, thay bằng chỉ mục duy nhất trên đơn
  `completed`) làm trong T059, test trong T058.

---

## Phase 11: Câu chuyện 6 - Trả hàng, đổi hàng (P2)

**Mục tiêu**: phiếu trả theo đơn gốc, theo thiết lập; đổi hàng = phiếu trả + đơn mới.

- [x] T057 [P] [US6] Test `internal/sales/acceptance_us6_test.go`: `TestUS6_AC1` chủ trả 5/22 cây →
  `TR000001`, 1.000.000, còn trả được 17; `TestUS6_AC2` trả quá số còn lại bị từ chối; `TestUS6_AC3`
  đơn còn nợ: trừ nợ trước, dư mới hoàn; `TestUS6_AC4` quá 7 ngày chỉ chủ, bắt lý do; `TestUS6_AC5`
  thiết lập `owner` nhân viên bị từ chối, `sellers` thì trả được trong hạn; `TestUS6_AC6` phí 10% →
  900.000, phí 100.000; `TestUS6_AC7` thu khác không hoàn; giảm đơn chia theo tỷ lệ được trừ; trả hết
  dòng qua nhiều lần không vượt số đã thu (research R5)
- [x] T058 [P] [US6] Test `internal/sales/exchange_test.go`: `TestUS6_AC8` đổi hàng: phiếu trả giữ
  `credit_amount`, đơn mới `return_code` trừ đúng số; dùng lại phiếu đã dùng, trừ quá số còn lại bị từ
  chối; hủy đơn đã trừ tiền trả hàng thì phiếu trả dùng lại được cho đơn khác, tiền phải hoàn không
  gồm phần đó (FR-044)
- [x] T059 [US6] `internal/sales/returns.go`: `CreateReturn` (khóa đơn, luật thiết lập, data-model.md
  `return_lines.qty`, `sale_returns.applied_to_debt`, `sale_returns.credit_amount`,
  `sale_returns.reason`, mã `TR`, nhật ký); `Create` nhận `ReturnCode` (data-model.md
  `sale_orders.paid_return_credit`, `sale_orders.return_credit_id`); `Cancel` bỏ `paid_return_credit`
  khỏi tiền phải hoàn (FR-044, chốt 19/12/2026)
- [x] T060 [US6] Trang tạm `GET /sales/{id}/return`, `POST /sales/{id}/returns`, `GET
  /returns/{id}/print` (`internal/web/returns.go`, `templates/sale_return.html`,
  `print_return.html`); test `internal/web/returns_test.go` viết trước (`TestUS6_AC9` phiếu in đủ
  trường contracts/phieu-in.md)

Ghi chú khi làm (19/12/2026):
- Phần dư sau khi trừ nợ: người lập chia vào tiền mặt, chuyển khoản, giữ cho đơn mới (phải cộng đúng);
  để trống cả ba thì hoàn hết tiền mặt.
- Đổi hàng: đơn mới trừ trọn số giữ ở phiếu trả, số giữ không được lớn hơn khách cần trả (đổi sang đơn
  rẻ hơn thì phần dư hoàn tiền mặt ngay trên phiếu trả). Migration 00019: một phiếu trả chỉ trừ vào một
  đơn chưa hủy.
- Quá hạn tính theo ngày lịch giờ Việt Nam: bán ngày 18, hạn 7 ngày thì ngày 25 vẫn trong hạn.
- Lập phiếu trả khóa đơn (`FOR UPDATE`) rồi kiểm trạng thái, số đã trả, còn nợ; test hai người trả cùng
  lúc. Trang tạm: link "Trả hàng" trên trang đơn, phiếu trả có link in; thanh toán nháp có ô mã phiếu
  trả.

---

## Phase 11b: Câu chuyện 6 sửa - Phiếu đổi trả gắn đơn cũ (P2, đặc tả sửa 20/12/2026, `6a0f55e`)

**Mục tiêu**: thay "phiếu trả + đơn mới trừ tiền giữ" bằng một phiếu đổi trả gắn đơn gốc (đơn gốc giữ
nguyên): hàng trả, hàng mới, chênh → khách trả thêm (nợ cộng vào đơn gốc) hoặc hoàn (trừ nợ trước); tiền
hàng trả không làm tròn, có phần chặn (FR-040–FR-043, tiêu chí 6.1–6.15). Đặc tả đổi nên các test của
cách cũ phải sửa theo đặc tả mới (không phải sửa cho qua): `TestUS6_AC8_DoiHang` (exchange_test.go),
`TestUS6_HaiDonCungDungPhieuTra` (concurrency_test.go), `TestUS6_DoiHangQuaWeb` (returns_test.go) bỏ
vì tính năng "giữ tiền cho đơn mới" không còn; phần "trừ tiền trả hàng không hoàn" trong
`TestUS7_AC4_TienPhaiHoan` bỏ theo FR-044 mới; công thức nợ trong `TestSC005_TongNo` theo FR-026 mới.

- [x] T066 Migration `00020_exchange.sql` theo data-model.md: `sale_lines.return_id`; cột mới của
  `sale_returns` (`new_goods_total`, `extra_*`, `paid_*`, `cash_given`, `change_given`); bỏ
  `credit_amount`, `sale_orders.paid_return_credit`, `return_credit_id` (chỉ mục 00019); ràng buộc chênh;
  dựng lại view `sale_order_balances` (FR-026); trigger chặn sửa, xóa giữ nguyên cho bảng mới, cột mới.
  Test `internal/db` chạy lên, xuống
- [x] T067 [P] [US6] Test `internal/sales/acceptance_us6_test.go` viết trước: sửa `TestUS6_AC1` (đơn gốc
  không đổi, hoàn 1.000.000), thêm `TestUS6_AC8_DoiReHon` (hoàn 200.000), `TestUS6_AC9_DoiDatHon`
  (trả thêm 284.500, trả thiếu thì nợ đơn gốc tăng, thu bằng phiếu thu đơn gốc), `TestUS6_AC10_GiaSan`,
  `TestUS6_AC11_ChanTongTra` (1.284.500, phần chặn −67), `TestUS6_AC12_TraHangMoi` (hạn tính từ ngày
  phiếu), `TestUS6_AC13_XemDonGoc`; bỏ `exchange_test.go`; `concurrency_test.go`: bỏ
  `TestUS6_HaiDonCungDungPhieuTra`, thêm hai người cùng đổi trả một đơn còn nợ (không trừ nợ quá)
- [x] T068 [US6] `internal/sales/returns.go`: `CreateReturn` nhận hàng mới (dùng chung `build` dòng của
  đơn, FR-021), tính chênh, khách trả thêm (FR-025), hoàn trừ nợ trước, phần chặn FR-041, hạn theo ngày
  của dòng; bỏ `useReturnCredit`, `ReturnCode`, `PaidReturnCredit` khỏi `order.go`, `pay.go`,
  `payment.go`, `drafts.go`; `Cancel` từ chối đơn có phiếu đổi trả, bỏ phần tiền trả hàng (FR-044);
  `Get` tách dòng đơn (`return_id` NULL) khỏi dòng phiếu
- [x] T069 [US6] Sửa `TestUS7_AC4_TienPhaiHoan`, `TestSC005_TongNo` theo FR-026, FR-044 mới (viết
  trước T068 phần hủy, nợ)
- [x] T070 [US6] Trang tạm `internal/web/returns.go`, `templates/sale_return.html`: thêm dòng hàng mới
  (chọn hàng như nháp), ô khách trả thêm hoặc hoàn; bỏ ô mã phiếu trả khỏi thanh toán nháp; trang đơn liệt
  kê phiếu đổi trả, trang phiếu có link đơn gốc; `print_return.html` theo contracts/phieu-in.md (QR khi
  đơn gốc còn nợ). Test `internal/web/returns_test.go` viết trước: `TestUS6_DoiTraQuaWeb`,
  `TestUS6_AC14_PhieuIn`
- [x] T071 [US6] Cả bộ test tuần tự, review đợt sửa theo superpowers:requesting-code-review, sửa theo
  review

Ghi chú khi làm (20/12/2026):
- Hàng mới của phiếu đổi trả là dòng `sale_lines` của đơn gốc có `return_id`; `sales.Get` chỉ đọc dòng
  `return_id` NULL, trang đổi trả liệt kê cả hàng mới của các phiếu trước để trả tiếp.
- Đặc tả đổi nên ngoài các test đã nêu, `TestUS6_AC7_GiamDonThuKhac` đổi số chờ từ làm tròn (977.200, −73)
  sang số thực (977.273, 0); ba test migration bỏ cột `credit_amount` khỏi câu INSERT. `TestUS7_AC4` không
  có phần tiền trả hàng nên giữ nguyên.
- Trang tạm nhập hàng mới bằng mã hàng, tên đơn vị (trống = cơ bản), số lượng, giá (trống = giá lẻ);
  màn hình thật làm ở đợt giao diện.
- Lời báo hủy đơn vẫn ghi "đã có phiếu trả" vì `TestUS7_AC3` kiểm chữ này; đổi chữ thì phải đổi test, để
  anh Dũng quyết.

---

## Phase 12: Nghiệm thu và hoàn thiện

- [x] T061 Test `internal/sales/sc001_test.go`: `TestSC001_LapLaiHoaDonKiotViet` theo research R12: làm
  tròn tới 1 đồng; tổng tiền hàng, thu khác, khách cần trả, còn nợ khớp 100%; in số đơn thiếu mã hàng,
  giá lẻ đồng. Lệch thì báo anh Dũng, không sửa test cho qua
- [x] T062 [P] Test `internal/web/permission_sales_test.go`: `TestSC004_GuiThang` nhân viên gửi thẳng
  mọi route ghi cần quyền chủ (giá, thiết lập, hủy, trả hàng khi `owner`, đơn dưới giá sàn) → `403`
  hoặc `422`, không ghi gì
- [x] T063 [P] Test `internal/sales/sc005_test.go`: `TestSC005_TongNo` sau một chuỗi đơn, phiếu thu,
  phiếu trả, hủy: tổng `Debts` = Σ (khách cần trả − đã trả − phiếu thu − trả hàng trừ nợ) của đơn chưa
  hủy, tính độc lập trong test
- [x] T064 [P] Cập nhật tài liệu: docs/tai-lieu-chot (quy-tac-gia.md, mau-in.md trỏ tới thiết lập),
  specs/001-danh-muc-hang-hoa/contracts/mau-nhap-danh-muc.md trỏ tới contracts/mau-nhap-gia.md,
  docs/yeu-cau.md đánh dấu phần đã làm
- [ ] T065 Chạy cả bộ test tuần tự, `gofmt`, `go vet`; review cả đợt theo
  superpowers:requesting-code-review; kiểm tay theo quickstart.md mục 2 cùng anh Dũng (SC-003 quét QR)

Ghi chú khi làm (20/12/2026):
- T061: lập lại 1.738/1.859 hóa đơn "Hoàn thành", khớp 100%. Không lập được 121: 119 có mã hàng không
  còn trong danh mục, 2 có giá bán số lẻ đồng (KiotViet cho 2,5 đ, 1,56 đ). Đơn vị "m" của KiotViet so
  như "mét" (luật gộp đơn vị ở đặc tả 001).

---

## Phase 13: In 2 liên, ký nhận, sang trang; nháp hết hạn (đặc tả sửa 21/12/2026)

**Mục tiêu**: FR-053–055 (tiêu chí 5.5–5.8, 6.16), FR-075 (10.10–10.13), FR-030 thêm `print.copies`,
`sales.draft_keep_days`; thu khác mặc định "Phụ xe" (mau-in.md).

- [x] T072 [P] Test `internal/settings`: `print.copies` (1–3, mặc định 2), `sales.draft_keep_days` (≥ 1,
  mặc định 7), đổi có nhật ký; trang `/settings/sales` có hai ô mới
- [x] T073 [P] [US10] Test `internal/sales/acceptance_us10_test.go` viết trước: 10.10–10.13 (hạn = lần sửa
  cuối + số ngày; mở xem không gia hạn; quá hạn không mở, sửa, thanh toán được; `PurgeExpiredDrafts` xóa và
  ghi nhật ký "hệ thống xóa nháp hết hạn"; đổi thiết lập tính lại hạn)
- [x] T074 [US10] `internal/settings` hai khóa mới; `internal/sales/drafts.go` hạn nháp, coi quá hạn là đã
  xóa, `PurgeExpiredDrafts`; `cmd/thuantien` chạy lúc khởi động và mỗi giờ; phiếu tạm tính in "Giá có hiệu lực
  đến <ngày>"
- [x] T075 [P] [US5] Test `internal/web/print_test.go`, `browser_print_test.go` viết trước theo
  contracts/phieu-in.md mục kiểm: 2 liên theo bộ, tên liên, câu xác nhận (có, không có nợ), hai ô ký, tên
  người bán dưới ô ký; tạm tính 1 bản không ký; không có nền màu (CSS phiếu in không có `background` khác
  trắng); đơn 28 dòng A4: mỗi liên đủ 28 mã, "Trang 1/2", khối cuối cùng trang với "Khách cần trả"
- [x] T076 [P] [US6] Test phiếu đổi trả in: tiêu chí 6.16 (2 liên, câu xác nhận theo trường hợp, ô ký)
- [x] T077 [US5] `templates/print_parts.html`, `print_sale.html`, `print_return.html`, `print_draft.html`,
  `static/print.js`: dựng liên, chân trang, khối cuối liền, câu xác nhận, ô ký, chỉ đen trắng (theo bản vẽ 6)
- [x] T078 [US2] Test rồi sửa: khoản thu khác mới trên nháp có tên mặc định "Phụ xe" (trang tạm và màn
  hình); không chữ "phí giao", "phí vận chuyển" trong mọi mẫu in (test tìm chữ trong HTML in)
- [ ] T079 Cả bộ test tuần tự, review theo superpowers:requesting-code-review, sửa theo review; in thử trên
  máy in A4 của cửa hàng cùng anh Dũng

---

## Phase 14: Câu chuyện 11 - Màn hình bán hàng (P1, bản vẽ 5)

**Mục tiêu**: thay trang tạm bằng màn hình bố cục B (FR-080–087). Quy tắc nhìn: giao-dien.md "Màn hình bán
hàng". Mỗi việc trình duyệt có test `TestTrinhDuyet_BanHang_…` (chromedp, Brave) viết trước, chạy thấy đỏ.

### Nền

- [x] T080 Migration `00022_line_pieces.sql` theo data-model.md (`line_pieces`, trigger khóa đoạn của dòng
  hóa đơn); hàm kiểu đoạn theo đơn vị trong `internal/units` (test trước)
- [x] T081 [P] Test `internal/sales` viết trước: quy cách nháp (thay danh sách đoạn, số lượng = tổng, 3 chữ
  số lẻ, đoạn sai bị từ chối, bỏ quy cách giữ số lượng), thanh toán chép đoạn, phiếu đổi trả hàng mới có
  đoạn, `sales.Get` trả đoạn (11.20–11.22, FR-083)
- [x] T082 [P] Test `internal/sales` viết trước: đổi mẫu (cùng họ, còn kinh doanh; giữ số lượng, quy cách,
  ghi chú; giá lẻ mới, giảm 0; không có đơn vị thì về đơn vị cơ bản, khác kiểu bỏ quy cách) (11.24, FR-084);
  đổi đơn vị (11.18)
- [x] T083 `internal/sales/drafts.go`: `SetPieces`, `ChangeProduct`, `ChangeUnit`; `Pay`, `CreateReturn`,
  `Get` theo đoạn quy cách
- [ ] T084 [P] Test `internal/web` viết trước: các route mới ở contracts/man-hinh.md (quyền, `HX-Request`
  trả mảnh, `410` nháp hết hạn, `GET /sell/open` mã sai `404`), trang tạm cũ chuyển về `/sell` (FR-087)
  - Phần route đã xong 21/12/2026 (sell_routes_test.go). Còn phần FR-087: làm cuối Phase 14, khi màn hình
    đủ chức năng thay trang tạm; nhiều test web cũ đọc trang tạm, chuyển các test đó cần anh Dũng duyệt.
- [x] T085 `internal/web/sell.go`, `templates/sell*.html`: trang `/sell` và các mảnh; route mới; menu
  "Bán hàng" trỏ `/sell`

### Trình duyệt (`static/sell.js`, `style.css` theo giao-dien.md)

- [x] T086 [P] Test trình duyệt: tab, nhãn loại, tên "Nháp N", F2, đóng tab giữ nháp trong "Nháp chờ", tải
  lại trang còn tab, nháp tự lưu ghi giờ, mất mạng báo đỏ, thanh toán đổi tab tại chỗ, ô Mở đơn, dải bước
  (11.1–11.10)
- [x] T087 Làm cho T086 xanh
  - Thêm khi làm (21/12/2026): mỗi lúc một lần lưu, sửa trong lúc chờ thì xếp hàng; kết quả về không xóa
    chữ đang gõ ở ô khác; F9 gửi ô đang gõ dở và chờ lưu xong mới thanh toán (test LuuChongNhau,
    LuuKhongXoaChuDangGo, ThanhToanSauKhiLuu).
  - Sửa theo review: chuyển tab giữa lúc lưu, mất mạng, thanh toán không đè tab đang xem và không bỏ lần
    sửa nào (tab chưa lưu có dấu ● đỏ); tải tab hỏng thì quay về tab cũ; thùng rác bỏ dòng tại chỗ; tab
    nhớ trong máy hỏng thì bỏ ngay (browser_sell_review_test.go).
- [x] T088 [P] Test trình duyệt: ô tìm (↑↓ Enter, ô trống lại, "đã có ở dòng N"), khung lọc (cây nhóm,
  thuộc tính, bấm ô thêm hàng, số đã thêm) (11.13–11.15)
- [x] T089 Làm cho T088 xanh
  - Thêm khi làm (21/12/2026): ô tìm tối đa 30 hàng (SearchLimit 20 → 30 theo 11.13, hợp đồng sửa theo);
    GET /sell/browse lọc nhóm (gồm nhóm con, nhóm con hiện tick khóa), thuộc tính chỉ của hàng đang bán trong
    nhóm đã chọn (catalog.AttributeOptionsIn), 24 ô một trang, tham số sai 422 (sell_browse_test.go);
    thao tác nhanh hơn máy chủ: bấm liền nhiều ô đủ dòng, kết quả tìm cũ không đè, gõ lúc khung đang tải
    không mất chữ (browser_sell_find_test.go).
  - Sửa theo review: Enter ngay sau khi gõ thêm thì thêm hàng của chữ mới; thuộc tính còn tick mà nhóm
    không có thì bỏ, không lọc ngầm; thêm dòng mất kết quả thì đọc lại nháp trước khi gửi lại (không trùng
    dòng); báo "đã có" cả khi lần thêm trước đang lưu. Để sau: gộp truy vấn giá khung lọc (~72 truy vấn mỗi
    lần lọc, chạy máy cục bộ vẫn nhanh).
- [x] T090 [P] Test trình duyệt: dòng hàng (−/+, không xuống 0, thùng rác, đổi đơn vị), khung giá (giảm tự
  điền VND / %, cao hơn để trống, chữ dưới ô), khung quy cách (gõ nhanh `3.3x8 1.5x4`, đoạn sai, theo QC,
  bỏ quy cách), ghi chú, khung chi tiết (tối nền, bấm ngoài đóng, đổi mẫu, nút viền đứt) (11.16–11.25)
- [x] T091 Làm cho T090 xanh
  Ghi chú (21/12/2026): browser_sell_line_test.go (DongHang, DongHangBien, QuyCach, QuyCachBien, ChiTiet,
  DongHangSoat), sell_detail_test.go (chọn mẫu gần nhất, tham số /sell/product). Tự chọn: nút − chỉ chặn khi
  kết quả ≤ 0 (1,5 − thành 0,5); Esc ở khung giá cũng lưu như Enter; xóa trống ô giá bán thì không đổi.
  Sửa theo review: F9 / phím tắt khi khung giá mở (lưu trước), bấm ô giá dòng khác (lưu khung cũ), giảm gõ
  sai (báo, giữ khung), F2 khi mở khung quy cách (chặn, báo), ô ghi chú mất khi nháp vẽ lại. Để sau: tổng
  quy cách phía trình duyệt cộng số thực (chỉ xem trước, máy chủ tính đúng), xem trước giảm % làm tròn
  theo số thực.
- [x] T092 [P] Test trình duyệt: cột phải (giảm đơn, thu khác "Phụ xe", ba tab trả tiền, "Khách trả đủ",
  "để trống là bán nợ", tiền thối, còn nợ), nút cuối, hóa đơn chỉ xem (Thu nợ, Hủy mờ khi có phiếu đổi trả),
  tab đổi trả (−/+ không quá còn trả được, hàng mới, chênh, lưu), khung chọn hóa đơn F7 (11.10–11.12,
  11.26–11.28)
- [x] T093 Làm cho T092 xanh
  Ghi chú (23/12/2026): browser_sell_pay_test.go (CotPhai, TabTraTien, HoaDonXem, HoaDonXemNhanVien, DoiTra,
  DoiTraTien, ChonHoaDon), return_preview_test.go. Tự chọn: tab trả tiền nhớ theo tab chứng từ, ô tiền đang
  ẩn không tính khi thanh toán; Thu nợ, Hủy đơn mở khung nhỏ trên tab hóa đơn (back=sell), lỗi thì khung còn
  mở, giữ số đã gõ; tab đổi trả tính tiền bằng sales.PreviewReturn (chạy CreateReturn rồi bỏ giao dịch), hoàn
  chọn một cách (tiền mặt hoặc chuyển khoản), hàng mới theo giá lẻ (chưa có khung giá như nháp), chỉ nút Lưu
  mới lưu (Enter không lưu, lỗi tìm ra khi test); khung F7 tìm theo mã (bỏ qua mốc ngày) hoặc theo hàng.
- [x] T094 [P] Test trình duyệt: khung In (công tắc nhớ theo máy, tự mở hộp in), bảng phím tắt, F-phím,
  Alt+1…9, Esc; đơn 3 dòng chỉ bằng bàn phím, F9 ô tiền trống (11.29–11.32, SC-006)
- [x] T095 Làm cho T094 xanh
  Ghi chú (23/12/2026): browser_sell_keys_test.go (KhungIn, PhimTat, ChiBanPhim, F9OTrong). Tự chọn: ô tìm
  trống thì Tab tới ô số lượng dòng cuối (dòng vừa thêm); công tắc tự in lưu `sell.autoprint` theo máy;
  trang in mở bằng window.open ngay khi kết quả thanh toán về (trình duyệt có thể hỏi cho mở cửa sổ).
- [x] T096 Test `style_test.go`: màn hình chỉ dùng biến `--fs-*`, `--c-*` (như các trang khác)
- [ ] T097 Cả bộ test tuần tự, `gofmt`, `go vet`; review cả phase theo superpowers:requesting-code-review;
  sửa theo review; anh Dũng dùng thử trên máy cửa hàng, chỉnh theo ý anh (giao-dien.md ghi lại)
  - 23/12/2026: review phase xong, sửa 6 điểm có test đỏ trước (browser_sell_phase_test.go, sell_routes_test.go).
    Còn chờ anh Dũng dùng thử. Việc nhỏ để sau: popup giá mở lại khi bấm ngoài, lời báo 410 lặp cho việc đang
    chờ, 422 của tab ẩn mất lời báo, 422 khi thanh toán mất số tiền đã gõ, GET cũ khi đổi tab nhanh A→B→A, lỗi
    500 khi mở báo "mất mạng", F9 báo hai lần.

---

## Phase 15: Trang Đơn hàng, thanh menu (đặc tả sửa 22/12/2026, bản vẽ 7)

**Mục tiêu**: tiêu chí 9.3–9.11, FR-088. Trang `/sales` (trang tạm hiện có) thành trang Đơn hàng theo bản
vẽ 7; thanh menu có Bán hàng, Đơn hàng, Thiết lập bán hàng. Làm trước T092 để anh Dũng dùng trên máy chạy
thử sớm.

- [x] T098 [P] Test `internal/web/menu_test.go`: menu chủ = Bán hàng, Đơn hàng (link thẳng), Hàng hóa ▾;
  ⚙ có Thiết lập bán hàng, Nhật ký đăng nhập; nhân viên không thấy Thiết lập bán hàng, Hàng đã xóa;
  không có mục "Đơn còn nợ"; trang `/sales/{id}` đánh dấu Đơn hàng đang mở (FR-088). Test menu cũ ghim
  theo giao-dien.md sửa theo giao-dien.md mới (giao-dien.md đổi cùng đặc tả)
- [x] T099 Làm cho T098 xanh (`internal/web/menu.go`)
- [x] T100 [P] Test `internal/sales/list_test.go` (dữ liệu: đơn ở tháng trước, tháng này, hôm nay; đơn
  hủy; đơn còn nợ; đơn trả tiền mặt, chuyển khoản, hỗn hợp; đơn có giao; đơn có phiếu đổi trả; nháp;
  hai người bán): mặc định chỉ hóa đơn chưa hủy trong tháng (9.3, 9.5); mã đơn `12`/`bh12`/`000012`
  ra đơn tháng trước dù lọc tháng này, mã `abc` báo lỗi (9.4); `ton 4 dem` khớp đơn có một hàng đủ chữ,
  không khớp đơn có "tôn" ở hàng này, "dem" ở hàng khác (9.7); mỗi mục lọc riêng và kết hợp AND (9.8);
  dòng tổng tính trên mọi đơn khớp, bỏ đơn hủy, nháp, đúng SC-005 khi có phiếu thu, phiếu đổi trả (9.9);
  mốc Tuần này, Tuần trước theo tuần bắt đầu thứ Hai, giờ Việt Nam (biên: 23:59 Chủ nhật, 00:00 thứ Hai);
  tham số cũ (`status=debt`, `product=`) vẫn chạy (contracts/man-hinh.md)
- [x] T101 Làm cho T100 xanh (`internal/sales/list.go`: `ListQuery` mở rộng, một câu truy vấn đếm và
  cộng tổng). Ghi chú 22/12/2026: thêm `SearchDocs`/`DocQuery` riêng (giữ `List` cũ cho tham số cũ);
  migration `00023_vn_fold.sql` (hàm bỏ dấu trong câu truy vấn, test so với `textnorm.Fold` trên cả danh mục
  mẫu). Phiếu đổi trả tính như hoàn thành; nháp bỏ qua trạng thái; chọn Thanh toán/Cách trả thì chỉ còn
  hóa đơn; dòng tổng chỉ cộng tiền hóa đơn chưa hủy. Thử 6 cách viết sai, test bắt cả 6
- [x] T102 [P] Test trình duyệt `internal/web/browser_sales_list_test.go`: thanh lọc lọc ngay, địa chỉ
  giữ lựa chọn, Quay lại về đúng chỗ (9.3, 9.8); khung ☰: Enter tìm, Esc đóng, nhãn × bỏ đúng ô, nút ☰
  đổi màu (9.6); khung mốc thời gian nổi ra ngoài thanh lọc, chọn mốc thì ô đổi chữ; Tùy chỉnh: Hủy
  không đổi gì, Áp dụng thì lọc và ô ghi khoảng; dòng gợi ý khi tìm mã (9.4); tô vàng phần khớp (9.7);
  bấm dòng nháp mở màn hình bán hàng, dòng hóa đơn mở trang xem đơn (9.10); không có đơn (9.11);
  `/sales/debts` vẫn mở được
- [x] T103 Làm cho T102 xanh (`templates/sales_list.html`, `static/sales.js` nếu cần, CSS theo biến
  `--fs-*`, `--c-*`). Làm: `templates/sale_orders.html`, `static/orders.js`, `sales_orders.go`; dòng nháp
  mở bằng `/sell?mo=draft-<số>` (sell.js); địa chỉ cũ của trang tạm vẫn ra trang tạm (9.1)
- [x] T104 Cả bộ test tuần tự; review theo superpowers:requesting-code-review; sửa theo review; đưa lên
  máy chạy thử cho anh Dũng xem (22/12/2026, bản e3ab7f7; 3 điểm review chờ anh Dũng quyết)

---

## Phase 16: Khung chi tiết đơn, bỏ trang tạm (đặc tả sửa 23/12/2026)

**Mục tiêu**: tiêu chí 9.10, 9.13, 9.14, FR-087. Bấm dòng trên trang Đơn hàng hiện khung chi tiết; địa chỉ
trang tạm cũ chuyển về màn hình mới. Làm trước khi release 0.2.0.

- [x] T105 [P] Test `internal/web/sales_detail_test.go` viết trước: `GET /sales/{id}`, `GET /returns/{id}` có
  `HX-Request` trả mảnh khung (đủ các phần 9.13; đơn hủy; nút theo quyền 9.14: nhân viên không có Hủy, Hủy
  mờ khi có phiếu đổi trả, Thu nợ chỉ khi còn nợ); không có `HX-Request` thì `303` về `/sales?xem=…`;
  mã không có `404`; `/drafts`, `/drafts/{id}`, `/sales/{id}/return` chuyển `303` đúng địa chỉ (FR-087);
  Thu nợ, Hủy với `back=orders` trả lại mảnh khung (lỗi `422` giữ số đã gõ)
- [x] T106 Chuyển các test web cũ đọc trang tạm (drafts_test, drafts_charge_test, drafts_expiry_test,
  permission_sales_test, sales_view_test, returns_test, print_test, menu_tree_test) sang route mới; giữ ý
  từng test (luật tính tiền, quyền, hết hạn), không bỏ test nào (anh Dũng duyệt 23/12/2026)
- [x] T107 Làm cho T105, T106 xanh: mảnh khung, chuyển hướng, `back=orders`; `/sell?mo=return-{id}` mở tab
  đổi trả; xóa template, handler trang tạm không còn dùng
- [x] T108 [P] Test trình duyệt `browser_sales_detail_test.go`: bấm dòng mở khung, Esc/✕/bấm ngoài đóng,
  địa chỉ có `xem=` (tải lại vẫn mở), ↑↓ sang đơn kế, sang khung phiếu đổi trả và về đơn gốc, Thu nợ xong
  dòng trong danh sách cập nhật, Đổi trả mở tab trình duyệt mới đúng địa chỉ
- [x] T109 Làm cho T108 xanh (làm ở `static/orders.js` có sẵn của trang Đơn hàng, không tách file mới; CSS theo
  biến, class `.odetail*` để không đè `.detail` của bảng hàng)
- [x] T110 Cả bộ test tuần tự; review theo superpowers:requesting-code-review; sửa theo review; đưa lên
  staging
  - 23/12/2026: cả bộ xanh trên GitHub (48 phút); staging revision 00008. Review: sửa 3 điểm có test đỏ
    trước (giữ xem= sau Thu nợ, trả lời chậm không đè khung đơn khác, chờ dòng mới tối đa 2 giây khi mất
    mạng). Để sau: Quay lại (popstate) không mở/đóng khung theo xem=; khung chưa giữ con trỏ bên trong (Tab
    ra thanh lọc); dọn đường cũ không còn dùng (back=order, renderReturnForm, sale_return.html).

---

## Phụ thuộc

- Phase 1 → Phase 2 → mọi câu chuyện.
- US8 (Phase 3) trước US2 (làm tròn đọc thiết lập), US3, US5, US6.
- US1 (giá) trước US2 (giá lẻ tự điền).
- US2 trước US3, US4, US10, US9, US5, US7, US6 (đều cần đơn đã lưu).
- US4 trước US10 (thanh toán nhập tiền). Phiếu tạm tính (T045) làm trước trang in hóa đơn (T053);
  khi làm T053 thì hai trang dùng chung phần dòng hàng, phần tổng.
- US4 trước US6 (trả hàng trừ nợ), US7 (tiền phải hoàn), US5 (còn nợ, QR).
- US9 trước US5 (trang in mở từ trang xem đơn; hàm `Get` dùng chung).
- US7 và US6 độc lập với nhau, trừ tiêu chí 7.3 (cần phiếu trả): test 7.3 tạo phiếu trả bằng SQL
  trong test nếu US6 chưa xong, đổi sang `CreateReturn` khi xong.
- Phase 12 sau tất cả (trừ Phase 13, 14 thêm 21/12/2026).
- Phase 13 trước Phase 14 (màn hình dùng thiết lập mới, nháp hết hạn trả `410`). Trong Phase 14: T080–T085
  trước các việc trình duyệt; T086–T087 trước các cặp sau (cần trang và tab).
- Release 0.2.0 sau Phase 14 và kiểm tay SC-003 (QR).

## Làm song song

- Phase 2: T002, T003, T004, T005 (test) cùng lúc; T007–T010 tuần tự (số migration); T011 song song.
- Trong mỗi câu chuyện: các việc test có `[P]` viết cùng lúc; việc code theo thứ tự ghi.
- US1: T017 (kiotviet), T018 (catalogfile), T019 (catalog) độc lập với T016 (pricing).
- US5: T049 (vietqr) làm được ngay sau Phase 2, không cần đơn.

## Cách làm từng phần

1. **MVP** (đủ để anh Dũng thử bán trên trang tạm): Phase 1–7b (nền, thiết lập, giá, lập đơn, giá sàn,
   thu tiền, bán nợ, đơn nháp, tạm tính, thanh toán). Dừng kiểm: lập lại vài hóa đơn thật qua `/drafts`.
2. Thêm US9, US5: xem lại đơn, in có QR. Dừng kiểm: in thử trên máy in A4 của cửa hàng, quét QR.
3. Thêm US7, US6: hủy, trả, đổi hàng.
4. Phase 12: nghiệm thu bằng file hóa đơn KiotViet, rồi anh Dũng nói "release" thì ra 0.2.0.
