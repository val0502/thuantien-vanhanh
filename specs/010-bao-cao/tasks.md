# Việc: Báo cáo, trang chính, xuất Excel (010, 0.11.0)

TDD: mỗi việc viết test trước, chạy thấy đỏ, code cho xanh. Mã test `TestQT10_…` (gói), `TestTrinhDuyet_BaoCao_…`.

## Giai đoạn 1: nền

- [x] T001 Migration 00033 theo data-model.md (report_sales, report_charges, hàm, trigger, report_rebuild, quyền
  view_reports). Test: bán đơn 2 dòng (có giảm giá đơn) → 2 dòng report_sales, doanh thu trừ phần giảm; trả 1 dòng →
  thêm dòng âm ngày trả; hủy đơn → mất hết dòng của đơn; đơn đặt phần giao → có dòng; dòng chưa giá vốn → cost NULL;
  đơn có thu khác → report_charges; `report_rebuild()` cho cùng kết quả.
- [x] T002 Quyền `view_reports` trong `auth.Perms` nhóm "Báo cáo"; menu Báo cáo theo quyền. Test: Quản lý, Giám đốc
  có; Thu ngân không; menu không hiện với thu ngân; `/reports/*` thu ngân → 403 (TestQT3 sổ đường dẫn thêm dòng).
- [x] T003 Gói `reports`: Filter (ParseFilter, Values, kỳ tháng/tuần/ngày theo giờ Việt Nam, tuần từ thứ hai), kiểm
  từ ≤ đến. Test bảng: tháng này mặc định; tuần chứa 3/1 bắt đầu 29/12; đến < từ → lỗi.
- [x] T004 Gói `xlsx`: Sheet, Col kinds, Write (StreamWriter), ghi chú lọc ở đầu. Test: đọc lại file: tiền là số,
  ngày là ngày, tiếng Việt đúng, 50.000 dòng ghi được.

## Giai đoạn 2: Câu chuyện 2, 3 (P1)

- [x] T005 [US2] `reports.Profit`: theo kỳ, cộng, chi phí, thu khác, thu khác trên đơn, lợi nhuận; đang lọc → chỉ
  lãi gộp; dòng chưa giá vốn tách riêng. Test theo Câu chuyện 2.1–2.5 (số đúng ví dụ trong đặc tả).
- [x] T006 [US2] Trang `/reports/profit`: ô lọc htmx, số tổng, bảng, JSON biểu đồ; `static/charts.js` (cột đôi, chú
  thích, rê chuột). Test web: lọc trên đường dẫn, "—" khi lọc khách; test trình duyệt: đổi "Gộp theo" → bảng, biểu đồ
  đổi không bấm nút; rê chuột hiện số.
- [x] T007 [US3] `reports.By`: theo khách (Khách lẻ), thầu ((không thầu)), món, nhóm, người bán, thời gian; số đo
  doanh thu, lãi gộp, số đơn (đếm đơn khác nhau); tìm không dấu theo mã, tên, điện thoại; dòng chọn → đường theo kỳ;
  tối đa 8. Test theo Câu chuyện 3.1–3.8; dòng Cộng bằng Profit cùng lọc.
- [x] T008 [US3] Trang `/reports/by`: nút xem theo, số đo, ô tìm (`hx-trigger` gõ chờ 300 ms), dòng bấm thêm/bớt
  `sel`, màu theo thứ tự chọn (8 màu bản vẽ), thanh ngang 10 cao nhất, đường theo kỳ. Test trình duyệt: bấm 2 dòng →
  2 đường, bấm lại → 1; đổi xem theo → bỏ chọn; dòng 9 → báo.

## Giai đoạn 3: Câu chuyện 1 (P1)

- [x] T009 [US1] `reports.Home`: số hôm nay/tháng này và so sánh, quỹ, công nợ, 14 ngày, bán chạy, việc cần để ý
  theo quyền; bản rút gọn. Test theo Câu chuyện 1.1–1.5.
- [x] T010 [US1] Trang chính `/` (đầy đủ, rút gọn), chuyển trang sau đăng nhập theo quyền, bỏ trang tạm. Test web
  1.6–1.7 (thu ngân → /sell, thủ kho → /deliveries, không thấy chữ lãi); thay các test cũ dựa vào trang chính tạm
  (liệt kê trong commit). Test trình duyệt: đổi Hôm nay/Tháng này.

## Giai đoạn 4: Câu chuyện 4, 5 (P2)

- [x] T011 [US4] `reports.Expenses` + trang `/reports/expenses` (thanh ngang, bấm loại mở danh sách phiếu chi). Test
  Câu chuyện 4.1–4.3.
- [x] T012 [US5] `reports.CashDaily`, `reports.DebtAging` + trang `/reports/cash`, `/reports/debts`. Test 5.1–5.2: số
  khớp trang Sổ quỹ, Công nợ cùng dữ liệu; tất cả quỹ không tính chuyển quỹ.

## Giai đoạn 5: Câu chuyện 6 (P2)

- [x] T013 [US6] `web.sendXLSX`, mảnh nút "Xuất Excel", `?format=xlsx` cho các báo cáo và danh sách hàng (dùng
  cột đang hiện; bỏ giá vốn khi thiếu quyền). Test 6.2–6.4.
- [x] T014 [US6] `?format=xlsx` cho khách hàng, thầu, đơn bán, đơn còn nợ, đơn đặt, chờ giao, phiếu nhập, nhà cung
  cấp, kiểm kho, sổ quỹ, công nợ, nhân sự (cột riêng chỉ khi có quyền). Test 6.1 (230 đơn, trang 50 → file 230 dòng)
  và một test mỗi danh sách: số dòng bằng danh sách cùng lọc, tiêu đề cột đúng.

## Giai đoạn 6: hoàn tất

- [x] T015 Lệnh `thuantien reports rebuild [--check]`. Test: sửa tay một dòng report_sales → --check báo lệch;
  rebuild sửa lại.
- [x] T016 Đo SC-1002 (150.000 dòng giả, đổi lọc < 2 giây); giao-dien.md mục "Báo cáo, trang chính (bản vẽ 17)";
  ảnh chụp so bản vẽ 17; CHANGELOG 0.11.0 (chưa phát hành).
- [x] T018 [US1] Chờ giao chỉ xem (FR-1012, câu chuyện 1.7): test trước — tài khoản chỉ có "Xem hàng hóa" mở /deliveries
  thấy thẻ, mở đơn, xuất Excel; không thấy nút gán, giao xong, chia chuyến; gửi thẳng các lệnh đó bị chặn; đăng nhập
  vào /deliveries; menu có Chờ giao. Sửa internal/web/deliveries.go (quyền xem tách quyền thao tác), templates
  deliveries.html, home.go (landing), menu. Test cũ đổi theo (liệt kê trong commit).
- [x] T019 [US6] Nhập file thiếu cột thì giữ nguyên (FR-1011, đặc tả 001 tiêu chí 16): test trước — file chỉ 4 cột
  bắt buộc + Giá lẻ: chỉ giá đổi; không có cột Đơn vị: đơn vị quy đổi giữ; không có Nguyên liệu: nguyên liệu giữ; cột
  Tồn, Giá vốn: bỏ qua, xem trước ghi "Các cột chỉ xem, không nhập". Sửa internal/catalogfile (read.go ghi cột có mặt),
  phần so sánh, ghi khi nhập.
- [x] T020 [US6] Một nút Xuất Excel ở trang Hàng hóa (FR-1011): test trước — cột như trang + 4 cột bắt buộc, tên cột
  mẫu, cột chỉ xem sau cùng; cột Đơn vị bật thì có dòng đơn vị; chọn hàng thì chỉ hàng đó; xuất rồi nhập lại 0 sửa với
  vài bộ cột; quá 50.000 dòng báo. Sửa internal/web/products_xlsx.go, product_list.html (bỏ nút "Xuất bảng đang xem"),
  /catalog/export dùng chung đường mới. Thay test của nút cũ, liệt kê trong commit.
- [x] T017 Review toàn nhánh (đặc tả trước, chất lượng sau), sửa theo review; cả bộ CI; anh Dũng thử trên máy thử.
  Anh Dũng nói "release" 01/01/2027 (cùng 0.12.0); thử tiếp trên staging.

## Phụ thuộc

T001 → T005, T007, T009, T015. T003 → T005–T012. T004 → T013 → T014. T002 trước mọi trang. Giai đoạn 2 và 3 làm
song song được sau giai đoạn 1.
