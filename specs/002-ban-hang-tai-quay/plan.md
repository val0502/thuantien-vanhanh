# Kế hoạch thực hiện: Bán hàng tại quầy (phần tính năng, máy chủ)

**Nhánh**: `feat/ban-hang` | **Ngày**: 2026-12-18 | **Đặc tả**: [spec.md](spec.md) (duyệt 18/12/2026)

**Mã yêu cầu**: BH-01, BH-02, BH-07, BH-09, BH-12 (mẫu mặc định), TC-02, HH-05 (giá tay, giá lẻ), HH-13
| **Bản**: 0.2.0

**Trạng thái**: Đã duyệt (anh Dũng, 18/12/2026, cùng tasks.md)

## Tóm tắt

Thêm phần máy chủ của bán hàng tại quầy trên nền 0.1.0:

1. **Giá**: giá lẻ, giá sàn theo từng đơn vị, dấu "cho bán dưới giá sàn"; nhập từ KiotViet, nhập xuất
   qua mẫu danh mục, sửa tay (chỉ chủ), có nhật ký.
2. **Đơn nháp → hóa đơn** (câu chuyện 10, thêm 18/12/2026): soạn nháp ở máy chủ, in phiếu tạm tính,
   thanh toán thành hóa đơn. **Đơn bán**: nhiều đơn vị, số lượng lẻ, giảm dòng, giảm đơn, thu khác, làm tròn theo thiết
   lập, mã `BH`, chép mọi giá trị lúc lập; luật giá sàn.
3. **Tiền**: tiền mặt, chuyển khoản, hỗn hợp, tiền thối; bán nợ, danh sách đơn còn nợ, phiếu thu `TN`.
4. **Trả hàng** (`TR`), đổi hàng, **hủy đơn**; **thiết lập** bán hàng; **in** hóa đơn, phiếu trả A4/A5
   có QR VietQR.

Giao diện bán hàng làm ở đợt riêng. Đợt này chỉ có trang tạm (biểu mẫu trơn) và trang in.

Nháp là bảng riêng (`sale_drafts`, data-model.md), sửa tự do, không phải chứng từ; thanh toán gọi đúng
một hàm lưu hóa đơn (`sales.Create`) nên mọi luật tiền, giá sàn, chép giá trị lúc lập chỉ viết một lần.
Thanh toán khóa nháp `FOR UPDATE` và `sale_drafts.order_id` duy nhất nên bấm hai lần chỉ ra một hóa đơn.

## Bối cảnh kỹ thuật

**Ngôn ngữ, phiên bản**: Go 1.27 (như 0.1.0)

**Thư viện chính**: như 0.1.0; thêm **`github.com/skip2/go-qrcode`** (vẽ mã QR, lý do ở research R9)

**Lưu trữ**: PostgreSQL 17; migration 00012–00015 (data-model.md)

**Kiểm thử**: `go test -p 1 ./...` với PostgreSQL thật (`testkit.Tx`), chromedp cho trang in; file mẫu
thật `docs/du-lieu-mau/` (danh mục, hóa đơn)

**Nền tảng chạy**: như 0.1.0 (máy phát triển Windows; staging, chạy thật Cloud Run + Neon)

**Loại dự án**: ứng dụng web một khối, HTML dựng ở máy chủ

**Mục tiêu hiệu năng**: lưu đơn 28 dòng dưới 1 giây (SC-002); tìm hàng để bán dưới 1 giây (dùng tìm
của danh mục, đã đo ở 001)

**Ràng buộc**: tiền số nguyên đồng; số lượng thập phân chính xác; chứng từ không sửa, không xóa; mọi
quyền kiểm ở máy chủ; một chứng từ một giao dịch; chi phí chạy không đổi

**Quy mô**: khoảng 15–20 đơn/ngày (1.859 hóa đơn trong 4,5 tháng), tối đa 28 dòng/đơn, vài máy cùng
lúc

## Kiểm theo constitution

*Cổng: phải qua trước Phase 0. Kiểm lại sau Phase 1.* Kết quả: **Qua, có 2 chỗ lệch có chủ đích anh
Dũng đã chấp nhận** (bảng "Theo dõi độ phức tạp").

| # | Nguyên tắc | Kế hoạch đáp ứng |
| --- | --- | --- |
| I | Đặc tả là gốc | Đặc tả duyệt 18/12/2026 (`4c1eee4`); chỗ chưa khớp danh mục (số chữ số lẻ, R4) đã sửa đặc tả trước (`786a609`) |
| II | TDD | Mỗi tiêu chí nghiệm thu (câu chuyện 1–9) và SC-001, 002, 004, 005 có test `TestUSx_ACy_…`, `TestSCxxx_…`; tasks xếp test trước code |
| III | Số liệu thật | Ví dụ trong test lấy từ đặc tả (`SH-3X6-12`, `TON-DASV-SLP-3D`…); SC-001 lập lại cả file hóa đơn KiotViet. Khách chỉ là "Khách lẻ", không có dữ liệu khách |
| IV | Toàn vẹn dữ liệu | Mỗi chứng từ (đơn, phiếu thu, phiếu trả, hủy) một giao dịch cùng nhật ký; trigger chặn sửa, xóa chứng từ; còn nợ tính từ chứng từ (view, R7); hủy giữ đơn, ghi tiền phải hoàn; dòng đơn chép mã, tên, đơn vị, hệ số, giá lúc lập |
| V | Tiền, số lượng, đơn vị | Tiền `int64`/`BIGINT`; số lượng `NUMERIC` + `big.Rat`; làm tròn, chia giảm đơn chỉ ở `internal/money`; quy đổi vẫn chỉ ở `internal/units` (dòng đơn chép câu quy đổi, tồn tính qua `units`); quy tắc làm tròn là thiết lập, có test cho từng kiểu |
| VI | Mở rộng | data-model.md "Chừa đường mở rộng": khách, công trình, người liên quan, chuyến giao, lô, phần dư, giá thầu, tồn, giá vốn, sổ quỹ đều nối bằng bảng/cột mới. Không làm trước màn hình của tính năng sau |
| VII | Thu ngân trước | Đo lưu đơn 28 dòng (SC-002). Chưa có màn hình bán nên chưa đo thời gian bán; đo ở đợt giao diện |
| VIII | Mất mạng không mất đơn | **Lệch có chủ đích**: anh Dũng chốt 18/12/2026 chưa làm PN-03 (xem bảng dưới) |
| IX | Đơn giản | Một thư viện mới có lý do (R9); không dịch vụ mới; in qua trình duyệt, không tạo PDF ở máy chủ |
| X | Bảo mật | 5 quyền mới trong `auth` (R11), kiểm cả ở route lẫn trong hàm `sales`; test gửi thẳng yêu cầu (SC-004). **Lệch có chủ đích**: nhân viên bán nợ không cần duyệt (xem bảng dưới) |
| XI | Phát hành nhỏ | Bản 0.2.0; nghiệm thu bằng file hóa đơn KiotViet (SC-001) |
| XII | Luật từ tài liệu chốt | Làm tròn, khổ giấy: docs/noi-bo/quy-tac-gia.md, docs/tai-lieu-chot/mau-in.md (ghi 18/12/2026); các luật còn lại anh Dũng duyệt trong đặc tả. Không tự đặt luật mới; hai chỗ đặc tả chưa rõ (R2, R4) anh Dũng đã quyết 18/12/2026 |
| XIII | Cấu hình được | 13 thiết lập ở FR-030 (data-model.md `settings`), mặc định có sẵn, đổi có nhật ký, đơn lưu bản chụp thiết lập ảnh hưởng con số |

## Quyết định khi duyệt kế hoạch

Anh Dũng đồng ý cả ba đề xuất ngày 18/12/2026 (đặc tả sửa trước, commit `786a609`):

1. Số lượng tối đa 3 chữ số lẻ cho mọi đơn vị (research R4).
2. "Giá bán" 0 trong file KiotViet là chưa có giá (research R2).
3. Chấp nhận nhân viên bán nợ không cần duyệt ở 0.2.0 (bảng "Theo dõi độ phức tạp").

## Cấu trúc

### Tài liệu (tính năng này)

```text
specs/002-ban-hang-tai-quay/
├── spec.md
├── plan.md              # file này
├── research.md          # Phase 0
├── data-model.md        # Phase 1
├── quickstart.md        # Phase 1
├── contracts/
│   ├── man-hinh.md      # địa chỉ, quyền, tham số; hàm của gói
│   ├── phieu-in.md      # trường trên hóa đơn, phiếu trả
│   └── mau-nhap-gia.md  # cột giá trong mẫu nhập, công cụ KiotViet
├── checklists/requirements.md
└── tasks.md             # Phase 2 (/speckit-tasks)
```

### Mã nguồn (thêm, sửa)

```text
internal/
├── money/          # MỚI: tiền đồng, làm tròn, phần trăm, chia giảm đơn (constitution V)
├── vietqr/         # MỚI: chuỗi VietQR + CRC; vẽ SVG từ go-qrcode
├── settings/       # MỚI: thiết lập có mặc định, đọc một lần, đổi có nhật ký
├── pricing/        # MỚI: giá lẻ, giá sàn theo đơn vị, dấu bán dưới giá sàn
├── sales/          # MỚI: đơn bán, phiếu thu, phiếu trả, hủy, danh sách nợ, tìm đơn
├── auth/can.go     # thêm 5 quyền (R11)
├── audit/          # thêm action, entity type
├── catalog/        # đơn vị bị bỏ khỏi hàng → bỏ giá của nó; tìm hàng để bán dùng lại Search
├── catalogfile/    # cột Giá lẻ, Giá sàn, Cho bán dưới giá sàn (contracts/mau-nhap-gia.md)
├── kiotviet/       # đọc "Giá bán" → Giá lẻ; báo cáo đơn vị chưa có giá
├── db/migrations/  # 00012–00015
└── web/            # sales*.go, settings.go, prices.go; templates sale_*.html, print_*.html;
                    # static/print.js
```

**Quyết định cấu trúc**: gói theo việc như 001. `sales` gọi `pricing`, `settings`, `money`, `catalog`
(đọc hàng, đơn vị), không ngược lại; `sales` đăng ký `catalog.RegisterUsageChecker` để hàng đã có trên
đơn, phiếu trả không xóa được (FR-063). `web` chỉ đọc biểu mẫu, gọi hàm gói, vẽ trang.

## Thứ tự làm (gợi ý cho /speckit-tasks)

1. **Nền**: migration 00012–00015; `money` (test làm tròn mọi kiểu, chia giảm đơn); quyền mới trong
   `auth`; `audit` thêm loại.
2. **Câu chuyện 8, thiết lập**: `settings` + trang `/settings/sales` (làm sớm vì đơn, in, trả hàng cần).
3. **Câu chuyện 1, giá**: `pricing`; `catalog` bỏ giá khi bỏ đơn vị; `catalogfile` cột giá; `kiotviet`
   đọc giá; tab "Giá" + `POST /products/{id}/prices`.
4. **Câu chuyện 2, 3, lập đơn + giá sàn**: `sales.Create`, `doc_counters`, kiểm giá sàn; tìm hàng để
   bán; FR-063 chặn xóa hàng đã bán. Chưa có trang lập đơn (trang tạm đi qua nháp, bước 5b).
5. **Câu chuyện 4, tiền**: khoản trả lúc bán, tiền thối; view `sale_order_balances`; phiếu thu; danh
   sách nợ.
5b. **Câu chuyện 10, đơn nháp**: bảng nháp, sửa nháp, phiếu tạm tính (dùng trang in của câu chuyện 5
   khi có; trước đó in bản đơn giản), thanh toán; trang tạm `/drafts`.
6. **Câu chuyện 9, xem đơn**: `sales.List`, `sales.Get`; `/sales`, `/sales/{id}`.
7. **Câu chuyện 5, in**: `vietqr`; trang in hóa đơn; test trình duyệt in A4, A5.
8. **Câu chuyện 7, hủy đơn**.
9. **Câu chuyện 6, trả hàng, đổi hàng**; in phiếu trả.
10. **Nghiệm thu**: SC-001 (lập lại hóa đơn KiotViet), SC-002 (28 dòng), SC-004 (gửi thẳng yêu cầu),
    SC-005 (tổng nợ); kiểm tay SC-003 theo quickstart.md.

## Đợt giao diện và in (21/12/2026; câu chuyện 11, FR-053–055, FR-075, FR-080–087)

**Không thêm thư viện.** Màn hình dùng htmx đã có và JavaScript thuần trong `static/sell.js` (như
`app.js`, `print.js`). Lý do không dùng khung SPA: CLAUDE.md chốt HTML dựng ở máy chủ + htmx; phần chạy ở
trình duyệt chỉ là khung nổi, phím tắt, nhớ tab, tính tạm khi gõ.

**Cách dựng (đề xuất của tôi, anh Dũng sửa được):**
- Một trang `GET /sell`. Danh sách tab đang mở lưu ở `localStorage` của trình duyệt, khóa theo mã tài
  khoản (tiêu chí 11.2: "theo tài khoản trên máy đó"); không thêm bảng.
- Mỗi chứng từ là một mảnh HTML do máy chủ dựng: `GET /sell/draft/{id}`, `/sell/sale/{id}`,
  `/sell/return?order={id}`. Đổi tab là htmx tải mảnh vào vùng làm việc (mảnh đã tải giữ trong trang,
  không tải lại khi quay lại tab, trừ khi chứng từ đổi).
- Sửa nháp: htmx gửi đúng các địa chỉ `POST /drafts/...` đã có; có header `HX-Request` thì trả mảnh
  (dòng vừa sửa + cột phải) thay vì chuyển trang. Máy chủ vẫn là nơi tính tiền; `sell.js` chỉ tính tạm để
  số nhảy ngay khi gõ, rồi thay bằng số của máy chủ.
- Thanh toán: `POST /drafts/{id}/pay` có `HX-Request` trả mảnh hóa đơn, tab đổi loại tại chỗ (11.8).
- Phiếu đổi trả chưa lưu chỉ nằm trên trình duyệt (như đặc tả: đóng tab là bỏ); lưu gửi
  `POST /sales/{id}/returns` như trang tạm.
- Khung lọc dùng lại `catalog` (cây nhóm, thuộc tính) qua `GET /sell/browse?...` trả mảnh lưới hàng.
- Khung chi tiết: `GET /sell/product/{id}` trả mảnh, có các mẫu cùng họ (`catalog` họ hàng của 001).
  Đổi mẫu: `POST /drafts/{id}/lines/{line}/product` (FR-084).
- Quy cách: bảng mới `line_pieces` (data-model.md), gửi cả danh sách đoạn mỗi lần lưu
  (`POST /drafts/{id}/lines/{line}/pieces`); máy chủ tính lại số lượng = tổng đoạn.
- Nháp hết hạn: hàm `sales.PurgeExpiredDrafts(ctx, c, now)` chạy khi máy chủ khởi động và mỗi giờ
  (goroutine trong `cmd/thuantien`), xóa như xóa tay, ghi nhật ký bằng tài khoản hệ thống; mọi hàm đọc, sửa,
  thanh toán nháp cũng coi nháp quá hạn là đã xóa, nên không phụ thuộc giờ chạy.
- In nhiều liên, sang trang: trình duyệt in HTML; dựng sẵn `copies` bộ trang trong một trang in, mỗi bộ
  `break-before: page`; dòng tên cột lặp nhờ `thead`; số trang "Trang i/n" theo từng liên tính bằng
  `print.js` (đo chiều cao như bản vẽ 6) vì CSS `counter(pages)` không đếm riêng từng liên. Test PDF
  bằng chromedp như đợt trước.
- Trang tạm cũ (`/drafts/{id}`, `/sales/{id}`, trang trả hàng) chuyển hướng về `/sell` mở đúng tab
  (FR-087); route `POST` giữ nguyên.

## Theo dõi độ phức tạp

| Lệch | Vì sao cần | Cách đơn giản hơn bị loại vì |
| --- | --- | --- |
| Constitution VIII (mất mạng không mất đơn): chưa có cách bán khi mất mạng | Anh Dũng chốt 18/12/2026: chưa làm PN-03, cửa hàng đang lắp mạng mới ổn định hơn; đặc tả ghi rõ | Làm ngoại tuyến bây giờ tốn nhiều công, chưa cần khi chưa cho nhân viên dùng. Phải làm (hoặc chốt cách nhập bù phiếu tay) trước khi thu ngân bán thật hết GĐ1 |
| Constitution X (cho nợ phải có người duyệt): nhân viên bán nợ không cần duyệt | Đặc tả FR-029 theo lời anh Dũng 18/12/2026; khách đều là khách lẻ, nhân viên chưa dùng | Thêm luật duyệt bây giờ phải đoán luật (ai duyệt, hạn mức) khi chưa có khách. Anh Dũng chấp nhận 18/12/2026; làm luật duyệt trước khi cho nhân viên dùng |
