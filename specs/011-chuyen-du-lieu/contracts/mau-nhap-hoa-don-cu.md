# Mẫu nhập hóa đơn cũ (file .xlsx)

Công cụ `kvhoadon` tạo; trang "Dữ liệu KiotViet" nhận. Dòng 1 của mỗi trang là tiêu đề đúng chữ dưới đây; thứ
tự cột tùy ý. Tiền là số nguyên đồng; số lượng tối đa 3 chữ số lẻ. Thời gian `dd/mm/yyyy hh:mm:ss` (giờ Việt Nam).

## Trang "Hoa don" (bắt buộc)

| Cột | Bắt buộc | Ghi chú |
|-----|----------|---------|
| Mã hóa đơn | có | `HD…` / `HDO…`, đuôi `.NN` cho đơn sửa |
| Thời gian | có | |
| Trạng thái | có | `Hoàn thành` hoặc `Đã hủy` |
| Mã khách | | trống = khách lẻ |
| Người bán | | chữ |
| Bảng giá | | chữ |
| Ghi chú | | |
| Tổng tiền hàng | có | = tổng Thành tiền các dòng |
| Giảm giá | | |
| Thu khác | | |
| Cần trả | có | |
| Tiền mặt | | |
| Chuyển khoản | | đã trả = Tiền mặt + Chuyển khoản |
| Sửa từ | | mã đơn gốc (phải có trong file hoặc đã nhập) |

## Trang "Dong hang" (bắt buộc)

| Cột | Bắt buộc | Ghi chú |
|-----|----------|---------|
| Mã hóa đơn | có | có ở trang Hoa don |
| Mã hàng | có | mã hàng hệ thống, hoặc "mã cũ" của một đơn vị |
| ĐVT | có | tên đơn vị (trống thì đơn vị theo mã) |
| Số lượng | có | > 0 |
| Đơn giá | có | |
| Giảm giá | | trên một đơn vị |
| Thành tiền | có | |
| Ghi chú | | |

## Trang "Phieu chi" (không bắt buộc)

Mã phiếu, Thời gian, Loại, Số tiền, Ghi chú.

## Trang "Tra hang" (không bắt buộc)

Mã phiếu, Thời gian, Mã khách, Mã hàng, ĐVT, Số lượng, Tiền trả khách.

## Trang "Gia von dau ky" (không bắt buộc)

Mã hàng, Giá vốn (đồng trên một đơn vị cơ bản).

## Lỗi (không nhập gì, báo trang + dòng)

Thiếu cột bắt buộc; mã hóa đơn trùng trong file; dòng hàng của mã không có ở Hoa don; mã hàng, mã khách không
có; Tổng tiền hàng khác tổng Thành tiền; trạng thái lạ; thời gian từ ngày chốt trở đi; mã đơn trùng đơn app
(không thể với dạng mã hiện tại, vẫn kiểm); Sửa từ trỏ tới mã không có.
