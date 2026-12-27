# Đặc tả tính năng: Sổ quỹ, tài khoản ngân hàng, công nợ

**Nhánh**: `feat/so-quy`

**Ngày tạo**: 2026-12-27

**Trạng thái**: Làm trước, anh Dũng duyệt sau (anh chọn "làm hết, duyệt sau" 27/12/2026). Chưa release 0.10.0
khi anh chưa duyệt. Các chỗ em tự quyết ghi ở mục "Quyết định tự chọn".

**Mã yêu cầu**: TC-01 (sổ quỹ), TC-02 (phiếu chi, phiếu thu khác), TC-03 (công nợ). Bản 0.10.0.

**Bản vẽ**: docs/tai-lieu-chot/giao-dien/ban-ve-16-so-quy.html (tab Quy tắc là luật).

**Câu trả lời của anh**: docs/yeu-cau.md, mục "Đặc tả 009: sổ quỹ, công nợ".

## Cách làm hiện tại (tới 0.9.0)

Tiền đã ghi đủ ở chứng từ: tiền thu lúc bán (đơn bán), phiếu thu (thu nợ, thu khi giao), trả trước và hoàn tiền
đơn đặt, khách trả thêm và hoàn tiền khi đổi trả, hoàn tiền khi hủy đơn, phiếu chi trả nhà cung cấp, tiền xe nhập.
Nhưng không có chỗ xem két còn bao nhiêu, không ghi được tiền chi khác (xăng, lương, điện nước), chuyển khoản
không biết vào tài khoản nào. Tài khoản ngân hàng là ba ô chữ trong Thiết lập; tên ngân hàng gõ tay phải khớp đúng
9 tên thì mới có mã QR, mã QR chỉ hiện ở xem trước F9 và hóa đơn in.

## Quyết định của anh Dũng (27/12/2026)

1. Một quỹ tiền mặt; mỗi tài khoản ngân hàng một quỹ. Thêm được nhiều tài khoản, làm ở Thiết lập (không ở màn
   bán hàng).
2. Lúc thu, chi có chuyển khoản: ô chọn tài khoản.
3. Chọn chuyển khoản thì hiện mã QR ngay (hiện giờ chưa thấy QR khi chọn chuyển khoản).
4. Danh sách ngân hàng đủ, theo danh sách thành viên NAPAS do VietQR công bố; dùng chung cho tài khoản cửa hàng,
   hồ sơ nhân viên, nhà cung cấp.
5. Phiếu chi: thu ngân lập, vào sổ ngay; hạn mức là thiết lập, mặc định tắt.
6. Chốt quỹ tiền mặt mỗi ngày một lần, đếm két nhập số thật, lệch ghi lý do.
7. Câu 12 (đối chiếu sao kê ngân hàng) để sau.
8. Làm hết 009, anh duyệt sau; CI xanh thì release 0.8.0, 0.9.0.

## Quyết định tự chọn (anh Dũng duyệt 28/12/2026)

- T1. Loại chi mặc định: Xăng (chọn xe), Sửa xe (chọn xe), Lương (chọn nhân viên), Tạm ứng lương (chọn nhân viên),
  Hoa hồng (chọn thầu), Tiền xe ngoài, Điện nước, Ăn uống, Khác. Loại thu khác: Bán phế liệu, Khác. Chủ thêm, đổi
  tên, thôi dùng loại ở Thiết lập; phiếu cũ giữ tên loại.
- T2. Phiếu chi, phiếu thu khác, chuyển quỹ không sửa; sai thì chủ hoặc quản lý hủy kèm lý do rồi lập lại. Phiếu
  hủy còn trong sổ (gạch ngang), không tính tiền.
- T3. Chốt quỹ là ghi lại số đếm lúc đó, không khóa sổ: tiền vào ra sau khi chốt vẫn ghi bình thường. Chốt rồi
  thì thu ngân không chốt lại ngày đó; chủ, quản lý chốt lại được (lần cũ còn trong nhật ký). Lệch không tự sửa sổ.
- T4. Số dư đầu: chủ nhập một lần cho mỗi quỹ (số tiền, tính từ lúc nào). Sổ quỹ chỉ tính tiền từ lúc đó. Chưa
  nhập thì sổ vẫn hiện thu chi, tồn tính từ 0, có dòng nhắc "chưa có số dư đầu". Chủ sửa số dư đầu được (nhật ký).
- T5. Chuyển khoản từ trước bản 0.10.0 không biết tài khoản: không gắn tài khoản. Sau 0.10.0 mà cửa hàng chưa
  có tài khoản nào thì vẫn bán chuyển khoản được (như cũ), khoản đó vào quỹ "Chuyển khoản chưa rõ tài khoản".
  Có đúng một tài khoản đang dùng thì tự lấy, không hiện ô chọn.
- T6. Phân quyền: thêm 3 quyền. "Lập phiếu thu chi" (phiếu chi, phiếu thu khác, chốt quỹ, xem quỹ tiền mặt hôm
  nay) cho Thu ngân, Quản lý. "Quản lý quỹ" (xem đủ quỹ, mọi ngày; hủy phiếu; chuyển quỹ; chốt lại; lịch sử chốt)
  cho Quản lý. "Xem công nợ" (trang Công nợ) cho Quản lý. Giám đốc có đủ. Thêm, sửa tài khoản ngân hàng, số dư đầu,
  loại thu chi, hạn mức: quyền "Sửa thiết lập".
- T7. Mã chứng từ: phiếu chi dùng chung bộ đếm PC với phiếu chi trả nhà cung cấp; phiếu thu khác PT; chuyển quỹ CQ.
- T8. Phiếu chi in khổ hóa đơn có chỗ ký người nhận, người chi (theo luật in hóa đơn hiện có, chưa có mẫu in tùy
  chỉnh).
- T9. Mã QR ở ô trả tiền theo tài khoản đang chọn, số tiền chuyển khoản, nội dung là mã đơn sẽ lưu (mã giữ ngay
  khi chọn chuyển khoản, như xem trước F9 đang làm). Hóa đơn in, xem trước dùng tài khoản đã chọn của đơn; đơn còn
  nợ thì dùng tài khoản mặc định.
- T10. Ngân hàng không tạo được QR (không có trong danh sách hỗ trợ chuyển nhanh): vẫn lưu tài khoản, máy báo
  "Ngân hàng này không tạo được mã QR"; ô trả tiền hiện số tài khoản để khách chuyển tay.
- T11. Tên ngân hàng cũ gõ tay (hồ sơ nhân viên; thiết lập bank.name cũ): máy khớp theo tên viết tắt, mã, tên đầy
  đủ (không phân biệt hoa thường, dấu, khoảng trắng). Khớp thì đổi sang ngân hàng trong danh sách; không khớp thì
  giữ chữ cũ, hiện nhãn "chọn lại ngân hàng". Thiết lập cũ (bank.name, bank.account, bank.holder) đủ và khớp thì
  thành tài khoản đầu tiên, mặc định.
- T12. Trang Công nợ: tab Khách (mỗi khách còn nợ một dòng: số đơn nợ, tổng nợ, đơn cũ nhất, số ngày) và tab Nhà
  cung cấp (số phiếu nhập còn nợ, tổng). Sắp nợ lâu nhất trước; đổi được sang tổng nợ lớn nhất. "Thu nợ", "Trả nợ"
  mở trang khách, nhà cung cấp ở đúng ô thu, trả có sẵn.

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

### Câu chuyện 1 - Tài khoản ngân hàng, chọn tài khoản, mã QR ngay (Ưu tiên: P1)

Chủ thêm hai tài khoản ở Thiết lập. Thu ngân bán chuyển khoản: chọn tài khoản nhận, khách quét QR ngay trên màn.

**Kiểm độc lập**: thêm VCB (mặc định) và Agribank; bán một đơn chuyển khoản vào Agribank; sổ quỹ Agribank có khoản
đó, VCB không có.

**Tiêu chí nghiệm thu**:

1. **Cho** trang Thiết lập, tab Tài khoản ngân hàng, **khi** chủ gõ "vcb" vào ô ngân hàng, **thì** danh sách có
   Vietcombank (mã 970436); chọn, nhập số tài khoản, chủ tài khoản, tên gọi, lưu thì có dòng mới; nhật ký ghi.
2. **Cho** tài khoản đầu tiên, **thì** nó là mặc định. Đặt tài khoản khác làm mặc định thì cái cũ thôi mặc định.
3. **Cho** thiếu ngân hàng, số tài khoản hoặc chủ tài khoản, **thì** không lưu, báo ô thiếu. Số tài khoản chỉ chữ
   số (bỏ khoảng trắng, dấu chấm), 6 tới 19 số. Trùng ngân hàng và số tài khoản với một tài khoản đang dùng: báo trùng.
4. **Cho** chọn ngân hàng không tạo được QR, **thì** vẫn lưu, cột QR ghi "không", máy báo "Ngân hàng này không tạo
   được mã QR".
5. **Cho** "Thôi dùng" một tài khoản, **thì** nó không còn ở ô chọn lúc thu, chi; sổ cũ giữ; tài khoản mặc định
   không thôi dùng được khi còn tài khoản khác đang dùng (đặt cái khác làm mặc định trước).
6. **Cho** cửa hàng có từ hai tài khoản, **khi** ô trả tiền chọn Chuyển khoản hoặc Cả hai, **thì** hiện ô "Vào tài
   khoản" (mặc định chọn sẵn) và mã QR ngay: ngân hàng, số tài khoản, chủ tài khoản, số tiền chuyển, nội dung mã đơn.
   Đổi tài khoản hoặc số tiền thì QR đổi theo. Chọn Tiền mặt thì ẩn ô chọn và QR.
7. **Cho** đúng một tài khoản, **thì** không có ô chọn, hiện tên tài khoản và QR. **Cho** chưa có tài khoản, **thì**
   hiện "Chưa có tài khoản ngân hàng: vào Thiết lập để thêm" (người có quyền Sửa thiết lập thấy liên kết), vẫn bán
   chuyển khoản được (T5).
8. **Cho** thanh toán có chuyển khoản, **thì** đơn ghi tài khoản đã chọn. Ô chọn tài khoản có ở mọi chỗ thu, chi
   chuyển khoản: thu nợ (trang Khách, thu khi giao), trả trước và hoàn tiền đơn đặt, khách trả thêm và hoàn tiền khi
   đổi trả, hoàn tiền khi hủy đơn, phiếu chi trả nhà cung cấp, tiền xe nhập, phiếu chi, phiếu thu khác.
9. **Cho** gửi tài khoản đã thôi dùng hoặc không có (sửa tay), **thì** báo lỗi, không lưu.
10. **Cho** xem trước F9, hóa đơn in, **thì** QR dùng tài khoản của đơn (T9).

---

### Câu chuyện 2 - Xem sổ quỹ (Ưu tiên: P1)

**Kiểm độc lập**: nhập số dư đầu quỹ tiền mặt 10.000.000; bán tiền mặt 1.250.000, thu nợ 3.000.000, lập phiếu chi
500.000; sổ quỹ tiền mặt hôm nay: tồn đầu 10.000.000, thu 4.250.000, chi 500.000, tồn 13.750.000.

**Tiêu chí nghiệm thu**:

1. **Cho** trang Sổ quỹ, **thì** có thẻ mỗi quỹ (Tiền mặt, từng tài khoản đang dùng, "Chuyển khoản chưa rõ tài
   khoản" nếu có khoản, Tổng) với số tồn hiện tại; bấm thẻ thì xem quỹ đó.
2. **Cho** một quỹ và khoảng ngày (mặc định hôm nay), **thì** bảng có dòng tồn đầu kỳ, mỗi khoản một dòng (lúc,
   mã chứng từ bấm được, loại, nội dung, người, thu, chi, tồn sau khoản), dòng cộng thu, chi và tồn cuối kỳ.
3. **Cho** các nguồn tiền, **thì** sổ lấy đủ: tiền thu lúc bán (tiền mặt là số giữ lại sau khi thối, chuyển khoản
   vào tài khoản đã chọn), phiếu thu, trả trước và hoàn tiền đơn đặt, khách trả thêm và hoàn tiền khi đổi trả, hoàn
   tiền khi hủy đơn (lúc hủy), phiếu chi trả nhà cung cấp, tiền xe, phiếu chi, phiếu thu khác, chuyển quỹ (chi ở
   quỹ đi, thu ở quỹ đến).
4. **Cho** phiếu đã hủy, **thì** hiện gạch ngang, ghi lý do, không cộng.
5. **Cho** lọc theo loại (bán hàng, thu nợ, trả NCC, từng loại chi…), **thì** chỉ hiện các dòng đó; tồn đầu, cuối
   vẫn tính trên cả quỹ.
6. **Cho** thu ngân (chỉ quyền Lập phiếu thu chi), **thì** chỉ xem quỹ tiền mặt của hôm nay; gửi tay quỹ khác hoặc
   ngày khác: 403.
7. **Cho** số dư đầu, **thì** khoản trước lúc số dư đầu không tính (T4). Chủ nhập, sửa số dư đầu ở Thiết lập, tab
   Sổ quỹ.

---

### Câu chuyện 3 - Phiếu chi, phiếu thu khác (Ưu tiên: P1)

**Tiêu chí nghiệm thu**:

1. **Cho** thu ngân bấm "+ Phiếu chi", **thì** khung có loại, số tiền, chi từ quỹ (tiền mặt mặc định), người
   nhận, ghi chú; loại Xăng, Sửa xe bắt chọn xe; Lương, Tạm ứng lương bắt chọn nhân viên; Hoa hồng bắt chọn thầu.
2. **Cho** lưu, **thì** có mã PC kế tiếp, vào sổ ngay, nhật ký ghi; "Lưu và in" mở bản in.
3. **Cho** thiếu loại, số tiền ≤ 0, thiếu xe hoặc nhân viên hoặc thầu theo loại, quỹ đã thôi dùng, **thì** không lưu, báo.
4. **Cho** hạn mức (Thiết lập) là 2.000.000 và người lập không có quyền Quản lý quỹ, **khi** phiếu chi 2.500.000,
   **thì** báo "Phiếu chi trên 2.000.000 cần chủ hoặc quản lý lập"; hạn mức trống thì không giới hạn. Phiếu thu
   khác không có hạn mức.
5. **Cho** phiếu chi tiền mặt vượt tồn quỹ tiền mặt trên sổ, **thì** vẫn lưu (sổ có thể chưa có số dư đầu) nhưng
   máy báo "Quỹ tiền mặt trên sổ sẽ âm"; xác nhận mới lưu.
6. **Cho** phiếu thu khác, **thì** giống phiếu chi (loại thu, vào quỹ, người nộp), mã PT.
7. **Cho** chủ hoặc quản lý bấm "Hủy phiếu" kèm lý do, **thì** phiếu hủy, sổ không tính, nhật ký ghi. Thu ngân
   không hủy được (nút không có; gửi tay: 403). Phiếu đã hủy không hủy lại.
8. **Cho** phiếu chi trả nhà cung cấp, tiền xe (đã có từ 0.7.0), **thì** vẫn lập ở trang Nhập hàng như cũ, thêm ô
   chọn tài khoản khi chuyển khoản; không hủy ở sổ quỹ (sai thì làm như cũ).
9. **Cho** Thiết lập, tab Sổ quỹ, **thì** chủ thêm loại (tên, thu hay chi, cần chọn gì), đổi tên, thôi dùng loại.
   Tên loại trùng (không phân biệt hoa thường) trong cùng thu hoặc chi: báo trùng.

---

### Câu chuyện 4 - Chuyển quỹ (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. **Cho** chủ hoặc quản lý chuyển 5.000.000 từ Tiền mặt sang VCB, **thì** có mã CQ, sổ Tiền mặt chi 5.000.000,
   sổ VCB thu 5.000.000; tổng các quỹ không đổi.
2. **Cho** quỹ đi trùng quỹ đến, số tiền ≤ 0, quỹ đến đã thôi dùng hoặc là "chưa rõ tài khoản", **thì** báo,
   không lưu.
3. **Cho** hủy chuyển quỹ, **thì** cả hai dòng gạch ngang.
4. **Cho** tài khoản đã thôi dùng còn tiền, hoặc quỹ "chuyển khoản chưa rõ tài khoản" còn tiền, **thì** chủ, quản lý
   chuyển được tiền ra khỏi quỹ đó (làm quỹ đi) sang quỹ đang dùng, để tồn về 0 (anh Dũng chốt 28/12/2026).

---

### Câu chuyện 5 - Chốt quỹ tiền mặt cuối ngày (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. **Cho** bấm "Chốt quỹ hôm nay", **thì** khung có tồn đầu ngày, thu, chi, tồn trên sổ; nhập số đếm được thì hiện
   lệch (thừa +, thiếu −).
2. **Cho** lệch khác 0, **thì** bắt ghi lý do. Lưu thì ghi lần chốt (ngày, tồn sổ, đếm được, lệch, lý do, người,
   lúc), nhật ký ghi.
3. **Cho** hôm nay đã chốt, **thì** thẻ quỹ ghi "đã chốt lúc …, lệch …"; thu ngân không chốt lại (nút không có;
   gửi tay: báo đã chốt); chủ, quản lý chốt lại được (T3).
4. **Cho** chủ xem "Lịch sử chốt", **thì** bảng các ngày: tồn sổ, đếm được, lệch, lý do, người chốt; ngày không chốt
   ghi "chưa chốt".

---

### Câu chuyện 6 - Trang Công nợ (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. **Cho** trang Công nợ, tab Khách, **thì** mỗi khách còn nợ một dòng: mã, tên, thầu hay không, số đơn còn nợ,
   tổng nợ, đơn còn nợ cũ nhất và số ngày; dòng tổng. Khách hết nợ không có dòng. Số khớp với trang Khách.
2. **Cho** ô tìm (mã, tên, SĐT), **thì** lọc; sắp mặc định theo đơn nợ cũ nhất, đổi được theo tổng nợ.
3. **Cho** bấm "Thu nợ", **thì** mở trang khách đó, ô thu nợ có sẵn.
4. **Cho** tab Nhà cung cấp, **thì** mỗi NCC còn nợ một dòng: mã, tên, số phiếu nhập còn nợ, tổng, phiếu cũ nhất;
   "Trả nợ" mở trang NCC.
5. **Cho** người không có quyền Xem công nợ, **thì** không có mục Công nợ ở thanh trên, gửi tay: 403.

---

### Câu chuyện 7 - Ô chọn ngân hàng dùng chung (Ưu tiên: P3)

**Tiêu chí nghiệm thu**:

1. **Cho** hồ sơ nhân viên, khối ngân hàng, và trang nhà cung cấp (ô ngân hàng, số tài khoản, chủ tài khoản mới),
   **thì** ô ngân hàng là ô chọn có tìm giống ở Thiết lập.
2. **Cho** tên ngân hàng cũ gõ tay, **thì** khớp theo T11; không khớp thì hiện chữ cũ kèm nhãn "chọn lại ngân hàng".
3. **Cho** danh sách ngân hàng, **thì** đủ theo danh sách VietQR lúc làm (78 ngân hàng, ví); có lệnh cập nhật danh
   sách từ VietQR (người làm phần mềm chạy, không phải người dùng).

### Trường hợp biên

- Hai người lập phiếu cùng lúc: mã không trùng (bộ đếm khóa như các chứng từ khác).
- Đơn "Cả hai": tiền mặt vào quỹ tiền mặt, phần chuyển khoản vào tài khoản đã chọn.
- Thối tiền: chỉ phần giữ lại vào quỹ (tiền khách đưa trừ tiền thối).
- Hủy đơn đã thu chuyển khoản: hoàn chuyển khoản chọn tài khoản chi; mặc định là tài khoản đơn đã thu.
- Ngày theo giờ Việt Nam (Asia/Ho_Chi_Minh); khoản lúc 23:59 vào hôm đó.
- Tài khoản thôi dùng có tồn khác 0: vẫn hiện thẻ (mờ) tới khi tồn về 0; chuyển quỹ đi được, không chuyển vào được
  (câu chuyện 4.4).
- Sổ quỹ một ngày nhiều dòng (300+): trang vẫn mở nhanh; khoảng ngày dài tối đa 93 ngày một lần xem.

## Yêu cầu *(bắt buộc)*

- **FR-901**: Thiết lập có danh sách tài khoản ngân hàng: thêm, sửa (tên gọi, chủ tài khoản; đổi ngân hàng, số
  tài khoản khi chưa có khoản nào), đặt mặc định, thôi dùng, dùng lại. Mỗi thay đổi ghi nhật ký.
- **FR-902**: Danh sách ngân hàng nằm trong phần mềm (mã BIN, tên viết tắt, tên đầy đủ, tạo được QR hay không);
  ô chọn tìm theo tên viết tắt, mã, tên đầy đủ, không dấu.
- **FR-903**: Mọi khoản chuyển khoản lập từ 0.10.0 ghi tài khoản (T5).
- **FR-904**: Ô trả tiền màn bán hàng hiện QR ngay khi có chuyển khoản, đổi theo tài khoản, số tiền.
- **FR-905**: Sổ quỹ theo quỹ và khoảng ngày, lấy từ mọi nguồn tiền (Câu chuyện 2.3), tồn đầu, tồn sau từng khoản,
  tồn cuối.
- **FR-906**: Phiếu chi (PC), phiếu thu khác (PT) có loại, quỹ, số tiền, đối tượng theo loại; hạn mức theo thiết lập.
- **FR-907**: Chuyển quỹ (CQ) giữa hai quỹ.
- **FR-908**: Phiếu chi, thu khác, chuyển quỹ không sửa; chủ, quản lý hủy kèm lý do.
- **FR-909**: Số dư đầu mỗi quỹ (T4).
- **FR-910**: Chốt quỹ tiền mặt mỗi ngày (T3), lịch sử chốt.
- **FR-911**: Trang Công nợ, tab Khách và Nhà cung cấp (T12).
- **FR-912**: Hồ sơ nhân viên, nhà cung cấp dùng ô chọn ngân hàng chung; tên cũ khớp theo T11.
- **FR-913**: Ba quyền mới (T6), kiểm ở máy chủ cho mọi đường dẫn.
- **FR-914**: Không có số tài khoản, tên chủ tài khoản thật trong mã nguồn, test, tài liệu (số giả 0000…).

### Thực thể

- **Tài khoản ngân hàng**: ngân hàng (mã BIN), số tài khoản, chủ tài khoản, tên gọi, mặc định, đang dùng.
- **Quỹ**: Tiền mặt, hoặc một tài khoản ngân hàng; "chưa rõ tài khoản" là quỹ ảo cho chuyển khoản không gắn tài khoản.
- **Khoản tiền** (dòng sổ quỹ): lúc, quỹ, thu hay chi, số tiền, chứng từ gốc, loại, người, đã hủy.
- **Phiếu chi, phiếu thu khác, chuyển quỹ**: chứng từ mới, như Thực thể ở trên.
- **Loại thu chi**: tên, thu hay chi, cần chọn (không, xe, nhân viên, thầu), đang dùng.
- **Số dư đầu**: quỹ, số tiền, tính từ lúc.
- **Lần chốt quỹ**: ngày, tồn sổ, đếm được, lệch, lý do, người, lúc.

## API và MCP *(bắt buộc, QT-09)*

- Agent được đọc: danh sách tài khoản (không kèm số tài khoản đầy đủ, chỉ 4 số cuối), sổ quỹ theo quỹ và ngày,
  tồn các quỹ, lịch sử chốt, trang Công nợ, danh sách ngân hàng.
- Agent được lập chờ duyệt: phiếu chi, phiếu thu khác, chuyển quỹ (người duyệt là chủ, quản lý); không lập thẳng.
- Agent không được: thêm, sửa tài khoản ngân hàng; số dư đầu; hủy phiếu; chốt quỹ.
- Chưa làm trong 0.10.0 (API chung làm sau phân quyền, như các đặc tả trước); đường dẫn trang đã tách để dùng lại.

## Tiêu chí thành công *(bắt buộc)*

- SC-901: Cuối ngày thu ngân biết két phải có bao nhiêu trong dưới 30 giây (mở Sổ quỹ).
- SC-902: Mọi đồng vào ra trong một ngày thử nằm đúng một quỹ; tổng thu trừ chi các quỹ khớp chứng từ gốc.
- SC-903: Khách quét QR đúng tài khoản, đúng số tiền ngay lúc chọn chuyển khoản, không cần mở xem trước.
- SC-904: Chủ thấy ai nợ lâu nhất trong một trang.

## Giả định

- Một cửa hàng, một két. Không bàn giao ca (anh chốt 27/12/2026).
- Không đối chiếu sao kê, không nối ngân hàng (câu 12, GĐ2 TC-04).
- Lương tính ở phần nhân sự sau này; ở đây chỉ ghi tiền đã chi.
- Danh sách ngân hàng VietQR là dữ liệu công khai; nhúng vào phần mềm không vi phạm điều giữ repo sạch.
