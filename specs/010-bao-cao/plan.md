# Kế hoạch: Báo cáo, trang chính, xuất Excel

**Nhánh**: `feat/bao-cao` · **Đặc tả**: spec.md · **Bản vẽ**: ban-ve-17-bao-cao.html · Bản 0.11.0

## Tóm tắt

Bảng số liệu bán hàng tính sẵn (mỗi dòng bán, dòng trả một dòng, đã trừ giảm giá, có giá vốn, khách, thầu, người
bán, ngày) do trigger trong cơ sở dữ liệu giữ đúng; gói `reports` cộng bảng này và đọc sổ quỹ, công nợ của 009;
trang Báo cáo (5 báo cáo) đổi bằng htmx, biểu đồ SVG vẽ bằng một file JS nhỏ; trang chính theo quyền; gói `xlsx`
dùng chung cho nút "Xuất Excel" ở mọi danh sách.

## Bối cảnh kỹ thuật

Go + PostgreSQL + htmx như cũ. **Không thêm thư viện.** Excel dùng excelize đã có (xuất danh mục, 0.1.0). Biểu đồ:
`static/charts.js` tự vẽ SVG (cột, cột đôi, thanh ngang, đường), như bản vẽ 17; không dùng thư viện biểu đồ (thư
viện biểu đồ phổ biến nặng hàng trăm KB, cần ít kiểu, và màu, nhãn phải theo bản vẽ).

## Thiết kế

1. **Bảng tính sẵn `report_sales`** (data-model.md): một dòng mỗi dòng bán (dấu +) và mỗi dòng trả (dấu −). Doanh
   thu dòng = `amount − order_discount_share` (giảm giá đơn đã chia sẵn trên dòng từ 002); dòng trả = doanh thu dòng
   gốc × phần trả (`return_lines.amount` là tiền trả của khách, dùng thẳng). Giá vốn = `sale_lines.cost` (NULL = chưa
   có giá vốn, T5) × phần trả. Ngày = ngày giờ Việt Nam của `sale_orders.created_at` (lúc bán; đơn lùi ngày đã có
   created_at ngày cũ) hoặc `sale_returns.created_at`.
2. **Giữ đúng bằng trigger** (FR-1007, T13): đơn, dòng đơn, phiếu trả không sửa được (chỉ hủy đơn), nên trigger
   AFTER INSERT chạy ngay trên `sale_lines`, `return_lines`, `sale_orders`, `sale_returns` thêm dòng số liệu, và
   AFTER UPDATE OF status trên `sale_orders` (hủy) xóa dòng của đơn. Cùng giao dịch, mọi đường ghi (bán, đơn đặt
   phần giao, đổi trả, hủy, sau này nhập KiotViet) đều đúng mà không sửa gói sales. (Lúc lập kế hoạch định dùng
   trigger hoãn tới commit; đổi sang chạy ngay để test trong giao dịch đọc được số và không phải tính lại cả đơn.)
   Thu khác trên đơn: `report_charges` (phí, làm tròn của đơn; phí trả hàng và làm tròn của phiếu trả).
3. **Tính lại**: `thuantien reports rebuild [--check]`: tính lại toàn bộ vào bảng tạm, so với bảng đang có, in chỗ
   lệch; không `--check` thì thay. Hàm SQL `report_rebuild()` dùng chung với test.
4. **Gói `reports`**: `Filter` (từ, đến, gộp, khách, thầu, nhóm, món, người bán; `ParseFilter(url.Values)`,
   `Values()`), `Profit(ctx, c, f) (*ProfitReport, error)` (theo kỳ + cộng, chi phí, thu khác đọc `cash_entries`
   loại chi; T7), `By(ctx, c, f, dim, metric, sel []string, q string)` (bảng + dữ liệu biểu đồ: 10 cao nhất hoặc
   đường theo kỳ cho dòng chọn), `Expenses`, `CashDaily` (đọc `cashbook`), `DebtAging` (đọc công nợ 009),
   `Home(ctx, c, u, now)` (số trang chính, việc cần để ý theo quyền). Mọi tiền là `int64` đồng.
5. **Trang**: `GET /reports` (chuyển tới `/reports/profit`), `/reports/profit`, `/reports/by`, `/reports/expenses`,
   `/reports/cash`, `/reports/debts`; quyền `view_reports`. Ô lọc là một form `hx-get` `hx-trigger="change"`,
   `hx-push-url`, thay phần thân báo cáo; dữ liệu biểu đồ là JSON trong `<script type="application/json">`, `charts.js`
   vẽ khi htmx thay xong. Chọn dòng (T8): mỗi dòng là đường dẫn có `sel=` thêm hoặc bớt, nên chọn nằm trên đường dẫn,
   máy chủ là nơi tính; tối đa 8 kiểm ở máy chủ.
6. **Trang chính**: `GET /` đọc `reports.Home`; có `view_reports` thì bản đầy đủ, không thì bản rút gọn (T11). Sau
   đăng nhập `loginSubmit` chuyển theo quyền: `/`, `/sell`, `/deliveries`. Bỏ danh sách đường dẫn tạm (FR-1010).
7. **Xuất Excel**: gói `xlsx`: `Sheet{Name, Notes []string, Cols []Col{Label, Kind(text|money|qty|date|pct)},
   Rows [][]any}`, `Write(w io.Writer, s Sheet)`; `web.sendXLSX(w, r, name, s)` đặt tên file theo T12. Mỗi danh sách
   nhận `?format=xlsx`: cùng hàm lọc, bỏ phân trang, giới hạn 50.001 dòng (quá 50.000 → 422 kèm câu báo). Cột theo cột
   đang hiện (danh sách hàng dùng `columns.go`; các danh sách khác dùng cột cố định của trang), bỏ cột thiếu quyền.
   Nút "Xuất Excel" là mảnh template chung, thêm `format=xlsx` vào đường dẫn hiện tại.
8. **Quyền** (T1): `view_reports` trong `auth.Perms`, nhóm "Báo cáo"; migration thêm cho Giám đốc, Quản lý; menu
   "Báo cáo" chỉ hiện khi có quyền.

## Kiểm theo hiến pháp

- Đặc tả duyệt 28/12/2026 trước code. TDD theo tasks.md; test trình duyệt cho lọc, chọn dòng, biểu đồ, trang chính.
- Repo sạch: số liệu test là số giả, khách chỉ qua mã.
- Migration mới 00033, không sửa migration đã phát hành (00032 thuộc 0.10.0 chưa phát hành nhưng để nguyên).

## Rủi ro

- Constraint trigger chạy nhiều lần mỗi đơn (mỗi dòng một lần): hàm xóa-chèn theo đơn nên kết quả như nhau; chi phí
  nhỏ (đơn vài dòng). Đo đơn 200 dòng.
- Trigger quên một đường ghi mới sau này: test `report_rebuild --check` trên dữ liệu test mỗi gói bán hàng, và
  TestQT10_KhopChungTu so báo cáo với tính tay.
- Báo cáo 3 năm chậm: chỉ mục (ngày), (ngày, món), (ngày, khách); đo với 150.000 dòng giả (SC-1002).
- Xuất Excel 50.000 dòng tốn bộ nhớ: excelize ghi luồng (StreamWriter).
- Trigger số liệu báo cáo dựa vào việc đơn, dòng đơn, phiếu trả không sửa được (chỉ thêm, hủy). Làm "Sửa đơn" sau này
  thì phải sửa trigger; `thuantien reports rebuild -check` báo chỗ lệch (review 28/12/2026).
