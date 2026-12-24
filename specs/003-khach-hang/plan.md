# Kế hoạch thực hiện: Khách hàng, thầu, thanh toán có bước xem trước

**Nhánh**: `feat/khach-hang` (tách từ `feat/ban-hang`, chưa có trên main tới khi 0.2.0 release) | **Ngày**:
2026-12-23 | **Đặc tả**: [spec.md](spec.md) (duyệt 23/12/2026)

**Mã yêu cầu**: KHG-01, BH-03, TC-02, TC-03 | **Bản**: 0.3.0

**Trạng thái**: Đã duyệt (anh Dũng, 24/12/2026, cùng tasks.md; đồng ý đổi test cũ theo mục "Điểm cần anh Dũng biết" 2)

## Tóm tắt

1. **Danh bạ** `customers` (khách và thầu chung bảng, dấu "là thầu"), mã `KH` cấp bằng bộ đếm, tìm theo mã,
   tên không dấu, số điện thoại; tạo ngay ở màn hình bán hàng; sửa có nhật ký; chủ xóa khách chưa có đơn.
2. **Màn hình bán hàng**: ô Khách (F4), ô Thầu tự điền theo đơn gần nhất; tên tab theo khách.
3. **Thanh toán có bước xem trước**: F9 mở khung hóa đơn xem trước (giữ mã BH, QR, tính thử bằng đúng đường
   thanh toán rồi quay lui); Hoàn thành gửi `revision`, nháp đổi giữa chừng thì vẽ lại. Bỏ luật 11.32.
   Khách lẻ không được nợ.
4. **Trang Khách hàng, Thầu**; thu nợ theo khách (cũ trước, mỗi đơn một phiếu TN); trang Đơn hàng hiện
   cột, ô Khách; hóa đơn in dòng khách từ bản chép lúc bán.
5. **Nhập file khách KiotViet** một lần (chủ), giữ mã cũ, đặt bộ đếm KH.

## Bối cảnh kỹ thuật

**Ngôn ngữ, phiên bản**: Go 1.27 (như 0.2.0)

**Thư viện chính**: không thêm thư viện. Excel: `excelize` (001); QR: `go-qrcode` (002)

**Lưu trữ**: PostgreSQL 17; migration `00024_customers.sql` (data-model.md)

**Kiểm thử**: `go test -p 1`, PostgreSQL thật (`testkit.Tx`), chromedp cho màn hình bán hàng, trang
Khách hàng; file mẫu `docs/du-lieu-mau/DanhSachKhachHang_KV23122026-150325-473_andanh.xlsx` (542 khách).
Cả bộ chạy trên GitHub (máy ít RAM)

**Nền tảng chạy**: như 0.2.0 (Cloud Run + Neon; staging)

**Loại dự án**: ứng dụng web một khối, HTML dựng ở máy chủ + JS trơn (sell.js, orders.js)

**Mục tiêu hiệu năng**: tìm khách dưới 300 ms với 5.000 khách (trường hợp biên); chọn khách cũ dưới 5 giây
(SC-101); bán tiền mặt bằng bàn phím chậm hơn 0.2.0 không quá 1 giây (SC-102: thêm một lần gửi xem trước)

**Ràng buộc**: chứng từ không sửa; hóa đơn giữ thông tin khách lúc bán; mỗi phiếu thu một đơn (FR-027 của
002); quyền kiểm ở máy chủ; chi phí chạy không đổi

**Quy mô**: 542 khách, thêm vài khách mỗi ngày; 15–20 đơn/ngày

## Kiểm theo constitution

*Cổng trước Phase 0, kiểm lại sau Phase 1.* Kết quả: **Qua**, một điểm cần anh Dũng biết (R6).

| # | Nguyên tắc | Kế hoạch đáp ứng |
| --- | --- | --- |
| I | Đặc tả là gốc | Đặc tả duyệt 23/12/2026 (`681843a`, `fad43ce`); đổi luật 11.32 của 002 nằm trong đặc tả 003 (3.9) |
| II | TDD | Mỗi tiêu chí có test `TestKH<câu chuyện>_<tiêu chí>_…` hoặc `TestTrinhDuyet_Khach…`, viết và chạy đỏ trước |
| III | Số liệu thật | Mã khách thật (`KH000019` 75 đơn, `KH000540` mã lớn nhất, 2 mã khác dạng) từ bản ẩn danh; nhập cả file 542 khách trong test |
| IV | Toàn vẹn | Tạo, sửa, xóa khách cùng nhật ký trong một giao dịch; thu nợ theo khách: mọi phiếu TN một giao dịch; khóa ngoại chặn xóa khách có đơn |
| V | Tiền | Chia tiền thu nợ bằng số nguyên đồng, không làm tròn (trừ đúng số còn nợ từng đơn) |
| VI | Mở rộng | `customers` là chỗ gắn công trình, địa chỉ giao (5b), bảng giá theo khách (sau); đơn có `contractor_id` |
| VII | Thu ngân trước | F4, Enter, Esc; khung xem trước mở bằng F9, Hoàn thành bằng Enter/F9 (SC-102 đo bằng test trình duyệt) |
| VIII | Mất mạng | Ô Khách, ô Thầu lưu qua hàng đợi lưu nháp của sell.js như các ô khác; không mở xem trước khi nháp chưa lưu xong (như 0.2.0) |
| IX | Đơn giản | Không thư viện, dịch vụ mới; một bảng cho khách và thầu (R1) |
| X | Bảo mật | Quyền mới `manage_customers` (R9); test gửi thẳng yêu cầu của nhân viên vào route xóa, nhập file; không đưa tên, số điện thoại thật vào repo |
| XI | Phát hành nhỏ | 0.3.0, sau 0.2.0 |
| XII | Luật từ tài liệu chốt | Luật khách lấy từ quyết định trong đặc tả (anh Dũng 23/12/2026) |
| XIII | Cấu hình được | Không có số cấu hình mới (giới hạn độ dài là luật dữ liệu, như 002) |

## Điểm cần anh Dũng biết khi duyệt

1. **Khách lẻ không được nợ** chặn ở bước thanh toán nháp (mọi hóa đơn lập trên hệ thống mới), không chặn ở
   cơ sở dữ liệu: nhập hóa đơn cũ (đặc tả #11) có 3 đơn khách lẻ còn nợ của KiotViet; cách xử 3 đơn đó quyết
   ở #11 (research R6).
2. **Test cũ phải đổi theo đặc tả đã duyệt** (cần anh đồng ý: đây là đổi theo luật mới, không phải sửa cho
   qua):
   - Các test bán qua màn hình bằng F9 (luật 11.32 hai lần F9) đổi sang khung xem trước, bán nợ thì chọn
     khách: `browser_sell_pay_test.go`, `browser_sell_keys_test.go`, `browser_sell_line_test.go` và các test
     trình duyệt khác thanh toán bằng F9.
   - Test thanh toán nháp còn nợ mà không có khách (`drafts_test.go`, `sell_routes_test.go`,
     `permission_sales_test.go`, `acceptance_us10_test.go`, `pay_concurrency_test.go`…): thêm một khách vào
     nháp trước khi thanh toán. Test lập đơn bằng `sales.Create` không đổi (R6).
   - Test trang Đơn hàng kiểm ô, cột Khách đang ẩn (9.12): đổi thành hiện.
   Mỗi nhóm test đổi một commit riêng, ghi lý do, trước code.
3. **API, MCP** chưa làm ở đợt này; theo thứ tự đã chốt làm sau phần phân quyền (research R12).

## Chọn ngày bán (câu chuyện 9, thêm 24/12/2026)

- `sale_orders.created_at` giữ nghĩa "lúc bán": đơn thường = lúc hoàn thành, đơn lùi ngày = 23:59 ngày đã chọn.
  Nhờ vậy danh sách đơn, nợ theo khách, hạn trả hàng, phiếu thu lúc bán không phải sửa chỗ đọc. Thêm cột
  `entered_at` (lúc nhập thật); đơn lùi ngày = ngày của `created_at` khác ngày của `entered_at`.
- Nháp giữ `sale_date` đã chọn; `Pay` kiểm giới hạn (`sales.backdate_days`) lúc hoàn thành theo giờ máy chủ.
- Không thêm thư viện.

## Cấu trúc

### Tài liệu

```text
specs/003-khach-hang/
├── spec.md
├── plan.md              # file này
├── research.md          # R1–R12
├── data-model.md
├── quickstart.md
├── contracts/man-hinh.md
└── tasks.md
```

### Mã nguồn (thêm, sửa)

```text
internal/
├── customers/      # MỚI: Customer, Create, Update, Delete, Search, List, Get (kèm nợ), History, Import
├── sales/          # nháp: SetDraftCustomer, SetDraftContractor, PreviewPay; Pay nhận Revision, dùng
│                   # reserved_code; thu nợ theo khách (PlanCustomerReceipt, AddCustomerReceipt);
│                   # SearchDocs lọc theo khách
├── kiotviet/       # ReadCustomers (file danh sách khách)
├── auth/can.go     # PermManageCustomers
├── audit/          # EntityType Customer
├── db/migrations/  # 00024_customers.sql
└── web/            # customers.go, sell_customer.go, sell_preview.go; templates customers.html,
                    # customer_detail.html, customer_new.html, sell_preview.html; sell.js (ô Khách,
                    # ô Thầu, khung xem trước); menu.go; mẫu in
```

**Quyết định cấu trúc**: gói `customers` không gọi `sales` (đọc nợ bằng SQL trên view
`sale_order_balances`); `sales` gọi `customers` để đọc, kiểm khách, thầu. Không vòng import.

## Theo dõi độ phức tạp

Không có chỗ lệch constitution.
