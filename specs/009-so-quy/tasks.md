# Việc: Sổ quỹ, tài khoản ngân hàng, công nợ (009, 0.10.0)

TDD: mỗi việc viết test trước, chạy thấy đỏ, code cho xanh. Mã test `TestTC9_…` (gói), `TestTrinhDuyet_SoQuy_…`.

## Giai đoạn 1: nền

- [x] T001 Danh sách ngân hàng: `internal/vietqr/banks.json` (VietQR), `vietqr.Banks()`, `vietqr.Bank(bin)`,
  `vietqr.Match(text)` (T11), `BIN` cũ dùng `Match`. Lệnh `tools/capnhat-nganhang`. Test: 78 dòng, vcb → 970436,
  "Vietcombank", "ngân hàng ngoại thương" khớp; HSBC không tạo QR.
- [x] T002 Migration 00032 theo data-model.md: bảng, cột, trigger mặc định tài khoản, hàm hủy đơn mới, view
  cash_entries, quyền, loại mầm. Test: thêm tài khoản, chèn phiếu thu chuyển khoản không tài khoản → tài khoản mặc
  định; tài khoản thôi dùng → lỗi; hủy đơn đặt cancel_refund_account_id được.
- [x] T003 Gói `bankacct`: Add, Update, SetDefault, Deactivate, Reactivate, List, Active, Resolve, ImportLegacy.
  Test theo Câu chuyện 1.1–1.5, 1.9; T11.
- [x] T004 Quyền `cash_slip`, `manage_cash`, `view_debts` trong `auth.Perms`, nhóm "Quỹ, công nợ"; menu Sổ quỹ,
  Công nợ. Test: vai trò Thu ngân có cash_slip; Quản lý có cả ba.

## Giai đoạn 2: Câu chuyện 1 (P1)

- [x] T005 [US1] Thiết lập tab Tài khoản ngân hàng (`/settings/banks`), `bank_pick.js`; bỏ ba ô bank.* ở tab Cửa hàng.
  Test web 1.1–1.5; test trình duyệt ô chọn ngân hàng.
- [x] T006 [US1] Gắn tài khoản vào sales.Payment, ReceiptInput, CancelInput, ReturnInput, booking BookInput và tiền
  đơn đặt, purchasing PayInput, tiền xe (`BankAccountID *int64`, gọi Resolve). Test mỗi đường: chọn tài khoản B thì
  chứng từ ghi B; không chọn thì mặc định; tài khoản thôi dùng thì lỗi.
- [x] T007 [US1] Mảnh `acct_pick` trong mọi biểu mẫu có chuyển khoản; ô trả tiền có ô chọn và QR ngay
  (`GET /drafts/{id}/qr`); xem trước F9, hóa đơn in dùng tài khoản của đơn. Test web 1.6–1.8, 1.10; trình duyệt.

## Giai đoạn 3: Câu chuyện 2, 3 (P1)

- [x] T008 [US2] Gói `cashbook`: Book, Balances, số dư đầu (SetOpening). Test kịch bản độc lập Câu chuyện 2, mọi
  nguồn tiền (2.3), hủy (2.4), lọc (2.5), số dư đầu (2.7), SC-902.
- [x] T009 [US2] Trang `/cash` (thẻ quỹ, bảng, lọc), quyền 2.6; Thiết lập tab Sổ quỹ (số dư đầu). Test web.
- [ ] T010 [US3] Phiếu chi, phiếu thu khác, hủy phiếu, loại thu chi, hạn mức (cashbook + web + in). Test 3.1–3.9.

## Giai đoạn 4: Câu chuyện 4, 5, 6 (P2)

- [ ] T011 [US4] Chuyển quỹ. Test 4.1–4.3.
- [ ] T012 [US5] Chốt quỹ, lịch sử chốt. Test 5.1–5.4.
- [ ] T013 [US6] Trang Công nợ. Test 6.1–6.5.

## Giai đoạn 5: Câu chuyện 7 (P3)

- [ ] T014 [US7] Ô chọn ngân hàng ở hồ sơ nhân viên, nhà cung cấp (cột mới), khớp tên cũ. Test 7.1–7.2.

## Giai đoạn cuối

- [ ] T015 Test trình duyệt: bán chuyển khoản chọn tài khoản thấy QR; phiếu chi; chốt quỹ; công nợ. Ảnh chụp so
  bản vẽ 16. giao-dien.md mục sổ quỹ.
- [ ] T016 Review toàn nhánh (subagent), sửa; cả bộ CI; CHANGELOG 0.10.0 (chưa release khi anh chưa duyệt).
