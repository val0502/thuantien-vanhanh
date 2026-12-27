# Việc để lại cho các bản sửa nhỏ

Lỗi, rủi ro đã biết nhưng chưa sửa (hiếm, ít hại). Khi làm bản 0.x.y sửa lỗi, xem ở đây trước.
Mỗi dòng: bản phát hiện · mô tả · hậu quả · cách sửa gợi ý. Sửa xong thì gạch dòng, ghi bản đã sửa.
Lỗi nhỏ của từng đặc tả cũ còn ghi ở mục ghi chú cuối `specs/*/tasks.md`.

## Đang mở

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
