# Hợp đồng: Mẫu nhập, xuất danh mục (HH-09, FR-024 đến FR-026)

File `.xlsx`. Công cụ chuyển đổi tạo ra, hệ thống xuất ra và nhập vào đúng một mẫu này. Tên trang
và tên cột bằng tiếng Việt vì chủ, quản lý sửa trực tiếp trong Excel. Dòng 1 là tiêu đề; thứ tự cột
không quan trọng (đọc theo tên cột); cột thừa thì bỏ qua và báo trong xem trước.

Số đọc theo giá trị ô (ô kiểu số, hoặc chữ dùng dấu chấm thập phân `0.64`), không theo định dạng
hiển thị. Hệ thống xuất số dạng ô số, không làm tròn.

Mẫu có hai trang: `HangHoa` và `DonViQuyDoi`.

## Nhóm hàng, thương hiệu, đơn vị, tên thuộc tính: tự tạo mới

Anh Dũng chốt 13/12/2026 (tiêu chí 2.9): không có trang khai báo riêng. Tên dùng trong trang hàng mà
hệ thống chưa có thì **tự tạo khi xác nhận**. Nhóm hàng viết cả đường dẫn từ cấp 1 (`SẮT THÉP>>SẮT
HỘP`); cấp nào chưa có thì tạo cấp đó.

- So tên với cái đã có **không phân biệt hoa thường** (`hoa sen` dùng lại thương hiệu `Hoa Sen` đã
  có, không tạo thêm). Tên đơn vị đổi sang viết thường khi đọc (`Cây` thành `cây`).
- Xem trước có phần riêng "Sẽ tạo mới": từng nhóm, thương hiệu, đơn vị, thuộc tính kèm số hàng dùng
  tên đó, để thấy ngay tên gõ sai (vd thương hiệu "Hoa Sem", 1 hàng). Tạo nhầm thì sửa sau trên màn
  hình danh sách (contracts/man-hinh.md, `/lists/{kind}`).

## Trang `HangHoa`: một dòng một hàng

| Cột | Bắt buộc | Ví dụ (`SH-2X4-12`) | Ghi chú |
| --- | --- | --- | --- |
| Mã hàng | ✓ | `SH-2X4-12` | Khóa để so (FR-025) |
| Tên hàng | ✓ | `Sắt hộp chữ nhật mạ kẽm Cường Phát` | |
| Nhóm hàng | ✓ | `SẮT THÉP>>SẮT HỘP` | |
| Thương hiệu | | `DST Cường Phát Sài Gòn` | |
| Đơn vị cơ bản | ✓ | `cây` | |
| Mã vạch | | | |
| Trọng lượng (kg) | | `5.94` | Trống = chưa có |
| Thuộc tính | | `KÍCH THƯỚC:20x40mm\|ĐỘ DÀY:1.2mm\|CHIỀU DÀI:6000mm` | Cách viết như KiotViet |
| Mã nhóm cùng loại | | `SH-13X26-9` | Hàng cùng mã nhóm phải cùng tên, nhóm, thương hiệu |
| Nguyên liệu | | | Mã hàng nguyên liệu, chỉ hàng chế biến |
| Số lượng nguyên liệu | | | Đơn vị cơ bản nguyên liệu cho 1 đơn vị cơ bản hàng này |
| Hàng đặt | | `0` | `1` hoặc `0` |
| Đang kinh doanh | | `1` | `1` hoặc `0`; trống = `1` |
| Hình ảnh | | `https://…jpg` | Nhiều đường dẫn cách nhau dấu phẩy |
| Mô tả | | | Công cụ để trống |
| Mã cũ | | | Mã đã đổi của hàng, cách nhau dấu phẩy |

Ví dụ hàng chế biến `TON-HS-SV-4D` (tiêu chí 1.4): Nguyên liệu `TON-HS-PHANG-4D`, Số lượng nguyên
liệu `1`.

## Trang `DonViQuyDoi`: một dòng một đơn vị quy đổi

| Cột | Bắt buộc | `SH-2X4-12` | `GACH-8080-XO` | `QUE-HAN` |
| --- | --- | --- | --- | --- |
| Mã hàng | ✓ | `SH-2X4-12` | `GACH-8080-XO` | `QUE-HAN` |
| Đơn vị | ✓ | `mét` | `viên` | `cây` |
| Đơn vị lớn | ✓ | `cây` | `viên` | `hộp` |
| N | ✓ | `6` | `0.64` | `140` |
| Mã vạch | | | | |
| Mã cũ | | `SH-2X4-12-MET` | `GACH-8080-XO-VIEN` | `QUE-HAN-CAY` |

Đọc là "1 [Đơn vị lớn] = N [đơn vị còn lại]". "Đơn vị lớn" phải là đơn vị cơ bản của hàng hoặc chính
đơn vị của dòng. Xem trước hiện câu đầy đủ, vd "1 cây = 6 mét".

## Quy tắc nhập (FR-025, FR-026)

0. Mọi mã trong file (Mã hàng, Mã cũ, Mã nhóm cùng loại, Nguyên liệu) được đổi sang **in hoa** khi
   đọc; tên đơn vị (cả cột Đơn vị cơ bản, Đơn vị, Đơn vị lớn) đổi sang **viết thường**. Chỉ khác hoa
   thường thì không tính là sửa.
1. So theo **Mã hàng** với hàng chưa xóa: chưa có → thêm; đã có và có
   trường khác → sửa (liệt kê từng trường, giá trị cũ, mới); giống hết → không đổi.
2. Hàng có trong hệ thống mà không có trong file: giữ nguyên, không ngừng, không xóa (tiêu chí 2.5).
3. Đơn vị quy đổi, thuộc tính, mã cũ của một hàng được so như một phần của hàng đó: file là bản đầy
   đủ của hàng ấy.
4. So giá trị đã đọc (số so như số: `6` và `6.000` là một), không so chữ, để xuất rồi nhập lại báo
   0 thêm, 0 sửa (tiêu chí 2.3).
5. Dòng lỗi và lý do, tối thiểu: thiếu mã; mã trùng trong file; mã trùng mã, mã cũ, mã vạch của hàng
   khác; thiếu tên, nhóm, đơn vị cơ bản; cột Thuộc tính viết sai dạng `TÊN:giá trị|…`; đơn vị
   quy đổi trùng đơn vị cơ bản; N không phải số dương; nguyên liệu không có; nguyên liệu là hàng chế
   biến hoặc chính nó; trùng toàn bộ thuộc tính trong nhóm cùng loại; hàng cùng mã nhóm khác tên,
   nhóm hoặc thương hiệu.
6. Còn dòng lỗi thì không ghi gì, trừ khi người nhập chọn "bỏ qua các dòng lỗi". Một hàng lỗi thì
   các dòng đơn vị quy đổi của nó cũng bị bỏ qua.
7. Ghi trong một giao dịch, cùng nhật ký từng thay đổi (kể cả từng tên tự tạo mới) và một bản ghi
   `import_batches`.

## Xuất (FR-024)

Mọi hàng chưa xóa (cả hàng đã ngừng), đủ 2 trang, sắp theo mã. Tên file
`DanhMucHangHoa_<yyyyMMdd-HHmm>.xlsx`.
