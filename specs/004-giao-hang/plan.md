# Kế hoạch thực hiện: Giao hàng một chuyến, trang Chờ giao

**Nhánh**: `feat/giao-hang` (tách từ `feat/khach-hang`) | **Ngày**: 2026-12-25 | **Đặc tả**: [spec.md](spec.md)
(duyệt 25/12/2026)

**Mã yêu cầu**: GH-01, GH-02 (một chuyến), GH-03, GH-04, GH-08, BH-04 (địa chỉ giao) | **Bản**: 0.4.0, sau 0.3.0

**Trạng thái**: Đã duyệt (anh Dũng, 25/12/2026, cùng tasks.md)

## Tóm tắt

1. **Nháp, đơn có thông tin giao**: cách giao (Khách lấy / Xe nhà / Xe ngoài), địa chỉ, người nhận, số điện
   thoại, ngày giao (mặc định hôm nay), ghi chú giao; xe ngoài thêm người chở, Xe thu. Lưu theo nháp như các ô
   khác; Hoàn thành thì chép sang bảng `deliveries` (một dòng một đơn) và tạo một chuyến `delivery_trips`.
2. **Ô Giao hàng (F10)** trên màn bán hàng thay chỗ "Chừa chỗ" của 002 tiêu chí 11.26; gợi ý địa chỉ cũ của
   khách; hóa đơn (xem trước, in) có khối "Giao tới".
3. **Trang Chờ giao** `/deliveries`: 4 cột, bấm bước, lùi bước, gán người, Xe thu, Đã nhận liên ký, Thu tiền;
   tự làm mới bằng hỏi lại mỗi 5 giây (R3).
4. **Bảng xe, người đi giao** (chủ sửa) ở Thiết lập.
5. **Trang Đơn hàng**: lọc Giao hàng (đã chừa ở 002 9.8), lọc theo bước, xe, người đi giao; khối giao ở khung
   chi tiết đơn.

## Bối cảnh kỹ thuật

**Ngôn ngữ**: Go 1.27 | **Thư viện**: không thêm | **Lưu trữ**: PostgreSQL 17, migration `00026_delivery.sql`
(data-model.md)

**Kiểm thử**: `go test -p 1`, PostgreSQL thật (`testkit.Tx`), chromedp cho ô Giao hàng, trang Chờ giao; cả bộ
chạy trên GitHub (máy ít RAM)

**Loại dự án**: web một khối, HTML dựng ở máy chủ + JS trơn (sell.js; thêm `deliveries.js`)

**Mục tiêu hiệu năng**: trang Chờ giao vẽ dưới 300 ms với 50 thẻ; máy khác thấy đổi trong 10 giây (SC-202);
ghi giao cho khách cũ thêm không quá 20 giây (SC-201)

**Ràng buộc**: hóa đơn không sửa (thông tin giao nằm bảng riêng nên sửa được có nhật ký); Xe thu không ra mẫu in
nào; chi phí chạy không đổi (hỏi lại 5 giây/máy đang mở trang, không thêm dịch vụ)

**Quy mô**: 15–20 đơn/ngày, khoảng một nửa có giao; 2–3 xe, 4–6 người đi giao

## Kiểm theo constitution

*Cổng trước Phase 0, kiểm lại sau Phase 1.* Kết quả: **Qua**.

| # | Nguyên tắc | Kế hoạch đáp ứng |
| --- | --- | --- |
| I | Đặc tả là gốc | Đặc tả duyệt 25/12/2026; bản vẽ 9 |
| II | TDD | Mỗi tiêu chí một test `TestGH<câu chuyện>_<tiêu chí>_…` hoặc `TestTrinhDuyet_GiaoHang…`, chạy đỏ trước |
| III | Số liệu thật | Mã khách thật (`KH000019`), hàng thật (tôn 4 dem 5, cát chấm 4); địa chỉ, tên người nhận trong test là giả |
| IV | Toàn vẹn | Hoàn thành đơn, tạo `deliveries` và chuyến trong cùng giao dịch thanh toán; bấm bước có điều kiện bước cũ (R4) |
| V | Tiền | Phụ xe vẫn là khoản Thu khác (tính vào tiền khách trả như 0.2.0); Xe thu số nguyên đồng, không tính vào đơn |
| VI | Mở rộng | `deliveries` một đơn, `delivery_trips` nhiều chuyến được (đặc tả #6 chỉ bỏ ràng buộc một chuyến) |
| VII | Thu ngân trước | F10 mở ô giao (F6 đã là ô Mở đơn của 002); Tab đi qua các ô; mặc định Khách lấy, bán tại quầy không thêm phím nào |
| VIII | Mất mạng | Ô giao lưu qua hàng đợi lưu nháp của sell.js; trang Chờ giao báo "mất mạng" khi hỏi lại lỗi, giữ thẻ cũ |
| IX | Đơn giản | Không thư viện; hỏi lại thay vì đẩy (R3); nhật ký dùng `audit_log` có sẵn |
| X | Bảo mật | Quyền mới `manage_delivery_setup` (chỉ chủ); bấm bước cần `sell`; test gửi thẳng yêu cầu nhân viên vào route bảng xe |
| XI | Phát hành nhỏ | 0.4.0 |
| XII | Luật từ tài liệu chốt | Phụ xe theo mau-in.md; luật lấy từ quyết định 1–12 trong đặc tả |
| XIII | Cấu hình được | Không có số cấu hình mới |

## Điểm cần anh Dũng biết khi duyệt

1. **Trang Chờ giao hỏi lại máy chủ mỗi 5 giây** khi đang mở (không đổi gì thì trả về rỗng, rất nhẹ). Đủ cho
   yêu cầu 10 giây, không tốn thêm tiền (research R3).
2. **Test cũ có thể phải đổi**: test kiểm ô "Khách và giao hàng" còn "Chừa chỗ" (002 tiêu chí 11.26) và test
   kiểm lọc Giao hàng đang mờ (9.8) sẽ đổi theo đặc tả này. Làm như lần trước: mỗi nhóm một commit riêng, trước
   code, ghi lý do.
3. **API, MCP** chưa làm ở đợt này (như 003: làm sau phần phân quyền).

## Cấu trúc

```text
specs/004-giao-hang/
├── spec.md, plan.md, research.md (R1–R8), data-model.md, quickstart.md
├── contracts/man-hinh.md
└── tasks.md
```

```text
internal/
├── delivery/        # MỚI: Vehicle, Courier (CRUD, ngưng dùng), Trip (Step, Undo, Assign, SetCarrierFee,
│                    # MarkSigned), Board (4 cột), PastAddresses, Info (đọc giao của đơn)
├── sales/           # nháp: SetDraftShipping; Pay kiểm FR-202, tạo deliveries + chuyến; PayPreview có khối giao;
│                    # SearchDocs lọc theo giao, bước, xe, người; receipts.trip_id
├── auth/can.go      # PermManageDeliverySetup
├── audit/           # EntityType Delivery, Trip, Vehicle, Courier
├── db/migrations/   # 00026_delivery.sql
└── web/             # deliveries.go (trang Chờ giao), delivery_setup.go (xe, người), sell_shipping.go;
                     # templates deliveries.html, delivery_card.html, delivery_setup.html; sell.html ô giao;
                     # mẫu in khối "Giao tới"; static/deliveries.js; menu.go
```

**Quyết định cấu trúc**: `sales` gọi `delivery` trong giao dịch thanh toán (`delivery.CreateForOrder(tx, …)`);
`delivery` đọc đơn bằng SQL, không gọi `sales`. Không vòng import.

## Phần thêm 25/12/2026 (câu chuyện 6, quyết định 19–24)

- **Sửa thông tin giao**: `delivery.EditInfo(ctx, c, actor, now, tripID, InfoInput)` trong gói `delivery` (gói
  giữ bảng `deliveries`): kiểm như ô Giao hàng lúc bán (địa chỉ, số, ngày bắt buộc; ngày không trước ngày bán),
  khóa chuyến, ghi nhật ký từng ô. Đã giao: chỉ ô ghi chú, chỉ chủ. Không đổi mã đơn, không đụng `sale_orders`.
- **Khách không lấy**: `sales.NoTake(ctx, c, actor, now, orderID, NoTakeInput{Reason, RefundMethod})` dựng
  `ReturnInput` trả hết hàng còn lại rồi gọi đường lập phiếu đổi trả sẵn có, với cờ nội bộ bỏ phí và bỏ giới
  hạn số ngày (quyết định 23). Kiểm chuyến ở Chờ soạn, Đã soạn trong cùng giao dịch; bấm hai lần: lần sau
  báo "đã trả hết hàng". Tiền hoàn lấy từ xem trước phiếu (PreviewReturn).
- **Bảng**: thẻ ghi hàng còn phải giao; đơn không còn hàng thì không lên bảng (FR-214). Phiếu đổi trả làm hết
  hàng của đơn có giao thì ghi nhật ký chuyến "Khách không lấy" / "Đã trả hết hàng".
- **Đếm chuyến theo người (5.3)**: lọc theo người thì chỉ chuyến Đã giao, khoảng ngày theo lúc giao xong.
- Không bảng mới, không migration, không thư viện mới.

## Phần thêm 2, bản 0.5.0 (câu chuyện 7, 8, 9, quyết định 25–37)

- **Migration 00027** (không sửa 00026 đã phát hành):
  - `sale_drafts`: `ship_vehicle_id`, `ship_driver_id` (khóa ngoài `vehicles`, `couriers`, để trống được),
    `ship_helpers BIGINT[]` (phụ của nháp; nháp hay đổi, không cần bảng riêng), `ship_method` thêm giá trị
    `later` (Khách lấy · Hẹn lấy).
  - `deliveries.method` thêm `pickup` (chuyến hẹn lấy); địa chỉ, số điện thoại chỉ bắt buộc khi `own`,
    `outside` (đổi CHECK). Cột `receiver` giữ nguyên (đơn cũ), không ghi mới.
  - Chuyến hẹn lấy dùng lại các bước sẵn có: "Khách đã lấy" là `delivered` của chuyến `pickup` (giữ các ràng
    buộc giờ bước, đếm chuyến theo người tự loại vì không có người đi). Không thêm bước mới.
- **Lúc bán**: `sales.Shipping` thêm `VehicleID`, `DriverID`, `Helpers`, `Later bool`; bỏ `Receiver` khỏi
  đầu vào. `Pay` tạo chuyến kèm người đã chọn qua hàm sẵn có của gói `delivery` (cùng luật: xe, người còn
  dùng; phụ không trùng tài xế), nhật ký chuyến ghi người gán lúc lập; Hẹn lấy tạo chuyến `pickup`.
- **Đổi cách giao** (FR-223): `delivery.Assign` đã đổi được `own` ↔ `outside`; thêm `pickup` (chỉ Chờ soạn,
  Đã soạn; bỏ người đi) và từ `pickup` sang giao (đòi địa chỉ, số điện thoại: nhận thêm hai ô này). Đổi thì bỏ
  người không hợp, ghi nhật ký người bị bỏ.
- **Kéo thả nhiều bước** (quyết định 33): `delivery.Move(ctx, c, actor, now, tripID, from, to)` làm lần lượt
  các bước `Step` trong một giao dịch (tới trước nhiều cột), lùi chỉ một cột (`Undo`); chuyến `pickup` không
  vào `on_road`. Route `POST /deliveries/{trip}/move`.
- **Khung chi tiết** (bản vẽ 11): viết lại mẫu `deliv_detail`; khối Người đi giao là một form, mỗi lần đổi gửi
  `POST /deliveries/{trip}/assign` (route sẵn có) và nhận lại khối đó (htmx-style bằng fetch như deliveries.js);
  đáy khung dính dưới. Bỏ mẫu `deliv_assign` và nút Gán người. Hiệu ứng trượt bằng CSS (`@keyframes`).
- **Kéo thả**: HTML5 drag and drop sẵn có của trình duyệt trong deliveries.js (không thư viện); chỉ chuột.
- **Cột phải màn bán hàng** (bản vẽ 10 kiểu D): đổi mẫu `sell.html` cột phải thành các khối, CSS mới; ô Giao
  hàng thu gọn khi đủ địa chỉ và số (máy chủ dựng phần tóm tắt, JS chỉ mở/đóng). Biến màu mới `--c-gutter`.
- **In, xem trước**: khối "Giao tới" ghi tên khách thay người nhận; đơn hẹn lấy in "Khách hẹn lấy ngày …".
- **Trang Đơn hàng**: lọc Giao hàng thêm "Hẹn lấy".
- Không thư viện mới. Test: mỗi tiêu chí một test trước (đỏ rồi xanh); test cũ về người nhận, khung Gán
  người, tên cột "Đã giao hôm nay" phải đổi theo đặc tả: liệt kê từng test trong việc T031 và tách commit riêng.

## Theo dõi độ phức tạp

Không có chỗ lệch constitution.
