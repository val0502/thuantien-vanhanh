# Kiểm nhanh 005

1. `go test -p 1 -short ./internal/booking/... ./internal/sales/... ./internal/delivery/...` xanh.
2. Chạy máy chủ, bán KH000012: 60 m tôn, 20 cây sắt, 15 bao xi măng, Xe nhà, trả trước 2.000.000 → Lưu đơn đặt.
3. Chờ giao: tách 40 m tôn sang Soạn hàng, Soạn xong, Lên xe mới, chọn xe + tài xế, Xe đi → hóa đơn BH……-1.
4. Giao thiếu 30/40 → BH……-1 hủy, BH……-2 (30 m), 10 m về Đơn đặt; nợ = tiền -2 − 2.000.000 (không âm).
5. Lùi chuyến khi chưa giao: hóa đơn phần hủy, trả trước còn nguyên.
6. Cả bộ (có trình duyệt) chạy trên GitHub: `gh workflow run test.yml --ref feat/don-dat`.
