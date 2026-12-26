# Kế hoạch thực hiện: Đơn đặt, giao nhiều đợt, gom chuyến, trả trước

**Nhánh**: `feat/don-dat` (tách từ `feat/giao-hang-2`; đặt lại lên main sau khi 0.5.0 gộp) | **Ngày**: 2026-12-25 |
**Đặc tả**: [spec.md](spec.md) (duyệt 25/12/2026)

**Mã yêu cầu**: BH-05 (đơn đặt), BH-06, HD-01, GH-02, GH-03 | **Bản**: 0.6.0, sau 0.5.0

**Trạng thái**: Đã duyệt (anh Dũng 25/12/2026, cùng tasks.md)

## Tóm tắt

1. **Lưu đơn đặt**: nháp có giao → `bookings` + dòng + trả trước (`booking_payments`) + một phần giao ở cột Đơn
   đặt (hoặc sẵn trên một chuyến chờ nếu đã chọn người đi giao). Không ra hóa đơn.
2. **Gói mới `internal/booking`**: phần giao (tách, gom, soạn xong, lùi), chuyến (`runs`: xếp, rút, bỏ xếp,
   người đi giao, Xe đi, Lùi chuyến), giao xong / giao thiếu / liên ký / khách đã lấy, tiền (phiếu thu, bớt
   hàng, hoàn, Khách không lấy). Ra hóa đơn phần bằng `sales.CreatePart` (gói booking gọi sales; sales không gọi
   booking, trừ lúc Lưu đơn đặt gọi `booking.Create`).
3. **Tiền**: trả trước chia vào hóa đơn phần bằng view (research R3); nợ khách, phiếu thu khách 003 không đổi cách
   dùng.
4. **Trang Chờ giao làm lại** theo bản vẽ 12 (bốn cột, khung chuyến màu, khung thẻ, khung chuyến, cuộn từng cột),
   chuyến cũ 004 vẫn hiện và chạy luồng cũ.
5. **Cột Đang đặt** ở trang hàng hóa.

## Bối cảnh kỹ thuật

**Ngôn ngữ**: Go 1.27 | **Thư viện**: không thêm | **Lưu trữ**: PostgreSQL 17, migration `00028_bookings.sql`
([data-model.md](data-model.md))

**Kiểm thử**: `go test -p 1`, PostgreSQL thật (`testkit.Tx`); chromedp cho Lưu đơn đặt, bảng Chờ giao (tách, xếp
xe, Xe đi, giao thiếu, kéo thả, cuộn cột); cả bộ trên GitHub (máy ít RAM). Test bất biến FR-305/SC-304 chạy sau mỗi
thao tác trong test gói booking (hàm `checkBalance`).

**Loại dự án**: web một khối, HTML dựng ở máy chủ + JS trơn (`deliveries.js` viết lại phần bảng)

**Mục tiêu hiệu năng**: bảng vẽ dưới 300 ms với 60 thẻ, 10 chuyến; máy khác thấy đổi trong 10 giây (FR-315)

**Ràng buộc**: hóa đơn không sửa (giao thiếu = hủy + lập mới, R2); không phiếu thu giả (R3); tổng hóa đơn phần =
tổng đơn đặt (R4); mẫu in chưa có (R8); chi phí chạy không đổi

**Quy mô**: 15–20 đơn/ngày, phần lớn một phần, một chuyến; vài đơn to nhiều đợt mỗi tuần

## Kiểm theo constitution

| Nguyên tắc | Kế hoạch |
|---|---|
| I Đặc tả là gốc | Đổi hành vi → sửa spec trước; R1–R8 ghi lựa chọn chưa có trong đặc tả |
| II TDD | Mỗi việc: test từ tiêu chí → đỏ → code → xanh; test trình duyệt cho mọi tiêu chí giao diện |
| III Khi… thì… số thật | Test dùng số của đặc tả (60 m tôn, 2.000.000, 30/40) |
| IV Toàn vẹn | Mọi việc một giao dịch, khóa đơn đặt; hủy không xóa; nhật ký mọi việc; view nợ một chỗ |
| V Tiền, số lượng | Tiền int64, số lượng NUMERIC/big.Rat; chia tiền phần ở một hàm (`sales.partLines`) |
| VI Mở rộng | `runs` nhiều phần, sẵn cho app tài xế, tự xếp chuyến GĐ2–3 |
| VII Thu ngân trước | Nút chính trên thẻ, bàn phím đủ, Lưu đơn đặt không chậm hơn Hoàn thành |
| IX Đơn giản | Không thư viện; chuyến cũ để nguyên, không chuyển dữ liệu |
| XII, XIII | Màu chuyến ở biến `:root`; không số liệu cứng |

Không vi phạm cần giải trình.

## Cấu trúc

```
internal/db/migrations/00028_bookings.sql
internal/booking/      booking.go (Create, Get, version) · parts.go (move, gom, ready, back) · runs.go ·
                       deliver.go (go, deliver, short, back run, sign, pickup) · money.go (pay, reduce, notake) ·
                       board.go (đọc bảng) · *_test.go
internal/sales/        part.go (CreatePart: hóa đơn phần từ dòng đơn đặt, R4) · pay.go (Book: nháp → đơn đặt)
internal/web/          deliveries.go (route mới), booking_*.go · templates/deliveries.html (viết lại) ·
                       static/deliveries.js · style.css (biến màu chuyến) · print (hóa đơn phần, phiếu đơn đặt)
internal/catalog/      cột Đang đặt (đọc `part_lines` chưa giao)
```

## Thứ tự làm (chi tiết ở tasks.md)

1. Migration + view nợ + bất biến (nền).
2. Lưu đơn đặt ở màn bán hàng (câu chuyện 1).
3. Phần giao: tách, gom, soạn xong, lùi (câu chuyện 2).
4. Chuyến: xếp, rút, bỏ xếp, người đi giao, Xe đi ra hóa đơn phần (câu chuyện 3).
5. Giao xong, giao thiếu, lùi chuyến, liên ký, hẹn lấy (câu chuyện 4).
6. Tiền, bớt hàng, trả hàng, Khách không lấy (câu chuyện 5).
7. Trang Chờ giao làm lại + chuyến cũ (câu chuyện 6) — giao diện làm sau khi lõi xong để test lõi trước.
8. In; cột Đang đặt (câu chuyện 7); trang Đơn hàng, trang khách hiện đơn đặt.
9. Cả bộ trên GitHub, review, ảnh so bản vẽ 12, anh Dũng thử.

## API và MCP

Như đặc tả: chỉ đọc; agent soạn nháp đơn đặt chờ thu ngân lưu. Làm sau phân quyền (QT-09), bản này không mở
đường dẫn nào cho agent.
