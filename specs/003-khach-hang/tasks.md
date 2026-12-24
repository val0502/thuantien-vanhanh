# Việc: Khách hàng, thầu, thanh toán có bước xem trước

**Đầu vào**: spec.md, plan.md, research.md, data-model.md, contracts/man-hinh.md

**Trạng thái**: Đã duyệt (anh Dũng, 24/12/2026, cùng plan.md)

Luật chung: mỗi việc test trước, chạy thấy đỏ, rồi code (constitution II). Mỗi việc xong: test liên quan
xanh, commit, push. Test ghi mã tiêu chí trong tên. Test phải bắt được cách làm sai hợp lý (bộ nhớ dự án):
mỗi việc có phần trường hợp biên.

## Phase 1: Nền

- [x] T001 Migration `00024_customers.sql` theo data-model.md. Test (`internal/db`): mã trùng bị chặn; mã có
  khoảng trắng bị chặn; tên trống bị chặn; thầu trùng khách trên đơn, trên nháp bị chặn; đơn có khách mà
  thiếu bản chép bị chặn; xóa khách đã có đơn hoặc nháp bị khóa ngoại chặn; dòng đếm `KH` có sẵn; đơn cũ
  (khách lẻ) vẫn hợp lệ sau migration
  - Quyết khi làm (24/12/2026): nháp đã xóa không tính là "có nháp" (nháp đã xóa giữ mãi trong bảng; khách
    tạo nhầm trên một nháp rồi bỏ nháp thì chủ vẫn xóa được khách, nháp đã xóa mất khách). Nháp đang mở
    chặn xóa bằng trigger
- [x] T002 `auth.PermManageCustomers` (chủ có, nhân viên không), `audit.Customer`. Test quyền theo vai trò

## Phase 2: Câu chuyện 1, danh bạ (gói `customers`)

- [x] T003 Test `TestKH1_*`: 1.1 (mã tiếp theo sau bộ đếm, có sẵn `KH000512` thì `KH000513`), 1.2 (tên trống:
  "Nhập tên khách"; tên toàn khoảng trắng; tên 121 ký tự), 1.3 (trùng số: lỗi `*DuplicatePhone` nêu mã khách
  đã có, gồm cả số gõ khác khoảng trắng; có xác nhận thì lưu), 1.4 (tìm `19`, `chu nha a`, `0900 000 019`,
  `0900000019`; chữ có dấu, hoa thường; không ra khách khác), 1.5 (`thau=1` chỉ ra thầu), 1.6 (nhân viên
  tạo được). Biên: hai giao dịch tạo cùng lúc ra hai mã khác nhau; tạo hỏng thì số đếm quay lại; nhật ký
  tạo có bản chép
- [x] T004 `customers.Create`, `Search`, `Get` (kèm nợ: tổng còn nợ, số đơn nợ, số đơn, mua gần nhất)
- [x] T005 Test tốc độ: 5.000 khách sinh ra, `Search` dưới 300 ms (trường hợp biên). Chậm thì thêm chỉ mục
  trigram ở migration mới, ghi vào research R3

## Phase 3: Câu chuyện 8, sửa, xóa

- [x] T006 Test `TestKH8_*`: 8.1 (nhân viên sửa tên, số, địa chỉ, dấu thầu; nhật ký từng trường cũ → mới;
  sửa mà không đổi gì thì không ghi nhật ký), 8.2 (xóa khách chưa có đơn; khách có nháp, có hóa đơn, là thầu
  trên đơn người khác: không xóa được, lời báo), 8.3 (nhân viên xóa: lỗi quyền). Biên: đánh dấu thầu sau khi
  đã có đơn làm khách, các đơn vẫn của khách đó
- [x] T007 `customers.Update`, `Delete`, `History`

## Phase 4: Câu chuyện 2, khách và thầu trên nháp (gói `sales`)

- [x] T008 Test `TestKH2_*` phía máy chủ: 2.5 (chọn khách → thầu theo hóa đơn gần nhất kèm mã đơn; đơn gần
  nhất bị hủy thì lấy đơn trước đó; đơn gần nhất không có thầu thì trống dù đơn cũ hơn có; đổi khách thì
  điền lại), 2.6 (đặt thầu không phải "là thầu": từ chối), 2.7 (bỏ chọn), 2.8 (mở lại nháp vẫn giữ), 2.9
  (thanh toán chép tên, số, địa chỉ lúc bán; sửa khách sau đó không đổi hóa đơn). Biên: thầu trùng khách
  "Thầu trùng khách của đơn"; chọn khách là chính thầu đang ghi thì thầu điền lại, không lỗi; sửa ô Thầu
  tay rồi sửa dòng hàng: thầu không bị điền đè; mọi lần đổi tăng `revision`
- [x] T009 `sales.SetDraftCustomer`, `SetDraftContractor`; `Draft` đọc khách, thầu; `Pay` chép khách vào đơn

## Phase 5: Câu chuyện 3, xem trước (gói `sales`)

- [x] T010 Test `TestKH3_*` phía máy chủ: 3.1 (xem trước ra đúng số `Pay` sẽ lưu: tổng, tiền thối, còn nợ;
  không ghi hóa đơn, phiếu nào), 3.2 (số tiền QR: chuyển khoản; không chuyển khoản mà còn nợ: số còn nợ; trả
  đủ tiền mặt: không có; chưa có số tài khoản: không có, có lời nhắc), 3.3 (lần đầu giữ mã; xem lại cùng
  mã; hóa đơn mang mã đó; nháp khác xem trước sau thì mã kế tiếp), 3.6 (khách lẻ trả thiếu, trả 0: xem trước
  báo, `Pay` từ chối; có khách thì bán nợ được), 3.7 (nháp giữ mã bị xóa: mã không dùng lại), 3.8 (`Pay` với
  revision cũ: `ErrDraftChanged`, không lưu; không gửi revision: như 002). Biên: hai máy xem trước cùng nháp
  cùng lúc chỉ giữ một mã; xem trước lỗi giá sàn thì báo như `Pay`, mã vẫn giữ; xem trước nháp đã thanh
  toán: trả hóa đơn đã có
- [x] T011 `sales.PreviewPay`, `Payment.Revision`, `reserved_code` trong `Pay`, luật khách lẻ không nợ
- [x] T012 Đổi test cũ thanh toán nháp còn nợ không có khách (plan, "Điểm cần anh Dũng biết" mục 2): thêm
  khách vào nháp. Commit riêng, trước T011 nếu T011 làm chúng đỏ
  - 24/12/2026: chỉ 2 test đỏ (TestUS10_AC6_ThanhToan, TestUS10_AC10_NhapHetHan); test web không thử
    trình duyệt không test nào đỏ vì luật này

## Phase 6: Màn hình bán hàng

- [x] T013 Test route (contracts/man-hinh.md): `/customers/search`, `/customers/new`, `POST /customers`
  (422 trùng số, nút Vẫn lưu), `/drafts/{id}/customer`, `/drafts/{id}/contractor`, `/drafts/{id}/preview`,
  `/drafts/{id}/pay` có revision (409 kèm khung vẽ lại; 422 khách lẻ), quyền người lập/chủ như 002
- [x] T014 Handler, mảnh mẫu: ô Khách, ô Thầu ở cột phải (bản vẽ 8 tab A), dòng "Còn nợ X (n đơn)", dòng tự
  điền thầu, khung Khách mới, khung xem trước (QR từ `vietqr` như trang in); tên tab theo khách
  (máy chủ đưa `data-name` ở thẻ khách; sell.js đặt tên tab ở T018)
- [x] T015 Đổi test trình duyệt cũ dùng F9 hai lần (11.32) sang khung xem trước (plan mục 2). Commit riêng
- [x] T016 Test trình duyệt `TestTrinhDuyet_Khach*`: F4 tới ô Khách; gõ → danh sách, ↑↓ Enter, Esc; "+ Khách
  mới" điền tên hoặc số (từ 6 chữ số); thầu tự điền và đổi khi đổi khách; ✕; giữ khi đổi tab, mở lại nháp;
  tên tab đổi theo khách. Biên: chọn khách khi mất mạng thì lưu khi có mạng lại (hàng đợi lưu); gõ nhanh
  rồi Enter trước khi danh sách về thì lấy đúng kết quả của chữ đã gõ
- [x] T017 Test trình duyệt `TestTrinhDuyet_BanHang_XemTruoc*`: F9 mở khung (mã, số tiền, QR); Esc, bấm ra
  ngoài: đóng, ô giữ nguyên, con trỏ về ô tiền; Enter, F9: Hoàn thành; khách lẻ trả thiếu không có Hoàn
  thành; nháp đổi ở máy khác: báo, vẽ lại; F9 khi nháp đang lưu dở: chờ lưu xong mới mở; SC-102 (bán tiền
  mặt bằng F9, Enter không chậm hơn 0.2.0 quá 1 giây)
- [x] T018 sell.js: ô Khách, ô Thầu, khung xem trước; bỏ luật 11.32

## Phase 7: Câu chuyện 4, 5, trang Khách hàng, Thầu, thu nợ theo khách

- [x] T019 Test `TestKH4_*` (gói `sales`): 4.3 (không tick: cũ trước; tick: chỉ đơn đã tick, cũ trước; dòng
  "Sẽ trừ" khớp phiếu lưu ra), 4.4 (thu quá nợ: từ chối, không phiếu nào), 4.5 (2 đơn → 2 phiếu TN cùng lúc,
  cùng hình thức). Biên: đơn hủy, đơn đã trả hàng giảm nợ tính đúng; hai người thu cùng lúc không trừ quá
  nợ; tick đơn của khách khác bị từ chối; số tiền 0, âm bị từ chối
- [x] T020 `sales.PlanCustomerReceipt`, `AddCustomerReceipt`
- [x] T021 giao-dien.md: thêm "Khách hàng", "Thầu" vào thứ tự menu (trước code; test menu đổi theo)
- [x] T022 Test, code trang `/customers`, `/contractors`, khung chi tiết (4.1, 4.2, 5.1, 5.2, nhật ký 8.1,
  nút Xóa mờ cho khách có đơn), thu nợ theo khách trong khung; bộ lọc Còn nợ; nợ của khách đã dẫn không tính
  đơn hủy
- [x] T023 Trang Đơn hàng: ô Khách, cột Khách hiện (đổi test 9.12, commit riêng); khung chi tiết đơn ghi
  khách, thầu; `cust=` tìm theo bản chép trên đơn

## Phase 8: Câu chuyện 7, in

- [x] T024 Test, code: hóa đơn, phiếu đổi trả có dòng khách (mã, tên, số, địa chỉ lúc bán), khách lẻ "Khách
  lẻ", không in thầu; sửa khách rồi in lại vẫn thông tin cũ

## Phase 9: Câu chuyện 6, nhập file KiotViet

- [x] T025 Test `kiotviet.ReadCustomers` với bản ẩn danh: 542 dòng, mã `KH000001`…`KH000540` và 2 mã `KHX…`,
  cột thiếu thì báo tên cột; file danh mục hàng đưa nhầm vào thì báo sai mẫu
- [x] T026 Test `TestKH6_*`: 6.1 (cả file vào; ngày tạo theo file; người tạo là người nhập; các cột khác
  không nhập), 6.2 (thiếu mã, thiếu tên, mã trùng trong file, tên 121 ký tự: không ghi gì, báo từng dòng kèm
  số dòng Excel), 6.3 (mã đã có: không ghi gì, báo mã trùng), 6.4 (mã khác dạng giữ nguyên), 6.5 (sau nhập
  tạo khách ra `KH000541`; mã khác dạng không tính), 6.6 (nhân viên: 403 ở route). Biên: nhập hỏng giữa
  chừng không để lại khách nào, bộ đếm không đổi
- [x] T027 `kiotviet.ReadCustomers`, `customers.Import`, trang `/customers/import`

## Phase 9b: Câu chuyện 9, chọn ngày bán (thêm 24/12/2026)

- [x] T030 Migration `00025_sale_date.sql`: `sale_drafts.sale_date DATE` (trống = hôm nay), `sale_orders.entered_at
  TIMESTAMPTZ NOT NULL` (đơn cũ = `created_at`); thiết lập `sales.backdate_days` mặc định 30. `created_at` của
  đơn vẫn là lúc bán (mọi chỗ lọc, nợ, hạn trả dùng sẵn), đơn lùi ngày thì là 23:59 ngày đã chọn
- [x] T031 Test `TestKH9_*` (gói `sales`): 9.2 (lùi 20/12: `created_at` 20/12 23:59, `entered_at` giờ thật, phiếu
  thu lúc bán cũng 20/12 23:59; lọc ngày 20/12 ra đơn, lọc 24/12 không ra), 9.4 (ngày mai, quá 30 ngày, đúng
  biên 30 ngày, 0 = không cho lùi), 9.5 (hạn trả tính từ ngày bán), 9.6 (lọc lùi ngày). Biên: nháp chọn ngày
  hôm qua để qua đêm vẫn giữ ngày đã chọn và kiểm lại giới hạn lúc hoàn thành; chọn đúng hôm nay thì như đơn
  thường (giờ thật, không tính lùi ngày); mã BH theo thứ tự nhập. Rồi code: `SetDraftSaleDate`, `Pay` dùng
  ngày bán
- [x] T032 Test route + trình duyệt, rồi code: ô Ngày bán ở cột phải màn bán hàng (`POST /drafts/{id}/sale-date`),
  màu cam khi khác hôm nay, khung xem trước ghi "Đơn ngày 20/12", lỗi ngoài giới hạn; trang Đơn hàng: ô lọc
  "Đơn lùi ngày", xem đơn ghi "Bán …, nhập … bởi …"; Thiết lập bán hàng có số ngày được lùi; giao-dien.md
  ghi ô Ngày bán trước code

## Phase 9c: Câu chuyện 10 và sửa theo review (thêm 24/12/2026, quyết định 19–21)

- [x] T033 Test rồi code (gói `sales`, web, trình duyệt): đổi trả đơn khách lẻ trả thiếu bị chặn ở máy chủ
  (`MsgRetailExchange`), khung tiền có "Khách còn thiếu cửa hàng", "Cửa hàng còn thiếu khách", nút Lưu mờ
  khi khách lẻ trả thiếu. 7 test cũ để nợ phần trả thêm trên đơn khách lẻ: đơn gắn khách hoặc trả đủ
  (anh Dũng đồng ý 24/12/2026).
- [ ] T034 Test rồi code: nhập khách so mã không phân biệt hoa thường (6.8); khoảng trắng mọi loại báo
  theo dòng, không lỗi 500.
- [ ] T035 Test rồi code: thu nợ theo khách gửi kèm cách chia đã hiện; khác thì 409, hiện lại (4.7).
- [ ] T036 Test rồi code: Hoàn thành gửi kèm ngày bán, số khách cần trả đã hiện; khác thì báo nháp vừa đổi (3.10).

## Phase 10: Kết thúc

- [ ] T028 Cả bộ test trên GitHub (nhánh thử); review theo superpowers:requesting-code-review; sửa theo
  review; đưa lên staging (chưa nạp khách thật: anh Dũng làm sạch danh sách trước)
- [ ] T029 Anh Dũng thử trên staging; release 0.3.0 khi anh nói "release" (sau 0.2.0)
