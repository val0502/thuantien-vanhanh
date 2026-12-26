# Đặc tả tính năng: Nhập hàng, tồn kho, nhà cung cấp, kiểm kho

**Nhánh**: `feat/nhap-hang` (tách từ `feat/don-dat`: kho trừ theo hóa đơn phần của 0.6.0)

**Ngày tạo**: 2026-12-26

**Trạng thái**: Đã duyệt (anh Dũng 26/12/2026, gồm các đề xuất 13–21: bắt đầu tồn 0, giá vốn trống; xem giá vốn mặc định chỉ chủ)

**Mã yêu cầu**: NH-01 (phiếu nhập, chi phí nhập vào giá vốn; GĐ1 không lô, giá vốn bình quân), NH-02 (nhập
theo kg, bán theo cây, mét; so kg với barem), NH-04 (công nợ NCC; phiếu trả NCC để sau), KH-04 (kiểm kho, điều
chỉnh tồn có lý do và người duyệt), HH-04 (hàng chế biến trừ nguyên liệu)

**Vị trí trong lộ trình**: đặc tả #7 trong docs/pham-vi.md, bản 0.7.0. Dựa trên specs/001-danh-muc-hang-hoa
(hàng, đơn vị, quy đổi, trọng lượng, hàng chế biến), 002 (hóa đơn, phiếu đổi trả, hủy đơn), 003 (phiếu thu, nợ
theo đơn), 005 (hóa đơn phần).

**Giao diện**: bản vẽ 13 (docs/tai-lieu-chot/giao-dien/ban-ve-13-nhap-hang-kiem-kho.html), anh Dũng bấm thử
và sửa 26/12/2026. Số liệu, tên nhà cung cấp trong bản vẽ là giả.

**Đầu vào**: docs/yeu-cau.md, mục "Đặc tả #7: nhập hàng, nhà cung cấp, kiểm kho" (trả lời 26/12/2026).

## Quyết định của anh Dũng (26/12/2026)

1. **Ai nhập**: thực tế là thủ kho; hiện chưa có thủ kho, chưa bàn phân quyền, nên **tài khoản nào cũng lập
   phiếu nhập được**. Lưu là **cộng tồn ngay**, không có bước duyệt.
2. **Một dòng phiếu nhập**: hàng; **số lượng + đơn vị** (chọn trong các đơn vị của hàng; máy quy về đơn vị cơ
   bản để cộng tồn); **tổng kg** (máy điền = số lượng × trọng lượng trong danh mục, sửa được theo số trên phiếu
   hoặc số cân); **thành tiền** (số trên phiếu NCC). Phiếu NCC ghi nhiều cột đơn vị (sắt: kg, bó, cây) thì gõ
   đơn vị nhỏ nhất có trên phiếu.
3. **Tiền xe hai cách**, ghi một lần cho cả phiếu: **Theo kg** (giá một kg, xe ngoài) hoặc **Tổng tiền** (xe
   nhà, thuê chuyến); cả hai chia theo kg của từng dòng. **Gửi chành**: cộng phí chành vào thành tiền của dòng,
   tiền xe 0. NCC chở tới, phí nằm trong giá: tiền xe 0.
4. **Giá vốn một đơn vị cơ bản** = (thành tiền + kg của dòng × tiền xe một kg) ÷ số lượng quy về đơn vị cơ bản.
5. **Kg**: tiền xe 0 thì không bắt nhập kg. Có tiền xe mà dòng thiếu kg (danh mục chưa có trọng lượng, chưa
   gõ) thì không lưu được; không chia tạm theo tiền. Kg khác barem thì hiện "nặng/nhẹ hơn barem x%" (NH-02).
6. **Bán âm được**: tồn không đủ vẫn bán, vẫn soạn hàng. Chặn soạn hàng khi thiếu kho để sau, khi tồn đã kiểm
   soát được (có thể chỉ chặn hàng đã kiểm).
7. **Nhà cung cấp là trang riêng**: nợ tổng và từng phiếu nhập đã trả hết chưa. **Trả NCC phải có phiếu chi.**
   Tách hai luồng: giá vốn, lợi nhuận (trên giấy) và tiền thực (phiếu chi; sổ quỹ là đặc tả #9).
8. **Hàng lỗi**: lỗi lúc nhập thì trả ngay, phiếu nhập ghi số nhận thấp hơn. Lỗi phát hiện sau: NCC đồng ý đổi
   thì bàn sau; không đồng ý thì hủy hàng (phiếu hủy để sau; tạm dùng kiểm kho, lý do Hư hỏng).
9. **Kiểm kho dần**: từng nhóm hàng hoặc vài mặt hàng; đang kiểm vẫn bán; người kiểm nhập số đếm, mỗi dòng
   lệch có lý do; **chủ duyệt cả phiếu một lần** rồi tồn mới đổi; dòng đánh dấu **số ước tính** cho tôn cuộn, hàng
   theo mét (cân được cuộn thì nhập kg, máy quy ra mét theo barem); mỗi hàng ghi **kiểm lần cuối**.
10. **Hàng chế biến**: ô nguyên liệu có **hệ số** = số đơn vị nguyên liệu cần cho 1 đơn vị hàng chế biến, mặc
    định 1. Bán hàng chế biến thì kho trừ nguyên liệu × hệ số.
11. **Đổi đơn vị cơ bản khi đã có hóa đơn hoặc tồn**: không làm; cần thì làm tay (tạo hàng mới, sửa đơn sang,
    xóa hàng cũ).
12. **Sửa bản vẽ 13**: dòng tổng tách khỏi ô thêm hàng; khối Trả NCC sắp lại thẳng hàng; ngày nhập là ô chọn
    ngày; "+ Thêm nhà cung cấp mới…" là dòng cuối ô chọn NCC (không để cạnh, dễ hiểu nhầm một phiếu hai NCC);
    danh sách phiếu nhập là trang riêng; trang NCC tách khối Công nợ (chỉ xem) và khối Trả tiền NCC có tiêu đề.

## Đề xuất của Claude (anh Dũng duyệt 26/12/2026)

13. **Kho trừ theo hóa đơn**: hóa đơn thường lúc Hoàn thành; hóa đơn phần lúc Xe đi hoặc Khách đã lấy (005).
    Hàng đã soạn chờ xe vẫn là tồn. Phiếu đổi trả cộng hàng trả về, trừ hàng đổi đi. Hủy hóa đơn (hoặc Lùi chuyến
    hủy hóa đơn phần) trả lại tồn. Đơn đặt chưa giao không trừ kho (đã có cột Đang đặt).
14. **Giá vốn bình quân gia quyền**, tính lại mỗi lần nhập: (tồn × vốn cũ + số nhập × vốn nhập) ÷ (tồn + số
    nhập). Tồn bằng 0 hoặc âm trước khi nhập: vốn mới = vốn lần nhập này. Bán, kiểm kho không đổi giá vốn bình
    quân.
15. **Giá vốn ghi trên dòng hóa đơn** lúc trừ kho (giá vốn bình quân lúc đó × số đơn vị cơ bản), để lãi của
    hóa đơn không đổi khi giá vốn đổi sau. Hàng chế biến: giá vốn = giá vốn nguyên liệu × hệ số. Đổi trả cộng lại
    hàng với giá vốn đã ghi trên dòng hóa đơn gốc.
16. **Tồn ban đầu**: lúc lên bản này mọi hàng tồn 0, giá vốn trống. Tồn thật vào bằng phiếu nhập, kiểm kho, hoặc
    nhập tồn đầu kỳ ở đặc tả #11. Giá vốn trống mà bán thì dòng hóa đơn ghi "chưa có giá vốn" (lãi không tính),
    không chặn bán.
17. **Hủy phiếu nhập** (nhập nhầm): được khi phiếu chưa có phiếu chi; hủy thì trừ lại tồn và tính ngược giá vốn
    bình quân về trước lần nhập đó (nếu sau đó chưa nhập thêm hàng đó; đã nhập thêm thì giữ giá vốn, ghi nhật ký).
    Sửa phiếu nhập = hủy rồi lập lại (như hóa đơn bán). Có lý do, ghi nhật ký.
18. **Phiếu chi trả NCC** trừ vào phiếu nhập cũ nhất trước, hoặc đúng một phiếu nếu chọn "Trừ vào". Không trả quá
    số đang nợ. Trả ngay lúc lập phiếu nhập cũng là một phiếu chi. **Phiếu chi tiền xe** (khi bấm "Đã trả tiền
    xe") ghi người nhận tự do (vd xe ngoài), không vào nợ NCC.
19. **Mã chứng từ**: phiếu nhập PN000001, phiếu chi PC000001 (dùng chung dãy với phiếu chi hoàn tiền đơn đặt
    nếu 005 đã có mã), phiếu kiểm KK000001, nhà cung cấp NCC000001.
20. **Quyền** (tạm, chờ đặc tả tài khoản): lập phiếu nhập, nhà cung cấp, phiếu chi, phiếu kiểm: mọi tài khoản
    bán hàng. **Duyệt phiếu kiểm**: chỉ chủ. **Xem giá vốn** là quyền riêng (constitution X), mặc định chỉ chủ:
    người không có quyền vẫn lập phiếu nhập (thấy giá nhập trên phiếu đang lập, vì cầm hóa đơn NCC) nhưng không
    thấy cột giá vốn bình quân, "vốn mới", lệch thành tiền ở kiểm kho, cột Giá vốn ở trang hàng hóa.
21. **Ghi kg vào danh mục**: lưu phiếu nhập có dòng gõ kg mà hàng chưa có trọng lượng thì máy hỏi "Ghi … kg/đơn
    vị vào trọng lượng của hàng?"; đồng ý thì cập nhật danh mục (có nhật ký). Hàng đã có trọng lượng thì không
    hỏi (kg lệch là chuyện của lô hàng đó, không phải barem).

## Còn để mở

- Phiếu hủy hàng, phiếu xuất dùng nội bộ (ý anh Dũng 26/12/2026): để sau.
- Phiếu trả NCC, đổi hàng lỗi với NCC: để sau.
- Kg theo từng cuộn tôn (nhẹ ký, đủ ký): đi cùng lô (KH-01, GĐ2).
- In phiếu đếm theo kệ, kiểm bằng điện thoại, mức lệch nhỏ không cần duyệt: để sau.
- Chặn soạn hàng khi thiếu kho: để sau (quyết định 6).
- In phiếu nhập, phiếu chi: chưa có chức năng mẫu in; bản này chỉ in bằng trang in cố định nếu cần (để sau).

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

Số liệu thật: `SH-2X4-12` sắt hộp 20x40 dày 1ly2, đơn vị cơ bản cây (6 m), trọng lượng 5,787 kg/cây, giá nhập
20.370 đ/kg (mô tả hàng trong file KiotViet). Các số khác là giả để dễ tính.

### Câu chuyện 1 - Lập phiếu nhập (Ưu tiên: P1)

Hàng về, thủ kho (hoặc thu ngân) cầm hóa đơn NCC, mở Nhập hàng, chọn NCC, gõ các dòng như trên hóa đơn, ghi tiền
xe, bấm Lưu phiếu nhập. Tồn cộng ngay, giá vốn tính lại.

**Kiểm thử độc lập**: lập phiếu nhập 200 cây SH-2X4-12; trang hàng hóa thấy tồn tăng 200, giá vốn đổi.

**Tiêu chí nghiệm thu**:

1. **Khi** chọn SH-2X4-12, gõ số lượng 200 đơn vị cây, **thì** ô tổng kg tự điền 1.157,4 (200 × 5,787), ghi nhỏ
   "theo barem".
2. **Khi** gõ thành tiền 23.576.000, tiền xe Theo kg 150 đ/kg, **thì** tiền xe dòng là 173.610 và giá vốn một
   cây là 118.748 ((23.576.000 + 173.610) ÷ 200, làm tròn đồng).
3. **Khi** dòng chọn đơn vị khác đơn vị cơ bản (vd gạch theo thùng, 1 thùng = 1,44 m²), **thì** dòng hiện số quy
   đổi ("= 14,4 m²") và tồn cộng theo m².
4. **Khi** sửa ô kg thành 1.100 (cân thực), **thì** ô có nền khác (đã sửa), dòng hiện "nhẹ hơn barem 5,0%", tiền xe
   và giá vốn tính theo 1.100 kg.
5. **Khi** tiền xe Tổng tiền 300.000 cho phiếu có hai dòng 1.000 kg và 500 kg, **thì** tiền xe chia 200.000 và
   100.000.
6. **Khi** có tiền xe mà một dòng không có kg (hàng chưa có trọng lượng, ô kg trống), **thì** dòng báo "chưa có
   trọng lượng: gõ kg" và Lưu phiếu nhập báo lỗi, không lưu.
7. **Khi** tiền xe 0, **thì** dòng thiếu kg chỉ ghi "không có tiền xe: không cần kg" và lưu được.
8. **Khi** Lưu phiếu nhập, **thì** có mã PN…, tồn mỗi hàng cộng số quy về đơn vị cơ bản, giá vốn bình quân tính
   lại (đề xuất 14), nhật ký ghi phiếu.
9. **Khi** ô Trả ngay > 0, **thì** lưu kèm một phiếu chi trừ vào phiếu đó; còn nợ = tiền hàng − trả ngay. Trả ngay
   không được lớn hơn tiền hàng.
10. **Khi** đánh dấu "Đã trả tiền xe", **thì** lưu kèm phiếu chi tiền xe; tiền xe không cộng vào nợ NCC.
11. **Khi** chọn "+ Thêm nhà cung cấp mới…" ở cuối ô chọn NCC, **thì** mở khung thêm (tên, điện thoại, địa chỉ,
    ghi chú); lưu xong ô chọn chọn luôn NCC đó.
12. **Khi** phiếu không có NCC hoặc không có dòng, hoặc dòng có số lượng ≤ 0 hoặc thành tiền < 0, **thì** không lưu,
    báo dòng sai.

---

### Câu chuyện 2 - Tồn kho chạy theo bán hàng (Ưu tiên: P1)

Mỗi hóa đơn trừ kho, mỗi phiếu đổi trả, hủy đơn trả lại kho; bán âm được.

**Kiểm thử độc lập**: tồn 10 cây, bán hóa đơn 3 cây → còn 7; hủy hóa đơn → về 10.

**Tiêu chí nghiệm thu**:

1. **Khi** Hoàn thành hóa đơn 3 cây SH-2X4-12, **thì** tồn giảm 3; dòng hóa đơn ghi giá vốn 3 × giá vốn bình quân
   lúc đó.
2. **Khi** bán theo đơn vị khác đơn vị cơ bản (vd `SH-2X4-12` theo m, 1 cây = 6 m), **thì** tồn giảm theo quy đổi
   lúc bán của 002 (bán 12 m: giảm đúng 2 cây; bán 1 m sáu lần cũng giảm đúng 1 cây).
3. **Khi** tồn 2 mà bán 5, **thì** bán được, tồn thành −3, trang hàng hóa hiện số âm màu đỏ.
4. **Khi** Lưu đơn đặt (005), **thì** tồn không đổi; **khi** chuyến Xe đi (hoặc Khách đã lấy) ra hóa đơn phần, **thì**
   tồn trừ theo hóa đơn phần; Giao thiếu sửa hóa đơn phần thì tồn theo số thật giao.
5. **Khi** Lùi chuyến hủy hóa đơn phần, hoặc hủy hóa đơn thường, **thì** tồn cộng lại đúng số đã trừ.
6. **Khi** lập phiếu đổi trả trả 1 cây, đổi lấy 2 cây khác, **thì** tồn hàng trả +1, tồn hàng đổi −2.
7. **Khi** bán 10 m tôn sóng (hàng chế biến, nguyên liệu tôn phẳng hệ số 1,05), **thì** tồn tôn phẳng giảm 10,5 m;
   hàng chế biến không có tồn riêng.
8. **Khi** hàng chưa có giá vốn mà bán, **thì** dòng hóa đơn ghi "chưa có giá vốn", vẫn bán được.

---

### Câu chuyện 3 - Nhà cung cấp, công nợ, phiếu chi (Ưu tiên: P1)

**Kiểm thử độc lập**: NCC có hai phiếu nhập chưa trả; lập phiếu chi trả một phần → phiếu cũ trả trước.

**Tiêu chí nghiệm thu**:

1. **Khi** mở trang Nhà cung cấp, **thì** thấy mỗi NCC: mã, tên, điện thoại, số phiếu nhập, số phiếu chưa trả hết,
   đang nợ; dòng cuối tổng đang nợ mọi NCC.
2. **Khi** bấm một NCC, **thì** trang chi tiết có bảng phiếu nhập (mã, ngày, tiền hàng, đã trả, còn nợ, nhãn đã trả
   hết / trả một phần / chưa trả, tiền xe), bảng phiếu chi, khối **Công nợ** (tổng tiền hàng đã nhập, đã trả, đang
   nợ; chỉ xem) và khối riêng **Trả tiền nhà cung cấp** (số tiền, Trả hết, cách trả, trừ vào, ghi chú, Lập phiếu chi).
3. **Khi** nợ PN1 1.000.000 (cũ hơn) và PN2 2.000.000, lập phiếu chi 1.500.000 "Cũ nhất trước", **thì** PN1 trả hết,
   PN2 còn nợ 1.500.000.
4. **Khi** chọn "Trừ vào" PN2 và lập phiếu chi 500.000, **thì** chỉ PN2 giảm nợ.
5. **Khi** số tiền lớn hơn số đang nợ (của NCC, hoặc của phiếu đã chọn), **thì** không lập, báo lỗi.
6. **Khi** NCC hết nợ, **thì** khối Trả tiền ghi "Không còn nợ nhà cung cấp này", không có nút.
7. **Khi** sửa NCC (tên, điện thoại, địa chỉ, ghi chú), **thì** lưu có nhật ký; mã không đổi.

---

### Câu chuyện 4 - Danh sách phiếu nhập, xem, hủy (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. **Khi** bấm "Danh sách phiếu nhập" (hoặc menu Nhập hàng), **thì** mở trang Phiếu nhập: mã, ngày, NCC, tiền hàng,
   tiền xe, đã trả, còn nợ, nhãn; mới nhất trên cùng; lọc theo NCC, trạng thái (còn nợ / đã trả hết), tìm theo mã
   phiếu, số hóa đơn NCC, tên hàng.
2. **Khi** bấm một phiếu, **thì** thấy các dòng (hàng, số lượng, đơn vị, kg, thành tiền, tiền xe, giá vốn đơn vị nếu
   có quyền xem giá vốn), phiếu chi đã trừ vào, người lập, lúc lập.
3. **Khi** hủy phiếu chưa có phiếu chi, có lý do, **thì** tồn trừ lại và giá vốn theo đề xuất 17; phiếu ghi đã hủy.
4. **Khi** phiếu đã có phiếu chi, **thì** nút Hủy mờ, ghi lý do ("đã trả tiền: …").

---

### Câu chuyện 5 - Kiểm kho (Ưu tiên: P2)

**Kiểm thử độc lập**: kiểm nhóm Sắt, đếm SH-2X4-12 được 30 khi máy ghi 35, lý do Mất; chủ duyệt → tồn 30.

**Tiêu chí nghiệm thu**:

1. **Khi** chọn nhóm hàng và bấm Bắt đầu kiểm, **thì** có phiếu KK… trạng thái đang kiểm, mỗi hàng của nhóm một
   dòng (tồn máy, ô số đếm + đơn vị, ô số ước tính). Thêm được vài hàng lẻ bằng tìm tên.
2. **Khi** chưa nhập số đếm, **thì** tồn máy chạy theo bán; **khi** nhập số đếm, **thì** tồn máy của dòng lấy lúc đó
   và giữ lại để tính lệch.
3. **Khi** đếm theo đơn vị khác (vd 5 bó), **thì** quy về đơn vị cơ bản. Hàng theo mét có trọng lượng thì chọn
   được đơn vị "kg" để quy ra mét theo barem.
4. **Khi** số đếm khác tồn máy, **thì** dòng hiện lệch (đơn vị cơ bản), lệch thành tiền (theo giá vốn bình quân; chỉ
   người có quyền xem giá vốn), và phải chọn lý do: Đếm sai lần trước, Hư hỏng, Mất, Nhập sai, Hao cắt hoặc đo
   không chính xác, Chưa rõ.
5. **Khi** còn dòng lệch chưa có lý do, **thì** Gửi chủ duyệt mờ. Dòng để trống số đếm là không đếm, không đổi tồn.
6. **Khi** Gửi chủ duyệt, **thì** phiếu chờ duyệt, không sửa được nữa; chủ thấy nút Duyệt và Trả lại người kiểm;
   tài khoản khác chỉ xem.
7. **Khi** chủ Duyệt, **thì** tồn mỗi dòng đã đếm = tồn hiện tại + (số đếm − tồn máy lúc đếm) (bán sau lúc đếm vẫn
   được tính), các hàng ghi kiểm lần cuối = ngày duyệt; giá vốn bình quân không đổi; nhật ký ghi phiếu.
8. **Khi** Bỏ phiếu đang kiểm, **thì** phiếu xóa, tồn không đổi.

---

### Câu chuyện 6 - Trang hàng hóa và hàng chế biến (Ưu tiên: P3)

**Tiêu chí nghiệm thu**:

1. **Khi** mở menu cột trang hàng hóa, **thì** có thêm cột **Tồn** (đơn vị cơ bản, âm màu đỏ), **Giá vốn** (chỉ
   người có quyền xem giá vốn), **Kiểm lần cuối** (ngày hoặc "chưa kiểm"); thanh lọc có lọc tồn âm, chưa kiểm.
2. **Khi** sửa hàng chế biến, **thì** khối Nguyên liệu có ô **Hệ số** (mặc định 1) và dòng giải thích "làm 1 [đơn vị]
   hàng này cần [hệ số] [đơn vị] [nguyên liệu]".
3. **Khi** xem chi tiết hàng, **thì** thấy lịch sử tồn (nhập, bán, đổi trả, hủy, kiểm kho: ngày, chứng từ, số, tồn
   sau).

### Trường hợp biên

- Hai máy lưu phiếu nhập cùng hàng cùng lúc: giá vốn bình quân tính tuần tự, không mất lần nhập nào.
- Bán đúng lúc nhập: tồn không bị ghi đè (cộng trừ, không gán số).
- Tồn âm rồi nhập: vốn mới = vốn lần nhập (đề xuất 14), tồn = âm + số nhập.
- Phiếu kiểm đang chờ duyệt mà có phiếu nhập hàng đó: duyệt vẫn đúng vì tính theo lệch lúc đếm (tiêu chí 5.7).
- Hai phiếu kiểm đang mở cùng một hàng: không cho; báo phiếu đang kiểm hàng đó.
- Hàng ngừng kinh doanh vẫn nhập, kiểm được (nhập lại thì có thể bán lại theo luật 001).
- Số lẻ: tồn tính đúng theo quy đổi (không làm tròn từng lần, để 6 lần 1 m = đúng 1 cây), hiện 3 chữ số; số
  lượng gõ tối đa 3 chữ số thập phân như số lượng bán; tiền làm tròn đồng.
- Hàng chế biến không nhập kho trực tiếp, không kiểm kho (không có tồn riêng); chọn trong phiếu nhập thì báo
  "nhập nguyên liệu".
- Hóa đơn cũ trước bản 0.7.0 không trừ kho lại (tồn bắt đầu từ 0 lúc lên bản).

## Yêu cầu *(bắt buộc)*

- **FR-401**: Phiếu nhập MUST có NCC, ngày nhập (chọn ngày), số hóa đơn NCC (không bắt buộc), ít nhất một dòng;
  dòng MUST có hàng (không phải hàng chế biến), số lượng > 0, đơn vị của hàng đó, thành tiền ≥ 0, tổng kg ≥ 0
  (trống = theo barem).
- **FR-402**: Tiền xe MUST là Theo kg (giá một kg) hoặc Tổng tiền; MUST chia theo kg từng dòng; có tiền xe mà dòng
  có kg = 0 MUST không lưu.
- **FR-403**: Giá vốn một đơn vị cơ bản của dòng MUST = (thành tiền + phần tiền xe) ÷ số lượng quy về đơn vị cơ
  bản; phần tiền xe các dòng MUST cộng đúng bằng tiền xe cả phiếu (phần lẻ làm tròn dồn vào dòng cuối).
- **FR-404**: Lưu phiếu nhập MUST cộng tồn và tính lại giá vốn bình quân trong cùng một lần (cả hoặc không gì).
- **FR-405**: Hóa đơn (thường, phần) MUST trừ tồn theo đơn vị cơ bản và ghi giá vốn trên dòng lúc trừ; hủy MUST trả
  lại đúng số đã trừ; phiếu đổi trả MUST cộng hàng trả, trừ hàng đổi; hàng chế biến MUST trừ nguyên liệu × hệ số.
- **FR-406**: Tồn MUST được âm; bán, soạn hàng MUST không bị chặn vì tồn.
- **FR-407**: Mọi thay đổi tồn MUST ghi một dòng lịch sử (hàng, chứng từ, số thay đổi, tồn sau, lúc, ai); tồn hiện
  tại MUST bằng tổng các dòng lịch sử (kiểm tự động).
- **FR-408**: Nợ NCC MUST tính theo từng phiếu nhập = tiền hàng − phiếu chi đã trừ vào; tiền xe MUST không vào nợ.
- **FR-409**: Phiếu chi trả NCC MUST > 0, không quá số đang nợ, trừ cũ nhất trước hoặc đúng phiếu đã chọn.
- **FR-410**: Phiếu nhập MUST hủy được khi chưa có phiếu chi, có lý do (đề xuất 17); không sửa trực tiếp.
- **FR-411**: Phiếu kiểm MUST đi đang kiểm → chờ duyệt → đã duyệt (hoặc bỏ, hoặc trả lại); chỉ chủ duyệt; duyệt
  MUST chỉnh tồn theo lệch lúc đếm, ghi kiểm lần cuối; dòng lệch MUST có lý do.
- **FR-412**: Một hàng MUST không nằm trong hai phiếu kiểm chưa duyệt cùng lúc.
- **FR-413**: Xem giá vốn MUST là quyền riêng, kiểm ở máy chủ; người không có quyền MUST không nhận số giá vốn
  bình quân, vốn mới, lệch thành tiền, cột Giá vốn (kể cả trong dữ liệu trả về).
- **FR-414**: Hàng chế biến MUST có hệ số nguyên liệu > 0, mặc định 1.
- **FR-415**: Mọi phiếu nhập, phiếu chi, phiếu kiểm, NCC, hủy MUST ghi nhật ký (ai, lúc nào, cũ, mới).
- **FR-416**: Bố cục MUST theo bản vẽ 13 và quyết định 12; màu, cỡ chữ mới MUST đặt ở biến :root (TestStyle).
- **FR-417**: Trang hàng hóa MUST có cột Tồn, Giá vốn, Kiểm lần cuối và lọc tồn âm, chưa kiểm (câu chuyện 6).
- **FR-418**: Lưu phiếu nhập có dòng gõ kg mà hàng chưa có trọng lượng MUST hỏi ghi trọng lượng vào danh mục
  (đề xuất 21).

### Thực thể

- **Nhà cung cấp**: mã NCC…, tên, điện thoại, địa chỉ, ghi chú.
- **Phiếu nhập**: mã PN…, NCC, ngày nhập, số hóa đơn NCC, cách tính tiền xe, giá một kg hoặc tổng tiền xe, người
  lập, lúc lập, trạng thái (đã nhập, đã hủy: lý do, ai, lúc).
- **Dòng phiếu nhập**: hàng, số lượng, đơn vị, số quy về đơn vị cơ bản, tổng kg (và đã sửa hay theo barem),
  thành tiền, phần tiền xe, giá vốn đơn vị cơ bản.
- **Phiếu chi**: mã PC…, loại (trả NCC, tiền xe), NCC hoặc người nhận, số tiền, cách trả, ghi chú, ai, lúc;
  phân bổ vào các phiếu nhập (trả NCC).
- **Tồn và giá vốn của hàng**: tồn (đơn vị cơ bản), giá vốn bình quân, kiểm lần cuối.
- **Lịch sử tồn**: hàng, chứng từ (phiếu nhập, hóa đơn, phiếu đổi trả, hủy, phiếu kiểm), số thay đổi, tồn sau,
  giá vốn (nhập), lúc, ai.
- **Phiếu kiểm**: mã KK…, phạm vi (nhóm hoặc danh sách hàng), trạng thái, người kiểm, người duyệt, lúc; dòng: hàng,
  số đếm, đơn vị, số ước tính, tồn máy lúc đếm, lý do.
- **Dòng hóa đơn** (thêm): giá vốn lúc trừ kho (trống = chưa có giá vốn).

## API và MCP *(bắt buộc, QT-09)*

- **Đọc**: tồn và lịch sử tồn theo hàng; phiếu nhập, NCC, nợ NCC, phiếu chi; phiếu kiểm. Giá vốn chỉ khi tài khoản
  của agent có quyền xem giá vốn.
- **Ghi ngay**: không có.
- **Ghi chờ duyệt**: agent soạn nháp phiếu nhập từ ảnh hóa đơn NCC (GĐ2); người mở, sửa, bấm Lưu.
- **Không mở**: lưu, hủy phiếu nhập; phiếu chi; duyệt phiếu kiểm; sửa hệ số nguyên liệu (tiền và kho thật).

## Tiêu chí thành công *(bắt buộc)*

- **SC-401**: Lập một phiếu nhập 5 dòng từ hóa đơn NCC trong dưới 3 phút.
- **SC-402**: Với mọi hàng, tồn = tổng lịch sử tồn; với mọi NCC, nợ = tổng tiền hàng phiếu nhập chưa hủy − tổng phiếu
  chi trả NCC (kiểm tự động).
- **SC-403**: Giá vốn một cây SH-2X4-12 máy tính khớp cách anh Dũng tính tay ((giá kg + tiền xe kg) × kg một cây)
  cho cùng số liệu.
- **SC-404**: Sau một tháng dùng, anh Dũng biết được nợ từng NCC và từng phiếu nhập mà không cần sổ riêng.
- **SC-405**: Kiểm một nhóm 30 mặt hàng xong (nhập số, gửi duyệt) trong dưới 30 phút, không phải dừng bán.

## Giả định

- Sổ quỹ (tiền mặt, tài khoản) là đặc tả #9: phiếu chi ở đây ghi đủ để sổ quỹ đọc lại sau.
- Lô hàng, giá vốn đích danh theo lô (KH-01, 03) là GĐ2; bản này một giá vốn bình quân mỗi hàng.
- Tồn đầu kỳ, hóa đơn cũ từ KiotViet: đặc tả #11.
- Phân quyền chi tiết chờ đặc tả tài khoản, nhân viên; bản này theo đề xuất 20.
- Chức năng mẫu in chưa làm: phiếu nhập, phiếu chi, phiếu kiểm chưa có bản in riêng.
