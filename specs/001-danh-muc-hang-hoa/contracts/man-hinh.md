# Hợp đồng: Màn hình và địa chỉ (route) của danh mục

HTML dựng ở máy chủ; htmx gọi cùng các địa chỉ này và nhận lại một mảnh HTML (khi có header
`HX-Request`). Chữ trên giao diện bằng tiếng Việt; đường dẫn bằng tiếng Anh (tên trong code).

Quyền (FR-027, FR-028; kiểm ở máy chủ bằng `auth.Can`, constitution X):

- **Xem**: mọi tài khoản đang làm việc, đã đăng nhập.
- **Sửa DM**: quyền "Sửa danh mục hàng hóa". 0.1.0: chỉ chức vụ chủ.
- **Quản trị**: quyền "Sửa thiết lập" (xem hàng đã xóa, FR-016; ~~khôi phục~~ bỏ ở 0.1.0, sửa 16/12/2026). 0.1.0: chỉ chức vụ chủ.

Không đủ quyền: trả `403` và trang báo "Anh/chị không có quyền …", không ghi gì (tiêu chí 4.8). Chưa
đăng nhập: chuyển về `/login`.

| Phương thức, địa chỉ | Quyền | Việc | Tiêu chí |
| --- | --- | --- | --- |
| `GET /login`, `POST /login`, `POST /logout` | — | Đăng nhập, đăng xuất | |
| `GET /products?q=&category=&brand=&status=&kind=&attr=&added=&from=&to=&page=&size=` | Xem | Danh sách, tìm, lọc (thanh lọc bên trái, sửa 14/12/2026). Chia trang (17/12/2026): `size` = `20`, `50`, `100`, `all` (không ghi thì theo cách bày đã lưu của người đó, chưa lưu thì `20`; T091); `page` từ 1 (mặc định 1, quá trang cuối thì ra trang cuối); dòng nhóm cùng loại tính 1 dòng; giá trị khác thì `400`. Đổi lọc, tìm thì gửi không kèm `page`. `category`, `brand`, `kind`, `attr` lặp được (tick nhiều; `category` lặp được từ 17/12/2026, mỗi nhóm gồm nhóm con, các nhóm là "hoặc"). `status`: `active` (mặc định), `discontinued`, `all`, `deleted` (chỉ Quản trị). `kind`: `made_to_order`, `processed`. `attr`: `<mã thuộc tính>:<giá trị>`. `added`: `today`, `7d`, `30d`, `range` (dùng `from`, `to` dạng YYYY-MM-DD, gồm cả ngày cuối). `part=filters` (kèm `HX-Request`): chỉ trả thanh lọc, nạp lại khi danh mục đổi. `part=ids` (T093): trả JSON mảng mã số (`id`) mọi hàng khớp bộ lọc và ô tìm, không chia trang, cho "Chọn cả M hàng đang lọc" | 3.1–3.3, 3.12–3.14, 5.1, thanh lọc 1–8 |
| `GET /products/{id}/row` | Xem | Mảnh `<tr>` chi tiết có tab, mở ngay dưới dòng hàng (sửa 14/12/2026) | 3.11 |
| `GET /families/{id}/rows?status=` | Xem | Mảnh các dòng hàng của nhóm cùng loại, khi xổ dòng nhóm hoặc bấm "Xem cả n" | 3.8, 3.9 |
| `GET /images/{key}/{size}.jpg` | Xem | Ảnh hàng, `size` = `s` (nhỏ) hoặc `l` (lớn), cùng dạng link ghi trong file xuất; chưa đăng nhập bị từ chối | 4.10 |
| `POST /products/{id}/images`, `POST /products/{id}/images/{key}/delete` | Sửa DM | Thêm ảnh tải lên (JPEG, PNG, WebP ≤ 10 MB), bỏ ảnh | 4.10 |
| `GET /products/new`, `POST /products` | Sửa DM | Thêm hàng; `?family={id}` để thêm vào nhóm cùng loại (điền sẵn tên, nhóm, thương hiệu) | 4.1–4.6 |
| `GET /products/{id}/edit`, `POST /products/{id}` | Sửa DM | Sửa hàng, đơn vị quy đổi, thuộc tính, công thức chế biến | 4.2, 4.7 |
| `GET /products/new?kind=`, `POST /products/new/form`, `POST /products/{id}/form` | Sửa DM | Form theo loại hàng: `kind` = `normal` (mặc định), `processed`, `made_to_order`; hai địa chỉ POST `/form` chỉ vẽ lại form với loại mới (ô Loại hàng), giữ chữ đã gõ, không ghi gì | 4.12, 4.13 |
| `GET /products/materials?q=&exclude=` | Sửa DM | Gợi ý nguyên liệu cho ô tìm ở form hàng chế biến (tiêu chí 4.17): tối đa 10 hàng khớp, bỏ ~~hàng chế biến,~~ hàng đã xóa, hàng `exclude` và các hàng đang dùng `exclude` làm nguyên liệu (trực tiếp hoặc qua nhiều bước; sửa 15/12/2026) | 4.17 |
| `POST /products/new/images`, `POST /products/new/images/remove` | Sửa DM | Ô ảnh của form thêm (tiêu chí 4.16): tải lên (nhiều tệp, trường `image`) cất vào kho ảnh, trả lại ô ảnh có các ô ẩn `image` (khóa:rộng:cao) thuộc form thêm; bỏ ảnh trả lại ô ảnh thiếu ảnh đó. Chưa ghi vào hàng nào; lưu form thì gắn | 4.16 |
| `POST /products/{id}/discontinue` | Sửa DM | Ngừng kinh doanh; hàng là nguyên liệu của hàng chế biến còn kinh doanh thì trả trang cảnh báo, gửi lại kèm `confirm=1` mới ngừng | 5.1, 5.6 |
| `POST /products/{id}/reactivate` | Sửa DM | Cho kinh doanh lại | 5.1 |
| `POST /products/{id}/code` | Sửa DM | Đổi mã | 5.2 |
| `POST /products/{id}/delete` | Sửa DM | Xóa mềm; có chứng từ hoặc là nguyên liệu thì từ chối, nói lý do | 5.4–5.6 |
| `POST /products/bulk/discontinue`, `POST /products/bulk/delete` | Sửa DM | Ngừng, xóa nhiều hàng đã chọn (T095, thêm 17/12/2026). `id` lặp (mã số hàng, ít nhất 1). Không có `confirm=1`: trả mảnh hỏi lại cho popup, không đổi gì: số hàng sẽ làm; hàng bị từ chối kèm lý do (xóa: có chứng từ, là nguyên liệu; cả hai: hàng không còn, đã xóa; ngừng: đã ngừng thì bỏ qua); ngừng hàng là nguyên liệu của hàng chế biến còn kinh doanh thì liệt kê các hàng đó như cảnh báo khi ngừng từng hàng (vẫn ngừng). Có `confirm=1`: làm từng hàng theo đúng luật từng hàng, mỗi hàng một giao dịch và một dòng nhật ký như làm từng hàng (kiểm lại lúc làm); xong gửi `HX-Trigger: catalog-changed` kèm lời báo kết quả (đã làm bao nhiêu, hàng nào không làm được). Mã số sai, không có `id` thì `400`; không có quyền thì `403` | bảng hàng 8, 9 |
| `GET /products/deleted` | Quản trị | Hàng đã xóa, ai xóa, lúc nào (chuyển sang `/products?status=deleted`; chỉ xem, có lịch sử) | 5.4 |
| ~~`POST /products/{id}/restore`~~ | ~~Quản trị~~ | ~~Khôi phục~~. Sửa 16/12/2026: bỏ ở 0.1.0, khôi phục tính ở bản sau | |
| `GET /products/{id}/history` | Xem | Nhật ký của hàng | 4.7, 5.3 |
| `GET /families/{id}`, `POST /families/{id}` | Xem / Sửa DM | Nhóm cùng loại: xem; sửa tên, nhóm, thương hiệu chung | 3.4 |
| `GET /catalog/export?id=&q=&category=&brand=&status=&kind=&attr=&added=&from=&to=`, `POST /catalog/export` | Xem | Xuất danh mục ra file theo mẫu. POST nhận cùng tham số trong thân (chọn nhiều hàng thì địa chỉ quá dài; review T094). Sửa 17/12/2026 (T094): có `id` (lặp, mã số hàng) thì chỉ các hàng đó, bỏ qua tham số lọc; không có `id` mà có tham số lọc (như `GET /products`, `page`, `size` bỏ qua) thì mọi hàng khớp bộ lọc và ô tìm; không có gì thì cả danh mục như cũ (trừ hàng đã xóa). Hàng đã xóa không bao giờ xuất. Giá trị sai thì `400` | 2.3, bảng hàng 7 |
| `GET /catalog/template` | Sửa DM | Tải file mẫu để điền, có ví dụ (sửa 14/12/2026) | 2.10 |
| `GET /catalog/import`, `POST /catalog/import` | Sửa DM | Tải file lên → trang xem trước | 2.1, 2.4, 2.6 |
| `POST /catalog/import/{batch}/confirm` | Sửa DM | Xác nhận (kèm `skip_errors=1` nếu chọn bỏ qua dòng lỗi) | 2.1, 2.6–2.8 |
| `POST /catalog/import/{batch}/cancel` | Sửa DM | Hủy | 2.7 |
| `POST /prefs/products` | Xem | Lưu cách bày bảng hàng của người đang đăng nhập (data-model `user_list_prefs`; T091). `col` lặp lại theo thứ tự hiện, mỗi giá trị `<khóa>` hoặc `<khóa>:<độ rộng px>` (50–800), gửi kèm `cols=1` để thay cả danh sách cột (không có `col` nào là chỉ còn cột Mã hàng); `size` = `20`, `50`, `100`, `all`; `reset=1` về cột mặc định (giữ số dòng một trang). Khóa cột lạ, cột trùng, độ rộng ngoài khoảng, cỡ trang khác thì `400`, không ghi gì. Trả `204` | Bảng danh sách 4, 6 |
| `GET /lists/{kind}`, `POST /lists/{kind}`, `POST /lists/{kind}/{id}` | Xem / Sửa DM | Danh sách chung: `categories`, `brands`, `units`, `attributes`; thêm, đổi tên | FR-030 |

Menu (sửa 14/12/2026): chỉ hiện trang đã làm xong. Mục `/lists/categories` tên "Nhóm, thương hiệu,
đơn vị". "Nhập file" là nút trên trang danh sách hàng, không ở menu.

Menu (sửa 16/12/2026, docs/tai-lieu-chot/giao-dien.md): nhóm **Hàng hóa ▾** gồm `/products` "Danh mục
hàng hóa", `/lists/categories` "Nhóm, thương hiệu, đơn vị", `/products/deleted` "Hàng đã xóa" (Sửa
thiết lập). **⚙ Thiết lập**: `/admin/login-log` "Nhật ký đăng nhập" (Sửa thiết lập). **Tài khoản ▾**:
`POST /logout` "Đăng xuất". Chế độ thử menu (`UI_DEMO_MENU=1`): `GET /demo/{trang}` (Xem) là trang ảo;
không bật thì 404.

## Popup (sửa 14/12/2026)

- Nhập file (`/catalog/import`), Thêm hàng (`/products/new`), Sửa hàng (`/products/{id}/edit`) mở
  trong popup trên trang danh sách: gọi kèm `HX-Request` thì trả mảnh cho popup; mở thẳng địa chỉ thì
  trả trang đủ như cũ.
- Gửi form có lỗi: trả lại mảnh form, mã `422`, lỗi ở từng ô, giữ chữ đã gõ. Thành công: header
  `HX-Trigger: catalog-changed` (popup đóng, bảng tải lại); mở thẳng thì chuyển trang như cũ.
- Bấm ra ngoài popup không đóng; ✕, nút Hủy, phím Esc đóng.

## Ô tìm hàng

- `GET /products?q=…` với `hx-trigger="input changed delay:200ms"`, trả mảnh bảng kết quả.
- Mã gõ chữ thường hay in hoa đều tìm ra (`satd10-vas` ra hàng có mã cũ `SATD10-VAS`). Mã luôn hiện
  in hoa, đơn vị luôn hiện viết thường. Ô nhập mã trên form thêm, sửa, đổi mã tự đổi sang in hoa khi
  lưu.
- Thứ tự kết quả theo FR-004 (độ khớp, rồi theo mã).
- Kết quả trùng mã cũ hiện ghi chú, vd "mã cũ của đơn vị mét" (tiêu chí 3.2), "mã cũ" (tiêu chí 5.2).
- Hàng đặt hiện nhãn "hàng đặt" (tiêu chí 4.6); hàng chế biến hiện nhãn "chế biến".
