# Việc để lại cho các bản sửa nhỏ

Lỗi, rủi ro đã biết nhưng chưa sửa (hiếm, ít hại). Khi làm bản 0.x.y sửa lỗi, xem ở đây trước.
Mỗi dòng: bản phát hiện · mô tả · hậu quả · cách sửa gợi ý. Sửa xong thì gạch dòng, ghi bản đã sửa.
Lỗi nhỏ của từng đặc tả cũ còn ghi ở mục ghi chú cuối `specs/*/tasks.md`.

## Đang mở

- **0.10.0 · Quỹ tài khoản đã thôi dùng còn tiền không chuyển đi được** (review 28/12/2026, TC-01; CHỜ anh
  Dũng). Đặc tả trường hợp biên nói thẻ quỹ thôi dùng "hiện mờ tới khi tồn về 0, để chuyển quỹ đi", nhưng câu
  chuyện 4.2 nói "quỹ đã thôi dùng → báo"; code chặn cả quỹ đi lẫn quỹ đến, nên tồn của tài khoản thôi dùng nằm
  mãi trên thẻ và trong "Tổng các quỹ". Quỹ "chưa rõ tài khoản" (chuyển khoản cũ trước 0.10.0) cũng không chuyển
  đi được. Gợi ý: cho làm quỹ đi, chặn làm quỹ đến (sửa đặc tả 4.2, test `transfer_test.go`).
- **0.10.0 · Test chập chờn `TestTrinhDuyet_SoQuy_ChonNganHang`** (CI run 52149193206, 28/12/2026): lúc máy
  bận, bước bấm lại ô ngân hàng rồi gõ "hsbc" không ra HSBC sau 10 giây (lần khác "Could not find node"); chạy
  riêng thì qua. Có thể chữ gõ nối vào tên ngân hàng cũ thay vì thay chữ (bấm chọn hết chữ chạy trễ). Sửa: xem
  thứ tự sự kiện mousedown/click ở bank_pick.js, hoặc test xóa ô trước khi gõ.
- **0.10.0 · Điểm nhỏ từ review** (28/12/2026, TC-01):
  chốt quỹ tính lại sổ lúc lưu (có bán chen giữa lúc mở và lúc lưu thì lệch lưu khác lệch đã thấy; gợi ý gửi kèm
  số sổ đã thấy, đổi thì báo "sổ vừa đổi");
  kiểm quỹ tiền mặt sắp âm ở phiếu chi không khóa, hai phiếu cùng lúc có thể cùng qua (chỉ là cảnh báo);
  chuyển quỹ từ tiền mặt chưa cảnh báo âm như phiếu chi;
  trang Thiết lập, tab Tài khoản ngân hàng mở được với quyền Bán hàng (chỉ xem; sửa cần quyền chủ);
  thu ngân mở được phiếu chi, thu khác của mọi ngày qua đường dẫn mã phiếu;
  ô chọn tài khoản nuốt lỗi cơ sở dữ liệu (hiện "Chưa có tài khoản");
  bấm Lưu hai lần ở phiếu chi, chuyển quỹ tạo hai phiếu (như các biểu mẫu cũ);
  hoàn tiền đơn đặt (bớt hàng, khách không lấy) chọn sẵn tài khoản mặc định, không phải tài khoản đã thu;
  "Thu nợ" ở trang Công nợ cần quyền xem khách.

- **0.9.0 · Sổ địa chỉ giao: hai lần ghi cùng lúc** (review 27/12/2026, GH-08). Thêm địa chỉ từ khung chọn
  đúng lúc một đơn giao cùng địa chỉ đó của cùng khách vừa lưu xong: lần thêm gặp trùng khóa, khung chọn báo
  "Không lưu được (lỗi 500)" thay vì "đã chọn". Hai đơn hoàn thành cùng lúc khi sổ có 99 dòng có thể làm sổ
  thành 101 dòng (dòng cũ nhất bị ẩn khỏi danh sách). Không mất dữ liệu; bấm lại là được.
  Sửa: `delivery.Remember` khóa dòng khách (`lockCustomer`) như AddAddress; hoặc AddAddress, UpdateAddress coi
  lỗi trùng khóa (23505) là trùng, đọc lại dòng.

- **0.9.0 · CI: gói web gần hết giờ** (27/12/2026). Cả bộ test gói web (có trình duyệt) chạy hơn 70 phút
  trên GitHub; đã nới lên 100 phút (job 120). Sửa lâu dài: tách test trình duyệt ra job riêng chạy song song,
  hoặc chia gói web theo nhóm test.
- **0.9.0 · Test chập chờn `TestTrinhDuyet_BanHang_GhiChu`** (CI run 52121866058, 27/12/2026): "Could not find
  node with given id" ở `b.typeIn` ô ghi chú đơn khi CI chạy chậm (ô bị vẽ lại sau lần lưu trước). Trên máy chạy
  3 lần đều qua. Nếu lặp lại: tìm chỗ mảnh nháp vẽ lại ô ghi chú đơn trong lúc gõ (có thể là lỗi thật: mất chữ
  đang gõ).
