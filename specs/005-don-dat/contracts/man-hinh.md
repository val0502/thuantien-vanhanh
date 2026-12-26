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
| POST /deliveries/booking/{id}/pay | phiếu thu đơn đặt · /notake (lý do, hoàn) · bớt hàng theo thẻ: POST /deliveries/part/{id}/reduce (`q[line]`, lý do, hoàn) |
| GET /sales/{id}/return | trả hàng đã giao: khung thẻ có một nút cho mỗi hóa đơn phần đã giao, mở phiếu đổi trả 002 (đề xuất 22) |
| GET /print/booking/{id} · /print/run/{id} | phiếu đơn đặt, bảng kê chuyến; hóa đơn phần dùng /sales/{id}/print như hóa đơn |
| GET /products (cột Đang đặt), GET /products/{id}/booked | câu chuyện 7 |

Khi làm (T018, 26/12/2026): thành công trả bảng, đầu `X-Part`, `X-Run` báo thẻ, chuyến để mở lại khung; `parts` gửi dạng `id:version`. Chuyến cũ 0.5.0 mở khung Sửa, Khách không lấy ở GET /deliveries/trip/{trip}/edit, /notake (mẫu cũ /deliveries/{trip}/edit trùng mẫu /deliveries/part/{id}, /deliveries/run/{id}); các POST của chuyến cũ giữ nguyên.
