# Đặc tả tính năng: Tài khoản, phân quyền, nhân viên, nhật ký, thiết lập

**Nhánh**: `feat/tai-khoan` (tách từ `main` sau bản 0.7.0)

**Ngày tạo**: 2026-12-27

**Trạng thái**: Đã duyệt (anh Dũng 27/12/2026, gồm các đề xuất 16–24)

**Mã yêu cầu**: QT-01 (mỗi người một tài khoản, vai trò, quyền riêng), QT-02 (xem nhật ký), QT-07 (màn hình
thiết lập, đổi thiết lập có nhật ký), QT-08 (quyền chi tiết, kiểm quyền ở máy chủ), NS-01 phần GĐ1 (hồ sơ nhân
viên, tài khoản, chức vụ; lương để GĐ2), PN-07 (mỗi người một tài khoản; CCCD chỉ chủ xem; tài khoản quản trị
đứng tên công ty)

**Vị trí trong lộ trình**: đặc tả #2 trong docs/pham-vi.md, làm sau các phần bán hàng, giao hàng, kho; bản
0.8.0. Thay vai trò tạm "chủ / nhân viên" có từ 0.1.0. Danh sách người đi giao của specs/004-giao-hang gộp vào
hồ sơ nhân viên.

**Giao diện**: bản vẽ 14 (docs/tai-lieu-chot/giao-dien/ban-ve-14-tai-khoan-phan-quyen.html), anh Dũng bấm
thử 27/12/2026, thêm các ô hồ sơ nhân viên. Tên, số trong bản vẽ là giả.

**Đầu vào**: docs/tai-lieu-chot/phan-quyen.md (mô hình chốt 12/12/2026; mục "Trả lời 27/12/2026" hai lượt).

## Quyết định của anh Dũng (27/12/2026)

1. **Không có trang tự đăng ký.** Chỉ người có quyền Sửa phân quyền (Giám đốc; sau này Quản trị hệ thống) tạo
   tài khoản.
2. **Vai trò** có sẵn kèm quyền mặc định; tạo tài khoản phải chọn một vai trò (hoặc tạo vai trò mới trước). Chọn
   vai trò thì tài khoản nhận quyền của vai trò.
3. **Quyền riêng theo từng quyền**: mỗi quyền của một tài khoản là *theo vai trò*, *bật riêng* hoặc *tắt riêng*.
   Quyền riêng thắng quyền của vai trò; quyền không sửa riêng vẫn đổi theo vai trò. (Thay cách "chép cả bộ
   quyền" chốt 12/12/2026.)
4. Có nút **Trả về quyền của vai trò**. **Đổi vai trò** của tài khoản đang có quyền riêng: bỏ quyền riêng, lấy
   quyền vai trò mới, cảnh báo trước. Sửa quyền của vai trò thì **báo tài khoản nào có quyền riêng** ở quyền đó
   (không đổi theo).
5. **Vai trò mặc định**: Giám đốc (mọi quyền), Quản lý, Thu ngân, Thủ kho, Quản trị hệ thống (chưa gán ai). Tên
   "Chủ" bỏ vì không chuyên nghiệp. Bảng quyền mặc định ở mục Yêu cầu (anh thấy tạm ổn).
6. **Vai trò** (của tài khoản, quyết định quyền) tách khỏi **chức vụ** (của hồ sơ nhân viên: tài xế, phụ xe,
   thu ngân…). Tạo tài khoản cho nhân viên thì gợi ý vai trò theo chức vụ.
7. **Nhân viên là hồ sơ riêng**, có thể không có tài khoản. Mỗi nhân viên tối đa **một** tài khoản; tài khoản
   không bắt buộc nối nhân viên (vd tài khoản quản trị công ty). Xem nhân viên thấy tài khoản của người đó.
8. **Danh sách người đi giao** (004) gộp vào hồ sơ nhân viên, chuyển tự động, giữ lịch sử chuyến.
9. **Ngưng làm việc**: khóa tài khoản, đăng xuất mọi máy, bỏ khỏi ô chọn, lịch sử giữ tên; việc đang dở liệt kê
   để quản lý chọn người thay hoặc bỏ gán; máy không tự xóa.
10. **Hồ sơ nhân viên** có ba khối: thông tin chung, công việc, giấy tờ và ngân hàng (bản vẽ 14). Khối giấy tờ,
    ngân hàng là dữ liệu riêng, cần quyền **Xem hồ sơ riêng**.
11. **Không sót quyền**: một danh sách quyền duy nhất; mọi tính năng kiểm quyền trước; giao diện ẩn, hiện, đổi
    theo quyền; **máy chủ kiểm quyền ở mọi đường dẫn**, gọi thẳng đường dẫn mà không có quyền thì bị từ chối dù
    giao diện không hiện nút.
12. **Tài khoản quản trị đứng tên công ty** (PN-07), không nối nhân viên.
13. **Tài khoản máy cho AI agent chưa mở**: làm sau API và MCP.
14. **Nhật ký**: Giám đốc và Quản trị hệ thống xem.
15. **Tài khoản cũ**: chủ → Giám đốc, nhân viên → Thu ngân.

## Đề xuất của Claude (anh Dũng duyệt 27/12/2026)

16. **Mật khẩu ít nhất 10 ký tự** (không phải 8 như câu hỏi 27/12): luật này có từ bản 0.1.0 (đặc tả 001), giữ
    nguyên cho chặt hơn. Luật khóa khi sai cũng giữ như 0.1.0: sai 5 lần liền trên một máy thì khóa 15 phút; sai
    10 lần trong một giờ (mọi máy cộng lại) thì máy lạ bị chặn một giờ, máy quen vẫn vào.
17. **Không tự nâng quyền**: người có quyền Sửa phân quyền chỉ cấp được (cho vai trò hay quyền riêng) những quyền
    mà chính mình có; chỉ người có vai trò Giám đốc mới gán vai trò Giám đốc; không ai sửa quyền riêng, vai trò
    của chính mình. Lý do: Quản trị hệ thống (không xem giá vốn) không thể tự cấp cho mình hay người khác quyền
    xem giá vốn.
18. **Không tự khóa ngoài**: không tự khóa tài khoản của mình; luôn còn ít nhất một tài khoản đang dùng có vai
    trò Giám đốc.
19. **Đổi quyền có hiệu lực ngay ở lần bấm kế tiếp** (máy chủ đọc quyền mỗi lần), không cần đăng xuất. Đăng xuất
    mọi máy khi: đặt lại mật khẩu, khóa, đổi vai trò, ngưng làm việc, tự đổi mật khẩu (các máy khác).
20. **Mật khẩu tạm**: tạo tài khoản, đặt lại mật khẩu thì người tạo gõ (hoặc máy gợi ý) mật khẩu tạm; lần đăng
    nhập đầu phải đổi mới được dùng tiếp.
21. **Mã nhân viên** máy tự đặt NV001, NV002…; không đổi, không dùng lại.
22. **Người đi giao cũ** chuyển thành nhân viên: chức vụ Tài xế nếu từng là tài xế của chuyến nào, còn lại Phụ
    xe; người đã ngưng thành nhân viên đã nghỉ. Tài khoản cũ không tự sinh hồ sơ nhân viên (Giám đốc nối sau).
23. **Nhắc hết hạn**: hợp đồng, bằng lái còn ≤ 30 ngày thì trang Nhân viên có nhãn báo; đã hết hạn thì nhãn đỏ.
24. **Không lưu ảnh** CCCD, hợp đồng (bản giấy giữ ở cửa hàng). Ai mở xem khối hồ sơ riêng thì ghi nhật ký; sửa ô
    trong khối này thì nhật ký ghi "đã đổi", không ghi số cũ, số mới.

## Còn để mở

- Quyền xem lãi, cho nợ, giảm giá vượt mức, xem lương: thêm khi làm tới tính năng đó (báo cáo, công nợ, lương).
- Quyền riêng có thời hạn (MR-06): GĐ3.
- Tài khoản máy cho AI agent, khóa API: đặc tả API và MCP, sau bản này.
- Lương, phụ cấp, chấm công (NS-01 phần 2, NS-03): GĐ2.

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

Tên tài khoản, nhân viên dưới đây là giả.

### Câu chuyện 1 - Tạo và quản lý tài khoản (Ưu tiên: P1)

Giám đốc tạo tài khoản cho nhân viên mới, chọn vai trò, đưa mật khẩu tạm; khi cần thì đặt lại mật khẩu, khóa.

**Kiểm độc lập**: Giám đốc tạo tài khoản `lan` vai trò Thu ngân, mật khẩu tạm; `lan` đăng nhập, bị bắt đổi mật
khẩu, đổi xong vào bán hàng được, không vào được Nhập hàng.

**Tiêu chí nghiệm thu**:

1. Trang đăng nhập không có nút đăng ký; không có đường dẫn nào tạo tài khoản mà không đăng nhập.
2. Trang **Tài khoản** (⚙) liệt kê: tên đăng nhập, nhân viên (hoặc ghi chú), vai trò, số quyền riêng, đăng nhập
   lần cuối, trạng thái (đang dùng, đã khóa).
3. **+ Tài khoản**: nhân viên (chọn trong nhân viên đang làm chưa có tài khoản, hoặc không nối), tên đăng nhập
   (không trùng, không phân biệt hoa thường), vai trò (bắt buộc; gợi ý theo chức vụ nếu có nhân viên), mật khẩu
   tạm (≥ 10 ký tự). Thiếu hay sai thì báo ngay ô đó, không lưu.
4. Đăng nhập bằng mật khẩu tạm thì chỉ vào được trang đổi mật khẩu cho tới khi đổi xong.
5. **Đặt lại mật khẩu**: mật khẩu tạm mới; tài khoản đó bị đăng xuất mọi máy, quên máy quen; lần đăng nhập sau phải
   đổi. Chỉ được đặt lại mật khẩu, mở khóa tài khoản mà mọi quyền của nó mình cũng có (không thì nút mờ, máy chủ
   chặn): tránh lấy mật khẩu để đăng nhập thành tài khoản quyền cao hơn (anh Dũng chốt 27/12/2026, sau review).
6. **Khóa / Mở khóa**: khóa thì đăng xuất mọi máy ngay và không đăng nhập được (lời báo chung, không nói lý do).
   Không tự khóa chính mình (nút mờ).
7. **Đổi mật khẩu của tôi** (⚙, mọi tài khoản): mật khẩu đang dùng, mới, gõ lại; các máy khác của tài khoản này bị
   đăng xuất.
8. Mọi việc ở câu chuyện này ghi nhật ký (không ghi mật khẩu).

### Câu chuyện 2 - Vai trò và quyền riêng (Ưu tiên: P1)

Giám đốc chỉnh quyền của cả vai trò, hoặc cho riêng một người thêm, bớt quyền.

**Kiểm độc lập**: bật riêng Xem giá vốn cho `lan` (Thu ngân): `lan` thấy cột Giá vốn; thêm quyền Lập phiếu kiểm
cho vai trò Thu ngân: `lan` và `mai` có quyền đó; tắt riêng Hủy đơn của `mai` rồi thêm Hủy đơn cho vai trò Thu
ngân: `lan` có, `mai` vẫn không; bấm Trả về quyền của vai trò ở `lan`: `lan` mất Xem giá vốn.

**Tiêu chí nghiệm thu**:

1. Trang **Vai trò và quyền** (⚙): mỗi vai trò có số quyền, số tài khoản, số tài khoản có quyền riêng. Mở một vai
   trò: bảng mọi quyền theo nhóm, ô tick; đổi một ô là lưu; cạnh mỗi quyền ghi tài khoản nào có quyền riêng ở quyền
   đó ("bật riêng"/"tắt riêng", không đổi theo).
2. **Giám đốc** luôn có mọi quyền, kể cả quyền thêm về sau; không sửa, không xóa vai trò này.
3. **+ Vai trò**: tên (không trùng), chép quyền từ một vai trò có sẵn hoặc trống. **Xóa vai trò** chỉ khi không còn
   tài khoản nào dùng.
4. Trang một tài khoản: ô vai trò; bảng mọi quyền: cột vai trò (✓/✗), cột tài khoản này (Theo vai trò / Bật riêng
   / Tắt riêng), cột kết quả. Đổi là lưu. Dòng có quyền riêng tô nền khác.
5. **Trả về quyền của vai trò** bỏ mọi quyền riêng của tài khoản đó.
6. Đổi vai trò khi đang có quyền riêng: hỏi xác nhận, ghi rõ số quyền riêng sẽ bỏ; đồng ý thì bỏ hết, lấy quyền vai
   trò mới, đăng xuất mọi máy của tài khoản đó.
7. Đề xuất 17: không cấp được quyền mình không có; chỉ Giám đốc gán vai trò Giám đốc; không sửa quyền, vai trò của
   chính mình (các ô mờ, máy chủ cũng chặn).
8. Đổi quyền có hiệu lực ở lần bấm kế tiếp của tài khoản đó (đề xuất 19).
9. Mọi thay đổi vai trò, quyền riêng ghi nhật ký "từ → sang".

### Câu chuyện 3 - Quyền áp đúng ở mọi nơi (Ưu tiên: P1)

Mỗi quyền chặn đúng việc của nó ở máy chủ, và giao diện ẩn hoặc làm mờ phần không dùng được.

**Kiểm độc lập**: đăng nhập `lan` (Thu ngân): menu không có Nhập hàng, Nhân sự, mục ⚙ chỉ còn Đổi mật khẩu; gõ
thẳng /purchases/new thì trang Không có quyền (403); gửi thẳng lệnh hủy đơn thì bị từ chối, đơn không đổi.

**Tiêu chí nghiệm thu**:

1. Có **một danh sách quyền** (FR-503). Mọi đường dẫn của máy chủ (trừ đăng nhập, đăng xuất, tệp tĩnh, đổi mật
   khẩu của tôi) MUST khai một quyền trong danh sách; test tự động quét mọi đường dẫn, thiếu là đỏ.
2. Không có quyền mà gọi thẳng đường dẫn: trang Không có quyền (403), không làm gì, không trả dữ liệu cần quyền.
   Lệnh từ htmx nhận lời báo, trang không vỡ.
3. Giao diện: menu, mục ⚙, nút, cột, ô của việc không có quyền MUST ẩn (hoặc mờ kèm lời giải thích khi cần biết vì
   sao không bấm được, như nút Hủy phiếu khi đã trả tiền).
4. Dữ liệu cần quyền (giá vốn, hồ sơ riêng) MUST không có trong trang, khối htmx, file xuất, dữ liệu JSON trả cho
   tài khoản không có quyền.
5. Với **mỗi quyền** có test: tài khoản không có quyền đó không thấy phần giao diện của nó và bị máy chủ từ chối;
   tài khoản có quyền thì dùng được.
6. Những việc trước đây "chỉ chủ" hay "mọi tài khoản" đổi sang quyền theo bảng FR-504 (vd lập phiếu nhập cần
   quyền Lập phiếu nhập; trước đây ai bán được cũng lập được).

### Câu chuyện 4 - Hồ sơ nhân viên (Ưu tiên: P2)

Quản lý ghi hồ sơ người làm ở cửa hàng, kể cả người không dùng máy; tài xế, phụ xe ở Chờ giao lấy từ đây.

**Kiểm độc lập**: Quản lý thêm nhân viên Tài xế (không tài khoản), chuyến ở Chờ giao chọn được người đó làm tài
xế; Quản lý mở hồ sơ không thấy khối Giấy tờ, ngân hàng; Giám đốc thấy và sửa được.

**Tiêu chí nghiệm thu**:

1. Menu **Nhân sự → Nhân viên**: tab Đang làm / Đã nghỉ; cột mã, họ tên, chức vụ, điện thoại, ngày vào làm, tài
   khoản (tên · vai trò, hoặc "chưa có"); nhãn hợp đồng, bằng lái sắp hết hạn (đề xuất 23).
2. **+ Nhân viên**: họ tên, chức vụ bắt buộc; mã máy tự đặt.
3. Hồ sơ ba khối (bản vẽ 14):
   - **Thông tin chung**: họ tên, giới tính, ngày sinh, điện thoại, Zalo, chỗ ở hiện nay, người liên hệ khi cần
     (họ tên, quan hệ, điện thoại).
   - **Công việc**: chức vụ, ngày vào làm, hợp đồng (thử việc / chính thức / thời vụ / chưa ký; từ ngày, đến ngày
     hoặc không thời hạn), bằng lái (hạng, số, hết hạn), ghi chú.
   - **Giấy tờ, ngân hàng** (chỉ quyền Xem hồ sơ riêng): số CCCD, ngày cấp, nơi cấp, địa chỉ thường trú, mã số
     thuế cá nhân, số sổ BHXH, ngân hàng, số tài khoản, chủ tài khoản.
4. Không có quyền Xem hồ sơ riêng thì khối thứ ba không có trong trang (không chỉ ẩn), lưu hồ sơ không đổi các ô
   đó.
5. Khối **Tài khoản đăng nhập** bên phải: có thì tên, vai trò, số quyền riêng, đăng nhập lần cuối, trạng thái, nút
   Mở tài khoản (cần Sửa phân quyền); chưa có thì nút Tạo tài khoản (cần Sửa phân quyền).
6. Chức vụ là danh sách sửa được (thêm chức vụ mới); mặc định Giám đốc, Quản lý, Thu ngân, Thủ kho, Tài xế, Phụ
   xe, Công nhân.
7. Ô chọn Tài xế, Phụ, Người chở (004, 005) lấy từ nhân viên đang làm; danh sách người đi giao cũ chuyển sang theo
   đề xuất 22, chuyến cũ vẫn hiện đúng tên. Người chỉ thêm, sửa ở Nhân sự → Nhân viên: trang Xe, người đi giao chỉ
   còn phần xe (anh Dũng chốt 27/12/2026).
8. Sửa hồ sơ ghi nhật ký từng ô (khối riêng theo đề xuất 24).

### Câu chuyện 5 - Ngưng làm việc (Ưu tiên: P2)

Nhân viên nghỉ: một nút làm hết việc cần làm, không bỏ sót việc người đó đang giữ.

**Kiểm độc lập**: nhân viên Tài xế đang là tài xế của một chuyến Chờ soạn và có tài khoản đang mở một đơn nháp;
bấm Ngưng làm việc, chọn người thay cho chuyến, bỏ gán đơn nháp cho tài khoản khác; xác nhận: tài khoản khóa, máy
đang dùng bị đăng xuất, ô chọn tài xế không còn tên, chuyến cũ đã giao vẫn ghi tên.

**Tiêu chí nghiệm thu**:

1. Khung **Ngưng làm việc** ghi máy sẽ làm gì: khóa tài khoản (nếu có), đăng xuất mọi máy, bỏ khỏi ô chọn; ô ngày
   nghỉ (mặc định hôm nay).
2. Liệt kê **việc đang dở**: chuyến chưa giao xong mà người đó là tài xế, phụ, người chở; đơn nháp, phiếu kiểm đang
   kiểm mà tài khoản của người đó lập. Mỗi việc chọn người thay (đúng loại: tài xế chọn trong nhân viên đang làm;
   đơn nháp, phiếu kiểm chọn tài khoản đang dùng) hoặc bỏ gán. Không có việc dở thì không hiện bảng.
3. Xác nhận thì làm hết trong một lần (cả hoặc không gì); một việc vừa đổi ở máy khác thì báo, không làm gì.
4. Đơn, hóa đơn, phiếu, chuyến cũ giữ tên người đó.
5. **Làm lại**: mở lại hồ sơ về Đang làm; tài khoản vẫn khóa, mở riêng nếu cần.
6. Không ngưng làm việc được chính mình, và không làm mất tài khoản Giám đốc đang dùng cuối cùng (đề xuất 18).
7. Ghi nhật ký: ai, lúc nào, việc nào chuyển cho ai.

### Câu chuyện 6 - Xem nhật ký (Ưu tiên: P3)

Giám đốc xem ai đã sửa gì, lúc nào.

**Kiểm độc lập**: `hoa` sửa giá một hàng; Giám đốc lọc người `hoa`, loại Hàng hóa, thấy dòng "giá lẻ cũ → mới".

**Tiêu chí nghiệm thu**:

1. ⚙ **Nhật ký** (quyền Xem nhật ký): cột lúc, người, loại việc, chi tiết (từ → sang); mới nhất trước, 100 dòng
   một trang.
2. Lọc theo người, loại việc (tài khoản, quyền, vai trò, nhân viên, ngưng làm việc, thiết lập, hàng hóa, bán hàng,
   kho, đăng nhập…), khoảng ngày; ô tìm theo mã, tên.
3. Nhật ký không sửa, không xóa được ở bất kỳ đâu (như hiện nay).
4. Đăng nhập (đúng, sai, tạm khóa) hiện trong loại Đăng nhập.

### Câu chuyện 7 - Thiết lập cửa hàng (Ưu tiên: P3)

Người có quyền Sửa thiết lập ghi thông tin in trên hóa đơn và tài khoản nhận chuyển khoản.

**Kiểm độc lập**: sửa số điện thoại cửa hàng; hóa đơn in ra số mới; nhật ký ghi số cũ → mới.

**Tiêu chí nghiệm thu**:

1. ⚙ **Thiết lập cửa hàng**: tab Cửa hàng (tên, địa chỉ, điện thoại in trên hóa đơn; ngân hàng, số tài khoản,
   chủ tài khoản cho mã QR) và tab Bán hàng (trang thiết lập bán hàng có sẵn).
2. Giá trị mặc định trống, kể cả tên cửa hàng (là thiết lập, cài khi lắp hệ thống; anh Dũng chốt 27/12/2026); không
   có số thật trong code (CLAUDE.md).
3. Lưu ghi nhật ký từng ô đổi.

### Trường hợp biên

- Tên đăng nhập trùng (khác hoa thường) → báo trùng. Tên có dấu cách đầu, cuối → bỏ dấu cách.
- Xóa tài khoản: không có; chỉ khóa (đơn, nhật ký còn trỏ tới).
- Nhân viên đã có tài khoản thì không tạo thêm; nối tài khoản có sẵn với nhân viên khác thì báo nếu nhân viên đó đã
  có tài khoản.
- Tài khoản đang mở trang thì bị khóa, đổi vai trò: lần bấm kế tiếp về trang đăng nhập; bị bớt quyền: lần bấm kế
  tiếp nhận trang Không có quyền.
- Hai người sửa cùng vai trò, cùng tài khoản cùng lúc: lần lưu sau thắng, nhật ký ghi cả hai.
- Vai trò bị bỏ một quyền mà tài khoản đang ở giữa việc cần quyền đó (vd đang soạn phiếu nhập): lưu bị từ chối, dữ
  liệu đã gõ giữ trên trang.
- Nhân viên nghỉ mà tên còn trong chuyến đã giao, đơn cũ: giữ tên; tìm đơn theo người bán vẫn ra.
- Chức vụ đang có nhân viên dùng thì không xóa được.

## Yêu cầu *(bắt buộc)*

- **FR-501**: Không có đăng ký; chỉ quyền Sửa phân quyền tạo tài khoản. Tài khoản MUST có tên đăng nhập duy nhất
  (không phân biệt hoa thường), đúng một vai trò, trạng thái đang dùng hoặc đã khóa; nối tối đa một nhân viên, một
  nhân viên tối đa một tài khoản.
- **FR-502**: Quyền của tài khoản MUST = quyền riêng (bật / tắt) nếu có, không thì quyền của vai trò; Giám đốc
  MUST có mọi quyền. Máy chủ MUST tính lại quyền mỗi lần nhận lệnh.
- **FR-503**: Danh sách quyền duy nhất (tên hiện trên màn hình theo bản vẽ 14):

  | Nhóm | Quyền | Chặn việc gì |
  | --- | --- | --- |
  | Hàng hóa | Xem danh mục | xem, tìm, xuất danh mục, trang hàng hóa |
  | Hàng hóa | Sửa danh mục | thêm, sửa, ngừng, xóa, nhập file hàng, nhóm, đơn vị, hệ số nguyên liệu |
  | Hàng hóa | Sửa giá bán | giá lẻ, giá sàn, dấu bán dưới giá sàn (cả qua file) |
  | Hàng hóa | Xem giá vốn | giá vốn ở mọi trang, cột, ô, file xuất, khối htmx |
  | Bán hàng, khách | Bán hàng | lập đơn, nháp, thu tiền, phiếu thu, đơn đặt, Chờ giao, khách (tạo, sửa) |
  | Bán hàng, khách | Bán dưới giá sàn | lưu đơn dưới giá sàn khi thiết lập không cho |
  | Bán hàng, khách | Trả hàng quá hạn | trả hàng quá hạn, khi thiết lập "chỉ người có quyền" |
  | Bán hàng, khách | Hủy đơn | hủy đơn, hoàn tiền trả trước đơn đặt |
  | Bán hàng, khách | Quản lý khách | xóa khách chưa có đơn, nhập file khách |
  | Kho | Lập phiếu nhập | phiếu nhập, nhà cung cấp, phiếu chi trả NCC, tiền xe |
  | Kho | Hủy phiếu nhập | hủy phiếu nhập |
  | Kho | Lập phiếu kiểm | lập phiếu kiểm, nhập số đếm, gửi duyệt |
  | Kho | Duyệt phiếu kiểm | duyệt, trả lại phiếu kiểm (đổi tồn) |
  | Nhân sự, hệ thống | Quản lý nhân viên | hồ sơ nhân viên (hai khối đầu), chức vụ, xe, ngưng làm việc |
  | Nhân sự, hệ thống | Xem hồ sơ riêng | xem, sửa khối giấy tờ, ngân hàng |
  | Nhân sự, hệ thống | Sửa phân quyền | tài khoản, vai trò, quyền riêng |
  | Nhân sự, hệ thống | Sửa thiết lập | thiết lập cửa hàng, bán hàng; xem hàng đã xóa |
  | Nhân sự, hệ thống | Xem nhật ký | trang nhật ký |

- **FR-504**: Quyền mặc định (✓ có): Giám đốc mọi quyền. Quản lý: mọi quyền trừ Xem hồ sơ riêng, Sửa phân quyền,
  Sửa thiết lập, Xem nhật ký. Thu ngân: Xem danh mục, Bán hàng. Thủ kho: Xem danh mục, Sửa danh mục, Lập phiếu
  nhập, Lập phiếu kiểm (không bán hàng). Quản trị hệ thống: Xem danh mục, Sửa phân quyền, Sửa thiết lập, Xem nhật ký.
- **FR-505**: Mọi đường dẫn MUST khai một quyền của FR-503 (trừ đăng nhập, đăng xuất, tệp tĩnh, đổi mật khẩu của
  tôi); test tự động MUST đỏ khi có đường dẫn không khai. Không có quyền MUST trả 403, không đổi dữ liệu.
- **FR-506**: Giao diện MUST ẩn hoặc làm mờ menu, nút, cột, ô theo quyền; dữ liệu của quyền Xem giá vốn, Xem hồ sơ
  riêng MUST không có trong dữ liệu trả về cho người không có quyền.
- **FR-507**: Đề xuất 17, 18: không cấp quyền mình không có; chỉ Giám đốc gán vai trò Giám đốc; không sửa quyền,
  vai trò, không khóa, không ngưng làm việc chính mình; luôn còn ít nhất một tài khoản Giám đốc đang dùng. Kiểm ở
  máy chủ.
- **FR-508**: Mật khẩu ≥ 10 ký tự; khóa khi sai theo luật 0.1.0; mật khẩu tạm phải đổi ở lần đăng nhập đầu; đăng
  xuất mọi máy theo đề xuất 19; mật khẩu không bao giờ hiện lại, không ghi nhật ký.
- **FR-509**: Nhân viên MUST có mã NV…, họ tên, chức vụ, trạng thái (đang làm, đã nghỉ + ngày); các ô hồ sơ theo
  câu chuyện 4. Ô chọn người đi giao MUST lấy nhân viên đang làm.
- **FR-510**: Ngưng làm việc MUST làm theo câu chuyện 5 trong một lần (cả hoặc không gì).
- **FR-511**: Mọi tạo, sửa, khóa, đổi vai trò, quyền riêng, quyền vai trò, hồ sơ, ngưng làm việc, thiết lập MUST
  ghi nhật ký (ai, lúc, cũ → mới; khối hồ sơ riêng theo đề xuất 24, có ghi cả lần mở xem).
- **FR-512**: Chuyển đổi khi lên bản: chủ → Giám đốc, nhân viên → Thu ngân; người đi giao → nhân viên (đề xuất
  22); không mất chuyến, đơn, nhật ký cũ.
- **FR-513**: Bố cục MUST theo bản vẽ 14; màu, cỡ chữ mới MUST đặt ở biến :root (TestStyle).

### Thực thể

- **Quyền**: mã, tên, nhóm (danh sách cố định trong máy, FR-503).
- **Vai trò**: tên, có phải Giám đốc (cố định), các quyền có.
- **Tài khoản**: tên đăng nhập, mật khẩu (băm), vai trò, nhân viên (nếu nối), ghi chú, trạng thái, phải đổi mật
  khẩu, đăng nhập lần cuối; quyền riêng (quyền, bật hay tắt).
- **Chức vụ**: tên (danh sách sửa được).
- **Nhân viên**: mã NV…, các ô hồ sơ ba khối, chức vụ, trạng thái, ngày nghỉ; thay "người đi giao".
- **Nhật ký**: dùng bảng nhật ký có sẵn, thêm loại việc mới.

## API và MCP *(bắt buộc, QT-09)*

- **Đọc**: chưa mở (tài khoản máy cho AI agent chưa có, quyết định 13).
- **Ghi ngay**: không có.
- **Ghi chờ duyệt**: không có.
- **Không mở**: tài khoản, vai trò, quyền riêng, khóa, mật khẩu, khối hồ sơ riêng, nhật ký: không bao giờ mở cho
  agent ghi. Khi làm đặc tả API và MCP, tài khoản máy sẽ là một tài khoản có vai trò như người, dùng đúng danh sách
  quyền FR-503.

## Tiêu chí thành công *(bắt buộc)*

- **SC-501**: Tạo một tài khoản cho nhân viên mới (gồm chọn vai trò, mật khẩu tạm) trong dưới 1 phút.
- **SC-502**: 100% đường dẫn của máy chủ khai quyền; với mỗi quyền, tài khoản không có quyền bị từ chối khi gọi
  thẳng (kiểm tự động, chạy ở mỗi lần test cả bộ).
- **SC-503**: Ngưng làm việc một nhân viên xong trong dưới 2 phút, sau đó không còn chuyến chưa giao, đơn nháp,
  phiếu kiểm đang mở nào gán cho người đó (trừ việc quản lý chọn giữ lại bằng bỏ gán).
- **SC-504**: Sau khi lên bản, mọi người đi giao cũ có hồ sơ nhân viên, mọi chuyến cũ hiện đúng tên tài xế, phụ.
- **SC-505**: Nhân viên không có quyền Xem hồ sơ riêng không lấy được số CCCD, tài khoản ngân hàng của ai bằng bất
  kỳ cách nào trên máy (trang, file xuất, gọi thẳng đường dẫn).

## Giả định

- Đăng nhập, phiên, máy quen, khóa khi sai: giữ như đặc tả 001 (câu chuyện 6), chỉ thêm mật khẩu tạm.
- Mỗi chuyến, đơn cũ trỏ tới tài khoản hay người đi giao đều giữ nguyên; người đi giao chỉ đổi chỗ lưu thành nhân
  viên.
- Không có trang xóa tài khoản, xóa nhân viên (chỉ khóa, ngưng làm việc), để nhật ký và chứng từ cũ luôn còn tên.
- Ảnh đại diện, tài khoản của tôi (thông tin cá nhân) để sau; trang ảo "Thông tin của tôi" trong chế độ thử giữ
  nguyên.
- Chức năng mẫu in chưa làm: hồ sơ nhân viên chưa có bản in.
