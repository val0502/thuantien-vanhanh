# Đặc tả tính năng: Sổ địa chỉ giao của khách

**Nhánh**: `feat/so-dia-chi`

**Ngày tạo**: 2026-12-27

**Trạng thái**: Đã duyệt (anh Dũng 27/12/2026), cùng bản vẽ 15 sửa lần 2 (khung chọn địa chỉ).

**Mã yêu cầu**: GH-08 (địa chỉ giao, chọn lại địa chỉ cũ). Bản 0.9.0. Thay chỗ đặc tả sơn pha ở lộ trình
(sơn pha dời sang GĐ3, anh Dũng 27/12/2026; docs/pham-vi.md).

**Bản vẽ**: docs/tai-lieu-chot/giao-dien/ban-ve-15-so-dia-chi-giao.html (tab Quy tắc là luật).

## Cách làm hiện tại (từ 0.4.0)

Chọn khách thì ô địa chỉ giao, SĐT nhận điền sẵn theo lần giao gần nhất; chưa giao lần nào thì theo địa chỉ,
số điện thoại của khách. Bấm vào ô thì hiện tối đa 8 địa chỉ lấy từ các đơn giao, đơn đặt cũ, cộng dòng
"(địa chỉ của khách)". Muốn địa chỉ khác thì gõ đè; địa chỉ đó chỉ được nhớ khi đơn hoàn thành; địa chỉ gõ
sai nằm mãi trong danh sách.

## Quyết định của anh Dũng (27/12/2026)

1. Mặc định giữ như cũ: địa chỉ của lần giao gần nhất; khách mới thì địa chỉ của khách.
2. Bấm vào ô địa chỉ: danh sách các địa chỉ của khách, cuối có **+ Thêm địa chỉ mới**.
3. Địa chỉ thêm mới được lưu (vào sổ của khách) **ngay lúc bấm Lưu**, kể cả khi đơn sau đó bị bỏ.
4. Duyệt bản vẽ 15 cùng các đề xuất trong tab Quy tắc (chuyển địa chỉ cũ vào sổ, trùng thì chọn dòng cũ, dùng chung ở Chờ giao, ai bán hàng được thì sửa được, đơn đã bán không đổi, khách lẻ không có sổ).
5. Ô địa chỉ giao trên màn bán hàng thành ô bấm mở **khung chọn địa chỉ** (popup) rộng, hiện đủ địa chỉ dài; đổi,
   thêm địa chỉ làm trong khung (anh Dũng 27/12/2026, bản vẽ 15 sửa lần 2).

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

### Câu chuyện 1 - Chọn, thêm địa chỉ giao lúc bán (Ưu tiên: P1)

Thu ngân bán cho khách có nhiều nơi nhận hàng (nhà, công trình, nhà người thân): chọn đúng nơi trong danh
sách, hoặc thêm nơi mới một lần rồi lần sau chọn lại.

**Kiểm độc lập**: chọn khách có sổ 3 địa chỉ, mở danh sách, thêm một địa chỉ, bỏ nháp; mở nháp mới cho khách
đó thì địa chỉ vừa thêm có trong danh sách.

**Tiêu chí nghiệm thu**:

1. **Khi** chọn khách và chọn Xe nhà hoặc Xe ngoài, **thì** địa chỉ, SĐT nhận điền sẵn theo đơn giao gần nhất
   của khách; khách chưa giao lần nào thì theo địa chỉ, số điện thoại của khách (như cũ).
2. Ô địa chỉ giao hiện đủ địa chỉ đang chọn (dài thì xuống dòng), không gõ vào được; dưới có dòng "Đổi, thêm
   địa chỉ" (anh Dũng 27/12/2026: địa chỉ có thể dài, cần khung rộng).
3. **Khi** bấm vào ô (hoặc Enter khi ô đang chọn; F2 giữ là Nháp mới như cũ, phím riêng chờ anh Dũng chốt, 27/12/2026), **thì** mở **khung chọn địa chỉ** (popup): tiêu đề "Địa chỉ giao · KH…", ô tìm ở trên
   (con trỏ ở đó), danh sách các địa chỉ trong sổ của khách đủ chữ, mới dùng trước, mỗi dòng có SĐT nhận và lần dùng
   gần nhất (ngày, mã đơn) hoặc "chưa dùng"; dòng đang chọn có dấu "✓ đang chọn"; dòng "(địa chỉ của khách)" nếu địa
   chỉ của khách chưa có trong sổ; dưới cùng **+ Thêm địa chỉ mới**.
4. **Khi** gõ vào ô tìm, **thì** danh sách lọc trong cả sổ (không phân biệt hoa thường, khoảng trắng thừa); ↑ ↓ chọn
   dòng, Enter lấy. Không dòng nào khớp thì hiện "Không có địa chỉ khớp …"; Enter lúc đó mở phần thêm.
5. **Khi** chọn một dòng (bấm hoặc Enter), **thì** ô địa chỉ và SĐT nhận điền theo dòng đó, khung đóng. Esc hoặc ✕
   đóng khung, không đổi gì.
6. **Khi** bấm **+ Thêm địa chỉ mới**, **thì** hiện trong khung: Địa chỉ * (ô nhiều dòng, điền sẵn chữ vừa gõ ở ô
   tìm), SĐT nhận *, Hủy, **Lưu và chọn** (Ctrl+Enter, hoặc Enter ở ô SĐT). Esc đóng phần thêm, về danh sách.
7. **Khi** bấm Lưu và chọn đủ hai ô, **thì** địa chỉ vào sổ của khách ngay, được chọn cho đơn đang làm, khung đóng,
   báo "Đã thêm vào sổ địa chỉ của KH…". Bỏ nháp sau đó thì địa chỉ vẫn ở trong sổ. Thiếu ô thì báo "Ghi địa chỉ và
   số điện thoại người nhận", không lưu.
8. **Khi** Lưu địa chỉ trùng một dòng trong sổ (không phân biệt hoa thường, khoảng trắng thừa), **thì** không thêm
   dòng mới, chọn dòng đó, báo "Địa chỉ này đã có trong sổ, đã chọn".
9. SĐT nhận vẫn là ô sửa được trong ô giao (người nhận đổi số thì sửa, không đổi sổ). Khách có mã thì địa chỉ mới
   luôn qua + Thêm. Nháp cũ hoặc đơn ghi địa chỉ không có trong sổ (vd dòng bị xóa ở máy khác): Hoàn thành thì địa
   chỉ đó vào lại sổ.
10. **Khi** đơn giao Hoàn thành, **thì** dòng sổ trùng địa chỉ của đơn được đánh dấu dùng gần nhất (ngày, mã đơn)
    và SĐT nhận của dòng lấy theo đơn đó.
11. **Khi** không chọn khách (khách lẻ), **thì** không có sổ, không có khung chọn: ô địa chỉ là chỗ gõ thẳng nhiều
    dòng.
12. Đơn đặt (màn bán hàng, đặc tả 005) dùng cùng ô và khung chọn này.

---

### Câu chuyện 2 - Sửa, xóa địa chỉ trong sổ ở trang Khách hàng (Ưu tiên: P1)

Địa chỉ gõ sai hoặc khách không còn dùng: người bán hàng sửa hoặc xóa trong khung chi tiết khách.

**Kiểm độc lập**: mở khách KH000123, sửa một dòng, xóa một dòng; mở màn bán hàng cho khách đó thì danh sách
theo sổ mới; đơn cũ vẫn in địa chỉ cũ.

**Tiêu chí nghiệm thu**:

1. **Khi** mở khung chi tiết khách, **thì** có mục **Địa chỉ giao (n)** sau mục Đơn còn nợ: bảng Địa chỉ, SĐT
   nhận, Dùng gần nhất, nút Sửa, Xóa mỗi dòng; nút **+ Thêm địa chỉ giao**; sổ trống thì "Chưa có địa chỉ giao
   nào."
2. **Khi** bấm Sửa, **thì** dòng thành hai ô sửa được, nút Lưu, Hủy. Lưu trùng địa chỉ dòng khác thì báo "Địa chỉ
   này đã có trong sổ", không lưu; thiếu ô thì báo như câu chuyện 1 tiêu chí 7.
3. **Khi** bấm Xóa, **thì** hỏi "Xóa "…" khỏi sổ địa chỉ? Đơn đã bán không đổi."; đồng ý thì dòng mất khỏi sổ.
4. **Khi** bấm + Thêm địa chỉ giao, **thì** thêm dòng mới ở đầu bảng với hai ô trống, Lưu, Hủy; luật như câu chuyện
   1 tiêu chí 6–8.
5. Sửa, xóa không đổi đơn, đơn đặt, chuyến đã có: hóa đơn, phiếu, thẻ Chờ giao giữ địa chỉ lúc ghi.
6. Mỗi lần thêm, sửa, xóa ghi vào nhật ký của khách (ai, lúc nào, từ → sang), hiện ở mục Nhật ký của khung chi
   tiết khách và trang Nhật ký (đặc tả 007).
7. Địa chỉ của khách (thông tin khách) không nằm trong bảng này; sửa bằng "Sửa thông tin" như cũ.

---

### Câu chuyện 3 - Cùng khung chọn ở trang Chờ giao (Ưu tiên: P2)

**Tiêu chí nghiệm thu**:

1. **Khi** bấm Sửa trên thẻ Chờ giao (đặc tả 004 câu chuyện 6) của đơn có khách, **thì** ô địa chỉ giao mở cùng
   khung chọn như màn bán hàng (thay cho ô gõ và hàng nút "Địa chỉ cũ:").
2. Lưu khung Sửa thì địa chỉ của chuyến vào sổ nếu chưa có (FR-803).

---

### Câu chuyện 4 - Chuyển các địa chỉ đã giao vào sổ (Ưu tiên: P1)

**Tiêu chí nghiệm thu**:

1. **Khi** nâng lên bản 0.9.0, **thì** mỗi khách có sổ gồm các địa chỉ giao khác nhau từ đơn giao đã hoàn thành
   và đơn đặt (trừ Khách không lấy), đơn hủy không tính; mỗi dòng giữ SĐT nhận và lần dùng gần nhất của địa chỉ
   đó. Địa chỉ trống không vào sổ.
2. Sau khi chuyển, khung chọn của mỗi khách có ít nhất các địa chỉ mà bản cũ hiện.

### Trường hợp biên

- Khách có nhiều địa chỉ: khung chọn cuộn được, gõ để lọc; sổ tối đa 100 địa chỉ một khách, quá thì báo "Sổ địa chỉ đã đủ 100 dòng, xóa bớt ở trang Khách hàng".
- Đổi khách trên nháp: ô địa chỉ điền lại theo khách mới (như cũ); địa chỉ đã thêm vào sổ khách cũ vẫn ở sổ khách
  cũ.
- Xóa một dòng đang điền trên nháp mở ở máy khác: nháp giữ chữ đã điền; Hoàn thành thì địa chỉ đó vào lại sổ.
- Hai người thêm cùng một địa chỉ cho một khách cùng lúc: chỉ có một dòng; người sau được chọn dòng đó.
- Xóa khách (chỉ khách chưa có đơn, đặc tả 003): sổ của khách xóa theo.
- Hủy đơn giao: địa chỉ đã vào sổ vẫn giữ (khác bản cũ, bản cũ bỏ địa chỉ của đơn hủy); dòng sai thì xóa ở trang
  Khách hàng.
- Gộp khách, đổi khách của đơn cũ: chưa có ở bản này.

## Yêu cầu *(bắt buộc)*

- **FR-801**: Mỗi khách MUST có sổ địa chỉ giao: địa chỉ (tối đa 300 ký tự), SĐT nhận (tối đa 30 ký tự), cả hai
  bắt buộc; lần dùng gần nhất (ngày, mã đơn) nếu có; không có hai dòng trùng địa chỉ (so không phân biệt hoa
  thường, bỏ khoảng trắng thừa); tối đa 100 dòng.
- **FR-802**: Thêm địa chỉ từ ô địa chỉ giao MUST lưu vào sổ ngay, không phụ thuộc đơn có Hoàn thành không.
- **FR-803**: Đơn giao Hoàn thành, đơn đặt lập xong, khung Sửa ở Chờ giao lưu xong MUST đưa địa chỉ của nó vào
  sổ nếu chưa có, và đánh dấu dòng đó dùng gần nhất.
- **FR-804**: Điền sẵn MUST giữ luật cũ: đơn giao gần nhất của khách, không có thì địa chỉ của khách.
- **FR-805**: Khung chọn địa chỉ MUST theo thứ tự mới trước, tính theo lần dùng gần nhất, dòng chưa dùng thì theo lúc
  thêm; rồi địa chỉ của khách nếu chưa có trong sổ; cuối là + Thêm địa chỉ mới; hiện cả sổ (cuộn); lọc theo chữ
  gõ. Dòng vừa thêm mà chưa dùng không đổi điền sẵn (FR-804 vẫn theo đơn giao gần nhất).
- **FR-806**: Sửa, xóa dòng sổ MUST không đổi địa chỉ đã ghi trên đơn, đơn đặt, chuyến.
- **FR-807**: Thêm, sửa, xóa dòng sổ MUST cần quyền Bán hàng (như sửa thông tin khách) và MUST ghi nhật ký.
- **FR-808**: Khách lẻ MUST không có sổ.
- **FR-809**: Bản 0.9.0 MUST chuyển các địa chỉ đã giao (đơn giao hoàn thành, đơn đặt trừ Khách không lấy) vào sổ.

### Thực thể

- **Địa chỉ giao của khách**: khách, địa chỉ, SĐT nhận, lúc thêm, người thêm, lần dùng gần nhất (lúc, mã đơn).
  Đơn, đơn đặt, chuyến giữ bản chép địa chỉ riêng như cũ.

## API và MCP *(bắt buộc, QT-09)*

- **Đọc**: sổ địa chỉ giao của một khách.
- **Ghi ngay**: không có.
- **Ghi chờ duyệt**: thêm, sửa, xóa dòng sổ (vd agent dọn địa chỉ trùng, sai chính tả): agent soạn danh sách
  cũ → mới, người có quyền Bán hàng duyệt.
- **Không mở**: không có thêm. Tài khoản máy cho AI chưa mở (đặc tả 007).

## Tiêu chí thành công *(bắt buộc)*

- **SC-801**: Bán giao tới một nơi khách đã từng nhận: chọn địa chỉ không quá 2 lần bấm sau khi chọn khách.
- **SC-802**: Thêm một nơi nhận mới mất không quá 15 giây, và lần bán sau cho khách đó có sẵn nơi đó.
- **SC-803**: Sau 2 tuần dùng, thu ngân không phải gõ lại địa chỉ của khách quen (anh Dũng xác nhận).

## Giả định

- Người nhận (tên) không ghi riêng: đặc tả 004 phần thêm 2 đã bỏ ô người nhận, chỉ còn SĐT nhận.
- Công trình (danh mục công trình, BH-04) chưa làm; một địa chỉ công trình là một dòng sổ như mọi địa chỉ.
- Không có bản đồ, tọa độ; gợi ý xếp xe theo khoảng cách là GĐ3 (GH-10).
- Hóa đơn in không đổi (khối "Giao tới" như đặc tả 004).
