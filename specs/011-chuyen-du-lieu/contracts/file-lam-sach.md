# File làm sạch cho `kvhoadon` (lam-sach.xlsx)

Nằm ở docs/du-lieu-nhay-cam/ (không vào repo). Em lập từ các file anh đã điền, anh duyệt.

| Trang | Cột | Dùng |
|-------|-----|------|
| Doi ma hang | Mã KiotViet, Mã mới | đổi mã trên dòng hàng (gộp hàng thường, mã đã xóa `{DEL}` → mã tạo lại) |
| Gop khach | Mã khách, Gộp vào | lấy từ cột M của gop-khach-khong-so.xlsx (GIỮ thì bỏ qua) |
| Don dac biet | Mã hóa đơn, Cách xử, Mã khách | đơn khách lẻ còn nợ / trả dư: `GÁN` (kèm mã khách) hoặc `GIỮ` |
| Ma da xoa | Mã KiotViet, Mã tạo lại, Tên, ĐVT, Nhóm | tạo mẫu nhập danh mục (ngừng bán) cho mã đã xóa |

Công cụ báo (trang "Can xu") mọi chỗ chưa có cách xử: mã hàng không có trong danh mục hệ thống (đọc từ file xuất
danh mục của hệ thống, tham số `-catalog`) mà không có ở "Doi ma hang"; mã khách `{DEL}` trên đơn hoàn thành; đơn
khách lẻ còn nợ / trả dư chưa có ở "Don dac biet". Còn chỗ chưa xử thì không ra mẫu nhập (mã thoát 3).
