# Mô hình dữ liệu 009 (migration 00032_cashbook.sql)

## bank_accounts
id · bank_code TEXT (mã trong danh sách: VCB, VBA…; BIN có thể trùng giữa hai ví) · account_no TEXT (6–19 chữ số) · holder TEXT (1–80) ·
label TEXT (≤ 60, trống thì hiện tên ngân hàng + 4 số cuối) · is_default BOOL · active BOOL · created_at, created_by.
Duy nhất: (bank_code, account_no) khi active. Đúng một is_default trong các active (chỉ mục duy nhất một phần).

## Cột mới trên chứng từ cũ (NULL = không chuyển khoản hoặc chưa rõ tài khoản)
sale_orders.bank_account_id, sale_orders.cancel_refund_account_id, receipts.bank_account_id,
booking_payments.bank_account_id, sale_returns.bank_account_id (cả trả thêm và hoàn chuyển khoản), payouts.bank_account_id.

## payouts (mở rộng)
kind thêm 'expense'; category_id → cash_categories; vehicle_id → vehicles; employee_id → employees;
contractor_id → customers (is_contractor). kind='expense' thì category_id bắt buộc.

## other_receipts
id · code PT000001 · category_id · amount > 0 · method cash|transfer · bank_account_id · payer ≤ 120 · note ≤ 300 ·
created_at, created_by. Không sửa, không xóa.

## fund_transfers
id · code CQ000001 · from_account_id, to_account_id (NULL = tiền mặt; khác nhau) · amount > 0 · note ·
created_at, created_by. Không sửa, không xóa.

## cash_voids
doc_type ('payout','other_receipt','fund_transfer') · doc_id · reason (1–300) · voided_at, voided_by.
Khóa chính (doc_type, doc_id). Phiếu chi trả NCC, tiền xe không hủy ở đây (kiểm trong Go).

## cash_categories
id · kind 'in'|'out' · name (1–60, duy nhất không phân biệt hoa thường theo kind) · needs 'none'|'vehicle'|'employee'|
'contractor' · active · pos. Mầm sẵn theo T1.

## fund_openings
account_id (NULL = tiền mặt; duy nhất theo coalesce(account_id,0)) · amount (≥ 0 với tiền mặt; số âm cho phép với
tài khoản? không: ≥ 0) · as_of TIMESTAMPTZ · set_at, set_by.

## cash_closings
day DATE khóa chính · book_amount · counted ≥ 0 · diff = counted − book_amount · reason (bắt buộc khi diff ≠ 0) ·
closed_at, closed_by.

## view cash_entries
at, account_id, is_cash, amount (dương thu, âm chi), doc_type, doc_id, code, kind (sale, receipt, booking, return,
cancel, supplier, freight, expense, other_in, transfer), category_id, detail, actor_id, voided.

## Quyền mới
cash_slip "Lập phiếu thu chi", manage_cash "Quản lý quỹ", view_debts "Xem công nợ" (nhóm mới "Quỹ, công nợ").

## Thiết lập mới
cash.slip_limit: số tiền hoặc trống (trống = không giới hạn).
