# Kiểm nhanh: Giao hàng

Chuẩn bị: như 003 (`.env` có `DATABASE_URL` thử; `go run ./cmd/server`); chủ tạo 1 xe, 2 người đi giao ở
Thiết lập.

1. Bán tại quầy như cũ: ô Giao hàng ghi "Khách lấy", không phải đụng tới.
2. Chọn `KH000019`, F10, Xe nhà: địa chỉ, SĐT điền sẵn; xóa SĐT, F9: không có Hoàn thành, báo thiếu. Nhập lại,
   "+ Phụ xe" 50.000, Hoàn thành; hóa đơn in có khối "Giao tới", ngày giao hôm nay.
3. Trang Chờ giao (máy khác mở sẵn): thẻ hiện trong 10 giây ở Chờ soạn. Đã soạn → Xe đi (mở Gán người, chọn
   xe, tài xế, phụ) → Giao xong; Lùi một bước rồi bấm lại; nhật ký có đủ.
4. Đơn Xe ngoài, để trống Xe thu; giao xong thẻ có nhãn "chưa ghi xe thu"; ghi Xe thu, nhãn mất; hóa đơn in lại
   không có Xe thu.
5. Đơn có nợ: Thu tiền ở khung chi tiết, phiếu thu ghi người giao.
6. Trang Đơn hàng: lọc Có giao, lọc theo người đi giao trong tháng.

Test: `go test -p 1 ./internal/delivery ./internal/sales -run 'GH'`; trình duyệt
`go test ./internal/web -run 'TestTrinhDuyet_GiaoHang'`; cả bộ trên GitHub (`gh workflow run test.yml --ref feat/giao-hang`).
