# Nghiên cứu: Giao hàng một chuyến

**R1. Thông tin giao nằm ở đâu.** Quyết định: bảng `deliveries` (một dòng một đơn) thay vì thêm cột vào
`sale_orders`. Lý do: hóa đơn không sửa (constitution IV), còn thông tin giao chủ được sửa có nhật ký (đề xuất
18), Xe thu ghi bổ sung sau. Cân nhắc: cột trên `sale_orders` (gọn hơn nhưng đụng luật không sửa chứng từ).

**R2. Chuyến.** Quyết định: bảng `delivery_trips` có `order_id`, ràng buộc UNIQUE(order_id) ở GĐ1. Lý do: đặc tả
#6 cần nhiều chuyến một đơn; khi đó chỉ bỏ UNIQUE và thêm hàng của chuyến. Bước lưu bằng các cột lúc/ai từng
bước (`prepared_at/by`, `departed_at/by`, `arrived_at/by`, `delivered_at/by`, `signed_at/by`) và cột `step`;
lùi bước xóa cột của bước bị lùi, nhật ký giữ cả lần bấm nhầm (`audit_log`). Cân nhắc: bảng sự kiện riêng (thừa
khi đã có `audit_log`).

**R3. Tự làm mới trang Chờ giao.** Quyết định: `deliveries.js` hỏi `GET /deliveries/board?v=<phiên bản>` mỗi 5
giây; phiên bản là `max(updated_at)` của chuyến và đơn liên quan, trùng thì trả 204. Lý do: đủ 10 giây (FR-210),
không thêm dịch vụ, Cloud Run trả theo yêu cầu nên chi phí không đáng kể (vài nghìn yêu cầu nhỏ/ngày). Cân nhắc:
SSE (giữ kết nối lâu, Cloud Run tính giờ chạy), htmx polling (được, nhưng cần giữ thẻ đang mở chi tiết, viết JS
gọn hơn).

**R4. Hai người bấm cùng bước.** Quyết định: `UPDATE … SET step = $new WHERE id = $1 AND step = $old`; không
dòng nào đổi thì trả `ErrStepChanged`, trang vẽ lại thẻ theo bước mới, không báo lỗi to (trường hợp biên).

**R5. Gợi ý địa chỉ cũ.** Quyết định: `SELECT DISTINCT ON (lower(address), phone) … FROM deliveries JOIN
sale_orders … WHERE customer_id = $1 ORDER BY … created_at DESC LIMIT 8`, cộng địa chỉ trong danh bạ khách nếu
chưa có. Điền sẵn ô giao khi chọn khách = lần giao gần nhất (tiêu chí 1.2).

**R6. Người chở xe ngoài.** Quyết định: chữ gõ tay trên chuyến (`carrier`), gợi ý từ các chuyến cũ (DISTINCT, mới
trước). Không có bảng (quyết định 4).

**R7. Thu tiền từ trang Chờ giao.** Quyết định: dùng lại route lập phiếu thu của đơn (`POST /sales/{id}/receipts`)
với thêm `trip`; `receipts.trip_id` ghi chuyến để biết người giao (quyết định 11). Không đổi luật một phiếu một
đơn.

**R8. Ngày giao.** Quyết định: cột DATE `ship_date`, mặc định ngày bán của nháp (giờ Việt Nam). "Trễ" = ngày giao
trước hôm nay và chưa Đã giao. Không có giờ (quyết định 12).
