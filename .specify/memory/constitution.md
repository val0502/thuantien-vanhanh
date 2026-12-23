# Hệ thống vận hành Thuận Tiến Constitution

Hệ thống bán hàng, hàng hóa, tồn kho cho cửa hàng vật liệu xây dựng Thuận Tiến (Châu Phú,
An Giang), thay KiotViet. Chủ dự án: anh Dũng.

## Core Principles

### I. Đặc tả là gốc

- Đặc tả đã được anh Dũng duyệt là nguồn đúng duy nhất cho hành vi của hệ thống.
- KHÔNG viết code khi chưa có đặc tả đã duyệt.
- Mọi thay đổi hành vi MUST bắt đầu bằng sửa đặc tả, rồi kế hoạch, việc, cuối cùng mới code.
- Code không khớp đặc tả là lỗi, kể cả khi code "hợp lý hơn". Muốn đổi thì sửa đặc tả trước.

Lý do: người bảo trì sau và người quản lý mới chỉ có đặc tả để biết hệ thống phải làm gì.

### II. Test trước (TDD), bắt buộc (KHÔNG THƯƠNG LƯỢNG)

- Mỗi tiêu chí nghiệm thu MUST có ít nhất một test tự động.
- Test MUST được viết và chạy thấy đỏ trước khi viết code; sau đó code tối thiểu cho xanh, rồi
  dọn code.
- KHÔNG gộp vào nhánh chính khi còn test đỏ.
- KHÔNG xóa, sửa hoặc bỏ qua test để test qua. Test nghi là sai MUST báo anh Dũng.

Lý do: sai một phép quy đổi hay giá vốn là sai tiền thật; test là lưới an toàn duy nhất khi
sửa code.

### III. Tiêu chí nghiệm thu "Khi… thì…" với số liệu thật

- Mỗi đặc tả MUST có tiêu chí nghiệm thu viết dạng "Khi… thì…", dùng số liệu thật của cửa
  hàng (tên hàng theo cách nhân viên gọi, giá, đơn vị, số lượng lấy từ `docs/du-lieu-mau/`).
  Ví dụ dạng: "Khi bán 2 cây sắt hộp 20x40 dày 1 ly giá lẻ thì tổng tiền = …".
- Mỗi đặc tả MUST ghi mã yêu cầu trong `docs/yeu-cau.md` (vd BH-01, KH-03, PN-01). Test và commit
  cũng ghi mã này.
- Tên khách, số điện thoại (khách và người nhận) và CCCD MUST được ẩn danh trước khi đưa vào đặc
  tả, test hoặc repo (thay bằng tên giả, số giả có cùng dạng). Số liệu lương được dùng nguyên.
- Thiếu số liệu thật để viết tiêu chí nghiệm thu thì MUST báo anh Dũng bổ sung vào `docs/`,
  không tự bịa số.

Lý do: tiêu chí cụ thể bằng số thật thì anh Dũng duyệt được, và test viết thẳng ra được.

### IV. Toàn vẹn dữ liệu

- Tồn kho, công nợ, sổ quỹ MUST luôn khớp nhau; có báo cáo đối chiếu cuối ngày (PN-04).
- Mọi thay đổi số lượng hàng hoặc tiền CHỈ đi qua chứng từ: hóa đơn, phiếu nhập, phiếu cắt,
  phiếu kiểm kho, phiếu thu chi (và các chứng từ đặc tả sau này định nghĩa). KHÔNG sửa thẳng con
  số tồn, nợ, quỹ.
- Một chứng từ và mọi thay đổi số liệu nó gây ra MUST được ghi trong cùng một giao dịch: hoặc đủ
  cả, hoặc không gì cả.
- KHÔNG xóa cứng dữ liệu nghiệp vụ; hủy thì đánh dấu hủy (kèm người hủy, lý do), và chứng từ hủy
  MUST hoàn lại đúng số đã đổi.
- Mọi thao tác thay đổi dữ liệu MUST ghi nhật ký: ai, làm gì, lúc nào (QT-02).
- Chứng từ lưu giá trị tại thời điểm lập (tên hàng, giá, đơn vị); đổi mã, tên, giá sau đó KHÔNG
  làm sai chứng từ cũ (HH-08).
- Thay đổi cơ sở dữ liệu MUST là migration mới đánh số; không sửa migration đã phát hành.

Lý do: cổng qua GĐ1 là lệch tồn và tiền bằng 0 khi đối chiếu với KiotViet; chứng từ là cách duy
nhất để giải thích mọi con số.

### V. Tiền, số lượng và đơn vị tính

- Tiền MUST lưu và tính bằng số nguyên đồng (VND). KHÔNG dùng số thực dấu phẩy động cho tiền.
- Số lượng MUST dùng kiểu thập phân chính xác (không dùng số thực dấu phẩy động) và MUST luôn đi
  kèm đơn vị tính; không có số lượng trần không đơn vị.
- Quy đổi đơn vị (kg ↔ cây ↔ m, hộp ↔ que, thùng ↔ viên ↔ m²…) và làm tròn giá MUST nằm ở một
  chỗ duy nhất trong code; mọi nơi khác gọi vào đó.
- Quy tắc làm tròn giá là một thiết lập do quản trị viên chỉnh (nguyên tắc XIII), không viết cứng
  trong code; giá trị mặc định lấy từ tài liệu đã chốt (nguyên tắc XII). Mỗi quy tắc làm tròn
  MUST có test.

Lý do: VLXD bán theo nhiều đơn vị (cây, mét, kg, m²); quy đổi rải rác là nguồn lệch tiền khó tìm.

### VI. Dữ liệu thiết kế để mở rộng

- Không bắt buộc làm sẵn mọi bảng dữ liệu từ đầu. Nhưng thiết kế dữ liệu MUST cho phép thêm sau
  các khái niệm đã biết — lô hàng, phần dư sau khi cắt, công trình, người liên quan (chủ nhà, thầu,
  thợ, người trả tiền, người dẫn khách), chuyến giao — mà không phải sửa hay làm sai dữ liệu cũ.
- Mỗi kế hoạch MUST ghi rõ khái niệm nào trong danh sách trên sẽ nối vào chỗ nào khi được thêm.
- Giao diện và luồng xử lý chỉ làm cho giai đoạn đang làm; không xây trước tính năng chưa tới.

Lý do: thêm lô hay công trình vào dữ liệu đã có hàng nghìn đơn là đắt và dễ sai nếu thiết kế
không chừa đường; KiotViet thất bại đúng ở chỗ thiếu các cấu trúc này.

### VII. Thu ngân trước

- Bán một đơn 5 dòng hàng MUST không chậm hơn KiotViet (M6, PN-01).
- Tìm hàng gõ không dấu MUST ra kết quả dưới 1 giây, theo cách nhân viên gọi hàng (BH-01).
- Giao diện MUST bằng tiếng Việt; chỉ bắt buộc trường thật cần (PN-02).
- Thay đổi nào chạm màn hình bán MUST đo lại thời gian bán trước khi gộp.

Lý do: thu ngân chậm hơn thì nhân viên quay lại KiotViet và bỏ trống thông tin.

### VIII. Mất mạng không mất đơn

- Mất mạng MUST không làm mất đơn: có cách bán tiếp (ngoại tuyến) hoặc nhập bù khi có mạng lại
  (PN-03).
- Đơn nhập bù MUST giữ thời điểm bán thật và đi qua đúng chứng từ như đơn thường (nguyên tắc IV).
- Cách cụ thể (ngoại tuyến hay phiếu tay nhập bù) do đặc tả chọn và anh Dũng duyệt.

Lý do: cửa hàng không được ngừng bán ngày nào vì hệ thống mới.

### IX. Đơn giản, dễ bảo trì

- Công nghệ MUST phổ biến, có tài liệu; ít thư viện. Thêm thư viện hoặc dịch vụ mới MUST nêu lý
  do trong kế hoạch.
- Một lập trình viên mới MUST tiếp quản được trong một tuần chỉ bằng code và tài liệu (PN-10).
- Tổng chi phí chạy hằng tháng (máy chủ, cơ sở dữ liệu, tên miền, API, sao lưu…) MUST không quá
  250.000 đồng/tháng, ngang chi phí KiotViet hiện tại (PN-09).
- Chọn cách đơn giản nhất đạt đặc tả; độ phức tạp thêm MUST được giải trình trong kế hoạch.

Lý do: anh Dũng muốn rút khỏi vận hành; tiền mặt eo hẹp.

### X. Bảo mật

- Mỗi người một tài khoản. Quyền là việc tài khoản được làm; chức vụ là chức vụ hành chính
  (chủ, quản lý, thu ngân, tài xế, công nhân…). Mỗi chức vụ mang một bộ quyền, áp cho mọi tài
  khoản có chức vụ đó; nhân viên cần khác thì gán quyền riêng cho tài khoản đó (QT-01, QT-08).
  Chức vụ và quyền là thiết lập, chỉ người có quyền sửa phân quyền mới chỉnh được (nguyên tắc XIII).
- Xem giá vốn, lãi và dữ liệu nhạy cảm (lương, CCCD, hợp đồng) là các quyền riêng biệt, bật/tắt
  được. Mặc định khi tạo chức vụ mới: không có các quyền này (PN-07, NS-01).
- Mọi kiểm tra quyền MUST làm ở máy chủ; ẩn nút trên giao diện không được tính là phân quyền.
- KHÔNG để khóa bí mật, mật khẩu trong code hoặc repo; dùng `.env`, có trong `.gitignore`.
- KHÔNG đưa tên khách, số điện thoại thật, CCCD, hợp đồng lao động vào repo; dữ liệu đó chỉ nằm
  trong `docs/du-lieu-nhay-cam/`, thư mục này không bao giờ được commit.
- Thao tác vượt quyền (giảm giá vượt mức, cho nợ) MUST có người có quyền duyệt.
- AI agent (QT-09) là một loại tài khoản: khóa riêng, thu hồi được, quyền cấp theo từng phần như nhân
  viên, mọi việc ghi nhật ký đứng tên agent. Mặc định agent chỉ đọc; ghi phải chờ người duyệt, trừ khi
  đặc tả của phần đó cho phép rõ; việc dính tiền agent chỉ soạn, người xác nhận.

Lý do: dữ liệu nhân viên và khách là dữ liệu thật của người thật; giá vốn lộ ra là mất lợi thế
bán hàng.

### XI. Phát hành nhỏ

- Mỗi bản phát hành MUST nhỏ, có số phiên bản và ghi thay đổi trong `CHANGELOG.md` (kèm mã yêu
  cầu).
- Mỗi bản MUST qua nghiệm thu bằng dữ liệu thật (file xuất KiotViet) trước khi dùng ở cửa hàng.
- Chỉ làm việc thuộc giai đoạn đang làm (GĐ trong `docs/yeu-cau.md`); mỗi vòng 1–2 tuần ra một
  phần dùng được.

Lý do: làm nhỏ, kiểm bằng số thật thì sai sót lộ sớm, khi còn rẻ để sửa.

### XII. Luật nghiệp vụ lấy từ tài liệu đã chốt

- Luật nghiệp vụ (quy tắc giá, mẫu chứng từ, nội quy, phiếu lương, phân quyền) MUST lấy từ tài
  liệu đã chốt trong `docs/tai-lieu-chot/` hoặc `docs/noi-bo/` (tài liệu nội bộ, git bỏ qua; sửa
  23/12/2026); đặc tả MUST dẫn nguồn. File ghi CHƯA CHỐT là
  placeholder, không phải luật.
- KHÔNG tự đặt luật nghiệp vụ. Thiếu, mơ hồ hoặc mâu thuẫn MUST hỏi anh Dũng, rồi ghi câu trả lời
  vào đặc tả.

Lý do: luật sai mà chạy tự động thì sai đều trên mọi đơn.

### XIII. Cấu hình được, không viết cứng

- Những gì cửa hàng có thể đổi mà không cần lập trình viên MUST là thiết lập do quản trị viên
  chỉnh, không viết cứng trong code. Tối thiểu gồm: quy tắc làm tròn giá, quyền theo chức vụ và
  quyền riêng, mẫu phiếu in. Đặc tả từng tính năng MUST nói rõ phần nào là thiết lập.
- Mỗi thiết lập MUST có giá trị mặc định lấy từ tài liệu đã chốt, để hệ thống chạy được ngay khi
  chưa ai chỉnh.
- Đổi thiết lập MUST ghi nhật ký (ai, đổi gì từ giá trị nào sang giá trị nào, lúc nào) và KHÔNG
  làm đổi chứng từ đã lập (nguyên tắc IV).
- Chỉ thêm thiết lập khi có nhu cầu thật; không biến mọi thứ thành tùy chọn.

Lý do: cửa hàng đổi quy tắc giá, người, mẫu in thường xuyên; mỗi lần đổi mà phải sửa code thì
lại phụ thuộc một người (nguyên tắc IX).

## Ràng buộc nghiệp vụ và kỹ thuật

- Ngôn ngữ: trò chuyện, đặc tả, giao diện bằng tiếng Việt. Tên biến, hàm, bảng trong code bằng
  tiếng Anh.
- Hàng hóa gọi theo cách nhân viên cửa hàng gọi (tôn 4 dem 5, sắt hộp 20x40, cát chấm 4).
- KiotViet không có API: dữ liệu chuyển sang bằng file xuất KiotViet (PN-11). Trước ngày chuyển,
  KiotViet là nơi nhập liệu chính; hệ thống mới chạy song song 2–4 tuần để đối chiếu.
- Thiết bị: thu ngân trên máy tính quầy; tài xế, công nhân, chủ trên điện thoại Android phổ thông,
  ưu tiên không cần cài ứng dụng (PN-05). In trên máy in hiện có (PN-06).
- Sao lưu tự động mỗi ngày, khôi phục được trong 1 ngày (PN-08, QT-05).
- Ngoài phạm vi: kế toán, thuế, BHXH chỉ xuất số liệu, không tự tính.

## Quy trình phát triển và cổng chất lượng

- Luồng Spec Kit: specify → (clarify) → plan → tasks → implement. Anh Dũng duyệt đặc tả, rồi
  duyệt kế hoạch + việc, trước khi code.
- Xong mỗi việc: review theo `superpowers:requesting-code-review`, đúng đặc tả trước, chất lượng
  code sau.
- Git:
  - Không làm trên `main`. Mỗi tính năng một nhánh; sửa lỗi `fix/...`; lỗi gấp `hotfix/...` từ
    tag đang chạy.
  - Commit tại: đặc tả duyệt; kế hoạch + việc duyệt; mỗi việc xong (test xanh + review); sửa theo
    review. Đổi hành vi: commit đặc tả trước, code sau. Push sau mỗi commit.
  - Không commit khi test đỏ, trừ commit `wip:` cuối ngày trên nhánh tính năng.
  - Message: `<loai>(<phan>): <mo ta khong dau> [<ma yeu cau>]`, dưới 72 ký tự. Loại: feat, fix,
    test, spec, refactor, db, chore, wip.
- Phiên bản phần mềm 0.x.y tới ngày tắt hẳn KiotViet (tính năng tăng x, sửa lỗi tăng y). Tắt hẳn
  KiotViet (hết GĐ2) = 1.0.0; thu ngân bán thật từ hết GĐ1 vẫn là 0.x (làm rõ 12/12/2026).
- Release (khi anh Dũng nói "release"): kiểm checklist (gồm nghiệm thu bằng file xuất KiotViet),
  mở pull request, squash merge vào `main`, ghi `CHANGELOG.md` (Thêm / Sửa / Thay đổi + mã yêu
  cầu), tag `vX.Y.Z`, push tag, tạo GitHub Release.

- Mỗi đặc tả (từ 22/12/2026) MUST có mục "API và MCP" (QT-09): agent được đọc gì, được làm gì, việc
  nào làm ngay, việc nào chờ người duyệt. Phần chưa mở cho agent thì ghi rõ "chưa mở" và lý do.

## Governance

- Constitution này đứng trên mọi thói quen làm việc khác. `CLAUDE.md` là hướng dẫn hằng ngày và
  MUST không mâu thuẫn với constitution; nếu mâu thuẫn, constitution thắng và `CLAUDE.md` phải
  được sửa.
- Sửa constitution: đề xuất bằng văn bản (nội dung đổi + lý do), anh Dũng duyệt, commit riêng với
  loại `spec` hoặc `chore`.
- Phiên bản constitution theo semver: MAJOR khi bỏ hoặc định nghĩa lại nguyên tắc; MINOR khi thêm
  nguyên tắc, mục hoặc mở rộng đáng kể; PATCH khi sửa câu chữ, làm rõ.
- Kiểm tuân thủ: mỗi kế hoạch MUST qua mục "Constitution Check" theo đủ 13 nguyên tắc; mỗi review
  MUST kiểm đúng các nguyên tắc này. Vi phạm có chủ đích MUST ghi lý do trong kế hoạch (mục độ
  phức tạp) và được anh Dũng chấp nhận.

**Version**: 1.1.1 | **Ratified**: 2026-12-12 | **Last Amended**: 2026-12-23
