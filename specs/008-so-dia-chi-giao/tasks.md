# Việc: Sổ địa chỉ giao của khách

**Đầu vào**: spec.md, plan.md, bản vẽ 15

**Trạng thái**: Đã duyệt 27/12/2026

Luật chung: mỗi việc test trước, chạy thấy đỏ, rồi code (constitution II). Tên test ghi mã tiêu chí
(`TestGH8_<câu chuyện>_<tiêu chí>_…`). Test phải bắt được cách làm sai hợp lý (biên ghi trong từng việc). Mỗi việc
xong: chạy cả gói đụng tới, thử phá code thấy test đỏ, commit, push.

## Phase 1: Nền

- [x] T001 Migration `internal/db/migrations/00031_customer_addresses.sql` (plan.md "Dữ liệu"), có chuyển dữ liệu.
  Test `internal/db`: UNIQUE (khách, addr_key) chặn " Ấp 3 " và "ấp  3"; xóa khách xóa sổ; chuyển dữ liệu: khách có
  3 đơn giao (2 cùng địa chỉ khác hoa thường, 1 đơn hủy) + 1 đơn đặt + 1 đơn đặt Khách không lấy → sổ 2 dòng, dòng
  trùng giữ SĐT, mã đơn của đơn mới hơn; địa chỉ trống không vào; Down chạy được.
- [x] T002 Gói `delivery` `book.go`: `Book`, `AddAddress`, `UpdateAddress`, `DeleteAddress`, `Remember`, `LastUsed`;
  `PastAddresses` gọi `Book`. Test: thứ tự mới trước theo dùng/thêm; lọc q không phân biệt hoa thường, dấu cách;
  cả sổ (100 dòng); dòng địa chỉ khách chỉ khi chưa trùng; thêm trùng trả bool đã có, không thêm dòng; thiếu ô, quá 300/30
  ký tự, dòng thứ 101 → `*InputError`; sửa trùng dòng khác bị chặn, sửa chính nó (đổi hoa thường) được; không có
  quyền sell → `*auth.ForbiddenError`; nhật ký thêm, sửa (từ → sang), xóa; hai giao dịch thêm cùng địa chỉ → một
  dòng; `Remember` không lùi `used_at` khi gọi với lúc cũ hơn; `LastUsed` bỏ dòng chưa dùng.

## Phase 2: Câu chuyện 1, 4 - Dùng sổ lúc bán (P1)

- [x] T003 `Remember` ở `CreateForOrder`, lập đơn đặt, khung Sửa Chờ giao; `sales.suggestShipping` dùng `LastUsed`.
  Test: đơn giao Hoàn thành với địa chỉ không có trong sổ → vào sổ (1.9); đơn thứ hai cùng địa chỉ → `used_code` đổi, không
  thêm dòng (1.10); thêm địa chỉ mới rồi mở nháp mới → điền sẵn vẫn là đơn gần nhất (FR-805); khách lẻ không ghi
  sổ (1.11); test điền sẵn cũ của 004, 005 còn xanh.
- [x] T004 Web: `GET /customers/{id}/addresses?q=` từ sổ, dòng `+ Thêm địa chỉ mới`; `POST /customers/{id}/addresses`.
  Test: danh sách có dòng Thêm; lọc q; thêm → 200, sổ có dòng, nháp không đổi gì khác; trùng → lời báo "đã có trong
  sổ, đã chọn"; thiếu ô → 422 lời báo; tài khoản không có sell → 403; khách không có → 404.
- [x] T005 Màn bán hàng: ô địa chỉ thành ô bấm hiện đủ chữ (1.2), khung chọn `addr_pick.js` (1.3–1.8), khách lẻ là ô
  nhiều dòng (1.11); đơn đặt dùng chung. Test trình duyệt `TestTrinhDuyet_SoDiaChi_BanHang`: địa chỉ 150 ký tự hiện
  đủ trong ô (không cắt); bấm ô và Enter mở khung, con trỏ ở ô tìm; gõ lọc, ↓ Enter chọn → ô và SĐT đổi, khung đóng;
  Esc không đổi; thêm địa chỉ → được chọn, bỏ nháp, nháp mới cho khách đó có dòng vừa thêm (1.7); tìm không khớp +
  Enter mở phần thêm với chữ đã gõ; trùng chọn dòng cũ (1.8); khách lẻ không có khung.

## Phase 3: Câu chuyện 2 - Trang Khách hàng (P1)

- [x] T006 Mục Địa chỉ giao trong khung chi tiết khách; sửa, xóa (`POST …/{aid}`, `…/{aid}/delete`), thêm. Test web:
  mục hiện đúng số dòng, "Chưa có địa chỉ giao nào."; sửa trùng → báo, không đổi; xóa → hóa đơn cũ vẫn in địa chỉ
  cũ (2.5); dòng của khách khác (aid không thuộc khách id) → 404; nhật ký khách có dòng "Địa chỉ giao". Test trình
  duyệt `TestTrinhDuyet_SoDiaChi_KhachHang`: sửa tại chỗ, Xóa có hỏi, Hủy không đổi.

## Phase 4: Câu chuyện 3 - Chờ giao (P2)

- [x] T007 Khung Sửa trên thẻ Chờ giao dùng cùng ô bấm và khung chọn (thay ô gõ, hàng nút "Địa chỉ cũ:"). Test web:
  khung Sửa có ô bấm; lưu → địa chỉ vào sổ (3.2); test trình duyệt chọn địa chỉ trong khung Sửa. Thay test cũ có kiểm hàng nút "Địa chỉ cũ:" (ghi tên test trong
  commit).

## Phase 5: Xong

- [ ] T008 Ảnh chụp so bản vẽ 15; giao-dien.md thêm mục sổ địa chỉ; review toàn nhánh (subagent), sửa theo review;
  cả bộ CI; anh Dũng thử.
