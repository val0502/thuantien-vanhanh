# Dữ liệu mẫu

File xuất từ KiotViet, dùng để viết tiêu chí nghiệm thu, test và nghiệm thu bản phát hành
(constitution, nguyên tắc III và XI).

Quy tắc: khách chỉ xuất hiện qua **mã khách hàng**. Tên khách, số điện thoại, CCCD, địa chỉ chi
tiết không nằm trong thư mục này. Bản gốc để ở `docs/du-lieu-nhay-cam/` (git bỏ qua).
Số liệu lương được dùng nguyên.

## Đã có

| File | Nội dung | Số dòng | Ghi chú |
| --- | --- | --- | --- |
| `DanhSachSanPham_KV12122026-154332-781.xlsx` | Danh mục hàng hóa: nhóm, mã, ĐVT, quy đổi, thuộc tính, giá bán, giá vốn, tồn, trọng lượng, hàng thành phần | 2.530 | Xuất 12/12/2026. Chỉ có một cột giá bán (không có giá thầu) |
| `DanhSachChiTietHoaDon_KV12122026-154428-680_andanh.xlsx` | Chi tiết hóa đơn 22/7–10/12/2026, mỗi dòng một mặt hàng | 4.309 | Đã ẩn danh, xem bên dưới |

### Ẩn danh file chi tiết hóa đơn

Làm bằng `tools/an_danh_hoa_don.py` ngày 12/12/2026:

- Bỏ 8 cột: Tên khách hàng, Email, Điện thoại, Địa chỉ (Khách hàng), Ngày sinh, Người nhận,
  Điện thoại (Người nhận), Địa chỉ (Người nhận). Giữ **Mã khách hàng**, khu vực, phường/xã.
- Trong các cột ghi chú: số điện thoại → `[SĐT]`; tên khách có danh xưng người
  (a, anh, chị, cô, chú, thầy…) → `[KH:<mã khách>]`. Tên khách là địa điểm
  ("gần xưởng", "chợ Châu Phú") giữ nguyên vì là thông tin giao hàng.
- 537 dòng không có mã khách (khách lẻ).
- Còn có thể sót: tên người không có trong danh sách khách, hoặc viết khác cách lưu
  (vd viết tắt, không dấu). Ai thấy thì sửa tay và báo lại.

## Còn thiếu — anh Dũng bổ sung khi có

| Dữ liệu | Cho yêu cầu | Trạng thái |
| --- | --- | --- |
| Danh sách nhà cung cấp + công nợ NCC | NH-04, PN-11 | Chưa có |
| Lịch sử phiếu nhập hàng | NH-01, NH-02, KH-03 | Chưa có |
| Tồn kho hiện tại (sau kiểm kê) | KH-05, PN-11 | Chưa có — làm ở GĐ0 |
| Sổ quỹ (tiền mặt, ngân hàng) | TC-01 | Chưa có |
| Danh sách trả hàng, đặt hàng | BH-06, BH-07 | Chưa hỏi |
| Danh sách nhân viên, chấm công, bảng lương | NS-01, NS-05 | GĐ2, chưa gấp |

Khi xuất file có tên, số điện thoại người: bỏ bản gốc vào `docs/du-lieu-nhay-cam/`, ẩn danh
rồi mới đưa bản ẩn danh vào đây.
