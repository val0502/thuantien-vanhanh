# Phân quyền: quyền, chức vụ, quyền riêng

**Trạng thái:** ĐÃ CHỐT (mô hình chốt 12/12/2026; trả lời thêm 27/12/2026; dựng trong đặc tả 007, bản 0.8.0)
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

## Trả lời 27/12/2026 (anh Dũng, trước khi viết đặc tả tài khoản, phân quyền)

- [x] Không có trang tự đăng ký. Chỉ người quản lý (chủ) hoặc admin tạo tài khoản cho người khác.
- [x] Hệ thống có sẵn các vai trò mặc định kèm quyền mặc định. Tạo tài khoản phải chọn một vai trò có sẵn hoặc
  tạo vai trò mới; chọn vai trò thì tài khoản nhận quyền của vai trò. Quản lý sửa quyền riêng cho một tài khoản
  được, quyền riêng ưu tiên hơn quyền của vai trò.
- [x] Mục A (3 câu dưới): đồng ý cả ba đề xuất.
- [x] Tên vai trò cao nhất: "Chủ" nghe không chuyên nghiệp; cân nhắc "Giám đốc" hoặc "Quản lý". Thêm Thủ kho.
  Bảng quyền mặc định đề xuất (ghi dưới) tạm ổn.
- [x] Áp dụng phân quyền phải đủ: không sót mục nào, thiết lập được, giao diện ẩn/hiện/đổi theo quyền của
  tài khoản.
- [x] Nhân viên nghỉ: đánh dấu ngưng làm việc, hệ thống tự tắt quyền, ẩn, gỡ những chỗ đang gắn với người đó
  để cửa hàng chạy bình thường.
- [x] Nhân viên là hồ sơ riêng, có thể không có tài khoản. Có tài khoản thì nối với hồ sơ nhân viên; xem chi
  tiết nhân viên thấy tài khoản của người đó. Mỗi nhân viên tối đa một tài khoản; tài khoản không bắt buộc nối
  với nhân viên.
- [x] Có tài khoản quản trị đứng tên công ty (PN-07).
- [x] Chưa cho tài khoản máy (AI agent): làm sau API và MCP.
- [x] Nhật ký: chủ và admin xem. Admin là người quản lý hệ thống thuê sau này (khi anh đi xa), hiện chưa có.
- [x] Lượt hai (đồng ý mọi đề xuất, 27/12/2026):
  - Quyền riêng tính theo **từng quyền**: mỗi quyền của tài khoản là theo vai trò / bật riêng / tắt riêng; quyền
    không sửa riêng vẫn đổi theo vai trò. Thay cách "chép cả bộ quyền" chốt 12/12/2026.
  - Tách **vai trò** (của tài khoản, quyết định quyền) và **chức vụ** (của hồ sơ nhân viên, việc làm ở cửa hàng).
    Tạo tài khoản cho nhân viên thì gợi ý vai trò theo chức vụ. Tài khoản quản trị công ty không nối nhân viên.
  - Vai trò mặc định: Giám đốc (mọi quyền), Quản lý, Thu ngân, Thủ kho, Quản trị hệ thống (sửa thiết lập, sửa
    phân quyền, xem nhật ký; không giá vốn, lãi; chưa gán ai). Tài xế, công nhân thường không có tài khoản.
  - Danh sách người đi giao (004) gộp vào hồ sơ nhân viên; chuyển tự động, giữ lịch sử chuyến.
  - Ngưng làm việc: khóa tài khoản, đăng xuất mọi máy, bỏ khỏi ô chọn, lịch sử giữ tên; việc đang dở (nháp,
    chuyến chưa giao, phiếu kiểm mở) liệt kê để quản lý chọn người thay hoặc bỏ gán; không tự xóa.
  - Không sót quyền: một danh sách quyền duy nhất; test quét mọi đường dẫn phải khai quyền; mỗi quyền có test
    giao diện ẩn/mờ và test gọi thẳng đường dẫn bị máy chủ từ chối (chống người biết đường dẫn gọi thẳng).
  - Bảo mật đăng nhập: đặt lại mật khẩu, khóa, đổi quyền thì đăng xuất mọi máy; sai 5 lần liền khóa 15 phút;
    mật khẩu ít nhất 8 ký tự.
  - Chuyển tài khoản cũ: chủ → Giám đốc, nhân viên → Thu ngân.

### Trả lời thêm 27/12/2026 (sau review bản 0.8.0)

- [x] Người có quyền Sửa phân quyền chỉ đặt lại mật khẩu, mở khóa được tài khoản mà mọi quyền của nó mình cũng có.
- [x] Người (tài xế, phụ xe…) chỉ quản lý ở một nơi: Nhân sự → Nhân viên. Trang Xe, người đi giao chỉ còn xe.
- [x] Tên cửa hàng mặc định để trống; là một thiết lập, cài khi lắp hệ thống.

## Còn hỏi (chốt khi viết đặc tả phân quyền)

- [x] (Đồng ý đề xuất 27/12/2026) Có cần nút "trả về quyền của chức vụ" (bỏ bộ quyền riêng, trỏ lại bộ của chức vụ) không?
  Đề xuất: có.
- [x] (Đồng ý đề xuất 27/12/2026) Đổi chức vụ của tài khoản đang có quyền riêng: giữ bộ riêng hay trả về bộ của chức vụ mới?
  Đề xuất: trả về bộ của chức vụ mới, có cảnh báo trước khi đổi.
- [x] (Đồng ý đề xuất 27/12/2026) Khi sửa bộ quyền chức vụ, có cần báo danh sách tài khoản đang dùng quyền riêng (không nhận thay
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
