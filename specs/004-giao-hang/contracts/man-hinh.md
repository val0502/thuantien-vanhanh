# Hợp đồng màn hình, route: Giao hàng

| Route | Quyền | Việc |
| --- | --- | --- |
| `POST /drafts/{id}/shipping` | sell | lưu cách giao và các ô giao của nháp (form, như các ô khác); trả lại ô giao |
| `GET /customers/{id}/addresses` | sell | gợi ý địa chỉ cũ (R5), JSON nhỏ hoặc HTML danh sách |
| `GET /deliveries` | sell | trang Chờ giao (4 cột) |
| `GET /deliveries/board?v=` | sell | 204 nếu chưa đổi, có đổi thì HTML 4 cột + phiên bản mới |
| `GET /deliveries/{trip}` | sell | khung chi tiết chuyến |
| `POST /deliveries/{trip}/step` | sell | `to=prepared|on_road|delivered|arrived`; 409 nếu bước đã đổi (R4); `on_road` thiếu xe, người: 422 kèm khung chi tiết, khối Người đi giao báo thiếu (phần thêm 2) |
| `POST /deliveries/{trip}/undo` | sell | lùi một bước |
| `POST /deliveries/{trip}/move` | sell | kéo thả (phần thêm 2): `from`, `to` cột; luật như `delivery.Move`; 409, 422 như `step` |
| `POST /deliveries/{trip}/assign` | sell | xe, tài xế, phụ[] hoặc người chở, Xe thu; `inline=1` (khối Người đi giao): trả khung chi tiết có "✓ Đã lưu", lỗi 422 trong khối |
| `GET/POST /deliveries/{trip}/edit` | sell | khung Sửa: cách giao (Xe nhà, Xe ngoài, Khách tự lấy), địa chỉ, số, ngày, ghi chú |
| `POST /deliveries/{trip}/carrier-fee` | sell | Xe thu (cả sau khi giao) |
| `POST /deliveries/{trip}/signed` | sell | Đã nhận liên ký |
| `POST /sales/{id}/receipts` | sell | như cũ, thêm `trip` (R7) |
| `GET/POST /settings/vehicles`, `/settings/couriers` | manage_delivery_setup (chủ) | thêm, sửa, ngưng, xóa khi chưa đi chuyến |

**Màn bán hàng**: ô "Giao hàng (F10)" theo bản vẽ 9 tab A; nhãn ô bắt buộc có `*`; ô giờ `disabled`; khung xem
trước có khối "Giao tới"; thiếu địa chỉ hoặc SĐT nhận: khung xem trước không có Hoàn thành, báo đúng câu trong
tiêu chí 1.4.

**Trang Chờ giao**: theo bản vẽ 9 tab B. Phím: Esc đóng khung; bấm thẻ mở chi tiết.

**Mẫu in**: hóa đơn (A4, K80) thêm khối "Giao tới" khi đơn có giao; không có Xe thu, không chữ "phí giao",
"vận chuyển", "cước".
