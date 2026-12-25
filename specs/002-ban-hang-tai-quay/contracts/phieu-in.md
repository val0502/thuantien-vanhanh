# Hợp đồng: Phiếu in (mẫu mặc định)

BH-12 phần mẫu mặc định; sửa mẫu là GĐ2. Khổ theo thiết lập `print.paper` (A4 mặc định, A5). Trang in
không có menu, tự mở hộp thoại in (research R10). Tiền viết kiểu Việt Nam (`1.284.500`), số lượng dấu
phẩy thập phân (`10,3`), ngày giờ `18/12/2026 14:05` giờ Việt Nam.

Chung cho hóa đơn bán và phiếu đổi trả (sửa 21/12/2026, FR-053 đến FR-055):

- **Liên:** in `print.copies` bộ (mặc định 2). Góc trên mỗi trang: "Liên 1: Lưu", "Liên 2: Giao khách",
  "Liên 3: Liên 3". In theo bộ: mọi trang liên 1, rồi liên 2; mỗi liên bắt đầu trang mới
  (`break-before: page`). Phiếu tạm tính: 1 bản, không tên liên.
- **Trang:** khổ theo `print.paper`, chiều dọc. Dòng tên cột lặp mỗi trang; dòng hàng (tên, ghi chú) không
  bị cắt; chân trang "<mã phiếu> · Trang i/n · <tên liên>" (số trang đếm trong từng liên).
- **Khối cuối** (tổng, đã trả, còn nợ, QR, câu xác nhận, ô ký) không bị tách (`break-inside: avoid`).
- **Ký nhận:** câu xác nhận rồi hai ô ký cạnh nhau "Người mua hàng (ký, ghi rõ họ tên)" và "Người bán
  hàng (ký, ghi rõ họ tên)", cao đủ để ký (khoảng 25 mm); dưới ô người bán in sẵn tên tài khoản người bán.
- **Màu:** chỉ chữ, đường kẻ đen trên nền trắng; không tô nền (in được trên máy in kim về sau).

## Hóa đơn bán (`/sales/{id}/print`)

Đầu phiếu:

- `store.name`, `store.address`, `store.phone` (thiết lập lúc in).
- "HÓA ĐƠN BÁN HÀNG", mã đơn, ngày giờ bán, người bán, "Khách lẻ".
- `reprint=1`: chữ "In lại" cạnh tiêu đề. Đơn hủy: chữ "ĐÃ HỦY" to, kèm lý do.

Bảng dòng (đầu bảng lặp lại mỗi trang, dòng không bị cắt đôi):

| STT | Mã hàng | Tên hàng | ĐVT | SL | Đơn giá | Giảm | Thành tiền |

- Tên, mã, đơn vị: bản chụp lúc lập (FR-017).
- Đơn giá: giá lẻ lúc bán nếu có, không thì giá bán. Giảm: số giảm trên đơn giá (trống nếu 0).
- Ghi chú dòng: dòng chữ nhỏ ngay dưới tên hàng.

Cuối phiếu (dòng nào bằng 0 thì không in, trừ "Khách cần trả"):

- Tổng tiền hàng; Giảm giá đơn; từng khoản thu khác (tên, số tiền); Làm tròn.
- **Khách cần trả**.
- Đã trả: Tiền mặt, Chuyển khoản; Tiền thối.
- Phiếu thu đã có (mã, ngày, số tiền); phiếu đổi trả (mã, ngày, khách trả thêm chưa trả hoặc số hoàn trừ nợ).
- **Còn nợ** (tính lúc in, R7).
- Ghi chú đơn.
- Còn nợ > 0: mã QR VietQR (research R9), cạnh đó: ngân hàng, số tài khoản, tên tài khoản, số tiền,
  "Nội dung: BH000001". Thiếu tên tài khoản trong thiết lập: không QR, in "Chưa có thông tin tài khoản
  để tạo mã QR".
- Câu xác nhận: "Khách hàng xác nhận đã nhận đủ hàng, đúng số lượng, quy cách và chất lượng như trên";
  còn nợ > 0 thêm "; xác nhận còn nợ <còn nợ> đ". Rồi hai ô ký. Đơn đã hủy: không câu xác nhận, không ô ký.

## Phiếu tạm tính (`/drafts/{id}/print`)

Như hóa đơn bán, khác:

- Tiêu đề "PHIẾU TẠM TÍNH - CHƯA THANH TOÁN"; "Nháp #12", ngày giờ in, người lập; không mã đơn.
- Đủ bảng dòng và phần tổng tới "Khách cần trả".
- Không có phần đã trả, tiền thối, phiếu thu, còn nợ; **không QR** (FR-072); không câu xác nhận, không
  ô ký; 1 bản.

## Phiếu đổi trả (`/returns/{id}/print`, sửa 20/12/2026)

- Thông tin cửa hàng; "PHIẾU ĐỔI TRẢ HÀNG" ("PHIẾU TRẢ HÀNG" khi không có hàng mới), mã phiếu, ngày giờ,
  người lập, đơn gốc (mã, ngày bán).
- Bảng hàng trả: STT, Mã hàng, Tên hàng, ĐVT, SL trả, Giá bán thực, Tiền trả.
- Tổng tiền hàng trả; Điều chỉnh (phần chặn); Phí trả hàng (% và số tiền); **Tiền trả**.
- Bảng hàng mới (nếu có): như bảng dòng hóa đơn bán; **Tiền hàng mới**.
- Chênh lệch. Dương: Làm tròn; **Khách trả thêm**; Đã trả (tiền mặt, chuyển khoản, tiền thối). Âm:
  **Tiền hoàn khách**, cách hoàn: Trừ nợ đơn gốc; Tiền mặt; Chuyển khoản.
- **Còn nợ của đơn gốc** (tính lúc in); còn nợ > 0 thì QR như hóa đơn bán, nội dung mã đơn gốc.
- Lý do (nếu có).
- Câu xác nhận theo tiêu chí 6.16, ghép theo thứ tự: "Khách hàng xác nhận đã trả lại hàng như trên"; có
  hoàn tiền mặt hoặc chuyển khoản X: ", đã nhận lại X đ"; có hàng mới: ", đã nhận đủ hàng mới, đúng số
  lượng, quy cách và chất lượng"; đơn gốc còn nợ sau phiếu Y > 0: "; xác nhận còn nợ Y đ"; rồi dấu chấm.
  Rồi hai ô ký, tên người lập phiếu dưới ô người bán.

## Kiểm (test trình duyệt)

- In ra PDF khổ A4 và A5: đơn 28 dòng đủ 28 mã hàng trong chữ của PDF, mọi trường ở trên có mặt, không
  chữ nào tràn ra ngoài lề (tiêu chí 5.3).
- 2 liên: PDF có đủ 28 mã hàng ở mỗi liên, "Liên 1: Lưu" trước "Liên 2: Giao khách"; chân trang có
  "Trang 1/2" khi đơn 28 dòng sang trang; câu xác nhận và ô ký có mặt một lần mỗi liên, cùng trang với
  "Khách cần trả" (tiêu chí 5.5 đến 5.7).
- QR: test đọc chuỗi VietQR gắn trong trang (thuộc tính `data-payload` của SVG) và so với
  `vietqr.Payload(...)`; quét bằng điện thoại là kiểm tay (SC-003).
