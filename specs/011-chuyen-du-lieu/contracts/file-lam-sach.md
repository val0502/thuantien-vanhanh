# File làm sạch cho `kvhoadon` (lam-sach.xlsx)

Nằm ở docs/du-lieu-nhay-cam/ (không vào repo). Em lập từ các file anh đã điền, anh duyệt.

| Trang | Cột | Dùng |
|-------|-----|------|
| Doi ma hang | Mã KiotViet, Mã mới | đổi mã trên dòng hàng (gộp hàng thường, mã đã xóa `{DEL}` → mã tạo lại) |
| Gop khach | Mã khách, Gộp vào | lấy từ cột M của gop-khach-khong-so.xlsx (GIỮ thì bỏ qua) |
| Don dac biet | Mã hóa đơn, Cách xử, Mã khách | đơn khách lẻ còn nợ / trả dư: `GÁN` (kèm mã khách), `GIỮ`, hoặc `CÂN` (đã trả = cần trả, ghi chú số gốc) |
| Ma da xoa | Mã KiotViet, Mã tạo lại, Tên, ĐVT, Nhóm | tạo mẫu nhập danh mục (ngừng bán) cho mã đã xóa |

Công cụ báo (trang "Can xu") mọi chỗ chưa có cách xử: mã hàng không có trong danh mục hệ thống (đọc từ file xuất
danh mục của hệ thống, tham số `-catalog`) mà không có ở "Doi ma hang"; mã khách `{DEL}` trên đơn hoàn thành; đơn
khách lẻ còn nợ / trả dư chưa có ở "Don dac biet". Còn chỗ chưa xử thì không ra mẫu nhập (mã thoát 3).

Bổ sung khi làm (31/12/2026, chạy thử trên file 30/12):

- Trang "Gia von dau ky" (Mã hàng, Giá vốn) không bắt buộc: có thì chép sang mẫu nhập.
- Mã đã xóa có dấu `{DEL}` hoặc `{DEL1}`…; so với trang "Ma da xoa" không kể dấu. Mã đã xóa chưa có cách xử là
  chỗ cần xử.
- Trên KiotViet mỗi đơn vị có mã riêng, nên **mã quyết định đơn vị**: có `-catalog` thì ĐVT của mẫu nhập để trống
  (đơn vị theo mã). ĐVT trong file khác tên đơn vị của mã (file 30/12: 94 mã tôn ghi `m`, danh mục là `mét`) chỉ
  ghi ở trang "Luu y", không chặn.
- Đơn giá, giảm giá trên một đơn vị có số lẻ (giảm theo %) làm tròn tới đồng, chỉ để xem; thành tiền, tổng tiền lấy
  đúng theo file.
- Phiếu chi: dòng sổ quỹ có mã và giá trị âm; loại = "Loại thu chi" bỏ chữ "Phiếu chi"; cùng mã ở hai file sổ quỹ
  lấy một lần. Trả hàng: tiền trả khách của dòng = số lượng × (giá bán − giảm giá).

Lệnh (mã thoát 0 xong, 1 không chạy được, 2 sai tham số, 3 còn chỗ chưa xử):

    go run ./cmd/kvhoadon -in DanhSachChiTietHoaDon_KV….xlsx -cash SoQuy_KV….xlsx -cash SoQuy_KV….xlsx \
      -returns DanhSachChiTietTraHang_KV….xlsx -clean lam-sach.xlsx -catalog DanhMuc.xlsx \
      -out MauNhapHoaDonCu.xlsx -report BaoCao.xlsx -deleted MauNhapMaDaXoa.xlsx \
      -customers DanhSachKhachHang_KV….xlsx -customers-out KhachDeNhap.xlsx

`-customers-out` (tiêu chí 5.3): file khách KiotViet bỏ các khách gộp, nợ hiện tại của họ cộng vào khách được gộp
vào; các ô khác giữ nguyên. Nhập khách bằng file này, so nợ (trang Dữ liệu KiotViet) cũng bằng file này.
