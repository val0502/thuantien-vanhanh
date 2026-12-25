# Đặc tả tính năng: Giao hàng một chuyến trên hóa đơn, trang Chờ giao

**Nhánh**: `feat/giao-hang`

**Ngày tạo**: 2026-12-24

**Trạng thái**: Đã duyệt (anh Dũng 25/12/2026); phần thêm (quyết định 19–24, câu chuyện 6) anh Dũng duyệt
25/12/2026 tối

**Mã yêu cầu**: GH-01 (cách giao), GH-02 (phần một chuyến), GH-03 (xe, tài xế, phụ, giờ hẹn để sau, người nhận),
GH-04 (phụ xe thu khách gõ tay, tiền xe ngoài thu), GH-08 (địa chỉ giao, chọn lại địa chỉ cũ), BH-04 (phần
địa chỉ giao; chưa danh mục công trình)

**Vị trí trong lộ trình**: phần sau của đặc tả #5 trong docs/pham-vi.md (5b). Phần đầu (5a) là
specs/003-khach-hang. Đơn đặt, giao nhiều chuyến, giao một phần, cọc: đặc tả #6. Bản 0.4.0.

**Giao diện**: bản vẽ 9 (docs/tai-lieu-chot/giao-dien/ban-ve-9-giao-hang.html), anh Dũng đã xem 25/12/2026.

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

## Còn để mở

- [x] Giấy dán bảng, giấy đưa tài xế: hóa đơn dùng luôn làm phiếu giao (quyết định 10, 24/12/2026).
- [x] Khách trả tiền lúc nhận hàng: quyết định 11 (24/12/2026).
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
2. Thứ tự trong cột: ngày giao sớm trước; cùng ngày thì đơn lập trước đứng trước.
3. **Khi** bấm bước tiếp theo trên thẻ (Đã soạn, Xe đi, Giao xong), **thì** thẻ sang cột đó, máy ghi lúc
   và người bấm; "Tới nơi" bấm được ở cột Đang giao, không bắt buộc.
4. **Khi** bấm "Xe đi" mà chuyến chưa có xe và tài xế (Xe nhà) hoặc chưa có người chở (Xe ngoài), **thì** mở
   khung gán người (câu chuyện 3), gán xong mới sang Đang giao.
5. **Khi** bấm nhầm, **thì** "Lùi một bước" đưa thẻ về cột trước; nhật ký giữ cả lần bấm nhầm và lần lùi.
6. Trang tự làm mới khi máy khác đổi (thu ngân kia, máy ở kho), trong vòng 10 giây, không mất chỗ đang xem.
7. **Khi** bấm vào thẻ, **thì** mở khung chi tiết: thông tin giao, các hàng, lịch sử các bước (lúc, ai),
   nút In hóa đơn, Gán người, Đã nhận liên ký, **Thu tiền** (khi còn nợ: mở khung lập phiếu thu của đơn như
   trang Đơn hàng, tiền mặt hoặc chuyển khoản; phiếu thu ghi thêm người giao của chuyến, quyết định 11).
8. Cột Đã giao chỉ hiện đơn giao xong hôm nay; đơn cũ hơn xem ở trang Đơn hàng (câu chuyện 5).
9. Đơn bị hủy rời trang Chờ giao.

### Câu chuyện 3 - Gán xe, tài xế, phụ (Ưu tiên: P1)

Lúc sắp chuyến hoặc lúc xe đi, thu ngân ghi xe nào, ai lái, ai phụ.

**Tiêu chí nghiệm thu**:

1. **Khi** mở khung Gán người của chuyến Xe nhà, **thì** chọn xe (danh sách xe còn dùng: biển số, tên gọi),
   tài xế (một người đi giao), phụ (không hoặc nhiều người, không trùng tài xế).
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
