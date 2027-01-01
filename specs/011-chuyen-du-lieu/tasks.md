# Việc: Chuyển dữ liệu từ KiotViet, khách theo số (011, 0.12.0)

TDD: mỗi việc viết test trước, chạy thấy đỏ, code cho xanh. Mã test `TestQT11_…`, `TestKHG11_…` (gói),
`TestTrinhDuyet_ChuyenDuLieu_…`. Dữ liệu test: mã khách, số giả `0900…`; không tên, số thật.

## Giai đoạn 1: Câu chuyện 1 – khách theo số (P1)

- [x] T001 [US1] `customers.NormalizePhone` (T11) và luật Create/Update (FR-1101): bắt buộc số khi tạo, trống chỉ
  được khi đang trống, trùng là lỗi chặn (bỏ ConfirmPhone), khóa theo số. Test 1.1 (chuẩn hóa `+84`, khoảng trắng,
  chấm), 1.3, 1.4, 1.5, 1.7; hai giao dịch tạo cùng số thì một lỗi. Thay test cũ "trùng số vẫn lưu" (đặc tả 003
  quyết định 5 đổi): ghi tên test trong commit.
- [x] T002 [US1] Nhập khách KiotViet: số sai dạng, trùng trong file, trùng khách đang có → dòng lỗi; số chuẩn hóa.
  Test theo trường hợp biên của spec.
- [x] T003 [US1] `Search`: gõ đủ số → khách đó đầu tiên (1.1, 1.8). Ô Khách màn bán: dòng "Thêm khách mới với số
  này" (1.2), lỗi trùng có nút "Chọn KH…" (1.4), nhắc xin số khách không số + `POST /customers/{id}/phone` (1.6).
  Test web và test trình duyệt (gõ số → Enter chọn; số mới → thêm; khách không số → nhắc).

## Giai đoạn 2: nền nhập hóa đơn cũ

- [x] T004 Migration 00034 theo data-model.md; `cash_entries` bỏ đơn kiotviet. Test: chèn đơn kiotviet (không
  người bán, mã HD, trả dư) được; đơn app mã HD bị chặn; đơn kiotviet có tiền không vào sổ quỹ; phiếu thu nợ của
  đơn kiotviet vào sổ quỹ; nợ đầu kỳ NCC thứ hai bị chặn.
- [x] T005 Gói `legacy`: `Parse` mẫu nhập (contracts/mau-nhap-hoa-don-cu.md). Test: file đủ trang đọc đúng; từng lỗi
  ở mục "Lỗi" báo đúng trang, dòng.
- [x] T006 Thiết lập ngày chốt chuyển (`cutover.date`, quyền admin, sửa được khi chưa có đơn app từ ngày đó). Test
  câu chuyện 4.1.

## Giai đoạn 3: Câu chuyện 2, 3 (P1)

- [x] T007 [US2] `legacy.Import`: kiểm hết rồi ghi một giao dịch; đơn hoàn thành, hủy, sửa (nối hai chiều), HDO,
  món ngừng bán, mã cũ của đơn vị, khách lẻ còn nợ, trả dư; chép khách; cost theo T12; đơn đã có giống → bỏ qua,
  khác → legacy_diffs (T9); ngày từ ngày chốt → lỗi (4.2). Test 2.1, 2.3–2.8, 4.2; kịch bản độc lập câu chuyện 2.
- [x] T008 [US3] Trừ tồn đơn sau lần kiểm kê đầu tiên. Test kịch bản độc lập câu chuyện 3 (X, Y, 8:00, 10:00),
  3.3 (đúng giờ kiểm không trừ), 3.4 (đã trừ rồi KiotViet hủy → diff, tồn giữ).
- [x] T009 [US2] Phiếu chi cũ, trả hàng cũ, giá vốn đầu kỳ (T6, T8): ghi, bỏ qua mã đã có; báo cáo chi phí cộng
  phiếu chi cũ theo loại. Test: báo cáo chi phí tháng 12 có dòng "Xăng/Dầu (KiotViet)"; sổ quỹ không đổi; giá vốn
  đầu kỳ không ghi đè giá vốn từ phiếu nhập.
- [x] T010 [US2] So nợ với file khách KiotViet (2.2): đọc cột "Nợ cần thu hiện tại", trả khớp/lệch theo mã.
- [x] T011 [US2] Web `/legacy`: ngày chốt, nhập file (multipart), kết quả, các lần nhập, danh sách lệch; 403 cho
  người không có quyền admin (2.10). Xem đơn cũ: nhãn, người bán chữ, sửa từ / đã sửa thành; bản in "Hóa đơn cũ
  KiotViet". Test web; test trình duyệt nhập một file mẫu nhỏ.
- [x] T012 [US2] Nợ đầu kỳ nhà cung cấp (T7): nút ở trang NCC, trả bằng phiếu chi. Test: nhập nợ đầu kỳ, trang Công
  nợ có NCC đó, trả một phần còn đúng.

## Giai đoạn 4: Câu chuyện 5 – công cụ `kvhoadon` (P2)

- [x] T013 [US5] `kiotviet.ReadInvoices`, `ReadClean` (contracts/file-lam-sach.md), `ConvertInvoices` ra mẫu nhập +
  báo cáo: đổi mã, gộp khách, đơn đặc biệt, `.NN` → Sửa từ, đã trả = Khách đã trả (chuyển khoản theo cột, còn lại
  tiền mặt), phiếu chi từ sổ quỹ, trả hàng; chỗ chưa xử → không ra mẫu (mã thoát 3). Không in tên, số. Test bằng
  file ẩn danh docs/du-lieu-mau/ và file nhỏ tự tạo.
- [x] T014 [US5] Lệnh `cmd/kvhoadon` (tham số, mã thoát như kvconvert) và mẫu nhập danh mục cho mã đã xóa. (Anh Dũng 31/12: không đưa file hóa đơn 30/12 lên repo công khai, kể cả bản ẩn danh.) Ẩn danh
  file hóa đơn 30/12 bằng tools/an_danh_hoa_don.py vào docs/du-lieu-mau/; README cập nhật.

## Giai đoạn 5: quyết định sau chạy thử (31/12/2026)

- [x] T017 [TDD] `kvhoadon`: cách xử `CÂN` ở trang "Don dac biet" (quyết định 10): đã trả = cần trả, ghi chú giữ
  số KiotViet gốc; còn nợ thì cộng vào tiền mặt, trả dư thì bớt tiền mặt trước. internal/kiotviet.
- [x] T018 [TDD] `kvhoadon -customers-out`: bỏ trống số sai dạng, giữ khách, báo mã khách đã bỏ số (quyết định 11).
- [x] T019 Chạy lại file 30/12 với `CÂN` cho 4 đơn; kiểm nợ vẫn khớp, file khách nhập được.
  Kết quả 31/12 (bản sao file làm sạch nháp, 4 đơn để `CÂN`): 2.143 hóa đơn ra mẫu nhập; 4 đơn khách lẻ còn nợ 0,
  ghi chú giữ số gốc; nợ khách không đổi (đơn khách lẻ không thuộc khách nào); file khách 553 khách, bỏ số của
  KH000130, KH000217, KH000252, KH000496, không còn số sai dạng hay trùng.

## Giai đoạn 6: làm sạch mã cũ, phiếu chi (quyết định 12, 13; không code hệ thống)

- [x] T020 Danh mục: bản sao file danh mục KiotViet bỏ mã ngừng kinh doanh, nhóm GẠCH ỐP LÁT; thêm `HANG-CU-KV`
  (ngừng bán, không giá vốn); đổi bằng công cụ danh mục như cũ.
- [x] T021 File làm sạch: trang "Doi ma hang" đổi mọi mã cũ trên hóa đơn (ngừng, đã xóa, gạch ốp lát) sang
  `HANG-CU-KV`; trang "Ma da xoa" để trống. Bản sao sổ quỹ bỏ phiếu chi trả NCC, trả khách.
- [x] T022 Chạy lại file 30/12: 0 chỗ cần xử; doanh thu theo ngày như KiotViet; nợ khách vẫn khớp.
  Kết quả 31/12 (file trong docs/du-lieu-nhay-cam/du-lieu-30-12/lam-sach-31-12/, script ở script/): danh mục bỏ
  313 mã (362 dòng) còn 2.325 hàng + HANG-CU-KV, 0 dòng lỗi; 71 mã cũ (gồm mã thùng, viên của gạch) đổi sang
  HANG-CU-KV (292 dòng đổi mã); 0 chỗ cần xử; 2.143 hóa đơn, 135 phiếu chi (bỏ trả NCC, trả khách), 1 trả hàng.
  Nhập thử CSDL test: 20 giây; nợ khớp 553/553; doanh thu 61 ngày khớp KiotViet từng ngày (tổng 5.720.463.759);
  HANG-CU-KV 204 dòng, doanh thu 371.392.860, không giá vốn, không tồn. Còn chờ: giá vốn đầu kỳ (file kg sắt),
  40 dòng gộp khách trống; file làm sạch thật của anh phải ghi CÂN cho 4 đơn.
  Xong 31/12: "40 dòng trống" là dòng thành viên của nhóm, quyết định ghi ở dòng đầu nhóm, không thiếu gì; file nháp
  của anh đã ghi CÂN cho 4 đơn (anh Dũng đồng ý em ghi). File hóa đơn ẩn danh 12/12 trong docs/du-lieu-mau/ giữ lại.
- [x] T023 Trang "Gia von dau ky" (anh Dũng trả lời 31/12): chỉ tôn, sắt; nhóm khác để trống (máy hiện "chưa có
  giá vốn", không ghi 0); 8 mã Đông Á không có barem, chưa bán, để trống tới khi nhập. Tôn 5 dem lấy giá đã cộng
  tiền chuyến (quy tắc giá nội bộ), mã lẻ theo tỷ lệ tấc. Hàng chế biến (tôn sóng) không ghi: máy từ chối, giá vốn
  theo nguyên liệu. Kết quả 31/12: 137 mã có giá vốn; nhập thử nợ khớp 553/553, doanh thu khớp 61 ngày; doanh thu
  có giá vốn 1.612.684.749, chưa có giá vốn 4.107.779.010; tôn sóng 5 dem bán từ 20/12 (182,5 m) lấy vốn của cuộn
  phẳng. Tồn tôn 5 dem: không còn cuộn cũ trước 20/12; ngày chốt kiểm kho mã phẳng (hàng chế biến trừ cuộn).

## Giai đoạn cuối

- [x] T015 Chạy thật trên máy (không lên repo): kvhoadon với file 30/12 + lam-sach.xlsx; nhập vào cơ sở dữ liệu
  thử; nợ 554 khách so KiotViet (SC-1101); đo thời gian nhập.
  Kết quả chạy thử 31/12 (file làm sạch NHÁP, schema thử đã xóa): 2.143 hóa đơn nhập không lỗi trong 6 giây; nhập
  lại 2.143 giống, 0 lệch; 137 phiếu chi, 1 phiếu trả; so nợ khớp 553/553 khách (554 trừ 1 khách gộp). Chỗ phải
  chờ anh: 4 khách số sai dạng; 4 đơn khách lẻ (T5, nháp để GIỮ); ĐVT và nhóm của 10 mã đã xóa (4 mã KiotViet để
  trống ĐVT); SP000188 thiếu đơn vị cơ bản trong danh mục KiotViet; 40 dòng gộp khách còn trống.
- [x] T016 Review toàn nhánh (subagent), sửa; cả bộ CI; CHANGELOG 0.12.0; docs/tai-lieu-chot/giao-dien.md mục ô
  Khách, trang Dữ liệu KiotViet. Chưa release khi anh chưa duyệt.
  Review 01/01/2027 (subagent, 5fd2b89..7e2b411): 0 nghiêm trọng; 1 quan trọng đã sửa (đơn cũ bán hàng chế biến
  không trừ nguyên liệu đã kiểm, test TestQT11_3_HangCheBienTruNguyenLieu). Để sau (nhỏ): nhập khách chưa khóa theo
  số trong giao dịch; chưa có chỉ mục duy nhất cho số; phiếu chi, trả hàng cũ chưa chặn theo ngày chốt; sửa khách số
  sai dạng buộc sửa số. CI cả bộ: qua lần chạy staging trước khi đưa lên. Anh Dũng nói "release" 01/01/2027.
