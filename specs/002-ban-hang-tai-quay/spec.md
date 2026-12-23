# Đặc tả tính năng: Bán hàng tại quầy (tính năng, máy chủ, màn hình bán hàng)

**Nhánh**: `feat/ban-hang`

**Ngày tạo**: 2026-12-18

**Trạng thái**: Đã duyệt (anh Dũng, 18/12/2026); sửa 18/12/2026 khi duyệt kế hoạch; thêm màn hình bán hàng
(câu chuyện 11, bản vẽ 5 và 6) ngày 21/12/2026, chờ duyệt

**Mã yêu cầu**: BH-01, BH-02, BH-07, BH-09, BH-12 (mẫu mặc định), TC-02, HH-05 (giá tay, phần giá lẻ),
HH-13 (docs/yeu-cau.md)

**Vị trí trong lộ trình**: đặc tả #4 trong docs/pham-vi.md, bản 0.2.0. Anh Dũng chốt 18/12/2026 làm
thẳng bán hàng, chưa làm đặc tả #2 (phân quyền) và #3 (bảng giá); phần giá tối thiểu mà bán hàng cần
(giá lẻ, giá sàn) làm luôn ở đây.

**Đầu vào**: "Bán hàng tại quầy, phần tính năng và máy chủ; giao diện làm ở đợt riêng sau." Các câu
trả lời của anh Dũng ngày 18/12/2026 ghi ở mục "Quyết định của anh Dũng" bên dưới. Đợt giao diện
(20–21/12/2026): anh Dũng chọn bố cục B (ô tìm trên, dòng hàng dưới, cột thông tin đơn bên phải), duyệt
từng phần trên bản vẽ 5 (màn hình) và bản vẽ 6 (hóa đơn A4) trong docs/tai-lieu-chot/giao-dien/; quy tắc
nhìn ghi ở docs/tai-lieu-chot/giao-dien.md mục "Màn hình bán hàng".

**Dữ liệu thật dùng trong đặc tả**:
- `docs/du-lieu-mau/DanhSachChiTietHoaDon_KV12122026-154428-680_andanh.xlsx`: 1.859 hóa đơn, 4.309 dòng,
  22/7–10/12/2026.
- `docs/du-lieu-mau/DanhSachSanPham_KV12122026-154332-781.xlsx`: cột "Giá bán" (giá lẻ theo từng đơn vị).

Số đếm bằng script ngày 18/12/2026:
- 245 hóa đơn bán nợ toàn bộ (khách trả 0 đồng), 3 hóa đơn trả thiếu.
- 1.979/4.309 dòng có giảm giá theo dòng; không hóa đơn nào giảm giá theo đơn.
- 100 hóa đơn có thu khác.
- 1.586 hóa đơn trả tiền mặt, 28 chuyển khoản, chưa có hóa đơn trả hỗn hợp.
- 803 dòng bán số lượng lẻ (vd 10,3 m tôn).
- 659 dòng có ghi chú hàng (vd "3.5m x 1, 3.4m x 2" là các tấm tôn cắt).
- 1.627 hóa đơn có ghi chú đơn (vd "đang xe lôi chủ nhà trả").
- Hóa đơn dài nhất 28 dòng.
- 41 hóa đơn có số khách cần trả không tròn trăm đồng.

## Quyết định của anh Dũng (18/12/2026)

- Làm thẳng bán hàng. Dùng tạm hai loại tài khoản đang có: chủ và nhân viên. Phân quyền đầy đủ là
  đặc tả #2.
- Khách: tạm thời mọi đơn là **khách lẻ**. Danh mục khách, chọn khách trên đơn, ghi chú "khách còn
  nợ X" khi chọn khách là đặc tả #5. Làm từng tính năng trước, nối lại sau, rồi mới cho nhân viên dùng.
- Máy in ở quầy hiện là A4; **khổ giấy là thiết lập**.
- **Làm tròn xuống tới 100 đồng**: phần lẻ vài trăm đồng bớt cho khách. Là thiết lập. *(Sửa 21/12/2026: anh
  Dũng đổi mặc định thành **1 đồng**, tức không làm tròn, tính đúng từng đồng như KiotViet; muốn làm tròn
  thì chủ đổi trong thiết lập.)*
- Giảm giá: là thiết lập. Có thiết lập cho thu ngân **bán dưới giá sàn** hay không, đặt cho mọi tài
  khoản hoặc cho từng mặt hàng (vd hàng muốn bán tháo). Giá sàn thuộc bảng giá.
- Hình thức trả: **tiền mặt, chuyển khoản, hỗn hợp**. Khách trả 0 đồng hoặc trả thiếu là **bán nợ**,
  phải ghi công nợ.
- Trả hàng, đổi hàng: các luật (số ngày, phí, ai được làm) là **thiết lập**.
- Mất mạng (PN-03): chưa làm; cửa hàng đang lắp mạng mới ổn định hơn.
- Đợt này tập trung tính năng và máy chủ. **Giao diện màn hình bán hàng làm ở đợt riêng**; đợt này
  chỉ cần đủ để kiểm và in được.
- Các đề xuất anh chưa phản đối, lấy làm luật trong đặc tả này, anh duyệt cùng đặc tả:
  - làm tròn **tổng đơn**, không làm tròn từng dòng;
  - giá sàn theo từng đơn vị, để trống là không giới hạn;
  - không có thêm mức "giảm tối đa bao nhiêu %";
  - trả hàng mặc định trong 7 ngày, phí 0%, theo giá trên hóa đơn cũ, chỉ chủ làm;
  - đổi hàng: phiếu đổi trả gắn đơn cũ, đơn cũ giữ nguyên (sửa 20/12/2026, trước là phiếu trả cộng
    đơn mới);
  - QR chuyển khoản trên hóa đơn;
  - khổ A4 và A5 (giấy cuộn K80 làm khi đổi máy in);
  - mã đơn tiền tố `BH` (phiếu thu nợ `TN`, phiếu đổi trả `TR`);
  - chưa có tồn kho: chỉ ghi số lượng đã bán, không chặn khi hết tồn.

## Quyết định khi duyệt kế hoạch (18/12/2026)

Anh Dũng đồng ý cả ba đề xuất trong plan.md:

1. Số lượng: mọi đơn vị tối đa **3 chữ số lẻ** (hóa đơn thật nhiều nhất 3 chữ số lẻ).
2. "Giá bán" bằng 0 trong file KiotViet (1.035/2.530 đơn vị) là **chưa có giá**: công cụ chuyển để
   trống giá lẻ; khi bán, thu ngân phải nhập giá (tiêu chí 2.9). Hàng thật sự bán giá 0 thì chủ nhập
   giá 0 tay.
3. Ở 0.2.0 **nhân viên bán nợ không cần duyệt** (lệch constitution X có chủ đích, anh chấp nhận). Trước
   khi cho nhân viên dùng thật (sau đặc tả #5) phải có đặc tả luật duyệt cho nợ.

## Quy trình bán, đơn nháp (anh Dũng duyệt 18/12/2026)

Nhân viên lập **đơn nháp** (tìm hàng, thêm, sửa số lượng, giá, chiết khấu, ghi chú đơn), **in phiếu tạm
tính** cho khách xem, khách đồng ý thì **thanh toán**: lúc đó nháp mới thành hóa đơn có mã `BH`, khóa
không sửa, in hóa đơn. Ba điểm anh chốt:

1. Phiếu tạm tính **không có mã QR** (chưa có mã đơn); QR chỉ trên hóa đơn.
2. Giá trên nháp **giữ như lúc thêm** (như đã in cho khách); chủ đổi giá giữa chừng thì nháp không đổi
   theo. Lúc thanh toán chỉ kiểm lại giá sàn (theo giá sàn hiện tại).
3. ~~Nháp **không tự xóa**~~ (đổi 21/12/2026, xem dưới); danh sách nháp ghi ai lập, lập lúc nào; xóa tay.

**Nháp hết hạn (anh Dũng chốt 21/12/2026):** nháp không ai sửa quá **7 ngày** thì tự xóa, khớp với lệ cửa
hàng "báo giá có hiệu lực 7 ngày". Tính từ **lần sửa gần nhất** (chỉ mở xem không tính); phiếu tạm tính in
"Giá có hiệu lực đến <ngày>" đúng bằng lúc nháp sẽ bị xóa; danh sách nháp ghi "còn N ngày"; số ngày là
thiết lập (mặc định 7); xóa tự động ghi nhật ký.

Phiếu tạm tính dùng được như báo giá đơn giản khi khách hỏi giá rồi về. Báo giá chính thức (BH-05, có
mã, hạn giữ giá) là GĐ2, sẽ dựng trên đơn nháp. Thông tin khách, giao hàng trên đơn vẫn là đặc tả #5.

## Quyết định sau review câu chuyện 1 (18/12/2026)

Anh Dũng chọn theo đề xuất:

1. Đổi đơn vị cơ bản của hàng đã có giá: **xóa giá đơn vị cơ bản** (có nhật ký) để chủ nhập lại; không
   chặn việc đổi. Lý do: giữ số cũ thì 209.000/cây thành 209.000/mét, thu ngân bán sai giá mà không ai
   báo; hàng chưa có giá thì thu ngân phải tự nhập giá khi bán (tiêu chí 2.9).
2. Bỏ hoặc đổi tên đơn vị quy đổi đã có giá: giá xóa theo, có nhật ký; **chỉ cần quyền sửa danh mục**.
   Xét lại khi phân quyền chi tiết (đặc tả #2).

## Quyết định khi lập đơn (18/12/2026)

- Hệ số quy đổi trên dòng đơn (FR-017, tiêu chí 2.7) lưu dạng **câu quy đổi chép từ danh mục** (vd
  "1 cây = 6 m"), không lưu một số "đơn vị cơ bản trong 1 đơn vị bán": 1 m = 1/6 cây không viết hết
  được dạng thập phân. Anh Dũng chọn; data-model.md `sale_lines` sửa theo.
- Bỏ hoặc đổi tên một đơn vị quy đổi **đã có trên đơn bán hoặc nháp** (vd bán `SH-3X6-12` theo mét rồi
  bỏ đơn vị mét): **tạm thời vẫn cho bỏ** (tiêu chí 1.8). Đơn đã lập giữ tên đơn vị, câu quy đổi đã chép
  nên vẫn xem, in đúng; dòng nháp có đơn vị đã bỏ thì lúc thanh toán báo "đơn vị không thuộc hàng" để
  sửa dòng. Anh Dũng có cách xử lý riêng, làm khi tới phần đơn hàng (xem "Còn để mở").

## Còn để mở

- **Giá lẻ hay giá thầu, cách chọn trên đơn**: anh Dũng đang suy nghĩ. Đặc tả này dùng **giá lẻ** cho
  mọi đơn. Mỗi đơn ghi bảng giá đã dùng (hiện chỉ có "Giá lẻ"), để khi thêm giá thầu không phải đổi
  dữ liệu cũ. File KiotViet cũng chỉ có một cột giá bán.
- **Bỏ đơn vị quy đổi đã bán** (ghi 18/12/2026): đợt này tạm cho bỏ (mục "Quyết định khi lập đơn"). Anh
  Dũng có ý tưởng xử lý, làm khi tới phần đơn hàng; khi đó sửa lại đặc tả này.
- **Hàng nào cho đổi trả** (ghi 20/12/2026): ví dụ tôn đã cắt không trả, chưa cắt thì đổi sang tôn mỏng
  hơn được. Đợt này máy không chặn, nhân viên quyết định. Câu hỏi mở ở docs/yeu-cau.md.
- **Quy cách theo từng loại hàng** (ghi 21/12/2026): hàng nào cũng có quy cách; đợt này mét, m², khối nhập
  theo kích thước, đơn vị khác tạm ghi chữ × số lượng. Cách nhập chi tiết cho từng loại hàng anh Dũng quyết
  định sau.
- **Gia công trên dòng bán** (chẻ, vòm, máng xối…; ghi 21/12/2026): anh Dũng có ý riêng, hỏi lại khi làm
  chi tiết (docs/yeu-cau.md).
- **Màn hình máy tính bảng, điện thoại** (ghi 20/12/2026): đợt này làm cho máy tính (rộng từ 1280px); bản
  vẽ 5 có bố cục một cột cho màn hình hẹp, làm khi thu ngân dùng máy tính bảng dẫn khách đi xem hàng.
- **Tìm theo tên gọi tắt** ("tôn 4 dem 5", "cát chấm 4"): cần danh sách từ gọi tắt của anh Dũng; có danh
  sách thì thêm vào ô tìm của màn hình bán hàng.
- **Sửa đơn chưa giao** (ghi 20/12/2026): anh Dũng nói hàng chưa cắt, chưa trả tiền thì sửa đơn. Đơn bán
  ở đây đã giao ngay nên không sửa (SC-004); đơn chưa giao thuộc đặc tả #6 (đơn hàng), hỏi lại khi tới.
  Ghi thêm 22/12/2026: anh Dũng nói sửa đơn cũ là **hủy đơn cũ, lập đơn mới thay thế** với nội dung đã
  sửa, **giữ ngày bán cũ**, chỉ ngày cập nhật trong hệ thống khác. Chưa chốt đưa vào đặc tả này hay #6, ai
  được sửa, mã đơn mới, tiền đã trả và phiếu thu chuyển thế nào (câu hỏi mở ở docs/yeu-cau.md). Danh sách
  đơn đã chuẩn bị cho việc này: mặc định ẩn đơn đã hủy (tiêu chí 9.5).

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

Đợt này chưa có màn hình bán hàng. "Thu ngân lập đơn" trong các tiêu chí nghĩa là gửi yêu cầu lập đơn
tới máy chủ (qua test, hoặc qua trang tạm đủ để kiểm); kết quả kiểm trên dữ liệu đã lưu và trang in.

**Ví dụ tiền và làm tròn** (ghi 21/12/2026): các ví dụ ở câu chuyện 2, 4, 6, 8 viết với thiết lập làm tròn
khách cần trả **xuống 100 đ** (chủ bật); mặc định từ 21/12/2026 là **1 đ, không làm tròn** (FR-030), khi đó
vd 1.284.567 đ thì khách cần trả đúng 1.284.567 đ, không có dòng "Làm tròn".

### Câu chuyện 1 - Giá lẻ và giá sàn của hàng (Ưu tiên: P1)

Mỗi đơn vị bán của một hàng có giá lẻ và có thể có giá sàn. Giá lấy từ KiotViet lúc chuyển sang, sau
đó chủ sửa trên hệ thống.

**Vì sao ưu tiên này**: chưa có giá thì không lập đơn được. Hệ thống 0.1.0 chưa có giá nào.

**Kiểm độc lập**: nhập giá từ file KiotViet mẫu, sửa giá vài hàng, đặt giá sàn và dấu bán tháo; kiểm
giá đã lưu, nhật ký.

**Tiêu chí nghiệm thu**:

1. **Khi** chạy công cụ chuyển file KiotViet và nhập danh mục, **thì** mỗi đơn vị của mỗi hàng có giá
   lẻ đúng bằng cột "Giá bán" của dòng KiotViet tương ứng (vd `SH-3X6-12` Cây 209.000, đơn vị m
   41.000); "Giá bán" bằng 0 thì đơn vị đó chưa có giá (vd `TON-DASV-SLP-3D`; sửa 18/12/2026).
2. **Khi** xuất danh mục ra Excel rồi nhập lại không sửa gì, **thì** báo 0 thêm, 0 sửa (giá lẻ, giá sàn
   có trong mẫu nhập, xuất).
3. **Khi** chủ sửa giá lẻ một đơn vị, **thì** giá mới dùng cho các đơn lập sau đó; các đơn đã lập vẫn
   giữ giá lúc lập; nhật ký ghi ai sửa, giá cũ, giá mới, lúc nào.
4. **Khi** nhân viên sửa giá, **thì** bị từ chối (chỉ chủ sửa giá).
5. **Khi** chủ đặt giá sàn cho một đơn vị cao hơn giá lẻ, **thì** hệ thống từ chối và báo lý do.
6. **Khi** chủ bật dấu "cho bán dưới giá sàn" cho một hàng, **thì** nhật ký ghi lại; dấu này áp cho
   mọi đơn vị của hàng đó.
7. **Khi** sửa hàng (popup "Sửa hàng" hoặc nhập file) đổi đơn vị cơ bản của hàng đã có giá (vd
   `SH-3X6-12` đơn vị cơ bản cây 209.000 đổi sang mét), **thì** giá lẻ, giá sàn của đơn vị cơ bản bị
   xóa (chưa có giá), nhật ký ghi giá cũ; giá cũ không được hiểu thành giá của đơn vị cơ bản mới. Nếu
   file nhập có ghi giá mới cho đơn vị cơ bản mới thì dùng giá mới đó. Hóa đơn đã lập không đổi
   (thêm 18/12/2026).
8. **Khi** bỏ hoặc đổi tên một đơn vị quy đổi đã có giá (vd gạch `GACH-8080-XO` bỏ đơn vị thùng
   470.000), **thì** giá của đơn vị đó bị xóa theo, nhật ký ghi giá cũ; việc này chỉ cần quyền sửa danh
   mục. Đổi tên được hiểu là bỏ đơn vị cũ, thêm đơn vị mới chưa có giá (thêm 18/12/2026).

---

### Câu chuyện 2 - Lập đơn bán tại quầy (Ưu tiên: P1)

Thu ngân tìm hàng, chọn đơn vị, nhập số lượng; giá lẻ tự điền; giảm giá dòng hoặc đơn; thêm thu khác
(phụ xe); hệ thống tính tổng và làm tròn; lưu thành đơn có mã.

Từ 18/12/2026 các bước trên làm trên **đơn nháp** (câu chuyện 10); "lưu đơn" trong các tiêu chí dưới
đây nghĩa là **thanh toán** nháp thành hóa đơn. Các luật tính tiền, chép giá trị lúc lập áp như nhau.

**Vì sao ưu tiên này**: đây là việc chính thu ngân làm cả ngày.

**Kiểm độc lập**: lập vài đơn với nhiều đơn vị, số lượng lẻ, giảm dòng, thu khác; kiểm tổng, mã đơn,
dữ liệu đã lưu.

**Tiêu chí nghiệm thu**:

1. **Khi** tìm "sat hop 30x60" hoặc "tôn lạnh đông á", **thì** ra hàng đúng như tìm trong danh mục
   (gõ không dấu, theo mã, mã vạch, mã cũ, thuộc tính); hàng đã ngừng kinh doanh không bán được.
2. **Khi** thêm `TON-DASV-SLP-3D` 10,3 m với giá lẻ 85.000 đ/m, **thì** thành tiền dòng là 875.500 đ.
3. **Khi** thêm `SH-3X6-12` 22 cây, giá lẻ 209.000 đ, giảm 9.000 đ mỗi cây, **thì** giá bán
   200.000 đ, thành tiền 4.400.000 đ; dòng lưu cả giá lẻ lúc bán (209.000 đ) và giá bán (200.000 đ).
4. **Khi** giảm theo phần trăm (vd 5%) trên dòng hoặc trên đơn, **thì** số tiền giảm tính ra đồng và
   lưu cả phần trăm lẫn số tiền.
5. **Khi** đơn có tổng tiền hàng 1.234.567 đ, thu khác 50.000 đ (phụ xe), **thì** khách cần trả
   1.284.500 đ (làm tròn xuống 100 đ), phần làm tròn 67 đ ghi trên đơn.
6. **Khi** lưu đơn đầu tiên, **thì** mã đơn là `BH000001`; đơn sau `BH000002`; hai thu ngân lưu cùng
   lúc không bao giờ trùng mã.
7. **Khi** lưu đơn, **thì** đơn ghi: người bán, thời gian, khách lẻ, bảng giá đã dùng (Giá lẻ), ghi chú
   đơn, và mỗi dòng ghi mã hàng, tên hàng, đơn vị, hệ số quy đổi về đơn vị cơ bản, số lượng, giá lẻ,
   giá bán, giảm, thành tiền, ghi chú dòng (vd "3.5m x 1, 3.4m x 2") **tại thời điểm lập**.
8. **Khi** sau đó đổi tên, đổi mã hay đổi giá hàng đó, **thì** đơn đã lập vẫn hiện như lúc lập.
9. **Khi** lập đơn với một hàng chưa có giá lẻ, **thì** thu ngân phải nhập giá bán thì mới lưu được.
10. **Khi** bán `VIT-GO-5P` mà hệ thống chưa có tồn, **thì** vẫn lưu được (đợt này không kiểm tồn).
11. **Khi** đơn có 28 dòng, **thì** lưu được trong dưới 1 giây.

---

### Câu chuyện 3 - Giá sàn khi bán (Ưu tiên: P1)

Thu ngân không được bán dưới giá sàn, trừ khi thiết lập cho phép hoặc hàng đang bán tháo. Chủ luôn
được.

**Vì sao ưu tiên này**: 46% số dòng trên KiotViet có giảm giá theo dòng; giá sàn là cách duy nhất giữ
lãi khi thu ngân tự giảm.

**Kiểm độc lập**: đặt giá sàn, bật tắt thiết lập và dấu bán tháo, lập đơn bằng tài khoản nhân viên và
tài khoản chủ.

**Tiêu chí nghiệm thu**:

1. **Khi** `SH-3X6-12` có giá sàn 200.000 đ/cây và nhân viên bán 199.000 đ/cây, **thì** không lưu được;
   lời báo nêu hàng, giá bán, giá sàn.
2. **Khi** cũng đơn đó nhưng chủ bán, **thì** lưu được; dòng ghi "bán dưới giá sàn".
3. **Khi** bật thiết lập "thu ngân được bán dưới giá sàn", **hoặc** hàng có dấu "cho bán dưới giá
   sàn", **thì** nhân viên lưu được; dòng ghi "bán dưới giá sàn".
4. **Khi** dòng không dưới giá sàn nhưng giảm theo đơn làm giá bán thực (giá bán trừ phần giảm đơn
   chia theo tỷ lệ tiền) xuống dưới giá sàn, **thì** xử lý như bán dưới giá sàn.
5. **Khi** hàng không có giá sàn, **thì** không kiểm.

---

### Câu chuyện 4 - Thu tiền và bán nợ (Ưu tiên: P1)

Khách trả tiền mặt, chuyển khoản, hoặc cả hai. Trả thiếu hoặc không trả là bán nợ; đơn ghi còn nợ;
khi khách trả thêm thì thu vào đúng đơn đó.

**Vì sao ưu tiên này**: 245/1.859 hóa đơn trên KiotViet là bán nợ toàn bộ.

**Kiểm độc lập**: lưu đơn với các cách trả khác nhau; xem danh sách đơn còn nợ; thu thêm; kiểm số còn
nợ.

**Tiêu chí nghiệm thu**:

1. **Khi** khách cần trả 1.284.500 đ, đưa 1.300.000 đ tiền mặt, **thì** đơn ghi đã trả 1.284.500 đ tiền
   mặt, tiền thối 15.500 đ, còn nợ 0.
2. **Khi** khách trả 1.000.000 đ tiền mặt và 284.500 đ chuyển khoản, **thì** đơn ghi hình thức hỗn hợp,
   từng khoản đúng số, còn nợ 0.
3. **Khi** chuyển khoản nhiều hơn số khách cần trả, **thì** không lưu được (chỉ tiền mặt mới có tiền
   thối).
4. **Khi** khách trả 0 đồng hoặc trả 500.000 đ, **thì** đơn lưu được, còn nợ 1.284.500 đ hoặc
   784.500 đ, và có trong danh sách đơn còn nợ.
5. **Khi** xem danh sách đơn còn nợ, **thì** thấy mã đơn, ngày, người bán, khách cần trả, đã trả, còn
   nợ, và tổng còn nợ; lọc theo khoảng ngày.
6. **Khi** khách trả thêm 300.000 đ cho đơn còn nợ 784.500 đ, **thì** có phiếu thu mã `TN000001` gắn
   với đơn đó, đơn còn nợ 484.500 đ; thu nhiều hơn số còn nợ thì không lưu được.
7. **Khi** đơn được trả đủ, **thì** không còn trong danh sách đơn còn nợ.
8. **Khi** nhân viên thu tiền (lúc bán hoặc thu thêm), **thì** phiếu ghi người thu, hình thức, lúc nào.

---

### Câu chuyện 5 - In hóa đơn (Ưu tiên: P2)

In hóa đơn theo mẫu mặc định, khổ giấy theo thiết lập, có mã QR chuyển khoản.

**Vì sao ưu tiên này**: khách cần phiếu; QR giúp khách chuyển khoản đúng số, đúng nội dung (chuẩn bị
cho đối soát tự động ở GĐ2).

**Kiểm độc lập**: in vài đơn ở khổ A4 và A5; quét QR bằng ứng dụng ngân hàng.

**Tiêu chí nghiệm thu**:

1. **Khi** in một đơn, **thì** phiếu có: tên, địa chỉ, điện thoại cửa hàng (thiết lập); mã đơn, ngày
   giờ, người bán, "Khách lẻ"; từng dòng: mã, tên, đơn vị, số lượng, giá bán, giảm, thành tiền, ghi
   chú dòng; tổng tiền hàng, giảm đơn, thu khác, làm tròn, khách cần trả, đã trả theo hình thức, tiền
   thối, còn nợ; ghi chú đơn.
2. **Khi** đơn còn nợ, **thì** phiếu có mã QR VietQR: đúng ngân hàng, số tài khoản, tên tài khoản
   (thiết lập), số tiền bằng số còn nợ, nội dung là mã đơn; quét bằng ứng dụng ngân hàng ra đúng ba
   thông tin đó. Đơn đã trả đủ thì không có QR.
3. **Khi** đổi thiết lập khổ giấy từ A4 sang A5, **thì** phiếu in vừa khổ A5, không mất trường nào;
   đơn 28 dòng in được, sang trang không mất dòng.
4. **Khi** in lại một đơn cũ, **thì** phiếu giống lần in đầu, ngoài số còn nợ và QR theo số còn nợ
   hiện tại, có chữ "In lại".
5. **Khi** in hóa đơn với thiết lập số liên là 2 (mặc định; anh Dũng chốt 21/12/2026, như hóa đơn viết
   tay hiện nay), **thì** ra 2 bản giống nhau, góc trên bản 1 ghi "Liên 1: Lưu", bản 2 ghi "Liên 2: Giao
   khách"; in hết các trang của liên 1 rồi tới liên 2, mỗi liên bắt đầu ở trang mới.
6. **Khi** in hóa đơn, **thì** cuối phiếu có câu "Khách hàng xác nhận đã nhận đủ hàng, đúng số lượng,
   quy cách và chất lượng như trên" và hai ô ký "Người mua hàng (ký, ghi rõ họ tên)", "Người bán hàng";
   đơn còn nợ thì câu xác nhận thêm "; xác nhận còn nợ <số còn nợ> đ" (để khách ký nhận nợ, và ký nhận
   đủ hàng tốt để tránh khiếu nại về sau). Hóa đơn **đã hủy** in lại: không có câu xác nhận, không có ô ký
   (anh Dũng chốt 21/12/2026), vẫn đủ số liên, chữ "ĐÃ HỦY" và lý do hủy.
7. **Khi** đơn dài phải sang trang (vd đơn 28 dòng trên A4), **thì** không dòng hàng nào bị cắt đôi (tên,
   ghi chú của một dòng cùng một trang); trang sau in lại dòng tên cột; chân mỗi trang ghi "<mã đơn> ·
   Trang i/n · <liên>"; khối cuối (các tổng, đã trả, còn nợ, QR, câu xác nhận, hai ô ký) nằm liền trên
   trang cuối, không bị tách.
8. **Khi** in phiếu tạm tính, **thì** chỉ in 1 bản, không có câu xác nhận và ô ký (chưa phải chứng từ).

---

### Câu chuyện 6 - Trả hàng, đổi hàng (Ưu tiên: P2)

Khách mang hàng trả lại hoặc đổi theo một đơn cũ có trên hệ thống. Đơn cũ giữ nguyên; trả hay đổi đều
lập một **phiếu đổi trả** vào ngày đổi, gắn với đơn cũ (đơn gốc), ghi hàng trả, hàng mới lấy (nếu có),
và khách trả thêm hay mình hoàn khách bao nhiêu (anh Dũng chọn hướng này 20/12/2026, thay cho "phiếu trả
cộng đơn mới"; lý do: số liệu của ngày đã qua không đổi). Trả và đổi dùng chung một màn hình.

**Vì sao ưu tiên này**: có trên KiotViet, cần để thay KiotViet; ít dùng hơn bán (file mẫu chưa có
phiếu trả nào).

**Kiểm độc lập**: trả một phần, trả hết, đổi sang hàng rẻ hơn, đắt hơn, trả quá hạn, trả đơn còn nợ;
kiểm tiền, công nợ đơn gốc, nhật ký.

**Tiêu chí nghiệm thu**:

1. **Khi** chủ trả 5 cây trên đơn đã bán 22 cây `SH-3X6-12` giá bán 200.000 đ, không lấy hàng mới,
   **thì** có phiếu đổi trả mã `TR000001` gắn với đơn gốc; tiền hàng trả 1.000.000 đ (theo giá bán thực
   trên đơn gốc, trừ phần giảm đơn chia theo tỷ lệ nếu có, không làm tròn, trừ phí trả theo thiết lập);
   hoàn khách 1.000.000 đ; đơn gốc còn trả được 17 cây; đơn gốc không đổi, không bị hủy.
2. **Khi** trả nhiều hơn số còn trả được của dòng, **thì** không lưu được.
3. **Khi** đơn gốc còn nợ, **thì** số hoàn trừ vào nợ của đơn gốc trước, phần dư mới trả khách (tiền mặt
   hoặc chuyển khoản).
4. **Khi** dòng trả quá số ngày được trả (thiết lập, mặc định 7; tính từ ngày bán của dòng đó), **thì**
   chỉ chủ trả được và phải ghi lý do.
5. **Khi** thiết lập "ai được trả hàng" là "chỉ chủ" (mặc định) và nhân viên lập phiếu đổi trả, **thì**
   bị từ chối; đổi thành "mọi tài khoản bán hàng" thì nhân viên lập được (trong hạn).
6. **Khi** thiết lập phí trả hàng 10% và trả 1.000.000 đ hàng, **thì** tiền trả 900.000 đ, phí
   100.000 đ ghi trên phiếu.
7. **Khi** trả hàng, **thì** thu khác của đơn gốc (phụ xe) không hoàn.
8. **Khi** đổi sang hàng rẻ hơn (trả 1.000.000 đ hàng, lấy 800.000 đ hàng mới, đơn gốc đã trả đủ),
   **thì** phiếu ghi chênh −200.000 đ, hoàn khách 200.000 đ.
9. **Khi** đổi sang hàng đắt hơn (trả 1.000.000 đ, lấy 1.284.567 đ, làm tròn xuống 100 đ), **thì** khách
   trả thêm 284.500 đ; khách trả thiếu thì phần thiếu cộng vào còn nợ của đơn gốc, thu bằng phiếu thu
   của đơn gốc như nợ khác.
10. **Khi** hàng mới lấy dưới giá sàn, **thì** áp như lập đơn (FR-021).
11. **Khi** trả hết các dòng của đơn khách cần trả 1.284.500 đ (tiền hàng 1.284.567 đ, làm tròn −67 đ,
    không giảm, không thu khác), **thì** tổng tiền hàng trả các phiếu là 1.284.500 đ, không vượt số
    khách đã phải trả; phần chặn −67 đ ghi trên phiếu cuối (anh Dũng chốt 20/12/2026).
12. **Khi** khách trả lại hàng mới đã lấy ở một phiếu đổi trả trước, **thì** trả được như dòng của đơn
    gốc (phiếu mới cũng gắn với đơn gốc).
13. **Khi** xem đơn gốc, **thì** thấy các phiếu đổi trả của nó; xem phiếu thì thấy và mở được đơn gốc.
14. **Khi** in phiếu đổi trả, **thì** phiếu có mã phiếu, đơn gốc, hàng trả, hàng mới, phí, chênh, khách
    trả thêm hoặc tiền hoàn và cách hoàn, còn nợ của đơn gốc (có QR nếu còn nợ, FR-051).
15. Máy không chặn trả hàng theo mặt hàng: nhân viên quyết định hàng nào cho đổi trả (vd tôn đã cắt
    không nhận trả). Hàng nào cho đổi trả là câu hỏi mở (docs/yeu-cau.md).
16. **Khi** in phiếu đổi trả, **thì** in theo số liên như hóa đơn bán (FR-053); cuối phiếu có câu "Khách
    hàng xác nhận đã trả lại hàng như trên và đã nhận <số tiền hoàn / hàng mới> như trên" (có hàng mới:
    "đã nhận đủ hàng mới, đúng số lượng, quy cách và chất lượng"; khách trả thêm còn thiếu: thêm "; xác
    nhận còn nợ <số còn nợ đơn gốc> đ") và hai ô ký như hóa đơn bán.

---

### Câu chuyện 7 - Hủy đơn (Ưu tiên: P2)

Đơn lập sai (sai hàng, sai số lượng) thì chủ hủy rồi lập lại. Đơn đã lưu không sửa được.

**Vì sao ưu tiên này**: chứng từ không sửa để con số luôn giải thích được (constitution IV); phải có
cách xử lý đơn sai.

**Kiểm độc lập**: hủy đơn, hủy đơn đã có phiếu thu hoặc phiếu đổi trả.

**Tiêu chí nghiệm thu**:

1. **Khi** chủ hủy một đơn và ghi lý do, **thì** đơn còn trong danh sách với trạng thái "Đã hủy", mã
   không dùng lại, không còn trong danh sách đơn còn nợ, không tính vào doanh số.
2. **Khi** nhân viên hủy đơn, **thì** bị từ chối.
3. **Khi** hủy đơn đã có phiếu đổi trả, **thì** bị từ chối. Phiếu đổi trả cũng không hủy, không sửa;
   lập sai thì lập phiếu đổi trả khác (vd trả lại hàng vừa lấy).
4. **Khi** hủy đơn đã thu tiền (lúc bán hoặc phiếu thu), **thì** phiếu hủy ghi số tiền phải hoàn cho
   khách và hình thức hoàn.
5. **Khi** sửa một đơn đã lưu, **thì** không có cách nào sửa: chỉ hủy và lập lại, hoặc lập phiếu đổi trả.

---

### Câu chuyện 8 - Thiết lập bán hàng (Ưu tiên: P2)

Các luật bán hàng là thiết lập do chủ chỉnh (constitution XIII), có giá trị mặc định, đổi có nhật ký.

**Kiểm độc lập**: đổi từng thiết lập, lập đơn hoặc phiếu, kiểm hành vi đổi theo và nhật ký.

**Tiêu chí nghiệm thu**:

1. **Khi** hệ thống mới cài, **thì** có sẵn các thiết lập với giá trị mặc định ở FR-030.
2. **Khi** chủ đổi một thiết lập, **thì** áp dụng cho đơn, phiếu lập sau đó; đơn, phiếu cũ không đổi;
   nhật ký ghi ai, thiết lập nào, giá trị cũ, giá trị mới, lúc nào.
3. **Khi** nhân viên đổi thiết lập, **thì** bị từ chối.

---

### Câu chuyện 9 - Xem đơn (Ưu tiên: P3)

Tìm lại đơn đã bán để in lại, thu nợ, trả hàng.

**Tiêu chí nghiệm thu**:

Trang **Đơn hàng** (link thẳng trên thanh menu, `/sales`), theo bản vẽ 7
(docs/tai-lieu-chot/giao-dien/ban-ve-7-danh-sach-don.html, anh Dũng duyệt 22/12/2026). Các ô tìm và các mục
lọc là **AND**: ô trống, mục không chọn thì bỏ qua.

1. **Khi** tìm theo mã đơn, khoảng ngày, người bán, trạng thái (hoàn thành, đã hủy, còn nợ), hoặc mã
   hàng có trong đơn, **thì** ra đúng các đơn đó, mới nhất trước.
2. **Khi** xem một đơn, **thì** thấy đủ dòng, các khoản trả, các phiếu thu, phiếu đổi trả, trạng thái,
   nhật ký.
3. **Khi** mở trang Đơn hàng, **thì** mặc định: Loại = Hóa đơn, Thời gian = Tháng này, Trạng thái =
   Hoàn thành; mới nhất trước, 50 đơn một trang. Địa chỉ trang giữ mọi lựa chọn (gửi link, Quay lại về
   đúng chỗ).
4. **Khi** gõ vào ô tìm chính, **thì** tìm theo mã đơn, nhận `12`, `bh12`, `000012` (như khung đổi trả,
   tiêu chí 11.12); mã có chữ khác số, tiền tố thì báo "Mã đơn chỉ nhận số, có thể kèm bh/tr ở đầu". **Khi**
   ô mã đơn có chữ, **thì** bỏ qua Thời gian, Loại, Trạng thái (mã là duy nhất: đơn tháng trước, đơn đã
   hủy vẫn ra; `12`, `bh12` tìm hóa đơn, `tr12` tìm phiếu đổi trả, Loại đang chọn là gì cũng vậy) và dưới
   ô tìm ghi "Đang tìm theo mã đơn: bỏ qua Thời gian, Loại, Trạng thái"; các mục lọc khác (Thanh toán,
   Người bán, ô Hàng, Ghi chú) vẫn áp dụng (anh Dũng 22/12/2026).
5. **Khi** để Trạng thái mặc định, **thì** đơn đã hủy không hiện. Tick "Đã hủy" thì hiện, chữ gạch,
   mờ. Trạng thái chọn nhiều: Hoàn thành (chưa hủy), Đã hủy, Có đổi trả; "Về mặc định" đưa về Hoàn thành.
   Nháp không có trạng thái: có tick Trạng thái mà không tick Hoàn thành thì nháp không hiện (anh Dũng
   22/12/2026).
6. **Khi** bấm nút ☰ cạnh ô tìm, **thì** mở khung thêm các ô: Mã đơn (cùng ô với ô chính), Hàng (mã,
   tên), Khách (mã; tên, số điện thoại khi có phần khách hàng), Ghi chú-giao hàng (ghi chú đơn, người
   nhận, số điện thoại giao). Enter ở ô nào cũng tìm, Esc đóng khung. Ô nào (trừ mã đơn) có chữ thì
   dưới ô tìm hiện nhãn "Hàng: …" có ×, nút ☰ đổi màu; bấm × bỏ đúng ô đó.
7. **Khi** gõ nhiều chữ trong một ô, **thì** đơn phải khớp đủ các chữ, không dấu (`ton 4 dem` ra đơn có
   một hàng chứa đủ "tôn", "4", "dem"; hai chữ nằm ở hai hàng khác nhau thì không khớp); phần khớp tô
   vàng trong cột Hàng.
8. **Khi** chọn ở thanh lọc trái, **thì** danh sách lọc ngay. Các mục: Loại (ô chọn một: Hóa đơn, Nháp,
   Phiếu đổi trả, Tất cả); Thời gian (hai dòng như KiotViet: chấm tròn trên là mốc có sẵn, bấm ô mở danh
   sách Hôm nay, Hôm qua, Tuần này, Tuần trước, 7 ngày qua, Tháng này, Tháng trước, 30 ngày qua, Năm nay,
   Toàn thời gian; chấm dưới là khoảng ngày tự chọn, bấm ô mở khung từ ngày-đến ngày); Thanh toán (chọn
   nhiều: Còn nợ, Đã trả đủ; cách trả Tiền mặt, Chuyển khoản, Hỗn hợp); Trạng thái (tiêu chí 9.5);
   Người bán (ô chọn); Giao hàng (Có giao, Không giao). "Bỏ lọc" đưa mọi thứ về mặc định.
9. **Khi** xem danh sách, **thì** mỗi dòng: mã đơn, lúc bán, khách (mã; không có thì "khách lẻ"),
   người bán, các hàng (tên), khách cần trả, đã trả, còn nợ (đỏ), có giao, nhãn Đã hủy / Đổi trả / Có
   đổi trả. Trên bảng luôn có dòng tổng của **mọi đơn khớp** (không chỉ trang đang xem): số đơn, khách
   cần trả, đã trả, còn nợ; đơn hủy và nháp không cộng tiền. Số đơn đếm mọi dòng khớp (như bảng, số
   trang); tiền chỉ cộng hóa đơn: Loại = Nháp hoặc Phiếu đổi trả thì dòng tổng chỉ ghi số đơn, Loại = Tất
   cả thì ghi thêm "tiền chỉ tính hóa đơn" (anh Dũng 22/12/2026).
10. **Khi** Loại = Nháp, **thì** dòng nháp ghi "Nháp" thay mã, lúc sửa cuối; bấm mở lại ở màn hình bán
    hàng. Dòng hóa đơn, phiếu đổi trả bấm thì hiện khung chi tiết ngay trên trang (tiêu chí 13), không
    rời danh sách (anh Dũng 23/12/2026).
11. **Khi** không có đơn khớp, **thì** ghi "Không có đơn khớp. Thử bỏ bớt ô tìm hoặc mục lọc."
12. **Chưa có dữ liệu thì chưa hiện** (anh Dũng 22/12/2026): ô Khách, cột Khách hiện khi làm phần khách
    hàng (đặc tả #5; tới đó mọi đơn là khách lẻ); mục lọc Giao hàng và phần người nhận, số điện thoại giao
    của ô Ghi chú hiện khi ô giao hàng lưu vào đơn; Loại "Đơn đặt" hiện khi làm phần đơn đặt. Tới đó ô Ghi
    chú chỉ tìm trong ghi chú đơn.
13. **Khi** bấm một dòng hóa đơn, **thì** hiện khung chi tiết đè lên danh sách: mã, lúc bán, người bán,
    trạng thái (Đã hủy: lúc hủy, người hủy, lý do, tiền hoàn); các dòng hàng (tên, đơn vị, số lượng, giá,
    giảm, thành tiền, ghi chú, đã trả lại); thu khác, giảm đơn; khách cần trả, đã trả (tiền mặt, chuyển
    khoản), còn nợ; các phiếu thu (mã, lúc, số tiền, cách trả); các phiếu đổi trả (mã, lúc, tiền); nhật ký
    sửa. Bấm dòng phiếu đổi trả: khung chi tiết của phiếu (dòng trả, hàng mới, tiền hoàn hoặc thu thêm, trừ
    nợ, lý do, đơn gốc bấm được để sang khung của đơn gốc). Esc, ✕ hoặc bấm ra ngoài thì đóng; địa chỉ trang
    ghi mã đơn đang mở (tải lại, gửi link vẫn mở đúng khung); ↑↓ chuyển sang đơn trên, dưới trong danh sách.
14. **Khi** khung chi tiết hóa đơn mở, **thì** có nút theo quyền: In (trang in, "In lại"), Thu nợ (khi còn
    nợ), Hủy đơn (chủ; mờ kèm lời giải khi đơn đã có phiếu đổi trả), Đổi trả (mở màn hình Bán hàng ở tab
    trình duyệt mới, sẵn tab đổi trả của đơn đó). Thu nợ, Hủy mở khung nhỏ trong khung chi tiết như tab hóa
    đơn (tiêu chí 11.10); lưu xong khung chi tiết và dòng của đơn trong danh sách cập nhật, lỗi thì khung
    nhỏ còn mở, giữ số đã gõ. Phiếu đổi trả: nút In. "Sửa đơn" chưa có ở bản này (đặc tả riêng sau 0.2.0).

---

### Câu chuyện 10 - Đơn nháp, phiếu tạm tính, thanh toán (Ưu tiên: P1)

Thu ngân soạn đơn trên nháp, in tạm tính cho khách xem, khách đồng ý thì thanh toán thành hóa đơn.

**Vì sao ưu tiên này**: đúng cách bán tại quầy: khách xem giá, đổi ý, chọn thêm rồi mới trả tiền; hóa
đơn có mã thì không sửa được nên phải có chỗ soạn trước.

**Kiểm độc lập**: lập nháp, sửa, in tạm tính, thanh toán; mở nhiều nháp; xóa nháp.

**Tiêu chí nghiệm thu**:

1. **Khi** thu ngân thêm `SH-3X6-12` 22 cây vào nháp, **thì** nháp được lưu ở máy chủ (tải lại trang,
   mở ở máy khác vẫn còn), chưa có mã `BH`, tổng tính như câu chuyện 2.
2. **Khi** sửa số lượng, giá, giảm, thu khác, ghi chú, xóa dòng trên nháp, **thì** nháp đổi theo, tính
   lại tổng; không ghi nhật ký từng lần sửa nháp.
3. **Khi** in tạm tính, **thì** phiếu có chữ "PHIẾU TẠM TÍNH - CHƯA THANH TOÁN", đủ dòng hàng và các
   tổng như hóa đơn (câu chuyện 5), không có mã đơn, không có QR, không có phần đã trả, còn nợ; in nhiều
   lần được, nháp vẫn sửa được. Phiếu ghi "Giá có hiệu lực đến <ngày giờ>" = lần sửa gần nhất + số ngày
   giữ nháp (FR-075).
4. **Khi** một thu ngân đang có nháp cho khách A, **thì** vẫn tạo được nháp khác cho khách B; danh sách
   nháp ghi người lập, lúc lập, lúc sửa gần nhất, tổng tiền.
5. **Khi** chủ đổi giá lẻ `SH-3X6-12` sau khi nháp đã thêm hàng đó, **thì** giá trên nháp không đổi.
6. **Khi** thanh toán nháp (nhập tiền như câu chuyện 4), **thì** tạo hóa đơn mã `BH…` với đúng dòng,
   giá, giảm của nháp; nháp không còn trong danh sách nháp; nháp đã thanh toán không thanh toán lại được
   (bấm hai lần chỉ ra một hóa đơn).
7. **Khi** thanh toán nháp có dòng dưới giá sàn hiện tại mà người thanh toán không được phép (câu chuyện
   3), **thì** không thanh toán được, nháp giữ nguyên để sửa.
8. **Khi** thanh toán nháp có hàng đã ngừng kinh doanh hoặc đã xóa sau khi thêm, **thì** không thanh toán
   được, lời báo nêu dòng đó.
9. **Khi** xóa nháp, **thì** nháp không còn; nhân viên xóa được nháp của mình, chủ xóa được mọi nháp.
   Nháp không giữ hàng, không ảnh hưởng tồn.
10. **Khi** nháp sửa lần cuối lúc 10:00 ngày 1/12/2026 và thiết lập giữ nháp là 7 ngày, **thì** tới 09:59
    ngày 8/12 nháp vẫn còn, thanh toán được; từ 10:00 ngày 8/12 nháp không còn trong danh sách, không mở,
    không thanh toán được; nhật ký ghi "hệ thống xóa nháp hết hạn" kèm người lập, lúc sửa cuối, tổng tiền.
11. **Khi** khách quay lại ngày 5/12 và thu ngân sửa nháp đó (vd đổi số lượng), **thì** hạn mới là 7 ngày
    tính từ lần sửa ngày 5/12; chỉ mở xem, in tạm tính thì hạn không đổi.
12. **Khi** xem danh sách nháp, **thì** mỗi nháp ghi "còn N ngày" (dưới 1 ngày: "còn N giờ", tô màu nhắc).
13. **Khi** chủ đổi thiết lập giữ nháp từ 7 thành 10 ngày, **thì** hạn của mọi nháp chưa thanh toán tính
    lại theo 10 ngày từ lần sửa gần nhất của từng nháp.

---

### Câu chuyện 11 - Màn hình bán hàng (Ưu tiên: P1)

Thu ngân bán cả ngày trên một màn hình: soạn nhiều nháp cùng lúc, tìm hàng nhanh bằng bàn phím hoặc chọn
theo nhóm cùng khách, chỉnh từng dòng (đơn vị, số lượng, giá, quy cách, ghi chú), thu tiền, in; mở lại
hóa đơn cũ, thu nợ, đổi trả mà không rời màn hình. Bố cục B, bản vẽ 5 (anh Dũng duyệt từng phần 20–
21/12/2026). Câu chuyện này dựng giao diện trên các chức năng ở câu chuyện 1 đến 10; luật tính tiền, quyền
không đổi.

**Vì sao ưu tiên này**: các trang tạm của đợt trước chỉ để kiểm; thu ngân cần màn hình này để bán thật.

**Kiểm độc lập**: trên trình duyệt (test `TestTrinhDuyet_…`), lập hai nháp song song, thêm hàng bằng ô tìm
và khung lọc, sửa giá, quy cách, đổi mẫu, thanh toán, in; mở hóa đơn cũ, thu nợ, đổi trả; chỉ dùng bàn
phím cho một đơn.

**Tiêu chí nghiệm thu**:

*Chứng từ, tab, dải bước*

1. **Khi** mở trang Bán hàng, **thì** thấy: thanh tab chứng từ; dải bước dưới tab; bên trái ô tìm hàng và
   các dòng hàng; bên phải ô "Khách và giao hàng", phần tiền, các nút. Chưa có nháp nào đang mở thì có
   sẵn một nháp trống.
2. **Khi** có nhiều chứng từ đang mở, **thì** mỗi cái một tab, có nhãn loại (Nháp xám, Hóa đơn xanh, Đổi
   trả vàng) và tên: nháp của khách lẻ "Nháp <số>" (có khách đứng tên thì tên khách, đặc tả #5), hóa
   đơn, phiếu đổi trả là mã (`BH…`, `TR…`); phiếu đổi trả chưa lưu "cho BH…". Các tab đang mở nhớ theo
   tài khoản trên máy đó (tải lại trang vẫn còn).
3. **Khi** bấm "＋ Nháp mới" (hoặc F2), **thì** có nháp trống ở tab mới, con trỏ ở ô tìm.
4. **Khi** đóng tab một nháp, **thì** nháp không mất: nằm trong "Nháp chờ (n) ▾"; danh sách này có mọi
   nháp chưa thanh toán của mọi thu ngân đang không mở ở máy này, mỗi nháp ghi số, người lập, lúc sửa,
   số dòng, ghi chú, tổng, "còn N ngày" (FR-075); bấm thì mở lại thành tab. Muốn bỏ hẳn: nút "Xóa nháp"
   (hỏi lại).
5. **Khi** đóng tab phiếu đổi trả chưa lưu có số trả hoặc hàng mới, **thì** hỏi "Bỏ phiếu đổi trả đang
   lập?"; đồng ý thì phiếu mất (chưa lưu), đơn gốc không đổi.
6. **Khi** sửa bất kỳ gì trên nháp, **thì** lưu ngay lên máy chủ, không có nút Lưu; dải bước ghi "✓ Nháp tự
   lưu lúc HH:MM". Lưu không được (mất mạng) thì báo đỏ, giữ nguyên chỗ đang gõ để lưu lại.
7. **Khi** nhìn dải bước, **thì** thấy chuỗi chứng từ: nháp "Nháp 1 (đang lập) → Hóa đơn khi thanh toán ·
   Đơn đặt (sau)"; hóa đơn "Nháp 1 ✓ → Hóa đơn BH… → Đổi trả TR…"; bấm mã nào thì mở chứng từ đó.
8. **Khi** thanh toán nháp, **thì** tab nháp thành tab hóa đơn ngay tại chỗ (cùng vị trí).
9. **Khi** gõ mã vào ô "Mở đơn" (hoặc F6 rồi gõ) và Enter, **thì** hóa đơn hoặc phiếu đổi trả đó mở thành
   tab (đã mở thì chuyển sang); không có mã thì báo.
10. **Khi** xem tab hóa đơn, **thì** chỉ xem: ô tìm mờ, dòng không sửa; cột phải ghi tiền, các khoản trả,
    phiếu thu, phiếu đổi trả, còn nợ; nút In hóa đơn, Thu nợ (khi còn nợ), Đổi trả, Hủy đơn (theo câu
    chuyện 7; đã có phiếu đổi trả thì mờ, rê chuột thấy lý do).
11. **Khi** bấm "Đổi trả" trên hóa đơn, **thì** mở tab phiếu đổi trả cho đơn đó: phần trên các dòng trả
    được (dòng đơn gốc và hàng mới của phiếu đổi trả trước) với đã bán, còn trả được, ô số trả có nút
    −/+ (không quá số còn trả được), tiền trả; phần dưới hàng mới thêm bằng ô tìm như nháp; cột phải tiền
    hàng trả, tiền hàng mới, chênh, khách trả thêm hoặc hoàn khách (trừ nợ trước), còn nợ đơn gốc sau
    phiếu, lý do; nút "Lưu phiếu đổi trả" (câu chuyện 6).
12. **Khi** bấm "↩ Đổi trả" trên thanh tab (hoặc F7), **thì** mở khung chọn hóa đơn: một ô tìm nhận mã đơn
    (`bh12`, `000012`) hoặc tên, mã hàng khách mang lại (gõ không dấu); nút lọc Hôm nay, 7 ngày (mặc
    định), 30 ngày, Tất cả; mỗi đơn ghi mã, lúc bán, các hàng (phần khớp được tô), tổng, còn nợ; đơn quá
    số ngày được trả ghi "quá N ngày: chỉ chủ"; đơn đã hủy mờ, không chọn được; ↑↓ Enter chọn thì mở tab
    đổi trả của đơn đó.

*Tìm, thêm hàng*

13. **Khi** gõ vào ô tìm (F3 về ô tìm), **thì** hiện tối đa 30 hàng khớp theo cách tìm của danh mục (không
    dấu, mã, mã vạch, thuộc tính), mỗi dòng: mã, tên, thuộc tính, giá lẻ, các đơn vị; ↑↓ chọn, Enter hoặc
    bấm thì thêm một dòng số lượng 1 đơn vị cơ bản, ô tìm trống lại để gõ tiếp; Esc đóng danh sách.
    Không khớp thì gợi ý gõ ít chữ hơn hoặc dùng "Lọc".
14. **Khi** thêm một hàng đã có trên nháp, **thì** thêm dòng mới (trường hợp biên: cùng hàng giữ hai dòng,
    vd hai kích thước cắt tôn) và báo "đã có ở dòng N".
15. **Khi** bấm "☰ Lọc", **thì** khung chọn hàng phủ vùng dòng hàng: bên trái cây nhóm hàng (tick nhóm lớn
    là chọn cả nhóm con) và các thuộc tính của nhóm đã chọn, ô lọc theo chữ; bên phải lưới ô hàng (tên, mã,
    thuộc tính, giá lẻ / đơn vị, chỗ ảnh), chia trang; bấm ô là thêm vào nháp, góc ô ghi số đã thêm;
    "Xong" hoặc Esc đóng. Dùng để chọn hàng cùng khách (vd lọc gạch, tấm ốp theo màu).

*Dòng hàng*

16. **Khi** xem một dòng nháp, **thì** thấy: số thứ tự; tên hàng; dưới tên mã và các thuộc tính (mỗi
    thuộc tính một nhãn xanh nhạt, giao-dien.md); quy cách nếu có (`● 3,3m × 8   ● 1,5m × 4`); ghi chú nếu có; một hàng nút mờ "📐 Quy
    cách · ⓘ Chi tiết · ✎ Ghi chú" (rõ khi rê chuột); các cột ĐVT (ô chọn, rê chuột thấy câu quy đổi), Số
    lượng (nút − và +), Giá bán (ô bấm được), Thành tiền; thùng rác ở cuối dòng để bỏ dòng.
17. **Khi** bấm − ở số lượng 1, **thì** số lượng không xuống 0, báo "muốn bỏ dòng thì bấm thùng rác". Gõ số
    lượng tay được (số lẻ dấu phẩy, tối đa 3 chữ số lẻ).
18. **Khi** đổi đơn vị của dòng, **thì** giá lẻ, giá bán theo đơn vị mới, giảm về 0; dòng có quy cách mà
    đơn vị mới tính khác kiểu (vd mét sang cây) thì bỏ quy cách, giữ số lượng, báo.
19. **Khi** bấm ô Giá bán, **thì** bật khung nhỏ dưới ô (giống KiotViet): Đơn giá (giá lẻ, chỉ xem), Giảm
    giá (ô số, chọn VND hoặc %), Giá bán (ô số). Sửa giảm thì giá bán tính lại; sửa giá bán thấp hơn đơn
    giá thì ô giảm tự điền theo kiểu đang chọn (VND: số tiền; %: phần trăm hai chữ số lẻ); cao hơn hoặc
    bằng thì ô giảm trống. Enter, Esc hoặc bấm ra ngoài thì đóng. Dưới ô giá bán ghi "giảm 2.000 · lẻ
    37.000", "giảm 10% · lẻ …" hoặc "cao hơn lẻ …"; hàng chưa có giá lẻ ghi "chưa có giá lẻ", ô giảm
    khóa. Giá dưới giá sàn theo câu chuyện 3.
20. **Khi** bấm "📐 Quy cách" của dòng bán theo mét, **thì** bật khung: bảng các đoạn (Dài m, Số tấm, = mét
    của đoạn), "+ Thêm đoạn", ✕ bỏ đoạn, ô "Gõ nhanh" nhận `3.3x8 1.5x4` (dấu cách ngăn đoạn, số lẻ
    chấm hoặc phẩy; đoạn sai giữ lại trong ô và báo), dòng tổng "Số lượng điền vào dòng: 32,4 mét (12
    tấm, 2 đoạn)"; nút Bỏ quy cách, Hủy, Xong (Enter). Xong thì số lượng dòng = tổng các đoạn, ô số lượng
    khóa thành "32,4 📐 theo QC" (bấm để sửa quy cách), quy cách hiện dưới tên. m²: Dài × Rộng × Số tấm;
    khối: Dài × Rộng × Cao; đơn vị khác: Quy cách (chữ) × Số lượng, không có gõ nhanh (tạm, "Còn để mở").
21. **Khi** bấm "Bỏ quy cách", **thì** dòng không còn quy cách, số lượng giữ nguyên và sửa tay được.
22. **Khi** dòng có quy cách thanh toán thành hóa đơn, **thì** hóa đơn giữ đúng các đoạn; hóa đơn, phiếu
    tạm tính, phiếu đổi trả in quy cách dưới tên hàng; mở hóa đơn, phiếu đổi trả thì thấy quy cách.
23. **Khi** bấm "ⓘ Chi tiết" hoặc bấm vào một thuộc tính dưới tên, **thì** khung chi tiết trượt từ phải,
    chiếm nửa phải màn hình, phần còn lại tối đi; bấm ra ngoài, ✕ hoặc Esc thì đóng. Khung có: tên, chỗ
    ảnh, giá bán, số lượng (−/+ hoặc "theo quy cách" kèm nút Sửa quy cách), mã, nhóm, thương hiệu, các
    đơn vị và câu quy đổi; nếu hàng có mẫu cùng loại (cùng họ hàng, đặc tả 001) thì mỗi thuộc tính là một
    hàng nút các giá trị của cả họ, giá trị đang dùng tô đậm.
24. **Khi** bấm một giá trị khác trong khung chi tiết (vd màu A803 thay 394), **thì** dòng đổi sang mẫu
    trong họ có giá trị đó và giống nhiều thuộc tính còn lại nhất; giữ số lượng, quy cách, ghi chú; giá lẻ,
    giá bán theo mẫu mới, giảm về 0; mẫu mới không có đơn vị đang bán thì về đơn vị cơ bản (khác kiểu thì
    bỏ quy cách, báo); về đơn vị cơ bản thì cũng báo (vd "3 cuộn" thành "3 mét", anh Dũng chốt 21/12/2026).
    Giá trị không có mẫu khớp đủ các thuộc tính còn lại thì nút viền đứt, rê chuột thấy
    "sẽ đổi sang mẫu gần nhất".
25. **Khi** bấm "✎ Ghi chú", **thì** hiện ô ghi chú dòng dưới tên (in dưới tên hàng); ghi chú trống thì ô
    ẩn lại khi mở lại nháp.

*Cột phải*

26. **Khi** xem ô "Khách và giao hàng", **thì** ô thu gọn ghi "Khách lẻ, tự lấy"; mở ra thấy các ô Khách,
    SĐT nhận, Địa chỉ giao, Cách giao, Hẹn giao, Xe (chọn theo biển số), Tài xế, Người soạn, Người phụ, Bảng giá đều mờ, nhãn
    "Chừa chỗ" (đặc tả #5; bảng giá theo khách: sau).
27. **Khi** xem phần tiền của nháp, **thì** theo thứ tự: Tổng tiền hàng (tổng số lượng); Giảm đơn (chọn đ
    hoặc %); các khoản thu khác (tên, số tiền, ✕) và link "+ Thu khác (phụ xe…)" (khoản mới tên mặc định
    "Phụ xe", mau-in.md); Làm tròn (khi khác 0); **Khách cần trả**; ba tab Tiền mặt / Chuyển khoản / Cả
    hai; ô tiền theo tab (Tiền mặt: "Tiền mặt khách đưa"; Chuyển khoản: ô chuyển khoản; Cả hai: cả hai);
    Tiền thối hoặc Còn nợ (bán nợ) khi có; khi chưa nhập tiền: link "Khách trả đủ <số>" (tab Chuyển khoản:
    "Chuyển đủ <số>") kèm chữ "· để trống là bán nợ".
28. **Khi** xem cuối cột phải của nháp, **thì** có nút Xóa nháp (viền đỏ), In tạm tính (F8), "Lưu đơn đặt"
    mờ (đặc tả #6), và nút lớn "Thanh toán <khách cần trả> (F9)"; nháp không có dòng thì Thanh toán mờ.

*Thanh công cụ, in, phím tắt*

29. **Khi** bấm "🖨 In" trên thanh tab, **thì** khung nhỏ có công tắc "Thanh toán xong tự mở hộp in hóa đơn"
    (nhớ theo máy, mặc định tắt), số liên và khổ giấy đang dùng (thiết lập cửa hàng, chỉ xem). Công tắc
    bật thì thanh toán xong mở trang in hóa đơn, hộp in của trình duyệt hiện sẵn.
30. **Khi** bấm "⌨" hoặc gõ `?` (không đang gõ trong ô), **thì** hiện bảng phím tắt; các phím chạy được: F2
    nháp mới, F3 về ô tìm, F6 ô mở đơn, F7 chọn hóa đơn đổi trả, F8 in tạm tính, F9 thanh toán, Alt+1…9
    sang tab thứ 1…9, Esc đóng khung đang mở, ↑↓ Enter chọn trong danh sách. F4 (chọn khách) ghi trong
    bảng là của đặc tả #5.
31. **Khi** thu ngân lập một đơn 3 dòng chỉ bằng bàn phím (F2, gõ tìm, Enter, Tab tới số lượng, gõ số, F3
    tìm tiếp, F9, gõ tiền khách đưa, Enter), **thì** đơn thanh toán được, không cần chuột. Ô tìm trống thì
    Tab tới ô số lượng của dòng vừa thêm.
32. **Khi** nhấn F9 mà ô tiền của tab trả tiền đang mở còn trống và con trỏ không ở ô đó, **thì** chưa thanh
    toán: con trỏ tới ô đó để gõ tiền; ô đã có tiền, hoặc con trỏ đã ở ô trống đó (nhấn F9 lần nữa), thì thanh
    toán ngay. Bán nợ = để trống, nhấn F9 hai lần (tránh lỡ tay bán nợ; anh Dũng chốt 23/12/2026).
33. **Khi** gõ vào ô "Ghi chú đơn" ở cột phải (dưới "Khách cần trả"), **thì** ghi chú lưu vào nháp như các ô
    khác (rời ô là lưu), in trên hóa đơn; ô không cho gõ quá 500 ký tự (anh Dũng chốt 23/12/2026). Ô ghi chú
    dòng (✎ Ghi chú) không cho gõ quá 250 ký tự.

---

### Trường hợp biên

- Số lượng 0 hoặc âm, giá bán âm, giảm nhiều hơn giá: không lưu được.
- Đơn không có dòng nào: không lưu được.
- Ghi chú dòng quá 250 ký tự, ghi chú đơn quá 500 ký tự (đếm ký tự, chữ có dấu tính 1): không lưu được (nháp,
  đơn, hàng mới của phiếu đổi trả), lời báo ghi giới hạn và số ký tự đang có; ô nhập không cho gõ quá.
- Cùng một hàng thêm hai lần với cùng đơn vị: giữ hai dòng (có thể khác ghi chú, vd hai kích thước
  cắt tôn).
- Số lượng lẻ: mọi đơn vị cho tối đa 3 chữ số lẻ (vd 1,824 m2), nhiều hơn thì không lưu được (sửa
  18/12/2026: danh mục không có thiết lập số chữ số lẻ theo đơn vị); thành tiền dòng làm tròn tới đồng
  (gần nhất), làm tròn trăm đồng chỉ ở tổng đơn.
- Tổng đơn sau làm tròn bằng 0 (vd toàn hàng tặng giá 0): lưu được nếu chủ lập; nhân viên lập thì
  theo luật giá sàn.
- Hàng bị xóa hoặc ngừng kinh doanh sau khi lập đơn: đơn vẫn xem, in, trả hàng được.
- Hàng đã có trên đơn bán hoặc phiếu đổi trả: không xóa được (FR-017 đặc tả 001), chỉ ngừng kinh doanh.
- Hai người cùng thu nợ một đơn cùng lúc: tổng thu không vượt số còn nợ.
- Đổi thiết lập làm tròn giữa lúc đang lập đơn: đơn dùng thiết lập lúc lưu.

## Yêu cầu *(bắt buộc)*

### Yêu cầu chức năng

**Giá**

- **FR-001**: Mỗi đơn vị bán của một hàng MUST có thể có một **giá lẻ** (số nguyên đồng, ≥ 0) và một
  **giá sàn** (số nguyên đồng, ≤ giá lẻ, để trống là không giới hạn).
- **FR-002**: Mỗi hàng MUST có dấu **"cho bán dưới giá sàn"** (mặc định tắt).
- **FR-003**: Công cụ chuyển file KiotViet MUST đưa cột "Giá bán" vào giá lẻ của đơn vị tương ứng; mẫu
  nhập, xuất danh mục MUST có giá lẻ, giá sàn, dấu bán dưới giá sàn; nhập lại file vừa xuất MUST báo 0
  thay đổi.
- **FR-004**: Chỉ chủ MUST sửa được giá lẻ, giá sàn, dấu bán dưới giá sàn; mỗi lần sửa MUST ghi nhật
  ký (ai, đơn vị nào, giá cũ, giá mới, lúc nào). Ngoại lệ (tiêu chí 1.7, 1.8): đổi đơn vị cơ bản, bỏ
  hoặc đổi tên đơn vị quy đổi là sửa danh mục; giá của đơn vị không còn bị xóa theo, có nhật ký.
- **FR-005**: Mỗi đơn MUST ghi bảng giá đã dùng. Đợt này chỉ có "Giá lẻ" (xem "Còn để mở").

**Đơn bán**

- **FR-010**: Tìm hàng để bán MUST dùng cách tìm của danh mục (đặc tả 001: không dấu, mã, mã vạch, mã
  cũ, thuộc tính) và chỉ ra hàng đang kinh doanh.
- **FR-011**: Mỗi dòng đơn MUST có: hàng, đơn vị (một trong các đơn vị của hàng), số lượng (số thập
  phân dương, tối đa 3 chữ số lẻ), giá lẻ lúc bán, giá bán, giảm (số tiền trên đơn giá hoặc phần trăm), thành tiền, ghi
  chú dòng. Giá bán tự điền bằng giá lẻ; thu ngân sửa giá bán trực tiếp hoặc qua giảm giá. Ghi chú dòng
  MUST tối đa **250 ký tự** (anh Dũng chốt 21/12/2026; KiotViet dài nhất 196), để dòng in không dài quá
  một trang (FR-055).
- **FR-012**: Thành tiền dòng = số lượng × giá bán, làm tròn tới đồng gần nhất.
- **FR-013**: Đơn MUST có: giảm theo đơn (số tiền hoặc phần trăm trên tổng tiền hàng), các khoản thu
  khác (tên khoản, số tiền; vd phụ xe; không dùng chữ "phí giao", "phí vận chuyển", xem
  docs/tai-lieu-chot/mau-in.md), ghi chú đơn (tối đa **500 ký tự**, chốt 21/12/2026; KiotViet dài nhất 54).
- **FR-014**: Khách cần trả = làm tròn (tổng tiền hàng − giảm đơn + thu khác) theo thiết lập làm tròn
  (mặc định: tới 1 đ, tức không làm tròn; sửa 21/12/2026). Phần làm tròn khác 0 MUST ghi trên
  đơn.
- **FR-015**: Mã đơn MUST theo dạng `BH` + 6 chữ số, tăng dần, không trùng, kể cả khi nhiều người lưu
  cùng lúc; đơn hủy giữ mã.
- **FR-016**: Đơn đã lưu MUST không sửa được (constitution IV); chỉ hủy, thu thêm, lập phiếu đổi trả.
- **FR-017**: Đơn MUST lưu tại thời điểm lập: mã hàng, tên hàng, tên đơn vị, hệ số quy đổi về đơn vị
  cơ bản, giá lẻ, giá sàn, giá bán (constitution IV; HH-08). Hệ số quy đổi để đặc tả #7 tính tồn từ
  đơn bán.
- **FR-018**: Đơn MUST ghi người bán (tài khoản lập), thời gian, khách = "Khách lẻ". Thiết kế MUST cho
  phép gắn khách, công trình, thông tin giao ở đặc tả #5 mà không đổi đơn cũ (constitution VI).
- **FR-019**: Không kiểm tồn khi bán (chưa có tồn; đặc tả #7).

**Đơn nháp** (câu chuyện 10)

- **FR-070**: Đơn nháp MUST lưu ở máy chủ, gồm đủ dữ liệu soạn đơn ở FR-011, FR-013 (dòng, giảm, thu
  khác, ghi chú); sửa được tới khi thanh toán hoặc xóa; không có mã chứng từ, không ghi nhật ký từng
  lần sửa (nháp không phải chứng từ).
- **FR-071**: Giá lẻ điền vào dòng nháp lúc thêm hàng; đổi giá lẻ sau đó không đổi nháp; hóa đơn ghi giá
  lẻ của nháp. Giá sàn không giữ trên nháp: lúc thanh toán đọc giá sàn hiện tại để kiểm và chép vào
  hóa đơn.
- **FR-072**: Phiếu tạm tính MUST in được từ nháp theo FR-050 (khổ theo thiết lập), ghi "PHIẾU TẠM TÍNH -
  CHƯA THANH TOÁN", không mã đơn, không QR, không phần thanh toán; ghi "Giá có hiệu lực đến <ngày giờ>"
  theo FR-075.
- **FR-073**: Thanh toán nháp MUST tạo hóa đơn theo FR-010 đến FR-029 trong một giao dịch, kiểm lại hàng
  còn kinh doanh và giá sàn hiện tại, rồi đánh dấu nháp đã thanh toán (gắn mã đơn); một nháp chỉ ra
  tối đa một hóa đơn.
- **FR-074**: Danh sách nháp chưa thanh toán: người lập, lúc lập, lúc sửa, tổng, thời gian còn lại tới hạn
  (FR-075). Người lập sửa, xóa nháp của mình; chủ sửa, xóa mọi nháp.
- **FR-075**: Nháp chưa thanh toán có hạn = lần sửa gần nhất + số ngày giữ nháp (thiết lập FR-030). Lần
  sửa = mọi thay đổi dữ liệu nháp ở FR-070; mở xem, in tạm tính không phải lần sửa. Hết hạn thì nháp MUST
  bị xóa như xóa tay (không mở, không sửa, không thanh toán được nữa) và nhật ký MUST ghi một dòng "hệ
  thống xóa nháp hết hạn" (người lập, lúc sửa cuối, tổng tiền). Đổi thiết lập thì hạn của mọi nháp chưa
  thanh toán tính lại theo giá trị mới.

**Giá sàn**

- **FR-020**: Giá bán thực của dòng = giá bán − (giảm đơn chia cho dòng theo tỷ lệ thành tiền) / số
  lượng. Dòng có giá bán thực dưới giá sàn là **bán dưới giá sàn**.
- **FR-021**: Đơn có dòng bán dưới giá sàn MUST chỉ lưu được khi: người lập là chủ, hoặc thiết lập
  "thu ngân được bán dưới giá sàn" bật, hoặc hàng có dấu "cho bán dưới giá sàn". Dòng đó MUST ghi
  "bán dưới giá sàn". Không lưu được thì lời báo MUST nêu từng dòng, giá bán thực, giá sàn.

**Thu tiền, bán nợ**

- **FR-025**: Lúc lưu đơn, khoản trả MUST gồm số tiền mặt và số tiền chuyển khoản (mỗi khoản ≥ 0);
  có cả hai là "hỗn hợp". Tiền chuyển khoản MUST không vượt số khách cần trả; tiền mặt dư MUST thành
  tiền thối; đã trả = min(tiền mặt + chuyển khoản, khách cần trả).
- **FR-026**: Còn nợ của đơn = khách cần trả − đã trả lúc bán − tổng phiếu thu + tổng (khách trả thêm −
  đã trả) của các phiếu đổi trả − tổng số hoàn đã trừ vào nợ (FR-042). Còn nợ > 0 là **đơn còn nợ** (bán
  nợ, TC-03 theo đơn).
- **FR-027**: Phiếu thu MUST gắn đúng một đơn, mã `TN` + 6 chữ số, hình thức tiền mặt hoặc chuyển khoản,
  số tiền ≤ còn nợ (kể cả khi nhiều người thu cùng lúc), ghi người thu, thời gian.
- **FR-028**: Danh sách đơn còn nợ MUST cho xem mã đơn, ngày, người bán, khách cần trả, đã trả, còn
  nợ, tổng còn nợ; lọc theo khoảng ngày. (Đổi 22/12/2026: là trang Đơn hàng với lọc Thanh toán = Còn
  nợ, không có trang, mục menu riêng; tổng còn nợ ở dòng tổng, tiêu chí 9.9.)
- **FR-029**: Nhân viên và chủ MUST lập đơn, thu tiền, lập phiếu thu được.

**Thiết lập**

- **FR-030**: Các thiết lập bán hàng, giá trị mặc định:
  - làm tròn khách cần trả: tới **1 đ** (không làm tròn; anh Dũng đổi từ 100 đ ngày 21/12/2026), **xuống**;
  - thu ngân được bán dưới giá sàn: **không**;
  - số ngày được trả hàng: **7**;
  - số ngày giữ nháp không ai sửa (rồi tự xóa, FR-075): **7**;
  - phí trả hàng: **0%**;
  - ai được trả hàng: **chỉ chủ** (hoặc: mọi tài khoản bán hàng);
  - khổ giấy in: **A4** (hoặc A5);
  - số liên khi in hóa đơn bán, phiếu đổi trả: **2** (1 đến 3; FR-053);
  - thông tin cửa hàng in trên phiếu: tên, địa chỉ, điện thoại;
  - tài khoản nhận chuyển khoản: ngân hàng, số tài khoản, tên tài khoản. Mặc định trống: chủ nhập một
    lần; chưa nhập thì hóa đơn không có QR (sửa 23/12/2026: số tài khoản không nằm trong code, để repo
    công khai được).
- **FR-031**: Chỉ chủ MUST đổi được thiết lập; mỗi lần đổi MUST ghi nhật ký (ai, thiết lập, giá trị cũ,
  giá trị mới, lúc nào). Đơn, phiếu MUST dùng thiết lập lúc lưu.

**Trả hàng, đổi hàng, hủy đơn**

- **FR-040**: Phiếu đổi trả MUST gắn đúng một đơn gốc, mã `TR` + 6 chữ số, lập vào ngày đổi; đơn gốc
  không đổi. Phiếu gồm dòng trả (dòng của đơn gốc hoặc hàng mới của phiếu đổi trả trước của cùng đơn
  gốc, số lượng ≤ số còn trả được của dòng đó) và dòng hàng mới (có thể không có). Phải có ít nhất một
  dòng trả. Phiếu không sửa, không hủy được.
- **FR-041**: Tiền trả mỗi dòng = số lượng trả × giá bán thực (FR-020); tổng không làm tròn (anh Dũng
  chốt 20/12/2026), nhưng tổng tiền hàng trả của mọi phiếu trên một đơn gốc MUST không vượt (khách cần
  trả − thu khác) của đơn gốc cộng tiền hàng mới của các phiếu; phần chặn ghi trên phiếu. Tiền trả =
  tiền hàng trả − phí trả hàng theo thiết lập; thu khác của đơn gốc không hoàn.
- **FR-042**: Dòng hàng mới tính như dòng đơn (FR-011 đến FR-013, FR-020, FR-021); phiếu không có giảm
  đơn, thu khác. Chênh = tiền hàng mới − tiền trả.
  - Chênh > 0: khách trả thêm = chênh làm tròn theo thiết lập làm tròn khách cần trả; trả tiền mặt,
    chuyển khoản như FR-025; phần chưa trả cộng vào còn nợ đơn gốc (FR-026).
  - Chênh ≤ 0: số hoàn = −chênh, không làm tròn; MUST trừ vào còn nợ đơn gốc trước, phần còn lại hoàn
    khách bằng tiền mặt hoặc chuyển khoản.
- **FR-043**: Ai được lập phiếu đổi trả theo thiết lập "ai được trả hàng"; dòng trả quá số ngày được trả
  (tính từ ngày bán của dòng) thì chỉ chủ trả được, MUST ghi lý do.
- **FR-044**: Chủ MUST hủy được đơn chưa có phiếu đổi trả, MUST ghi lý do. Đơn hủy giữ trong danh sách,
  trạng thái "Đã hủy", không tính nợ, không tính doanh số; tiền đã thu ghi là phải hoàn. Nhân viên không
  hủy được.

**In**

- **FR-050**: Hệ thống MUST in được hóa đơn bán và phiếu đổi trả theo mẫu mặc định (BH-12, phần mẫu mặc
  định; sửa mẫu là GĐ2), khổ theo thiết lập (A4, A5), có đủ trường ở câu chuyện 5 và 6.
- **FR-051**: Hóa đơn còn nợ MUST có mã QR theo chuẩn VietQR: ngân hàng, số tài khoản, tên tài khoản
  theo thiết lập, số tiền = còn nợ, nội dung = mã đơn (TC-02).
- **FR-052**: In lại MUST ghi "In lại"; số còn nợ và QR theo lúc in lại.
- **FR-053**: Hóa đơn bán và phiếu đổi trả MUST in theo số liên trong thiết lập (mặc định 2): mỗi liên một
  bộ trang đủ nội dung, ghi tên liên ("Liên 1: Lưu", "Liên 2: Giao khách", "Liên 3: Liên 3"), in theo bộ
  (hết liên 1 rồi liên 2). Phiếu tạm tính luôn 1 bản.
- **FR-054**: Hóa đơn bán và phiếu đổi trả MUST có câu xác nhận và hai ô ký (Người mua hàng, Người bán
  hàng) ở cuối, theo tiêu chí 5.6 và 6.16. Phiếu in chỉ dùng chữ đen trên nền trắng (không tô nền), để in
  được cả trên máy in kim về sau.
- **FR-055**: Phiếu nhiều trang MUST theo tiêu chí 5.7: không cắt dòng, lặp dòng tên cột, chân trang có mã
  phiếu, số trang, tên liên; khối cuối không bị tách.

**Xem đơn, nhật ký, quyền**

- **FR-060**: Tìm đơn theo mã đơn, khoảng ngày, người bán, trạng thái, mã hàng; mới nhất trước. (Mở
  rộng 22/12/2026: trang Đơn hàng theo tiêu chí 9.3–9.11 và bản vẽ 7.)
- **FR-061**: Mọi lần lưu đơn, phiếu thu, phiếu đổi trả, hủy đơn, sửa giá, đổi thiết lập MUST ghi nhật ký
  (QT-02).
- **FR-062**: Quyền kiểm ở máy chủ, không chỉ ẩn nút: nhân viên lập đơn, thu tiền, xem đơn; chủ thêm
  hủy đơn, sửa giá, đổi thiết lập, trả hàng (theo thiết lập), bán dưới giá sàn.
- **FR-063**: Hàng đã có trên đơn bán hoặc phiếu đổi trả MUST không xóa được (đặc tả 001 FR-017, câu
  chuyện 5 tiêu chí 5).


**Màn hình bán hàng** (câu chuyện 11; quy tắc nhìn ở docs/tai-lieu-chot/giao-dien.md "Màn hình bán hàng")

- **FR-080**: Trang Bán hàng MUST là một màn hình cho mọi chứng từ đang mở (nháp, hóa đơn, phiếu đổi trả),
  mỗi chứng từ một tab có nhãn loại; dải bước chỉ chuỗi chứng từ; cùng một vùng làm việc, chỉ khác phần
  sửa được và các nút theo loại chứng từ (tiêu chí 11.1–11.12). Chừa chỗ cho đơn đặt (đặc tả #6).
- **FR-081**: Mọi thay đổi trên nháp MUST lưu ngay lên máy chủ (FR-070); tab đang mở nhớ theo tài khoản
  trên máy; đóng tab không xóa nháp.
- **FR-082**: Ô tìm, khung lọc, khung chi tiết, khung giá, khung quy cách, khung chọn hóa đơn MUST làm theo
  tiêu chí 11.12–11.25; mọi khung đóng được bằng Esc.
- **FR-083**: Mỗi dòng (nháp, hóa đơn, hàng mới của phiếu đổi trả) MAY có **quy cách**: danh sách đoạn theo
  kiểu của đơn vị (mét: dài, số tấm; m²: dài, rộng, số tấm; khối: dài, rộng, cao; đơn vị khác: chữ, số
  lượng); có quy cách thì số lượng dòng MUST bằng tổng các đoạn (tối đa 3 chữ số lẻ). Quy cách lưu theo
  từng đoạn (không gộp thành chữ) để phiếu cắt GĐ2 (SX-01) dùng lại; chép từ nháp sang hóa đơn khi thanh
  toán; in dưới tên hàng. Mỗi dòng MUST tối đa **30 đoạn**; chữ quy cách (đơn vị khác) tối đa **100 ký
  tự** mỗi đoạn (anh Dũng chốt 21/12/2026, để dòng in không dài quá trang).
- **FR-084**: Đổi mẫu trong khung chi tiết MUST chỉ đổi sang hàng cùng họ, còn kinh doanh; giữ số lượng,
  quy cách, ghi chú theo tiêu chí 11.24; giá lẻ lấy lúc đổi (như thêm hàng mới, FR-071).
- **FR-085**: Phím tắt theo tiêu chí 11.30, không chiếm phím của trình duyệt (Ctrl+N, Ctrl+T, Ctrl+W, F5,
  F11).
- **FR-086**: "Tự mở hộp in sau thanh toán" MUST là lựa chọn của từng máy (lưu ở trình duyệt), không phải
  thiết lập cửa hàng; số liên, khổ giấy vẫn là thiết lập cửa hàng (FR-030).
- **FR-087**: Các trang tạm của đợt trước (lập nháp, xem đơn, trả hàng) MUST được thay bằng màn hình này;
  trang in giữ nguyên địa chỉ. Sửa 23/12/2026: xem đơn, phiếu thay bằng khung chi tiết trên trang Đơn hàng
  (tiêu chí 9.13); địa chỉ cũ `/drafts`, `/drafts/{id}` chuyển về `/sell` (mở tab nháp đó),
  `/sales/{id}` về khung chi tiết đơn đó, `/sales/{id}/return` về `/sell` mở tab đổi trả của đơn đó.
- **FR-088** (22/12/2026): Thanh menu MUST có **Bán hàng** (`/sell`), rồi **Đơn hàng** (`/sales`, link
  thẳng), rồi **Hàng hóa ▾**; nút ⚙ Thiết lập có thêm **Thiết lập bán hàng** (chỉ chủ). Lọc theo quyền như
  menu hiện có. Không có mục "Đơn còn nợ" riêng.

### Thực thể chính

- **Giá của đơn vị**: đơn vị của hàng, bảng giá (đợt này: Giá lẻ), giá, giá sàn.
- **Đơn bán**: mã, thời gian, người bán, khách (đợt này: khách lẻ), bảng giá, giảm đơn, thu khác, tổng
  tiền hàng, làm tròn, khách cần trả, đã trả (tiền mặt, chuyển khoản), tiền thối, ghi chú, trạng thái
  (hoàn thành, đã hủy), thiết lập lúc lưu (làm tròn).
- **Dòng đơn**: hàng, bản chụp mã, tên, đơn vị, hệ số quy đổi, số lượng, giá lẻ, giá sàn, giá bán,
  giảm, thành tiền, ghi chú, dấu bán dưới giá sàn.
- **Khoản thu khác**: tên khoản, số tiền.
- **Phiếu thu**: mã, đơn, hình thức, số tiền, người thu, thời gian.
- **Phiếu trả**: mã, đơn gốc, dòng trả, tiền trả, phí, cách hoàn (trừ nợ, tiền mặt, chuyển khoản, trừ
  vào đơn mới), lý do, người lập, thời gian.
- **Hủy đơn**: đơn, lý do, số tiền phải hoàn, người hủy, thời gian.
- **Thiết lập**: tên, giá trị, giá trị mặc định; nhật ký đổi.
- **Đoạn quy cách** (21/12/2026): thuộc một dòng (nháp, đơn bán, hàng mới của phiếu đổi trả); thứ tự,
  dài, rộng, cao (mét, tùy kiểu), số tấm hoặc số lượng, chữ (đơn vị không tính theo kích thước).
- **Đơn nháp**: người lập, lúc lập, lúc sửa, dòng (như dòng đơn), giảm đơn, thu khác, ghi chú, trạng
  thái (đang soạn, đã thanh toán kèm đơn bán, đã xóa). Báo giá (GĐ2) dựng trên đơn nháp: thêm mã, hạn
  giữ giá.

Chừa đường mở rộng (constitution VI): khách, công trình, người liên quan, thông tin giao (đặc tả #5)
gắn vào **Đơn bán**; giá thầu và bảng giá khác gắn vào **Giá của đơn vị** và **Đơn bán**; tồn kho
(đặc tả #7) tính từ **Dòng đơn**, **Phiếu trả** qua hệ số quy đổi; giá vốn (đặc tả #7) gắn vào **Dòng
đơn**; đơn đặt, giao nhiều đợt, cọc (đặc tả #6) dựa trên **Đơn bán**, **Phiếu thu**; sổ quỹ (đặc tả
#9) tổng hợp từ tiền mặt, chuyển khoản của **Đơn bán**, **Phiếu thu**, **Phiếu trả**, **Hủy đơn**.

## Tiêu chí thành công *(bắt buộc)*

### Kết quả đo được

- **SC-001**: Lập lại toàn bộ hóa đơn trong file mẫu có đủ mã hàng trong danh mục (hàng, đơn vị, số
  lượng, đơn giá, giảm dòng, thu khác, khách đã trả), với thiết lập làm tròn tới 1 đồng (tắt làm tròn,
  như KiotViet): tổng tiền hàng, thu khác, khách cần trả, còn nợ khớp file 100% (anh Dũng chốt
  20/12/2026: làm tròn chênh cả còn nợ ở đơn nợ không tròn trăm, nên kiểm với làm tròn tắt). Số hóa đơn
  không lập được (thiếu mã hàng, giá bán có số lẻ đồng) được đếm và báo.
- **SC-002**: Lưu một đơn 28 dòng mất dưới 1 giây (constitution VII).
- **SC-003**: Quét QR trên hóa đơn in bằng ứng dụng của ít nhất 2 ngân hàng ra đúng số tài khoản, số
  tiền, nội dung.
- **SC-004**: Không có cách nào (kể cả gửi thẳng yêu cầu) để nhân viên lưu đơn bán dưới giá sàn khi
  không được phép, sửa đơn đã lưu, hay thu vượt số còn nợ.
- **SC-005**: Tổng còn nợ trong danh sách đơn còn nợ luôn bằng tổng (khách cần trả − đã trả − phiếu thu
  + khách trả thêm chưa trả của phiếu đổi trả − số hoàn trừ nợ) của các đơn chưa hủy.
- **SC-006**: Một đơn 3 dòng lập và thanh toán được chỉ bằng bàn phím (tiêu chí 11.31); thêm một hàng bằng
  ô tìm (gõ 2–3 chữ, Enter) hiện trên dòng dưới 0,5 giây với danh mục mẫu 2.356 hàng.

## Giả định

- Đợt tính năng (18–20/12/2026) chưa có màn hình bán hàng, chỉ trang in và trang tạm để kiểm. Đợt giao
  diện (từ 20/12/2026) dựng màn hình ở câu chuyện 11 trên các chức năng đó.
- Hai loại tài khoản chủ và nhân viên của 0.1.0 thay cho chức vụ. Đặc tả #2 đổi sang quyền theo chức
  vụ; FR-062 khi đó thành các quyền tương ứng.
- Giảm theo dòng trên KiotViet là số tiền trên đơn giá (vd giảm 9.000 đ mỗi cây); đặc tả này giữ cách
  đó, thêm giảm theo phần trăm.
- Tiền trả hàng không làm tròn (sửa 20/12/2026; trước đó làm tròn cùng thiết lập như khách cần trả).
  Số lẻ đồng khi hoàn tiền mặt chỉ có khi đơn có giảm theo phần trăm hoặc giảm đơn chia tỷ lệ.
- Hóa đơn điện tử (BH-08) vẫn làm tay ở GĐ1.
- Tìm theo tên gọi tắt của nhân viên ("tôn 4 dem 5" = tôn dày 0,45 mm, "cát chấm 4"), đặc tả 001 để
  cho BH-01: dời sang đợt giao diện bán hàng, vì cần danh sách từ gọi tắt do anh Dũng cung cấp.
- Tìm cả phần dư (BH-01) là GĐ2 (phần dư chưa có).
- Đơn bán chưa trừ tồn; khi có tồn (đặc tả #7), tồn tính từ các đơn, phiếu đổi trả đã lưu (theo ngày phiếu), nên không phải
  sửa đơn cũ.
- Mã `BH` (đơn bán), `TN` (phiếu thu nợ), `TR` (phiếu đổi trả) chọn để không trùng mã KiotViet (`HD` hóa
  đơn, `TH` trả hàng…) sẽ nhập ở đặc tả #11.
