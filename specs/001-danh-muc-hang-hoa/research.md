# Nghiên cứu (Phase 0): Danh mục hàng hóa

**Đặc tả**: [spec.md](spec.md) | **Ngày**: 2026-12-12

Đây là kế hoạch đầu tiên của dự án nên chốt luôn nền tảng cho cả dự án (bước 6 trong
docs/yeu-cau.md). Anh Dũng chốt 12/12/2026: **Go**, trang dựng ở máy chủ, giao diện đơn giản,
không làm ứng dụng một trang (SPA); 0.1.0 chạy trên máy phát triển.

## R1. Ngôn ngữ: Go

- **Quyết định**: Go (bản ổn định mới nhất lúc cài, tối thiểu 1.25), một module `thuantien`.
- **Lý do**: anh Dũng chọn: nhẹ, nhanh, dễ hiểu, học được. Ngôn ngữ nhỏ, code làm gì thì viết ra
  hết, không có phần framework làm ngầm, nên người mới đọc là hiểu (PN-10). Ra một file chạy duy
  nhất, ít RAM, chạy được trên gói máy rẻ nhất, khởi động nhanh (PN-09). Thư viện chuẩn có sẵn máy chủ web, template
  HTML, chống giả mạo yêu cầu (CSRF), số hữu tỷ chính xác, CSV.
- **Đã cân nhắc**: Python Django (làm nhanh nhất nhờ có sẵn đăng nhập, quản trị, nhưng nặng hơn
  và nhiều phần làm ngầm); PHP Laravel (dễ thuê người nhất, nhưng công cụ chuyển đổi và app khác
  ngôn ngữ); TypeScript Next.js (nhiều thành phần, phải làm frontend nặng, anh Dũng không muốn).
- **Cái giá**: phải tự viết đăng nhập, kiểm quyền, màn hình nhập liệu. Ở 0.1.0 phần này nhỏ (một
  tài khoản chủ, hai mức quyền); đặc tả #2 làm đầy đủ.
- **Framework web** (anh Dũng hỏi 13/12/2026): Go có Gin (phổ biến nhất, nhiều trong tin tuyển
  dụng), Echo (gần như Gin), Fiber (nhanh nhưng không theo chuẩn `net/http`), chi (chỉ là bộ định
  tuyến nhẹ). Không có framework "làm sẵn hết" kiểu Django. Từ Go 1.22, `net/http` tự định tuyến theo
  phương thức và đường dẫn (`GET /products/{id}`), nên **chọn thư viện chuẩn** (anh Dũng đồng ý). Gin
  là phương án thay thế nếu sau này cần; ai hiểu `net/http` thì đọc Gin là hiểu.

## R2. Giao diện: HTML dựng ở máy chủ + htmx

- **Quyết định**: `html/template` (thư viện chuẩn) dựng trang; **htmx** (một file JS, để sẵn trong
  repo, không cần npm) cho phần cần cập nhật một mảnh trang: tìm hàng khi gõ, xem trước khi nhập.
  CSS viết tay, một file. Không có bước build frontend.
- **Lý do**: anh Dũng muốn giao diện đơn giản, không SPA. Tìm hàng khi gõ cần kết quả dưới 1 giây
  (SC-003) mà không tải lại trang: htmx làm việc này bằng vài thuộc tính HTML.
- **Đã cân nhắc**: chỉ HTML thuần, tải lại cả trang (tìm khi gõ khó dùng); React/Vue (trái quyết
  định không SPA).
- **Thư viện mới**: htmx 2.x. Lý do: tránh tự viết JavaScript gọi máy chủ và thay mảnh trang.

## R3. Cơ sở dữ liệu: PostgreSQL

- **Quyết định**: PostgreSQL 17 trở lên.
- **Lý do**: có kiểu `NUMERIC` chính xác (constitution V: số lượng, quy đổi không dùng số thực);
  giao dịch đầy đủ (constitution IV: nhập file "đủ cả hoặc không gì cả"); ràng buộc duy nhất có
  điều kiện (mã duy nhất trong các hàng chưa xóa); phổ biến, miễn phí, có nhiều dịch vụ quản lý sẵn.
- **Đã cân nhắc**: SQLite (một file, đơn giản hơn, nhưng không có kiểu thập phân chính xác: phải lưu
  chữ và tự tính, dễ sai; ghi đồng thời từ nhiều máy yếu hơn).
- **Không tự quản lý máy** (anh Dũng muốn, 13/12/2026): dùng PostgreSQL có người quản lý sẵn, ở
  Singapore. Xem R13 cho lựa chọn và giá. Code chỉ biết chuỗi kết nối `DATABASE_URL`, nên đổi nhà cung
  cấp không phải sửa code.

## R4. Truy cập dữ liệu: pgx, SQL viết tay

- **Quyết định**: driver `github.com/jackc/pgx/v5`; câu SQL viết tay trong từng gói `store`, không
  ORM. Các hàm ghi nhận một `pgx.Tx` để nhiều thao tác nằm trong cùng giao dịch.
- **Lý do**: SQL thật thì đọc là biết hệ thống làm gì với dữ liệu, học được, dễ tối ưu. pgx là
  driver PostgreSQL phổ biến nhất của Go.
- **Đã cân nhắc**: GORM (ORM, nhiều phép màu, khó đoán câu SQL); sqlc (sinh code từ SQL, an toàn
  kiểu nhưng thêm một công cụ phải cài; có thể thêm sau nếu số câu SQL lớn).
- **Thư viện mới**: pgx/v5. Lý do: thư viện chuẩn của Go không kèm driver PostgreSQL.
- **Đổi sau này** (anh Dũng hỏi 13/12/2026): mọi câu SQL nằm trong hàm của gói `store` (vd
  `store.FindProductByCode`); phần nghiệp vụ chỉ gọi hàm, không biết bên dưới là SQL hay ORM. Muốn
  đổi thì đổi từng gói, phần khác không sửa. Hướng dự kiến khi số câu SQL nhiều lên (khoảng đặc tả
  #4–#7): thêm **sqlc** (vẫn viết SQL, công cụ sinh hàm Go có kiểu, bỏ phần code đọc từng cột). ORM
  (GORM, ent) vẫn là lựa chọn được. Đổi phải nêu lý do trong kế hoạch của đặc tả đó.

## R5. Migration: goose

- **Quyết định**: `github.com/pressly/goose/v3`, file SQL đánh số `00001_tao_danh_muc.sql`… nhúng
  vào file chạy (`embed`), lệnh `thuantien migrate`.
- **Lý do**: constitution IV yêu cầu migration mới đánh số, không sửa migration đã phát hành; goose
  làm đúng việc đó, phổ biến, file migration là SQL thuần.
- **Đã cân nhắc**: tự viết bộ chạy migration (khoảng 60 dòng, nhưng phải tự lo khóa, ghi phiên bản);
  golang-migrate (tương đương, cách nhúng file rườm rà hơn).
- **Thư viện mới**: goose/v3.

## R6. Số chính xác: `math/big.Rat` trong Go, `NUMERIC` trong cơ sở dữ liệu

- **Quyết định**: quy đổi lưu dạng "1 [đơn vị lớn] = N [đơn vị nhỏ]": N là `NUMERIC`, cộng một cột
  ghi đơn vị nào là "lớn" (xem data-model.md). Trong Go mọi phép tính quy đổi dùng `big.Rat` (số hữu
  tỷ của thư viện chuẩn), nằm trong **một gói duy nhất** `internal/units` (constitution V, FR-008).
- **Lý do**: 1 cây = 6 m thì 1 m = 1/6 cây, không viết được thành số thập phân hữu hạn. Tính bằng
  phân số thì 12 m → 2 cây → 12 m ra đúng (SC-004), không có sai số. Không cần thư viện số thập phân
  ngoài.
- **Đã cân nhắc**: `shopspring/decimal` (phổ biến, nhưng chia 1/6 vẫn phải làm tròn và thêm một thư
  viện); `float64` (cấm theo constitution V).
- **Để đặc tả sau**: tồn kho (đặc tả #7) lưu số lượng thế nào khi bán 1 m của hàng tính theo cây
  (1/6 cây). Gói `units` đã trả phân số đúng; cách lưu tồn chọn ở đặc tả #7.
- Tiền (từ đặc tả #3) sẽ là `BIGINT` số đồng (constitution V); đặc tả này không có tiền.

## R7. Đọc, ghi Excel: excelize

- **Quyết định**: `github.com/xuri/excelize/v2` để đọc file KiotViet, đọc và ghi mẫu nhập của hệ
  thống, ghi báo cáo của công cụ chuyển đổi. Đọc giá trị ô dạng thô (không theo định dạng hiển thị)
  để số 0,167 hay 5,94 không bị đổi theo cài đặt vùng của máy.
- **Lý do**: thư viện chuẩn không đọc được xlsx; excelize là thư viện xlsx phổ biến nhất của Go.
  Chủ và quản lý sửa danh mục bằng Excel, nên mẫu nhập là xlsx.
- **Đã cân nhắc**: mẫu nhập dạng CSV (không cần thư viện, nhưng Excel mở CSV tiếng Việt hay lỗi mã
  hóa, mất số 0 đầu mã vạch, và không có nhiều trang trong một file).
- **Thư viện mới**: excelize/v2.

## R8. Tìm không dấu

- **Quyết định**: mỗi hàng có cột `search_text` = tên + giá trị thuộc tính, đã chuẩn hóa (chữ
  thường, bỏ dấu, `đ` → `d`, gộp khoảng trắng). Chuẩn hóa làm ở **một hàm Go** (`internal/textnorm`),
  dùng cả khi ghi hàng lẫn khi đọc câu tìm. Tìm = (mỗi từ gõ vào đều có trong `search_text`, đúng như
  tiêu chí 3.1) HỢP (câu gõ trùng hoặc là đầu của một mã, mã cũ, mã vạch; không phân biệt hoa
  thường). Kết quả trùng mã xếp trước.
- **Lý do**: 2.356 hàng thì quét cả bảng với `LIKE` mất vài mili giây, dưới xa 1 giây (SC-003); có
  test đo. Một hàm chuẩn hóa duy nhất thì lúc ghi và lúc tìm không lệch nhau. Tách tìm theo từ (tên,
  thuộc tính) với tìm theo mã để "sat hop 20x40" ra đúng 7 hàng như tiêu chí 3.1, không bị mã hàng
  khác lẫn vào.
- **Đã cân nhắc**: extension `unaccent` + `pg_trgm` của PostgreSQL (hai nơi chuẩn hóa, dễ lệch;
  chưa cần khi danh mục nhỏ; thêm chỉ mục trigram sau nếu chậm).
- **Thư viện mới**: `golang.org/x/text` (dự án chính thức của Go) để tách dấu tiếng Việt chuẩn
  Unicode.

## R9. Tài khoản và quyền tối thiểu ở 0.1.0

- **Quyết định**: bảng `users` (tên đăng nhập, mật khẩu băm bcrypt, chức vụ `owner` hoặc `staff`,
  đang làm việc); phiên đăng nhập lưu trong bảng `sessions`, cookie HttpOnly, SameSite=Lax; chống
  giả mạo yêu cầu bằng `http.CrossOriginProtection` của thư viện chuẩn. Kiểm quyền qua **một hàm**
  `auth.Can(user, permission)` gọi ở máy chủ trong mọi handler ghi (FR-027, constitution X). Ở 0.1.0
  hàm này trả: chủ có mọi quyền, nhân viên chỉ xem. Tạo tài khoản bằng lệnh
  `thuantien user add`.
- **Lý do**: đặc tả ghi giả định bản 0.1.0 chỉ cần tài khoản chủ tối thiểu; đặc tả #2 thay phần bên
  trong `auth.Can` bằng chức vụ, bộ quyền, quyền riêng mà không đổi chỗ gọi.
- **Thư viện mới**: `golang.org/x/crypto` (chính thức của Go) cho bcrypt.

## R10. Kiểm thử

- **Quyết định**: `go test` của thư viện chuẩn, không thêm thư viện test. Test cần cơ sở dữ liệu chạy
  trên PostgreSQL thật (biến `TEST_DATABASE_URL`); mỗi lần chạy tạo cơ sở dữ liệu test mới từ
  migration; mỗi test chạy trong giao dịch rồi hủy. Test nghiệm thu đọc thẳng file
  `docs/du-lieu-mau/DanhSachSanPham_KV12122026-154332-781.xlsx`. Tên test ghi mã câu chuyện và tiêu
  chí (vd `TestUS1_AC2_SatHopMetThanhDonViM`), chú thích ghi mã yêu cầu (HH-02…).
- **Lý do**: constitution II, III: mỗi tiêu chí nghiệm thu một test, số thật. Test trên PostgreSQL
  thật để kiểm đúng ràng buộc, giao dịch, `NUMERIC`.
- **Đã cân nhắc**: giả lập cơ sở dữ liệu (không kiểm được ràng buộc, giao dịch); testcontainers (cần
  Docker, máy chưa có).
- **Thêm 17/12/2026 (anh Dũng duyệt): test JS bằng trình duyệt thật, thư viện `github.com/chromedp/chromedp`.**
  Test Go bật máy chủ thử (cơ sở dữ liệu test), mở trang trong Chromium chạy ngầm, bấm, gõ, nhấn phím
  rồi kiểm ô tick, nhãn, địa chỉ trang, danh sách hàng. Tìm trình duyệt theo `TEST_BROWSER` (.env),
  rồi Brave, Chrome, Edge ở chỗ cài mặc định; không có thì test tự bỏ qua (`t.Skip`, có ghi lý do).
  Test trình duyệt đặt tên `TestTrinhDuyet_…`; chờ theo dấu hiệu trên trang, không chờ theo giờ.
  Lý do: phần JS (menu, thanh lọc) có trạng thái, trước đó chỉ kiểm bằng ảnh chụp và thử tay; chromedp
  là Go, chạy trong `go test ./...`, không cần Node.js; chạy trên trình duyệt thật nên kiểm được cả CSS
  (`:focus-within`), htmx. Đã cân nhắc: jsdom, vitest (cần Node.js, không có CSS, htmx thật);
  Playwright Python (kiểm được Safari, nhưng tải thêm khoảng 300MB trình duyệt, ngoài `go test`).
  Không kiểm được Safari: phần đó vẫn thử tay.
  Máy chủ thử chạy mọi yêu cầu trên một giao dịch test dùng chung, nên không cho việc trình duyệt hủy yêu
  cầu (htmx `hx-sync` replace) truyền vào truy vấn (`context.WithoutCancel`, thêm 17/12/2026): hủy giữa
  chừng làm hỏng cả giao dịch, mất phiên đăng nhập. Máy thật mỗi yêu cầu một kết nối nên không bị.

## R11. Nhập file: xem trước rồi xác nhận

- **Quyết định**: tải file lên → hệ thống đọc, kiểm, tính khác biệt so với danh mục hiện tại, lưu
  file và kết quả vào `import_batches` với trạng thái `pending` → trang xem trước. Xác nhận thì đọc
  lại file đã lưu, kiểm lại trên dữ liệu **lúc đó** và ghi tất cả trong **một giao dịch** cùng nhật
  ký. Hủy thì đổi trạng thái `cancelled`, danh mục không đổi.
- **Lý do**: FR-026, tiêu chí 2.6–2.8. Kiểm lại lúc xác nhận để không ghi đè thay đổi người khác vừa
  làm giữa lúc xem trước và lúc xác nhận.

## R12. Công cụ chuyển đổi KiotViet

- **Quyết định**: lệnh riêng `kvconvert` trong cùng repo (`cmd/kvconvert`), chạy trên máy chủ, không
  nằm trong ứng dụng web. Bảng sửa tay là file CSV trong repo (`data/kiotviet/bang-sua-tay.csv`),
  đọc bằng `encoding/csv` của thư viện chuẩn. Báo cáo là file xlsx nhiều trang.
- **Lý do**: anh Dũng chốt công cụ chạy ngoài hệ thống, dữ liệu làm sạch ở bước này. CSV xem được
  thay đổi trong git (ai sửa gì) và không có dữ liệu khách (đặc tả, Giả định).
- Công cụ `tools/an_danh_hoa_don.py` (Python) giữ nguyên; công cụ mới viết bằng Go cho cùng ngôn
  ngữ với ứng dụng.
- **Thứ tự làm** (anh Dũng chỉ ra 13/12/2026): mẫu nhập của hệ thống và phần đọc, ghi, kiểm mẫu
  (`catalogfile`) làm **trước** công cụ. `kvconvert` ghi file qua chính `catalogfile`, nên mẫu chỉ
  định nghĩa ở một chỗ và công cụ không tạo được file mà hệ thống không nhập được. Test nghiệm thu của
  công cụ nhập thẳng file kết quả vào hệ thống.

## R13. Nơi chạy và chi phí

- **Quyết định**: 0.1.0 chạy trên máy phát triển. Staging và chạy thật: app trên **Google Cloud
  Run** + PostgreSQL trên **Neon**, cả hai ở Singapore (anh Dũng chốt 13/12/2026). Kiểm lại giá và
  cấu hình cụ thể khi lên staging. Anh Dũng muốn: không tự quản lý máy, không cần Docker trên máy phát
  triển (8 GB RAM), triển khai nhanh.
- **Cách chạy**:
  Đẩy code lên là dịch vụ tự đóng gói container trên máy của họ; repo chỉ cần một `Dockerfile` khoảng
  10 dòng. Ước chi phí: khoảng 0 đ lúc staging, vài USD/tháng khi chạy thật.
- **Các lựa chọn đã xem** (giá tra 13/12/2026, phải kiểm lại lúc chốt):

| Phần | Lựa chọn | Chi phí | Ghi chú |
| --- | --- | --- | --- |
| App | **Cloud Run** | Miễn phí mỗi tháng 2 triệu yêu cầu, 180.000 vCPU-giây (chỉ tính lúc xử lý yêu cầu). Cửa hàng ước khoảng 3.000 vCPU-giây | Không ai dùng thì ngủ, lần đầu chờ khoảng 1 giây; dùng Cloud Scheduler gọi vài phút một lần trong giờ mở cửa. Không bật "luôn giữ 1 máy" vì tốn tiền |
| App | Fly.io, Railway | Khoảng 2–5 USD | Có Singapore, không ngủ |
| App | Render gói miễn phí | 0 | Ngủ sau 15 phút, không hợp chạy thật |
| CSDL | **Neon** | Miễn phí 0,5 GB; trả theo dùng vài USD | Có Singapore; ngủ khi không dùng (lần đầu chậm khoảng nửa giây); tạo được bản sao để thử |
| CSDL | Cloud SQL (Google) | Không có gói miễn phí; gói nhỏ nhất khoảng 8 USD ở Mỹ, châu Á đắt hơn, cộng ổ đĩa: khoảng 250–330k đ | Chạm hoặc vượt ngân sách chỉ riêng cơ sở dữ liệu; gói lõi dùng chung không có SLA. Đổi sang được về sau bằng cách đổi `DATABASE_URL` |
| CSDL | Supabase | Miễn phí 500 MB (tự dừng sau 1 tuần không dùng); trả tiền 25 USD | Vượt ngân sách khi trả tiền |
| CSDL | Tự cài trên máy ảo e2-micro miễn phí của Google | 0 | Chỉ ở Mỹ (xa, chậm), phải tự quản lý: trái mong muốn |

- **Không chọn**: Kubernetes (quá nặng cho một app, vài người dùng); VPS tự quản lý (anh Dũng không
  muốn quản lý máy).
- **Sao lưu** (PN-08): gói rẻ chỉ giữ lịch sử khôi phục ngắn, nên vẫn cần sao lưu `pg_dump` mỗi ngày
  ra chỗ khác. Làm ở đặc tả #10.
- **Test tự động trên GitHub khi push** (GitHub Actions, PostgreSQL chạy trên máy của GitHub, không
  tốn RAM máy phát triển): để sau, khoảng 20 dòng cấu hình.

## R14. Cài đặt trên máy phát triển (Windows, 8 GB RAM)

- Máy hiện chưa có Go, PostgreSQL. Cài thẳng trên Windows, **không dùng Docker**:
  `winget install GoLang.Go` và `winget install PostgreSQL.PostgreSQL.17`.
- PostgreSQL chạy như dịch vụ Windows, khoảng 50–100 MB RAM khi rảnh. Muốn tiết kiệm thì đặt dịch vụ
  chạy "bật tay" (Manual), chỉ bật khi làm.
- Test chạy thẳng trên máy (`go test ./...`) với PostgreSQL cài sẵn.

## R15. Chia trang danh sách hàng (17/12/2026, anh Dũng chốt)

- **Quyết định**: cắt trang trong Go, không dùng `LIMIT/OFFSET` của SQL. `catalog.List` lấy mọi hàng
  khớp bộ lọc (`Search`), gom dòng nhóm cùng loại (`GroupRows`), rồi lấy một trang (`PageRows`). Chỉ
  các dòng của trang đó được dựng HTML gửi về trình duyệt. Tham số `page`, `size` (contracts/
  man-hinh.md); dưới bảng ghi "1–20 / 26 dòng · 275 hàng".
- **Lý do**:
  1. Dòng nhóm cùng loại (cùng các hàng con khi đang mở) tính là 1 dòng; cắt theo hàng bằng SQL sẽ chia
     đôi nhóm qua hai trang và đếm sai số dòng một trang.
  2. Thứ tự khi tìm (đúng mã, mã cũ, đầu mã, tên bắt đầu bằng từ gõ…: `textRank`) tính trong Go, nên
     phải xếp hết mới biết hàng nào ở trang 1.
  3. Số dòng và số hàng dưới bảng tính trên cả kết quả, đằng nào cũng phải đếm hết.
- **Số đo**: danh mục mẫu 2.356 hàng, mỗi lần mở danh sách khoảng 60–90 ms (tìm, gom nhóm, dựng
  trang). Ước tới khoảng 10.000 mã hàng vẫn dưới nửa giây.
- **Đã cân nhắc**: cắt trang hẳn ở SQL (chuyển cách xếp khi tìm vào SQL, gom nhóm bằng window function):
  câu truy vấn phức tạp hơn nhiều, dễ lệch thứ tự tìm đang có test, mà với cỡ danh mục này người dùng
  không thấy nhanh hơn. Anh Dũng chọn giữ cách cắt trong Go, có nhược điểm thì tính sau.
- **Khi nào làm lại**: danh sách chậm thấy rõ (vd quá nửa giây) khi danh mục lớn lên. Khi đó chỉ sửa
  bên trong `catalog.List`; giao diện, địa chỉ trang, tham số không đổi.
- **Về trang 1 khi đổi lọc**: ô ẩn `page` nằm trong bảng giữ trang đang xem, nên bảng nạp lại khi danh
  mục đổi (`catalog-changed`, vd sửa hàng trong popup) vẫn ở trang đó. Đổi lọc, gõ tìm, đổi "Mỗi trang"
  (sự kiện `change`, `input`) thì app.js bỏ `page` trước khi gửi. Link bỏ nhãn lọc không mang `page`.
  Nút trang là link mang sẵn đủ bộ lọc trong địa chỉ. Bấm Enter trong ô tìm không gửi form (form có
  nhiều ô nhập mà không có nút gửi, trình duyệt bỏ qua Enter), nên không cần xử lý riêng.

## Tóm tắt thư viện ngoài (constitution IX)

| Thư viện | Dùng cho | Vì sao không dùng thư viện chuẩn |
| --- | --- | --- |
| `github.com/jackc/pgx/v5` | Kết nối PostgreSQL | Thư viện chuẩn không có driver |
| `github.com/pressly/goose/v3` | Migration đánh số | Tránh tự viết khóa và ghi phiên bản migration |
| `github.com/xuri/excelize/v2` | Đọc, ghi xlsx | Thư viện chuẩn không đọc xlsx |
| `golang.org/x/text` | Bỏ dấu tiếng Việt | Phần mở rộng chính thức của Go |
| `golang.org/x/crypto` | Băm mật khẩu bcrypt | Phần mở rộng chính thức của Go |
| htmx 2.x (JS, để sẵn trong repo) | Tìm khi gõ, thay mảnh trang | Tránh tự viết JavaScript |
| `github.com/chromedp/chromedp` (thêm 17/12/2026, chỉ dùng trong test) | Test JS trên trình duyệt thật (R10) | Thư viện chuẩn không điều khiển được trình duyệt |
| `golang.org/x/image` (thêm 14/12/2026) | Giải mã ảnh WebP, thu nhỏ ảnh hàng (FR-038) | Phần mở rộng chính thức của Go; thư viện chuẩn chỉ giải mã JPEG, PNG và không có thu nhỏ chất lượng tốt |
