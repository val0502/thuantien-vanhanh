# Hợp đồng: Địa chỉ (route) của bán hàng

Đợt này **chưa có màn hình bán hàng** (đặc tả, giả định). Các địa chỉ dưới đây là phần máy chủ; trang
đi kèm là **trang tạm**: biểu mẫu HTML trơn đủ để anh Dũng kiểm, không trau chuốt. Đợt giao diện dựng
màn hình thật trên chính các địa chỉ này (htmx gửi cùng tham số).

Quyền: xem research.md R11. Thiếu quyền: `403`, không ghi gì (như 001). Lỗi dữ liệu: `422` kèm trang
(hoặc mảnh) báo lỗi từng dòng bằng tiếng Việt. Chưa đăng nhập: về `/login`.

| Phương thức, địa chỉ | Quyền | Việc | Tiêu chí |
| --- | --- | --- | --- |
| `GET /sales/products?q=` | sell | Tìm hàng để bán: như tìm danh mục (FR-010), chỉ hàng đang kinh doanh, tối đa 30 hàng (đặc tả 11.13); mỗi hàng kèm các đơn vị, giá lẻ, giá sàn. Trả mảnh HTML; `Accept: application/json` thì trả JSON (cho test và đợt giao diện) | 2.1 |
| `GET /drafts` | sell | Chuyển `303` về `/sell` (FR-087, sửa 23/12/2026) | FR-087 |
| `POST /drafts` | sell | Tạo nháp trống, `303` tới `/drafts/{id}` | 10.1 |
| `GET /drafts/{id}` | sell | Chuyển `303` về `/sell?mo=draft-{id}` (mở tab nháp đó) | FR-087 |
| `POST /drafts/{id}/lines` | sell (người lập hoặc chủ) | Thêm dòng: `product`, `unit`, `qty` (giá lẻ điền lúc thêm) | 10.1, 10.5 |
| `POST /drafts/{id}/lines/{line}` | như trên | Sửa dòng: `qty`, `price` / `disc` / `disc_pct`, `line_note` | 10.2 |
| `POST /drafts/{id}/lines/{line}/delete` | như trên | Bỏ dòng | 10.2 |
| `POST /drafts/{id}` | như trên | Sửa phần đơn: `order_disc` / `order_disc_pct`, `charge_name`, `charge_amount` (lặp, thay cả danh sách), `note` | 10.2 |
| `GET /drafts/{id}/print` | sell | Phiếu tạm tính (contracts/phieu-in.md) | 10.3 |
| `POST /drafts/{id}/pay` | như trên | Thanh toán: `cash`, `transfer`. Được: `303` tới `/sales/{id}`; nháp đã thanh toán thì chuyển tới hóa đơn đã có, không tạo thêm | 2.*, 3.*, 4.1–4.4, 10.6–10.8 |
| `POST /drafts/{id}/delete` | người lập hoặc chủ | Xóa nháp | 10.9 |
| `GET /sales?code=&from=&to=&seller=&status=&product=&page=` | sell | Danh sách đơn, mới nhất trước; `status` = `completed`, `cancelled`, `debt` | 9.1 |
| `GET /sales?kind=&time=&from=&to=&code=&item=&cust=&note=&pay=&method=&status=&seller=&ship=&page=` | sell | Trang Đơn hàng (bản vẽ 7). `kind` = `sale` (mặc định), `draft`, `return`, `all`; `time` = `today`, `yday`, `week`, `lweek`, `7d`, `month` (mặc định), `lmonth`, `30d`, `year`, `any`, `range` (dùng `from`, `to`); `pay` lặp: `debt`, `paid`; `method` lặp: `cash`, `transfer`, `mixed`; `status` lặp: `completed` (mặc định), `cancelled`, `returned`; `ship` lặp: `yes`, `no`. `code` có chữ thì bỏ qua `time`. Tham số cũ của dòng trên vẫn nhận | 9.3–9.11 |
| `GET /sales/{id}` | sell | `HX-Request`: mảnh khung chi tiết hóa đơn (tiêu chí 9.13, 9.14). Không: chuyển `303` về `/sales?xem=sale-{id}` (trang Đơn hàng mở sẵn khung) | 9.13 |
| `GET /returns/{id}` | sell | Như trên cho phiếu đổi trả (`xem=return-{id}`) | 9.13 |
| `GET /sales/{id}/print?reprint=1` | sell | Trang in hóa đơn (contracts/phieu-in.md). `reprint=1`: có chữ "In lại" | 5.* |
| `GET /sales/debts?from=&to=` | sell | Danh sách đơn còn nợ, tổng còn nợ | 4.5, 4.7 |
| `POST /sales/{id}/receipts` | sell | Lập phiếu thu: `method` = `cash`/`transfer`, `amount` | 4.6, 4.8 |
| `GET /sales/{id}/return`, `POST /sales/{id}/returns` | sell + luật trả (R11) | GET chuyển `303` về `/sell?mo=return-{id}` (mở tab đổi trả, FR-087); POST lưu phiếu đổi trả. Tham số: `line` (mã số dòng đơn gốc hoặc hàng mới của phiếu trước) và `qty` lặp theo cặp; hàng mới `new_code`, `new_unit` (trống = đơn vị cơ bản), `new_qty`, `new_price` (trống = giá lẻ) lặp theo dòng (trang tạm; màn hình thật ở đợt giao diện); `cash`, `transfer` (khách trả thêm), `refund_cash`, `refund_transfer` (hoàn), `reason` (sửa 20/12/2026) | 6.1–6.12 |
| `GET /returns/{id}/print` | sell | Trang in phiếu đổi trả | 6.14 |
| `POST /sales/{id}/cancel` | cancel_sale | Hủy đơn: `reason` (bắt buộc), `refund_method` = `cash`/`transfer` khi đã thu tiền | 7.* |
| `GET /settings/sales`, `POST /settings/sales` | xem: sell; sửa: admin | Thiết lập bán hàng (FR-030); gửi các khóa ở data-model.md | 8.* |
| `POST /products/{id}/prices` | edit_price | Sửa giá: `unit` (mã số `product_units`, `0` = đơn vị cơ bản), `price`, `floor_price` lặp theo bộ; `allow_below_floor` = `1`/`0`. Ô trống = xóa giá (chưa có giá / không giá sàn) | 1.3–1.6 |

Trang danh sách hàng (001) thêm tab "Giá" trong dòng mở chi tiết: xem giá các đơn vị (mọi người xem),
biểu mẫu sửa (chỉ `edit_price`). Không thêm cột giá vào bảng ở đợt này.

## Tham số dòng và phần đơn

Biểu mẫu thường (`application/x-www-form-urlencoded`). Ý nghĩa các trường (dùng ở các địa chỉ
`/drafts/…` trên; `sales.Create` nhận cùng dữ liệu dạng struct):

| Trường | Bắt buộc | Ghi chú |
| --- | --- | --- |
| `product` | ✓ | Mã số hàng |
| `unit` | ✓ | Mã số `product_units`, `0` = đơn vị cơ bản |
| `qty` | ✓ | Số dương, dấu phẩy hoặc chấm thập phân (`10,3`), tối đa 3 chữ số lẻ |
| `price` | | Giá bán; trống = giá lẻ. Hàng chưa có giá lẻ thì bắt buộc (2.9) |
| `disc` | | Giảm trên đơn giá (đồng); hoặc |
| `disc_pct` | | Giảm % trên giá lẻ. Có `price` thì không có `disc`, `disc_pct` |
| `line_note` | | Ghi chú dòng |

Đơn:

| Trường | Ghi chú |
| --- | --- |
| `order_disc` / `order_disc_pct` | Giảm đơn bằng đồng hoặc % (một trong hai) |
| `charge_name`, `charge_amount` | Thu khác, lặp theo cặp |
| `cash` | Tiền mặt khách đưa (có thể lớn hơn số cần trả: phần dư là tiền thối) |
| `transfer` | Chuyển khoản (≤ khách cần trả) |
| `note` | Ghi chú đơn |

Người bán (người thanh toán), thời gian, khách lẻ, bảng giá: máy chủ tự ghi, không nhận từ biểu mẫu.

Sửa nháp: số sai (số lượng ≤ 0, quá 3 chữ số lẻ, giá âm, giảm lớn hơn giá) bị từ chối ngay (`422`), nháp
giữ giá trị cũ. Thanh toán bị từ chối (`422`, không tạo hóa đơn, nháp giữ nguyên): không có dòng; số lượng ≤ 0 hoặc quá 3 chữ số lẻ; giá âm; giảm lớn hơn
giá; hàng ngừng kinh doanh, đã xóa, đơn vị không thuộc hàng; chuyển khoản lớn hơn khách cần trả; dòng
dưới giá sàn khi không được phép (lời báo nêu từng dòng: hàng, giá bán thực, giá sàn).

## Hàm trong code (cho test và đợt giao diện)

Mọi địa chỉ chỉ đọc biểu mẫu rồi gọi hàm của gói, nên test nghiệm thu gọi thẳng hàm:

- `pricing.Get(ctx, c, productID) ([]UnitPrice, error)`, `pricing.Set(ctx, c, op, productID, []UnitPriceInput, allowBelowFloor *bool) error`
- `settings.Sales(ctx, c) (Sales, error)`, `settings.Set(ctx, c, op, key, value string) error`
- `sales.Create(ctx, c, actor *auth.User, now time.Time, in OrderInput) (*Order, error)`: lưu hóa
  đơn từ dữ liệu đủ (dùng trong `Pay` và test SC-001)
- `drafts.New`, `drafts.Get`, `drafts.List`, `drafts.AddLine`, `drafts.UpdateLine`, `drafts.RemoveLine`,
  `drafts.UpdateOrder`, `drafts.Delete` (gói `internal/sales`, file `drafts.go`)
- `sales.Pay(ctx, c, actor, now, draftID, Payment) (*Order, error)`: khóa nháp, dựng `OrderInput`,
  gọi `Create`, gắn `order_id` vào nháp, cùng một giao dịch
- `sales.Get(ctx, c, id)`, `sales.List(ctx, c, ListQuery)`, `sales.Debts(ctx, c, from, to)`
- `sales.AddReceipt(ctx, c, actor, now, orderID, method, amount)`
- `sales.CreateReturn(ctx, c, actor, now, orderID, ReturnInput)`
- `sales.Cancel(ctx, c, actor, now, orderID, reason, refundMethod)`

Mỗi hàm ghi tự chạy trong một giao dịch (`db.WithTx`), ghi nhật ký cùng giao dịch, kiểm quyền bằng
`auth.Can` bên trong (không chỉ ở route) để luật giá sàn, trả hàng theo thiết lập đúng ở mọi đường gọi.

## Màn hình bán hàng (đợt giao diện, 21/12/2026; câu chuyện 11)

Thay các trang tạm (FR-087). Các `POST` ở trên giữ nguyên; gửi kèm `HX-Request` thì trả mảnh HTML thay
vì `303`: sửa nháp trả mảnh nháp (lỗi dữ liệu: `422` kèm mảnh nháp và lời báo); thanh toán trả mảnh hóa
đơn. Mảnh gốc là `<section class="doc" data-doc="draft|sale|return|return-new" data-id="…">`. Nháp đã xóa,
hết hạn: `410`; không có: `404`. Quyền như trên.

| Phương thức, địa chỉ | Quyền | Việc | Tiêu chí |
| --- | --- | --- | --- |
| `GET /sell` | sell | Trang bán hàng: thanh tab, dải bước, vùng làm việc; tab đọc từ `localStorage` | 11.1–11.3 |
| `GET /sell/draft/{id}` | sell | Mảnh nháp: dòng hàng, cột phải. Nháp đã thanh toán: mảnh hóa đơn; đã xóa, hết hạn: `410` kèm lời báo | 11.6, 11.16–11.28 |
| `GET /sell/sale/{id}` | sell | Mảnh hóa đơn chỉ xem (11.10). Thu nợ, Hủy đơn trên mảnh gửi `POST /sales/{id}/receipts`, `POST /sales/{id}/cancel` kèm `back=sell`: trả lại mảnh này (lỗi nhập: `422` kèm lời báo) | 11.7, 11.10 |
| `GET /sell/return?order={id}` | sell | Mảnh phiếu đổi trả mới cho đơn (11.11); đơn đã hủy: `422` | 11.11 |
| `GET /sell/returns/{id}` | sell | Mảnh phiếu đổi trả đã lưu, chỉ xem (thêm 21/12/2026: ô Mở đơn mở được `TR…`) | 11.7, 11.9 |
| `GET /sell/open?code=` | sell | Tìm mã `BH…`, `TR…` (chữ hoa thường, bỏ số 0 đầu được: `bh12` = `BH000012`); trả JSON `{"type": "sale"\|"return", "id": …}` hoặc `404` | 11.9 |
| `GET /sell/pick?q=&range=` | sell | Mảnh danh sách hóa đơn để đổi trả (11.12) | 11.12 |
| `GET /sell/waiting?open=` | sell | Mảnh "Nháp chờ": nháp chưa thanh toán, có "còn N ngày"; bỏ các nháp trong `open` (mã cách dấu phẩy, đang mở ở máy này) | 11.4 |
| `GET /sell/browse?groups=&attr=&q=&page=` | sell | Mảnh khung lọc: cây nhóm, thuộc tính, lưới hàng | 11.15 |
| `GET /sell/product/{id}?line=` | sell | Mảnh khung chi tiết, kèm mẫu cùng họ | 11.23 |
| `POST /drafts/{id}/lines/{line}/product` | như sửa dòng | Đổi mẫu: `product` (cùng họ) | 11.24 |
| `POST /drafts/{id}/lines/{line}/pieces` | như sửa dòng | Thay cả danh sách đoạn quy cách (`kind`, `len`, `wid`, `hei`, `count`, `label` lặp); rỗng = bỏ quy cách | 11.20, 11.21 |
| `POST /drafts/{id}/lines/{line}/unit` | như sửa dòng | Đổi đơn vị (11.18) | 11.18 |
