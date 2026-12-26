# Đặc tả tính năng: Đơn đặt, giao nhiều đợt, gom chuyến, trả trước

**Nhánh**: `feat/don-dat`

**Ngày tạo**: 2026-12-25

**Trạng thái**: Đã duyệt (anh Dũng 25/12/2026)

**Mã yêu cầu**: BH-05 (phần đơn đặt; báo giá để GĐ2), BH-06 (giao nhiều đợt, mỗi đợt một hóa đơn, tự tính
phần còn lại), HD-01 (cọc, trả trước trên đơn đặt, trừ khi giao), GH-02 (chia đơn thành nhiều phần giao: hàng,
số lượng, ngày), GH-03 (xe, tài xế, phụ theo chuyến)

**Vị trí trong lộ trình**: đặc tả #6 trong docs/pham-vi.md. Dựa trên specs/002-ban-hang-tai-quay (bán hàng,
hóa đơn, phiếu đổi trả), specs/003-khach-hang (nợ theo đơn, phiếu thu), specs/004-giao-hang (trang Chờ giao,
khung chi tiết, người đi giao, hẹn lấy, kéo thả). Bản 0.6.0.

**Giao diện**: bản vẽ 12 (docs/tai-lieu-chot/giao-dien/ban-ve-12-don-dat-chia-chuyen.html), anh Dũng xem và
chốt 25/12/2026. Bản vẽ là bản thử bấm được; số liệu, tên xe, người trong đó là giả.

**Đầu vào**: docs/yeu-cau.md, mục "Ghi chuyến" (cách giao hiện tại 24/12/2026, hai cách ghi tiền, phần
"Chốt 25/12/2026").

## Quyết định của anh Dũng (25/12/2026)

1. **Mọi đơn có giao là đơn đặt**: cách giao Xe nhà, Xe ngoài, Khách lấy · Hẹn lấy. Màn bán hàng nút cuối là
   **Lưu đơn đặt**, chưa ra hóa đơn. Khách lấy ngay: **Hoàn thành**, ra hóa đơn như hiện nay.
2. **Trang Chờ giao bốn cột**: **Đơn đặt → Soạn hàng → Đang giao → Xong hôm nay**. Đơn đặt mới lưu nằm ở cột
   Đơn đặt.
3. **Thẻ là một phần giao của một đơn đặt.** Mở thẻ, chọn món và số lượng để đưa sang cột kế (tách); phần còn
   lại ở lại. Hai phần của cùng đơn ở cùng cột, chưa lên xe, thì máy tự gom làm một thẻ.
4. **Chuyến xe gom một hay nhiều phần giao** (của một hay nhiều đơn). Mỗi chuyến một màu viền và nền riêng; xe,
   tài xế, phụ, Xe thu ghi theo chuyến. Cả khung chuyến bấm được để mở khung chi tiết chuyến.
5. **Lên xe một phần**: thẻ đã soạn xong, chọn một phần hàng đưa lên xe mới hoặc lên chuyến đang chờ; phần
   còn lại ở Soạn hàng, giữ dấu soạn xong. **Rút khỏi xe** thì gom lại với phần cùng đơn ở Soạn hàng.
6. **Tiền khách trả lúc đặt** (cọc hay trả hết) là **tiền trả trước của đơn đặt** (HD-01); cọc không phải loại
   tiền riêng.
7. **Mỗi phần giao ra một hóa đơn lúc Xe đi** (hẹn lấy: lúc Khách đã lấy); khách ký phần đó. Nợ chỉ tính hàng
   đã giao; tiền đã trả của đơn đặt tự trừ vào các hóa đơn phần, cũ trước (cách 1 ở yeu-cau.md).
8. **Đơn đặt giữ giá lúc đặt**: bảng giá đổi sau đó không đổi giá của đơn đặt.
9. **Không giữ hàng trong kho**; trang hàng hóa có cột **đang đặt** (tổng số còn trong các đơn đặt chưa giao).
10. **Người đi giao gắn với chuyến**, không gắn với thẻ. Chọn xe, tài xế, phụ lúc bán thì máy tạo sẵn một chuyến
    cho đơn đó.
11. **Khung chi tiết thẻ làm được mọi việc của đơn đang giao**: lập phiếu thu, trả hàng đã giao, bớt hàng chưa
    giao, Khách không lấy.
12. **Bố cục gọn** (anh Dũng sửa bản vẽ 25/12/2026): trên thẻ chỉ việc chính (Soạn cả đơn / Soạn xong / Giao
    xong / Đã nhận liên ký, ô chọn để xếp xe); việc với món đã chọn nằm ngay dưới bảng hàng trong khung chi tiết;
    đáy khung: việc chính, ↶ Lùi, **Khách không lấy** (để ngoài, không giấu), nút **⋯** cho việc ít dùng (In,
    Sửa thông tin giao, Rút khỏi xe, Bỏ xếp), nút **Xong** (đóng khung, như ✕; ✕ vẫn giữ). Mỗi cột cuộn riêng.
13. **Đơn đã bán ở 0.5.0 trở về trước** (đã có hóa đơn, chuyến) giữ nguyên, chạy hết theo cách cũ.
14. **Báo giá** (phần còn lại của BH-05) để GĐ2.

## Đề xuất của Claude (duyệt cùng đặc tả)

15. **Mã đơn đặt** dùng chung dãy số với hóa đơn hiện nay (BH000012…); hóa đơn của từng phần mang mã đơn đặt
    kèm số phần (vd BH000012-1, BH000012-2). Đơn chỉ một phần thì hóa đơn vẫn có đuôi -1 để mã không đổi khi
    sau này tách. Lý do: nhân viên tra theo một mã, phiếu in khớp thẻ.
16. **Phần giao rời Đơn đặt sang Soạn hàng** mới thôi sửa được món, số lượng bằng "Sửa đơn đặt"; sửa món, số
    lượng của đơn đặt (khi còn ở cột Đơn đặt) mở màn bán hàng với đơn đó, lưu lại vẫn giữ mã.
17. **Bước của phần giao**: Đơn đặt → Soạn hàng (chưa soạn xong / soạn xong) → Đang giao → Đã giao. "Tới nơi"
    của 0.5.0 bỏ khỏi luồng mới (bấm không bắt buộc, ít dùng); đơn cũ vẫn giữ.
18. **Xe đi** chỉ bấm được khi mọi thẻ trên chuyến đã soạn xong và chuyến đủ người (FR-206 của 004). Xe đi thì
    máy ra hóa đơn cho từng phần trên xe, cùng lúc.
19. **Giao xong / Giao thiếu**: trên khung thẻ Đang giao nhập số giao được; "Chỉ giao số đã nhập" thì hóa đơn
    phần đó sửa theo số thật giao, phần thiếu thành một phần mới quay về cột Đơn đặt (gom với phần cùng đơn ở
    đó). Chuyến xong khi mọi thẻ trên đó đã Giao xong hoặc Giao thiếu.
20. **↶ Lùi**: Soạn hàng → Đơn đặt (gom với phần cùng đơn); Đang giao → Soạn hàng (lùi cả chuyến, hủy các hóa
    đơn phần vừa ra, ghi nhật ký); Đã giao → Đang giao (như 0.5.0, chỉ trong ngày). Lùi không bao giờ xóa nhật ký.
21. **Bớt hàng chưa giao**: đơn đặt bớt món, số lượng; không ra phiếu đổi trả (chưa có hóa đơn). Tiền đã trả
    nhiều hơn giá trị đơn còn lại thì máy đề nghị hoàn khách (lập phiếu chi tiền mặt hoặc chuyển khoản) hoặc
    giữ làm trả trước; lý do bắt buộc.
22. **Trả hàng đã giao** dùng phiếu đổi trả hiện nay, trên hóa đơn phần chứa món đó (phần mới trước). Lý do bắt
    buộc.
23. **Khách không lấy** trên đơn đặt (cột Đơn đặt, Soạn hàng): hủy phần chưa giao của cả đơn, lý do bắt buộc;
    tiền trả trước dư thì như đề xuất 21. Phần đã giao giữ nguyên.
24. **Đơn đặt xong** khi không còn hàng chưa giao; khi đó nếu còn trả trước dư thì thẻ cuối hiện "Trả trước còn
    …", nhắc hoàn khách hoặc giữ làm tiền gửi (003).
25. **Khách lẻ** (không chọn khách) vẫn lưu đơn đặt được nếu trả đủ trước (khách lẻ không được nợ, 003); ô số
    điện thoại bắt buộc như 004.
26. **Cột "đang đặt"** ở trang hàng hóa chỉ là số để xem, không chặn bán, không cảnh báo ở bản này.
27. **Quyền** (anh Dũng 26/12/2026): mọi tài khoản xem được danh sách đơn đặt có một món (bấm số ở cột Đang
    đặt); mọi tài khoản bán hàng bớt hàng, Khách không lấy và hoàn trả trước được. Chia quyền chi tiết làm ở đặc
    tả tài khoản, nhân viên.

## Còn để mở

- [ ] Ai quyết gom chuyến, lúc nào (anh Dũng 25/12/2026: "khoan hãy nói"). Bản này: thu ngân và bất kỳ tài khoản
  bán hàng nào gom được; máy không tự gom (GĐ2–3).
- [ ] Bảng kê cả đơn in ở phần cuối (yeu-cau.md cách 1): bản này in hóa đơn từng phần có dòng "Đã giao tới nay /
  Còn lại"; mẫu bảng kê riêng chờ anh Dũng chốt mẫu in.
- [ ] Hạn trả nợ của hóa đơn phần: theo ngày ra hóa đơn phần (như hóa đơn thường); đổi nếu anh Dũng muốn tính
  theo ngày đặt.

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

### Câu chuyện 1 - Lưu đơn đặt ở màn bán hàng (Ưu tiên: P1)

Thu ngân nhận đơn có giao (hoặc khách hẹn lấy), ghi hàng, tiền trả trước, lưu đơn đặt; chưa ra hóa đơn.

**Kiểm độc lập**: bán cho KH000012 60 mét tôn, 20 cây sắt, 15 bao xi măng, Xe nhà, khách trả trước 2.000.000;
bấm Lưu đơn đặt; đơn hiện ở cột Đơn đặt trang Chờ giao; danh sách hóa đơn chưa có hóa đơn mới.

**Tiêu chí nghiệm thu**:

1. **Khi** cách giao là Xe nhà, Xe ngoài hoặc Hẹn lấy, **thì** nút cuối cột phải là **Lưu đơn đặt** (bấm được,
   không còn mờ như 0.5.0), nút Hoàn thành không hiện; cách giao Lấy ngay thì ngược lại, như hiện nay.
2. Lưu đơn đặt ghi: khách, hàng, số lượng, giá lúc đặt, thông tin giao (như 004), tiền trả trước (0 được),
   người đi giao nếu đã chọn. Đơn nhận mã BH… như hóa đơn, nháp bị xóa như khi Hoàn thành.
3. Tiền trả trước ghi thành phiếu thu của đơn đặt (tiền mặt, chuyển khoản như 003); in phiếu thu được.
4. Khách lẻ: trả trước nhỏ hơn tổng tiền thì không lưu được, báo "Khách lẻ phải trả đủ trước" (đề xuất 25).
5. Đã chọn xe, tài xế hoặc phụ lúc bán thì máy tạo một chuyến chờ (chưa đi) với người đó; phần giao của đơn
   nằm sẵn trên chuyến (quyết định 10).
6. In tạm tính vẫn in được trước khi lưu; sau khi lưu, in "Phiếu đơn đặt" (mẫu tạm tính có chữ ĐƠN ĐẶT, trả
   trước, còn lại) để dán bảng nếu muốn.
7. Lưu đơn đặt không đổi công nợ của khách (nợ chỉ tính hàng đã giao); trang khách hiện đơn đặt đang mở và
   tiền trả trước.

---

### Câu chuyện 2 - Tách phần, soạn hàng (Ưu tiên: P1)

Đơn đặt to giao nhiều đợt; người soạn soạn một phần trước.

**Kiểm độc lập**: mở thẻ BH000012 ở Đơn đặt, bớt số tôn còn 40 mét, bấm "Đưa món đã chọn sang Soạn hàng";
thấy hai thẻ cùng mã: Đơn đặt (20 mét tôn) và Soạn hàng (40 tôn, 20 sắt, 15 xi măng). Bấm Soạn hàng phần
còn lại: hai thẻ gom làm một.

**Tiêu chí nghiệm thu**:

1. Thẻ ở Đơn đặt có nút **Soạn cả đơn** (cả thẻ sang Soạn hàng). Khung chi tiết có bảng hàng với ô chọn và ô
   số lượng mỗi món (mặc định cả số); dưới bảng: **Đưa món đã chọn sang Soạn hàng**.
2. Tách: phần chọn thành phần mới ở cột kế; phần còn lại ở lại; cả hai mang cùng mã đơn đặt, nhãn "phần n"
   khi đơn có từ hai phần.
3. **Gom**: phần mới tới một cột mà ở đó đã có phần cùng đơn chưa lên xe thì máy gộp số lượng vào một thẻ, nhật
   ký ghi "gom".
4. Thẻ Soạn hàng có nút **Soạn xong** → thẻ có dấu "✓ soạn xong". ↶ Lùi đưa về Đơn đặt (gom).
5. Dưới bảng hàng ở Soạn hàng: **Món bỏ chọn về Đơn đặt** (tách ngược).
6. Số lượng chọn MUST lớn hơn 0 và không quá số ở thẻ; chọn hết là chuyển cả thẻ (không để thẻ rỗng).
7. Hai máy cùng tách một thẻ: máy sau báo "Thẻ vừa đổi ở máy khác", khung nạp lại (như 004).

---

### Câu chuyện 3 - Gom chuyến, lên xe một phần, xe đi (Ưu tiên: P1)

Một chuyến xe chở nhiều đơn, hoặc một phần của một đơn.

**Kiểm độc lập**: tích "chọn" hai thẻ đã soạn xong của BH000012 và BH000013, bấm "Xếp lên xe mới"; khung
chuyến 1 màu riêng hiện trong cột Soạn hàng chứa hai thẻ; bấm vào khung, chọn xe, tài xế; bấm Xe đi: chuyến
sang Đang giao, có hai hóa đơn BH000012-1, BH000013-1.

**Tiêu chí nghiệm thu**:

1. Thẻ Soạn hàng chưa lên xe có ô **chọn**; chọn ít nhất một thẻ thì hiện thanh: **Xếp lên xe mới**, **Thêm vào
   chuyến N** (mỗi chuyến đang chờ một nút, tô màu chuyến).
2. Kéo thẻ thả vào khung chuyến là thêm vào chuyến; kéo ra ngoài khung là Rút khỏi xe.
3. Khung chuyến: viền và nền màu riêng (vòng màu cố định, chuyến kế lấy màu kế), đầu khung "Chuyến N · xe ·
   tài xế · phụ", số thẻ; thẻ bên trong có dải màu chuyến bên trái. Bấm chỗ nào trong khung (trừ thẻ) mở khung
   chi tiết chuyến; bấm thẻ mở khung thẻ.
4. Đầu khung chuyến ở Soạn hàng có nút **Xe đi**, mờ khi còn thẻ chưa soạn xong và ghi "còn n thẻ chưa soạn
   xong".
5. **Lên xe một phần** (quyết định 5): trong khung thẻ Soạn hàng chưa lên xe, chọn món, số lượng, bấm **Lên xe
   mới** hoặc **Lên chuyến N** dưới bảng hàng; phần chọn lên xe thành thẻ riêng; phần còn lại ở Soạn hàng, giữ
   dấu soạn xong.
6. **Rút khỏi xe** (nút ⋯ của khung thẻ, hoặc kéo ra): thẻ về Soạn hàng, gom với phần cùng đơn ở đó.
7. Khung chi tiết chuyến: khối Người đi giao (như 004: Xe nhà / Xe ngoài, xe, tài xế, phụ, Xe thu; đổi là lưu,
   "✓ Đã lưu"); khối "Trên xe · n thẻ" liệt kê từng thẻ (bấm mở thẻ). Đáy: Xe đi (Soạn hàng) hoặc ↶ Lùi chuyến
   (Đang giao), nút ⋯ (In bảng kê chuyến, Bỏ xếp), Xong.
8. **Xe đi** thiếu xe, tài xế (Xe nhà) hoặc người chở (Xe ngoài): không đi, khối Người đi giao báo, con trỏ vào
   ô thiếu đầu tiên (như 004).
9. **Xe đi** đủ điều kiện: mọi thẻ trên chuyến sang Đang giao cùng lúc; mỗi thẻ ra một hóa đơn phần (đề xuất
   15) với hàng, số lượng, giá lúc đặt của thẻ đó; in được từng hóa đơn hoặc cả chuyến một lần.
10. **Bỏ xếp**: các thẻ về Soạn hàng (gom theo đơn), chuyến bị xóa nếu chưa đi; nhật ký ghi.
11. Chuyến chỉ có một thẻ vẫn là chuyến (đơn một chuyến như 0.5.0 chỉ là trường hợp riêng).
12. Thẻ hẹn lấy không lên xe được (không có ô chọn, kéo vào khung chuyến thì báo).

---

### Câu chuyện 4 - Giao xong, giao thiếu, liên ký (Ưu tiên: P1)

**Kiểm độc lập**: chuyến 1 Đang giao; thẻ BH000013 bấm Giao xong; thẻ BH000012 nhập tôn giao được 30/40, bấm
"Chỉ giao số đã nhập": hóa đơn BH000012-1 còn 30 mét tôn; thẻ mới 10 mét tôn ở cột Đơn đặt (gom với phần
còn lại của đơn).

**Tiêu chí nghiệm thu**:

1. Thẻ Đang giao có nút **Giao xong** (cả thẻ). Khung thẻ có ô "Giao được" mỗi món và nút **Chỉ giao số đã
   nhập, phần thiếu về Đơn đặt** dưới bảng hàng.
2. Giao thiếu: hóa đơn phần sửa theo số thật giao (nhật ký ghi số cũ, số mới); phần thiếu về Đơn đặt, gom.
3. Thẻ Giao xong sang Xong hôm nay; khi mọi thẻ của chuyến xong thì chuyến xong (khung chuyến biến mất khỏi
   Đang giao, các thẻ ở Xong hôm nay còn dải màu chuyến).
4. **Đã nhận liên ký** theo từng thẻ (từng hóa đơn phần); hẹn lấy không có liên ký (như 004).
5. ↶ Lùi chuyến ở Đang giao: cả chuyến về Soạn hàng, các hóa đơn phần của chuyến bị hủy (lý do "Lùi chuyến"),
   nhật ký ghi; thẻ nào đã Giao xong thì không lùi chuyến được, báo.
6. Hẹn lấy: thẻ Soạn hàng có **Khách đã lấy** (thay Soạn xong / lên xe); bấm thì ra hóa đơn phần và sang Xong
   hôm nay. Tách được như thẻ giao (khách lấy một phần).

---

### Câu chuyện 5 - Tiền và đổi trả trong khung thẻ (Ưu tiên: P1)

Nhân viên xử lý tiền, đổi trả của đơn đang giao ngay ở trang Chờ giao, không phải sang trang khác.

**Kiểm độc lập**: mở thẻ BH000013 (chưa trả), lập phiếu thu 500.000 tiền mặt; mở BH000012, bớt 5 bao xi măng
chưa giao với lý do "khách đổi ý"; tổng đơn giảm, nợ tính lại.

**Tiêu chí nghiệm thu**:

1. Khối **Tiền · đơn đặt BH…** (theo cả đơn đặt): Cả đơn · đã giao · đã trả; dòng "Còn nợ … (tính tới hết phần
   này)" hoặc "Trả trước còn …" hoặc "Đã trả đủ".
2. Còn phải trả thì có ô số tiền (mặc định số còn nợ, không có thì số còn phải trả cả đơn), chọn Tiền mặt /
   Chuyển khoản, nút **Lập phiếu thu**. Phiếu thu ghi vào đơn đặt, tự trừ vào các hóa đơn phần đã giao, cũ
   trước; dư thì là trả trước.
3. Danh sách phiếu thu và phiếu chi hoàn của đơn hiện dưới khối, có giờ.
4. Khối **Đổi trả**: **Trả hàng đã giao…** (chỉ khi đơn có phần đã giao; đề xuất 22), **Bớt hàng chưa giao…**
   (thẻ chưa giao; đề xuất 21), **Đổi hàng / thêm hàng…** (mở màn bán hàng với đơn đặt này; thêm món mới vào
   đơn đặt, giá hiện tại cho món mới).
5. Hộp trả/bớt: bảng món với số tối đa có thể trả/bớt, lý do bắt buộc, xem trước tiền hàng và tiền hoàn (nếu có,
   chọn tiền mặt / chuyển khoản).
6. Bớt hết hàng chưa giao và không còn phần đã giao thì đơn đặt rời bảng (như Khách không lấy).
7. Thẻ có nhãn "có đổi trả" khi đơn có trả hoặc bớt.
8. **Khách không lấy** ở đáy khung (Đơn đặt, Soạn hàng), chữ đỏ, như 004 nhưng theo đề xuất 23.

---

### Câu chuyện 6 - Bố cục trang Chờ giao (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. Bốn cột Đơn đặt, Soạn hàng, Đang giao, Xong hôm nay; tiêu đề cột có số thẻ, luôn nằm trên cùng; mỗi cột
   cuộn riêng, trang không cuộn.
2. Trên thẻ chỉ các nút ở quyết định 12; thẻ hiện mã, "phần n" (nếu có), địa chỉ (hẹn lấy: ngày hẹn), tóm tắt
   hàng, còn nợ (nếu có), nhãn đổi trả.
3. Khung thẻ: đầu (mã, phần, nhãn bước, ✕), thanh bước, khối Giao tới, Hàng (với việc món đã chọn ngay dưới),
   Các phần khác của đơn (bấm mở), Chuyến xe, Tiền, Đổi trả, Nhật ký; đáy như quyết định 12.
4. Kéo thả: Đơn đặt ↔ Soạn hàng (cả thẻ), vào/ra khung chuyến; cùng luật như nút; cột không thả được mờ đi.
5. Enter trên thẻ mở khung; Esc đóng khung trên cùng; Enter trong khung bấm nút chính (như 004).

---

### Câu chuyện 7 - Cột "đang đặt" ở trang hàng hóa (Ưu tiên: P3)

**Tiêu chí nghiệm thu**:

1. Trang hàng hóa có cột **Đang đặt**: tổng số lượng còn chưa giao của món đó trong mọi đơn đặt đang mở; 0
   thì để trống.
2. Bấm số mở danh sách các đơn đặt có món đó (mã, khách theo mã, số, cột đang ở).

### Trường hợp biên

- Đơn cũ (0.5.0 trở về trước, có hóa đơn và chuyến một-đơn): hiện trên trang Chờ giao như thẻ thường với các
  bước cũ (Chờ soạn → Đã soạn ở cột Soạn hàng, Đang giao, Xong hôm nay); không tách, không gom chuyến được;
  không có ở cột Đơn đặt. Hết đơn cũ thì không còn gì của luồng cũ.
- Bảng giá đổi sau khi đặt: hóa đơn phần vẫn giá lúc đặt (quyết định 8); món thêm sau qua "Đổi hàng / thêm hàng"
  lấy giá lúc thêm.
- Sửa đơn đặt khi đã có phần giao: chỉ sửa được phần còn ở cột Đơn đặt; phần đã ra hóa đơn thì dùng đổi trả.
- Khách trả nhiều lần trước khi giao: mọi phiếu thu cộng vào trả trước; nợ không âm.
- Giao thiếu phần cuối mà khách không muốn phần thiếu nữa: Khách không lấy (hoặc Bớt hàng chưa giao) trên thẻ
  phần thiếu ở Đơn đặt.
- Chuyến có thẻ của khách lẻ và khách thường: được; tiền mỗi thẻ tính theo đơn của nó.
- Lùi chuyến khi đã thu tiền của một phần: phiếu thu vẫn ở đơn đặt (là trả trước), không mất.
- Xe đi khi bảng giá đã đổi, giá vẫn giữ; khi một món của đơn đã ngưng bán: vẫn ra hóa đơn được.
- Hai máy cùng xếp một thẻ vào hai chuyến: máy sau báo "Thẻ vừa đổi ở máy khác".
- Ngày giao: mỗi phần giữ ngày giao của đơn đặt; đổi ngày cho một phần bằng "Sửa thông tin giao" trên thẻ đó.

## Yêu cầu *(bắt buộc)*

- **FR-301**: Đơn có cách giao Xe nhà, Xe ngoài, Hẹn lấy MUST lưu thành đơn đặt (không có hóa đơn); Lấy ngay
  MUST Hoàn thành ra hóa đơn như hiện nay.
- **FR-302**: Đơn đặt MUST giữ giá từng món lúc lưu; hóa đơn phần MUST dùng giá đó.
- **FR-303**: Tiền trả lúc đặt và mọi phiếu thu sau đó MUST ghi vào đơn đặt và tự trừ vào các hóa đơn phần đã
  giao theo thứ tự cũ trước; nợ của khách MUST chỉ tính hóa đơn phần chưa trả hết.
- **FR-304**: Khách lẻ MUST không lưu đơn đặt khi trả trước nhỏ hơn tổng tiền.
- **FR-305**: Mỗi phần giao MUST thuộc đúng một đơn đặt; tổng số lượng mỗi món qua mọi phần (chưa giao, đang
  giao, đã giao) MUST bằng số trên đơn đặt trừ số đã bớt.
- **FR-306**: Tách MUST giữ tổng số lượng; gom MUST xảy ra khi hai phần cùng đơn cùng cột và cùng chưa lên xe.
- **FR-307**: Chuyến MUST chứa một hay nhiều phần giao của một hay nhiều đơn đặt; người đi giao, Xe thu MUST ghi
  theo chuyến, cùng luật FR-206, FR-207 của 004.
- **FR-308**: Xe đi MUST chỉ khi mọi phần trên chuyến soạn xong và chuyến đủ người; Xe đi MUST ra đúng một hóa
  đơn cho mỗi phần trên chuyến, cùng một lần (cả hoặc không gì).
- **FR-309**: Giao thiếu MUST sửa hóa đơn phần theo số thật giao và tạo phần mới với số thiếu ở cột Đơn đặt.
- **FR-310**: Lùi chuyến từ Đang giao MUST hủy các hóa đơn phần của chuyến; không được khi đã có phần Giao xong.
- **FR-311**: Bớt hàng chưa giao, Khách không lấy MUST có lý do; tiền trả trước dư MUST hoàn bằng phiếu chi hoặc
  giữ làm trả trước theo chọn của nhân viên.
- **FR-312**: Trả hàng đã giao MUST dùng phiếu đổi trả của 002 trên hóa đơn phần.
- **FR-313**: Mọi việc (tách, gom, xếp, rút, xe đi, giao, lùi, thu, trả, bớt) MUST ghi nhật ký (ai, lúc nào,
  cũ, mới) theo đơn đặt và theo chuyến.
- **FR-314**: Mọi việc trên trang Chờ giao MUST kiểm thẻ chưa bị máy khác đổi; đổi rồi thì báo và nạp lại.
- **FR-315**: Trang Chờ giao MUST tự làm mới trong vòng 10 giây khi máy khác đổi (như FR-210).
- **FR-316**: Hóa đơn phần MUST in được, có mã đơn đặt và số phần, dòng "Đã giao tới nay / Còn lại", tiền trả
  trước đã trừ; không có chữ "phí giao", "phí vận chuyển", "cước" (FR-208).
- **FR-317**: Đơn bán trước bản 0.6.0 MUST chạy tiếp theo luồng 004, không đổi dữ liệu.
- **FR-318**: Trang hàng hóa MUST có cột Đang đặt theo câu chuyện 7.
- **FR-319**: Bố cục MUST theo bản vẽ 12 và quyết định 12; màu, cỡ chữ mới MUST đặt ở biến :root
  (TestStyle_ChiDungBien); màu chuyến MUST lấy từ một bảng màu cố định ở biến.
- **FR-320**: Mọi việc trên trang Chờ giao MUST làm được không cần chuột (bàn phím, điện thoại dùng nút); kéo
  thả chỉ là cách thêm.
- **FR-321**: Quyền: tài khoản bán hàng làm được mọi việc ở câu chuyện 1–6; sửa ghi chú phần đã giao, lùi phần
  đã giao quá ngày: chỉ chủ (như 004).

### Thực thể

- **Đơn đặt (order)**: mã BH…, khách (mã), thông tin giao, ngày lập, người lập, các dòng hàng (món, số đặt, giá
  lúc đặt), trạng thái (đang mở, xong, khách không lấy).
- **Phần giao (delivery part)**: thuộc một đơn đặt; số lượng từng dòng; cột (Đơn đặt, Soạn hàng, Đang giao, Đã
  giao); soạn xong (lúc, ai); thuộc chuyến nào (nếu có); hóa đơn phần (khi đã Xe đi / Khách đã lấy); liên ký.
- **Chuyến xe (trip)**: số chuyến, màu, cách (Xe nhà / Xe ngoài), xe, tài xế, phụ, người chở, Xe thu, các bước
  (xe đi, xong: lúc, ai); chứa một hay nhiều phần giao. Thay chuyến một-đơn của 004 cho đơn mới.
- **Hóa đơn phần**: hóa đơn như 002, có mã đơn đặt và số phần; nợ, phiếu thu, đổi trả dùng như hóa đơn thường.
- **Tiền đơn đặt**: các phiếu thu (trả trước, thu sau), phiếu chi hoàn; phân bổ vào hóa đơn phần cũ trước.
- **Bớt hàng**: dòng, số bớt, lý do, lúc, ai.

## API và MCP *(bắt buộc, QT-09)*

- **Đọc**: đơn đặt (dòng, giá, trả trước, các phần, cột đang ở), chuyến và thẻ trên chuyến, hóa đơn phần, cột
  Đang đặt theo món.
- **Ghi ngay**: không có.
- **Ghi chờ duyệt**: agent soạn đơn đặt (như soạn nháp bán hàng): thu ngân mở, xem, bấm Lưu đơn đặt.
- **Không mở**: tách, gom, xếp chuyến, xe đi, giao, lùi, phiếu thu, bớt hàng, trả hàng, Khách không lấy (tiền và
  hàng thật; GĐ2 mở dần cho app tài xế GH-06 và máy tự xếp chuyến GH-10).

## Tiêu chí thành công *(bắt buộc)*

- **SC-301**: Lưu một đơn đặt có giao không lâu hơn Hoàn thành một đơn giao ở 0.5.0 quá 5 giây.
- **SC-302**: Trường hợp 24/12/2026 (hẹn giao hết, chỉ giao được một phần) làm xong trên trang Chờ giao không
  cần phiếu trả và đơn mới; khách ký đúng hóa đơn phần đã nhận.
- **SC-303**: Một chuyến chở 3 đơn được xếp, gán người, xe đi trong dưới 1 phút.
- **SC-304**: Với mọi đơn đặt, tổng hóa đơn phần cộng phần chưa giao cộng hàng bớt bằng đơn đặt; tổng phiếu thu
  trừ phiếu chi bằng tiền đã trừ vào hóa đơn phần cộng trả trước còn lại (kiểm tự động).
- **SC-305**: Sau 2 tuần dùng, anh Dũng xác nhận không còn ghi giấy riêng cho đơn giao nhiều đợt.

## Giả định

- Tồn kho chưa có (đặc tả #7): "tồn kho trừ lúc Xe đi" nghĩa là hóa đơn phần là chứng từ xuất kho; khi làm #7,
  kho trừ theo hóa đơn phần. Cột Đang đặt tính từ đơn đặt, không cần kho.
- Báo giá, giữ hàng trong kho, máy tự gom chuyến, giờ hẹn: không làm ở bản này.
- Người đi giao chưa đăng nhập (như 004); mọi bấm trên trang Chờ giao là của tài khoản bán hàng.
- **Chức năng mẫu in chưa làm** (anh Dũng nhắc 25/12/2026): hóa đơn phần, phiếu đơn đặt, bảng kê chuyến dùng
  trang in hóa đơn cố định hiện nay (002), chỉ thêm dòng mã phần, trả trước, "Đã giao tới nay / Còn lại". Bố cục
  in riêng cho từng loại phiếu chờ đặc tả mẫu in.
