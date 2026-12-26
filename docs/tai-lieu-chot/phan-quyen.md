# Phân quyền: quyền, chức vụ, quyền riêng

**Trạng thái:** ĐANG CHỐT (mô hình đã chốt 12/12/2026; còn quyền mặc định và 3 câu hỏi nhỏ)
**Yêu cầu liên quan:** QT-01, QT-07, QT-08, PN-07

## Đã chốt (12/12/2026)

- **Quyền** là một việc tài khoản được làm trên hệ thống (vd bán hàng, xem giá vốn, cho nợ).
- **Chức vụ** là chức vụ hành chính trong công ty (vd chủ, quản lý, thu ngân, tài xế, công nhân).
  Mỗi chức vụ được gán một bộ quyền.
- Tài khoản có chức vụ nào thì có toàn bộ quyền của chức vụ đó. Đổi quyền của chức vụ thì mọi tài
  khoản có chức vụ đó đổi theo (trừ tài khoản đã có quyền riêng, xem dưới).
- Mỗi tài khoản có đúng **một** chức vụ.
- **Bộ quyền** là một đối tượng riêng, có mã (id) riêng. Mỗi chức vụ trỏ tới một bộ quyền.
- Mặc định, tài khoản dùng chung (trỏ tới) bộ quyền của chức vụ mình.
- **Quyền riêng:** khi sửa quyền cho một tài khoản, hệ thống sao bộ quyền của chức vụ thành một bộ
  quyền mới (id mới) chỉ của tài khoản đó; mọi thay đổi sau đó (thêm, bớt, sửa, xóa quyền) làm
  trên bộ mới. Bộ quyền của chức vụ và các tài khoản khác không bị ảnh hưởng.
- Hệ quả: tài khoản đã có quyền riêng **không** nhận thay đổi về sau của bộ quyền chức vụ.
- **Quản trị viên** không phải chức vụ riêng: là tài khoản có quyền "sửa thiết lập" và
  "sửa phân quyền". Mặc định chỉ chức vụ chủ có hai quyền này.
- Quyền là thiết lập; mọi thay đổi chức vụ, bộ quyền, quyền riêng có nhật ký (constitution,
  nguyên tắc IV, X, XIII).

## Còn hỏi (chốt khi viết đặc tả phân quyền)

- Có cần nút "trả về quyền của chức vụ" (bỏ bộ quyền riêng, trỏ lại bộ của chức vụ) không?
  Đề xuất: có.
- Đổi chức vụ của tài khoản đang có quyền riêng: giữ bộ riêng hay trả về bộ của chức vụ mới?
  Đề xuất: trả về bộ của chức vụ mới, có cảnh báo trước khi đổi.
- Khi sửa bộ quyền chức vụ, có cần báo danh sách tài khoản đang dùng quyền riêng (không nhận thay
  đổi) không? Đề xuất: có.
- Đơn đặt (005, anh Dũng 26/12/2026): bản 0.6.0 cho mọi tài khoản xem danh sách đơn đặt theo món, mọi tài
  khoản bán hàng bớt hàng, Khách không lấy, hoàn trả trước. Chia quyền chi tiết (ví dụ hoàn tiền chỉ người có
  quyền hủy đơn) khi làm đặc tả tài khoản, nhân viên.

## Để sau (future work)

- Quyền riêng có thời hạn (vd cho quản lý quyền duyệt giảm giá trong tuần anh Dũng đi vắng, hết
  hạn tự thu lại). Ghi ở MR-06.

## Quyền mặc định của các chức vụ

✓ = có quyền, ✗ = không, ? = chưa chốt.

| Quyền | Chủ | Quản lý | Thu ngân | Tài xế | Công nhân |
| --- | --- | --- | --- | --- | --- |
| Bán hàng, thu tiền | ✓ | ✓ | ✓ | ✗ | ✗ |
| Xem giá vốn | ✓ | ? | ? | ✗ | ✗ |
| Xem lãi, báo cáo lãi gộp | ✓ | ? | ✗ | ✗ | ✗ |
| Giảm giá vượt mức / duyệt | ✓ | ? | ✗ | ✗ | ✗ |
| Cho nợ / duyệt nợ | ✓ | ? | ✗ | ✗ | ✗ |
| Kiểm kho, điều chỉnh tồn | ✓ | ? | ✗ | ✗ | ✗ |
| Xem lương, hồ sơ nhân viên | ✓ | ✗ | ✗ | ✗ | ✗ |
| Sửa thiết lập (bảng giá, mẫu in, làm tròn) | ✓ | ? | ✗ | ✗ | ✗ |
| Sửa phân quyền (chức vụ, quyền riêng) | ✓ | ✗ | ✗ | ✗ | ✗ |
| Sửa danh mục hàng hóa (thêm, sửa, ngừng, xóa, nhập file) — thêm 12/12/2026 từ đặc tả 001 | ✓ | ? | ? | ✗ | ✗ |
