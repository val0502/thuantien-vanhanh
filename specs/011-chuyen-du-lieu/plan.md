# Kế hoạch: Chuyển dữ liệu từ KiotViet, nhập trên hệ thống mới, tìm khách theo số

**Nhánh**: `feat/chuyen-du-lieu` · **Đặc tả**: spec.md · Bản 0.12.0

**Duyệt**: anh Dũng duyệt đặc tả 31/12/2026 và nói "ok, làm đi" rồi vắng (kiểm kho): kế hoạch, việc, code làm
tiếp, anh xem lại sau. Không release 0.12.0 khi anh chưa nói "release".

## Tóm tắt

Hóa đơn cũ vào chính bảng `sale_orders` / `sale_lines` (cột `source = 'kiotviet'`), để công nợ, thu nợ, trang
khách, báo cáo (trigger 010) dùng luôn mà không viết lại. Sổ quỹ (view `cash_entries`) bỏ đơn nguồn KiotViet. Công
cụ `kvhoadon` (ngoài hệ thống, như `kvconvert`) đổi file KiotViet + file làm sạch sang **mẫu nhập hóa đơn cũ**; gói
`legacy` kiểm và nhập mẫu đó. Khách: luật số điện thoại ở gói `customers` và ô Khách màn bán hàng.

## Bối cảnh kỹ thuật

Go + PostgreSQL + htmx như cũ. **Không thêm thư viện** (excelize đã có).

## Thiết kế

1. **Migration 00034** (data-model.md):
   - `sale_orders`: `source` ('app' | 'kiotviet'), `seller_name`, `price_list_name`, `edited_from_id`,
     `legacy_import_id`; `seller_id`, `price_list_id` bỏ NOT NULL (đơn app vẫn bắt buộc, CHECK theo `source`);
     CHECK mã: app `^BH[0-9]{6,}$`, kiotviet `^HDO?[0-9]{6,}(\.[0-9]{2})?$`; `sale_orders_paid_check` chỉ cho app
     (đơn cũ trả dư được, spec trường hợp biên).
   - View `cash_entries` tạo lại, mọi nhánh đọc `sale_orders` thêm `o.source = 'app'` (FR-1107). Phiếu thu nợ
     (receipts) của đơn cũ lập trên hệ thống mới vẫn vào quỹ (tiền thật thu sau ngày chốt).
   - Bảng `legacy_imports`, `legacy_diffs`, `legacy_expenses`, `legacy_returns` (data-model.md).
   - `purchases.opening` (nợ đầu kỳ NCC, T7): phiếu không dòng hàng, `goods_total` = số nợ; trả bằng phiếu chi
     như cũ (cách tính nợ `purchaseDebt` không đổi).
   - Thiết lập `cutover.date` (bảng settings sẵn có).
2. **Gói `legacy`** (mới):
   - `Parse(r io.Reader) (*File, []LineError)`: đọc mẫu nhập (contracts/mau-nhap-hoa-don-cu.md), lỗi kèm trang, dòng.
   - `Import(ctx, c, actor, now, f) (*Result, error)`: một giao dịch, khóa `pg_advisory_xact_lock` (hai người nhập
     cùng lúc thì chờ). Kiểm hết trước khi ghi (mã hàng: mã sản phẩm hoặc "mã cũ" của đơn vị; mã khách; ngày < ngày
     chốt; mã trùng đơn app); lỗi thì không ghi gì. Đơn đã có (cùng mã): so trạng thái, đã trả, dòng hàng; khác thì
     ghi `legacy_diffs`, không sửa (T9). Đơn mới: ghi đơn + dòng + thu khác; chép khách lúc nhập; `cost` dòng = giá
     vốn bình quân hiện tại của món (T12, NULL nếu chưa có).
   - **Trừ tồn** (câu chuyện 3): dòng của đơn hoàn thành có `created_at` > lần kiểm kê đầu tiên của món
     (giờ ghi số đếm sớm nhất của dòng phiếu kiểm, cột mới `stock_count_lines.counted_at`; sửa 31/12 theo review:
     sổ kho không có dòng khi đếm khớp, và giờ sổ kho là giờ duyệt. Duyệt cộng đếm − tồn máy lúc đếm nên phiếu chưa
     duyệt cũng tính) thì trừ tồn qua `inventory` như bán thường (move `sale`).
   - Phiếu chi cũ, trả hàng cũ: thêm vào `legacy_expenses`, `legacy_returns` (bỏ qua mã đã có).
   - Giá vốn đầu kỳ (T8): trang "Gia von dau ky" của mẫu: đặt `product_stock.avg_cost` khi đang trống; đã có thì
     ghi vào kết quả "giữ giá vốn đang có" (không ghi đè giá vốn từ phiếu nhập). Kg đi qua mẫu nhập danh mục đang có.
   - `Diffs(ctx, c)`, `Imports(ctx, c)` để xem.
3. **Công cụ `cmd/kvhoadon`**: `-in` file hóa đơn KiotViet, `-returns`, `-cash` (sổ quỹ, lấy phiếu chi),
   `-clean lam-sach.xlsx`, `-catalog` (file xuất danh mục hệ thống), `-out`, `-report`. File làm sạch (contracts/file-lam-sach.md): bảng đổi mã hàng, gộp
   khách, cách xử đơn khách lẻ còn nợ / trả dư, mã đã xóa. Ra báo cáo; còn chỗ chưa xử thì không ra file mẫu
   (mã thoát 3). Không in tên, số khách (chỉ mã). Thêm lệnh phụ ra mẫu nhập danh mục cho 10 mã đã xóa (ngừng bán).
4. **Web**:
   - `GET /legacy` (quyền `admin` "Sửa thiết lập", chỉ Giám đốc có): trang "Dữ liệu
     KiotViet": ngày chốt chuyển, nút nhập file, các lần nhập (thêm bao nhiêu đơn, khớp nợ), danh sách lệch.
     `POST /legacy/import` (multipart), `POST /legacy/cutover`.
   - Sau khi nhập: so nợ từng khách với cột "Nợ hiện tại" của file khách KiotViet nếu chủ gửi kèm (không bắt
     buộc) → bảng khớp / lệch (câu chuyện 2.2).
   - Xem đơn cũ: trang đơn bán sẵn có, nhãn "Nhập từ KiotViet", người bán chữ, "sửa từ / đã sửa thành"; in ra bản
     xem "Hóa đơn cũ KiotViet" (mẫu in hóa đơn, tiêu đề khác, không QR).
   - Danh sách đơn bán, trang khách: đơn cũ hiện như đơn thường kèm nhãn.
   - Nợ đầu kỳ NCC: nút "Nợ đầu kỳ" ở trang nhà cung cấp (chủ), một khoản mỗi NCC.
5. **Khách theo số** (câu chuyện 1):
   - `customers.NormalizePhone(s) (string, error)`: bỏ khoảng trắng, chấm, gạch, ngoặc; `+84`/`84` + 9 số → `0`;
     phải `^0[0-9]{9}$`; có dấu `,`, `/`, `;` hoặc hơn 10 số → lỗi. Lưu dạng đã chuẩn.
   - `Create`: số bắt buộc. `Update`: số trống chỉ được khi khách đang trống số. Trùng số → `DuplicatePhoneError`
     là lỗi chặn (bỏ `ConfirmPhone`). Chống hai người tạo cùng số: `pg_advisory_xact_lock(hashtext(phone))` trong
     giao dịch rồi kiểm (không thêm chỉ mục UNIQUE: dữ liệu thử trên staging có thể trùng, migration sẽ hỏng).
   - Nhập khách KiotViet (003 câu chuyện 6): số sai dạng hoặc trùng (trong file, với khách đang có) → dòng lỗi.
   - `Search`: chữ toàn số (sau chuẩn hóa) khớp đúng một khách thì khách đó đứng đầu.
   - Màn bán hàng: không ai khớp mà ô là số → dòng "Thêm khách mới với số này" mở khung Khách mới có sẵn số. Khách
     không số đang chọn → nhắc "Khách chưa có số – xin số" + ô số (`POST /customers/{id}/phone`).
6. **Quyền**: không thêm quyền. Nhập hóa đơn cũ, ngày chốt, nợ đầu kỳ NCC dùng `admin` ("Sửa thiết lập"); agent
   không có quyền này (API và MCP của đặc tả).

## Kiểm theo hiến pháp

- Đặc tả duyệt 31/12/2026; kế hoạch, việc làm tiếp khi anh vắng (anh cho), ghi ở đầu file này.
- TDD từng việc (tasks.md). Test trình duyệt cho ô Khách (gõ số, thêm mới, nhắc xin số) và trang Dữ liệu KiotViet.
- Repo sạch: test, mẫu, đặc tả chỉ có mã khách, số điện thoại giả `0900…`; file làm sạch thật nằm ở
  docs/du-lieu-nhay-cam/. Giá nhập, kg thật không vào repo.
- Migration mới 00034, không sửa migration cũ.
- Test cũ bị thay vì đặc tả đổi luật (003 quyết định 5 "cho trùng số"): liệt kê trong commit và báo anh.

## Rủi ro

- Đơn cũ vào `sale_orders` đụng nhiều CHECK, trigger (bảo vệ chứng từ, giao hàng, báo cáo): test nhập đủ loại
  đơn thật (ẩn danh) và chạy cả bộ test.
- Đơn sửa `.01` có ngày sau bản gốc; KiotViet hủy bản gốc. Nối `edited_from_id` sau khi cả hai đã ghi.
- File thật 2.143 đơn: nhập một giao dịch phải xong dưới 1 phút trên Neon; đo, chậm thì ghi theo lô 500 đơn.
