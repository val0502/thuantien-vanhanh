# Nghiên cứu: đặc tả 006

## R1. Tồn để ở đâu

- **Chọn**: bảng `product_stock` riêng + sổ `stock_moves` chỉ thêm.
- **Lý do**: cộng trừ tồn khóa một dòng nhỏ, không đụng `products` (khung sửa hàng có kiểm phiên bản); sổ cho lịch
  sử tồn (câu chuyện 6.3) và kiểm tổng (FR-407).
- **Bỏ**: tính tồn bằng tổng sổ mỗi lần đọc (chậm dần, trang hàng hóa đọc nhiều hàng); cột trong `products`.

## R2. Nối với bán hàng

- **Chọn**: gọi `inventory` trong `sales.insert`, `insertLines`, `Cancel`, `CancelPart`, lưu phiếu đổi trả.
- **Lý do**: mọi hóa đơn (thường, phần, hàng đổi) đều qua hai hàm insert; 005 làm Xe đi, Giao thiếu, Lùi chuyến
  bằng `CreatePart`/`CancelPart`, nên không phải sửa `booking`.
- **Bỏ**: trigger SQL trên `sale_lines` (khó test luật hàng chế biến, giá vốn, quyền; khó đọc).

## R3. Giá vốn bình quân

- **Chọn**: bình quân gia quyền tính lại khi nhập; tồn ≤ 0 lấy vốn lần nhập (đặc tả đề xuất 14). Lưu 4 số lẻ.
- **Lý do**: đúng NH-01 GĐ1, cách KiotViet làm; tồn âm mà tính gộp thì giá vốn ra số vô nghĩa (âm, chia 0).

## R4. Hủy phiếu nhập và giá vốn

- **Chọn**: lưu `avg_before` trên dòng sổ nhập; hủy thì trả về nếu chưa có lần nhập sau (đề xuất 17).
- **Bỏ**: tính lại toàn bộ lịch sử (đúng hơn nhưng làm đổi giá vốn đã ghi trên hóa đơn đã bán, trái đề xuất 15).

## R5. Tiền xe chia theo kg

- **Chọn**: phần dòng = round(tiền xe × kg dòng / tổng kg), phần lẻ dồn vào dòng có kg lớn nhất (FR-403: tổng
  khớp). Theo kg: tiền xe cả phiếu = round(giá một kg × tổng kg).

## R6. Phiếu chi

- **Chọn**: bảng `payouts` mới, dãy `PC`. Hoàn tiền đơn đặt của 005 (`booking_payments` âm) giữ nguyên, chưa có
  mã PC; sổ quỹ (đặc tả #9) gộp hai nguồn.

## R7. Quyền giá vốn

- **Chọn**: hai quyền mới trong `auth` (vai trò tối thiểu: chủ có hết, nhân viên chỉ `view`, `sell`). Trang lập
  phiếu nhập: nhân viên thấy giá vốn của phiếu đang lập (tính từ số mình gõ) nhưng không thấy tồn × vốn hiện tại,
  "vốn mới" (lộ giá vốn bình quân).
