# Hợp đồng: Mẫu nhập, xuất danh mục (HH-09, FR-024 đến FR-026)

File `.xlsx`. Công cụ chuyển đổi tạo ra, hệ thống xuất ra và nhập vào đúng một mẫu này. Các cột giá
(giá lẻ, giá sàn, dấu cho bán dưới giá sàn) thêm ở đặc tả bán hàng: xem
specs/002-ban-hang-tai-quay/contracts/mau-nhap-gia.md. Tên cột
bằng tiếng Việt vì chủ, quản lý sửa trực tiếp trong Excel. Dòng 1 là tiêu đề; thứ tự cột không quan
trọng (đọc theo tên cột); cột thừa thì bỏ qua và báo trong xem trước.

**Một trang** (sửa 14/12/2026, anh Dũng): file có đúng một trang, tên trang không quan trọng (hệ thống
ghi tên `HangHoa`). File có từ 2 trang trở lên thì báo lỗi "File mẫu chỉ có 1 trang; xóa các trang
khác rồi nhập lại", không đọc tiếp.

**Dấu `*` ở tên cột** đánh dấu cột bắt buộc (`Mã hàng*`). Khi đọc, bỏ dấu `*` và khoảng trắng ở cuối
tên cột, nên xóa dấu `*` vẫn đọc được. Thiếu hẳn một cột bắt buộc thì báo tên cột thiếu. Ô bắt buộc
để trống thì báo lỗi theo dòng.

Số đọc theo giá trị ô (ô kiểu số, hoặc chữ dùng dấu chấm thập phân `0.64`), không theo định dạng
hiển thị. Hệ thống xuất số dạng ô số, không làm tròn.

## Dòng hàng và dòng đơn vị

- **Dòng đầu tiên** của một Mã hàng là dòng thông tin hàng.
- **Mỗi đơn vị quy đổi là một dòng** cùng Mã hàng (nên đặt ngay dưới dòng hàng), điền các cột đơn vị:
  Đơn vị, Đơn vị lớn, N, và nếu có Mã vạch đơn vị, Mã cũ đơn vị. Dòng thông tin hàng cũng được ghi
  luôn một đơn vị quy đổi.
- Ở dòng đơn vị, các cột thông tin hàng **để trống hoặc ghi y hệt dòng đầu** (chép nguyên dòng trong
  Excel vẫn được). Ô nào khác dòng đầu thì lỗi, vd "dòng 8: Tên hàng khác dòng 7 cùng mã SH-2X4-12".
- Dòng sau cùng mã mà không có Đơn vị thì lỗi "mã SH-2X4-12 trùng trong file (dòng 7, 8)".
- Hệ thống xuất: dòng hàng không ghi đơn vị quy đổi; mỗi đơn vị một dòng ngay dưới, chỉ ghi Mã hàng
  và các cột đơn vị.
- **Nhiều nguyên liệu** (sửa 15/12/2026): dòng hàng ghi được một nguyên liệu; mỗi nguyên liệu nữa là
  một dòng cùng Mã hàng, ghi Nguyên liệu và Số lượng nguyên liệu (dòng đơn vị cũng ghi kèm được). Dòng
  sau cùng mã mà không có Đơn vị **và** không có Nguyên liệu thì lỗi trùng mã như trên. Một nguyên liệu
  ghi hai lần cho một hàng thì lỗi. Hệ thống xuất: nguyên liệu đầu (theo mã) ở dòng hàng, mỗi nguyên
  liệu còn lại một dòng sau các dòng đơn vị, chỉ ghi Mã hàng và hai cột nguyên liệu. Dòng sau chép y hệt
  nguyên liệu của dòng hàng, hoặc để trống Nguyên liệu mà chép đúng Số lượng của dòng hàng, thì không
  tính là nguyên liệu thêm (review 15/12/2026).

## Nhóm hàng, thương hiệu, đơn vị, tên thuộc tính: tự tạo mới

Anh Dũng chốt 13/12/2026 (tiêu chí 2.9): không có trang khai báo riêng. Tên dùng trong trang hàng mà
hệ thống chưa có thì **tự tạo khi xác nhận**. Nhóm hàng viết cả đường dẫn từ cấp 1 (`SẮT THÉP>>SẮT
HỘP`); cấp nào chưa có thì tạo cấp đó.

- So tên với cái đã có **không phân biệt hoa thường** (`hoa sen` dùng lại thương hiệu `Hoa Sen` đã
  có, không tạo thêm). Tên đơn vị đổi sang viết thường khi đọc (`Cây` thành `cây`).
- Xem trước có phần riêng "Sẽ tạo mới": từng nhóm, thương hiệu, đơn vị, thuộc tính kèm số hàng dùng
  tên đó, để thấy ngay tên gõ sai (vd thương hiệu "Hoa Sem", 1 hàng). Tạo nhầm thì sửa sau trên màn
  hình danh sách (contracts/man-hinh.md, `/lists/{kind}`).

## Cột thông tin hàng

| Cột | Bắt buộc | Ví dụ (`SH-2X4-12`) | Ghi chú |
| --- | --- | --- | --- |
| Mã hàng | ✓ | `SH-2X4-12` | Khóa để so (FR-025); có ở mọi dòng, cả dòng đơn vị |
| Tên hàng | ✓ | `Sắt hộp chữ nhật mạ kẽm Cường Phát` | |
| Nhóm hàng | ✓ | `SẮT THÉP>>SẮT HỘP` | |
| Thương hiệu | | `DST Cường Phát Sài Gòn` | |
| Đơn vị cơ bản | ✓ | `cây` | |
| Mã vạch | | | |
| Trọng lượng (kg) | | `5.94` | Trống = chưa có |
| Thuộc tính | | `KÍCH THƯỚC:20x40mm\|ĐỘ DÀY:1.2mm\|CHIỀU DÀI:6000mm` | Cách viết như KiotViet |
| Mã nhóm cùng loại | | `SH-13X26-9` | Hàng cùng mã nhóm phải cùng tên, nhóm, thương hiệu |
| Nguyên liệu | | | Mã hàng nguyên liệu, chỉ hàng chế biến; nhiều nguyên liệu thì mỗi cái một dòng (xem trên) |
| Số lượng nguyên liệu | | | Đơn vị cơ bản nguyên liệu cho 1 đơn vị cơ bản hàng này |
| Hàng đặt | | `0` | `1` hoặc `0` |
| Đang kinh doanh | | `1` | `1` hoặc `0`; trống = `1` |
| Hình ảnh | | `https://…jpg` | Nhiều đường dẫn cách nhau dấu phẩy. Link ngoài được chép về kho ảnh khi nhập; link không tải được là cảnh báo, hàng vẫn nhập và giữ ảnh đang có. Ô trống: không đổi ảnh của hàng. File xuất ghi link ảnh trong hệ thống (`…/images/<khóa>/l.jpg`), nhập lại thì nhận ra ảnh đã có (sửa 14/12/2026, FR-038) |
| Mô tả | | | Công cụ để trống |
| Mã cũ | | | Mã đã đổi của hàng, cách nhau dấu phẩy |

Ví dụ hàng chế biến `TON-HS-SV-4D` (tiêu chí 1.4): Nguyên liệu `TON-HS-PHANG-4D`, Số lượng nguyên
liệu `1`.

## Cột đơn vị quy đổi

| Cột | Bắt buộc | `SH-2X4-12` | `GACH-8080-XO` | `QUE-HAN` |
| --- | --- | --- | --- | --- |
| Đơn vị | ✓ ở dòng đơn vị | `mét` | `viên` | `cây` |
| Đơn vị lớn | ✓ ở dòng đơn vị | `cây` | `viên` | `hộp` |
| N | ✓ ở dòng đơn vị | `6` | `0.64` | `140` |
| Mã vạch đơn vị | | | | |
| Mã cũ đơn vị | | `SH-2X4-12-MET` | `GACH-8080-XO-VIEN` | `QUE-HAN-CAY` |

Ba cột Đơn vị, Đơn vị lớn, N không đánh dấu `*` vì hàng không có đơn vị quy đổi để trống; dòng đã
ghi một trong ba cột thì phải ghi đủ ba. Mã vạch, Mã cũ của đơn vị ở cột riêng để không lẫn với mã
vạch, mã cũ của hàng khi chép nguyên dòng.

Đọc là "1 [Đơn vị lớn] = N [đơn vị còn lại]". "Đơn vị lớn" phải là đơn vị cơ bản của hàng hoặc chính
đơn vị của dòng. Xem trước hiện câu đầy đủ, vd "1 cây = 6 mét".

## Quy tắc nhập (FR-025, FR-026)

0. Mọi mã trong file (Mã hàng, Mã cũ, Mã nhóm cùng loại, Nguyên liệu) được đổi sang **in hoa** khi
   đọc; tên đơn vị (cả cột Đơn vị cơ bản, Đơn vị, Đơn vị lớn) đổi sang **viết thường**. Chỉ khác hoa
   thường thì không tính là sửa.
1. So theo **Mã hàng** với hàng chưa xóa: chưa có → thêm; đã có và có
   trường khác → sửa (liệt kê từng trường, giá trị cũ, mới); giống hết → không đổi.
2. Hàng có trong hệ thống mà không có trong file: giữ nguyên, không ngừng, không xóa (tiêu chí 2.5).
3. Đơn vị quy đổi, thuộc tính, mã cũ, nguyên liệu của một hàng được so như một phần của hàng đó: file là bản đầy
   đủ của hàng ấy.
4. So giá trị đã đọc (số so như số: `6` và `6.000` là một), không so chữ, để xuất rồi nhập lại báo
   0 thêm, 0 sửa (tiêu chí 2.3).
5. Dòng lỗi và lý do, tối thiểu: thiếu mã; mã trùng trong file; mã trùng mã, mã cũ, mã vạch của hàng
   khác; thiếu tên, nhóm, đơn vị cơ bản; cột Thuộc tính viết sai dạng `TÊN:giá trị|…`; đơn vị
   quy đổi trùng đơn vị cơ bản; N không phải số dương; nguyên liệu không có; ~~nguyên liệu là hàng chế
   biến hoặc chính nó~~ nguyên liệu là chính nó hoặc tạo vòng (xét cả hàng trong file và hàng đã có);
   một nguyên liệu ghi hai lần cho một hàng; trùng toàn bộ thuộc tính trong nhóm cùng loại; hàng cùng mã nhóm khác tên,
   nhóm hoặc thương hiệu.
6. Còn dòng lỗi thì không ghi gì, trừ khi người nhập chọn "bỏ qua các dòng lỗi". Một hàng lỗi (lỗi ở
   dòng hàng hoặc ở bất kỳ dòng đơn vị nào của nó) thì bỏ qua cả hàng cùng mọi dòng đơn vị của nó.
7. Ghi trong một giao dịch, cùng nhật ký từng thay đổi (kể cả từng tên tự tạo mới) và một bản ghi
   `import_batches`.

## Xuất (FR-024)

Mọi hàng chưa xóa (cả hàng đã ngừng), một trang, sắp theo mã, dòng đơn vị ngay dưới dòng hàng. Tiêu
đề cột bắt buộc có dấu `*`. Tên file `DanhMucHangHoa_<yyyyMMdd-HHmm>.xlsx`.

## File mẫu để điền (`GET /catalog/template`, sửa 14/12/2026)

Nút "Tải file mẫu" ở trang Nhập file. File `MauNhapDanhMuc.xlsx` đúng mẫu trên (một trang, dấu `*`),
có sẵn các dòng ví dụ, mã bắt đầu `VD-`, mỗi trường hợp một hàng. Người dùng tải về, xóa dòng ví dụ,
điền hàng của mình. Nhập nguyên file mẫu thì 0 dòng lỗi.

| Trường hợp | Mã | Có gì |
| --- | --- | --- |
| Hàng thường | `VD-CAT-CHAM-4` | Cát chấm 4, nhóm, đơn vị cơ bản `m3`, không thương hiệu |
| Có thương hiệu, mã vạch, trọng lượng, hình, mô tả | `VD-XM-HT-PCB40` | Xi măng, `bao`, 50 kg |
| Nhiều đơn vị, mã cũ đơn vị | `VD-SH-2X4-12` | `cây`; dòng dưới `mét` (1 cây = 6 mét, Mã cũ đơn vị) |
| Hai đơn vị, đơn vị lớn hơn đơn vị cơ bản | `VD-QUE-HAN` | `hộp`; dòng `cây` (Đơn vị lớn `hộp`: 1 hộp = 140 cây), dòng `thùng` (Đơn vị lớn `thùng`: 1 thùng = 10 hộp) |
| Đơn vị có mã vạch riêng, N lẻ | `VD-GACH-8080` | `m2`; dòng `thùng` (1 thùng = 1.92 m2) có Mã vạch đơn vị |
| Nhóm cùng loại (3 hàng) | `VD-TON-HS-3D`, `VD-TON-HS-4D`, `VD-TON-HS-5D` | Cùng Mã nhóm cùng loại `VD-TON-HS`, cùng tên, khác Thuộc tính ĐỘ DÀY |
| Hàng chế biến | `VD-TON-HS-4D-SV` | Nguyên liệu `VD-TON-HS-4D`, Số lượng 1 |
| Hàng chế biến 2 nguyên liệu, nguyên liệu là hàng chế biến | `VD-TON-HS-4D-MANG` | Dòng hàng: Nguyên liệu `VD-TON-HS-4D-SV`, Số lượng 0.5; dòng dưới: Nguyên liệu `VD-TON-HS-3D`, Số lượng 0.2 |
| Hàng đặt | `VD-CUA-SAT` | Hàng đặt `1` |
| Ngừng kinh doanh, có mã cũ | `VD-SON-CU` | Đang kinh doanh `0`, Mã cũ `VD-SON-CU-OLD` |

