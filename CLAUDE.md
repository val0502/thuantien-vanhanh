# Hệ thống vận hành Thuận Tiến

Phần mềm bán hàng, hàng hóa, tồn kho cho cửa hàng vật liệu xây dựng
Thuận Tiến (Châu Phú, An Giang). Sẽ thay KiotViet. Chủ dự án: anh Dũng.

## Ngôn ngữ
- Trò chuyện, đặc tả, giao diện: tiếng Việt. Tên biến, hàm, bảng trong code: tiếng Anh.
- Gọi hàng hóa theo cách nhân viên cửa hàng gọi (tôn 4 dem 5, sắt hộp 20x40, cát chấm 4).

## Công nghệ (chốt 12/12/2026)
- Go + PostgreSQL; HTML dựng ở máy chủ + htmx, không SPA, giao diện đơn giản.
- Thư viện đã duyệt và lý do: specs/001-danh-muc-hang-hoa/research.md.

## Tài liệu gốc
- Yêu cầu: docs/yeu-cau.md. Mỗi yêu cầu có mã cố định (BH-01, KH-03…).
  Đặc tả, test, commit phải ghi mã yêu cầu liên quan.
- Dữ liệu mẫu thật: docs/du-lieu-mau/ (file xuất KiotViet đã ẩn danh; danh mục và phần còn
  thiếu ghi trong docs/du-lieu-mau/README.md).
- Dữ liệu nhạy cảm gốc: docs/du-lieu-nhay-cam/ (git bỏ qua, chỉ nằm trên máy).
- Tài liệu nghiệp vụ đã chốt (mẫu in, phân quyền, giao diện, triển khai): docs/tai-lieu-chot/.
  Tài liệu nội bộ (quy tắc giá, nội quy, lương, phí giao): docs/noi-bo/ (git bỏ qua, chỉ trên máy;
  thư mục làm việc khác phải chép sang). File có trạng thái CHƯA CHỐT là placeholder: không lấy
  làm luật, gặp thì hỏi anh Dũng rồi ghi câu trả lời vào đó.
- Repo phải giữ sạch để sau này công khai được: không đưa số tài khoản, số liệu lương, nội quy, quy
  tắc giá vào repo. Số liệu hệ thống dùng (tài khoản ngân hàng, bảng phí…) là thiết lập trong cơ sở
  dữ liệu, không làm giá trị mặc định trong code.
- Câu hỏi chưa trả lời: docs/yeu-cau.md, mục "Câu hỏi mở cho anh Dũng" (danh sách chung;
  chi tiết trong từng file docs/tai-lieu-chot/, docs/noi-bo/). Làm tới phần nào thì nhắc anh Dũng các câu của
  phần đó trước khi viết đặc tả. Anh trả lời xong: ghi vào tài liệu, đánh dấu [x] kèm ngày.
- Nguyên tắc dự án: constitution của Spec Kit (.specify/memory/constitution.md). Đọc trước khi làm;
  file này mâu thuẫn với constitution thì constitution thắng.

## Quy trình bắt buộc
1. Không viết code khi chưa có đặc tả đã được anh Dũng duyệt.
2. Đặc tả mơ hồ hoặc mâu thuẫn với docs/yeu-cau.md -> hỏi anh Dũng, không tự đoán.
3. Viết code theo TDD (skill superpowers:test-driven-development):
   test từ tiêu chí nghiệm thu -> chạy thấy đỏ -> code tối thiểu cho xanh -> dọn code.
4. Xong mỗi việc: review theo skill superpowers:requesting-code-review
   (đúng đặc tả trước, chất lượng code sau).
5. Phát hiện hành vi cần đổi -> sửa đặc tả trước, rồi kế hoạch, việc, code.
   Không sửa code để lệch khỏi đặc tả.
6. Không bao giờ xóa hoặc sửa test để cho test qua. Test sai thì báo anh Dũng.
7. Mỗi đặc tả có mục "API và MCP" (QT-09, chốt 22/12/2026): AI agent được đọc, làm gì; việc nào chờ duyệt.
8. Git theo mục "Git" bên dưới.

## Git
- Không làm trên main. Mỗi tính năng một nhánh; sửa lỗi fix/..., lỗi gấp hotfix/... từ tag đang chạy.
- Commit tại: đặc tả duyệt; kế hoạch + việc duyệt; mỗi việc xong (test xanh + review); sửa theo review.
  Đổi hành vi: commit đặc tả trước, code sau. Push sau mỗi commit.
- Không commit khi test đỏ, trừ commit wip: cuối ngày trên nhánh tính năng.
- Message: <loai>(<phan>): <mo ta khong dau> [<ma yeu cau>], dưới 72 ký tự.
  Loại: feat, fix, test, spec, refactor, db, chore, wip.
- Phiên bản 0.x.y tới ngày tắt hẳn KiotViet (tính năng tăng x, sửa lỗi tăng y). Tắt hẳn KiotViet
  (hết GĐ2) = 1.0.0; thu ngân bán thật từ hết GĐ1 vẫn là 0.x.
- Thay đổi cơ sở dữ liệu = migration mới đánh số; không sửa migration đã phát hành.
- Khi anh Dũng nói "release": kiểm checklist, mở pull request, squash merge vào main,
  ghi CHANGELOG.md (Thêm / Sửa / Thay đổi + mã yêu cầu), tag vX.Y.Z, push tag, tạo GitHub Release.

## Giới hạn
- Không đưa khóa bí mật, mật khẩu vào code hoặc repo (dùng .env, có trong .gitignore).
- Không đưa tên khách, số điện thoại thật, CCCD, hợp đồng lao động vào repo. Trong dữ liệu mẫu,
  đặc tả, test: khách chỉ xuất hiện qua mã khách hàng. Số liệu lương được dùng nguyên.
- Xuất lại file từ KiotViet: bỏ bản gốc vào docs/du-lieu-nhay-cam/, chạy
  tools/an_danh_hoa_don.py để tạo bản ẩn danh trong docs/du-lieu-mau/.
- Thêm thư viện mới phải nêu lý do trong kế hoạch.
- Chi phí chạy hằng tháng tối đa 250.000 đồng (ngang KiotViet).
