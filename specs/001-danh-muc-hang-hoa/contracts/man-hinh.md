# Hợp đồng: Màn hình và địa chỉ (route) của danh mục

HTML dựng ở máy chủ; htmx gọi cùng các địa chỉ này và nhận lại một mảnh HTML (khi có header
`HX-Request`). Chữ trên giao diện bằng tiếng Việt; đường dẫn bằng tiếng Anh (tên trong code).

Quyền (FR-027, FR-028; kiểm ở máy chủ bằng `auth.Can`, constitution X):

- **Xem**: mọi tài khoản đang làm việc, đã đăng nhập.
- **Sửa DM**: quyền "Sửa danh mục hàng hóa". 0.1.0: chỉ chức vụ chủ.
- **Quản trị**: quyền "Sửa thiết lập" (xem, khôi phục hàng đã xóa, FR-016). 0.1.0: chỉ chức vụ chủ.

Không đủ quyền: trả `403` và trang báo "Anh/chị không có quyền …", không ghi gì (tiêu chí 4.8). Chưa
đăng nhập: chuyển về `/login`.

| Phương thức, địa chỉ | Quyền | Việc | Tiêu chí |
| --- | --- | --- | --- |
| `GET /login`, `POST /login`, `POST /logout` | — | Đăng nhập, đăng xuất | |
| `GET /products?q=&category=&brand=&status=` | Xem | Danh sách, tìm, lọc. `status`: `active` (mặc định), `discontinued`, `made_to_order`, `processed`, `all` | 3.1–3.3, 5.1 |
| `GET /products/{id}` | Xem | Chi tiết: đơn vị và câu quy đổi, trọng lượng từng đơn vị, thuộc tính, hàng cùng loại, nguyên liệu hoặc các hàng chế biến dùng nó, mã cũ | 3.4, 3.5 |
| `GET /products/new`, `POST /products` | Sửa DM | Thêm hàng; `?family={id}` để thêm vào nhóm cùng loại (điền sẵn tên, nhóm, thương hiệu) | 4.1–4.6 |
| `GET /products/{id}/edit`, `POST /products/{id}` | Sửa DM | Sửa hàng, đơn vị quy đổi, thuộc tính, công thức chế biến | 4.2, 4.7 |
| `POST /products/{id}/discontinue` | Sửa DM | Ngừng kinh doanh; hàng là nguyên liệu của hàng chế biến còn kinh doanh thì trả trang cảnh báo, gửi lại kèm `confirm=1` mới ngừng | 5.1, 5.6 |
| `POST /products/{id}/reactivate` | Sửa DM | Cho kinh doanh lại | 5.1 |
| `POST /products/{id}/code` | Sửa DM | Đổi mã | 5.2 |
| `POST /products/{id}/delete` | Sửa DM | Xóa mềm; có chứng từ hoặc là nguyên liệu thì từ chối, nói lý do | 5.4–5.6 |
| `GET /products/deleted` | Quản trị | Hàng đã xóa, ai xóa, lúc nào | 5.4 |
| `POST /products/{id}/restore` | Quản trị | Khôi phục; mã đã bị dùng thì đòi mã mới (trường `new_code`) | 5.4, 5.7 |
| `GET /products/{id}/history` | Xem | Nhật ký của hàng | 4.7, 5.3 |
| `GET /families/{id}`, `POST /families/{id}` | Xem / Sửa DM | Nhóm cùng loại: xem; sửa tên, nhóm, thương hiệu chung | 3.4 |
| `GET /catalog/export` | Xem | Xuất danh mục ra file theo mẫu | 2.3 |
| `GET /catalog/template` | Sửa DM | Tải file mẫu để điền, có ví dụ (sửa 14/12/2026) | 2.10 |
| `GET /catalog/import`, `POST /catalog/import` | Sửa DM | Tải file lên → trang xem trước | 2.1, 2.4, 2.6 |
| `POST /catalog/import/{batch}/confirm` | Sửa DM | Xác nhận (kèm `skip_errors=1` nếu chọn bỏ qua dòng lỗi) | 2.1, 2.6–2.8 |
| `POST /catalog/import/{batch}/cancel` | Sửa DM | Hủy | 2.7 |
| `GET /lists/{kind}`, `POST /lists/{kind}`, `POST /lists/{kind}/{id}` | Xem / Sửa DM | Danh sách chung: `categories`, `brands`, `units`, `attributes`; thêm, đổi tên | FR-030 |

Menu (sửa 14/12/2026): chỉ hiện trang đã làm xong. Mục `/lists/categories` tên "Nhóm, thương hiệu,
đơn vị".

## Ô tìm hàng

- `GET /products?q=…` với `hx-trigger="input changed delay:200ms"`, trả mảnh bảng kết quả.
- Mã gõ chữ thường hay in hoa đều tìm ra (`satd10-vas` ra hàng có mã cũ `SATD10-VAS`). Mã luôn hiện
  in hoa, đơn vị luôn hiện viết thường. Ô nhập mã trên form thêm, sửa, đổi mã tự đổi sang in hoa khi
  lưu.
- Thứ tự kết quả theo FR-004 (độ khớp, rồi theo mã).
- Kết quả trùng mã cũ hiện ghi chú, vd "mã cũ của đơn vị mét" (tiêu chí 3.2), "mã cũ" (tiêu chí 5.2).
- Hàng đặt hiện nhãn "hàng đặt" (tiêu chí 4.6); hàng chế biến hiện nhãn "chế biến".
