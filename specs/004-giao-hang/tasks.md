# Việc: Giao hàng một chuyến, trang Chờ giao

**Đầu vào**: spec.md, plan.md, research.md, data-model.md, contracts/man-hinh.md

**Trạng thái**: Đã duyệt (anh Dũng, 25/12/2026, cùng plan.md; đồng ý đổi test cũ theo plan "Điểm cần anh Dũng biết" 2)

Luật chung: mỗi việc test trước, chạy thấy đỏ, rồi code (constitution II). Mỗi việc xong: test liên quan
xanh, commit, push. Test ghi mã tiêu chí trong tên. Test phải bắt được cách làm sai hợp lý: mỗi việc có phần
trường hợp biên. Đổi test cũ theo đặc tả: commit riêng, trước code, ghi lý do (plan "Điểm cần anh Dũng biết" 2).

## Phase 1: Nền

- [x] T001 Migration `00026_delivery.sql` theo data-model.md. Test (`internal/db`): biển số trùng (khác hoa
  thường, khoảng trắng) bị chặn; xóa xe, người đã có chuyến bị khóa ngoại chặn; chuyến `on_road` thiếu
  `departed_at/by` bị chặn; chuyến `waiting` có `delivered_at` bị chặn; hai chuyến cùng đơn bị chặn (GĐ1);
  `deliveries` thiếu địa chỉ hoặc SĐT bị chặn; Xe thu âm bị chặn; nháp cũ, đơn cũ vẫn hợp lệ (`pickup`)
- [x] T002 `auth.PermManageDeliverySetup` (chủ có, nhân viên không); `audit` thêm Delivery, Trip, Vehicle,
  Courier. Test quyền theo vai trò

## Phase 2: Câu chuyện 4, bảng xe, người đi giao (gói `delivery`)

- [x] T003 Test `TestGH4_*`: 4.1 (thêm xe; biển số trống; ` 67c-123.45` trùng `67C-123.45` (bỏ khoảng trắng,
  không phân biệt hoa thường), `67C-12345` thì khác), 4.2 (thêm người, tên trống), 4.3 (ngưng dùng: không còn trong `ListActive`, chuyến
  cũ vẫn đọc đúng tên), 4.4 (xóa khi chưa đi chuyến; đã đi chuyến: lỗi "Đã đi chuyến, chỉ ngưng dùng được"),
  4.5 (nhân viên thêm, sửa: lỗi quyền). Biên: sửa không đổi gì không ghi nhật ký
- [x] T004 `delivery.Vehicles`/`Couriers`: Create, Update, SetActive, Delete, List, ListActive
- [x] T005 Web `/settings/vehicles`, `/settings/couriers` (bản vẽ 9 tab C), menu Thiết lập. Test web: nhân
  viên GET, POST thẳng route nhận 403; chủ thêm, sửa, ngưng được

## Phase 3: Câu chuyện 1, ghi giao lúc bán

- [x] T006 Test `TestGH1_*` (gói `sales`): 1.1 (nháp mới `pickup`), 1.2 (chọn khách: điền sẵn theo lần giao gần
  nhất, chưa có thì theo danh bạ; ngày giao mặc định là ngày bán của nháp, kể cả nháp lùi ngày), 1.4 (Hoàn
  thành thiếu địa chỉ hoặc SĐT: lỗi đúng câu; chỉ khoảng trắng cũng là thiếu; xem trước không có Hoàn
  thành), 1.6 (Hoàn thành: một `deliveries`, một chuyến `waiting`, cùng giao dịch: thanh toán hỏng thì không
  có chuyến), 1.8 (đổi về `pickup` giữ các ô; Hoàn thành `pickup` không tạo gì). FR-203: sửa danh bạ khách
  sau đó không đổi giao của đơn. FR-207: Xe thu không vào tiền khách cần trả. Biên: khách lẻ đơn giao còn
  nợ vẫn bị chặn (003 FR-104); `ship_date` trước ngày bán bị chặn
- [x] T007 `sales.SetDraftShipping`, đọc ô giao vào `Draft`; `Pay` kiểm FR-202, gọi `delivery.CreateForOrder`
- [x] T008 Test `TestGH1_3_*` (gói `delivery`): `PastAddresses` mới trước, không trùng (khác hoa thường, khoảng
  trắng là trùng), tối đa 8, có cả địa chỉ danh bạ; không lẫn địa chỉ khách khác; đơn hủy không tính.
  Rồi code `PastAddresses`
- [x] T009 Đổi test cũ theo đặc tả (commit riêng): test kiểm ô "Khách và giao hàng" còn "Chừa chỗ" (002 11.26)
  - Khi làm (25/12/2026): không còn test cũ nào kiểm "Chừa chỗ" (đặc tả 003 đã thay chỗ đó bằng ô Khách), không phải đổi
- [x] T010 Web: `POST /drafts/{id}/shipping`, `GET /customers/{id}/addresses`; `sell.html` ô Giao hàng theo bản
  vẽ 9 tab A (F10, dấu *, ô giờ mờ, Người chở, Xe thu khi Xe ngoài); khung xem trước có khối "Giao tới". Test
  web từng route, lỗi 422 đúng câu
- [x] T011 Mẫu in A4, K80: khối "Giao tới" (1.7). Test: có địa chỉ, SĐT, ngày giao, cách giao; không có Xe thu
  (số Xe thu lạ như 123.457 không xuất hiện trong bản in); không chữ "phí giao", "vận chuyển", "cước" (FR-208)
- [x] T012 Test trình duyệt `TestTrinhDuyet_GiaoHang_OGiao`: chọn khách, F10, Xe nhà điền sẵn, bấm ô địa chỉ
  chọn địa chỉ cũ, "+ Phụ xe", F9, Hoàn thành; đổi Xe ngoài hiện Người chở, Xe thu; ô ngày giao không tràn khung
  (đo hộp); mất mạng giữa chừng thì ô giao vẫn lưu khi có mạng lại. Bán tại quầy không đổi phím nào (test
  bán nhanh cũ vẫn xanh)

## Phase 4: Câu chuyện 2, 3, trang Chờ giao, gán người

  - Khi làm (25/12/2026): mẫu in hiện có A4, A5 (chưa có K80); test chạy cả hai. Tab hóa đơn trên màn bán
    hàng cũng có khối "Giao tới"
- [x] T013 Test `TestGH2_*`, `TestGH3_*` (gói `delivery`): bước tuần tự, ghi lúc, người; nhảy bước bị chặn
  (`waiting` → `delivered` chỉ được ở đơn lùi ngày, ghi "nhập bù"); 2.4 Xe đi thiếu xe/tài xế hoặc người chở:
  `ErrNeedAssign`; 2.5 lùi bước xóa lúc/ai bước đó, nhật ký giữ cả hai lần; R4 hai người bấm cùng bước: một
  lần ghi, người sau `ErrStepChanged`; 3.1 phụ trùng tài xế bị chặn; 3.2 Xe thu sửa được sau Đã giao, mỗi
  lần ghi nhật ký; 3.3 đổi người sau Đã giao bị chặn; 3.4 hai chuyến Đang giao cùng xe ra "cùng xe với";
  xe ngưng dùng giữa chuyến vẫn giữ; Đã nhận liên ký chỉ khi Đã giao
- [x] T014 `delivery.Step`, `Undo`, `Assign`, `SetCarrierFee`, `MarkSigned`, `Get` (chi tiết, nhật ký)
- [x] T015 Test `TestGH2_1_*`/`2_2`/`2_8`/`2_9`: `Board(today)` 4 cột; thứ tự ngày giao sớm trước rồi đơn lập
  trước; "trễ" khi ngày giao trước hôm nay và chưa giao; Đã giao chỉ hôm nay (theo giờ Việt Nam, đơn giao
  23:30 hôm qua không hiện); đơn hủy không hiện; "Còn nợ" đúng sau phiếu thu, đổi trả; "chưa ghi xe thu",
  "chưa nhận liên ký"; tóm tắt 3 hàng + "+ n hàng"; `Version()` đổi khi chuyến, đơn, phiếu thu đổi. Rồi code
  - Khi làm (25/12/2026): test bảng đặt ở gói `sales` (cần hàng mẫu, luồng thanh toán thật). Lùi bước ở
    Đang giao đã Tới nơi thì bỏ Tới nơi trước. Gán lại giữ người đã ngưng dùng chỉ ở đúng vai cũ
- [x] T016 Web `/deliveries` (bản vẽ 9 tab B), chi tiết, step/undo/assign/carrier-fee/signed, `/board?v=` (204
  khi chưa đổi); menu "Chờ giao" sau Đơn hàng (bỏ trang ảo "Giao hàng"). Test web từng route: 409 khi bước
  đã đổi, 422 kèm khung gán người, quyền sell
- [x] T017 Thu tiền từ khung chi tiết: `POST /sales/{id}/receipts` nhận `trip`, `receipts.trip_id`. Test: phiếu
  ghi chuyến; trip của đơn khác bị chặn; không có trip vẫn như cũ (test thu nợ cũ xanh)
- [x] T018 `deliveries.js` + test trình duyệt `TestTrinhDuyet_GiaoHang_ChoGiao`: bấm các bước, Xe đi mở Gán người,
  lùi, Esc đóng khung; máy thứ hai (tab khác) thấy đổi trong 10 giây; khung chi tiết đang mở không bị đóng khi
  bảng làm mới; mất mạng hiện báo, có mạng lại thì tiếp

## Phase 5: Câu chuyện 5, trang Đơn hàng

  - Khi làm (25/12/2026): khung Gán người đổi được Xe nhà ↔ Xe ngoài (như bản vẽ 9 tab B), nhật ký ghi
    cách giao cũ, mới. Ô tìm trên thanh trang Chờ giao (bản vẽ) chưa làm: tiêu chí không đòi. Phiếu thu lưu
    chuyến (`receipts.trip_id`); hiện tên người giao trên phiếu để lúc làm trang Đơn hàng (T020)
- [x] T019 Đổi test cũ theo đặc tả (commit riêng): test kiểm lọc Giao hàng còn mờ (002 9.8)
- [x] T020 Test `TestGH5_*`: lọc Có giao, Không giao; theo bước, Chưa nhận liên ký; theo xe; theo người (tài xế
  hoặc phụ, không đếm hai lần khi vừa lái vừa phụ ở hai chuyến khác nhau thì đếm 2); khoảng ngày. Rồi code
  `SearchDocs`, thanh lọc, khối giao trong khung chi tiết đơn (Xe thu chỉ tài khoản bán hàng thấy)
  - Khi làm (25/12/2026): T019 không có gì để đổi: trang Đơn hàng chưa có mục lọc Giao hàng mờ (như T009).
    Lọc theo người: dòng tổng ghi "N chuyến" (GĐ1 một đơn một chuyến). Phiếu thu ghi chuyến hiện "· giao
    <tài xế hoặc người chở>". Thêm: thẻ, khung chi tiết đơn có đổi trả ghi "có đổi trả", "Hàng còn phải
    giao" (hàng đơn trừ hàng trả, cộng hàng mới); đổi khách khi ô giao còn đúng chữ tự điền của khách cũ
    thì điền lại theo khách mới. Ô ghi chú giao đổi tên `ship_note` (trùng `note` của ghi chú đơn).

## Phase 6: Hoàn tất

- [x] T021 Review theo superpowers:requesting-code-review (đúng đặc tả trước), sửa theo review
  - Khi làm (25/12/2026): sửa: Lùi, bấm bước so bước thấy trên thẻ (đã Tới nơi là "arrived"); phiên bản bảng
    băm nội dung bảng; Đang giao không bỏ trống xe, tài xế (người chở); cột Xe thu trên trang Đơn hàng (3.5),
    bật bằng ô tick "Hiện cột Xe thu" trong mục lọc Giao hàng (bản vẽ chưa vẽ, chờ anh Dũng xem). Hỏi anh
    Dũng: đơn trả hết hàng trước khi giao; sửa thông tin giao sau Hoàn thành; đếm chuyến theo người.
- [x] T022 Cả bộ test trên GitHub; đưa lên staging (không nạp khách thật); ghi giao-dien.md mục giao hàng (đã ghi)
- [x] T023 Anh Dũng thử trên staging; release 0.4.0 khi anh nói "release" (sau 0.2.0, 0.3.0)

## Phase 7: Câu chuyện 6, phần thêm 25/12/2026 (anh Dũng duyệt cùng đặc tả)

- [x] T024 Test `TestGH5_3_*`: lọc theo người chỉ đếm chuyến Đã giao, khoảng ngày theo lúc giao xong. Rồi code
  `SearchDocs`
- [x] T025 Test `TestGH6_1_*`–`6_4`: `delivery.EditInfo` (bắt buộc, ngày trước ngày bán, nhật ký từng ô, Đang
  giao sửa được, Đã giao chỉ chủ chỉ ghi chú, đơn hủy chặn). Rồi code
- [x] T026 Test `TestGH6_5_*`–`6_8`: `sales.NoTake` (trả hết hàng còn lại kể cả hàng đổi mới, không phí, quá số
  ngày vẫn được, lý do bắt buộc, chỉ Chờ soạn/Đã soạn, bấm hai lần chỉ một phiếu, hoàn tiền mặt/chuyển khoản,
  khách nợ trừ nợ). Rồi code
  - Khi làm (25/12/2026): thiết lập "Ai được trả hàng" mặc định chỉ chủ; nút này bỏ qua thiết lập đó
    (quyết định 19: thu ngân bấm được), như bỏ phí, bỏ giới hạn số ngày.
- [x] T027 Test bảng: đơn trả hết rời bảng (cả phiếu đổi trả thường), thẻ ghi hàng còn phải giao, nhật ký chuyến.
  Rồi code `GetBoard`, hook sau lập phiếu đổi trả
  - Khi làm (25/12/2026): đơn đã giao rồi mới trả hết vẫn ở cột Đã giao hôm nay (chuyến đã đi thật; FR-214
    nói hàng "phải giao", đơn đã giao không còn gì phải giao), nhật ký chuyến không ghi.
- [x] T028 Test web `TestGH6_Web_*`: khung Sửa (điền sẵn, địa chỉ cũ, 422 giữ chữ), khung Khách không lấy, nút
  trên thẻ theo cột, quyền. Rồi code routes, mẫu trang, deliveries.js
- [x] T029 Test trình duyệt `TestTrinhDuyet_GiaoHang_SuaKhongLay`: bấm Sửa dời ngày, Khách không lấy gõ lý do,
  thẻ rời bảng. Rồi code
- [x] T030 Review lần hai (phần thêm), cả bộ test trên GitHub, staging
  - Review 25/12/2026: không lỗi nặng. Đã sửa: khung Khách không lấy và chi tiết chuyến kê hàng đổi mới chưa trừ
    số trả lại (TestGH6_Web_KhachKhongLay_HangDoiTraBot). Để sau: báo lỗi khi mở Khách không lấy thì khung không
    đóng, bảng chờ lượt hỏi sau; sửa thông tin giao ở hai máy cùng lúc thì lần lưu sau thắng (nhật ký ghi cả hai);
    sales.ErrNotFound ở Khách không lấy ra 500; nhật ký đơn của phiếu Khách không lấy chưa ghi lý do (phiếu và
    nhật ký chuyến có); bảng không đổi phiên bản khi chỉ sửa ghi chú. Đã hỏi anh Dũng (lọc bước ở trang Đơn hàng
    còn ra đơn trả hết; đơn đang giao mà trả hết thì chuyến để ở Đang giao): bản này giữ như vậy (quyết định 24).

## Phase 8: Phần thêm 2, bản 0.5.0 (câu chuyện 7, 8, 9)

- [x] T031 Liệt kê test cũ phải đổi theo đặc tả (người nhận, khung Gán người, tên cột "Đã giao hôm nay"),
  đổi trong một commit `test:` riêng, ghi từng test đổi gì
- [x] T032 Migration 00027 (ô người đi giao của nháp, `later`, `deliveries.method` có `pickup`, CHECK địa chỉ);
  test migration lên xuống
- [x] T033 Test `TestGH7_*` gói sales: nháp lưu xe, tài xế, phụ; Hoàn thành mang người sang chuyến, nhật ký;
  xe/người thôi dùng thì báo; bỏ người nhận; SĐT nhận mặc định số khách. Rồi code
  - Khi làm (25/12/2026): test cũ đổi theo quyết định 26 ghi trong commit của từng việc thay cho một commit
    riêng (commit riêng thì test đỏ giữa hai commit). Người nhận của đơn cũ giữ nguyên khi Sửa (TestGH6_1).
- [x] T034 Test `TestGH9_*` gói sales, delivery: Hẹn lấy tạo chuyến `pickup`, Lấy ngay không có chuyến; đổi
  Xe nhà ↔ Xe ngoài (bỏ người không hợp), sang Khách tự lấy (chỉ Chờ soạn, Đã soạn), từ hẹn lấy sang giao
  (đòi địa chỉ, số); chuyến `pickup` không vào Đang giao, không vào số chuyến theo người. Rồi code
  - Khi làm (25/12/2026): đổi cách giao kèm địa chỉ, số làm ở `delivery.EditInfo` (khung Sửa có sẵn các ô này)
    thay vì thêm ô vào `Assign`; `Assign` vẫn đổi Xe nhà ↔ Xe ngoài (khối Người đi giao), từ hẹn lấy sang giao
    chỉ khi đơn đã có địa chỉ, số. Khách đã lấy ghi lúc xe đi bằng lúc lấy (ràng buộc bước của 00026).
- [x] T035 Test `TestGH8_Move_*`: tới trước nhiều cột ghi đủ bước, lùi một cột, lùi xa báo, thiếu người báo,
  máy khác vừa đổi báo. Rồi code `delivery.Move`
- [x] T036 Test web `TestGH7_Web_*`: cột phải các khối, ô Giao hàng tóm tắt/mở, nhóm Người đi giao theo cách
  giao, Hẹn lấy, in "Khách hẹn lấy". Rồi code mẫu sell.html, CSS, sell.js
  - Khi làm (25/12/2026): đã bấm Sửa, F10 hay đổi một ô trong ô Giao hàng thì ô giữ mở ở phiếu đó tới khi
    đổi phiếu (không thì lưu xong máy chủ vẽ lại, ô tự thu gọn giữa lúc đang điền).
- [x] T037 Test web `TestGH8_Web_*`, `TestGH9_Web_*`: khung chi tiết mới (thanh bước, khối, đáy nút theo bước),
  gán người trong khung (lưu từng lần, lỗi trong khối), khung Sửa có đổi cách giao, thẻ hẹn lấy, cột "Xong
  hôm nay", lọc Hẹn lấy ở Đơn hàng. Rồi code
  - Khi làm (25/12/2026): bộ lọc "Có giao" chỉ còn Xe nhà, Xe ngoài; thêm "Hẹn lấy" và bước "Khách đã lấy";
    "Đã giao", "Chưa nhận liên ký" không gồm chuyến hẹn lấy. Khối Người đi giao chỉ vẽ ô của cách giao đang
    chọn (Xe nhà: Xe, Tài xế; Xe ngoài: Người chở, Xe thu); đổi cách giao là lưu, máy chủ vẽ lại khối. Khung
    chi tiết chỉ trượt ra lúc mở, vẽ lại sau khi lưu thì đứng yên, giữ chỗ cuộn. Test cũ đổi theo quyết định
    31 (không còn khung Gán người): TestGH2_Web_TrangChoGiao, TestGH3_Web_DangGiaoBoTrongNguoi,
    TestTrinhDuyet_GiaoHang_ChoGiao.
- [x] T038 Test trình duyệt: `TestTrinhDuyet_BanHang_CotPhai` (thu gọn, F10, chọn người lúc bán),
  `TestTrinhDuyet_GiaoHang_ChiTiet` (trượt ra, chọn người thấy "Đã lưu", nút đáy), `TestTrinhDuyet_GiaoHang_KeoTha`
  (kéo sang cột kế, kéo thiếu người thì về chỗ cũ và mở khung). Rồi code JS
  - Khi làm (25/12/2026): test thêm có tên `TestTrinhDuyet_BanHang_CotPhaiNguoiDiGiao` (tên `CotPhai` đã có từ
    003). Phím Enter, Esc của trang Chờ giao bắt ở cả trang (con trỏ ngoài khung vẫn dùng được).
- [x] T039 Chụp màn hình so với bản vẽ 10, 11; review cả phần thêm 2; cả bộ test trên GitHub xanh rồi mới merge;
  staging; anh Dũng thử
  - Release 0.5.0 ngày 27/12/2026 theo lời anh Dũng ("release đi"); phần anh thử trên staging còn nhớ làm sau.

## Phụ thuộc

T001–T002 trước hết. Câu chuyện 4 (T003–T005) trước Phase 4 (gán người cần xe, người). Phase 3 trước Phase 4
(chuyến tạo lúc Hoàn thành). Phase 5 sau Phase 4.
