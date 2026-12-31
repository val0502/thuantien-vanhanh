# Đặc tả tính năng: Chuyển dữ liệu từ KiotViet, nhập trên hệ thống mới, tìm khách theo số điện thoại

**Nhánh**: `feat/chuyen-du-lieu`

**Ngày tạo**: 2026-12-31

**Trạng thái**: Anh Dũng duyệt 31/12/2026 (cả T1–T12).

**Mã yêu cầu**: QT-04 (nhập hóa đơn cũ), KH-05 (tồn đầu kỳ sau kiểm kê), KHG-01 (khách theo số điện thoại; đổi
luật đặc tả 003), PN-11 (chuyển từ KiotViet). Bản 0.12.0, đặc tả cuối của GĐ1.

**Câu trả lời của anh**: docs/yeu-cau.md, mục "Đặc tả 011". Số liệu làm sạch (giá nhập, kg, tên khách) chỉ nằm ở
docs/du-lieu-nhay-cam/du-lieu-30-12/ và docs/noi-bo/quy-tac-gia.md; đặc tả chỉ ghi mã và số đếm.

## Cách làm hiện tại (tới 0.11.0)

- Danh mục hàng: nhập từ file KiotViet qua công cụ chuyển đổi (đặc tả 001). Khách: nhập một lần từ file KiotViet
  (đặc tả 003, câu chuyện 6). Tồn: kiểm kho dần (đặc tả 006). Quỹ: chủ nhập số dư đầu (đặc tả 009).
- Chưa nhập được hóa đơn cũ, nên chưa có nợ cũ, lịch sử mua, báo cáo trước ngày chuyển.
- Khách tìm theo mã, tên, số; tạo khách không cần số; số trùng chỉ nhắc rồi vẫn lưu (đặc tả 003, quyết định 5).
  Nhân viên đặt tên khách mỗi người một kiểu, nên tìm theo tên hay ra nhiều người, chọn nhầm.

## Dữ liệu thật (file xuất 30/12/2026)

- 2.143 hóa đơn (17/7 – 29/12/2026): 80 đã hủy; 72 cặp sửa (`.01`, `.02`: bản gốc đều đã hủy); 40 hóa đơn bán
  khi mất mạng (`HDO…`); 374 hóa đơn khách lẻ hoàn thành, trong đó 3 còn nợ và 1 trả dư (`HD000049.01`).
- 554 khách: 438 có số, không số nào trùng; 116 không số. Nợ tính lại từ hóa đơn khớp KiotViet ở cả 554 khách.
- 10 mã hàng đã xóa trên KiotViet còn nằm trên hóa đơn cũ. 1 phiếu trả hàng (KH000116). 137 phiếu chi.
- Đặt hàng trên KiotViet là nhân viên nhập sai: không nhập.

## Quyết định của anh Dũng (29–31/12/2026)

1. Hóa đơn cũ không trừ tồn. Tồn theo kiểm kê; hóa đơn có ngày sau ngày kiểm kê đầu tiên của món đó mới trừ tồn.
2. Lấy từ hóa đơn cũ: khách, công nợ, hàng, giá. Người bán ghi dạng chữ, không tạo, không nối nhân viên.
3. Hóa đơn có món, khách đã ngừng vẫn nhập và nối tới món, khách đó. Món: xem thêm quyết định 12 (31/12).
4. Quỹ tiền mặt: anh tự tạo số dư đầu ở đợt nhập đầu tiên.
5. Làm sạch trước khi nhập. Gộp khách chỉ gộp khách không số: chỉ KH000374 gộp vào KH000048.
6. Giá vốn theo kg trên phiếu nhập; món thiếu kg, giá nhập để trống (không lấy barem thay). Hàng bán chậm vẫn bán.
7. Xi măng: mã cũ `ximang-hatien` (hai loại Hà Tiên gộp chung) giữ cho hóa đơn cũ rồi ngừng bán; tạo 2 mã mới.
8. Tìm khách theo số điện thoại. Khách mới phải có số; không cho số thì bán khách lẻ. Một số một khách; người nhà
   dùng chung số là một khách. Khách cũ không số vẫn dùng, chọn tới thì máy nhắc xin số.
9. Không chạy hai nơi (31/12): nhân viên bán bằng phiếu giấy, KiotViet chỉ nhập lại từ phiếu. Từ ngày chốt nhập
   phiếu vào hệ thống mới; sửa chỗ cần sửa; ổn rồi mới bán trực tiếp trên máy.
10. Đơn khách lẻ còn nợ / trả dư (31/12, sau chạy thử): cân cả 4 đơn về 0 (coi như đã trả đúng cần trả; anh cho
    là nhân viên quên ghi). Công cụ có cách xử `CÂN`; ghi chú đơn giữ số KiotViet gốc để tra.
11. Khách cũ số sai dạng (31/12): bỏ số, giữ khách (xóa khách thì hóa đơn cũ mất khách). Khách thành khách
    không số, chọn tới thì máy nhắc xin số (tiêu chí 1.6). Số nhập sau này phải đúng dạng (tiêu chí 1.5).
12. Mã cũ (31/12): mã ngừng kinh doanh trên KiotViet (phần lớn là mã tạm nhân viên chọn bừa khi tồn kho chưa quản
    được), mã đã xóa, mọi mã nhóm GẠCH ỐP LÁT (mẫu cũ; gạch mới anh nhập lại sau kiểm kho, đặc tả riêng) không sang
    danh mục mới. **Xử hết ở bước làm sạch, không thêm chức năng cho hệ thống**: danh mục mới có một món ngừng bán
    `HANG-CU-KV` "Hàng cũ KiotViet", không giá vốn; trang "Doi ma hang" của file làm sạch đổi mọi mã cũ trên hóa
    đơn sang món này. Hóa đơn cũ giữ doanh thu; lợi nhuận không tính (không giá vốn); không trừ tồn (không bao giờ
    kiểm kê món này). Giữ: gạch xây (một mẫu, nhiều lò gạch: lò nào chọn theo phiếu nhập, như đặc tả 006), keo
    dán, chà ron.
13. Phiếu chi cũ (31/12): file sổ quỹ KiotViet không có cột "hạch toán vào kết quả kinh doanh". Xăng dầu, nhân công
    là chi phí; trả nhà cung cấp (đã nằm trong giá vốn), trả khách (tiền trả của phiếu trả hàng) chỉ là dòng tiền:
    bỏ ở bước làm sạch, không nhập (tiền cũ không vào sổ quỹ nên không mất gì). Phiếu trả hàng cũ vẫn là lịch sử,
    không trừ doanh thu (340.000 ngày 30/09/2026; không làm chức năng chỉ cho một phiếu).
14. Hệ thống mới có ô "tính vào chi phí" trên phiếu chi, mặc định theo loại phiếu chi; người lập thêm được loại
    mới. Làm ở phần bổ sung đặc tả 009 sau 011 (không trong 011).

## Quyết định tự chọn (chờ anh duyệt)

- T1. Làm theo cách của đặc tả 001: **công cụ chuyển đổi** (chạy ngoài hệ thống, như công cụ danh mục) đọc file
  KiotViet và file làm sạch của anh, đổi sang **mẫu nhập hóa đơn cũ** của hệ thống; mọi lỗi riêng của KiotViet
  xử ở công cụ. Hệ thống chỉ biết mẫu nhập của mình.
- T2. Hóa đơn đã hủy nhập làm lịch sử (trạng thái đã hủy, không tính tiền, nợ, báo cáo). Hóa đơn sửa (`.01`) nhập
  như hóa đơn thường, ghi "sửa từ <mã gốc>"; xem bản gốc thấy "đã sửa thành <mã mới>". `HDO…` nhập như hóa đơn
  thường. Mã hóa đơn giữ nguyên mã KiotViet.
- T3. Mỗi hóa đơn cũ ghi tổng tiền khách đã trả (một khoản "trả lúc bán, nhập từ KiotViet", tiền mặt và chuyển
  khoản theo file), không chia theo từng lần thu nợ. Tiền này **không vào sổ quỹ** (quỹ tính từ số dư đầu anh tự
  nhập, đặc tả 009 T4). Còn nợ = cần trả − đã trả, như đơn mới.
- T4. 10 mã đã xóa tạo lại ở trạng thái ngừng bán (mã đã có người dùng thì thêm đuôi `-CU`). Mã đổi tên, gộp mã
  (hàng thường, xi măng) công cụ đổi theo bảng mã của file làm sạch.
- T5. Hóa đơn khách lẻ còn nợ (3 đơn) và trả dư (1 đơn): công cụ báo, anh ghi cách xử trong file làm sạch (gán
  mã khách, hoặc giữ khách lẻ). Đơn nhập về giữ đúng số tiền như file; đơn khách lẻ còn nợ hiện ở trang Công nợ
  dòng "Khách lẻ" để thu. Thêm cách xử `CÂN` (quyết định 10): đã trả ghi bằng cần trả (còn nợ thì cộng phần thiếu
  vào tiền mặt; trả dư thì bớt tiền mặt trước, chuyển khoản sau), ghi chú đơn thêm "KiotViet ghi còn nợ X / trả
  dư X, cân về 0 khi chuyển dữ liệu". Tiền cũ không vào sổ quỹ nên cân không đổi quỹ.
- T6. Phiếu trả hàng cũ (1 phiếu) nhập làm lịch sử, nối tới khách; không đổi tồn, không vào quỹ. 137 phiếu chi cũ
  nhập vào báo cáo chi phí theo loại (xăng dầu, nhân công), không vào sổ quỹ. Trả nhà cung cấp, trả khách bỏ ở
  bước làm sạch (quyết định 13).
- T7. Nợ nhà cung cấp đầu kỳ (Vạn Đại Thành Châu Phú, các nơi khác anh cho số sau): chủ nhập một khoản "nợ đầu kỳ"
  cho nhà cung cấp, có ngày; trả bằng phiếu chi trả nhà cung cấp như phiếu nhập còn nợ.
- T8. Giá vốn, kg đầu kỳ: anh duyệt file đề xuất (de-xuat-kg-ton-sat), công cụ đưa vào mẫu nhập danh mục đang có
  (cột kg, giá vốn). Món để trống thì giữ trống ("chưa có giá vốn", đặc tả 006).
- T9. Nhập lại được nhiều lần tới ngày chốt (kiểm kho dần trước ngày chốt, câu chuyện 3): hóa đơn đã có (cùng mã) mà không đổi thì bỏ qua; đổi trạng thái,
  đổi số tiền đã trả, đổi dòng hàng thì không tự sửa, báo danh sách lệch để anh xem.
- T10. Khách tìm theo số: ô Khách gõ chữ số thì tìm số trước; đúng đủ số của một khách thì hiện khách đó đầu tiên,
  Enter là chọn. Không ra ai thì có dòng "Thêm khách mới với số này" (số điền sẵn). Gõ chữ thì vẫn tìm theo tên,
  mã như cũ (để tìm 116 khách không số).
- T12. Báo cáo lợi nhuận của hóa đơn cũ: file KiotViet không có giá vốn từng dòng, nên lấy giá vốn đầu kỳ của món
  (T8); món chưa có giá vốn thì không tính lãi (đặc tả 006).
- T11. Số điện thoại so theo chữ số (bỏ khoảng trắng, dấu chấm, gạch); 0 ở đầu và +84 coi là một. Số phải 10 chữ
  số, bắt đầu bằng 0 (sau khi đổi +84). Một ô chỉ một số.

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

### Câu chuyện 1 - Tìm khách theo số, một số một khách (Ưu tiên: P1)

Thu ngân hỏi số khách, gõ số vào ô Khách. Có thì chọn; chưa có thì thêm khách mới với số đó, chỉ cần gõ tên.

**Kiểm độc lập**: có KH000010 số A; gõ số A ra KH000010; gõ số B chưa có, thêm mới, có khách mới số B; tạo khách
thứ ba số A thì không lưu được.

**Tiêu chí nghiệm thu**:

1. **Khi** gõ đủ số A (có hay không khoảng trắng, dấu chấm, `+84`), **thì** KH000010 hiện đầu danh sách; Enter
   chọn khách đó.
2. **Khi** gõ số B chưa ai có, **thì** danh sách có dòng "Thêm khách mới với số B"; chọn dòng đó mở khung Khách
   mới có sẵn số B, gõ tên rồi lưu là khách của đơn.
3. **Khi** tạo khách mới để trống số, **thì** không lưu, báo "Nhập số điện thoại khách. Khách không cho số thì bán
   khách lẻ".
4. **Khi** tạo hoặc sửa khách với số đã thuộc KH000010, **thì** không lưu, báo "Số này là của KH000010 <tên>",
   có nút "Chọn KH000010" (ở màn bán hàng). Không còn nút "vẫn lưu" của đặc tả 003.
5. **Khi** số sai dạng (không đủ 10 chữ số, có hai số trong một ô), **thì** không lưu, báo "Số điện thoại phải 10
   chữ số, mỗi khách một số".
6. **Khi** chọn khách cũ không số (vd KH000048), **thì** cạnh tên khách có nhắc "Khách chưa có số – xin số" và ô
   nhập số; nhập số đúng thì lưu vào khách (nhật ký sửa khách). Không nhập vẫn bán được.
7. **Khi** sửa khách cũ không số mà vẫn để trống số, **thì** lưu được (chỉ khách mới bắt buộc có số).
8. **Khi** gõ chữ (tên, mã), **thì** tìm như cũ (mã chứa, tên không dấu).
9. Thầu là khách: cùng luật số.

### Câu chuyện 2 - Nhập hóa đơn cũ, nợ cũ (Ưu tiên: P1)

Chủ chạy công cụ trên file hóa đơn KiotViet và file làm sạch, ra file mẫu nhập; nhập vào hệ thống. Sau đó mỗi
khách có đủ hóa đơn cũ, nợ đúng như KiotViet.

**Kiểm độc lập**: file mẫu nhỏ: 1 đơn hoàn thành còn nợ, 1 đơn đã hủy, 1 cặp sửa, 1 đơn `HDO`, 1 đơn có món ngừng
bán, 1 đơn có mã đã xóa; nhập xong so nợ từng khách với cột "Nợ hiện tại" của file khách.

**Tiêu chí nghiệm thu**:

1. **Khi** nhập file mẫu, **thì** mỗi hóa đơn giữ: mã KiotViet, thời gian bán, khách (mã), người bán (chữ), bảng
   giá (chữ), dòng hàng (món, đơn vị, số lượng, đơn giá, giảm giá, thành tiền), giảm đơn, thu khác, cần trả, đã
   trả (tiền mặt, chuyển khoản), ghi chú; có nhãn "Nhập từ KiotViet".
2. **Khi** nhập xong, **thì** nợ mỗi khách bằng "Nợ hiện tại" của file khách cùng ngày xuất; máy báo tổng số
   khách khớp, lệch (lệch thì liệt kê mã khách và số lệch).
3. **Khi** hóa đơn đã hủy, **thì** nhập trạng thái đã hủy, không tính nợ, doanh thu, báo cáo.
4. **Khi** hóa đơn `.01` sửa từ bản gốc, **thì** hai đơn nối nhau (T2).
5. **Khi** dòng hàng là món ngừng bán hoặc mã tạo lại từ mã đã xóa, **thì** vẫn nối tới món đó.
6. **Khi** dòng hàng có mã không có trong danh mục (công cụ chưa đổi), **thì** không nhập file nào, báo từng dòng
   lỗi kèm số dòng (như nhập danh mục, đặc tả 001).
7. **Khi** hóa đơn dùng mã khách không có, **thì** không nhập, báo lỗi như tiêu chí 6.
8. Hóa đơn cũ không trừ tồn (trừ trường hợp câu chuyện 3), không vào sổ quỹ, không cần hạn nợ, không in lại được
   như hóa đơn mới (xem được, in được bản xem "Hóa đơn cũ KiotViet").
9. Báo cáo (đặc tả 010) tính cả hóa đơn cũ hoàn thành: doanh thu theo ngày bán; lợi nhuận chỉ ở dòng có giá vốn.
   Giá vốn của hóa đơn cũ theo T12.
10. **Khi** người không phải chủ gửi file nhập, **thì** không được (403).

### Câu chuyện 3 - Tồn đầu kỳ theo kiểm kê, hóa đơn sau kiểm kê trừ tồn (Ưu tiên: P1)

Cửa hàng kiểm kho dần trên hệ thống mới trong lúc vẫn bán trên KiotViet. Món nào đã kiểm thì tồn là số đếm; hóa
đơn KiotViet của món đó sau giờ kiểm, khi nhập vào, trừ tồn.

**Kiểm độc lập**: món X chưa kiểm, món Y kiểm 10 cây lúc 9:00 ngày 2/1; nhập hóa đơn 8:00 (bán 1 Y) và 10:00 (bán
2 X, 3 Y). Tồn Y = 7; X không đổi.

**Tiêu chí nghiệm thu**:

1. **Khi** món chưa từng kiểm kê, **thì** hóa đơn cũ không trừ tồn món đó.
2. **Khi** hóa đơn có thời gian sau lần kiểm kê đầu tiên của món, **thì** trừ tồn món đó (như bán thường; tồn âm
   được, như đặc tả 006), giá vốn dòng lấy giá vốn lúc đó.
3. **Khi** hóa đơn trước hoặc đúng giờ kiểm, **thì** không trừ.
4. **Khi** hóa đơn đã trừ tồn mà lần nhập sau thấy KiotViet đã hủy nó, **thì** báo trong danh sách lệch (T9), không
   tự cộng lại tồn; chủ hủy đơn đó trên hệ thống mới (cộng lại tồn như hủy đơn thường).

### Câu chuyện 4 - Chuyển sang nhập trên hệ thống mới, rồi bán thật (Ưu tiên: P1)

Anh Dũng chốt 31/12/2026: nhân viên hiện bán bằng phiếu giấy, KiotViet chỉ là chỗ nhập lại từ phiếu. Không chạy
hai nơi: từ ngày chốt chuyển, phiếu giấy nhập vào hệ thống mới thay KiotViet. Chỗ nào cần sửa thì sửa (đặc tả
trước, code sau); ổn rồi mới bán trực tiếp trên máy (thời gian thực).

**Kiểm độc lập**: đặt ngày chốt 5/1; nhập file KiotViet có đơn 4/1 và 6/1: đơn 6/1 bị từ chối; nhập bù phiếu giấy
ngày 6/1 trên hệ thống mới, đơn ghi đúng ngày 6/1.

**Tiêu chí nghiệm thu**:

1. Chủ đặt **ngày chốt chuyển** (Thiết lập) một lần; sửa được khi chưa có đơn mới nào sau ngày đó.
2. **Khi** file hóa đơn cũ có đơn từ ngày chốt trở đi, **thì** không nhập file, báo các mã đơn đó (tránh nhập hai
   lần một phiếu).
3. Từ ngày chốt, phiếu giấy nhập bù trên hệ thống mới theo ngày bán (đặc tả 003, câu chuyện 7), tiền vào quỹ như
   đơn thường; quỹ bắt đầu từ số dư đầu anh nhập ngày chốt.
4. Đối chiếu mỗi ngày bằng việc đang có: chốt quỹ đếm két (đặc tả 009), kiểm kho từng nhóm (đặc tả 006), trang
   Công nợ. Không có trang so với KiotViet.
5. Không có công tắc "bán thật": khi anh thấy ổn thì thu ngân lập đơn ngay lúc bán thay vì nhập bù; phần mềm như
   nhau.

### Câu chuyện 5 - Làm sạch trước khi nhập (Ưu tiên: P2)

Công cụ đọc các file làm sạch anh đã điền (gộp khách, kg giá vốn, mã đã xóa, bảng đổi mã) và báo những chỗ chưa
xử trước khi ra file mẫu nhập.

**Tiêu chí nghiệm thu**:

1. **Khi** chạy công cụ, **thì** ra báo cáo: số hóa đơn theo loại (hoàn thành, hủy, sửa, `HDO`), khách gộp, mã
   tạo lại, mã đổi, đơn khách lẻ còn nợ / trả dư chưa có cách xử, mã hàng hay mã khách không tìm thấy.
2. **Khi** còn chỗ chưa xử (tiêu chí 1), **thì** công cụ không ra file mẫu nhập, chỉ ra báo cáo.
3. **Khi** gộp KH000374 vào KH000048, **thì** hóa đơn của KH000374 thành của KH000048; KH000374 không nhập vào
   danh mục khách.
4. Công cụ không in tên, số điện thoại khách ra màn hình; báo cáo chỉ ghi mã.

### Trường hợp biên

- Hóa đơn có cùng mã với đơn đã lập trên hệ thống mới (`HD…`): không nhập, báo lỗi (mã đơn mới phải đổi đầu
  số trước, xem giả định).
- Hai người nhập cùng lúc: lần sau chờ lần trước xong.
- Số điện thoại khách cũ trong file nhập trùng nhau hoặc sai dạng: báo lỗi dòng như đặc tả 003 tiêu chí 6.2;
  chạy thử 31/12 thấy file 30/12 có 4 khách số sai dạng (KH000130, KH000217, KH000252: 11 chữ số hoặc hai số
  trong một ô; KH000496: 9 chữ số). Quyết định 11: công cụ `kvhoadon` (khi ra file khách để nhập) bỏ trống số
  sai dạng, giữ khách, báo mã các khách đã bỏ số (không in số). Nhập file khách vẫn chặn số sai dạng.
- Hóa đơn cũ có món dùng đơn vị quy đổi (vd mét của sắt hộp): nối theo đơn vị đã chuyển ở danh mục (đặc tả 001).
- Hóa đơn trả dư: đã trả lớn hơn cần trả thì nợ âm của khách đó (như KiotViet), hiện ở trang Công nợ là "khách
  dư".

## Yêu cầu *(bắt buộc)*

- **FR-1101**: Khách mới MUST có số điện thoại hợp lệ (T11); một số chỉ thuộc một khách (so theo chữ số). Thay
  FR-101 của đặc tả 003 ở phần "không bắt buộc, cho trùng".
- **FR-1102**: Ô Khách MUST tìm theo số trước khi gõ chữ số; không ra ai thì có "Thêm khách mới với số này".
- **FR-1103**: Khách không số (đã có) MUST vẫn dùng được; chọn tới thì nhắc xin số.
- **FR-1104**: Hệ thống MUST nhập được hóa đơn cũ từ mẫu nhập của mình, chỉ chủ; lỗi thì không nhập dòng nào.
- **FR-1105**: Hóa đơn cũ MUST giữ mã, thời gian, khách, người bán (chữ), dòng hàng, tiền như file; trạng thái hủy,
  sửa theo T2.
- **FR-1106**: Hóa đơn cũ MUST NOT trừ tồn, trừ dòng của món có thời gian sau lần kiểm kê đầu tiên của món đó.
- **FR-1107**: Tiền đã trả của hóa đơn cũ MUST tính vào nợ, MUST NOT vào sổ quỹ.
- **FR-1108**: Nhập lại MUST bỏ qua đơn đã có, liệt kê đơn khác đi (T9), không tự sửa.
- **FR-1109**: Nợ nhà cung cấp đầu kỳ MUST nhập được (T7).
- **FR-1110**: Phiếu chi cũ, phiếu trả hàng cũ MUST nhập làm lịch sử (T6).
- **FR-1112**: Chủ MUST đặt được ngày chốt chuyển; hóa đơn cũ từ ngày đó trở đi MUST NOT nhập được.
- **FR-1111**: Công cụ chuyển đổi MUST xử các lỗi KiotViet (T1, T4, T5) và báo chỗ chưa xử; không in tên, số khách.

### Thực thể

- **Hóa đơn cũ**: đơn bán có nhãn nguồn KiotViet, người bán dạng chữ, nối "sửa từ"; tiền đã trả không vào quỹ.
- **Lần nhập**: ai nhập, lúc nào, file gì, số đơn thêm, số đơn lệch; danh sách lệch.
- **Ngày chốt chuyển**: thiết lập, một ngày; hóa đơn cũ phải trước ngày này.
- **Nợ đầu kỳ nhà cung cấp**: nhà cung cấp, số tiền, ngày, người nhập.
- **Phiếu chi cũ, phiếu trả hàng cũ**: lịch sử, có loại, số tiền, ngày, khách hoặc nhà cung cấp nếu có.
- **Khách**: thêm luật số (FR-1101).

## API và MCP *(bắt buộc, QT-09)*

- Agent đọc được: hóa đơn cũ (như hóa đơn), danh sách lệch, ngày chốt chuyển.
- Agent không được nhập file hóa đơn cũ, không tạo nợ đầu kỳ, không đặt ngày chốt chuyển: chỉ chủ.
- Agent tạo khách (khi có công cụ tạo khách) theo cùng luật số FR-1101.
- Agent nhập phiếu nhập về sau (đặc tả 006, QT-09): món thiếu kg, giá nhập thì hỏi anh Dũng, không tự đoán, không
  lấy barem thay (quyết định 30/12/2026).

## Tiêu chí thành công *(bắt buộc)*

- **SC-1101**: Sau khi nhập file 30/12, nợ của cả 554 khách (trừ khách đã gộp) khớp KiotViet; không đơn nào lỗi.
- **SC-1102**: Tìm khách bằng số: gõ đủ số rồi Enter là chọn được, không phải đọc danh sách tên.
- **SC-1103**: Không còn tạo được khách mới không số hoặc trùng số.
- **SC-1104**: Món đã kiểm kê: tồn trên hệ thống mới = số đếm − bán sau giờ kiểm, khớp thực tế khi đếm lại.
- **SC-1105**: Sau ngày chốt không có đơn nào vừa ở file KiotViet vừa nhập bù trên hệ thống mới; đếm két cuối ngày
  lệch 0 so với sổ quỹ (cổng qua GĐ1).

## Giả định

- Mã đơn mới của hệ thống (`BH…`, đặc tả 003) khác dạng mã KiotViet (`HD…`, `HDO…`), nên không trùng.
- File làm sạch anh điền: gop-khach-khong-so.xlsx (đã điền 31/12), can-dien-kg-ton-sat.xlsx (đã điền 30/12),
  kiem-tra-lam-sach-30-12.xlsx (anh xem lại). Bảng đổi mã (hàng thường, xi măng) em lập, anh duyệt trước khi nhập.
- Tới ngày chốt, phiếu giấy vẫn nhập lại trên KiotViet; nhập khách (đặc tả 003) và lần nhập hóa đơn cũ cuối cùng
  làm ngay trước ngày chốt.
- Hóa đơn cũ không có giá vốn lúc bán (file KiotViet không có cột này cho từng dòng).
