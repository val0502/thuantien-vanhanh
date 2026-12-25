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
| Phiếu giao (cho tài xế) | Không có mẫu riêng | Hóa đơn dùng luôn làm phiếu giao (anh Dũng 24/12/2026): hóa đơn của đơn giao in thêm khối "Giao tới" (địa chỉ, người nhận, SĐT, giờ hẹn, ghi chú giao); specs/004-giao-hang | Có |
| Báo giá | TODO | TODO | Chưa |
| Phiếu cắt | TODO | TODO | Chưa |
| Nhãn thùng sơn | TODO | Tên khách, mã màu (SP-04) | Chưa |

## Liên, ký nhận, trang (anh Dũng chốt 21/12/2026)

- Hiện viết tay **2 liên**: 1 liên lưu, 1 liên đưa khách. Phần mềm in mặc định 2 liên (thiết lập số liên),
  góc trên ghi "Liên 1: Lưu", "Liên 2: Giao khách".
- **Khách ký nhận** trên hóa đơn: đơn nợ để khách ký nhận nợ; cả đơn đã trả để khách xác nhận nhận đủ
  hàng, hàng không có vấn đề, tránh khiếu nại về sau. Cửa hàng lưu liên có chữ ký.
- Hóa đơn in **chiều dọc, máy in thường, khổ A4** (khổ vẫn là thiết lập chung của cửa hàng, chưa theo
  từng máy). Đơn dài sang trang: không cắt dòng, lặp tên cột, chân trang có mã đơn, số trang, tên liên,
  khối tổng và chỗ ký không bị tách. Dữ liệu KiotViet 22/7–10/12/2026: 99% hóa đơn ≤ 10 dòng, dài nhất
  28 dòng, nên gần như mọi hóa đơn vừa 1 trang A4.
- Chỉ in chữ đen, không tô nền.
- **Để sau (anh đang nghĩ quy trình):** máy in kim (vd Epson LQ-310, khoảng 5,2–6 triệu đồng, 12/2026) với
  giấy liên tục 2 liên tự sao 240 × 279 mm (khoảng 450.000 đ/thùng 1.500 tờ, khoảng 600 đ một hóa đơn):
  khách ký một lần có ở cả 2 liên, ngang 24 cm, dài liền. Khi đó thêm khổ "giấy liên tục 240 mm" vào thiết
  lập, in 1 lần ra 2 liên. Khổ hẹp (máy in nhiệt 8 cm): mỗi hàng 2 dòng, QR dưới tổng; GĐ2 cùng sửa mẫu.
- Đơn giao (đặc tả #5): người nhận ký trên phiếu giao, tài xế mang liên có chữ ký về. Đánh dấu "đã ký nhận"
  trên đơn, chụp ảnh liên ký: xét ở #5 và GH-06.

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
