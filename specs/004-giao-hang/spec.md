# Đặc tả tính năng: Giao hàng một chuyến trên hóa đơn, trang Chờ giao

**Nhánh**: `feat/giao-hang`

**Ngày tạo**: 2026-12-24

**Trạng thái**: Đã duyệt (anh Dũng 25/12/2026); phần thêm (quyết định 19–24, câu chuyện 6) anh Dũng duyệt
25/12/2026 tối; bản 0.4.0 đã phát hành. **Phần thêm 2** (quyết định 25–37, câu chuyện 7, 8, 9, FR-215–225,
bản 0.5.0): anh Dũng duyệt 25/12/2026

**Mã yêu cầu**: GH-01 (cách giao), GH-02 (phần một chuyến), GH-03 (xe, tài xế, phụ, giờ hẹn để sau, người nhận),
GH-04 (phụ xe thu khách gõ tay, tiền xe ngoài thu), GH-08 (địa chỉ giao, chọn lại địa chỉ cũ), BH-04 (phần
địa chỉ giao; chưa danh mục công trình)

**Vị trí trong lộ trình**: phần sau của đặc tả #5 trong docs/pham-vi.md (5b). Phần đầu (5a) là
specs/003-khach-hang. Đơn đặt, giao nhiều chuyến, giao một phần, cọc: đặc tả #6. Bản 0.4.0.

**Giao diện**: bản vẽ 9 (docs/tai-lieu-chot/giao-dien/ban-ve-9-giao-hang.html), anh Dũng đã xem 25/12/2026.
Phần thêm 2: bản vẽ 10 (cột phải màn bán hàng, anh Dũng chọn kiểu D) và bản vẽ 11 (khung chi tiết chuyến),
cùng thư mục, anh Dũng chốt 25/12/2026.

**Đầu vào**: cách giao hiện tại và các câu trả lời của anh Dũng 24/12/2026, ghi ở docs/yeu-cau.md (mục
"Ghi chuyến", "Xe đi giao", "Bảng phí giao", "Xe ngoài") và docs/noi-bo/phi-giao-hang.md.

## Cách giao hiện tại (anh Dũng 24/12/2026)

Khách đặt giao thì nhân viên viết tay một phiếu, dán lên bảng. Phiếu đó chính là hóa đơn: hóa đơn được dùng
luôn làm phiếu giao. Ai rảnh nhìn bảng soạn hàng rồi tự bắt cặp
đi giao. Đơn nào giao trước, giao lúc nào do 2 thu ngân sắp; đơn cần hơn một phụ thì hỏi lại thu ngân. Tài
xế, phụ có điện thoại thông minh. Thường thu ngân nhận đơn trước, lúc xe đi mới biết xe nào, ai đi.

## Quyết định của anh Dũng (24/12/2026)

1. Thu ngân nhận đơn trước; xe, tài xế, phụ ghi sau, lúc sắp chuyến hoặc lúc xe đi.
2. **Phụ xe** thu khách: thu ngân gõ tay (khoản "Thu khác" tên mặc định "Phụ xe", đã có ở 0.2.0); máy chưa
   tự tính theo bảng phí.
3. **Xe ngoài** (gọi thay "xe lôi", anh Dũng 25/12/2026): xe thuê ngoài, có thể là xe lôi hay xe khác. Hai số
   riêng: **Phụ xe** là tiền thu của khách (khoản Thu khác trên đơn, in cho khách); **Xe thu** là tiền xe ngoài
   thu cửa hàng (ô của chuyến, chỉ nội bộ, không in, để trống được, ghi bổ sung sau, kể cả sau khi giao xong).
   Hai số khác nhau được (xe thu một giá, cửa hàng thu khách giá khác). Thay cách ghi 24/12/2026 ("khách trả
   vào phụ thu, cửa hàng trả ghi ô nội bộ").
4. **Bảng xe** GĐ1: biển số, tên gọi, còn dùng hay không. Xe ngoài không vào bảng: ghi tên hoặc số điện thoại
   người chở.
5. **Tài xế, phụ** chọn từ danh sách người có dấu "đi giao"; họ chưa cần tài khoản đăng nhập.
6. **Địa chỉ giao**: máy gợi ý các địa chỉ đã giao trước của khách. Chưa làm danh mục công trình.
7. Làm trang **Chờ giao** bản đơn giản, thay cái bảng dán phiếu.
8. Ghi lại giờ soạn xong, xe đi, tới nơi, giao xong và ai đi chuyến nào (dữ liệu cho tính lương, điều phối
   tự động sau này, GĐ2–3).
9. Đơn giao một chuyến gắn thẳng vào hóa đơn. Nhiều chuyến, giao một phần: đặc tả #6.
10. **Hóa đơn là phiếu giao**, như hiện nay (anh Dũng 24/12/2026): không thêm mẫu "phiếu giao" riêng. Hóa
    đơn của đơn giao in thêm khối giao hàng; tờ in ra dán lên bảng để soạn, rồi theo xe để khách ký nhận.
11. **Tiền khách trả lúc nhận hàng** (anh Dũng 24/12/2026): đưa cho người giao; khách chuyển khoản thì người
    giao chụp lại. Về tới cửa hàng, người giao đưa tiền mặt hoặc thu ngân kiểm chuyển khoản, rồi lập phiếu
    thu (như thu nợ đã có). Không thêm cách trả mới: đơn giao có khách mà chưa trả là đơn còn nợ như thường.
    Khách lẻ không có chuyện đặt giao mà chưa trả (họ để lại số điện thoại và trả trước); máy giữ luật
    khách lẻ không được nợ (003 FR-104).
12. **Ngày giao, chưa hẹn giờ** (anh Dũng 25/12/2026): ô Hẹn giao chỉ có ngày, mặc định hôm nay, sửa được;
    ô giờ để mờ, ghi "chưa có ở bản này", không nhập được. Ô nào bắt buộc thì nhãn có dấu **\***.

19. **Khách không lấy nữa** (anh Dũng 25/12/2026): mỗi thẻ ở trang Chờ giao có nút **Khách không lấy**; bấm
    thì máy tự lập **phiếu đổi trả toàn bộ hàng còn phải giao**, lý do bắt buộc. Thu ngân bấm được (không chỉ
    chủ). Thẻ rời trang Chờ giao; chuyến không tính là đã giao.
20. **Sửa thông tin giao ngay trên thẻ** (anh Dũng 25/12/2026): mỗi thẻ có nút **Sửa**, khung sửa điền sẵn
    thông tin giao hiện tại. Chỉ sửa thông tin giao (địa chỉ, người nhận, số điện thoại, ngày giao, ghi chú
    giao), giữ mã đơn. Đổi hàng, số lượng thì làm phiếu đổi trả như thường, không có "sửa đơn" ở đây.
21. **Đếm chuyến theo người** (anh Dũng 25/12/2026): chỉ đếm chuyến Đã giao, khoảng ngày theo ngày đã giao.

## Đề xuất của Claude (duyệt cùng đặc tả)

13. Cách giao có 3 loại: **Khách lấy** (mặc định, bán tại quầy không phải đụng tới), **Xe nhà**, **Xe ngoài**.
14. Mỗi đơn giao có một **chuyến** với 4 bước: Chờ soạn → Đã soạn → Đang giao → Đã giao. Mỗi bước ghi lúc
    bấm và người bấm. "Tới nơi" là bước phụ, bấm được khi biết (tài xế gọi về), bỏ qua được. Bấm nhầm thì
    lùi một bước, nhật ký giữ cả lần bấm nhầm.
15. GĐ1 thu ngân (hoặc tài khoản bán hàng bất kỳ) bấm các bước ở trang Chờ giao; người đi giao chưa bấm
    trên điện thoại (app tài xế là GH-06, GĐ2).
16. Tài xế mang liên có chữ ký về thì bấm **Đã nhận liên ký** trên đơn (mau-in.md: "đánh dấu đã ký nhận
    trên đơn"). Chụp ảnh liên ký để GH-06.
17. Bảng xe, danh sách người đi giao do chủ quản lý (thêm, sửa, ngưng dùng; không xóa người, xe đã đi
    chuyến).
18. Đơn đã giao xong không đổi được thông tin giao, trừ ghi chú và ô Xe thu (quyết định 3); muốn sửa thì chủ
    sửa, có nhật ký.
22. **Khách không lấy** chỉ có ở bước **Chờ soạn, Đã soạn** (hàng chưa lên xe). Xe đã đi mà khách không lấy:
    chờ xe về rồi làm phiếu đổi trả thường. *(Anh Dũng duyệt 25/12/2026.)*
23. Phiếu đổi trả của nút Khách không lấy **không tính phí trả hàng** và không chặn theo số ngày được trả, vì
    hàng chưa rời cửa hàng. *(Anh Dũng duyệt 25/12/2026.)*
24. Đơn không còn hàng phải giao (đã trả hết, bằng nút Khách không lấy hay phiếu đổi trả thường) thì rời trang
    Chờ giao; chuyến giữ bước cũ, nhật ký ghi "Khách không lấy" hoặc "Đã trả hết hàng", không vào số chuyến.
    Anh Dũng 25/12/2026, bản này giữ như vậy: đơn đã trả hết vẫn ra khi lọc bước Chờ soạn, Đã soạn ở trang Đơn hàng;
    đơn đang giao mà trả hết cũng rời bảng, chuyến để ở Đang giao. Đơn đã giao rồi mới trả hết thì thẻ còn ở cột
    Đã giao hôm nay.

## Phần thêm 2 (anh Dũng 25/12/2026, bản 0.5.0)

25. **Cột phải màn bán hàng chia khối** (bản vẽ 10 kiểu D): mỗi phần (Ngày bán, Khách, Tiền, Trả tiền, Giao
    hàng, nút) một khối trắng bo góc trên nền xám nhạt; tiêu đề nhỏ in hoa, nút của phần (Đổi, Sửa) bên phải
    tiêu đề; "Khách cần trả" có nền nhấn; bỏ các dòng chú thích thừa; ba nút Xóa nháp · In tạm tính · Lưu đơn
    đặt trên một hàng, không còn nhãn "sau".
26. **Bỏ ô Người nhận**: người nhận là khách. Ô SĐT nhận tự điền số của khách (lần giao gần nhất nếu có), sửa
    được. Bỏ cả ở khung Sửa trên thẻ. Đơn cũ đã ghi người nhận giữ nguyên trong dữ liệu, chỉ không có ô nhập.
27. **Chọn người đi giao ngay lúc bán**: ô Giao hàng có nhóm "Người đi giao · điền sau được" (Xe nhà: Xe, Tài
    xế, Phụ; Xe ngoài: Người chở, Xe thu, Phụ). Thường tới lúc giao mới điền, nhưng đơn ít thì sắp ngay lúc bán.
28. **Ô Giao hàng thu gọn** khi đã đủ địa chỉ và số điện thoại: hai dòng tóm tắt, bấm "Sửa (F10)" mới mở ra;
    nhóm Người đi giao luôn hiện dưới phần tóm tắt.
29. **Khung chi tiết chuyến làm lại** (bản vẽ 11): trượt ra từ bên phải, bo góc, chữ lớn hơn, chia khối như
    cột phải kiểu D; có thanh bước; các nút bước, Sửa, Khách không lấy, In hóa đơn luôn nằm ở đáy khung.
30. **Bỏ khung Gán người riêng**: chọn Xe nhà / Xe ngoài, xe, tài xế, phụ ngay trong khung chi tiết, đổi là lưu.
31. **Kéo thả thẻ** giữa các cột ở trang Chờ giao (thêm vào các nút, không thay).

Đề xuất của Claude trong phần thêm 2 (anh Dũng duyệt cùng đặc tả):

32. Nút Lưu đơn đặt vẫn mờ, chưa bấm được tới đặc tả #6; rê chuột vào hiện "Làm ở phần đơn đặt hàng".
33. Kéo thả theo đúng luật của nút: kéo tới Đang giao mà chưa đủ người thì thẻ về chỗ cũ, khung chi tiết mở
    ra và báo ngay ở phần Người đi giao; kéo tới trước nhiều cột (vd Chờ soạn sang Đã giao) thì máy ghi đủ các
    bước ở giữa cùng lúc; kéo lùi chỉ được một cột (như ↶ Lùi), xa hơn thì báo. Kéo thả chỉ cho chuột; điện
    thoại, máy tính bảng dùng nút.
34. Khung Sửa, Khách không lấy cũng bo góc, chữ lớn hơn theo cùng kiểu; trên thẻ ở bảng vẫn giữ các nút.

Thêm sau (anh Dũng 25/12/2026, theo đề xuất của Claude):

35. **Đổi cách giao trên thẻ**: đơn đang chờ giao đổi được Xe nhà ↔ Xe ngoài (vd xe nhà kẹt, phải kêu xe ngoài)
    ở khối Người đi giao của khung chi tiết và ở khung Sửa trên thẻ, mọi bước trước Đã giao (cả khi xe đã đi:
    xe nhà hư giữa đường). Đổi không đổi tiền khách trả (Phụ xe giữ nguyên; Xe thu là nội bộ).
36. **Khách lấy có hai loại**: **Lấy ngay** (mặc định, như hiện nay, không lên trang Chờ giao) và **Hẹn lấy**
    (khách đặt trước, cửa hàng soạn sẵn, khách tới lấy sau; có ngày hẹn; lên trang Chờ giao). Thẻ hẹn lấy có
    nhãn "khách lấy", đi Chờ soạn → Đã soạn → **Khách đã lấy** (không Đang giao, Tới nơi, không người đi giao,
    không tính chuyến). Cột cuối trang Chờ giao đổi tên **"Xong hôm nay"** (đã giao và khách đã lấy).
37. **Đổi sang Khách tự lấy** (khách gọi báo tự tới lấy): đơn giao đổi thành hẹn lấy, giữ bước đang ở (Chờ
    soạn, Đã soạn); xe đã đi thì không đổi được (chờ xe về, Lùi rồi đổi). Ngược lại, đơn hẹn lấy đổi sang Xe
    nhà, Xe ngoài được (điền thêm địa chỉ, số điện thoại).

## Còn để mở

- [x] Giấy dán bảng, giấy đưa tài xế: hóa đơn dùng luôn làm phiếu giao (quyết định 10, 24/12/2026).
- [x] Khách trả tiền lúc nhận hàng: quyết định 11 (24/12/2026).
- [ ] Đơn đặt hàng và chia chuyến (giao nhiều đợt): anh Dũng bàn sau phần thêm 2, đặc tả #6.
- [ ] Bảng phí phụ xe: khi anh Dũng chốt (docs/noi-bo/phi-giao-hang.md), máy gợi ý số theo bảng (GH-04).
- [ ] Lương tài xế, phụ (yeu-cau.md): dữ liệu chuyến của đặc tả này đủ để tính sau.

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

### Câu chuyện 1 - Ghi giao hàng lúc bán (Ưu tiên: P1)

Khách gọi điện hoặc tới quầy đặt hàng giao tới nhà. Thu ngân lập đơn như thường, chọn cách giao, ghi địa
chỉ, người nhận, ngày giao, phụ xe, rồi Hoàn thành. Đơn vào trang Chờ giao.

**Kiểm độc lập**: lập một đơn Xe nhà có địa chỉ, ngày giao, phụ xe 50.000; đơn có trên trang Chờ giao ở
bước Chờ soạn, hóa đơn in có khối giao.

**Tiêu chí nghiệm thu**:

1. **Khi** mở nháp mới, **thì** cách giao là Khách lấy; bán tại quầy không phải đụng tới ô giao.
2. **Khi** chọn Xe nhà hoặc Xe ngoài, **thì** hiện các ô: địa chỉ giao, người nhận, số điện thoại người nhận,
   ngày giao (mặc định hôm nay; ô giờ mờ, quyết định 12), ghi chú giao. Nhãn ô bắt buộc có dấu *: Địa chỉ
   giao *, Số điện thoại người nhận *. Địa chỉ, người nhận, số điện thoại điền sẵn theo lần
   giao gần nhất của khách, chưa có thì theo thông tin khách; sửa được. Chọn Xe ngoài thì có thêm ô Người chở
   và ô **Xe thu** (nội bộ, không in, để trống được; quyết định 3), cả hai ghi bổ sung sau được ở trang Chờ giao.
   Ô ngày giao nằm gọn trong ô giao, không tràn ra ngoài.
   *Phần thêm 2: bỏ ô người nhận (câu chuyện 7 tiêu chí 2); Người chở, Xe thu vào nhóm Người đi giao (7.4).*
3. **Khi** bấm vào ô địa chỉ giao của đơn có khách, **thì** hiện các địa chỉ khách từng được giao (mới
   trước, không trùng), chọn một cái thì điền cả người nhận, số điện thoại của lần đó.
4. **Khi** đơn giao mà thiếu địa chỉ giao hoặc số điện thoại người nhận, **thì** không Hoàn thành được,
   báo "Đơn giao cần địa chỉ và số điện thoại người nhận"; khung xem trước không có nút Hoàn thành.
5. **Khi** bấm "+ Phụ xe", **thì** thêm khoản Thu khác tên "Phụ xe", con trỏ vào ô số tiền (gõ tay). Xe ngoài
   cũng thu khách bằng khoản này (tên "Phụ xe", đổi tên được, không dùng chữ "phí giao", "vận chuyển").
6. **Khi** Hoàn thành đơn giao, **thì** đơn có một chuyến ở bước Chờ soạn, hiện trên trang Chờ giao.
7. **Khi** xem trước và in hóa đơn đơn giao, **thì** có khối "Giao tới" ngay dưới dòng khách: địa chỉ,
   người nhận, số điện thoại, ngày giao, ghi chú giao, cách giao (Xe nhà / Xe ngoài). Tờ hóa đơn này
   dán lên bảng để soạn rồi theo xe để khách ký (quyết định 10). Không in tiền xe ngoài thu, không in chữ "phí giao", "vận chuyển", "cước".
8. Cách giao, các ô giao lưu vào nháp như các ô khác (đổi là lưu); đổi cách giao về Khách lấy thì các ô giao
   ẩn đi nhưng vẫn giữ trong nháp tới khi Hoàn thành (Hoàn thành Khách lấy thì không lưu thông tin giao).

### Câu chuyện 2 - Trang Chờ giao thay bảng dán phiếu (Ưu tiên: P1)

Người soạn hàng, thu ngân nhìn một trang để biết đơn nào chờ soạn, đơn nào xe đang đi, đơn nào xong.

**Kiểm độc lập**: có 3 đơn giao ở 3 bước; trang Chờ giao chia đúng cột, bấm bước tiếp theo thì đơn
chuyển cột, ghi lúc và người bấm.

**Tiêu chí nghiệm thu**:

1. Trang **Chờ giao** (link trên thanh menu, sau Đơn hàng) chia 4 cột như cái bảng: Chờ soạn · Đã soạn ·
   Đang giao · Đã giao hôm nay. Mỗi thẻ: mã đơn, ngày giao (chỉ ghi khi khác hôm nay; đỏ "trễ" khi qua ngày mà chưa giao), địa chỉ giao,
   người nhận, số điện thoại, khách, tóm tắt hàng (3 dòng đầu, "+ n hàng"), xe, tài xế, phụ, Phụ xe thu khách,
   "Còn nợ X" (đỏ) khi đơn chưa trả đủ.
   *Phần thêm 2: thẻ không còn dòng người nhận (đơn cũ có người nhận vẫn hiện).*
2. Thứ tự trong cột: ngày giao sớm trước; cùng ngày thì đơn lập trước đứng trước.
3. **Khi** bấm bước tiếp theo trên thẻ (Đã soạn, Xe đi, Giao xong), **thì** thẻ sang cột đó, máy ghi lúc
   và người bấm; "Tới nơi" bấm được ở cột Đang giao, không bắt buộc.
4. **Khi** bấm "Xe đi" mà chuyến chưa có xe và tài xế (Xe nhà) hoặc chưa có người chở (Xe ngoài), **thì** mở
   khung gán người (câu chuyện 3), gán xong mới sang Đang giao.
   *Phần thêm 2: thay bằng câu chuyện 8 tiêu chí 5 (báo ở khối Người đi giao của khung chi tiết).*
5. **Khi** bấm nhầm, **thì** "Lùi một bước" đưa thẻ về cột trước; nhật ký giữ cả lần bấm nhầm và lần lùi.
6. Trang tự làm mới khi máy khác đổi (thu ngân kia, máy ở kho), trong vòng 10 giây, không mất chỗ đang xem.
7. **Khi** bấm vào thẻ, **thì** mở khung chi tiết: thông tin giao, các hàng, lịch sử các bước (lúc, ai),
   nút In hóa đơn, Gán người, Đã nhận liên ký, **Thu tiền** (khi còn nợ: mở khung lập phiếu thu của đơn như
   trang Đơn hàng, tiền mặt hoặc chuyển khoản; phiếu thu ghi thêm người giao của chuyến, quyết định 11).
   *Phần thêm 2: khung chi tiết làm lại theo câu chuyện 8; nút Gán người bỏ, gán ngay trong khung.*
8. Cột Đã giao chỉ hiện đơn giao xong hôm nay; đơn cũ hơn xem ở trang Đơn hàng (câu chuyện 5).
9. Đơn bị hủy rời trang Chờ giao.

### Câu chuyện 3 - Gán xe, tài xế, phụ (Ưu tiên: P1)

Lúc sắp chuyến hoặc lúc xe đi, thu ngân ghi xe nào, ai lái, ai phụ.

**Tiêu chí nghiệm thu**:

1. **Khi** mở khung Gán người của chuyến Xe nhà, **thì** chọn xe (danh sách xe còn dùng: biển số, tên gọi),
   tài xế (một người đi giao), phụ (không hoặc nhiều người, không trùng tài xế).
   *Phần thêm 2: không còn khung Gán người riêng; chọn trong khung chi tiết (câu chuyện 8 tiêu chí 4) hoặc lúc
   bán (câu chuyện 7 tiêu chí 4).*
2. **Khi** chuyến là Xe ngoài, **thì** ô Người chở (tên hoặc số điện thoại, gõ tay, máy gợi ý tên đã gõ
   trước), ô **Xe thu** (tiền xe ngoài thu cửa hàng, gõ tay, để trống được), phụ của cửa hàng đi kèm (không
   hoặc nhiều). Ô Xe thu ghi rõ "Nội bộ, không in"; bên cạnh hiện Phụ xe thu khách của đơn để so.
   Ô Xe thu sửa được cả sau Đã giao (mỗi lần sửa ghi nhật ký); thẻ Đã giao của chuyến xe ngoài chưa ghi Xe
   thu có nhãn "chưa ghi xe thu".
3. Gán, đổi người được ở mọi bước trước Đã giao; mỗi lần đổi ghi nhật ký (ai, cũ, mới, lúc nào).
4. Một người đi nhiều chuyến cùng lúc được (giao ghép nhiều nhà một chuyến xe); máy không chặn, thẻ ghi
   "cùng xe với BH…" khi hai chuyến Đang giao cùng xe.
5. Tiền Xe thu không hiện trên hóa đơn, phiếu in, khung xem trước cho khách; hiện ở khung chi tiết
   chuyến và trang Đơn hàng (cột ẩn, bật được) cho tài khoản bán hàng.

### Câu chuyện 4 - Bảng xe, người đi giao (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. Chủ thêm, sửa xe: biển số (bắt buộc, không trùng), tên gọi ("xe tải nhỏ"), còn dùng.
2. Chủ thêm, sửa người đi giao: tên (bắt buộc), số điện thoại, còn làm. Không cần tài khoản.
3. **Khi** ngưng dùng xe hoặc người, **thì** không còn trong danh sách chọn; chuyến cũ vẫn ghi đúng tên.
4. **Khi** xe, người đã đi chuyến, **thì** không xóa được (chỉ ngưng dùng); chưa đi chuyến nào: chủ xóa được.
5. **Khi** nhân viên (không phải chủ) mở trang bảng xe hoặc người đi giao để sửa, **thì** không được (403);
   xem danh sách để chọn thì được.

### Câu chuyện 6 - Khách không lấy, sửa thông tin giao trên thẻ (Ưu tiên: P1)

Khách gọi báo không lấy nữa, hoặc dời ngày, đổi số điện thoại người nhận. Thu ngân làm ngay trên thẻ ở trang
Chờ giao, không phải tìm đơn ở trang Đơn hàng (quyết định 19, 20).

**Kiểm thử độc lập**: một đơn giao ở Chờ soạn: bấm Sửa, dời ngày giao sang mai, sửa số điện thoại, in lại
hóa đơn thấy số mới; một đơn khác bấm Khách không lấy, gõ lý do, thẻ rời bảng, có phiếu đổi trả toàn bộ.

**Tiêu chí nghiệm thu**:

1. **Khi** bấm **Sửa** trên thẻ (hoặc trong khung chi tiết), **thì** mở khung sửa điền sẵn: địa chỉ giao\*,
   người nhận, số điện thoại\*, ngày giao\*, ghi chú giao; mã đơn, khách, hàng, tiền chỉ hiện, không sửa. Bấm
   vào ô địa chỉ vẫn có danh sách địa chỉ cũ của khách (như ô Giao hàng lúc bán).
2. **Khi** lưu, **thì** đơn giữ mã cũ, thẻ, hóa đơn in lại, khung chi tiết đơn hiện thông tin mới; nhật ký ghi
   mỗi ô đổi (ai, cũ, mới, lúc nào). Bỏ trống ô bắt buộc hay ngày giao trước ngày bán thì báo, không lưu.
3. **Khi** dời ngày giao sang ngày sau, **thì** thẻ hết chữ "trễ" (nếu có) và ghi ngày giao mới.
4. **Khi** chuyến đã Đang giao, **thì** vẫn sửa được (tài xế gọi về báo sai địa chỉ). **Khi** đã Đã giao,
   **thì** chỉ chủ sửa được, và chỉ ô ghi chú giao (quyết định 18).
5. **Khi** bấm **Khách không lấy** trên thẻ ở Chờ soạn hoặc Đã soạn, **thì** mở khung: các hàng còn phải giao
   (chỉ hiện, trả hết, không sửa số), ô **Lý do\*** (bắt buộc), tiền hoàn máy tự tính như phiếu đổi trả
   (khách đã trả thì chọn hoàn tiền mặt hay chuyển khoản; đang nợ thì trừ vào nợ trước).
6. **Khi** xác nhận, **thì** máy lập một phiếu đổi trả toàn bộ hàng còn phải giao, ghi lý do, không phí trả hàng;
   thẻ rời trang Chờ giao ở mọi máy trong 10 giây; trang Đơn hàng thấy hóa đơn "Có đổi trả" và phiếu đổi trả.
7. **Khi** chuyến đã Đang giao hoặc Đã giao, **thì** thẻ không có nút Khách không lấy.
8. **Khi** hai thu ngân cùng bấm Khách không lấy một đơn, **thì** chỉ một phiếu đổi trả được lập; người bấm sau
   được báo đơn đã trả hết.

### Câu chuyện 5 - Đơn giao trên trang Đơn hàng (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. Lọc "Giao hàng" (Có giao, Không giao) ở thanh lọc trái (đặc tả 002 tiêu chí 9.8) dùng được; thêm lọc theo bước
   (Chờ soạn, Đã soạn, Đang giao, Đã giao, Chưa nhận liên ký), theo xe, theo người đi giao.
2. Khung chi tiết đơn có khối giao: cách giao, địa chỉ, người nhận, ngày giao, xe, tài xế, phụ, Xe thu
   (nội bộ), các bước (lúc, ai), Đã nhận liên ký (lúc, ai).
3. **Khi** lọc theo người đi giao và một khoảng ngày, **thì** ra các chuyến người đó đi (làm tài xế hay phụ),
   có số chuyến (dữ liệu tính lương sau). Chỉ đếm chuyến **Đã giao**, khoảng ngày tính theo **ngày đã giao**
   (anh Dũng 25/12/2026); chuyến chưa giao không vào số chuyến.

### Câu chuyện 7 - Cột phải gọn, chọn người đi giao lúc bán (Ưu tiên: P1)

Cột phải màn bán hàng có nhiều ô; thêm người đi giao thì càng rối. Chia khối cho dễ nhìn, ô Giao hàng thu
gọn khi đã điền, và cho sắp xe, người ngay lúc bán khi đơn ít (quyết định 25–28, bản vẽ 10 kiểu D).

**Kiểm độc lập**: lập đơn Xe nhà cho khách có số điện thoại; ô SĐT nhận tự có số khách; điền địa chỉ, ô Giao
hàng thu thành hai dòng; chọn xe, tài xế Tài, phụ Hậu; Hoàn thành; thẻ ở Chờ soạn đã ghi xe, Tài, phụ Hậu.

**Tiêu chí nghiệm thu**:

1. Cột phải chia khối theo bản vẽ 10 kiểu D: Ngày bán · Khách · Tiền · Trả tiền · Giao hàng · nút; mỗi khối
   nền trắng bo góc, khoảng giữa nền xám nhạt; "Khách cần trả" có nền nhấn; ba nút Xóa nháp · In tạm tính ·
   Lưu đơn đặt trên một hàng (Lưu đơn đặt mờ, quyết định 32).
2. Ô Giao hàng không còn ô Người nhận. Chọn Xe nhà hoặc Xe ngoài cho đơn có khách thì ô SĐT nhận tự điền số
   của lần giao gần nhất, chưa có thì số của khách; sửa được. Chọn địa chỉ cũ thì điền số của lần đó.
3. **Khi** đã có địa chỉ và số điện thoại, **thì** ô Giao hàng thu thành hai dòng: "địa chỉ · số" và "Giao
   hôm nay 25/12 · ghi chú"; tiêu đề ghi cách giao ("Giao hàng · Xe nhà") và nút "Sửa (F10)". Bấm Sửa hoặc
   F10 thì mở các ô; thiếu địa chỉ hay số thì ô mở sẵn.
4. Dưới phần tóm tắt là nhóm **"Người đi giao · điền sau được"** (nền nhạt, viền đứt): Xe nhà có Xe, Tài
   xế, Phụ (chọn nhiều, không trùng tài xế); Xe ngoài có Người chở, Xe thu (nội bộ, không in), Phụ. Khách
   lấy thì không có nhóm này. Không ô nào bắt buộc lúc Hoàn thành.
5. Chọn người lưu vào nháp như các ô khác. **Khi** Hoàn thành, **thì** chuyến mang luôn xe, tài xế, phụ
   (hoặc người chở, Xe thu) đã chọn; thẻ vẫn vào cột Chờ soạn; nhật ký chuyến ghi người đã gán lúc lập.
6. Xe, người đã thôi dùng không có trong danh sách chọn; nháp đang chọn một xe, người vừa bị thôi dùng thì
   khi Hoàn thành máy báo, không lưu.

### Câu chuyện 8 - Khung chi tiết chuyến dễ thao tác, kéo thả thẻ (Ưu tiên: P1)

Bấm vào thẻ để xem và làm mọi việc của chuyến ở một chỗ: bấm bước, sửa, gán người, thu tiền (quyết định
29–31, 33, 34; bản vẽ 11).

**Kiểm độc lập**: mở thẻ một đơn Chờ soạn; khung trượt ra; chọn xe, tài xế, phụ ngay trong khung, thấy "✓ Đã
lưu"; bấm Đã soạn rồi Xe đi ở đáy khung; kéo một thẻ khác từ Chờ soạn sang Đã soạn bằng chuột.

**Tiêu chí nghiệm thu**:

1. **Khi** bấm vào thẻ (hoặc Enter trên thẻ), **thì** khung chi tiết trượt ra từ bên phải, bo góc, phía sau
   tối mờ; đầu khung: mã đơn cỡ lớn, nhãn bước, nút đóng; dưới là thanh bước Chờ soạn → Đã soạn → Đang giao
   → Tới nơi → Giao xong, bước đang ở tô đậm.
2. Thân khung chia khối: Giao tới (địa chỉ lớn, số, khách, ngày giao, cách giao, nút Sửa) · Hàng còn phải
   giao · Người đi giao · Tiền (còn nợ, lập phiếu thu) · Nhật ký.
3. Đáy khung luôn hiện (không cuộn mất): nút bước kế tiếp nổi bật (Đã soạn / Xe đi / Giao xong; Tới nơi khi
   Đang giao chưa tới), ↶ Lùi (trừ Chờ soạn), Sửa (Đã giao: Sửa ghi chú, chỉ chủ), Khách không lấy (chỉ Chờ
   soạn, Đã soạn), In hóa đơn. Bấm xong khung vẫn mở, cập nhật theo bước mới.
4. Khối Người đi giao: Xe nhà / Xe ngoài, Xe, Tài xế, Phụ (Xe ngoài: Người chở, Xe thu, Phụ) chọn ngay;
   mỗi lần đổi là lưu, hiện "✓ Đã lưu"; lỗi (vd phụ trùng tài xế) báo ngay trong khối, không lưu. Không còn
   khung Gán người riêng. Đã giao thì chỉ còn sửa Xe thu (như câu chuyện 3 tiêu chí 2).
5. **Khi** bấm Xe đi mà chưa đủ xe và tài xế (Xe nhà) hoặc người chở (Xe ngoài), **thì** không sang Đang
   giao, khối Người đi giao báo thiếu gì và con trỏ vào ô thiếu đầu tiên.
6. Máy khác vừa đổi chuyến đang mở: bấm bước hay đổi người thì báo "Chuyến vừa đổi ở máy khác", khung nạp
   lại (như câu chuyện 2 hiện nay).
7. **Kéo thả** (chuột): kéo thẻ sang cột khác là bấm bước tương ứng theo quyết định 33; trong lúc kéo, cột
   thả được tô nhạt, cột không thả được (lùi quá một cột) mờ đi; thả thành công thì thẻ nằm ở cột mới, nhật
   ký ghi như bấm nút; thả không được thì thẻ về chỗ cũ, báo lý do.
8. Khung Sửa, Khách không lấy: bo góc, chữ lớn hơn theo cùng kiểu; Esc đóng khung trên cùng.

### Câu chuyện 9 - Khách hẹn lấy, đổi cách giao trên thẻ (Ưu tiên: P1)

Khách đặt hàng rồi hẹn lát nữa, hôm sau tới lấy; cửa hàng cần biết soạn chưa, khách lấy chưa. Đơn giao mà xe
nhà kẹt phải kêu xe ngoài, hay khách báo tự tới lấy (quyết định 35–37).

**Kiểm độc lập**: lập đơn Khách lấy · Hẹn lấy ngày mai; thẻ ở Chờ soạn có nhãn "khách lấy"; bấm Đã soạn rồi
Khách đã lấy, thẻ sang Xong hôm nay. Một đơn Xe nhà ở Đã soạn: đổi sang Xe ngoài, ghi người chở; một đơn khác
đổi sang Khách tự lấy, thẻ vẫn ở Đã soạn, nút chính là Khách đã lấy.

**Tiêu chí nghiệm thu**:

1. Ô Giao hàng chọn Khách lấy thì có hai lựa chọn: **Lấy ngay** (mặc định) và **Hẹn lấy** kèm ô ngày hẹn (mặc
   định hôm nay, không trước ngày bán). Lấy ngay: như hiện nay, không có chuyến. Hẹn lấy: không cần địa chỉ,
   số điện thoại (có thì ghi), không có nhóm Người đi giao; Hoàn thành thì đơn có một chuyến hẹn lấy ở Chờ soạn.
2. Thẻ hẹn lấy: nhãn "khách lấy", ngày hẹn (như ngày giao), khách, số điện thoại (nếu có), tóm tắt hàng, còn
   nợ. Nút: Đã soạn (Chờ soạn), **Khách đã lấy** (Đã soạn), ↶ Lùi, Sửa, Khách không lấy. Khách đã lấy thì thẻ
   sang cột **Xong hôm nay**; máy ghi lúc và người bấm. Kéo thả theo cùng luật (không có cột Đang giao cho thẻ
   này: kéo vào Đang giao thì thẻ về chỗ cũ, báo).
3. Cột cuối đổi tên "Xong hôm nay"; thẻ đã giao và thẻ khách đã lấy cùng nằm đây (thẻ khách lấy có nhãn).
   Chuyến hẹn lấy không vào số chuyến theo người.
4. Đổi cách giao (khung Sửa trên thẻ, khối Người đi giao của khung chi tiết): Xe nhà ↔ Xe ngoài ở mọi bước
   trước Đã giao; đổi thì bỏ người không còn hợp (Xe nhà → Xe ngoài: bỏ xe, tài xế; Xe ngoài → Xe nhà: bỏ người
   chở, Xe thu), giữ phụ; nhật ký ghi "Cách giao: Xe nhà → Xe ngoài" và người bị bỏ.
5. Đổi sang **Khách tự lấy** ở Chờ soạn, Đã soạn: chuyến thành hẹn lấy, giữ bước, bỏ người đi giao, giữ địa
   chỉ, số điện thoại trong dữ liệu (không còn in khối "Giao tới"). Đang giao thì nút đổi sang Khách tự lấy
   mờ, ghi "Xe đã đi: Lùi về Đã soạn rồi đổi".
6. Đổi đơn hẹn lấy sang Xe nhà, Xe ngoài: phải có địa chỉ, số điện thoại (khung báo thiếu như ô Giao hàng).
7. Hóa đơn in, khung xem trước của đơn hẹn lấy ghi "Khách hẹn lấy ngày 26/12" thay khối "Giao tới". Trang Đơn
   hàng: mục lọc Giao hàng có thêm "Hẹn lấy"; bước "Khách đã lấy" lọc được.

### Trường hợp biên

- Đơn lùi ngày (003 câu chuyện 9) có giao: giao đã xong từ hôm đó; thu ngân bấm thẳng Giao xong, máy ghi
  lúc bấm thật, bước "Đã giao" ghi "nhập bù".
- Hủy đơn đã Đang giao: được như hủy đơn thường (lý do bắt buộc), thẻ rời trang Chờ giao, nhật ký giữ.
- Đổi trả trước khi giao (khách đổi ý lúc đơn còn Chờ soạn): làm phiếu đổi trả như cũ; thẻ hiện "có đổi trả",
  khung chi tiết hiện hàng còn phải giao (hàng đơn trừ hàng trả, cộng hàng mới). Trả hết thì thẻ rời bảng
  (đề xuất 24).
- Đổi hàng, đổi số lượng của đơn giao: làm phiếu đổi trả (trả hàng cũ, lấy hàng mới), không có sửa đơn ở
  trang Chờ giao (quyết định 20).
- Giao thiếu (hẹn giao hết, xe chỉ chở được một phần): GĐ1 tạm thời thu ngân trả phần chưa giao bằng phiếu
  trả rồi lập đơn mới cho chuyến sau; cách làm đúng là đơn đặt nhiều chuyến, đặc tả #6.
- Hai thu ngân bấm cùng một bước cùng lúc: chỉ ghi một lần, người bấm sau thấy thẻ đã sang cột mới.
- Xe đang Đang giao mà bị ngưng dùng: chuyến vẫn giữ xe đó tới khi xong.

## Yêu cầu *(bắt buộc)*

- **FR-201**: Mỗi đơn MUST có cách giao: Khách lấy (mặc định), Xe nhà, Xe ngoài.
- **FR-202**: Đơn giao MUST có địa chỉ giao và số điện thoại người nhận lúc Hoàn thành; ngày giao MUST có
  (mặc định hôm nay); người nhận, ghi chú giao không bắt buộc. Ô bắt buộc MUST có dấu * ở nhãn. Không có giờ hẹn
  ở bản này (quyết định 12).
- **FR-203**: Thông tin giao MUST lưu theo đơn lúc Hoàn thành; sửa thông tin khách sau này không đổi thông
  tin giao của đơn cũ.
- **FR-204**: Máy MUST gợi ý các địa chỉ giao trước của khách (mới trước, không trùng).
- **FR-205**: Mỗi đơn giao MUST có đúng một chuyến (GĐ1) với các bước Chờ soạn, Đã soạn, Đang giao, Tới nơi
  (không bắt buộc), Đã giao; mỗi bước MUST ghi lúc bấm và người bấm; lùi bước MUST ghi nhật ký.
- **FR-206**: Chuyến Xe nhà MUST có xe và tài xế trước khi sang Đang giao; chuyến Xe ngoài MUST có người chở.
  Phụ: không hoặc nhiều người, không trùng tài xế.
- **FR-207**: Tiền Xe thu MUST không hiện ở bất kỳ phiếu in nào và khung xem trước cho khách; không tính
  vào tiền khách cần trả.
- **FR-208**: Không mẫu in nào MUST có chữ "phí giao", "phí vận chuyển", "cước" (mau-in.md).
- **FR-209**: Bảng xe, danh sách người đi giao MUST chỉ chủ sửa; xe, người đã đi chuyến MUST không xóa được.
- **FR-210**: Trang Chờ giao MUST tự làm mới trong vòng 10 giây khi máy khác đổi.
- **FR-211**: Mọi thay đổi thông tin giao, người đi, bước MUST ghi nhật ký (ai, cũ, mới, lúc nào).
- **FR-212**: Thông tin giao MUST sửa được ở trang Chờ giao trước Đã giao (tài khoản bán hàng), giữ mã đơn;
  sau Đã giao chỉ chủ sửa ghi chú giao.
- **FR-213**: Nút Khách không lấy MUST lập đúng một phiếu đổi trả toàn bộ hàng còn phải giao, lý do bắt buộc,
  không phí; chỉ ở Chờ soạn, Đã soạn.
- **FR-215**: Ô Người nhận MUST không còn ở màn bán hàng và khung Sửa; người nhận in trên hóa đơn là khách.
- **FR-216**: Ô Giao hàng MUST cho chọn người đi giao lúc bán, không bắt buộc; Hoàn thành MUST chuyển người
  đã chọn sang chuyến.
- **FR-217**: Khung chi tiết chuyến MUST có các nút bước, Sửa, Khách không lấy (theo bước) luôn hiện ở đáy.
- **FR-218**: Gán người MUST làm được ngay trong khung chi tiết, đổi là lưu, cùng luật FR-206, FR-209.
- **FR-219**: Kéo thả thẻ MUST theo đúng luật của nút (FR-205, FR-206), ghi nhật ký như nút.
- **FR-220**: Cột phải màn bán hàng, khung chi tiết chuyến MUST theo bản vẽ 10 (kiểu D), bản vẽ 11.
- **FR-221**: Màu, cỡ chữ mới MUST đặt ở biến :root (TestStyle_ChiDungBien).
- **FR-222**: Mọi việc đã làm được bằng bàn phím ở màn bán hàng, trang Chờ giao (F10, Enter, Esc, Tab) MUST
  vẫn làm được.
- **FR-223**: Cách giao của chuyến MUST đổi được Xe nhà ↔ Xe ngoài trước Đã giao, sang Khách tự lấy trước
  Đang giao; mỗi lần đổi ghi nhật ký.
- **FR-224**: Đơn Khách lấy · Hẹn lấy MUST có một chuyến hẹn lấy (Chờ soạn → Đã soạn → Khách đã lấy) trên trang
  Chờ giao; đơn Lấy ngay MUST không có chuyến.
- **FR-225**: Chuyến hẹn lấy MUST không có người đi giao và không vào số chuyến theo người.
- **FR-214**: Đơn không còn hàng phải giao MUST không hiện ở trang Chờ giao và chuyến của nó MUST không vào số
  chuyến theo người.

### Thực thể

- **Xe (vehicle)**: biển số, tên gọi, còn dùng.
- **Người đi giao (courier)**: tên, số điện thoại, còn làm; sau này nối với tài khoản nhân viên (NS-01).
- **Thông tin giao trên nháp, đơn (đã có đơn)**: cách giao, địa chỉ giao, người nhận, số điện thoại, ngày
  giao, ghi chú giao.
- **Chuyến (trip)**: thuộc một đơn (GĐ1); xe hoặc người chở xe ngoài, tài xế, phụ, Xe thu, các bước
  (lúc, ai), đã nhận liên ký (lúc, ai). Đặc tả #6 cho một đơn nhiều chuyến.

## API và MCP *(bắt buộc, QT-09)*

- **Đọc**: các chuyến và bước, thông tin giao của đơn, bảng xe, người đi giao, số chuyến theo người.
- **Ghi ngay**: không có.
- **Ghi chờ duyệt**: thêm, sửa xe, người đi giao: agent soạn, chủ duyệt.
- **Không mở**: bấm bước chuyến, gán người, Xe thu, sửa thông tin giao, Khách không lấy (GĐ2 mở cho app tài
  xế, GH-06).

## Tiêu chí thành công *(bắt buộc)*

- **SC-201**: Thu ngân ghi giao cho một đơn khách cũ (địa chỉ gợi ý, phụ xe) thêm không quá 20 giây so với
  bán tại quầy.
- **SC-202**: Đơn giao Hoàn thành hiện trên trang Chờ giao của máy khác trong vòng 10 giây.
- **SC-203**: Sau 2 tuần chạy song song, không cần dán phiếu viết tay lên bảng nữa (anh Dũng xác nhận).
- **SC-204**: Mọi chuyến Đã giao có đủ lúc soạn xong, xe đi, giao xong và người đi (dữ liệu cho GĐ2–3).

## Giả định

- Đơn giao vẫn là hóa đơn lập lúc nhận đơn (như hiện tại khách đặt rồi mới giao); tồn kho chưa có (đặc tả
  #7), nên chưa cần trừ kho lúc xe đi.
- Bán tại quầy không đổi gì (cách giao mặc định Khách lấy, ô giao ẩn).
- Người đi giao chưa đăng nhập; app tài xế, chụp ảnh liên ký, vị trí xe là GĐ2 (GH-05, GH-06).
- Giờ hẹn chưa làm ở bản này (quyết định 12); máy không tự tính giờ hẹn (GH-10, GĐ3).
- Đơn đặt, giao nhiều chuyến, giao một phần, cọc, ký từng chuyến: đặc tả #6, hai cách ghi ở yeu-cau.md.
