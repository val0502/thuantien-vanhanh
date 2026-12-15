# Hợp đồng: Công cụ chuyển đổi KiotViet `kvconvert` (HH-09, FR-019 đến FR-023)

## Cách chạy

```text
kvconvert -in <DanhSachSanPham_KV….xlsx> -fixes data/kiotviet/bang-sua-tay.csv \
          -out <MauNhap.xlsx> -report <BaoCao.xlsx>
```

- Chỉ đọc `-in` và `-fixes`; không sửa file gốc (FR-023). Ghi đè `-out`, `-report` nếu đã có.
- Chạy lại với cùng đầu vào cho ra cùng nội dung (sắp xếp cố định theo mã).
- Mã thoát: `0` xong (kể cả khi có dòng lỗi, đã ghi trong báo cáo); `1` không chạy được (thiếu cột,
  không đọc được file); `2` sai tham số.
- Thiếu cột: dừng, in ra tên từng cột thiếu, không tạo file (tiêu chí 1.8).

## Cột KiotViet cần có

`Loại hàng`, `Nhóm hàng(3 Cấp)`, `Mã hàng`, `Mã vạch`, `Tên hàng`, `Thương hiệu`, `ĐVT`,
`Mã ĐVT Cơ bản`, `Quy đổi`, `Thuộc tính`, `Mã HH Liên quan`, `Hình ảnh (url1,url2...)`,
`Trọng lượng`, `Đang kinh doanh`, `Hàng thành phần`.

Các cột khác bỏ qua: giá, tồn (đặc tả #3, #11), `Mô tả` (có giá vốn, quyết định 12/12/2026), cột
trống.

## Cách chuyển

| KiotViet | Mẫu nhập |
| --- | --- |
| Dòng có `Mã ĐVT Cơ bản` trống | Một dòng trang `HangHoa` |
| Dòng có `Mã ĐVT Cơ bản` = X | Một dòng trang `DonViQuyDoi` của hàng X; `Mã hàng` KiotViet → `Mã cũ`; `Mã vạch` đi theo |
| `Quy đổi` q của dòng đơn vị | "1 [đơn vị này] = q [đơn vị cơ bản]" (Đơn vị lớn = đơn vị này, N = q), trừ khi luật dưới đổi |
| `Loại hàng` = `Combo - đóng gói`, `Hàng thành phần` = `M:n` | Nguyên liệu M, Số lượng nguyên liệu n; nhiều thành phần `M1:n1,M2:n2` thành nhiều nguyên liệu (sửa 15/12/2026) |
| `Mã HH Liên quan` | Mã nhóm cùng loại |
| `Trọng lượng` 0 hoặc trống | Trống |
| `Trọng lượng` của dòng đơn vị quy đổi | Bỏ (tính từ đơn vị cơ bản) |
| Tên nhóm, đơn vị, thương hiệu | Bỏ khoảng trắng đầu cuối, quanh `>>` |

**Luật tự động** (FR-020):

1. Tên đơn vị đổi sang **viết thường** hết; đơn vị chỉ khác hoa thường thành một (31 cách viết còn
   23 đơn vị, tiêu chí 1.5).
2. Mọi mã (Mã hàng, mã dòng đơn vị, Mã HH Liên quan, mã trong Hàng thành phần) đổi sang **in hoa**.
   File mẫu: 20 mã hàng (vd `satD10-vas` → `SATD10-VAS`) và 4 mã nhóm cùng loại.
3. Dòng đơn vị `m` có quy đổi `0.167` của hàng có thuộc tính `CHIỀU DÀI:6000mm` → "1 [đơn vị cơ bản]
   = 6 m" (tiêu chí 1.2; 67 đơn vị trong file mẫu).

Bảng sửa tay áp **sau** luật tự động, nên sửa tay luôn thắng.

## Bảng sửa tay `data/kiotviet/bang-sua-tay.csv` (FR-021)

CSV UTF-8, dấu phẩy, dòng 1 là tiêu đề: `loai,ma,cu,moi,ghi_chu`.

| `loai` | `ma` | `cu` | `moi` | Ý nghĩa |
| --- | --- | --- | --- | --- |
| `gop_don_vi` | (trống) | `m` | `mét` | Mọi chỗ dùng đơn vị `m` đổi thành `mét` (viết tắt gộp vào viết đủ) |
| `doi_don_vi` | `QUE-HAN-CAY` | `cây` | `que` | Đổi tên đơn vị của đúng một dòng KiotViet (theo mã KiotViet). Ví dụ; bảng trong repo không dùng |
| `quy_doi` | `QUE-HAN-CAY` | (trống) | `1 hộp = 140 cây` | Đặt quy đổi cho dòng đơn vị đó, viết như câu đọc |

- `ma` là mã KiotViet (mã hàng hoặc mã dòng đơn vị), không phân biệt hoa thường; `cu`, `moi` của
  đơn vị cũng không phân biệt hoa thường, kết quả viết thường. Để chạy lại trên file xuất mới vẫn áp được
  (tiêu chí 1.7).
- Sửa tay làm một hàng có đơn vị trùng đơn vị cơ bản hoặc hai đơn vị trùng tên thì không áp, giữ như
  trước, ghi lý do.
- Dòng sửa tay không áp được (mã không còn, đơn vị trong câu quy đổi không khớp) thì ghi vào báo cáo,
  không dừng.
- Loại sửa khác thêm sau khi cần, mỗi loại thêm vào bảng này kèm test.

## Báo cáo `-report` (FR-022)

File xlsx, mỗi trang một phần:

| Trang | Nội dung |
| --- | --- |
| `TongHop` | Số dòng đọc; số hàng, hàng chế biến, hàng có đơn vị quy đổi, đơn vị quy đổi, nhóm hàng (và nhóm cấp 1), thương hiệu, mã vạch, nhóm cùng loại. Với file mẫu: 2.356 / 213 / 157 / 174 / 100 (15) / 29 / 122 / 65 |
| `QuyDoi` | Mọi quy đổi: mã hàng, đơn vị, giá trị KiotViet, câu quy đổi mới, cách đổi (giữ / luật 6000mm / sửa tay) |
| `DonVi` | Đơn vị (viết thường) sau khi gộp và sửa tay, các cách viết gốc, số hàng dùng. File mẫu: 23 sau luật tự động, 22 với bảng sửa tay trong repo |
| `DoiMa` | Mã đã đổi sang in hoa: mã KiotViet, mã mới (20 mã hàng, 4 mã nhóm cùng loại với file mẫu) |
| `NghiHangDat` | Hàng có chữ "theo đơn" trong tên (FR-014) |
| `SuaTay` | Từng dòng bảng sửa tay: đã áp vào đâu, hoặc vì sao không áp được |
| `Loi` | Dòng lỗi: số dòng KiotViet, mã, lý do (vd đơn vị quy đổi trỏ mã không có) |
