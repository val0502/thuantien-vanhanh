# Nghiên cứu: Bán hàng tại quầy

**Đặc tả**: [spec.md](spec.md) | **Ngày**: 2026-12-18

Nền tảng (Go, PostgreSQL, htmx, goose, pgx, excelize) giữ như đặc tả 001
(specs/001-danh-muc-hang-hoa/research.md). Ở đây chỉ ghi các quyết định mới của bán hàng.

Số liệu kiểm bằng script ngày 18/12/2026 trên `docs/du-lieu-mau/`:

- File sản phẩm KiotViet: 2.530 dòng (mỗi đơn vị một dòng), **1.035 dòng có "Giá bán" = 0**, không dòng
  nào có giá lẻ phần đồng. Vd `SH-3X6-12` Cây 209.000; đơn vị mét `SH-3X6-12-MET` 41.000;
  `TON-DASV-SLP-3D` m **0** (trên hóa đơn bán 85.000).
- File hóa đơn: cả 1.859 hóa đơn "Bảng giá chung", "Hoàn thành"; không dòng nào giảm theo %.
- Số lượng trên hóa đơn: tối đa 3 chữ số lẻ (vd 1,824 m2). 14 dòng có dạng `8.800000000000001`, là lỗi
  số thực của KiotViet, không phải số lẻ thật.

## R1. Giá: bảng giá có sẵn chỗ cho giá thầu

- **Quyết định**: bảng `price_lists` (đợt này một dòng "Giá lẻ", mã `retail`) và `price_list_items`
  (giá, giá sàn theo hàng + đơn vị + bảng giá), đúng chỗ đã chừa ở
  specs/001-danh-muc-hang-hoa/data-model.md ("Giá theo bảng giá"). Dấu "cho bán dưới giá sàn" là cột
  mới của `products`.
- **Lý do**: khi anh Dũng chốt giá thầu chỉ thêm một dòng `price_lists` và giá của nó; đơn đã lập ghi
  `price_list_id` nên không đổi dữ liệu cũ (FR-005, constitution VI).
- **Đã cân nhắc**: hai cột `retail_price`, `floor_price` trên `product_units`: đơn giản hơn nhưng đơn vị
  cơ bản không có dòng `product_units`, và thêm giá thầu lại phải thêm cột.

## R2. Giá 0 trong file KiotViet là "chưa có giá"

- **Quyết định**: công cụ chuyển KiotViet ghi ô "Giá lẻ" **trống** khi "Giá bán" là 0. Hàng chưa có giá
  lẻ thì thu ngân phải nhập giá bán (tiêu chí 2.9). Báo cáo của công cụ đếm số đơn vị chưa có giá.
- **Lý do**: 1.035/2.530 dòng giá 0 nhưng vẫn bán có giá (vd tôn bán theo mét). Coi 0 là giá thật thì
  hệ thống điền giá 0 và bán dưới giá sàn không ai thấy.
- Anh Dũng đồng ý 18/12/2026. Hàng thật sự bán giá 0 thì chủ nhập giá 0 tay.

## R3. Tiền và làm tròn ở một chỗ

- **Quyết định**: gói mới `internal/money`: tiền là `int64` đồng; `money.Round(x *big.Rat) int64` làm
  tròn tới đồng (nửa lên); `money.RoundTo(x int64, step int64, mode Mode) int64` với `Mode` =
  `down`, `up`, `nearest`; `money.Percent(x int64, pct *big.Rat) int64`; chia giảm đơn theo tỷ lệ
  (`money.Allocate`, R5). Mọi nơi khác gọi vào đây (constitution V).
- Thành tiền dòng = `money.Round(qty × giá bán)`, vd 10,3 × 85.000 = 875.500.
- Khách cần trả = `RoundTo(tổng tiền hàng − giảm đơn + thu khác, bước, kiểu)`; phần làm tròn =
  khách cần trả − số trước làm tròn (âm khi làm tròn xuống), vd 1.284.567 → 1.284.500, ghi −67.
- **Đã cân nhắc**: `NUMERIC` cho tiền: không cần, mọi số tiền là đồng nguyên; số lượng vẫn `NUMERIC` +
  `big.Rat` như 001.

## R4. Số chữ số lẻ của số lượng

- **Thực tế**: đặc tả ghi "theo số chữ số thập phân cho phép của đơn vị (như danh mục)" nhưng danh mục
  0.1.0 **không có** thiết lập đó cho đơn vị.
- **Quyết định (anh Dũng đồng ý 18/12/2026, đặc tả đã sửa)**: mọi đơn vị cho tối đa **3 chữ số lẻ**
  (đủ cho mọi hóa đơn thật, vd 1,824 m2); nhiều hơn thì không lưu được. Không thêm thiết lập theo đơn vị
  (constitution XIII: chỉ thêm khi có nhu cầu thật). Lúc lập lại hóa đơn KiotViet (SC-001), số như
  `8.800000000000001` được làm tròn về 3 chữ số.

## R5. Chia giảm đơn cho từng dòng, giá bán thực

- **Quyết định**: giảm đơn chia cho các dòng theo tỷ lệ thành tiền, phần dư theo cách "dư lớn nhất"
  (largest remainder) để tổng phần chia đúng bằng giảm đơn. Phần chia lưu trên từng dòng
  (`order_discount_share`) lúc lập.
- Bán dưới giá sàn khi `thành tiền − phần chia < giá sàn × số lượng` (so bằng `big.Rat`, không làm
  tròn), tức giá bán thực (FR-020) nhỏ hơn giá sàn.
- Tiền trả hàng một dòng = `money.Round((thành tiền − phần chia) × số lượng trả / số lượng bán)`; trả
  hết dòng thì lấy đúng phần còn lại chưa trả để tổng các lần trả không vượt số đã thu cho dòng đó.
- **Lý do**: lưu phần chia lúc lập thì trả hàng, báo cáo lãi sau này dùng đúng một con số, không tính
  lại.

## R6. Mã chứng từ không trùng, không nhảy số

- **Quyết định**: bảng `doc_counters (prefix, last)`; lấy mã bằng
  `UPDATE doc_counters SET last = last + 1 WHERE prefix = 'BH' RETURNING last` trong cùng giao dịch lưu
  chứng từ. Dòng bị khóa tới hết giao dịch nên hai người lưu cùng lúc không trùng; giao dịch hỏng thì số
  quay lại, không nhảy số. Cột `code` có ràng buộc `UNIQUE`.
- **Đã cân nhắc**: `SEQUENCE` của PostgreSQL: nhảy số khi giao dịch hỏng; không sai nhưng khó giải
  thích khi đối chiếu. Khóa dòng chỉ giữ trong lúc lưu một đơn (vài mili giây), không ảnh hưởng tốc độ
  ở cửa hàng vài máy.

## R7. Còn nợ tính từ chứng từ, khóa đơn khi thu

- **Quyết định**: không lưu cột "còn nợ" sửa tay. View `sale_order_balances` tính
  `còn nợ = khách cần trả − đã trả lúc bán − Σ phiếu thu − Σ tiền trả hàng trừ nợ` (FR-026) cho đơn
  chưa hủy. Lập phiếu thu, phiếu trả, hủy đơn đều `SELECT … FROM sale_orders WHERE id = $1 FOR UPDATE`
  trước khi đọc còn nợ, nên hai người thu cùng lúc không vượt số nợ (FR-027, trường hợp biên).
- **Lý do**: constitution IV (số nợ chỉ đổi qua chứng từ); SC-005 đúng theo định nghĩa. Vài nghìn đơn
  một năm, view đủ nhanh; khi chậm thì thêm cột tổng do chính hàm lập chứng từ cập nhật.

## R8. Thiết lập

- **Quyết định**: gói `internal/settings`, bảng `settings (key, value JSONB, updated_at, updated_by)`.
  Giá trị mặc định viết trong code (FR-030); chưa có dòng thì dùng mặc định. `settings.Sales(ctx, c)`
  đọc tất cả một lần, trả struct có kiểu. `settings.Set` kiểm giá trị, ghi nhật ký (cũ, mới) cùng giao
  dịch. Đơn lưu bản chụp các thiết lập ảnh hưởng con số (bước, kiểu làm tròn); phiếu trả lưu phí %, số
  ngày được trả lúc lập.
- **Đã cân nhắc**: một cột cho mỗi thiết lập: phải migration mỗi khi thêm; JSONB theo khóa đủ đơn giản.

## R9. Mã QR VietQR

- **Quyết định**: tự dựng chuỗi VietQR (chuẩn EMVCo QR thanh toán của NAPAS, gói `internal/vietqr`,
  khoảng 80 dòng): tag 00 "01", 01 "12" (QR động, có số tiền), 38 (GUID `A000000727`, BIN ngân hàng,
  số tài khoản, dịch vụ `QRIBFTTA`), 53 "704", 54 số tiền, 58 "VN", 62/08 nội dung = mã đơn, 63 CRC-16
  CCITT (0xFFFF). Mã BIN lấy theo tên ngân hàng trong thiết lập (danh sách nhỏ trong code; mặc định
  Sacombank 970403, TC-04).
- **Vẽ mã QR**: thư viện **`github.com/skip2/go-qrcode`** (MIT, không phụ thuộc gì thêm, dùng rộng
  rãi). Lấy ma trận điểm (`Bitmap()`) rồi vẽ SVG ngay trong trang in, in nét ở mọi khổ.
  - Lý do thêm thư viện: thư viện chuẩn Go không có bộ mã hóa QR; tự viết (Reed–Solomon, các mặt nạ)
    vài trăm dòng dễ sai.
  - Đã cân nhắc: `rsc.io/qr` (nhỏ, cũ hơn, ít người dùng hơn); ảnh QR từ dịch vụ ngoài `img.vietqr.io`
    (miễn phí nhưng in phải có mạng và gửi mã đơn, số tiền ra ngoài, constitution VIII, X).
- **Kiểm**: test so chuỗi với ví dụ trong tài liệu VietQR và tính lại CRC; quét bằng ứng dụng 2 ngân
  hàng là kiểm tay (SC-003, quickstart).
- Tên tài khoản không có trong tài liệu: thiết lập trống thì phiếu in **không có QR** và in dòng
  "Chưa có thông tin tài khoản để tạo mã QR". Chủ điền trên trang thiết lập.

## R10. Trang in

- **Quyết định**: trang HTML riêng cho in (`/sales/{id}/print`), không có menu; CSS
  `@page { size: A4 | A5; margin: … }` theo thiết lập; bảng dòng hàng `thead` lặp lại khi sang trang,
  dòng không bị cắt đôi (`break-inside: avoid`). Trang tự mở hộp thoại in của trình duyệt
  (`window.print()` trong `static/print.js`; CSP hiện tại không chặn script cùng nguồn).
- **Lý do**: in qua trình duyệt dùng được máy in A4 đang có (PN-06), không cần phần mềm in. Kiểm
  "vừa khổ, không mất dòng" bằng test trình duyệt chromedp in ra PDF (`page.PrintToPDF` với khổ A4,
  A5) rồi đếm trang và tìm chữ.
- **Đã cân nhắc**: tạo PDF ở máy chủ: thêm thư viện, chữ tiếng Việt phải nhúng font; không cần.

## R11. Quyền ở 0.1.0 → 0.2.0

Thêm quyền vào `auth` (đặc tả #2 sẽ gán theo chức vụ; nơi gọi `Can` không đổi):

| Quyền | Việc | Chủ | Nhân viên |
| --- | --- | --- | --- |
| `sell` | Lập đơn, thu tiền, lập phiếu thu, xem đơn, in, danh sách nợ | ✓ | ✓ |
| `edit_price` | Sửa giá lẻ, giá sàn, dấu bán dưới giá sàn (cả qua nhập file) | ✓ | |
| `sell_below_floor` | Lưu đơn có dòng dưới giá sàn khi thiết lập và hàng không cho phép | ✓ | |
| `return_any` | Trả hàng khi thiết lập "chỉ chủ"; trả hàng quá hạn | ✓ | |
| `cancel_sale` | Hủy đơn | ✓ | |
| `admin` (đã có, "Sửa thiết lập") | Đổi thiết lập bán hàng | ✓ | |

Trả hàng: `Can(u, return_any)` hoặc (thiết lập "mọi tài khoản bán hàng" và `Can(u, sell)` và còn hạn).

## R12. Lập lại hóa đơn KiotViet (SC-001)

- **Quyết định**: test nghiệm thu `internal/sales/sc001_test.go`: nhập danh mục mẫu qua `kvconvert` +
  nhập file (như test 001), đọc file hóa đơn bằng excelize, gom theo "Mã hóa đơn", lập đơn bằng chính
  hàm `sales.Create` với tài khoản chủ: giá bán = "Đơn giá", giảm dòng = "Giảm giá" (số tiền trên đơn
  giá), thu khác = "Thu khác", tiền mặt, chuyển khoản như file. Thiết lập làm tròn tới 1 đồng (chốt
  20/12/2026); so tổng tiền hàng, thu khác, khách cần trả, còn nợ (khớp 100%). Hóa đơn có mã hàng không
  còn trong danh mục, hoặc giá bán có số lẻ đồng (KiotViet cho 2,5 đ; phần mềm chỉ nhận đồng nguyên),
  thì đếm và in ra. Giá bán dòng lấy cột "Giá bán" (= đơn giá − giảm), vì hàm lập đơn không nhận cả giá
  bán lẫn giảm.
- Thời gian lưu đơn 28 dòng (SC-002, tiêu chí 2.11) đo trong test riêng.

## Thư viện

| Thư viện | Dùng cho | Lý do |
| --- | --- | --- |
| `github.com/skip2/go-qrcode` | Mã QR VietQR trên hóa đơn | R9. Thư viện duy nhất thêm ở đặc tả này |

Không thêm dịch vụ trả tiền; chi phí chạy không đổi.
