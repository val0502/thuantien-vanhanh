# Kế hoạch: Nhập hàng, tồn kho, nhà cung cấp, kiểm kho

**Nhánh**: `feat/nhap-hang` · **Đặc tả**: [spec.md](spec.md) (duyệt 26/12/2026) · **Bản**: 0.7.0

## Tóm tắt

Thêm gói `internal/inventory` giữ tồn, giá vốn bình quân và lịch sử tồn của từng hàng; mọi chứng từ làm đổi
tồn (phiếu nhập, hóa đơn, phiếu đổi trả, hủy, phiếu kiểm) đi qua một hàm `inventory.Move` trong cùng giao dịch
với chứng từ. Gói `internal/purchasing` có nhà cung cấp, phiếu nhập, phiếu chi. Gói `internal/stockcount` có phiếu
kiểm. `sales` gọi `inventory` ở các chỗ đã ra hoặc hủy dòng hóa đơn; `inventory` không gọi `sales`.

## Bối cảnh kỹ thuật

- Go + PostgreSQL + htmx như các bản trước; **không thêm thư viện**.
- Migration mới `00029_inventory.sql` (00028 của 0.6.0 chưa phát hành nhưng không sửa thêm).
- Số lượng: `NUMERIC` làm tròn 3 chữ số như `sale_lines.qty`; tiền: `BIGINT` đồng; giá vốn bình quân:
  `NUMERIC(18,4)` đồng / đơn vị cơ bản (chia lẻ mới đúng khi tồn lớn), làm tròn đồng khi ghi lên dòng hóa đơn.
- Tồn để ở bảng riêng `product_stock` (không thêm cột vào `products`, để sửa danh mục và cộng trừ tồn không
  tranh khóa, không đụng khóa phiên bản của khung sửa hàng).

## Kiểm theo constitution

- I đặc tả trước: spec duyệt 26/12/2026. II TDD: mỗi việc test trước (tasks.md). III số liệu thật: SH-2X4-12.
- V tiền đúng: giá vốn, nợ NCC tính ở máy chủ, test cộng dồn (SC-402). X quyền: `view_cost`, `approve_count`
  kiểm ở máy chủ; dữ liệu trả về không chứa giá vốn khi không có quyền (FR-413).
- XIII thiết lập: không có số mặc định trong code (lý do kiểm kho là danh sách cố định trong đặc tả, không phải
  số liệu cửa hàng).

## Thiết kế

### Gói và chỗ nối

| Gói | Việc | Gọi ai |
|---|---|---|
| `inventory` | `Move(ctx, tx, MoveInput) (MoveResult, error)`: khóa `product_stock` hàng đó (FOR UPDATE, tạo nếu chưa có), cộng số, tính giá vốn bình quân khi là nhập, ghi `stock_moves`. `CostOf(ctx, tx, productID, baseQty)`: giá vốn dòng bán (nguyên liệu × hệ số nếu là hàng chế biến). `History`, `Stock(ids)`. | `catalog` (đọc hệ số, đơn vị) |
| `purchasing` | NCC (tạo, sửa, danh sách, nợ), phiếu nhập (`Create`, `Cancel`, `Get`, `List`), phiếu chi (`Pay`, cũ trước hoặc một phiếu). | `inventory`, `audit` |
| `stockcount` | phiếu kiểm: `Start`, `SetLine`, `Send`, `Back`, `Approve`, `Drop`. | `inventory`, `audit` |
| `sales` (sửa) | `insert` và `insertLines`: sau khi ghi dòng, gọi `inventory.Move` (xuất) và ghi `sale_lines.cost`. `Cancel`, `CancelPart`: nhập lại theo các dòng xuất của đơn. Lưu phiếu đổi trả (`CreateReturn`, `NoTake`): nhập lại hàng trả theo giá vốn đã ghi trên dòng gốc. | `inventory` |
| `web` | trang Phiếu nhập, Phiếu nhập mới, NCC, chi tiết NCC, Kiểm kho, phiếu kiểm; cột Tồn, Giá vốn, Kiểm lần cuối; ô Hệ số; lịch sử tồn trong chi tiết hàng. | các gói trên |

Hóa đơn phần của 0.6.0 đi qua `sales.insert` (CreatePart) và `CancelPart`, nên Xe đi, Khách đã lấy, Giao thiếu
(hủy -1, tạo -2), Lùi chuyến tự đúng kho, không sửa `booking`.

### Thứ tự khóa

Chứng từ trước (như hiện nay), rồi `product_stock` theo `product_id` tăng dần trong một giao dịch (tránh khóa
chéo khi hai hóa đơn cùng hai hàng). `inventory.MoveMany` sắp các dòng theo hàng trước khi khóa.

### Giá vốn bình quân (đề xuất 14, 17)

- Nhập: `avg_mới = (max(tồn,0)·avg_cũ + q·c) / (max(tồn,0) + q)`; tồn ≤ 0 hoặc avg trống thì `avg_mới = c`.
- Dòng `stock_moves` của phiếu nhập lưu `avg_before`, `qty_before`. Hủy phiếu nhập: nếu sau dòng đó chưa có
  dòng nhập nào khác của hàng ấy thì `avg = avg_before`; có rồi thì giữ avg, nhật ký ghi "giữ giá vốn".
- Xuất, nhập lại (hủy hóa đơn, đổi trả), kiểm kho: không đổi avg.

### Quyền

- Thêm `PermViewCost = "view_cost"`, `PermApproveCount = "approve_count"`: chủ có, nhân viên không (vai trò tối
  thiểu hiện nay). Nhập hàng, NCC, phiếu chi, phiếu kiểm: `PermSell`.
- Mẫu trang và dữ liệu htmx: số giá vốn chỉ đưa vào dữ liệu trang khi `Can(view_cost)`; test kiểm chuỗi số không
  có trong HTML trả về cho nhân viên.

## Cấu trúc tệp

```text
internal/db/migrations/00029_inventory.sql
internal/inventory/{stock.go, cost.go, history.go, *_test.go}
internal/purchasing/{supplier.go, purchase.go, payout.go, *_test.go}
internal/stockcount/{count.go, *_test.go}
internal/sales/{order.go, cancel.go, part.go, returns.go, no_take.go} (sửa)
internal/web/{purchases.go, suppliers.go, stock_counts.go, columns.go, product_form.go, ...}
internal/web/templates/{purchase_list.html, purchase_new.html, purchase_view.html, supplier_list.html,
  supplier_view.html, count_list.html, count_view.html} + sửa product_list.html, product_form.html, nav
internal/web/static/{purchase.js, style.css}
```

## Rủi ro

- `sale_lines` có trigger cấm sửa: `cost` phải ghi lúc insert (tính trước khi insert, trong cùng giao dịch).
- Hóa đơn cũ trước 0.7.0 không có dòng `stock_moves`: hủy, đổi trả hóa đơn cũ thì không nhập lại kho (chưa từng
  xuất). `inventory` nhận biết bằng "dòng bán có dòng xuất không".
- Tồn âm hàng loạt lúc đầu (đề xuất 16, anh Dũng chấp nhận).
