# Kiểm nhanh: Khách hàng, thầu, xem trước thanh toán

## Chuẩn bị

- Máy phát triển như 0.2.0 (.env, PostgreSQL cục bộ, docs/noi-bo đã chép vào worktree).
- `go run ./cmd/thuantien serve`, đăng nhập tài khoản chủ và một tài khoản nhân viên.

## Kịch bản

1. **Danh bạ** (câu chuyện 1): Bán hàng → F4 → gõ "chu nha a" → "+ Khách mới" → lưu. Mã cấp `KH000001` (cơ sở
   dữ liệu trống) hoặc số tiếp theo. Tạo khách thứ hai cùng số điện thoại: máy nhắc mã khách đã có, vẫn lưu.
2. **Thầu tự điền** (2.5): tạo người "là thầu", bán một đơn cho khách A ghi thầu đó. Mở nháp mới, chọn khách A:
   ô Thầu tự điền, có dòng "Tự điền theo đơn gần nhất BH…".
3. **Xem trước** (câu chuyện 3): thêm hàng, F9: khung xem trước có mã BH sắp dùng. Esc, F9 lại: cùng mã.
   Gõ chuyển khoản: QR theo số tiền đó. Enter: hóa đơn mang đúng mã.
4. **Khách lẻ không nợ** (3.6): nháp không khách, tiền trống, F9: khung không có Hoàn thành, báo khách lẻ.
5. **Đổi giữa chừng** (3.8): mở khung xem trước ở máy 1; máy 2 mở cùng nháp, sửa số lượng; máy 1 Enter: báo
   "Nháp vừa đổi, xem lại", khung vẽ số mới.
6. **Thu nợ theo khách** (câu chuyện 4): khách có 2 đơn nợ; trang Khách hàng → khách → thu số tiền lớn hơn
   nợ đơn cũ: "Sẽ trừ" ghi hai đơn; lưu ra 2 phiếu TN.
7. **In** (câu chuyện 7): in hóa đơn có khách; sửa số điện thoại khách; in lại: vẫn số cũ.
8. **Nhập file** (câu chuyện 6): tài khoản chủ, Khách hàng → Nhập từ KiotViet → chọn bản ẩn danh trong
   docs/du-lieu-mau/: 542 khách; tạo khách mới ra `KH000541`. Nhập lại cùng file: báo mã trùng, không ghi gì.
   Tài khoản nhân viên: không thấy nút, gửi thẳng thì 403.

## Test tự động

- Gói: `go test -p 1 ./internal/customers ./internal/sales ./internal/kiotviet -count=1`
- Trình duyệt: `go test ./internal/web -run 'TestTrinhDuyet_Khach|TestTrinhDuyet_BanHang_XemTruoc' -count=1`
- Cả bộ: đẩy nhánh thử rồi `gh workflow run test.yml --ref <nhánh>` (khoảng 50 phút).
