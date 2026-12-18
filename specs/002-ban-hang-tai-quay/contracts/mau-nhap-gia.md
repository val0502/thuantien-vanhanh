# Hợp đồng: Giá trong mẫu nhập, xuất danh mục và công cụ chuyển KiotViet

Bổ sung specs/001-danh-muc-hang-hoa/contracts/mau-nhap-danh-muc.md và cong-cu-chuyen-doi.md (FR-003).

## Mẫu nhập, xuất (trang `HangHoa`)

Thêm 3 cột, đặt sau "Đơn vị cơ bản"/"N" theo thứ tự ghi:

| Cột | Ở dòng hàng | Ở dòng đơn vị quy đổi | Giá trị |
| --- | --- | --- | --- |
| `Giá lẻ` | giá đơn vị cơ bản | giá đơn vị đó | số nguyên đồng ≥ 0, trống = chưa có giá |
| `Giá sàn` | giá sàn đơn vị cơ bản | giá sàn đơn vị đó | số nguyên ≥ 0, ≤ giá lẻ; trống = không giới hạn |
| `Cho bán dưới giá sàn` | `Có` / trống | bỏ qua (như các ô thông tin hàng ở dòng đơn vị, khác dòng hàng thì báo lỗi) | |

- Đọc được `209000`, `209.000`, `209,000` (bỏ dấu ngăn nghìn); số có phần lẻ đồng: lỗi dòng.
- Giá sàn > giá lẻ: lỗi dòng "Giá sàn 210.000 lớn hơn giá lẻ 209.000".
- File không có ba cột này (file cũ 0.1.0): nhập được, **không đổi giá** đang có (không coi là xóa giá).
- Xem trước liệt kê thay đổi giá như các trường khác: "Giá lẻ (cây): 200.000 → 209.000".
- Xác nhận nhập có thay đổi giá: cần quyền `edit_price` ngoài `edit_catalog`; thiếu thì xem trước báo
  lỗi chung, không nhập gì. Nhật ký như sửa giá tay (data-model.md), kèm `import_batch_id`.
- Xuất rồi nhập lại không sửa gì: 0 thêm, 0 sửa (tiêu chí 1.2).
- File mẫu để điền (`/catalog/template`) có ví dụ giá.

## Công cụ `kvconvert`

- Cột KiotViet "Giá bán" → `Giá lẻ` của đơn vị tương ứng (dòng KiotViet của đơn vị cơ bản → dòng hàng;
  dòng đơn vị quy đổi → dòng đơn vị). Vd `SH-3X6-12` Cây 209.000; `SH-3X6-12-MET` → đơn vị m của
  `SH-3X6-12` giá 41.000.
- Giá bán 0 → ô trống (chưa có giá, research R2). Báo cáo thêm dòng "Đơn vị chưa có giá lẻ: N" và danh
  sách ở trang chi tiết của báo cáo.
- Hàng chế biến từ combo KiotViet: giá theo dòng của chính combo.
- Không chuyển `Giá sàn` (KiotViet không có), không chuyển "Giá vốn".
