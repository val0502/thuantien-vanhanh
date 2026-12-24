# Nghiên cứu, quyết định thiết kế: Khách hàng, thầu, thanh toán có bước xem trước

Đặc tả: [spec.md](spec.md). Không thêm thư viện mới: đọc file Excel dùng `excelize` (đã có từ 001), QR dùng
`go-qrcode` (đã có từ 002).

## R1. Khách và thầu chung một bảng

- **Chọn**: bảng `customers`, cột `is_contractor`. Hai trang Khách hàng, Thầu là hai cách lọc cùng bảng.
- **Vì sao**: đặc tả, "Cách lưu": thầu đứng ra kêu đồ thì chọn chính thầu làm khách của đơn; một người
  một mã, một số nợ.
- **Đã cân nhắc**: hai bảng (phải nhập một người hai lần, nợ tách đôi).

## R2. Cấp mã KH

- **Chọn**: bộ đếm `doc_counters` dòng `KH`, như mã BH/TN/TR (002 research R6): khóa dòng đếm trong giao
  dịch nên hai thu ngân tạo khách cùng lúc không trùng mã (trường hợp biên). Nhập file (câu chuyện 6) đặt
  bộ đếm bằng số lớn nhất trong các mã dạng `KH` + chữ số (tiêu chí 6.5); mã khác dạng không tính.
- **Ràng buộc mã**: `UNIQUE`, không trống, không khoảng trắng; không ép dạng `KH` + 6 số vì 2 khách cũ dùng
  số điện thoại làm mã (tiêu chí 6.4). Mã không đổi sau khi tạo (FR-101): không có hàm sửa mã.
- **Đã cân nhắc**: `max(code) + 1` lúc tạo (hai người cùng lúc ra cùng số, phải thử lại).

## R3. Tìm khách

- **Chọn**: một câu SQL trên `customers`: mã chứa chữ gõ (không phân biệt hoa thường), hoặc
  `vn_fold(name)` chứa từng từ đã gõ (hàm từ 00023, như tìm đơn), hoặc cột `phone_digits` (sinh từ
  `phone`, chỉ giữ chữ số) chứa chữ số đã gõ khi chữ gõ có từ 3 chữ số. Tối đa 20 kết quả; mua gần nhất
  trước, chưa mua thì mới tạo trước.
- **Tốc độ**: 542 khách hôm nay; đặc tả đòi dưới 300 ms khi có hàng nghìn khách. Đo 24/12/2026 với 5.000
  khách, 20.000 đơn (máy phát triển): bỏ dấu tên lúc tìm mất 160 ms, nên tên đã bỏ dấu lưu sẵn ở cột sinh
  `name_fold`; tìm chia hai bước (lọc, xếp lấy mã số; rồi chỉ tính nợ cho 20 khách đã chọn). Kết quả 3–22
  ms. Không cần chỉ mục trigram.
- **Tìm tên theo đầu từ** (quyết khi làm): mỗi từ gõ phải là đầu một từ trong tên. Gõ "chu nha a" không ra
  "Chủ nhà B" (nếu tìm "chứa" thì "nha" chứa chữ "a" nên ra cả hai).

## R4. Đơn giữ thông tin khách lúc bán

- **Chọn**: `sale_orders` thêm `customer_code`, `customer_name`, `customer_phone`, `customer_address` chép
  lúc thanh toán (FR-103, câu chuyện 7.2), và `contractor_id`. Khóa ngoại `customer_id` (cột chừa sẵn từ
  00014) thêm ở migration này. Không chép tên thầu: thầu không in (quyết định 13); trang Thầu đọc tên
  hiện tại.
- **Nháp**: `sale_drafts` thêm `customer_id`, `contractor_id` (không chép tên: nháp hiện thông tin hiện tại).

## R5. Bước xem trước (câu chuyện 3)

- **Chọn**: `POST /drafts/{id}/preview` (tiền mặt, chuyển khoản) trả khung xem trước. Máy chủ:
  1. Giữ mã: nháp chưa có `reserved_code` thì lấy mã BH mới và ghi vào nháp, **giao dịch riêng, commit
     ngay**. Hủy rồi xem lại dùng đúng mã đó (tiêu chí 3.3). Nháp bị xóa, hết hạn: mã mất theo (3.7).
  2. Tính thử: chạy đúng đường thanh toán (`Pay`) trong một giao dịch rồi **quay lui**, như
     `PreviewReturn` (002). Số trên khung là số `Pay` sẽ lưu, kể cả lỗi giá sàn, hàng ngừng kinh doanh.
  3. Trả kèm `revision` của nháp lúc xem.
- **Hoàn thành**: `POST /drafts/{id}/pay` gửi thêm `revision`. Nháp đã đổi (revision khác) thì không lưu,
  trả 409 kèm khung xem trước vẽ lại theo số mới, lời báo "Nháp vừa đổi, xem lại" (tiêu chí 3.8).
- **revision**: `sale_drafts.revision` tăng 1 ở mọi lần sửa nháp (hàm khóa nháp chung `lockDraft` của 002
  đã là chỗ mọi lần sửa đi qua). Không dùng `updated_at` vì hai lần sửa trong cùng mili giây giống nhau.
- **`Pay` gọi trực tiếp không có revision** (test cũ, sau này agent soạn nháp): vẫn thanh toán được, không
  kiểm revision. Màn hình luôn gửi revision.
- **Đã cân nhắc**: giữ mã lúc tạo nháp (mọi nháp bỏ dở đều làm thủng dãy số); không giữ mã (khung xem
  trước không có mã để làm nội dung chuyển khoản, tiêu chí 3.2).

## R6. Khách lẻ không được nợ: chặn ở đâu

- **Chọn**: chặn ở `Pay` và khung xem trước (mọi hóa đơn người dùng lập đều đi qua nháp → `Pay`). Không
  chặn trong `Create` và không thêm ràng buộc ở cơ sở dữ liệu.
- **Vì sao**: nhập hóa đơn cũ (đặc tả #11) sẽ đi qua `Create`, mà KiotViet có 3 đơn khách lẻ còn nợ (đặc tả,
  dữ liệu thật). Chặn ở cơ sở dữ liệu thì không nhập được 3 đơn đó. Cách xử 3 đơn đó quyết ở đặc tả #11.
- **Cần anh Dũng biết**: SC-103 ("không có đơn khách lẻ còn nợ") đúng cho mọi đơn lập trên hệ thống mới;
  đơn cũ nhập về có thể có ngoại lệ tới khi đặc tả #11 quyết.

## R7. Thu nợ theo khách (câu chuyện 4)

- **Chọn**: `sales.AddCustomerReceipt`: một giao dịch, khóa các đơn còn nợ của khách `FOR UPDATE` theo thứ
  tự lập (cũ trước), chia số tiền vào từng đơn (tick đơn thì chỉ các đơn đã tick), mỗi đơn được trừ một
  phiếu `TN` qua đúng hàm ghi phiếu thu của 002. Một phiếu lỗi thì không phiếu nào được lưu.
- Dòng "Sẽ trừ: BH… X · BH… Y" tính bằng hàm thuần `PlanCustomerReceipt` (cùng hàm `AddCustomerReceipt`
  dùng), nên khung hiện đúng cách chia sẽ lưu.

## R8. Ô Thầu tự điền

- **Chọn**: máy chủ điền khi đổi khách của nháp (`SetDraftCustomer`): thầu của hóa đơn chưa hủy gần nhất
  của khách đó (trống nếu đơn đó không có thầu, hoặc khách chưa có đơn). Trả kèm mã đơn đó để màn hình ghi
  "Tự điền theo đơn gần nhất BH…; sửa được". Sửa ô Thầu sau đó không bị điền đè, tới khi đổi khách.
- **Vì sao ở máy chủ**: agent soạn nháp sau này (QT-09) có cùng luật, không phải viết lại ở JS.
- Thầu trùng khách của đơn: từ chối ở máy chủ, "Thầu trùng khách của đơn" (trường hợp biên). Đổi khách
  thành chính thầu đang ghi: thầu điền lại theo luật trên, nên không bao giờ trùng.

## R9. Quyền

- **Chọn**: tạo, sửa khách: `sell` (nhân viên được, quyết định 6, 10). Xóa khách, nhập file khách: quyền
  mới `manage_customers`, chỉ chủ (8.2, 8.3, 6.6). Thêm một hằng trong `auth/can.go`; vai trò nhân viên
  không có quyền này.

## R10. Nhật ký khách

- **Chọn**: `audit_log` như danh mục: `entity_type = 'customer'` (migration mở ràng buộc CHECK như 00015),
  tạo và xóa chép cả bản ghi, sửa ghi từng trường (tên, điện thoại, địa chỉ, là thầu) cũ → mới (FR-107).
  Khung chi tiết khách có mục Nhật ký đọc từ bảng này.

## R11. Nhập file khách KiotViet (câu chuyện 6)

- **Chọn**: `kiotviet.ReadCustomers(r io.Reader) ([]CustomerRow, error)` đọc theo tên cột (file thật
  23/12/2026: 34 cột, xem docs/du-lieu-mau/README.md), `customers.Import` kiểm hết rồi ghi tất cả trong một
  giao dịch hoặc không ghi gì (như nhập danh mục 001). Trang nhập: `GET/POST /customers/import`, chỉ chủ.
- Test dùng bản ẩn danh trong docs/du-lieu-mau/ (542 khách, 2 mã dạng `KHX…`).
- Ngày chốt nạp thật: anh Dũng làm sạch danh sách trước; chưa nạp lên staging.

## R12. API và MCP (QT-09)

- **Chọn**: đợt này chưa mở API, MCP. Theo thứ tự đã chốt (bộ nhớ dự án, QT-09): làm nền tài khoản agent,
  khóa, MCP sau phần phân quyền và tài khoản nhân viên. Đợt này giữ các hàm đọc, ghi trong gói `customers`
  và `sales` tách khỏi trang web để API dùng lại sau, đúng mục "API và MCP" của đặc tả.
