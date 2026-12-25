# Màn hình và đường dẫn (005)

Mọi POST trả HTML (htmx/JS `act()` như 004); gửi `v` = version thẻ/chuyến; lệch → 409 + khung nạp lại.

| Đường dẫn | Việc |
|---|---|
| POST /sell/{draft}/book | Lưu đơn đặt (thay Hoàn thành khi có giao) |
| GET /deliveries | bảng 4 cột (phần giao, chuyến mới, chuyến cũ 004) |
| GET /deliveries/part/{id} | khung thẻ |
| POST /deliveries/part/{id}/move | `to`=order/prep, `q[line]`=số (thiếu = cả thẻ) |
| POST /deliveries/part/{id}/ready · /back · /pickup · /deliver · /short (`q[line]` giao được) · /sign | |
| POST /deliveries/part/{id}/run | `run`=id hoặc `new`, `q[line]` (lên xe một phần) · /unrun |
| POST /deliveries/runs | `parts[]` → chuyến mới · POST /deliveries/run/{id}/add `parts[]` |
| GET /deliveries/run/{id} | khung chuyến · POST …/crew (như assign inline 004) · /go · /back · /break |
| POST /deliveries/booking/{id}/pay | phiếu thu đơn đặt · /reduce (`q[line]`, lý do, hoàn) · /notake |
| GET /deliveries/booking/{id}/return | mở phiếu đổi trả 002 trên hóa đơn phần (đề xuất 22) |
| GET /print/booking/{id} · /print/run/{id} | phiếu đơn đặt, bảng kê chuyến; hóa đơn phần dùng /print/order/{id} |
| GET /products (cột Đang đặt), GET /products/{id}/booked | câu chuyện 7 |
