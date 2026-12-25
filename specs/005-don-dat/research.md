# Nghiên cứu: Đơn đặt, giao nhiều đợt (005)

Không thêm thư viện. Các quyết định dưới đây là của Claude khi lập kế hoạch (anh Dũng duyệt cùng kế hoạch).

## R1. Đơn đặt là bảng riêng, hóa đơn phần là `sale_orders`
- **Chọn**: bảng `bookings` (đơn đặt) và dòng của nó; mỗi hóa đơn phần là một `sale_orders` thường, có thêm
  `booking_id`, `part_no`. Mã: đơn đặt lấy số từ bộ đếm BH chung; hóa đơn phần `BH000012-1`, `-2`…
- **Lý do**: nợ theo đơn, phiếu thu khách (003), đổi trả, hủy, in, danh sách đơn đều chạy sẵn trên `sale_orders`;
  hóa đơn không sửa (nguyên tắc IV) vẫn giữ.
- **Bỏ**: cho `sale_orders` có trạng thái "đặt" (phải sửa mọi chỗ tính nợ, in, danh sách, và hóa đơn thành sửa
  được).

## R2. Giao thiếu = hủy hóa đơn phần, ra hóa đơn mới theo số thật giao
- **Chọn**: "Chỉ giao số đã nhập" hủy hóa đơn phần (lý do "Giao thiếu", không hoàn tiền) và ra ngay hóa đơn mới
  số phần kế (vd -1 hủy, -2 thay), phần thiếu về Đơn đặt. Nhật ký nối hai hóa đơn.
- **Lý do**: hóa đơn không sửa; giống cách "sửa đơn = hủy, lập mới" anh Dũng đã chốt ở 004. Khách ký tờ in lại.
- **Bỏ**: tự lập phiếu trả "giao thiếu" (khách thấy hàng chưa từng nhận lại bị "trả").

## R3. Trả trước của đơn đặt trừ vào hóa đơn phần bằng phép tính, không bằng phiếu thu giả
- **Chọn**: bảng `booking_payments` (mã TN chung bộ đếm với phiếu thu; loại `in` thu, `refund` chi hoàn). View
  `sale_order_balances` thêm cột `booking_applied`: tiền đơn đặt còn lại (thu − hoàn) chia cho các hóa đơn phần chưa
  hủy theo thứ tự lập (cũ trước), mỗi hóa đơn nhận tối đa phần nợ còn lại sau phiếu thu và đổi trả của nó.
  `debt` trừ thêm `booking_applied`. Phần dư là "trả trước còn".
- **Lý do**: không phát sinh phiếu thu thứ hai cho cùng một đồng tiền (sổ quỹ không đếm hai lần); lùi chuyến, giao
  thiếu, trả hàng tự trả tiền về đơn đặt mà không cần dời phiếu.
- **Bỏ**: chép tiền vào `paid_cash` của hóa đơn phần lúc Xe đi (phải dời tiền mỗi lần hủy, trả).

## R4. Giảm giá cả đơn, phụ thu, làm tròn khi tách hóa đơn
- **Chọn**: đơn đặt lưu dòng như hóa đơn (giá, giảm từng dòng, phần giảm cả đơn chia theo dòng). Hóa đơn phần
  tính tiền từng dòng theo tỷ lệ số lượng; **phụ thu (Phụ xe…) nằm cả ở hóa đơn phần đầu tiên**; làm tròn theo
  thiết lập ở mỗi hóa đơn; **hóa đơn phần làm hết đơn đặt nhận phần chênh** để tổng các hóa đơn phần đúng bằng
  tổng đơn đặt.
- **Lý do**: khách thấy tổng không đổi; một chỗ tính (nguyên tắc V).

## R5. Chuyến mới là bảng `runs`, chuyến cũ giữ nguyên
- **Chọn**: `runs` (chuyến xe nhiều phần) + `run_helpers`; `delivery_trips` của 004 chỉ còn cho đơn cũ (FR-317),
  không thêm đơn mới vào. Trang Chờ giao đọc cả hai.
- **Lý do**: `delivery_trips` gắn một đơn (UNIQUE), có bước Tới nơi; đổi tại chỗ phải chuyển dữ liệu đơn đang giao.

## R6. Gom thẻ do máy giữ, không do người bấm
- **Chọn**: mỗi lần chuyển cột / rút khỏi xe, trong cùng giao dịch, máy gộp phần cùng đơn cùng cột chưa lên xe
  (cột Đơn đặt, Soạn hàng). Phần gộp vào giữ dấu "soạn xong" chỉ khi cả hai đều đã soạn xong.
- **Khóa**: mọi việc khóa đơn đặt (`SELECT … FOR UPDATE` trên `bookings`), kiểm `version` thẻ gửi lên (FR-314).

## R7. Trang Chờ giao làm lại một lần
- **Chọn**: viết lại `board` (đọc phần giao, chuyến mới, chuyến cũ) và mẫu `deliveries.html`, giữ cơ chế của
  0.5.0 (khung trượt, `act()`, hỏi lại 5 giây, kéo thả, Enter/Esc). Màu chuyến: 5 cặp biến `--trip-1..5` ở `:root`.

## R8. In
- Chức năng mẫu in chưa có: hóa đơn phần dùng trang in hóa đơn hiện nay, thêm dòng "Đơn đặt BH… · phần n",
  "Đã giao tới nay / Còn lại", "Trả trước đã trừ". Phiếu đơn đặt dùng trang in tạm tính, tiêu đề ĐƠN ĐẶT. Bảng kê
  chuyến: danh sách thẻ trên xe, in từ trình duyệt.
