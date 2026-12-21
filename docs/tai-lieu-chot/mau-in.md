# Mẫu in

**Trạng thái:** CHƯA CHỐT
**Yêu cầu liên quan:** BH-09, BH-12

Hiện chưa có mẫu in đã chốt. Mẫu in tùy chỉnh được (BH-12): quản trị viên sửa bố cục, hệ thống tự
điền dữ liệu đơn vào các "chỗ trống" (vd `{Ten_Khach_Hang}`, `{Tong_Tien}`) khi in — giống mẫu in
KiotViet. Hệ thống sẽ có sẵn mẫu mặc định; file này ghi những gì mỗi mẫu bắt buộc có.

## Danh sách mẫu

| Mẫu | Khổ giấy | Trường bắt buộc | Đã chốt? |
| --- | --- | --- | --- |
| Hóa đơn bán | Thiết lập `print.paper` (A4 mặc định, A5) | Theo specs/002-ban-hang-tai-quay/contracts/phieu-in.md | Mẫu mặc định: có (0.2.0); sửa mẫu: GĐ2 |
| Phiếu trả hàng | Như hóa đơn bán | Theo specs/002-ban-hang-tai-quay/contracts/phieu-in.md | Mẫu mặc định: có (0.2.0) |
| Phiếu tạm tính (khi khách hỏi giá) | Như hóa đơn bán | Theo specs/002-ban-hang-tai-quay/contracts/phieu-in.md, không QR | Mẫu mặc định: có (0.2.0) |
| Phiếu giao (cho tài xế) | TODO | Địa chỉ, người nhận, SĐT, tài xế, phụ, giờ hẹn, hàng của chuyến (GH-03) | Chưa |
| Báo giá | TODO | TODO | Chưa |
| Phiếu cắt | TODO | TODO | Chưa |
| Nhãn thùng sơn | TODO | Tên khách, mã màu (SP-04) | Chưa |

## Không in chữ "phí giao", "phí vận chuyển" (anh Dũng chốt 21/12/2026)

Xe của cửa hàng là xe nội bộ, không phải xe kinh doanh vận tải (biển vàng); giấy tờ ghi thu phí giao
hay phí vận chuyển có thể bị phạt khi công an kiểm tra. Vì vậy:

- Khoản thu thêm khi giao gọi là **"Phụ xe"**: tên mặc định khi thêm "Thu khác" trên màn hình bán hàng.
- Mọi mẫu in (hóa đơn, phiếu tạm tính, phiếu đổi trả, phiếu giao, báo giá…) **không** có chữ
  "phí giao", "phí vận chuyển", "cước"; mẫu mặc định chỉ in tên khoản thu khác do thu ngân đặt.
- Trong đặc tả, tài liệu, ví dụ: dùng "phụ xe". Bảng phí đặc tả #5 (GH-04) cũng đặt tên theo đây.

## Đã trả lời (18/12/2026, khi bắt đầu đặc tả bán hàng)

- Máy in ở quầy hiện là **A4**. Có thể đổi về sau, nên **khổ giấy là thiết lập**, mặc định A4.

## Câu hỏi

- ~~Máy in ở quầy khổ gì (K80, A5, A4)?~~ Đã trả lời ở trên.
- ~~Có cần mã QR chuyển khoản trên hóa đơn (TC-02)?~~ Có (đặc tả bán hàng, 18/12/2026): đơn còn nợ có mã
  VietQR, số tiền = còn nợ, nội dung = mã đơn. Tên cửa hàng, địa chỉ, điện thoại, ngân hàng, số tài
  khoản, tên tài khoản là thiết lập ở trang "Thiết lập bán hàng".
