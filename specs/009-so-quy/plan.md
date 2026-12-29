# Kế hoạch: Sổ quỹ, tài khoản ngân hàng, công nợ

**Nhánh**: `feat/so-quy` · **Đặc tả**: spec.md · **Bản vẽ**: ban-ve-16-so-quy.html · Bản 0.10.0

## Tóm tắt

Thêm tài khoản ngân hàng (bảng mới), danh sách ngân hàng VietQR nhúng trong gói `vietqr`, gắn tài khoản vào mọi
khoản chuyển khoản, sổ quỹ đọc từ một view gộp mọi chứng từ tiền, phiếu chi chung (mở rộng `payouts`), phiếu thu
khác, chuyển quỹ, số dư đầu, chốt quỹ, trang Công nợ.

## Bối cảnh kỹ thuật

Go + PostgreSQL + htmx như cũ. **Không thêm thư viện.** Danh sách ngân hàng: file JSON công khai của VietQR
(api.vietqr.io/v2/banks) nhúng bằng `embed`; lệnh `go run ./tools/capnhat-nganhang` tải lại (chỉ người làm phần mềm).

## Thiết kế

1. **Gói `bankacct`** (mới): tài khoản ngân hàng (thêm, sửa, mặc định, thôi dùng, danh sách), `Resolve(ctx, tx,
   id *int64, transfer int64) (*int64, error)`: không chuyển khoản → nil; có id → phải đang dùng; không id → mặc định
   (hoặc nil khi chưa có tài khoản, T5). Gói sales, booking, purchasing, cashbook gọi `Resolve` trước khi ghi.
2. **Chốt chặn trong cơ sở dữ liệu**: trigger BEFORE INSERT trên receipts, booking_payments, sale_orders,
   sale_returns, payouts, other_receipts: có chuyển khoản mà tài khoản trống thì lấy tài khoản mặc định; tài khoản
   thôi dùng thì báo lỗi. Đường ghi nào lỡ quên `Resolve` vẫn có tài khoản. Hủy đơn: cột `cancel_refund_account_id`,
   hàm `sale_orders_cancel_only` viết lại cho phép cột mới.
3. **Hủy phiếu**: bảng `cash_voids (doc_type, doc_id)` thay vì sửa chứng từ (chứng từ vẫn không sửa được, các
   trigger cũ giữ nguyên).
4. **Sổ quỹ**: view `cash_entries` (UNION ALL mọi nguồn, Câu chuyện 2.3), mỗi dòng: lúc, quỹ (`account_id`, NULL =
   tiền mặt khi `is_cash`, NULL khi không là "chưa rõ tài khoản"), số tiền có dấu, loại chứng từ, mã, loại thu chi,
   nội dung, người, đã hủy. Gói `cashbook` đọc view: `Book(ctx, c, fund, from, to, kind)`, `Balances(ctx, c, at)`.
5. **Phiếu chi**: `payouts.kind` thêm `expense`, cột `category_id`, `vehicle_id`, `employee_id`, `contractor_id`.
   Chung bộ đếm PC. Phiếu thu khác: bảng `other_receipts` (PT). Chuyển quỹ: `fund_transfers` (CQ). Loại thu chi:
   `cash_categories` (mầm sẵn T1 trong migration).
6. **Số dư đầu** `fund_openings`, **chốt quỹ** `cash_closings` (một dòng mỗi ngày; chốt lại thì cập nhật dòng,
   nhật ký giữ lần cũ).
7. **Quyền** (T6): `cash_slip`, `manage_cash`, `view_debts`; migration thêm vào vai trò Thu ngân, Quản lý.
8. **Ô trả tiền**: `GET /drafts/{id}/qr?account=&amount=` trả mảnh QR (giữ mã đơn như xem trước F9), sell.js gọi
   khi đổi kiểu trả, tài khoản, số tiền chuyển khoản (chờ 250 ms). Mảnh `acct_pick` dùng chung cho mọi biểu mẫu thu
   chi có chuyển khoản (ẩn khi có ≤ 1 tài khoản).
9. **Thiết lập**: thêm tab "Tài khoản ngân hàng" và "Sổ quỹ" (loại, hạn mức `cash.slip_limit`, số dư đầu). Ba ô
   bank.* cũ bỏ khỏi tab Cửa hàng; lúc chạy máy chủ, `bankacct.ImportLegacy` chuyển một lần (T11).
10. **Ô chọn ngân hàng**: `bank_pick.js` (ô gõ tìm, danh sách) dùng ở Thiết lập, hồ sơ nhân viên, nhà cung cấp.
    Nhà cung cấp thêm cột ngân hàng. Nhân viên thêm `bank_bin`; tên cũ khớp lúc hiện (T11).
11. **Công nợ**: `GET /debts?tab=customers|suppliers` đọc `sale_order_balances`, `purchase` còn nợ.
12. **In phiếu**: `/cash/slips/{code}/print` khổ hóa đơn.

## Kiểm theo hiến pháp

- Đặc tả trước code: anh cho làm trước, duyệt sau (ghi trong docs/yeu-cau.md).
- TDD: mỗi việc test trước (tasks.md). Test trình duyệt cho ô trả tiền, sổ quỹ, phiếu, chốt.
- Repo sạch: số tài khoản trong test, bản vẽ là số giả; danh sách ngân hàng là dữ liệu công khai.
- Migration mới 00032, không sửa migration cũ.

## Rủi ro

- View gộp chậm khi nhiều năm dữ liệu: lọc theo lúc trước khi gộp (mỗi nhánh UNION có điều kiện lúc), chỉ mục
  created_at. Đo với 50.000 dòng giả; chậm thì làm bảng sổ riêng ở bản sau (ghi docs/viec-de-lai.md).
- Nhiều đường ghi tiền: trigger mặc định ở mục 2 đỡ chỗ quên; test SC-902 gộp mọi nguồn so với chứng từ.
