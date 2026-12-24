# Đặc tả tính năng: Khách hàng, thầu, thanh toán có bước xem trước

**Nhánh**: `feat/khach-hang`

**Ngày tạo**: 2026-12-23

**Trạng thái**: Đã duyệt (anh Dũng, 23/12/2026); câu chuyện 6 viết theo file thật cùng ngày; câu chuyện 9 (chọn ngày bán) thêm 24/12/2026

**Mã yêu cầu**: KHG-01, BH-03 (khách đứng tên, thầu), TC-03 (thu nợ theo khách, theo đơn), TC-02 (QR lúc
thanh toán)

**Vị trí trong lộ trình**: phần đầu của đặc tả #5 trong docs/pham-vi.md (5a: khách, thầu, nợ theo khách).
Phần sau (5b): công trình, cách giao, địa chỉ giao, phụ xe (BH-04, GH-01, 02, 03, 04, 08). Bản 0.3.0.

**Giao diện**: bản vẽ 8 (docs/tai-lieu-chot/giao-dien/ban-ve-8-khach-hang.html), anh Dũng duyệt 23/12/2026.

**Dữ liệu thật dùng trong đặc tả** (file hóa đơn mẫu 22/7–10/12/2026, đã ẩn danh):

- 1.859 hóa đơn của 512 khách và 340 đơn khách lẻ; 302 khách chỉ mua 1 lần; khách mua nhiều nhất
  `KH000019` (75 đơn).
- 248 đơn còn nợ, chỉ 3 đơn là khách lẻ.
- Mã khách KiotViet dạng `KH` + 6 chữ số.

## Quyết định của anh Dũng (23/12/2026)

1. Chỉ có hai loại người: **khách** và **thầu** (thợ gộp vào thầu).
2. Khách của đơn đứng tên trên hóa đơn và chịu nợ. Thầu đứng ra kêu đồ thì chọn thầu làm khách của đơn
   đó. Mỗi đơn một người chịu nợ.
3. Ô **Thầu** trên đơn chỉ có một nghĩa: thầu dẫn khách tới, bảo đảm cho đơn. Khách tự tìm tới thì để
   trống. Quen thầu của khách sau đó thì ghi thầu vào các đơn sau, đơn trước không tính.
4. Chọn khách thì ô Thầu tự điền theo đơn gần nhất của khách, sửa được (địa chỉ giao làm cùng kiểu ở 5b).
5. Trùng số điện thoại: cho phép, máy chỉ nhắc; lọc lại sau khi có dữ liệu.
6. Nhân viên được tạo khách, tạo ngay ở màn hình bán hàng.
7. Ô Khách trống là **khách lẻ**. Khách lẻ không được nợ: bán nợ phải chọn khách.
8. Thanh toán có **bước xem trước** (anh Dũng đề xuất): F9 hiện hóa đơn xem trước, chưa lưu, có QR; thu ngân
   kiểm tiền rồi bấm Hoàn thành, hoặc Hủy để về như cũ. Lần xem trước đầu tiên giữ sẵn mã BH cho nháp;
   dãy số hóa đơn nhảy cóc khi nháp đã giữ mã bị xóa: chấp nhận.
9. Khách chuyển khoản lúc nhận hàng hoặc vài ngày sau: lập phiếu thu chuyển khoản (đã có ở 0.2.0); QR trên
   hóa đơn in.

**Cách lưu (quyết định khi thiết kế, anh Dũng không cần chọn)**: khách và thầu chung một danh bạ, mỗi người
có dấu "là thầu"; giao diện có hai danh sách riêng (Khách hàng, Thầu). Lý do: thầu đứng ra kêu đồ thì chọn
chính thầu làm khách, không phải nhập một người hai lần.

## Quyết định thêm (anh Dũng 23/12/2026, theo đề xuất)

10. Mọi tài khoản bán hàng sửa được thông tin khách (tên, số điện thoại, địa chỉ, dấu thầu); mỗi lần sửa
    ghi nhật ký (ai, trường, cũ, mới, lúc nào).
11. Khách đã có đơn (kể cả nháp) không xóa được. Khách tạo nhầm chưa có đơn: chủ xóa được.
12. Nhập danh sách khách từ file KiotViet một lần vào ngày chốt, sau khi làm sạch (câu chuyện 6): giữ nguyên mã KH; khách mới lấy số tiếp theo sau số lớn nhất. Nợ
    cũ không nhập ở đây (nhập hóa đơn cũ, đặc tả #11, QT-04). Anh Dũng xuất file danh sách khách bỏ vào
    docs/du-lieu-nhay-cam/; thêm phần ẩn danh vào tools/an_danh_hoa_don.py.
13. Hóa đơn in thêm khách: tên, số điện thoại, địa chỉ (lúc bán). Không in thầu. Khách lẻ in "Khách lẻ".

## Quyết định thêm (anh Dũng 24/12/2026, theo đề xuất): chọn ngày bán

14. Màn bán hàng có ô **Ngày bán**, mặc định hôm nay, để nhập đơn ngày cũ bị bỏ sót. Mọi tài khoản bán hàng
    chọn được; đơn lùi ngày luôn được ghi lại và lọc được ở trang Đơn hàng cho chủ xem.
15. Không chọn ngày tương lai; lùi tối đa 30 ngày, chủ đổi số này ở Thiết lập bán hàng.
16. Đơn lùi ngày tính theo ngày đã chọn: doanh thu, tiền thu lúc bán, ngày nợ, hạn trả hàng. Lúc nhập thật
    và người nhập vẫn lưu, hiện kèm ("Bán 20/12, nhập 24/12 bởi …"). Mã BH đánh theo thứ tự nhập.
17. Chỉ chọn ngày, không chọn giờ (giờ hẹn giao để phần giao hàng sau này). Đơn lùi ngày ghi giờ 23:59 của
    ngày đó.
18. Chọn ngày khác hôm nay thì ô đổi màu cam, khung xem trước ghi "Đơn ngày 20/12".

## Quyết định thêm (anh Dũng 24/12/2026, sau review): đổi trả và các chỗ chưa khớp

19. Khách nào cũng vậy, khi đổi trả máy hiện số tiền mỗi bên còn thiếu nhau: khách còn thiếu cửa hàng bao
    nhiêu, cửa hàng còn thiếu (phải hoàn) khách bao nhiêu.
20. Khách lẻ phải thanh toán xong hết mới hoàn thành được phiếu đổi trả (không để nợ trên đơn khách lẻ).
21. Các chỗ review nêu, làm theo đề xuất: mã khách trong file nhập chỉ khác chữ hoa, chữ thường là trùng;
    thu nợ theo khách mà cách chia vừa đổi (người khác vừa thu) thì báo và hiện lại "Sẽ trừ…", không lưu
    theo cách chia khác cái đã hiện; Hoàn thành mà ngày bán hay số khách cần trả khác khung xem trước (qua
    nửa đêm, chủ đổi thiết lập làm tròn) thì báo "Nháp vừa đổi, xem lại" như tiêu chí 3.8.

## Còn để mở

- [x] Cột của file danh sách khách KiotViet: có file 23/12/2026, câu chuyện 6 viết theo file thật.

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

Tên, số điện thoại trong ví dụ là giả; khách chỉ ghi qua mã.

### Câu chuyện 1 - Danh bạ khách, thầu (Ưu tiên: P1)

Thu ngân tạo khách mới khi khách tới lần đầu; tìm khách cũ theo mã, tên (gõ không dấu) hoặc số điện thoại.

**Vì sao ưu tiên này**: chưa có khách thì không bán nợ được (quyết định 7), mà 248/1.859 đơn là nợ.

**Kiểm độc lập**: tạo vài khách, vài thầu; tìm theo từng cách; tạo trùng số điện thoại.

**Tiêu chí nghiệm thu**:

1. **Khi** tạo khách với tên "Chủ nhà A", **thì** máy cấp mã `KH` + 6 chữ số, số tiếp theo sau mã lớn nhất
   đang có (vd đang có `KH000512` thì cấp `KH000513`).
2. **Khi** để trống tên, **thì** không lưu, báo "Nhập tên khách".
3. **Khi** số điện thoại trùng một khách khác, **thì** vẫn lưu được; trước khi lưu máy nhắc "Số này đã có
   ở KH000053 …".
4. **Khi** gõ `19`, `chu nha a`, `0900 000 019` hoặc `0900000019`, **thì** tìm ra khách tương ứng (mã chứa,
   tên không dấu, số điện thoại bỏ khoảng trắng).
5. **Khi** tick "là thầu", **thì** người đó có trong danh sách Thầu và trong kết quả tìm của ô Thầu; vẫn
   làm khách của đơn được.
6. **Khi** nhân viên (không phải chủ) tạo khách, **thì** được (quyết định 6).

### Câu chuyện 2 - Chọn khách, thầu khi bán (Ưu tiên: P1)

Ở cột phải màn hình bán hàng có ô Khách (F4) và ô Thầu, theo bản vẽ 8, tab A.

**Tiêu chí nghiệm thu**:

1. **Khi** nháp mới, **thì** ô Khách trống, ghi "Khách lẻ".
2. **Khi** gõ vào ô Khách, **thì** hiện danh sách khớp (mã, tên, số điện thoại, địa chỉ, số nợ nếu có) và
   dòng cuối "+ Khách mới "<chữ đã gõ>"". ↑↓ chọn, Enter lấy, Esc đóng.
3. **Khi** chọn khách còn nợ, **thì** dưới tên hiện "Còn nợ X (n đơn)"; bấm vào thì mở danh sách đơn còn nợ
   của khách (khung chi tiết khách, câu chuyện 4).
4. **Khi** chọn "+ Khách mới", **thì** mở khung Khách mới: chữ đã gõ điền vào ô Tên (hoặc ô Điện thoại nếu
   là số từ 6 chữ số); lưu xong thì khách mới thành khách của nháp.
5. **Khi** chọn khách có đơn gần nhất ghi thầu `KH000003`, **thì** ô Thầu tự điền `KH000003`, kèm dòng
   "Tự điền theo đơn gần nhất BH…; sửa được". Đổi sang khách khác thì ô Thầu điền lại theo khách mới
   (trống nếu đơn gần nhất của khách đó không có thầu).
6. **Khi** gõ vào ô Thầu, **thì** chỉ tìm trong người "là thầu"; dòng cuối "+ Thầu mới" (khung tạo sẵn
   tick "là thầu").
7. **Khi** bỏ chọn (✕), **thì** về khách lẻ / thầu trống.
8. Khách, thầu lưu vào nháp như các ô khác (đổi là lưu); nháp mở lại, đổi tab vẫn giữ.
9. **Khi** thanh toán, **thì** hóa đơn ghi khách và thầu lúc đó; sửa thông tin khách sau này không đổi tên
   trên hóa đơn đã lưu (hóa đơn giữ tên, số điện thoại, địa chỉ lúc bán).

### Câu chuyện 3 - Thanh toán có bước xem trước (Ưu tiên: P1)

Thay luật "F9 hai lần để bán nợ" (đặc tả 002 tiêu chí 11.32).

**Tiêu chí nghiệm thu**:

1. **Khi** nhấn F9 (hoặc bấm Thanh toán), **thì** hiện khung **hóa đơn xem trước** đè lên màn hình: khách,
   hàng, tổng, khách cần trả, tiền mặt, chuyển khoản, tiền thối hoặc còn nợ, mã hóa đơn sẽ dùng. Chưa lưu
   gì.
2. **Khi** có tiền chuyển khoản, **thì** khung có QR theo đúng số tiền chuyển khoản, nội dung là mã hóa
   đơn. Không có chuyển khoản mà còn nợ: QR theo số còn nợ. Trả đủ bằng tiền mặt: không QR. Thiết lập
   chưa có số tài khoản: không QR, có dòng nhắc (như hóa đơn in).
3. **Khi** khung xem trước mở lần đầu cho một nháp, **thì** máy giữ một mã BH cho nháp đó. Hủy rồi xem lại
   thì dùng đúng mã đó; hóa đơn lưu ra mang mã đó.
4. **Khi** bấm **Hoàn thành** (Enter hoặc F9), **thì** lưu hóa đơn như 0.2.0 (in nếu bật tự in).
5. **Khi** bấm **Hủy** (Esc hoặc bấm ra ngoài), **thì** đóng khung, về màn hình bán hàng, mọi ô giữ nguyên,
   con trỏ về ô tiền.
6. **Khi** khách lẻ trả thiếu (kể cả trả 0), **thì** khung xem trước không có nút Hoàn thành, báo "Khách lẻ
   không được nợ: chọn khách, hoặc thu đủ tiền". Có chọn khách: trả thiếu vẫn Hoàn thành được (bán nợ).
7. **Khi** nháp đã giữ mã bị xóa hoặc hết hạn, **thì** mã đó không dùng lại (dãy số có chỗ trống).
8. **Khi** trong lúc khung mở, nháp bị người khác đổi (đổi giá, thêm dòng), **thì** Hoàn thành báo "Nháp vừa
   đổi, xem lại" và vẽ lại khung theo số mới, không lưu theo số cũ.
9. Bỏ luật 11.32 (F9 với ô tiền trống thì đưa con trỏ vào ô tiền): F9 luôn mở khung xem trước; khung xem
   trước là bước chặn lỡ tay bán nợ.
10. **Khi** bấm Hoàn thành mà ngày bán hoặc số khách cần trả khác khung xem trước đang mở (qua nửa đêm, chủ
    đổi làm tròn), **thì** báo "Nháp vừa đổi, xem lại" và vẽ lại khung như tiêu chí 8 (quyết định 21).

### Câu chuyện 4 - Trang Khách hàng, thu nợ theo khách (Ưu tiên: P2)

Theo bản vẽ 8, tab B. Link "Khách hàng" trên thanh menu.

**Tiêu chí nghiệm thu**:

1. Bảng: mã, tên, điện thoại, địa chỉ, số đơn, mua gần nhất, còn nợ (tổng nợ các đơn người này là khách).
   Mới mua gần nhất trước. Ô tìm như câu chuyện 1 tiêu chí 4; lọc "Còn nợ".
2. **Khi** bấm một dòng, **thì** mở khung chi tiết: thông tin khách, các đơn còn nợ (mã, ngày, còn nợ,
   tổng), các đơn khác (mở trang Đơn hàng lọc theo khách), nút Sửa thông tin.
3. **Khi** thu nợ không tick đơn nào, **thì** số tiền trừ vào đơn cũ nhất trước (TC-03); tick đơn thì chỉ
   trừ các đơn đã tick, theo thứ tự cũ trước. Trước khi lưu, khung ghi "Sẽ trừ: BH… X · BH… Y".
4. **Khi** thu quá tổng nợ (của các đơn được trừ), **thì** không lưu, báo như thu nợ một đơn.
7. **Khi** bấm lưu mà cách chia đã khác dòng "Sẽ trừ…" đang hiện (người khác vừa thu nợ khách này), **thì**
   không lưu, báo "Nợ của khách vừa đổi, xem lại" và hiện lại "Sẽ trừ…" theo số mới (quyết định 21).
5. **Khi** lập phiếu thu theo khách trừ vào 2 đơn, **thì** máy lập 2 phiếu thu `TN`, mỗi đơn một phiếu
   (phiếu thu gắn đúng một đơn, FR-027 đặc tả 002), cùng lúc, cùng hình thức.
6. Trang Đơn hàng: hiện ô Khách, cột Khách (đặc tả 002 tiêu chí 9.12 hết ẩn); khung chi tiết đơn ghi khách,
   thầu.

### Câu chuyện 5 - Trang Thầu (Ưu tiên: P3)

Theo bản vẽ 8, tab C. Link "Thầu" trên thanh menu.

**Tiêu chí nghiệm thu**:

1. Bảng: mã, tên, điện thoại, số đơn đã dẫn, nợ của khách đã dẫn (tổng còn nợ các đơn có ghi thầu này),
   tự nợ (đơn thầu là khách).
2. **Khi** bấm một thầu, **thì** khung chi tiết như khách, thêm danh sách "Đơn đã dẫn khách còn nợ" (mã
   đơn, khách, còn nợ) để thầu nhắc khách.

### Câu chuyện 6 - Nhập danh sách khách từ KiotViet (Ưu tiên: P2)

Anh Dũng chốt 23/12/2026: tới ngày chuyển, khách vẫn tạo trên KiotViet. File danh sách khách hiện có chỉ để
tham khảo khi làm hệ thống (bản ẩn danh: docs/du-lieu-mau/DanhSachKhachHang_KV23122026-150325-473_andanh.xlsx).
Khách đưa vào hệ thống mới **một lần**, vào một ngày chốt, sau khi anh chỉnh sửa, làm sạch danh sách. Không
nhập lại nhiều lần; chưa nạp khách lên staging khi anh chưa làm sạch.

**Tiêu chí nghiệm thu**:

1. **Khi** chủ nhập file danh sách khách đúng mẫu xuất của KiotViet, **thì** mỗi dòng thành một khách: mã,
   tên, điện thoại, địa chỉ, ngày tạo theo file; người tạo ghi là người nhập. Các cột khác (khu vực, giới
   tính, thông tin xuất hóa đơn điện tử, nợ, tổng bán…) không nhập; thông tin xuất hóa đơn để tới phần
   hóa đơn điện tử (GĐ2).
2. **Khi** file có dòng lỗi (thiếu mã, thiếu tên, mã trùng trong file, tên quá 120 ký tự), **thì** không
   nhập dòng nào, báo từng lỗi kèm số dòng (như nhập danh mục hàng, đặc tả 001).
3. **Khi** mã trong file đã có trong hệ thống, **thì** không nhập dòng nào, báo các mã trùng: nhập khách chỉ
   làm một lần, không ghi đè khách đang có.
4. **Khi** mã không đúng dạng `KH` + 6 chữ số (file thật có 2 khách lấy số điện thoại làm mã), **thì** vẫn
   nhập, giữ nguyên mã cũ để khớp hóa đơn cũ.
5. **Khi** tạo khách mới sau khi nhập, **thì** mã là `KH` + 6 chữ số tiếp theo sau mã `KH` lớn nhất (file
   thật: `KH000540` thì khách mới là `KH000541`); mã khác dạng không tính.
6. **Khi** nhân viên gửi file nhập, **thì** không được (403).
7. Nợ cũ không nhập ở đây: nhập hóa đơn cũ (đặc tả #11, QT-04), rồi đối chiếu với cột "Nợ cần thu hiện tại"
   của file xuất ngày chốt.
8. **Khi** hai mã trong file chỉ khác chữ hoa, chữ thường (`kh000001`, `KH000001`), hoặc trùng mã đang có
   theo cách đó, **thì** coi là trùng như tiêu chí 2, 3 (quyết định 21).

### Câu chuyện 7 - Hóa đơn in có khách (Ưu tiên: P2)

1. **Khi** in hóa đơn, phiếu đổi trả của đơn có khách, **thì** có dòng khách: mã, tên, số điện thoại, địa
   chỉ lúc bán; không in thầu. Khách lẻ: "Khách lẻ".
2. **Khi** sửa thông tin khách rồi in lại đơn cũ, **thì** phiếu vẫn ghi thông tin lúc bán.

### Câu chuyện 8 - Sửa, xóa khách (Ưu tiên: P2)

1. **Khi** bất kỳ tài khoản bán hàng sửa tên, số điện thoại, địa chỉ, dấu thầu, **thì** lưu được; nhật ký
   ghi ai, trường, cũ, mới, lúc nào; khung chi tiết khách có mục Nhật ký.
2. **Khi** chủ xóa khách chưa có đơn (cả nháp), **thì** xóa được; khách đã có đơn: nút Xóa mờ, ghi lý do.
3. **Khi** nhân viên xóa khách, **thì** không được (403).

### Câu chuyện 9 - Nhập đơn ngày cũ (Ưu tiên: P2)

Nhân viên quên nhập đơn hôm trước (hay ngày đầu chuyển từ KiotViet), nhập bù mà vẫn đúng ngày bán.

1. **Khi** mở màn bán hàng, **thì** ô Ngày bán ghi hôm nay, màu thường; bán như cũ không phải đụng tới.
2. **Khi** chọn 20/12 (hôm nay 24/12) rồi hoàn thành, **thì** đơn có ngày bán 20/12 23:59, lúc nhập 24/12
   giờ thật, người nhập; tiền thu lúc bán là của ngày 20/12; trang Đơn hàng lọc ngày 20/12 ra đơn này, xem
   đơn ghi "Bán 20/12, nhập 24/12 bởi …".
3. **Khi** chọn ngày khác hôm nay, **thì** ô Ngày bán màu cam, khung xem trước ghi "Đơn ngày 20/12".
4. **Khi** chọn ngày mai, hoặc trước hôm nay quá số ngày cho phép (mặc định 30), **thì** không cho:
   "Ngày bán phải từ 24/11/2026 tới hôm nay", ở ô chọn và ở máy chủ.
5. **Khi** trả hàng đơn bán 20/12, **thì** hạn 7 ngày tính từ 20/12, không phải 24/12.
6. **Khi** chủ lọc "Đơn lùi ngày" ở trang Đơn hàng, **thì** ra các đơn có ngày bán khác ngày nhập.
7. **Khi** chủ đổi số ngày được lùi ở Thiết lập bán hàng (0 = không cho lùi), **thì** áp dụng ngay.

### Câu chuyện 10 - Đổi trả hiện tiền hai bên, khách lẻ trả xong mới lưu (Ưu tiên: P1)

Quyết định 19, 20. Tab đổi trả trên màn bán hàng (đặc tả 002 câu chuyện 6, 11).

1. **Khi** đổi trả đơn bất kỳ, **thì** khung tiền có hai dòng: "Khách còn thiếu cửa hàng" (phần trả thêm
   chưa trả trong phiếu này, theo tiền đã gõ) và "Cửa hàng còn thiếu khách" (số phải hoàn khách); không
   bên nào thiếu thì ghi 0. Dòng "Còn nợ đơn gốc sau phiếu" giữ như cũ.
2. **Khi** đơn gốc là khách lẻ, hàng mới nhiều tiền hơn, khách trả chưa đủ (kể cả để trống), **thì** nút Lưu
   mờ, báo "Khách lẻ phải trả đủ X mới lưu được phiếu đổi trả"; máy chủ cũng chặn, không ghi gì. Bỏ dòng
   gợi ý "để trống là ghi nợ đơn gốc" khi là khách lẻ.
3. **Khi** đơn có khách trả thiếu phần trả thêm, **thì** vẫn lưu, phần thiếu cộng vào nợ đơn gốc (như 0.2.0).
4. **Khi** cửa hàng hoàn khách, **thì** hoàn đủ như 0.2.0 (sau khi trừ nợ đơn gốc), khách lẻ hay có khách.

### Trường hợp biên

- Khách bị đánh dấu thầu sau khi đã có đơn làm khách: các đơn cũ vẫn là đơn của khách đó.
- Đơn ghi thầu là chính khách của đơn: không cho (báo "Thầu trùng khách của đơn").
- Hai thu ngân tạo khách cùng lúc: mỗi người một mã khác nhau, không trùng mã.
- Tìm khách khi có hàng nghìn khách: kết quả dưới 300 ms (như tìm hàng).
- Hủy đơn đã ghi thầu: đơn hủy không cộng vào nợ của khách đã dẫn.
- Trả hàng làm giảm nợ đơn: tổng nợ khách, nợ của khách đã dẫn theo số mới.

## Yêu cầu *(bắt buộc)*

- **FR-101**: Danh bạ MUST có: mã (`KH` + 6 chữ số, không trùng, không đổi), tên (bắt buộc, tối đa 120 ký
  tự), số điện thoại (không bắt buộc, cho trùng), địa chỉ (không bắt buộc), dấu "là thầu", lúc tạo, người
  tạo.
- **FR-102**: Tìm khách MUST theo mã, tên không dấu, số điện thoại bỏ khoảng trắng; ô Thầu chỉ tìm người
  "là thầu".
- **FR-103**: Nháp và hóa đơn MUST ghi khách (trống = khách lẻ) và thầu (trống được). Hóa đơn MUST giữ
  tên, số điện thoại, địa chỉ của khách lúc bán.
- **FR-104**: Khách lẻ MUST không có đơn còn nợ; máy chặn ở bước Hoàn thành, ở bước lưu phiếu đổi trả, và ở
  máy chủ.
- **FR-105**: Thanh toán MUST qua khung xem trước; mã hóa đơn MUST giữ cho nháp từ lần xem trước đầu tiên.
- **FR-106**: Thu nợ theo khách MUST trừ đơn cũ nhất trước khi không chọn đơn; mỗi đơn được trừ MUST có
  một phiếu thu.
- **FR-107**: Sửa khách MUST ghi nhật ký (ai, trường, cũ, mới, lúc nào).

- **FR-108**: Đơn MUST có ngày bán (mặc định lúc hoàn thành) và lúc nhập, người nhập; ngày bán MUST không
  sau hôm nay, không trước hôm nay quá số ngày cho phép (thiết lập `sales.backdate_days`, mặc định 30).
- **FR-109**: Đơn lùi ngày MUST tính theo ngày bán ở danh sách đơn, tiền thu lúc bán, nợ, hạn trả hàng; MUST
  lọc được ở trang Đơn hàng.

### Thực thể

- **Khách (customer)**: mã, tên, điện thoại, địa chỉ, là thầu, lúc tạo, người tạo.
- **Đơn (đã có)**: thêm khách, thầu, bản sao tên/điện thoại/địa chỉ khách lúc bán, lúc nhập thật.
- **Nháp (đã có)**: thêm khách, thầu, mã hóa đơn đã giữ, ngày bán đã chọn (trống = hôm nay).

## API và MCP *(bắt buộc, QT-09)*

- **Đọc**: danh bạ khách, thầu; nợ theo khách; các đơn của khách.
- **Ghi ngay**: không có.
- **Ghi chờ duyệt**: tạo khách, sửa thông tin khách, gộp khách trùng (sau này): agent soạn, người duyệt.
- **Không mở**: thu nợ, lập phiếu thu, thanh toán (dính tiền: agent chỉ soạn, người xác nhận ở màn hình).

## Tiêu chí thành công *(bắt buộc)*

- **SC-101**: Thu ngân chọn khách cũ trong dưới 5 giây (gõ 2–3 ký tự, Enter).
- **SC-102**: Bán một đơn tiền mặt bằng bàn phím không chậm hơn 0.2.0 quá 1 giây (F9, F9).
- **SC-103**: Không có đơn khách lẻ còn nợ.

## Giả định

- Công trình, địa chỉ giao, cách giao, phụ xe làm ở 5b; tới đó ô Thầu, ô Khách là đủ.
- Nợ cũ từ KiotViet vào bằng nhập hóa đơn cũ (đặc tả #11, QT-04), không nhập số dư.
