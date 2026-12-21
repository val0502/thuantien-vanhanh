# Đặc tả tính năng: Bán hàng tại quầy (phần tính năng, máy chủ)

**Nhánh**: `feat/ban-hang`

**Ngày tạo**: 2026-12-18

**Trạng thái**: Đã duyệt (anh Dũng, 18/12/2026); sửa 18/12/2026 khi duyệt kế hoạch

**Mã yêu cầu**: BH-01, BH-02, BH-07, BH-09, BH-12 (mẫu mặc định), TC-02, HH-05 (giá tay, phần giá lẻ),
HH-13 (docs/yeu-cau.md)

**Vị trí trong lộ trình**: đặc tả #4 trong docs/pham-vi.md, bản 0.2.0. Anh Dũng chốt 18/12/2026 làm
thẳng bán hàng, chưa làm đặc tả #2 (phân quyền) và #3 (bảng giá); phần giá tối thiểu mà bán hàng cần
(giá lẻ, giá sàn) làm luôn ở đây.

**Đầu vào**: "Bán hàng tại quầy, phần tính năng và máy chủ; giao diện làm ở đợt riêng sau." Các câu
trả lời của anh Dũng ngày 18/12/2026 ghi ở mục "Quyết định của anh Dũng" bên dưới.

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
- **Làm tròn xuống tới 100 đồng**: phần lẻ vài trăm đồng bớt cho khách. Là thiết lập.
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
- **Sửa đơn chưa giao** (ghi 20/12/2026): anh Dũng nói hàng chưa cắt, chưa trả tiền thì sửa đơn. Đơn bán
  ở đây đã giao ngay nên không sửa (SC-004); đơn chưa giao thuộc đặc tả #6 (đơn hàng), hỏi lại khi tới.

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

Đợt này chưa có màn hình bán hàng. "Thu ngân lập đơn" trong các tiêu chí nghĩa là gửi yêu cầu lập đơn
tới máy chủ (qua test, hoặc qua trang tạm đủ để kiểm); kết quả kiểm trên dữ liệu đã lưu và trang in.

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
   đủ hàng tốt để tránh khiếu nại về sau).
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

1. **Khi** tìm theo mã đơn, khoảng ngày, người bán, trạng thái (hoàn thành, đã hủy, còn nợ), hoặc mã
   hàng có trong đơn, **thì** ra đúng các đơn đó, mới nhất trước.
2. **Khi** xem một đơn, **thì** thấy đủ dòng, các khoản trả, các phiếu thu, phiếu đổi trả, trạng thái,
   nhật ký.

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

### Trường hợp biên

- Số lượng 0 hoặc âm, giá bán âm, giảm nhiều hơn giá: không lưu được.
- Đơn không có dòng nào: không lưu được.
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
  chú dòng. Giá bán tự điền bằng giá lẻ; thu ngân sửa giá bán trực tiếp hoặc qua giảm giá.
- **FR-012**: Thành tiền dòng = số lượng × giá bán, làm tròn tới đồng gần nhất.
- **FR-013**: Đơn MUST có: giảm theo đơn (số tiền hoặc phần trăm trên tổng tiền hàng), các khoản thu
  khác (tên khoản, số tiền; vd phụ xe; không dùng chữ "phí giao", "phí vận chuyển", xem
  docs/tai-lieu-chot/mau-in.md), ghi chú đơn.
- **FR-014**: Khách cần trả = làm tròn (tổng tiền hàng − giảm đơn + thu khác) theo thiết lập làm tròn
  (mặc định: xuống tới 100 đ). Phần làm tròn MUST ghi trên đơn.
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
  nợ, tổng còn nợ; lọc theo khoảng ngày.
- **FR-029**: Nhân viên và chủ MUST lập đơn, thu tiền, lập phiếu thu được.

**Thiết lập**

- **FR-030**: Các thiết lập bán hàng, giá trị mặc định:
  - làm tròn khách cần trả: tới **100 đ**, **xuống**;
  - thu ngân được bán dưới giá sàn: **không**;
  - số ngày được trả hàng: **7**;
  - số ngày giữ nháp không ai sửa (rồi tự xóa, FR-075): **7**;
  - phí trả hàng: **0%**;
  - ai được trả hàng: **chỉ chủ** (hoặc: mọi tài khoản bán hàng);
  - khổ giấy in: **A4** (hoặc A5);
  - số liên khi in hóa đơn bán, phiếu đổi trả: **2** (1 đến 3; FR-053);
  - thông tin cửa hàng in trên phiếu: tên, địa chỉ, điện thoại;
  - tài khoản nhận chuyển khoản: ngân hàng, số tài khoản, tên tài khoản (mặc định tài khoản Sacombank
    ghi ở TC-04).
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

- **FR-060**: Tìm đơn theo mã đơn, khoảng ngày, người bán, trạng thái, mã hàng; mới nhất trước.
- **FR-061**: Mọi lần lưu đơn, phiếu thu, phiếu đổi trả, hủy đơn, sửa giá, đổi thiết lập MUST ghi nhật ký
  (QT-02).
- **FR-062**: Quyền kiểm ở máy chủ, không chỉ ẩn nút: nhân viên lập đơn, thu tiền, xem đơn; chủ thêm
  hủy đơn, sửa giá, đổi thiết lập, trả hàng (theo thiết lập), bán dưới giá sàn.
- **FR-063**: Hàng đã có trên đơn bán hoặc phiếu đổi trả MUST không xóa được (đặc tả 001 FR-017, câu
  chuyện 5 tiêu chí 5).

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

## Giả định

- Đợt này chưa có màn hình bán hàng. Đợt giao diện (riêng, sau) dựng màn hình trên các chức năng ở
  đây; đợt này chỉ có trang in và trang tạm đủ để kiểm.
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
