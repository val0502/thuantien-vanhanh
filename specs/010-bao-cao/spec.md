# Đặc tả tính năng: Báo cáo, trang chính, xuất Excel

**Nhánh**: `feat/bao-cao` (tách từ `feat/so-quy`, vì báo cáo đọc sổ quỹ, công nợ của 009)

**Ngày tạo**: 2026-12-28

**Trạng thái**: Anh Dũng duyệt 28/12/2026 ("duyệt đặc tả, bắt đầu làm đi"), gồm T1–T13. Bản vẽ duyệt cùng ngày.

**Mã yêu cầu**: QT-03 (báo cáo bán hàng, lãi gộp), QT-05 (phần xuất Excel mọi danh sách; sao lưu tự động dời
sang giai đoạn sau). Bản 0.11.0.

**Bản vẽ**: docs/tai-lieu-chot/giao-dien/ban-ve-17-bao-cao.html (tab Quy tắc là luật).

**Câu trả lời của anh**: docs/yeu-cau.md, mục "Đặc tả 010: báo cáo, sao lưu, xuất Excel".

## Cách làm hiện tại (tới 0.10.0)

Không có báo cáo. Muốn biết doanh thu, lãi phải xuất tay rồi tính ngoài. Trang chính sau đăng nhập là danh sách
đường dẫn tạm (Hàng hóa, Xuất danh mục, Đơn nháp…). Chỉ danh mục hàng hóa xuất được Excel. Đơn bán đã lưu giá vốn
bình quân lúc bán trên từng dòng (từ 0.7.0); sổ quỹ, phiếu chi theo loại, công nợ có từ 0.10.0.

## Quyết định của anh Dũng (28/12/2026)

1. Báo cáo xem theo thầu, theo khách, theo món hàng, theo thời gian; mỗi kiểu một công thức.
2. Có ô lọc, ô chọn; đổi thì báo cáo đang hiện tự tính lại; có biểu đồ, biểu đồ cũng đổi theo.
3. Báo cáo hay xem: lợi nhuận (tên cũ "lời lỗ"; có cả doanh thu), chi phí và các loại chi phí, sổ quỹ, công nợ.
4. Ai xem: chủ và quản lý.
5. Số liệu tính sẵn trong cơ sở dữ liệu; máy chủ chỉ lấy ra, trình bày (lúc xem, lúc xuất).
6. Xem theo khách, thầu: có ô tìm để xem từng người.
7. Bấm một dòng (vd món hàng): dòng sáng lên, biểu đồ chỉ hiện cái đó; bấm thêm cái khác thì thêm vào, cái cũ còn;
   bấm lại lần nữa mới bỏ.
8. Trang chính sau đăng nhập hiện các số quan trọng nhất (anh để Claude chọn); người không có quyền thấy cái khác
   hoặc vào thẳng trang khác (thu ngân: Bán hàng; soạn hàng: Chờ giao).
9. Mọi danh sách có nút "Xuất Excel", xuất đúng các dòng đang lọc.
10. Sao lưu tự động: để giai đoạn sau.

## Quyết định tự chọn (anh Dũng duyệt 28/12/2026)

- T1. Quyền mới "Xem báo cáo" cho Giám đốc, Quản lý (mục Báo cáo, trang chính đầy đủ). Ô quỹ trên trang chính cần
  thêm quyền "Quản lý quỹ"; ô công nợ cần "Xem công nợ" (quyền đã có từ 009). Ai có quyền riêng khác chức vụ thì
  theo quyền riêng.
- T2. Ngày tính theo giờ Việt Nam; tuần bắt đầu thứ hai; khoảng ngày mặc định là tháng này (từ ngày 1 tới hôm nay).
- T3. Doanh thu là tiền hàng: đơn bán đã lưu, chưa hủy, trừ giảm giá; đơn đặt tính lúc lập hóa đơn phần giao (tiền
  trả trước không phải doanh thu). Thu khác trên đơn (phụ xe, cắt…) không vào doanh thu hàng; là dòng riêng "Thu khác
  trên đơn", cộng vào lợi nhuận.
- T4. Hàng khách trả lại: trừ doanh thu và giá vốn vào ngày phiếu đổi trả, tính cho khách, thầu, người bán, món của
  đơn gốc. Hủy đơn: đơn biến khỏi báo cáo (cả ngày cũ), vì đơn hủy không tính.
- T5. Dòng bán chưa có giá vốn: doanh thu vẫn tính; dòng đó không vào giá vốn, lãi gộp, % lãi; báo cáo hiện
  "n dòng chưa có giá vốn, doanh thu X" bấm ra danh sách. Không coi là lãi 100%.
- T6. Theo khách: khách lẻ (không có mã) gộp một dòng "Khách lẻ". Theo thầu: đơn không có thầu gộp "(không thầu)".
  Theo người bán: người lập đơn. Theo món: hàng gốc (biến thể là món riêng), số lượng quy về đơn vị cơ bản.
- T7. Lợi nhuận = lãi gộp − chi phí + thu khác (phiếu thu khác) + thu khác trên đơn. Chi phí = phiếu chi chưa hủy,
  trừ loại "Trả nhà cung cấp", "Tiền xe nhập" (đã vào giá vốn); chuyển quỹ không tính. Khi đang lọc theo khách, thầu,
  nhóm, món hoặc người bán: chỉ tới lãi gộp, ô chi phí, thu khác, lợi nhuận hiện "—" và có dòng giải thích.
- T8. Chọn dòng để so: tối đa 8 (8 màu phân biệt được, kể cả người mù màu); màu theo thứ tự chọn, giữ màu tới khi bỏ;
  đổi "Xem theo" thì bỏ chọn hết; đổi ô lọc thì giữ chọn. Không chọn gì: biểu đồ hiện 10 cái cao nhất.
- T9. Ô lọc nằm trên đường dẫn (mở lại, gửi nhau thấy đúng báo cáo đó).
- T10. Trang chính (người có "Xem báo cáo"): doanh thu (so cùng thứ tuần trước, hoặc cùng kỳ tháng trước), lãi gộp,
  số đơn, tiền các quỹ, khách nợ (kèm quá 90 ngày), nợ nhà cung cấp; biểu đồ doanh thu, lãi gộp 14 ngày; 5 hàng bán
  chạy; "Việc cần để ý": đơn chờ giao hôm nay và chưa xếp xe, đơn đặt hẹn giao ngày mai, hôm qua chưa chốt quỹ, hàng
  âm kho, phiếu kiểm chờ duyệt, khách nợ quá 90 ngày. Chỉ hiện việc đang có và người đó có quyền làm.
- T11. Vào đâu sau đăng nhập: có "Xem báo cáo" → Trang chính; không có mà có "Bán hàng" → màn Bán hàng; không có hai
  quyền đó mà có "Xem hàng hóa" → Chờ giao, chỉ xem (chốt 28/12/2026, câu chuyện 1.7); còn lại → Trang chính rút gọn. Bấm logo về Trang chính; người không có "Xem báo cáo" thấy bản rút gọn: đơn mình bán hôm nay, tiền mình thu
  (tiền mặt, chuyển khoản), két theo sổ (nếu có quyền "Lập phiếu thu chi"), việc của mình (nháp dở, đơn chờ giao,
  chốt quỹ). Không có lãi, không có công nợ tổng.
- T12. Xuất Excel: file .xlsx, tên `<tên-trang>-<yyyy-mm-dd>.xlsx`; xuất mọi dòng khớp lọc (không chỉ trang đang
  xem), cột như đang hiện, số là số, ngày là ngày; tối đa 50.000 dòng (quá thì báo, bảo lọc hẹp lại). Ai xem được
  danh sách thì xuất được; cột người đó không được xem (giá vốn, thông tin riêng nhân viên) không có trong file.
- T13. Tính sẵn: mỗi lần lưu, hủy, đổi trả chứng từ thì bảng tổng hợp theo ngày × món × khách × thầu × người bán cập
  nhật trong cùng lần lưu. Có lệnh tính lại toàn bộ từ chứng từ gốc và báo chỗ lệch (để đối chiếu sau khi chuyển dữ
  liệu cũ ở đặc tả 11).

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

### Câu chuyện 1 - Trang chính sau đăng nhập (Ưu tiên: P1)

Chủ đăng nhập thấy ngay hôm nay bán bao nhiêu, lãi bao nhiêu, tiền còn bao nhiêu, việc gì cần xử lý. Thu ngân, thủ
kho vào thẳng trang làm việc của mình.

**Kiểm độc lập**: đăng nhập ba tài khoản (chủ, thu ngân, thủ kho) trên cùng dữ liệu; mỗi người vào đúng trang, chủ
thấy đủ số, thu ngân không thấy lãi.

**Tiêu chí nghiệm thu**:

1. **Cho** hôm nay có 3 đơn bán (tiền hàng 1.000.000, 2.000.000, 500.000; giá vốn 800.000, 1.500.000, 400.000) và
   1 đơn đã hủy 9.000.000, **khi** chủ mở Trang chính "Hôm nay", **thì** doanh thu 3.500.000, lãi gộp 800.000
   (22,9%), số đơn 3.
2. **Cho** cùng thứ tuần trước doanh thu 2.800.000, **khi** xem, **thì** doanh thu có "▲ 25%".
3. **Cho** "Tháng này", **thì** số tính từ ngày 1 tới hôm nay, so cùng kỳ tháng trước, có "Lợi nhuận tạm tính"
   (lãi gộp − chi phí đã ghi + thu khác).
4. **Cho** 2 đơn chờ giao hôm nay (1 chưa xếp xe), hôm qua chưa chốt quỹ, 1 hàng tồn −3, **khi** xem, **thì** "Việc
   cần để ý" có đủ 3 dòng, mỗi dòng mở đúng trang; việc không có thì không hiện dòng.
5. **Cho** quản lý bị bỏ quyền "Quản lý quỹ", **thì** trang chính không có ô tiền các quỹ, không có dòng chốt quỹ.
6. **Cho** thu ngân đăng nhập, **thì** vào màn Bán hàng; bấm logo thấy bản rút gọn: đơn mình bán hôm nay, tiền mình
   thu; không có chữ "lãi", không có công nợ tổng. Mở thẳng /reports → bị chặn.
7. **Cho** thủ kho (không có quyền Bán hàng, Xem báo cáo) đăng nhập, **thì** vào Chờ giao.
   *Anh Dũng chốt 28/12/2026 (cách b)*: người có quyền "Xem hàng hóa" mà không có "Bán hàng" mở được Chờ giao, **chỉ
   xem**: thấy mọi thẻ, bấm mở đơn xem được, xuất Excel được; không thấy nút gán xe, tài xế, giao xong, chia chuyến,
   sửa (máy chủ cũng chặn các lệnh đó). Menu có mục Chờ giao. Sau đăng nhập: có Xem báo cáo → Trang chính; có Bán hàng
   → màn bán hàng; có Xem hàng hóa → Chờ giao; còn lại → Trang chính rút gọn. Thủ kho cần tự bấm "đã soạn" thì làm
   đặc tả sau.

---

### Câu chuyện 2 - Báo cáo Lợi nhuận (Ưu tiên: P1)

Chủ xem doanh thu, giá vốn, lãi gộp, chi phí, lợi nhuận theo tháng, tuần, ngày; lọc theo khách, thầu, nhóm, món,
người bán.

**Kiểm độc lập**: dữ liệu hai tháng có đơn, đổi trả, phiếu chi, phiếu thu khác; số trên báo cáo khớp tính tay.

**Tiêu chí nghiệm thu**:

1. **Cho** tháng 11 doanh thu 10.000.000, giá vốn 8.000.000, phiếu chi xăng 300.000, lương 1.000.000, trả nhà cung
   cấp 5.000.000, phiếu thu khác 100.000, thu khác trên đơn 50.000, **khi** xem "Gộp theo tháng", **thì** dòng tháng 11:
   lãi gộp 2.000.000 (20,0%), chi phí 1.300.000, lợi nhuận 850.000.
2. **Cho** đơn tháng 11 bán 2 tấm (doanh thu 400.000, giá vốn 300.000), khách trả 1 tấm ngày 3/12, **thì** tháng 12
   có doanh thu −200.000, giá vốn −150.000 cho món, khách, người bán của đơn gốc; tháng 11 không đổi.
3. **Cho** một đơn tháng 11 bị hủy ngày 2/12, **thì** đơn đó không còn trong tháng 11.
4. **Cho** lọc khách KH000112, **thì** chỉ còn doanh thu, giá vốn, lãi gộp của khách đó; ô chi phí, lợi nhuận "—"; có
   dòng giải thích.
5. **Cho** một dòng bán chưa có giá vốn (doanh thu 120.000), **thì** doanh thu có 120.000 nhưng giá vốn, lãi gộp
   không tính dòng đó; có cảnh báo "1 dòng chưa có giá vốn, doanh thu 120.000".
6. **Cho** đổi "Gộp theo" sang tuần, **thì** bảng, biểu đồ, số tổng đổi ngay, không cần bấm nút; đường dẫn có lọc.
7. Biểu đồ: hai cột mỗi kỳ (doanh thu; lợi nhuận, hoặc lãi gộp khi đang lọc), có chú thích; rê chuột hiện số.

---

### Câu chuyện 3 - Bán hàng theo khách, thầu, món, nhóm, người bán, thời gian (Ưu tiên: P1)

Chủ xem ai mua nhiều, thầu nào dẫn nhiều khách, món nào lãi; tìm một khách, thầu để xem riêng; chọn vài món để so
theo thời gian.

**Kiểm độc lập**: 3 khách, 2 thầu, 4 món; chọn 2 món thì biểu đồ chỉ có 2 đường đúng số từng tháng.

**Tiêu chí nghiệm thu**:

1. **Cho** "Xem theo: Khách", số đo "Doanh thu", **thì** bảng mỗi khách một dòng (số đơn, doanh thu, giá vốn, lãi gộp,
   % lãi), sắp doanh thu giảm dần; khách lẻ gộp "Khách lẻ"; dòng Cộng bằng báo cáo Lợi nhuận cùng lọc.
2. **Cho** "Xem theo: Thầu", **thì** mỗi thầu một dòng gồm đơn có thầu đó dẫn; đơn không thầu là "(không thầu)".
3. **Cho** gõ "kh000112" hoặc tên khách không dấu vào ô tìm, **thì** bảng chỉ còn khách khớp; dòng Cộng vẫn là của mọi
   khách; không khớp thì báo "Không có khách nào khớp".
4. **Cho** chưa chọn dòng nào, **thì** biểu đồ thanh ngang 10 cái cao nhất theo số đo.
5. **Cho** bấm dòng "Sắt hộp 20x40", **thì** dòng sáng lên, biểu đồ đổi sang đường theo thời gian chỉ có món đó; bấm
   thêm "Tấm ốp nano" thì có 2 đường, món cũ giữ màu; bấm lại "Sắt hộp 20x40" thì còn 1 đường.
6. **Cho** đã chọn 8 dòng, bấm dòng thứ 9, **thì** báo "Chọn tối đa 8", không thêm.
7. **Cho** đổi "Xem theo" sang Thầu, **thì** bỏ chọn hết, ô tìm trống. Đổi ô lọc ngày thì giữ dòng đang chọn.
8. **Cho** "Xem theo: Thời gian", **thì** không có ô tìm, không chọn dòng; biểu đồ cột theo kỳ.

---

### Câu chuyện 4 - Báo cáo Chi phí (Ưu tiên: P2)

Chủ xem tiền chi theo loại trong khoảng ngày.

**Tiêu chí nghiệm thu**:

1. **Cho** tháng này phiếu chi lương 2 phiếu 76.000.000, xăng 12 phiếu 8.400.000, 1 phiếu xăng đã hủy, 1 phiếu trả nhà
   cung cấp, **thì** bảng: Lương 76.000.000, Xăng 8.400.000 (không tính phiếu hủy, không có trả nhà cung cấp); tỷ lệ
   từng loại; ô "Chi phí so doanh thu".
2. Biểu đồ thanh ngang theo loại, nhiều tiền nhất trên cùng. Bấm một loại mở danh sách phiếu chi loại đó trong khoảng
   ngày.
3. Ô lọc khách, thầu, món không áp cho chi phí; có dòng ghi rõ.

---

### Câu chuyện 5 - Báo cáo Sổ quỹ, Công nợ (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. Sổ quỹ: chọn quỹ (hoặc tất cả), khoảng ngày; biểu đồ thu, chi mỗi ngày (hai cột, có chú thích) và tồn cuối ngày;
   số khớp trang Sổ quỹ cùng ngày. "Tất cả các quỹ" không tính chuyển quỹ là thu, chi. Bấm một cột mở sổ quỹ ngày đó.
2. Công nợ: tiền nợ theo tuổi 0–30, 31–60, 61–90, trên 90 ngày (khách tính từ ngày đơn, nhà cung cấp từ ngày phiếu
   nhập); xem theo Khách, theo Thầu dẫn khách, theo Nhà cung cấp; tổng khớp trang Công nợ. Nợ quá 90 ngày có nhãn
   "quá 90 ngày".

---

### Câu chuyện 6 - Xuất Excel mọi danh sách (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. **Cho** danh sách Đơn bán lọc "tháng 12, người bán A" có 230 đơn (trang hiện 50), **khi** bấm "Xuất Excel", **thì**
   tải file `don-ban-<ngày>.xlsx` có đúng 230 dòng, cột như đang hiện; cột tiền là số cộng được.
2. **Cho** thu ngân xuất danh sách hàng, **thì** file không có cột giá vốn (thu ngân không được xem giá vốn).
3. **Cho** báo cáo đang lọc, **thì** "Xuất Excel" ra bảng đang hiện kèm dòng ghi khoảng ngày, các ô lọc.
4. **Cho** lọc ra quá 50.000 dòng, **thì** báo "Quá 50.000 dòng, lọc hẹp lại rồi xuất", không tải.
5. Danh sách có nút: hàng hóa, khách hàng, thầu, đơn bán, đơn đặt, chờ giao, phiếu nhập, nhà cung cấp, kiểm kho,
   sổ quỹ, công nợ, nhân sự, các báo cáo.

   **Anh Dũng chốt 28/12/2026: trang Hàng hóa chỉ một nút "Xuất Excel"**, ra bảng đang xem và nhập lại được (thay
   cách xuất đủ cột mẫu của 0.1.0; đổi đặc tả 001 câu chuyện 2, ghi ở đó). Muốn biết có những cột nào để thêm vào sửa
   thì tải file mẫu ở khung Nhập file (giữ nguyên).
   - Không chọn hàng: mọi hàng khớp lọc và ô tìm; có chọn: đúng các hàng đã chọn (như 001 đợt C).
   - Luôn có 4 cột bắt buộc của mẫu ở đầu, dù đang tắt trên trang: Mã hàng, Tên hàng, Nhóm hàng, Đơn vị cơ bản.
   - Cột đang hiện mà mẫu có thì mang đúng tên cột mẫu và cách ghi của mẫu (Thương hiệu, Mã vạch, Mã cũ, Thuộc
     tính, Trọng lượng (kg); Trạng thái → "Đang kinh doanh"). Cột mẫu không có là **cột chỉ xem**, xếp sau cùng:
     Tồn, Giá vốn (bỏ khi thiếu quyền), Đang đặt, Kiểm lần cuối, Ngày thêm, Nhãn. Cột Ảnh không xuất.
   - Cột Đơn vị đang hiện: mỗi đơn vị quy đổi thêm một dòng cùng Mã hàng như mẫu (Đơn vị, Đơn vị lớn, N, Mã vạch
     đơn vị, Mã cũ đơn vị); cột Đơn vị tắt: mỗi hàng một dòng.
   - Trên 50.000 dòng: báo như T12, không tải. Tên file theo T12: `hang-hoa-<yyyy-mm-dd>.xlsx` (trước:
     `DanhMucHangHoa_<ngày-giờ>.xlsx`).

### Trường hợp biên

- Khoảng ngày không có đơn: bảng "Chưa có số liệu", biểu đồ trống, số tổng 0, không lỗi.
- Đến ngày trước từ ngày: báo, giữ khoảng cũ.
- Khách, thầu đã thôi dùng vẫn hiện trong báo cáo các ngày có đơn.
- Món đổi tên: báo cáo dùng tên hiện tại.
- Lợi nhuận âm: số đỏ, cột dưới trục 0.
- Doanh thu 0 mà có trả lại: % lãi hiện "—", không chia cho 0.
- Đơn sửa (hủy và lập đơn thay, giữ ngày cũ): đơn mới tính vào ngày bán cũ.
- Hai người cùng lưu đơn lúc chủ đang xem: lần đổi lọc sau thấy số mới.

## Yêu cầu *(bắt buộc)*

- FR-1001: Mục "Báo cáo" (quyền "Xem báo cáo") có 5 báo cáo: Lợi nhuận, Bán hàng theo…, Chi phí, Sổ quỹ, Công nợ.
- FR-1002: Công thức doanh thu, giá vốn, lãi gộp, chi phí, thu khác, lợi nhuận theo tab Quy tắc bản vẽ 17 và T3–T7.
- FR-1003: Ô lọc chung: từ ngày, đến ngày, gộp theo (tháng, tuần, ngày), khách, thầu, nhóm hàng, món, người bán; đổi
  ô nào thì số tổng, biểu đồ, bảng tính lại ngay; lọc nằm trên đường dẫn.
- FR-1004: Bán hàng theo…: ô tìm (mã, tên, số điện thoại, không phân biệt dấu) khi xem theo khách, thầu, món, nhóm,
  người bán; chọn dòng để so theo T8.
- FR-1005: Biểu đồ đổi theo lọc và dòng đang chọn; rê chuột hiện số; có chú thích khi có từ 2 loại số trở lên.
- FR-1006: Trang chính theo T10; trang vào sau đăng nhập và bản rút gọn theo T11.
- FR-1007: Số liệu bán hàng tính sẵn theo T13; báo cáo đọc từ đó; lệnh tính lại báo lệch.
- FR-1008: Mọi danh sách có "Xuất Excel" theo T12; báo cáo xuất kèm dòng ghi lọc.
- FR-1009: Kiểm quyền ở máy chủ cho mọi trang báo cáo, trang chính, mọi đường xuất; thiếu quyền → chặn (như 007).
- FR-1010: Bỏ trang chính tạm (danh sách đường dẫn).
- FR-1011: Trang Hàng hóa một nút "Xuất Excel" ra bảng đang xem, nhập lại được (câu chuyện 6, ghi chú chốt 28/12/2026);
  nhập file thiếu cột không bắt buộc thì giữ nguyên trường đó, cột chỉ xem bỏ qua (đặc tả 001 câu chuyện 2, mục đổi).
- FR-1012: Người có "Xem hàng hóa" không có "Bán hàng" xem được Chờ giao, không thao tác (câu chuyện 1.7).

### Thực thể

- **Bảng tổng hợp bán hàng**: ngày, món, khách (trống = khách lẻ), thầu (trống = không thầu), người bán; số lượng,
  doanh thu, giá vốn, doanh thu chưa có giá vốn, số dòng chưa có giá vốn, số đơn.
- Đọc lại (không thêm): đơn bán, dòng bán, thu khác trên đơn, đổi trả, hóa đơn phần giao của đơn đặt, phiếu chi theo
  loại, phiếu thu khác, sổ quỹ, công nợ (009), tồn kho, chờ giao, phiếu kiểm.

## API và MCP *(bắt buộc, QT-09)*

- Agent được đọc: mọi báo cáo (Lợi nhuận, Bán hàng theo…, Chi phí, Sổ quỹ, Công nợ) với cùng ô lọc, số trang chính,
  "Việc cần để ý"; chỉ khi tài khoản của agent có quyền "Xem báo cáo".
- Agent được xuất Excel như người (theo quyền); không có việc nào phải chờ duyệt vì chỉ đọc.
- Agent không được: chạy lệnh tính lại số liệu tính sẵn.
- Chưa làm trong 0.11.0 (API chung làm sau); đường dẫn báo cáo nhận lọc qua tham số nên dùng lại được.

## Tiêu chí thành công *(bắt buộc)*

- SC-1001: Chủ biết doanh thu, lãi gộp hôm nay trong 5 giây sau đăng nhập.
- SC-1002: Mở báo cáo hoặc đổi một ô lọc, số mới hiện dưới 2 giây với dữ liệu 3 năm bán hàng.
- SC-1003: Số báo cáo khớp tính tay từ chứng từ trên bộ dữ liệu thử (đơn, đổi trả, hủy, phiếu chi), lệch 0 đồng.
- SC-1004: Chủ thôi xuất tay để tính lãi: mọi số trước đây tính ngoài đều có trên báo cáo hoặc file Excel xuất ra.

## Giả định

- Giá vốn là giá vốn bình quân lúc bán đã lưu trên dòng đơn (0.7.0); không tính lại giá vốn cũ.
- Đơn từ KiotViet cũ chưa có (đặc tả 11 nhập vào; lúc đó chạy lệnh tính lại).
- Không có mẫu báo cáo tùy chỉnh, không gửi báo cáo qua thư, không lịch hẹn giờ (GĐ sau).
- Sao lưu tự động dời sang giai đoạn sau (anh Dũng 28/12/2026).
- Thư viện xuất Excel dùng cái đã có (xuất danh mục hàng từ 0.1.0); biểu đồ vẽ ở máy chủ hoặc bằng mã nhỏ trong
  trang, không thêm thư viện ngoài (nếu cần sẽ nêu lý do trong kế hoạch).
