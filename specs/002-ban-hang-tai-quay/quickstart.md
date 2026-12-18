# Kiểm nhanh: Bán hàng tại quầy

Chạy được khi đã có máy phát triển như 001 (specs/001-danh-muc-hang-hoa/quickstart.md: Go,
PostgreSQL 17, `.env` có `DATABASE_URL`, `TEST_DATABASE_URL`).

## 1. Test tự động

```bash
export PATH="/c/Program Files/Go/bin:$PATH"
set -a; . ./.env; set +a
go run ./cmd/thuantien migrate              # chạy 00012–00015
REQUIRE_BROWSER=1 go test -p 1 ./... -count=1 -timeout 30m
```

Kết quả mong đợi: mọi gói `ok`. Riêng các test nghiệm thu:

| Test | Kiểm |
| --- | --- |
| `go test ./internal/money` | Làm tròn tới đồng, tới 100 đ xuống/lên/gần nhất, chia giảm đơn (R3, R5) |
| `go test ./internal/vietqr` | Chuỗi VietQR, CRC (R9) |
| `go test ./internal/pricing ./internal/catalogfile ./internal/kiotviet -run Gia` | Câu chuyện 1 |
| `go test ./internal/sales -run TestUS` | Câu chuyện 2–4, 6–9 |
| `go test ./internal/sales -run TestSC001 -v` | Lập lại hóa đơn KiotViet mẫu; in số đơn lập được, số đơn thiếu mã hàng, chênh làm tròn |
| `go test ./internal/sales -run TestSC002` | Đơn 28 dòng lưu dưới 1 giây |
| `REQUIRE_BROWSER=1 go test ./internal/web -run TestTrinhDuyet_In` | In A4, A5 ra PDF (câu chuyện 5) |

## 2. Kiểm tay trên máy (anh Dũng)

```bash
go run ./cmd/thuantien serve -addr :8080
```

1. Đăng nhập `chu`. Vào `/settings/sales`: điền tên, địa chỉ, điện thoại cửa hàng; **tên tài khoản
   ngân hàng** (chưa có thì hóa đơn không có QR).
2. Nhập lại danh mục từ file `kvconvert` mới (có cột Giá lẻ). Mở một hàng ở trang Hàng hóa, tab "Giá":
   thấy giá lẻ từng đơn vị; đặt giá sàn cho `SH-3X6-12` 200.000.
3. `/drafts` → Tạo nháp: thêm hàng, in tạm tính (không QR, không mã đơn), sửa lại, rồi Thanh toán. Lập đơn `SH-3X6-12` 22 cây giảm 9.000/cây, `TON-DASV-SLP-3D` 10,3 m giá 85.000, thu
   khác "Phí giao" 50.000, khách đưa tiền mặt. Kiểm tổng, làm tròn, tiền thối, mã `BH000001`.
4. Lập đơn trả 0 đồng → `/sales/debts` thấy đơn; thu thêm một phần → phiếu `TN000001`, còn nợ giảm.
5. In đơn còn nợ (`/sales/{id}/print`): đúng khổ; **quét QR bằng ứng dụng 2 ngân hàng** (SC-003): đúng
   số tài khoản, số tiền còn nợ, nội dung mã đơn. Không chuyển tiền thật, chỉ xem màn hình xác nhận.
6. Đổi `print.paper` sang A5, in lại: có chữ "In lại", vừa khổ A5.
7. Đăng nhập tài khoản nhân viên: bán `SH-3X6-12` giá 199.000 → bị từ chối, lời báo nêu giá sàn. Trả
   hàng, hủy đơn, đổi thiết lập → bị từ chối.
8. Bằng `chu`: trả 5 cây trên đơn ở bước 3 → `TR000001`, tiền trả 1.000.000; hủy một đơn có ghi lý do.
