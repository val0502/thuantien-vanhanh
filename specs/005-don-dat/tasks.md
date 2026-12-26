# Việc: Đơn đặt, giao nhiều đợt, gom chuyến, trả trước

**Đầu vào**: spec.md, plan.md, research.md, data-model.md, contracts/man-hinh.md

**Trạng thái**: Đã duyệt (anh Dũng 25/12/2026, cùng plan.md)

Luật chung: mỗi việc test trước, chạy thấy đỏ, rồi code (constitution II). Test ghi mã tiêu chí trong tên
(`TestDD<câu chuyện>_<tiêu chí>_…`). Test phải bắt được cách làm sai hợp lý (biên ghi trong từng việc). Sau mọi
thao tác trong test gói `booking` gọi `checkBalance` (FR-305, SC-304). Mỗi việc xong: test xanh, commit, push.
Đổi test cũ theo đặc tả: liệt kê trong thân commit.

## Phase 1: Nền

- [x] T001 Migration `internal/db/migrations/00028_bookings.sql` theo data-model.md: `bookings` (data-model.md
  `bookings.code`, `.status`, `.method`, `.version`), `booking_lines` (`.qty`, `.reduced_qty` ≤ qty),
  `booking_charges`, `booking_reductions` (`.reason` bắt buộc, `.kind`), `booking_payments` (`.code` TN, `.kind`,
  `.method`, `.amount` > 0), `parts` (`.col`, các kiểm `road`/`done` có `sale_order_id`), `part_lines` (`.qty` > 0),
  `runs` (`.step`, `.color` 1..5, `.method`), `run_helpers`, `sale_orders.booking_id/part_no` (CHECK mã có đuôi
  `-n`, UNIQUE (booking_id, part_no)), `sale_drafts.booking_id`, audit entity mới. Test `internal/db`: từng kiểm bị
  chặn khi sai; mã `BH000012-1` được, `BH000012-` và `BH12-1` không; đơn cũ, nháp cũ vẫn hợp lệ; Down chạy được
  *Khi làm*: quy cách (line_pieces) nối thêm `booking_line_id`; hóa đơn phần chỉ chép quy cách khi phần mang cả
  số của dòng (tách lẻ thì dòng hóa đơn không có quy cách). Hóa đơn đã lưu không sửa được (trigger 002) nên giao
  thiếu vẫn theo R2.
- [x] T002 View `sale_order_balances` thêm `booking_applied` (research R3, data-model.md `sale_order_balances`).
  Test `internal/sales`: trả trước 2.000.000, hai hóa đơn phần 1.500.000 và 1.000.000 → đơn cũ nợ 0, đơn mới nợ
  500.000; hủy đơn cũ → đơn mới nợ 0, trả trước còn 1.000.000; phiếu thu khách 003 trên đơn mới trước → không
  âm; phiếu trả hàng trên đơn cũ trả tiền về đơn đặt; hóa đơn thường (không đơn đặt) không đổi số nợ
  *Khi làm*: view làm ở T001 nên bốn test view xanh ngay; test trả hàng đỏ trước (chi tiền mặt 500.000), sửa
  `CreateReturn` lấy nợ + `booking_applied` làm phần trả vào nợ.
- [x] T003 Gói `internal/booking`: kiểu, `Get`, khóa + `version`, `checkBalance` (test helper), nhật ký; mã từ bộ
  đếm BH/TN chung (`sales.nextCode` đưa ra dùng chung). Test: hai đơn đặt và một hóa đơn lấy số liền nhau
  *Khi làm*: `sales.Book` không làm được ở sales (booking gọi sales.CreatePart, sales gọi booking.Create thành
  vòng import) → T005 làm `booking.Book`, gọi các hàm dựng dòng của sales. `booking_lines` đổi theo cột quy đổi
  hiện hành của `sale_lines` (`unit_big_side`, `unit_factor`, đơn vị không khóa ngoại); migration chưa phát hành.

## Phase 2: Câu chuyện 1 - Lưu đơn đặt (P1)

**Kiểm độc lập**: spec câu chuyện 1.

- [x] T004 [US1] Test `TestDD1_*` (`internal/sales/book_test.go`): 1.1 (nháp Xe nhà/Xe ngoài/Hẹn lấy → Book được,
  Pay bị chặn "Đơn có giao: Lưu đơn đặt"; Lấy ngay → Book bị chặn), 1.2 (dòng, giá lúc đặt, giảm giá, phụ thu,
  thông tin giao chép đủ; nháp `paid`), 1.3 (trả trước tiền mặt + chuyển khoản → hai `booking_payments`), 1.4
  (khách lẻ trả 900.000/920.000 bị chặn, trả đủ được), 1.5 (nháp có xe+tài xế → một `runs` prep chứa phần giao;
  nháp không người → phần ở cột `order`), 1.7 (nợ khách không đổi). Biên: đổi bảng giá sau khi lưu không đổi
  `booking_lines.unit_price`; lưu hai lần cùng nháp chỉ một đơn đặt
  *Khi làm*: test ở `internal/booking/book_test.go` (Book ở gói booking). Thêm: xem trước nháp có giao (khối giao,
  cờ `Book`, khách lẻ trả thiếu báo ngay), bấm lại sau khi lưu (xem trước trả đơn đặt, Thanh toán `ErrDraftBooked`),
  khung xem trước cũ (ngày, số cần trả) như Hoàn thành. Ràng buộc nháp đã thanh toán sửa trong 00028 (chưa phát
  hành): `paid` nối hóa đơn hoặc đơn đặt, không cả hai
- [x] T005 [US1] `booking.Book` (`internal/booking/book.go`; xem *Khi làm* T003) dùng lại cách dựng dòng của hóa đơn
  *Khi làm*: dựng bằng `sales.BuildBooking` (Create trong savepoint rồi quay lui). Kiểm xe, người qua
  `delivery.CheckCrew` (như Gán người); nhật ký chuyến ghi người gán lúc lập. Địa chỉ giao cũ (FR-204) lấy cả đơn
  đặt. Test cũ của 004 về bảng, Khách không lấy, hẹn lấy dựng đơn giao kiểu 0.5.0 (`legacyPay`, FR-317); test 004
  lưu đơn có giao bằng Hoàn thành đổi sang Lưu đơn đặt (liệt kê trong commit)
- [x] T006 [US1] Web: `POST /sell/{draft}/book`; nút Lưu đơn đặt bấm được, Hoàn thành ẩn khi có giao
  (`internal/web/sell.go`, `templates/sell.html`, `static/sell.js`); in phiếu đơn đặt `/print/booking/{id}`.
  Test web + trình duyệt `TestTrinhDuyet_DonDat_Luu` (F-phím cũ vẫn chạy, FR-320). Đổi test cũ của 004 mong
  "Lưu đơn đặt mờ" (đề xuất 32 của 004 hết hiệu lực) — liệt kê trong commit
  *Khi làm*: đường dẫn `POST /drafts/{id}/book` (cùng chỗ `/pay`). Nút lớn cuối cột đổi chữ: "Lưu đơn đặt …
  F9" khi có giao, "Thanh toán … F9" khi Lấy ngay; F9 mở khung xem trước như cũ, nút trong khung "Lưu đơn đặt
  (Enter)". Sau khi lưu, tab thành tab "Đơn đặt" (`GET /sell/booking/{id}`, chỉ xem, in phiếu, link Chờ giao)
- [x] T007 [US1] Trang khách, trang Đơn hàng: đơn đặt đang mở, trả trước (`internal/web/customers*.go`,
  `sale_orders.html`). Test web
  *Khi làm*: `booking.OpenFor`, `booking.OpenList`; trang Đơn hàng có khối gập "Đơn đặt đang mở" trên bảng (trang 1,
  theo ô Khách), vì đơn đặt chưa có hóa đơn. Khách, thầu có đơn đặt không xóa được (`customers.InUse`). Theo review
  T006: số chuyến tăng theo ngày lập giờ Việt Nam (không theo ngày giao: một chuyến chở nhiều phần), khóa theo ngày
  và chỉ mục duy nhất (ngày, số) trong 00028

## Phase 3: Câu chuyện 2 - Tách, gom, soạn hàng (P1)

- [x] T008 [US2] Test `TestDD2_*` (`internal/booking/parts_test.go`): 2.1–2.2 (tách 40/60 m tôn: hai phần, tổng
  giữ), 2.3 (gom khi tới cột có phần cùng đơn chưa lên xe; không gom với phần đã lên xe; soạn xong chỉ giữ khi cả
  hai đã soạn — research R6), 2.4 (ready, back gom về order), 2.5 (bỏ chọn về Đơn đặt), 2.6 (số 0, số âm, quá số
  ở thẻ, chọn hết = chuyển cả thẻ, không thẻ rỗng), 2.7 (version cũ → `ErrStale`). Biên: số lẻ 0,5 m giữ đúng
  NUMERIC; đơn `no_take` không thao tác được
- [x] T009 [US2] `booking.Move`, `Ready`, `Back` (`internal/booking/parts.go`)
  *Khi làm*: phần bị gom thành `gone` (giữ dấu vết), số chuyển sang phần còn lại; về Đơn đặt thì rời chuyến
  (chuyến rỗng xử lý ở T010–T011). Test viết trước nhưng chạy lần đầu cùng code: đã thử làm hỏng gom và luật
  soạn xong, test bắt cả hai

## Phase 4: Câu chuyện 3 - Chuyến, lên xe một phần, Xe đi (P1)

- [x] T010 [US3] Test `TestDD3_*` (`internal/booking/runs_test.go`): 3.1 (xếp hai thẻ hai đơn lên chuyến mới,
  thêm vào chuyến có sẵn), 3.3 (màu chuyến kế: 1,2,…,5,1 theo `runs.color`), 3.5 (lên xe một phần: phần chọn lên
  chuyến, phần còn lại ở prep giữ ready), 3.6 (rút khỏi xe gom lại), 3.7 (người đi giao như 004 FR-206: phụ trùng
  tài xế bị chặn), 3.8 (Xe đi thiếu người → lỗi, không đổi gì), 3.4/3.9 (Xe đi khi còn thẻ chưa ready bị chặn; đủ
  → mọi phần `road`, mỗi phần một hóa đơn `BH……-n` đúng dòng, giá lúc đặt; một phần lỗi thì không phần nào đi),
  3.10 (bỏ xếp), 3.12 (thẻ hẹn lấy không lên xe). Biên: chuyến rỗng sau rút cuối bị xóa; hai máy xếp một thẻ vào
  hai chuyến → máy sau `ErrStale`
- [x] T011 [US3] `sales.CreatePart` (`internal/sales/part.go`, research R4). Test riêng: phụ thu ở phần đầu; giảm
  giá cả đơn chia theo dòng; ba phần cộng lại đúng bằng `bookings.amount_due` (phần cuối nhận chênh làm tròn)
  *Khi làm*: thêm `sale_lines.booking_line_id` vào 00028 (chưa phát hành) để biết số đã lập hóa đơn mỗi dòng.
  Tiền mỗi dòng chia theo số lũy kế nên các phần cộng đúng bằng dòng đơn đặt. Người bán của hóa đơn phần là người
  lập đơn đặt. Mã, số phần ghi ngay lúc lập (hóa đơn đã lưu không sửa được). Test ở
  `internal/booking/part_invoice_test.go`; đã thử làm hỏng ba chỗ (chênh phần cuối, phụ thu, giá lúc đặt): test bắt cả ba
- [x] T012 [US3] `booking.NewRun`, `AddToRun`, `SplitToRun`, `Unrun`, `BreakRun`, `SetCrew`, `Go`
  (`internal/booking/runs.go`, `deliver.go`)
  *Khi làm*: `Go` để chung `runs.go` (không tách `deliver.go`; giao xong ở T014). Khóa: chuyến trước, rồi các đơn
  đặt theo id tăng dần (cả `withPart` khi thẻ đang trên chuyến). Gom (R6) mở rộng: phần cùng đơn cùng chuyến cũng
  gom. Cách giao của chuyến mới lấy theo đơn của thẻ đầu, đổi được ở khung người đi giao. Chuyến rỗng (rút cuối,
  bỏ xếp, thẻ về Đơn đặt) bị xóa. Thử làm hỏng bốn chỗ (soạn xong, chuyến rỗng, version, gom trên chuyến): test
  bắt cả bốn

## Phase 5: Câu chuyện 4 - Giao xong, giao thiếu, liên ký, hẹn lấy (P1)

- [x] T013 [US4] Test `TestDD4_*` (`internal/booking/deliver_test.go`): 4.1–4.2 (giao thiếu 30/40: hóa đơn -1 hủy
  lý do "Giao thiếu", -2 có 30 m; 10 m về order gom; trả trước chuyển đúng — research R2), 4.3 (chuyến `done` khi
  mọi thẻ xong), 4.4 (liên ký từng thẻ; hẹn lấy bị chặn), 4.5 (lùi chuyến: hóa đơn phần hủy, phần về prep; có thẻ
  đã giao → chặn), 4.6 (khách đã lấy ra hóa đơn, tách được). Biên: giao thiếu 0 hết → như không giao (hủy hóa đơn,
  cả phần về order); Lùi Đã giao quá ngày chỉ chủ (FR-321)
- [x] T014 [US4] `booking.Deliver`, `Short`, `BackRun`, `BackDone`, `Sign`, `Pickup`
  *Khi làm*: thêm `sales.CancelPart` (tài khoản bán hàng hủy được hóa đơn phần chưa có phiếu thu, đổi trả; FR-321).
  Theo R2, giao thiếu hủy hóa đơn -1 và lập -2, không sửa -1 như câu "hóa đơn BH000012-1 còn 30 mét tôn" ở kiểm độc
  lập (hóa đơn đã lưu không sửa được). Chuyến xong khi không còn thẻ Đang giao. Lùi thẻ khách đã lấy: hủy hóa đơn,
  về Soạn hàng. Chưa làm: đóng đơn đặt (status done) khi giao hết; báo anh Dũng. Thử làm hỏng bốn chỗ: test bắt cả
  bốn

## Phase 6: Câu chuyện 5 - Tiền, đổi trả trong khung thẻ (P1)

- [x] T015 [US5] Test `TestDD5_*` (`internal/booking/money_test.go`): 5.2 (phiếu thu 500.000 → `booking_payments`,
  nợ các hóa đơn phần giảm cũ trước), 5.4–5.5 (bớt 5 bao xi măng: `reduced_qty`, tổng đơn giảm, lý do bắt buộc; dư
  tiền → hoàn bằng `refund` hoặc giữ), 5.6 (bớt hết + không phần đã giao → đơn `no_take`, rời bảng), 5.8 (Khách
  không lấy: hủy mọi phần chưa giao, phần đã giao giữ). Biên: bớt nhiều hơn số chưa giao bị chặn; hoàn nhiều hơn
  trả trước còn bị chặn; trả hàng đã giao dùng phiếu 002 (đề xuất 22) và tiền về đơn đặt (T002)
- [x] T016 [US5] `booking.Pay`, `Reduce`, `NoTake`; nối trả hàng 002 trên hóa đơn phần
  *Khi làm*: thêm `GetMoney` (khối Tiền 5.1, 5.3). Bớt theo thẻ (hộp mở từ thẻ). Tiền bớt chia lũy kế như hóa
  đơn phần (hóa đơn từ đầu số đặt, bớt từ cuối), tổng đơn đặt giảm; hóa đơn làm hết số đặt trừ đã bớt nhận chênh.
  Bớt hết mà chưa có hóa đơn: tổng về 0 (bỏ phụ thu). Hoàn tối đa phần trả trước dư. Đơn không còn thẻ chưa giao
  thì đóng: chưa giao gì là `no_take`, có phần đã giao là `done`. Pay kiểm version đơn đặt (bấm hai lần). Trả hàng
  đã giao: phiếu 002 chạy sẵn trên hóa đơn phần, test chỉ kiểm nối (xanh ngay). Thử làm hỏng năm chỗ: test đầu
  không bắt tiền bớt lũy kế và hóa đơn cuối khi có bớt, thêm `TestDD5_BotHang_TienKhop` (giảm 7%, phụ thu, làm
  tròn, bớt nhiều lần) thì bắt cả năm

## Phase 7: Câu chuyện 6 - Trang Chờ giao làm lại (P2)

- [x] T017 [US6] `booking.Board` (`internal/booking/board.go`): đọc phần, chuyến mới, chuyến cũ 004 vào bốn cột.
  Test: đơn cũ đúng cột (Chờ soạn/Đã soạn → Soạn hàng), không ở Đơn đặt; phần `gone` không hiện; 60 thẻ dưới
  300 ms
  *Khi làm*: hàm là `booking.GetBoard`; đơn cũ đọc qua `delivery.GetBoard` (Card.Legacy). Khung chuyến chưa đi ở
  Soạn hàng, đang giao ở Đang giao; thẻ xong hôm nay ở Xong hôm nay ngoài khung, giữ màu chuyến. Thử làm hỏng ba
  chỗ: test bắt cả ba
- [x] T018 [US6] Web route theo contracts/man-hinh.md (`internal/web/deliveries.go`, `booking_*.go`), mẫu
  `templates/deliveries.html` (thẻ, khung chuyến màu, khung thẻ, khung chuyến, khối Tiền, Đổi trả, nút ⋯, Xong),
  `static/deliveries.js` (chọn thẻ, thanh xếp xe, kéo vào/ra chuyến, cuộn từng cột), biến `--trip-1..5` ở
  `style.css`. Test web từng route (409 khi version cũ, 422 trả khung có lỗi); `TestStyle_ChiDungBien` xanh
- [x] T019 [US6] Trình duyệt: `TestTrinhDuyet_DonDat_TachXepXeDi` (câu chuyện 2–3 trọn vẹn), `_GiaoThieu`,
  `_TienDoiTra`, `_KeoThaChuyen`, `_CotCuonRieng`, `_BanPhim` (Enter, Esc, nút Xong). Đổi test cũ 004 về bảng (tên
  cột, nút trên thẻ) — liệt kê trong commit
  *Khi làm* (T018–T019): route ở `internal/web/booking_board.go`; thành công trả bảng kèm `X-Part`, `X-Run`. Bớt hàng
  theo thẻ (`/deliveries/part/{id}/reduce`, lõi `booking.Reduce` theo phần); trả hàng đã giao mở `/sales/{id}/return`
  của hóa đơn phần; khung Sửa, Khách không lấy của chuyến cũ dời sang `/deliveries/trip/{trip}/…` (trùng mẫu đường
  dẫn). Thẻ chuyến cũ không kéo thả nữa (cột cũ gộp), nút cũ giữ nguyên. Khung thẻ chưa có Sửa thông tin giao (lõi
  chưa có), In bảng kê chuyến chờ T021

## Phase 8: Câu chuyện 7 và in (P3)

- [x] T020 [P] [US7] Cột Đang đặt (`internal/catalog`, trang hàng hóa), danh sách đơn đặt theo món. Test: số đúng
  sau tách, giao, bớt; 0 thì trống
  *Khi làm*: `catalog.Booked`, `catalog.BookedList` (đơn vị cơ bản theo quy đổi chép trên dòng đơn đặt); cột
  `booked` chọn ở "Cột ▾" (nhóm Bán hàng), chưa bật mặc định (cách bày mặc định của 001 giữ nguyên); bấm số mở
  GET /products/{id}/booked. `TestBangDanhSach_MenuCot`: đuôi thứ tự menu thêm `booked`
- [x] T021 [P] In hóa đơn phần (dòng đơn đặt, phần n, đã giao tới nay / còn lại, trả trước đã trừ), bảng kê chuyến
  (research R8). Test: không chữ "phí giao", "phí vận chuyển", "cước" (FR-316)
  *Khi làm*: `booking.InvoiceOf` (đã giao tới nay = các hóa đơn phần chưa hủy tới số phần này, nên in lại phần cũ
  không đổi; đặt = số đặt trừ đã bớt); trang /sales/{id}/print thêm dòng đơn đặt · phần n, bảng Đặt / Đã giao tới
  nay / Còn lại, dòng "Trả trước đã trừ"; GET /print/run/{id} bảng kê (không in phí thuê ngoài), nút ở ⋯ khung
  chuyến (mọi bước)

## Phase 9: Xong

- [x] T022 Cả bộ trên GitHub xanh; review theo superpowers:requesting-code-review, sửa theo review; ảnh so bản vẽ
  12; cập nhật docs/tai-lieu-chot/giao-dien/giao-dien.md (luật bảng Chờ giao mới); anh Dũng thử trên staging
  *Khi làm* (review 26/12/2026): đơn đặt giao hết tự đóng (done, "Giao hết"), lùi thẻ đã giao thì mở lại; thẻ
  đã giao của đơn đã đóng vẫn liên ký, lùi được; `sales.Cancel` chặn hóa đơn phần (hủy qua Lùi chuyến, Lùi, Giao
  thiếu); phiếu thu đơn đặt trừ cả tiền khách đã trả hóa đơn phần cách khác; view sale_order_balances viết lại
  (không CTE dùng hai lần, thêm sale_order_residuals); bảng chỉ đọc thẻ đang hiện (chỉ mục parts_done_idx)
  *Khi làm* (ảnh so bản vẽ 12, 26/12/2026): `TestTrinhDuyet_DonDat_AnhChup` chụp bảng, khung thẻ, khung chuyến
  khi đặt SHOT_DIR. Sửa: bảng hàng khung thẻ ăn nhầm lưới `.ln` của màn bán hàng; nhãn, tên chuyến xuống dòng;
  `.grow` chung (min-width 220px) đẩy ⋯ Xong xuống dòng; nút tắt chưa mờ; thẻ chưa có hóa đơn thiếu "Còn nợ"
  (tiêu chí 6.2; cùng số với khung thẻ, trừ cả tiền khách trả hóa đơn phần cách khác)

  - Release 0.6.0 ngày 27/12/2026 theo lời anh Dũng ("release đi"); phần anh thử trên staging còn nhớ làm sau.
## Thứ tự

Phase 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9. Lõi (T008–T016) không cần giao diện; T020, T021 làm song song sau T011.
Bản có thể dùng sớm nhất: hết Phase 7 (đơn đặt + bảng mới); Phase 8 bổ sung.
