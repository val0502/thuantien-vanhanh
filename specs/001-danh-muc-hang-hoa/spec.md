# Đặc tả tính năng: Danh mục hàng hóa

**Nhánh**: `feat/danh-muc-hang-hoa`

**Ngày tạo**: 2026-12-12

**Trạng thái**: Đã duyệt (anh Dũng, 12/12/2026); câu chuyện 6, FR-031–FR-036 duyệt 13/12/2026; sửa đơn vị mét, que hàn, số nhóm duyệt 13/12/2026; khóa theo tài khoản + mạng, máy quen, lời báo chung duyệt 13/12/2026; thứ tự kết quả tìm, log vận hành, menu, mẫu nhập 1 trang và file mẫu duyệt 14/12/2026; quyết định giao diện (bản A, popup, dòng mở chi tiết, nhóm cùng loại, ảnh hàng) duyệt 14/12/2026

**Mã yêu cầu**: HH-01, HH-02, HH-03, HH-04, HH-06, HH-07, HH-08, HH-09 (docs/yeu-cau.md v0.4)

**Vị trí trong lộ trình**: đặc tả #1 trong docs/pham-vi.md, bản 0.1.0

**Đầu vào**: "Danh mục hàng hóa và nhập danh mục từ file xuất KiotViet. Ngoài phạm vi: giá
(HH-05, HH-12, HH-13, đặc tả #3), lô (GĐ2), phần dư (GĐ2), vị trí kho, tồn tối thiểu (HH-10)."

**Dữ liệu thật dùng trong đặc tả**: `docs/du-lieu-mau/DanhSachSanPham_KV12122026-154332-781.xlsx`
(xuất 12/12/2026, 2.530 dòng). Mọi con số trong tiêu chí nghiệm thu lấy từ file này và đã kiểm
bằng script ngày 12/12/2026.

## Quyết định của anh Dũng khi duyệt bản nháp 1 (12/12/2026)

- Nhập từ KiotViet chỉ dùng lúc chuyển sang. Làm một **công cụ chuyển đổi** (chạy ngoài hệ thống)
  đổi file KiotViet sang **mẫu nhập của hệ thống**; dữ liệu được làm sạch ở bước này. Hệ thống chỉ
  nhập và xuất theo mẫu của mình.
- Bỏ combo. Combo trên KiotViet chỉ là cách lách để bán tôn sóng; thay bằng **hàng chế biến**.
  Phiếu cán sóng để GĐ2 (SX-02). ~~Hệ số hao để GĐ2.~~ Sửa 15/12/2026: hệ số hao của hàng chế biến
  phải có trước bản cho nhân viên dùng thật (xem FR-012).
- Có **xóa** cho hàng nhập sai: chỉ đánh dấu xóa, người dùng không thấy, quản trị viên xem và khôi
  phục được.
- Đơn vị quy đổi **không cần mã riêng**: hàng có một mã, khi bán chọn đơn vị. Mã đơn vị của KiotViet
  chỉ giữ làm mã cũ.
- Quy đổi lưu dạng số chính xác "1 [đơn vị lớn] = N [đơn vị nhỏ]" (vd 1 cây = 6 mét).
- Que hàn Kim Tín 2.5mm: 1 hộp = 140 cây (anh Dũng ước 140–150, trên hộp không ghi; sửa được). Đơn vị
  nhỏ giữ tên "cây" như KiotViet (anh Dũng chốt 13/12/2026).
- Hàng nguyên / lẻ (xé hộp bán lẻ): chưa làm, ghi thành KH-07 ở GĐ2.

## Quyết định khi lập kế hoạch (12/12/2026)

- Công cụ **không chuyển Mô tả** từ KiotViet. Lý do: 280 hàng có mô tả, trong đó 43 mô tả ghi giá
  vốn (vd `SH-2X4-12`: "Giá vốn = 5.787kg × 20.370đ/kg") và 268 mô tả ghi giá hoặc đ/kg, mà danh
  mục mở cho mọi tài khoản (FR-028; constitution X). Hàng vẫn có trường mô tả, để trống, chủ tự viết
  lại nếu cần.

## Quyết định khi duyệt kế hoạch (13/12/2026)

- **Mã** (mã hàng, mã cũ, mã nhóm cùng loại) không phân biệt hoa thường: `satD10-vas` và `SATD10-VAS`
  là một. Hệ thống lưu và hiển thị mã **in hoa**; gõ chữ thường khi tìm, thêm, nhập file vẫn được.
  File mẫu có 20 mã hàng chữ thường (vd `satD10-vas`, `satD6-cuon-vas`) và 4 mã nhóm cùng loại chữ
  thường; công cụ đổi sang in hoa và ghi trong báo cáo.
- **Xóa hàng** thì mọi mã của nó (mã hiện tại, mã cũ, mã vạch) được dùng lại. ~~Khôi phục thì kiểm lại
  tất cả.~~ Sửa 16/12/2026 (anh Dũng chốt): không khôi phục hàng đã xóa (xem FR-016).
- **Hàng cùng loại**: tên, nhóm, thương hiệu sửa chung ở nhóm cùng loại, đổi cho mọi hàng trong nhóm.
- **Đơn vị tính** lưu và hiển thị **viết thường hết** ("Cây" → "cây", "M2" → "m2"). Gộp đơn vị khác
  hoa thường thì dùng bản viết thường.
- **Nhập file tự tạo mới** nhóm hàng, thương hiệu, đơn vị, tên thuộc tính chưa có (không bắt tạo trước,
  vì phiền). Xem trước liệt kê các tên sẽ tạo để thấy tên gõ sai; tạo nhầm thì sửa sau trên màn hình
  danh sách. Bỏ "đơn vị không có" khỏi dòng lỗi ở tiêu chí 2.6, thêm tiêu chí 2.9.

## Quyết định khi làm (13/12/2026)

- **Nhập file không xóa mã cũ**: mã cũ chỉ thêm qua nhập file; mã cũ của hàng không có trong file
  vẫn giữ (FR-018: mã cũ phải tra được mãi). Bỏ mã cũ nhập nhầm làm ở màn hình sửa hàng.
- **Đơn vị viết tắt và viết đủ cùng nghĩa thì gộp, giữ bản viết đủ**: `m` gộp vào `mét` (bảng sửa
  tay). File mẫu chỉ có cặp này; `m2`, `kg`, `g` giữ nguyên vì không có bản viết đủ đi kèm. Que hàn
  giữ đơn vị "cây" (không đổi thành "que").
- **Xem trước liệt kê mọi cấp nhóm sẽ tạo**: nhập file mẫu vào hệ thống trống tạo 121 nhóm (100 nhóm
  cuối và 21 nhóm cha), xem trước liệt kê đủ 121 để bắt tên gõ sai ở cả nhóm cha.
- **Khóa đăng nhập theo tài khoản + địa chỉ mạng**, không khóa cả tài khoản, không khóa cả mạng: người
  lạ gõ sai tên `chu` chỉ khóa `chu` ở mạng của họ; người khác cùng mạng cửa hàng bị khóa thì tài
  khoản khác vẫn vào được. Đổi tên đăng nhập thì mỗi tên đếm riêng. Thay tiêu chí 6.1, 6.2, FR-031.
- **Máy quen** chống dò mật khẩu bằng cách đổi địa chỉ (VPN): một tài khoản bị gõ sai tổng cộng 10 lần
  trong 1 giờ (mọi địa chỉ cộng lại) thì mọi máy lạ bị chặn với tài khoản đó 1 giờ; máy đã từng đăng
  nhập đúng tài khoản đó (máy quen) vẫn vào được. Thêm tiêu chí 6.9–6.11.
- **Lời báo khóa chung chung** "Đăng nhập tạm khóa, thử lại sau." cho mọi kiểu khóa: không cho người
  gõ biết khóa theo địa chỉ (để đổi địa chỉ) hay khóa bao lâu. Lý do chi tiết chỉ chủ thấy trong nhật ký.
- **Nhật ký đăng nhập giữ mãi**, không tự xóa (ít người dùng, chỉ là chữ).
- **Bảo mật đăng nhập**: thêm câu chuyện 6 và FR-031–FR-036 (anh Dũng yêu cầu tăng bảo mật sau
  review mã nguồn).

## Quyết định sau khi dùng thử MVP (14/12/2026)

- **Thứ tự kết quả tìm**: gõ "tôn" thì hàng tôn phải lên trước, "đá mài bê tông" (chữ "tông" chứa
  "ton") xuống cuối. Vẫn ra đủ hàng như cũ, chỉ đổi thứ tự (FR-004, tiêu chí 3.6, 3.7). Dò mã bỏ dấu
  trước: gõ "tôn" cũng ra hàng có mã bắt đầu `TON`.
- **Log vận hành** để dò lỗi: ghi ra màn hình và file theo ngày, giữ 30 ngày; không ghi vào cơ sở dữ
  liệu (FR-037).
- **Menu chỉ hiện trang đã làm**; mục danh sách chung đổi tên "Nhóm, thương hiệu, đơn vị".
- **Mẫu nhập, xuất 1 trang**: bỏ trang `DonViQuyDoi`; mỗi đơn vị quy đổi là một dòng cùng Mã hàng,
  ngay dưới dòng hàng. Ở dòng đơn vị, cột thông tin hàng để trống hoặc ghi y hệt dòng đầu, khác thì
  báo lỗi. Cột bắt buộc có dấu `*` ở tên cột; xóa dấu `*` vẫn đọc được. File nhiều trang thì báo lỗi.
  File xuất và file công cụ KiotViet tạo cũng 1 trang (contracts/mau-nhap-danh-muc.md; tiêu chí
  2.10–2.12).
- **File mẫu để điền**: nút "Tải file mẫu" ở trang Nhập file, có sẵn ví dụ từng trường hợp (hàng
  thường, nhiều đơn vị, nhóm cùng loại, chế biến, hàng đặt, ngừng, mã cũ, mã vạch); xóa ví dụ rồi
  điền (tiêu chí 2.10).
- **Tồn kho** chưa hiện ở danh mục: số tồn có từ đặc tả #7 (nhập hàng, kiểm kho), tồn đầu kỳ chuyển
  từ KiotViet ở đặc tả #11. Thêm cột tồn vào danh sách hàng khi làm đặc tả #7.

## Quyết định giao diện (14/12/2026)

- **Kiểu dáng**: bản vẽ A "Gọn, sáng": menu ngang mảnh ở trên, dưới là ô tìm và nút (Nhập file,
  Xuất Excel, + Thêm hàng), rồi bảng hàng dày dòng, mỗi hàng một dòng có ảnh nhỏ, thuộc
  tính ghi ngay dưới tên. Trên điện thoại bảng ẩn cột phụ. Áp cho các trang về sau.
- **Thanh lọc dọc bên trái** (sửa 14/12/2026, anh Dũng yêu cầu): mọi bộ lọc nằm ở thanh bên trái,
  không nằm trên thanh ngang. Thanh lọc có thanh cuộn riêng (nhiều lựa chọn thì kéo xuống), danh sách
  hàng bên phải cuộn riêng. Đổi một lựa chọn là danh sách lọc lại ngay, không có nút "Áp dụng". Đầu
  thanh có "Bỏ lọc". Trên điện thoại thanh lọc thu vào nút "Bộ lọc", bấm thì hiện. Bộ lọc của các
  phần sau (tồn kho, nhà cung cấp…) thêm vào thanh này khi làm tới phần đó. Áp cho các trang danh
  sách về sau.
- **Popup vẫn là HTML dựng ở máy chủ + htmx** (không SPA): Nhập file, Thêm hàng, Sửa hàng mở trong
  cửa sổ nổi trên trang danh sách, không chuyển trang. Popup có thanh cuộn riêng; trên điện thoại
  chiếm cả màn hình; bấm ra ngoài không đóng (tránh mất dữ liệu đang gõ). Lưu lỗi thì popup giữ
  nguyên, lỗi hiện ngay ô sai.
- **Bấm một dòng hàng thì mở chi tiết ngay dưới dòng đó**, chia tab: Thông tin, Đơn vị quy đổi, Hàng
  cùng loại, Chế biến, Lịch sử thay đổi; bấm lại thì đóng. ~~Trang riêng `/products/{id}` vẫn giữ (nút
  "Mở trang riêng").~~ Sửa 14/12/2026: bỏ trang riêng của hàng; phần chi tiết có nút **Sửa** (người
  có quyền sửa danh mục) mở popup sửa. Các thao tác ngừng, cho bán lại, đổi mã, xóa ~~, khôi phục~~ đặt ở
  popup Sửa.
- **Nhóm hàng cùng loại trong danh sách**: không tìm thì mỗi nhóm cùng loại là một dòng nhóm (gập,
  ghi số hàng), bấm để xổ ra. Có tìm thì hàng khớp nằm dưới dòng nhóm đang mở, ghi "khớp k/n" và
  nút "Xem cả n"; nhóm xếp theo hàng khớp tốt nhất. Gõ mã nhóm cùng loại thì ra cả nhóm.
- **Ảnh hàng do hệ thống giữ**, không phụ thuộc link ngoài (link Google Drive đổi chỗ là mất ảnh):
  ảnh tải lên hoặc chép từ link khi nhập file được lưu ở kho ảnh của hệ thống (Google Cloud Storage,
  cùng chỗ với Cloud Run; máy phát triển lưu ở thư mục), 2 cỡ: nhỏ cho danh sách, lớn để xem. Ảnh
  chỉ xem được khi đã đăng nhập (FR-038).
- **Ô ảnh có kích thước cố định**: ô ảnh ở danh sách, phần chi tiết, popup sửa đặt sẵn kích thước.
  Hàng chưa có ảnh, hoặc ảnh không tải được, thì hiện hình giữ chỗ (nền xám nhạt, biểu tượng khung
  ảnh núi và mặt trời màu xám) đúng kích thước đó; bố cục không lệch khi ảnh đến chậm hay lỗi.

## Form theo loại hàng (15/12/2026, anh Dũng yêu cầu)

- **Ba loại hàng**: hàng thường, hàng chế biến (có nguyên liệu), hàng đặt (không trữ sẵn, FR-014). Một hàng
  chỉ thuộc một loại (FR-039).
- **Nút "+ Thêm hàng ▾" có menu** chọn loại: Hàng thường, Hàng chế biến, Hàng đặt. Chọn loại nào thì
  popup mở form của loại đó, tiêu đề ghi loại (vd "Thêm hàng chế biến"). Nút "+ Thêm hàng vào nhóm" ở
  nhóm cùng loại cũng có menu này.
- **Phần chung** ở mọi form: mã, tên, nhóm, thương hiệu, đơn vị cơ bản, mã vạch, trọng lượng, nhóm
  cùng loại, thuộc tính, đơn vị quy đổi, mô tả, ảnh. **Hàng chế biến** thêm khung Nguyên liệu (mã
  nguyên liệu và số nguyên liệu cho 1 đơn vị cơ bản, bắt buộc). ~~Một nguyên liệu.~~ Sửa 15/12/2026
  (anh Dũng): khung Nguyên liệu là **bảng nhiều dòng**, mỗi dòng một nguyên liệu (ô tìm + số lượng),
  nút "+ Thêm nguyên liệu" và nút ✕ như bảng thuộc tính; ít nhất 1 dòng có nguyên liệu. **Hàng đặt** chưa có ô riêng (loại đã
  chọn là đủ, không còn ô tick "Hàng đặt"); cần ghi gì thêm cho hàng đặt thì thêm vào form này.
- **Sửa**: form mở đúng loại của hàng; trên cùng có ô **Loại hàng** để đổi loại. Đổi loại thì form vẽ
  lại phần riêng của loại mới, chữ đã gõ giữ nguyên, chưa lưu gì. Đổi từ chế biến sang loại khác thì
  bỏ công thức nguyên liệu (nhật ký ghi lại).
- Nhập, xuất file và thanh lọc theo loại giữ nguyên.
- **Ô nguyên liệu là ô tìm để chọn** (15/12/2026): gõ mã hoặc chữ trong tên (không dấu được), hiện
  tối đa 10 hàng khớp (mã, tên, đơn vị cơ bản), bấm để chọn; ô ghi mã, bên dưới hiện tên hàng đã chọn.
  Danh sách không có ~~hàng chế biến,~~ hàng đã xóa, chính hàng đang sửa. Gõ thẳng mã vẫn được (kiểm khi
  lưu như cũ). Sửa 15/12/2026: danh sách **có** hàng chế biến (chế biến nhiều bước, FR-012), nhưng bỏ
  các hàng đang dùng hàng đang sửa làm nguyên liệu (trực tiếp hoặc qua nhiều bước), vì chọn chúng sẽ
  thành vòng.
- **Dòng thuộc tính, đơn vị quy đổi** (15/12/2026): form thêm mở ra mỗi bảng 1 dòng trống; nút
  "+ Thêm thuộc tính", "+ Thêm đơn vị" thêm dòng; cuối mỗi dòng có nút ✕ xóa dòng, bảng còn 1 dòng thì
  nút ✕ xám (không bấm được). Form sửa hiện đúng các dòng hàng đang có (không thêm dòng trống; chưa có
  dòng nào thì 1 dòng trống). Cột "Mã cũ" của đơn vị (mã KiotViet, chỉ xem) chỉ có ở form sửa.
- **Ảnh khi thêm hàng** (15/12/2026): form thêm có ô ảnh như form sửa; chọn ảnh là tải lên ngay, lưu
  hàng thì ảnh gắn vào hàng; lưu lỗi thì ảnh đã tải vẫn giữ. Ở cả form thêm và sửa, chọn được nhiều ảnh
  một lần. Mỗi hàng tối đa 10 ảnh (FR-040); ảnh lỗi (sai loại, quá 10 MB, quá số ảnh) báo ngay ô ảnh,
  các ảnh đúng trong cùng lần chọn vẫn nhận.

## Giao diện chung: chữ, màu, thanh menu (16/12/2026, anh Dũng duyệt)

Anh Dũng yêu cầu tinh chỉnh giao diện cho dùng được trước khi coi đặc tả #1 là xong, theo thứ tự:
chữ → thanh menu → thanh lọc trái → bảng hàng. Thông số dùng chung cho mọi trang ghi ở
docs/tai-lieu-chot/giao-dien.md (kèm bản vẽ đã duyệt); phần này ghi những gì đặc tả #1 phải đạt.

- **Chữ**: kiểu A (giữ cỡ chữ đang dùng), gom về thang 6 cỡ trong giao-dien.md. Mọi cỡ chữ, màu trong
  CSS lấy từ biến chung, không gõ thẳng.
- **Màu chính**: xanh rêu ngọc (màu 2) cho thanh menu, nút chính, link, tab đang chọn, dòng đang mở.
- **Thanh menu**: ô logo + "Thuận Tiến" (về trang chính); nhóm trang nối dài theo thanh ngang, nhóm
  một trang thì vào thẳng, nhóm nhiều trang thì rê chuột hoặc bấm xổ danh sách; hết chỗ thì dồn vào
  "Thêm ▾", không lấn qua phần bên phải; ⚙ Thiết lập; ảnh đại diện + tên ▾ (Đăng xuất ở đây).
  Trên điện thoại thu vào nút ☰.
- Menu hôm nay: **Hàng hóa ▾** (Danh mục hàng hóa; Nhóm, thương hiệu, đơn vị; Hàng đã xóa: chỉ quản
  trị viên). **⚙**: Nhật ký đăng nhập (chỉ quản trị viên). **Tài khoản ▾**: Đăng xuất.
- **Chế độ thử menu** `UI_DEMO_MENU=1` (chỉ máy phát triển): thêm nhóm, trang ảo để thử menu; tắt thì
  không có dấu vết.

Tiêu chí nghiệm thu:

1. Chủ mở trang nào cũng thấy thanh menu màu `--c-nav`; "Hàng hóa ▾" xổ 3 trang; trang đang mở được
   đánh dấu ở nhóm và trong danh sách; ⚙ có Nhật ký đăng nhập; danh sách tài khoản có tên, chức vụ,
   Đăng xuất. Mọi link trong menu mở được (không 404).
2. Nhân viên không thấy Hàng đã xóa, không thấy nút ⚙ (không có trang thiết lập nào được vào);
   "Hàng hóa ▾" còn 2 trang. Nhóm chỉ còn một trang thì là link thẳng, không có ▾.
3. Cửa sổ hẹp dần: mục cuối dãy lần lượt dồn vào "Thêm ▾", dãy mục không đè lên ⚙ và tài khoản; trang
   đang mở bị dồn thì "Thêm" được đánh dấu. Rộng ra thì mục trở lại thanh.
4. Điện thoại (rộng 360px): chỉ còn ô logo, ảnh đại diện, ☰; bấm ☰ thấy đủ các trang như trên máy tính.
5. Bàn phím: Tab tới "Hàng hóa", Enter mở danh sách, Esc đóng.
6. `UI_DEMO_MENU=1`: menu có các nhóm ảo, bấm mở được trang ảo; không đặt thì không có mục ảo, địa chỉ
   trang ảo trả 404.
7. Không còn cỡ chữ, mã màu gõ thẳng trong style.css ngoài phần khai báo biến.

## Thanh lọc bên trái (17/12/2026, anh Dũng duyệt)

Thanh lọc cũ bày hết lựa chọn ra (121 nhóm, 29 thương hiệu, 23 thuộc tính) nên quá dài, rối mắt. Anh
Dũng xem thanh lọc KiotViet, duyệt bản vẽ docs/tai-lieu-chot/giao-dien/ban-ve-3-thanh-loc.html; quy
tắc dùng chung ghi ở docs/tai-lieu-chot/giao-dien.md mục "Thanh lọc bên trái".

- **Nhóm hàng, thương hiệu, từng thuộc tính**: ô chọn có tìm (bấm thì bật danh sách ô vuông, gõ để lọc
  danh sách, gõ không dấu được). Đã chọn gì thì hiện nhãn có × ngay dưới ô của mục đó (anh Dũng: không
  gom vào một ô "Đang lọc" chung, để dễ tìm mà đổi).
- **Nhóm hàng chọn được nhiều nhóm** (đổi từ chọn một nhóm). Tick nhóm lớn thì nhóm con tick theo, ra cả
  hàng nằm thẳng ở nhóm lớn; bỏ bớt nhóm con thì nhóm lớn thành (–), lúc đó chỉ ra hàng của các nhóm con
  còn tick. Chọn đủ cả nhóm lớn thì nhãn chỉ ghi tên nhóm lớn. Anh Dũng đã cân nhắc cho nhóm mẹ, nhóm con
  độc lập (để lọc riêng hàng nằm thẳng ở nhóm mẹ) và quyết giữ cách này (17/12/2026): người dùng chọn
  SẮT THÉP thì mong thấy hết sắt thép. Hiện chưa có hàng nào nằm thẳng ở nhóm mẹ đã có nhóm con.
  Tick lần lượt đủ các nhóm con thì nhóm lớn tự tick, tức là như chọn cả nhóm lớn (ra cả hàng nằm thẳng
  ở nhóm lớn). Link cũ có nhóm không còn trong danh mục thì vẫn có nhãn "Nhóm không còn" để bỏ.
- **Thuộc tính**: tên nằm trên ô; hiện 4 thuộc tính có nhiều hàng nhất, còn lại sau "Thêm N thuộc tính
  ▾"; thuộc tính đang chọn luôn hiện. (Chỉ hiện thuộc tính của nhóm đang chọn: để việc sau.)
- **Trạng thái, Loại hàng**: bày sẵn, bấm một lần. **Ngày thêm hàng**: một ô chọn, chọn "Từ ngày… đến
  ngày…" thì hiện 2 ô ngày.
- Mỗi mục có "Bỏ chọn" khi đang chọn; "Bỏ lọc" ở đầu thanh bỏ tất cả. Bỏ các mục KiotViet có mà mình
  không cần (vị trí, nhà cung cấp, dịch vụ, combo).

Tiêu chí nghiệm thu:

1. Mở danh sách, chưa chọn gì: thanh lọc có đủ các mục Nhóm hàng, Thương hiệu, Thuộc tính, Trạng thái,
   Loại hàng, Ngày thêm hàng mà không bày ra danh sách nhóm, thương hiệu, giá trị thuộc tính nào; trên
   cửa sổ cao 900px thấy hết các mục không phải cuộn.
2. Tick SẮT HỘP và SẮT ỐNG: danh sách chỉ còn hàng của hai nhóm đó; dưới ô Nhóm hàng có 2 nhãn; địa chỉ
   trang ghi cả hai; tải lại trang thì vẫn đúng như vậy.
3. Tick SẮT THÉP: mọi nhóm con tick theo, ra hàng của mọi nhóm con (như tiêu chí 3.3), dưới ô chỉ có
   1 nhãn "SẮT THÉP". Bỏ tick SẮT VẰN: ô SẮT THÉP thành (–), danh sách không còn sắt vằn, nhãn thành
   các nhóm con còn tick.
4. Gõ "noi that" trong ô Nhóm hàng: danh sách bật ra chỉ còn các nhóm có chữ "nội thất", mỗi dòng ghi
   đường dẫn (vd "SƠN - CHỐNG THẤM › SƠN DULUX › SƠN NỘI THẤT").
5. Bấm × trên một nhãn: bỏ đúng lựa chọn đó, danh sách lọc lại. "Bỏ chọn" của một mục bỏ mọi lựa chọn
   của mục đó, các mục khác giữ nguyên. "Bỏ lọc" bỏ hết.
6. Tick thương hiệu và độ dày như tiêu chí 3.13: kết quả như cũ; nhãn "DST Cường Phát Sài Gòn" nằm dưới
   ô Thương hiệu, nhãn "1.2mm" nằm dưới ô ĐỘ DÀY, ô ĐỘ DÀY có tên ghi trên.
7. Chọn một giá trị của thuộc tính không nằm trong 4 cái đầu, tải lại trang: thuộc tính đó vẫn hiện
   (không bị giấu sau "Thêm…").
8. Bàn phím: Tab vào ô chọn thì danh sách bật ra, gõ để lọc, Esc đóng. Điện thoại 360px: nút "Bộ lọc"
   mở thanh lọc, ô chọn dùng được bằng ngón tay.

## Bảng danh sách hàng (17/12/2026, anh Dũng duyệt)

Anh Dũng duyệt bản vẽ docs/tai-lieu-chot/giao-dien/ban-ve-4-bang-hang.html; quy tắc dùng chung ở
docs/tai-lieu-chot/giao-dien.md mục "Bảng danh sách". Làm 3 đợt, mỗi đợt xong mới sang đợt sau.

**Đợt A: đứng yên, kéo ngang, chia trang**

- Thanh tìm và các nút (Thêm hàng, Nhập file, Xuất Excel, Cột) cùng dòng tên cột đứng yên trên cùng khi
  kéo danh sách xuống. Bảng rộng hơn chỗ thì có thanh kéo ngang; cột ô chọn và cột Mã hàng đứng yên bên
  trái khi kéo ngang (không có vạch ngăn riêng sau cột Mã hàng).
- Chia trang thay cho "chỉ hiện 300 dòng đầu": chọn 20 (mặc định, anh Dũng: mặc định là mức nhỏ nhất),
  50, 100 dòng một trang hoặc Tất cả; dưới bảng ghi "1–20 / 26 dòng · 275 hàng" (anh Dũng
  17/12/2026: ghi cả số dòng lẫn số hàng) và các nút trang. Dòng nhóm cùng loại tính là 1 dòng; mở nhóm thì hàng con hiện ngay trong trang đó. Đổi bộ lọc, ô tìm thì về trang 1.
  Trang đang xem ghi trong địa chỉ trang.

**Đợt B: chọn cột, đổi chỗ, đổi độ rộng**

- Nút "Cột ▾": chọn được mọi cột của hàng (anh Dũng: cho chọn tất cả, mặc định chỉ một số cột). Nhóm
  Cơ bản: Ảnh, Tên hàng, Nhóm, Thương hiệu, Đơn vị, Nhãn; nhóm Mã: Mã vạch, Mã cũ; nhóm Thuộc tính: một
  cột gộp mọi thuộc tính và mỗi thuộc tính một cột riêng; nhóm Khác: Trọng lượng, Ngày thêm, Trạng thái.
  Mặc định như bảng hiện nay: Ảnh, Tên hàng, Nhóm, Đơn vị, Nhãn. Mã hàng luôn hiện, không tắt được. Có
  "Về mặc định". Cột của các đặc tả sau (tồn kho, giá…) thêm vào danh sách này khi có.
- Kéo tên cột để đổi chỗ: vị trí thả tính theo chuột (qua nửa cột nào thì chỗ thả sang bên kia cột đó),
  có vạch xanh báo chỗ thả, thả ở đâu cũng được, nhích dưới 5px không tính là kéo, Esc để hủy, sát mép
  thì bảng tự cuộn (anh Dũng: kéo thả không thể chính xác tuyệt đối, phải dễ trúng).
- Kéo mép phải tên cột để đổi độ rộng (tối thiểu 50px).
- Cách bày (cột nào hiện, thứ tự, độ rộng, số dòng một trang) nhớ theo tài khoản: đăng nhập máy khác
  vẫn thấy như vậy; mỗi người một cách bày.

**Đợt C: chọn nhiều hàng, ngừng, xóa, xuất**

- Ô vuông đầu mỗi dòng hàng; ô ở dòng tên cột chọn, bỏ cả trang. Đã chọn thì hiện thanh: "Đã chọn N
  hàng", "Chọn cả M hàng đang lọc", "Bỏ chọn", và các nút theo quyền: Ngừng kinh doanh, Xóa (như nút
  từng hàng: ai không có quyền thì không thấy), Xuất các hàng đã chọn. Thanh này nằm trong thanh nút trên
  cùng, thay chỗ các nút + Thêm hàng, Nhập file, Xuất Excel; nút Bộ lọc, ô tìm, Cột ▾ vẫn giữ (để đang chọn
  vẫn gõ tìm, đổi cột được). Thanh nút không đổi chiều cao nên bảng không bị đẩy xuống (anh Dũng chốt
  18/12/2026, hướng 1); bỏ chọn hết thì các nút hiện lại. Chuyển trang vẫn giữ hàng đã chọn; đổi bộ lọc, ô tìm thì bỏ chọn.
- Ngừng, xóa nhiều theo đúng luật từng hàng (câu chuyện 5): trước khi làm hỏi lại, ghi số hàng sẽ làm
  và hàng nào bị từ chối kèm lý do (vd xóa hàng đang là nguyên liệu); ngừng hàng đang là nguyên liệu thì
  liệt kê hàng chế biến còn kinh doanh như cảnh báo khi ngừng từng hàng. Đồng ý thì làm các hàng làm được,
  báo kết quả; mỗi hàng một dòng nhật ký như làm từng hàng.
  Xóa có liên quan (anh Dũng chốt 18/12/2026): người dùng tự xóa lần lượt từ lớp trên xuống. Hàng còn là
  nguyên liệu của hàng chế biến chưa xóa thì bị từ chối, báo tên các hàng chế biến đó; muốn xóa thì xóa
  hàng chế biến trước, hoặc bỏ nguyên liệu khỏi công thức. Chọn cả hai trong một lượt thì mỗi hàng xét
  như lúc bấm: hàng chế biến bị xóa, nguyên liệu bị từ chối, xóa lại lần sau. Hàng chế biến đã xóa (xóa
  mềm) không còn chặn nguyên liệu. Khi sau này có khôi phục hàng đã xóa: khôi phục hàng chế biến phải kiểm
  nguyên liệu của nó chưa bị xóa, để không có hàng trỏ tới nguyên liệu đã xóa.
- Xuất Excel (đổi so với trước): không chọn hàng nào thì xuất mọi hàng khớp bộ lọc và ô tìm đang dùng
  (bấm "Bỏ lọc" trước thì xuất cả danh mục như cũ); có chọn thì chỉ xuất hàng đã chọn. File vẫn đúng mẫu
  nhập (tiêu chí 2.3: xuất cả danh mục rồi nhập lại vẫn báo 0 thêm, 0 sửa); nhập lại file xuất một phần
  không đụng tới hàng không có trong file (contracts/mau-nhap-danh-muc.md).

Tiêu chí nghiệm thu:

1. (A) Danh sách 275 hàng sắt thép, kéo xuống cuối trang: thanh tìm, nút và dòng tên cột vẫn thấy ở trên.
2. (A) Bật nhiều cột cho bảng rộng hơn màn hình: có thanh kéo ngang; kéo sang phải thì ô chọn và Mã hàng
   vẫn ở bên trái.
3. (A) Mở danh sách lần đầu: 20 dòng, ghi "1–20 / D dòng · N hàng" (lọc SẮT THÉP: "1–20 / 26 dòng
   · 275 hàng"); bấm trang 2 ra 20 dòng tiếp; chọn 50 thì 50
   dòng và lần sau mở vẫn 50; chọn Tất cả thì không chia trang. Dòng nhóm 18 cây sắt hộp tính là 1 dòng.
   Gõ tìm hoặc đổi lọc khi đang ở trang 3 thì về trang 1. Tải lại trang thì vẫn ở trang đang xem.
4. (B) Bật Thương hiệu, tắt Ảnh trong "Cột ▾": bảng đổi ngay; đăng xuất, đăng nhập lại (hoặc máy khác)
   vẫn thế; tài khoản khác không bị đổi. "Về mặc định" trả về 5 cột ban đầu. Không tắt được Mã hàng.
5. (B) Kéo tên cột Ảnh qua quá nửa cột Tên hàng rồi thả trên các dòng: Ảnh đứng sau Tên hàng; nhích
   3px rồi thả, hoặc chưa qua nửa cột kế bên: không đổi; Esc khi đang kéo: không đổi.
6. (B) Kéo mép cột Nhóm rộng ra 300px: lần sau mở vẫn 300px.
7. (C) Chọn 3 hàng ở trang 1, 2 hàng ở trang 2: thanh ghi "Đã chọn 5 hàng"; Xuất thì file có đúng 5 hàng
   đó. Bỏ chọn hết rồi lọc SẮT HỘP, Xuất: file có đúng các hàng sắt hộp (135 hàng), nhập lại file đó báo
   0 thêm, 0 sửa.
8. (C) Chọn `TON-HS-PHANG-4D` và 2 hàng khác rồi Xóa (chủ): hỏi lại ghi 2 hàng sẽ xóa, `TON-HS-PHANG-4D`
   bị từ chối vì là nguyên liệu (kèm hàng chế biến); đồng ý thì 2 hàng bị xóa, `TON-HS-PHANG-4D` còn.
   Ngừng kinh doanh nhiều hàng có `TON-HS-PHANG-4D`: hỏi lại liệt kê các hàng chế biến dùng nó.
9. (C) Nhân viên (không có quyền sửa danh mục) chọn được hàng để xuất nhưng không thấy nút Ngừng, Xóa;
   gửi thẳng yêu cầu ngừng, xóa nhiều thì máy chủ từ chối.

## Kịch bản người dùng và kiểm thử *(bắt buộc)*

### Câu chuyện 1 - Chuyển danh mục từ KiotViet sang (Ưu tiên: P1)

Chủ chạy công cụ chuyển đổi trên file "Danh sách sản phẩm" xuất từ KiotViet. Công cụ tạo file
theo mẫu nhập của hệ thống và một báo cáo các chỗ cần xem (quy đổi bị làm tròn, đơn vị viết khác
nhau, dòng lỗi). Chủ xem, sửa nếu cần, rồi nhập file vào hệ thống (câu chuyện 2).

**Vì sao ưu tiên này**: mọi tính năng sau (bán, nhập, kho) cần danh mục; gõ tay 2.530 mã là không
làm được. Làm sạch ở bước chuyển thì hệ thống không phải biết các lỗi riêng của KiotViet.

**Kiểm độc lập**: chạy công cụ trên file mẫu, so file kết quả và báo cáo với các số dưới đây.

**Tiêu chí nghiệm thu**:

1. **Khi** chạy công cụ trên file mẫu, **thì** file kết quả có 2.356 hàng (2.530 dòng trừ 174 dòng
   là đơn vị quy đổi của hàng khác), trong đó 213 hàng chế biến; 157 hàng có thêm đơn vị quy đổi
   (174 đơn vị); 100 nhóm hàng dưới 15 nhóm cấp 1; 29 thương hiệu; 122 mã vạch.
2. **Khi** chạy công cụ, **thì** dòng `SH-2X4-12-MET` (đơn vị "m", quy đổi 0,167) thành đơn vị "m"
   của hàng `SH-2X4-12` với quy đổi **1 cây = 6 m**, và `SH-2X4-12-MET` thành mã cũ của đơn vị đó.
   Cả 67 đơn vị "m" quy đổi 0,167 (đều là hàng dài 6000 mm) được đổi như vậy. Với bảng sửa tay gộp
   "m" vào "mét", file kết quả ghi **1 cây = 6 mét**.
3. **Khi** chạy công cụ, **thì** `GACH-8080-XO-VIEN` thành đơn vị "viên" của `GACH-8080-XO` (Gạch
   men 80x80 bán xô, đơn vị cơ bản m2) với quy đổi 1 viên = 0,64 m2.
4. **Khi** chạy công cụ, **thì** combo `TON-HS-SV-4D` (Tôn lạnh Hoa Sen AZ100, 0.40mm, 9 sóng vuông,
   đơn vị m, gộp thành mét) thành hàng chế biến có nguyên liệu `TON-HS-PHANG-4D`, 1 mét nguyên liệu
   cho 1 mét.
5. **Khi** chạy công cụ, **thì** đơn vị viết khác hoa thường được gộp ("cây"/"Cây" là một): 31 cách
   viết còn 23 đơn vị. Báo cáo liệt kê các đơn vị và số hàng dùng mỗi đơn vị để chủ gộp thêm (vd
   "m" vào "mét") bằng bảng sửa tay; với bảng sửa tay trong repo còn 22 đơn vị.
6. **Khi** bảng sửa tay ghi `QUE-HAN-CAY`: 1 hộp = 140 cây, **thì** file kết quả có hàng `QUE-HAN`
   (đơn vị cơ bản hộp) với đơn vị "cây", quy đổi 1 hộp = 140 cây, thay cho 0,007 của KiotViet.
7. **Khi** chạy lại công cụ trên file xuất mới hơn với cùng bảng sửa tay, **thì** mọi sửa tay được
   áp lại, chủ không phải sửa lại lần nào.
8. **Khi** file vào không phải file danh sách sản phẩm KiotViet (thiếu cột), **thì** công cụ dừng và
   nói rõ thiếu cột nào.

---

### Câu chuyện 2 - Nhập và xuất danh mục theo mẫu của hệ thống (Ưu tiên: P1)

Người có quyền sửa danh mục chọn file theo mẫu, hệ thống cho xem trước (bao nhiêu hàng thêm, sửa,
không đổi; dòng lỗi và lý do), xác nhận thì ghi. Danh mục cũng xuất ra được đúng mẫu đó để sửa hàng
loạt rồi nhập lại.

**Vì sao ưu tiên này**: đây là đường đưa danh mục vào hệ thống lúc đầu và cách sửa nhiều hàng một
lúc về sau.

**Kiểm độc lập**: nhập file do công cụ tạo vào hệ thống trống; xuất ra; nhập lại.

**Đổi từ đặc tả 010 (anh Dũng chốt 28/12/2026, bản 0.11.0)**: nút "Xuất Excel" ở trang Hàng hóa ra **bảng đang
xem** (cột đang hiện, luôn kèm 4 cột bắt buộc; luật đủ ở specs/010-bao-cao/spec.md câu chuyện 6), không còn xuất
đủ cột mẫu. Muốn sửa trường nào thì thêm cột đó vào file (tên cột xem ở file mẫu, tiêu chí 10). Nhập file:
- Cột không bắt buộc **không có trong file** thì trường đó của mọi hàng trong file **giữ nguyên** (trước: cột giá
  đã vậy; nay mọi cột). Cột có trong file mà ô trống thì vẫn như cũ: trường đó thành trống.
- Không có cột Đơn vị thì đơn vị quy đổi của hàng giữ nguyên; có cột Đơn vị thì như cũ (đơn vị theo các dòng).
- Cột chỉ xem do file xuất thêm vào (Tồn, Giá vốn, Đang đặt, Kiểm lần cuối, Ngày thêm, Nhãn) bỏ qua, xem trước ghi
  một dòng "Các cột chỉ xem, không nhập: …".
- Tiêu chí 3 hiểu là: xuất với bất kỳ bộ cột nào rồi nhập lại chính file đó → 0 thêm, 0 sửa. Thêm tiêu chí 16.

**Tiêu chí nghiệm thu**:

1. **Khi** nhập file do công cụ tạo từ file mẫu vào hệ thống chưa có hàng, **thì** xem trước báo
   2.356 hàng thêm mới; xác nhận xong danh mục có đúng 2.356 hàng.
2. **Khi** nhập xong, **thì** hàng `SH-2X4-12` có: tên "Sắt hộp chữ nhật mạ kẽm Cường Phát", nhóm
   SẮT THÉP > SẮT HỘP, thương hiệu "DST Cường Phát Sài Gòn", thuộc tính KÍCH THƯỚC 20x40mm, ĐỘ DÀY
   1.2mm, CHIỀU DÀI 6000mm, đơn vị cơ bản "cây", đơn vị "mét" (1 cây = 6 mét), trọng lượng 5,94 kg/cây.
3. **Khi** xuất danh mục rồi nhập lại chính file đó, **thì** xem trước báo 0 thêm, 0 sửa.
4. **Khi** sửa trong file xuất trọng lượng của `SH-2X4-14` từ 6,87 thành 6,9 rồi nhập, **thì** xem
   trước báo 1 hàng sửa, chỉ rõ trường và giá trị cũ, mới; hàng khác không đổi.
5. **Khi** file nhập không có một hàng đang có trong danh mục, **thì** hàng đó giữ nguyên (nhập
   không tự ngừng, không tự xóa hàng).
6. **Khi** file có dòng lỗi (thiếu mã, mã trùng trong file, nguyên liệu không có, ~~nguyên liệu là
   hàng chế biến~~ nguyên liệu tạo vòng, một nguyên liệu ghi hai lần cho cùng hàng), **thì** xem trước liệt kê từng dòng lỗi và lý do, và không ghi gì
   cho tới khi người nhập chọn "bỏ qua các dòng lỗi" hoặc sửa file.
7. **Khi** hủy ở bước xem trước, hoặc lỗi giữa chừng khi ghi, **thì** danh mục y như trước khi nhập.
8. **Khi** nhập xong, **thì** nhật ký ghi lần nhập (ai, lúc nào, tên file, số hàng thêm, sửa, bỏ
   qua) và từng thay đổi của từng hàng.
9. **Khi** file dùng nhóm hàng, thương hiệu, đơn vị, tên thuộc tính chưa có trong hệ thống, **thì**
   hệ thống tự tạo mới khi xác nhận, và xem trước liệt kê riêng từng tên sẽ tạo kèm số hàng dùng tên
   đó (để thấy tên gõ sai, vd "Hoa Sem"). Nhập file do công cụ tạo vào hệ thống trống thì xem trước báo
   tạo mới 121 nhóm (100 nhóm cuối và 21 nhóm cha), 29 thương hiệu, 22 đơn vị, 23 thuộc tính.
10. **Khi** bấm "Tải file mẫu" ở trang Nhập file, **thì** tải về file 1 trang, cột bắt buộc có dấu
    `*`, có dòng ví dụ (mã `VD-…`) cho từng trường hợp trong contracts/mau-nhap-danh-muc.md; nhập
    nguyên file đó thì 0 dòng lỗi, xem trước báo thêm đúng các hàng `VD-…`.
11. **Khi** dòng đơn vị của `SH-2X4-12` để trống cột thông tin hàng, hoặc chép y hệt dòng hàng,
    **thì** nhập được như nhau; **khi** dòng đơn vị ghi Tên hàng khác dòng hàng, **thì** xem trước báo
    lỗi đúng dòng đó, chỉ rõ cột.
12. **Khi** file có 2 trang, **thì** báo lỗi "File mẫu chỉ có 1 trang"; **khi** tiêu đề cột bỏ dấu
    `*`, **thì** vẫn đọc được; **khi** thiếu cột `Tên hàng`, **thì** báo thiếu cột đó.
13. **Khi** bấm "Nhập file" ở trang danh sách hàng, **thì** popup nhập file mở trên trang đó (không
    chuyển trang); chọn file, xem trước, xác nhận đều trong popup; xác nhận xong popup đóng và danh
    sách tải lại. Bấm ra ngoài popup không đóng; bấm ✕ hoặc "Hủy" ở bước xem trước thì hủy lần nhập
    như tiêu chí 7.
14. **Khi** cột Hình ảnh có link ngoài (vd ảnh KiotViet), **thì** khi xác nhận hệ thống chép ảnh về
    kho ảnh của mình; link không tải được thì xem trước liệt kê dòng đó với lời báo "không tải được
    ảnh", hàng vẫn nhập được (không có ảnh đó). Nhập lại file xuất từ hệ thống thì không chép lại ảnh
    đã có (tiêu chí 3 vẫn 0 sửa).
    *Sửa 14/12/2026 (anh Dũng duyệt):* hàng đã có ảnh mà có link trong file tải không được thì
    **giữ nguyên ảnh cũ** của hàng (xem trước vẫn báo link lỗi). Ô Hình ảnh để trống thì **không đổi**
    ảnh của hàng (không xóa). Muốn bỏ ảnh của hàng thì làm ở màn hình sửa hàng.
15. **Khi** file có hàng chế biến `VD-TON-HS-4D-MANG` (máng xối) với dòng hàng ghi Nguyên liệu
    `VD-TON-HS-4D-SV`, Số lượng 0.5 và một dòng cùng mã ngay dưới chỉ ghi Nguyên liệu `VD-TON-HS-3D`,
    Số lượng 0.2, **thì** hàng nhập vào có 2 nguyên liệu (một trong đó là hàng chế biến); xuất rồi
    nhập lại thì 0 sửa. **Khi** hai hàng trong file làm nguyên liệu của nhau, **thì** xem trước báo lỗi
    vòng ở cả hai dòng (thêm 15/12/2026).
16. *(010)* **Khi** tắt hết cột tùy chọn, xuất danh mục, thêm cột `Giá lẻ` vào file và sửa giá `SH-2X4-12` rồi
    nhập, **thì** xem trước báo đúng 1 hàng sửa (chỉ Giá lẻ); thương hiệu, thuộc tính, trọng lượng, mô tả, ảnh, đơn
    vị quy đổi của mọi hàng giữ nguyên; xem trước ghi các cột chỉ xem nếu file có.

---

### Câu chuyện 3 - Xem và tìm hàng (Ưu tiên: P1)

Chủ, quản lý, thu ngân mở danh mục, lọc theo nhóm, thương hiệu, trạng thái, loại hàng, thuộc tính,
ngày thêm hàng; tìm theo mã, mã cũ, mã
vạch, tên và thuộc tính gõ không dấu; mở một hàng để xem đủ thông tin.

**Vì sao ưu tiên này**: phải xem được để kiểm danh mục đã khớp KiotViet chưa trước khi làm tiếp.

**Kiểm độc lập**: với danh mục đã nhập từ file mẫu, tìm và lọc, so với file.

**Tiêu chí nghiệm thu**:

1. **Khi** gõ "sat hop 20x40", **thì** ra đúng 7 hàng: 6 cây sắt hộp 20x40mm (`SH-2X4-12`,
   `SH-2X4-14`, `SH-DA-2X4-12`, `SH-DA-2X4-14`, `SH-HP-2X4-12`, `SH-HP-2X4-14`) và đầu bịt sắt hộp
   `BIT-20X40` (mỗi từ gõ vào phải có trong tên hoặc thuộc tính).
2. **Khi** gõ mã cũ `SH-2X4-12-MET`, **thì** ra hàng `SH-2X4-12`, kèm ghi chú "mã cũ của đơn vị mét".
3. **Khi** lọc nhóm SẮT THÉP, **thì** thấy hàng của mọi nhóm con (SẮT HỘP, SẮT ỐNG, SẮT VẰN…).
4. **Khi** mở hàng `SH-2X4-12`, **thì** thấy đơn vị và quy đổi, thuộc tính, và 18 hàng cùng loại
   "Sắt hộp chữ nhật mạ kẽm Cường Phát" (gồm chính nó), phân biệt bằng kích thước, độ dày.
5. **Khi** mở hàng `TON-HS-PHANG-4D`, **thì** thấy 3 hàng chế biến dùng nó làm nguyên liệu: tôn 9 sóng
   vuông, sóng la phông, sóng ngói 0.40mm.
6. **Khi** gõ "tôn" hoặc "ton", **thì** hàng có mã bắt đầu `TON` lên đầu; tiếp theo hàng có tên bắt
   đầu bằng chữ "tôn"; rồi hàng có chữ "tôn" ở giữa tên (`DINH-MU-5P` Đinh mũ lợp tôn); cuối cùng hàng
   chỉ có chữ chứa "ton" (`CHEN-MAI-BT-1T` Đá mài bê tông). Số hàng ra không đổi so với trước.
7. **Khi** gõ có dấu, **thì** hàng có đúng chữ có dấu đó xếp trước hàng chỉ khớp khi bỏ dấu: gõ "đá"
   thì `CHEN-MAI-BT-1T` Đá mài bê tông xếp trước `GACHONG-DALU` gạch ống da lu (gõ "da" thì cả hai cùng
   ra, khớp không dấu).
8. **Khi** mở danh sách không gõ tìm, **thì** 18 hàng "Sắt hộp chữ nhật mạ kẽm Cường Phát" hiện
   thành một dòng nhóm gập, ghi "18 hàng"; bấm vào thì 18 hàng xổ ra ngay dưới, bấm lại thì gập.
9. **Khi** gõ "sat hop 20x40", **thì** vẫn ra đúng 7 hàng như tiêu chí 1, nằm dưới 4 dòng nhóm đang
   mở: `SH-13X26-9`, `SH-DA-13X26-9`, `SH-HP-13X26-9` mỗi nhóm "khớp 2/18" kèm nút "Xem cả 18", và
   `BIT-14X14` "khớp 1/17"; nhóm đứng ở vị trí của hàng khớp tốt nhất trong nhóm (FR-004).
10. **Khi** gõ mã nhóm cùng loại `SH-13X26-9`, **thì** ra cả 18 hàng của nhóm đó dưới dòng nhóm mở sẵn.
11. **Khi** bấm dòng `SH-2X4-12`, **thì** ngay dưới dòng mở phần chi tiết (đủ thông tin như tiêu chí 4)
    có các tab Thông tin, Đơn vị quy đổi, Hàng cùng loại, Chế biến, Lịch sử thay đổi, không chuyển
    trang; bấm lại dòng đó thì đóng. ~~Nút "Mở trang riêng" mở `/products/{id}`.~~ Sửa 14/12/2026:
    không còn trang riêng; người có quyền sửa danh mục thấy nút "Sửa" mở popup sửa (tiêu chí 4.9),
    người khác không thấy nút này.
12. **Khi** mở danh sách, **thì** bên trái có thanh lọc với các mục: Nhóm hàng (cây nhóm, ~~chọn một
    nhóm~~ sửa 17/12/2026: chọn nhiều nhóm, xem "Thanh lọc bên trái"; gồm nhóm con), Thương hiệu (tick nhiều), Trạng thái (Đang kinh doanh, Đã ngừng, Tất cả; quản
    trị viên có thêm Đã xóa), Loại hàng (hàng đặt, hàng chế biến), Thuộc tính (mỗi thuộc tính một mục,
    tick các giá trị), Ngày thêm hàng (Hôm nay, 7 ngày, 30 ngày, hoặc từ ngày đến ngày). Thanh lọc
    cuộn riêng, không cuộn theo danh sách.
13. **Khi** tick thương hiệu "DST Cường Phát Sài Gòn" rồi tick thêm giá trị "1.2mm" của thuộc tính ĐỘ
    DÀY, **thì** mỗi lần tick danh sách lọc lại ngay (không bấm nút) và chỉ còn hàng thỏa cả hai: trong
    một mục tick nhiều là "hoặc", giữa các mục là "và". Bộ lọc dùng chung với ô tìm. Địa chỉ trang ghi
    lại các lựa chọn: tải lại trang hoặc gửi link cho người khác thì thấy đúng danh sách đó. Bấm "Bỏ
    lọc" thì về danh sách hàng đang kinh doanh, không lọc.
14. **Khi** chọn trạng thái "Đã xóa" (quản trị viên), **thì** danh sách chỉ hiện hàng đã xóa; bấm một
    dòng thì phần chi tiết hiện như hàng thường, có dòng ghi đã xóa lúc nào. Người không phải quản trị
    viên không thấy lựa chọn này, gửi thẳng địa chỉ có lựa chọn này thì vẫn không thấy hàng đã xóa.

---

### Câu chuyện 4 - Thêm và sửa hàng (Ưu tiên: P2)

Người có quyền sửa danh mục thêm hàng mới hoặc sửa từng hàng trên màn hình.

**Vì sao ưu tiên này**: cửa hàng thêm hàng mới hằng tuần; lúc đầu KiotViet vẫn là nơi nhập liệu
chính nên việc này cần sau câu chuyện 1–3.

**Kiểm độc lập**: thêm, sửa vài hàng rồi kiểm khi xem, khi tìm, và trong nhật ký.

**Tiêu chí nghiệm thu**:

1. **Khi** thêm hàng mới với mã đã có, hoặc trùng một mã cũ (vd `SH-2X4-12`, `SH-2X4-12-MET`),
   **thì** hệ thống từ chối và báo trùng với hàng nào.
2. **Khi** thêm đơn vị "mét" cho sắt ống `SO-60-14` (đơn vị cơ bản "cây") với 1 cây = 6 mét, **thì**
   12 mét quy ra đúng 2 cây, và 2 cây quy ra đúng 12 mét.
3. **Khi** thêm sắt hộp 20x40 dày 1.6mm vào nhóm cùng loại của `SH-2X4-12`, **thì** hàng mới có cùng
   tên, nhóm, thương hiệu, chỉ khác mã và thuộc tính ĐỘ DÀY.
4. **Khi** thêm vào nhóm cùng loại đó một hàng trùng toàn bộ thuộc tính với `SH-2X4-12`, **thì** hệ
   thống từ chối.
5. ~~**Khi** tạo hàng chế biến có nguyên liệu là chính nó hoặc là một hàng chế biến khác, **thì** hệ
   thống từ chối (chế biến một bước).~~ Sửa 15/12/2026 (anh Dũng): **khi** tạo hàng chế biến có nguyên
   liệu là hàng chế biến khác (vd máng xối làm từ tôn chẻ `TON-HS-SV-4D`), **thì** được; **khi**
   nguyên liệu là chính nó, hoặc tạo vòng (A làm từ B và B làm từ A, kể cả qua nhiều bước), **thì** hệ
   thống từ chối, báo các mã trong vòng.
6. **Khi** đánh dấu `GACH-3060-POR` (Gạch porcelain 30x60, mẫu theo đơn) là hàng đặt, **thì** hàng
   hiện nhãn "hàng đặt" khi xem và khi tìm.
7. **Khi** sửa tên, nhóm, quy đổi, trọng lượng của một hàng, **thì** nhật ký ghi ai, lúc nào, trường
   nào, giá trị cũ, giá trị mới.
8. **Khi** người không có quyền sửa danh mục gửi yêu cầu thêm, sửa, ngừng, xóa, nhập file, **thì**
   máy chủ từ chối, kể cả khi gửi thẳng không qua giao diện.
9. **Khi** bấm "+ Thêm hàng" ở trang danh sách, hoặc "Sửa" ở phần chi tiết của một dòng, **thì** form
   mở trong popup có thanh cuộn riêng; **khi** lưu mà có ô sai (vd trùng mã), **thì** popup không
   đóng, lỗi hiện đỏ ngay dưới ô đó, các ô đã gõ giữ nguyên; lưu được thì popup đóng và dòng hàng trong
   danh sách cập nhật.
10. **Khi** tải lên ảnh JPEG, PNG hoặc WebP (tối đa 10 MB) cho `SH-2X4-12`, **thì** danh sách hiện ảnh
    nhỏ, phần chi tiết hiện ảnh lớn; file khác loại hoặc lớn hơn thì báo lỗi ngay ô ảnh. Nhật ký ghi
    thêm, bỏ ảnh. **Khi** người chưa đăng nhập mở thẳng địa chỉ ảnh, **thì** bị từ chối.
11. **Khi** hàng chưa có ảnh, hoặc ảnh của hàng không tải được (vd tệp trong kho bị mất), **thì** ô ảnh
    hiện hình giữ chỗ cùng kích thước với ảnh thật; dòng hàng không cao thấp hơn dòng có ảnh, bố cục
    trang không lệch.
12. **Khi** bấm "+ Thêm hàng" và chọn "Hàng chế biến", **thì** popup "Thêm hàng chế biến" có khung
    Nguyên liệu; chọn "Hàng thường" hoặc "Hàng đặt" thì form không có khung đó. Lưu hàng chế biến
    thiếu mã nguyên liệu hoặc số lượng thì báo lỗi ngay ô; lưu từ form "Hàng đặt" thì hàng hiện nhãn
    "hàng đặt" (thêm 15/12/2026).
13. **Khi** mở Sửa `GACH-3060-POR` rồi đổi Loại hàng sang "Hàng chế biến", **thì** form hiện khung
    Nguyên liệu, các ô đã gõ giữ nguyên, chưa lưu gì; **khi** mở Sửa `TON-DASC-DD-SLP-35D` (chế biến)
    rồi đổi sang "Hàng thường" và lưu, **thì** hàng không còn nguyên liệu, nhật ký ghi bỏ nguyên liệu.
14. **Khi** lưu (qua form, gửi thẳng, hoặc nhập file) một hàng vừa có nguyên liệu vừa đánh dấu hàng
    đặt, **thì** hệ thống từ chối: một hàng chỉ một loại (FR-039).
15. **Khi** mở form thêm hàng, **thì** bảng thuộc tính và bảng đơn vị mỗi bảng có 1 dòng, nút ✕ xám,
    không có cột Mã cũ; bấm "+ Thêm thuộc tính" thì có thêm dòng, ✕ bấm được; **khi** mở Sửa `SH-2X4-12`,
    **thì** bảng có đúng 3 thuộc tính, 1 đơn vị "m" kèm mã cũ `SH-2X4-12-MET`, không có dòng trống
    (thêm 15/12/2026).
16. **Khi** ở form thêm hàng chọn 2 ảnh PNG một lần rồi lưu, **thì** hàng mới có 2 ảnh; **khi** lưu lỗi
    (vd trùng mã), **thì** 2 ảnh vẫn hiện trong form. **Khi** chọn một lần 1 ảnh đúng và 1 tệp không
    phải ảnh, **thì** ảnh đúng được nhận, tệp sai báo lỗi ở ô ảnh. **Khi** hàng đã có 10 ảnh mà tải thêm,
    **thì** bị từ chối, báo "tối đa 10 ảnh" (thêm 15/12/2026).
17. **Khi** ở form hàng chế biến gõ "ton phang" vào ô nguyên liệu, **thì** danh sách gợi ý có
    `TON-DASC-DD-PHANG-35D` kèm tên, ~~không có hàng chế biến nào (vd `TON-DASC-DD-SLP-35D`)~~; bấm chọn thì
    ô ghi mã đó và hiện tên hàng (thêm 15/12/2026). Sửa 15/12/2026: gợi ý có cả hàng chế biến; khi sửa
    `TON-HS-PHANG-4D` thì gợi ý không có `TON-HS-SV-4D` (đang làm từ nó, chọn sẽ thành vòng).
18. **Khi** ở form hàng chế biến bấm "+ Thêm nguyên liệu", chọn 2 nguyên liệu khác nhau kèm số lượng
    rồi lưu, **thì** hàng có đủ 2 nguyên liệu, mở Sửa thấy 2 dòng; ✕ một dòng rồi lưu thì còn 1, nhật
    ký ghi nguyên liệu cũ, mới. **Khi** chọn cùng một nguyên liệu ở 2 dòng, **thì** báo lỗi trùng
    nguyên liệu (thêm 15/12/2026).

---

### Câu chuyện 5 - Ngừng kinh doanh, xóa, đổi mã, đổi tên (Ưu tiên: P2)

Hàng không bán nữa thì ngừng kinh doanh. Hàng nhập sai thì xóa. Đổi mã, đổi tên không làm mất dấu.

**Vì sao ưu tiên này**: KiotViet đang có mã chưa chuẩn (vd `satD10-vas` bên cạnh `SAT-VAN-PMN-D10`);
chuẩn hóa mã tiếp tục sau khi chuyển. Hóa đơn cũ (QT-04) dùng mã cũ nên mã cũ phải tra được.

**Kiểm độc lập**: ngừng, xóa, đổi mã, đổi tên vài hàng; kiểm tìm, xem, nhật ký.

**Tiêu chí nghiệm thu**:

1. **Khi** ngừng kinh doanh `satD10-vas`, **thì** hàng không còn trong kết quả tìm mặc định, vẫn
   thấy khi lọc "đã ngừng", và cho kinh doanh lại được.
2. **Khi** đổi mã `satD10-vas` thành `SAT-VAN-VAS-D10`, **thì** tìm `satD10-vas` vẫn ra hàng này (ghi
   "mã cũ"), và không tạo được hàng mới với mã `satD10-vas`.
3. **Khi** đổi tên một hàng, **thì** tên cũ còn trong nhật ký; chứng từ lập trước đó (có từ đặc tả #4)
   vẫn hiện tên lúc lập (constitution IV).
4. **Khi** xóa một hàng vừa thêm nhầm, chưa có chứng từ nào, **thì** người dùng không còn thấy hàng
   đó ở bất kỳ đâu (danh mục, tìm, lọc "đã ngừng"); quản trị viên thấy nó trong mục "đã xóa", xem
   được ai xóa, lúc nào ~~, và khôi phục được~~ và lịch sử thay đổi, nhưng không khôi phục được
   (Sửa 16/12/2026 (anh Dũng chốt): khôi phục để bản sau).
5. **Khi** xóa một hàng đã có chứng từ (từ đặc tả #4 trở đi, gồm hóa đơn cũ nhập theo QT-04), **thì**
   hệ thống từ chối và gợi ý ngừng kinh doanh.
6. **Khi** xóa `TON-HS-PHANG-4D` đang là nguyên liệu của hàng chế biến, **thì** hệ thống từ chối và
   liệt kê các hàng chế biến đó. **Khi** ngừng kinh doanh nó, **thì** hệ thống cảnh báo và liệt kê
   các hàng chế biến còn kinh doanh trước khi cho ngừng.
7. **Khi** đã xóa một hàng, **thì** mã của nó dùng lại được cho hàng mới; ~~**khi** khôi phục hàng đã
   xóa mà mã đã có hàng khác dùng, **thì** hệ thống bắt đổi mã trước khi khôi phục.~~ Sửa 16/12/2026 (anh Dũng chốt):
   bỏ khôi phục.

### Câu chuyện 6 - Đăng nhập an toàn (Ưu tiên: P1)

Chỉ người có tài khoản vào được hệ thống; người lạ không đoán được mật khẩu; tài khoản bị khóa hoặc
đổi mật khẩu thì các máy đang đăng nhập bằng nó bị đẩy ra.

**Vì sao ưu tiên này**: hệ thống chạy trên Internet (Cloud Run), ai có đường dẫn cũng mở được trang
đăng nhập. Danh mục chưa có giá vốn nhưng các đặc tả sau có (constitution X).

**Kiểm độc lập**: gửi thẳng yêu cầu đăng nhập sai nhiều lần, đổi mật khẩu, khóa tài khoản; kiểm
phiên, nhật ký đăng nhập, tiêu đề trả về.

**Tiêu chí nghiệm thu**:

1. **Khi** từ một địa chỉ mạng gõ sai mật khẩu của một tên đăng nhập 5 lần liên tiếp trong 15 phút,
   **thì** tên đó tạm khóa 15 phút **ở địa chỉ mạng đó**: gõ đúng mật khẩu cũng không vào được; lời
   báo chung chung "Đăng nhập tạm khóa, thử lại sau." giống nhau dù tên đăng nhập có hay không có, không
   nói khóa vì đâu, bao lâu, ở địa chỉ nào (không
   lộ tên nào tồn tại).
2. **Khi** tên `chu` đang tạm khóa ở địa chỉ mạng A, **thì** `chu` ở địa chỉ B vẫn đăng nhập được
   (nếu tài khoản chưa bị chặn máy lạ theo tiêu chí 6.9), và tên khác (vd `thungan`) ở chính địa chỉ
   A vẫn đăng nhập được. Đổi sang tên khác thì mỗi tên đếm riêng; không có khóa cả địa chỉ mạng.
3. **Khi** đăng nhập đúng, **thì** đếm lần sai của tài khoản về 0, và hệ thống cấp phiên mới (mã phiên
   cũ trong trình duyệt, nếu có, không dùng được nữa).
4. **Khi** chủ đổi mật khẩu một tài khoản hoặc khóa tài khoản đó, **thì** mọi phiên đang mở của tài
   khoản đó hết hiệu lực ngay (lần bấm kế tiếp phải đăng nhập lại).
5. **Khi** đặt mật khẩu ngắn hơn 10 ký tự, trùng tên đăng nhập, hoặc nằm trong danh sách mật khẩu hay
   bị đoán (vd `12345678`, `password`, `thuantien`), **thì** hệ thống từ chối và nói lý do.
6. **Khi** đăng nhập thành công, sai, hoặc bị chặn vì khóa tạm, **thì** nhật ký đăng nhập ghi: tên
   đăng nhập đã gõ, lúc nào, địa chỉ mạng, kết quả. Không ghi mật khẩu. Chủ xem được nhật ký này.
7. **Khi** để trình duyệt không thao tác quá 12 giờ, hoặc quá 7 ngày kể từ lúc đăng nhập dù vẫn
   dùng, **thì** phiên hết hạn và phải đăng nhập lại.
8. **Khi** trang khác (không phải hệ thống) nhúng trang của hệ thống vào khung, hoặc gửi biểu mẫu
   giả sang hệ thống, **thì** trình duyệt không hiện và máy chủ từ chối.
9. **Khi** tên `chu` bị gõ sai tổng cộng 10 lần trong 1 giờ từ nhiều địa chỉ khác nhau (vd đổi VPN),
   **thì** trong 1 giờ kể từ lần sai thứ 10, mọi máy lạ không đăng nhập được `chu` (cùng lời báo tạm
   khóa, gõ đúng cũng không vào), còn máy quen của `chu` vẫn đăng nhập được.
10. **Khi** đăng nhập đúng trên một máy, **thì** máy đó thành máy quen của đúng tài khoản đó trong 1
   năm kể từ lần đăng nhập đúng gần nhất (máy quen của `thungan` không là máy quen của `chu`). **Khi**
   chủ đổi mật khẩu hoặc khóa một tài khoản, **thì** mọi máy quen của tài khoản đó thành máy lạ.
11. **Khi** máy lạ bị chặn theo tiêu chí 6.9, **thì** nhật ký đăng nhập ghi "Bị chặn: tài khoản đang
   bị dò, chỉ máy quen vào được".

---

### Trường hợp biên

- Quy đổi KiotViet làm tròn: 0,167 (1/6) ở 67 đơn vị "m"; 0,007 ở que hàn. Công cụ đổi 0,167 cho
  hàng dài 6000 mm; còn lại theo bảng sửa tay. Báo cáo liệt kê mọi quy đổi (26 giá trị) để chủ xem.
- Tên nhóm có khoảng trắng thừa ("TÔN - MÁI >>TÔN LẠNH"): công cụ bỏ khoảng trắng đầu cuối.
- Nhóm hàng có 1, 2 hoặc 3 cấp (10, 1.615, 905 dòng).
- Trọng lượng bằng 0 hoặc trống (1.475 dòng): coi là chưa có trọng lượng, không phải 0 kg.
- Đơn vị quy đổi có mã vạch riêng (1 trường hợp trong file mẫu): mã vạch đi theo đơn vị đó.
- Cột giá bán, giá vốn, tồn kho, KH đặt, dự kiến hết hàng, tồn nhỏ nhất, lớn nhất có trong file
  KiotViet nhưng công cụ không đưa vào mẫu ở đặc tả này (giá: đặc tả #3; số tồn có từ đặc tả #7, tồn đầu kỳ từ KiotViet chuyển ở đặc tả #11).
- Trọng lượng của dòng đơn vị quy đổi trong KiotViet (vd 0,99198 kg/m) bị bỏ, vì hệ thống tính từ
  trọng lượng đơn vị cơ bản.

## Yêu cầu *(bắt buộc)*

### Yêu cầu chức năng

**Hàng hóa (HH-01)**

- **FR-001**: Mỗi hàng MUST có mã (duy nhất, không phân biệt hoa thường, lưu và hiển thị in hoa),
  tên, nhóm, đơn vị cơ bản; MAY có mã vạch (duy nhất nếu có), thương hiệu, hình ảnh (một hoặc nhiều,
  giữ thứ tự, FR-038), mô tả, trọng lượng.
- **FR-002**: Nhóm hàng MUST là cây nhiều cấp (ít nhất 3 cấp). Lọc theo một nhóm thì gồm nhóm con. Sửa 17/12/2026: lọc chọn được nhiều nhóm,
  ra hàng thuộc bất kỳ nhóm nào đã chọn (kể cả nhóm con của chúng).
- **FR-003**: Thương hiệu MUST là danh sách chọn, thêm mới được.
- **FR-004**: Danh mục MUST tìm được theo mã, mã cũ, mã vạch, tên và giá trị thuộc tính, gõ có dấu
  hay không dấu đều ra; lọc theo nhóm, thương hiệu, trạng thái (đang kinh doanh, đã ngừng, hàng
  đặt, hàng chế biến), và (sửa 14/12/2026) giá trị thuộc tính, ngày thêm hàng (tiêu chí 3.12–3.14). Kết quả xếp theo độ khớp, cùng mức thì theo mã: (1) đúng mã, mã cũ, mã vạch;
  (2) đầu mã (bỏ dấu chữ gõ vào trước khi dò mã); (3) tên bắt đầu bằng từ gõ đầu tiên và có đủ các từ
  gõ vào, mỗi từ là trọn một chữ trong tên; (4) tên có đủ các từ, mỗi từ là trọn một chữ; (5) tên và
  thuộc tính có đủ các từ, mỗi từ là trọn một chữ; (6) còn lại (từ gõ vào nằm bên trong một chữ khác,
  vd "ton" trong "tông"). Ở mức 3, 4: từ gõ có dấu phải đúng dấu; từ gõ không dấu khớp cả chữ có dấu.
  Gõ đúng mã nhóm cùng loại thì ra cả nhóm, ngay sau mức (1) (mã nhóm KiotViet thường trùng mã một
  hàng trong nhóm; hàng đúng mã vẫn đứng đầu). Danh sách gom hàng theo nhóm cùng loại (quyết
  định giao diện 14/12/2026): không tìm thì một dòng nhóm gập; có tìm thì nhóm đứng ở vị trí hàng khớp
  tốt nhất của nhóm, dưới là các hàng khớp theo thứ tự trên. Số hàng ra là số hàng, không tính dòng
  nhóm.

**Đơn vị tính (HH-02)**

- **FR-005**: Mỗi hàng MUST có một đơn vị cơ bản và MAY có thêm đơn vị quy đổi. Đơn vị quy đổi
  không có mã riêng; MAY có mã vạch riêng (duy nhất) và mã cũ.
- **FR-006**: Tên đơn vị MUST lấy từ danh sách đơn vị chung của cửa hàng. Tên đơn vị lưu và hiển
  thị viết thường (quyết định 13/12/2026).
- **FR-007**: Quy đổi MUST lưu dạng "1 [đơn vị lớn] = N [đơn vị nhỏ]", N là số thập phân chính xác
  (vd 1 cây = 6 mét, 1 hộp = 140 cây, 1 viên = 0,64 m2). KHÔNG dùng số thực dấu phẩy động.
- **FR-008**: Mọi phép quy đổi MUST đi qua một chỗ duy nhất (constitution V). Quy đổi một số lượng
  sang đơn vị khác rồi quy ngược lại MUST ra đúng số ban đầu.

**Hàng cùng loại, thuộc tính (HH-03)**

- **FR-009**: Hàng MAY thuộc một nhóm hàng cùng loại. Các hàng trong nhóm có chung tên, nhóm,
  thương hiệu và phân biệt bằng thuộc tính.
- **FR-010**: Tên thuộc tính MUST lấy từ danh sách thuộc tính chung (file mẫu có 23 loại: ĐỘ DÀY,
  MÀU, CHIỀU DÀI, SÓNG, KÍCH THƯỚC, ĐƯỜNG KÍNH…), thêm mới được. Giá trị thuộc tính là chữ tự do.
- **FR-011**: Trong một nhóm cùng loại MUST không có hai hàng trùng toàn bộ thuộc tính.

**Hàng chế biến (HH-04)** ~~một bước~~

- **FR-012**: Hàng MAY là hàng chế biến: có ~~đúng một nguyên liệu (một hàng khác, không phải hàng chế
  biến)~~ **một hoặc nhiều nguyên liệu** (sửa 15/12/2026, anh Dũng), mỗi nguyên liệu là một hàng khác
  (được là hàng chế biến), không trùng nhau, kèm tỷ lệ "1 [đơn vị cơ bản hàng chế biến] cần N [đơn
  vị cơ bản nguyên liệu]". Nguyên liệu MUST không tạo vòng (hàng không được làm, trực tiếp hay qua
  nhiều bước, từ chính nó). ~~Hàng chế biến không giữ tồn; bán hàng chế biến thì trừ nguyên liệu.~~
  Sửa 15/12/2026 (anh Dũng duyệt): hàng chế biến **có tồn** như mọi hàng (vd tôn chẻ làm dư nằm lại
  kho, sau làm máng xối, hộp chụp đầu). Bán mà còn tồn thì trừ tồn; hết tồn mà làm ngay lúc bán (cán
  sóng tại chỗ) thì trừ nguyên liệu theo công thức; làm sẵn để trữ thì ghi bằng phiếu chế biến (trừ
  nguyên liệu, cộng thành phẩm; nối với phiếu cắt SX-01). Áp dụng ở đặc tả bán hàng, kho. Hệ số hao
  ~~để GĐ2 (SX-02)~~ (sửa 15/12/2026): MUST có trước bản cho nhân viên dùng thật; ô nhập ở khung
  Nguyên liệu của form hàng chế biến; cách tính (phần trăm hay số cụ thể, trừ nguyên liệu lúc bán thế
  nào) hỏi anh Dũng khi làm (docs/yeu-cau.md, câu hỏi mở); hao ghi theo từng nguyên liệu. ~~Một nguyên liệu (quyết định 15/12/2026):
  sơn pha (base + tiền màu) đi theo đơn sơn pha riêng (SP-01–03), không là công thức trong danh mục;
  gặp hàng thật cần nhiều nguyên liệu thì thêm sau bằng migration mới.~~ Sơn pha vẫn đi theo đơn sơn
  pha riêng (SP-01–03). Công cụ chuyển đổi: combo KiotViet nhiều thành phần thành nhiều nguyên liệu.

**Trọng lượng, barem (HH-06)**

- **FR-013**: Hàng MAY có trọng lượng (kg trên 1 đơn vị cơ bản). Trọng lượng của đơn vị quy đổi MUST
  tính từ trọng lượng đơn vị cơ bản và quy đổi, không nhập riêng. Dùng cho quy đổi kg ↔ cây ↔ m ở
  đặc tả nhập hàng (NH-02).

**Hàng đặt (HH-07)**

- **FR-014**: Hàng MAY được đánh dấu "hàng đặt": cửa hàng không trữ sẵn, thường đặt theo đơn khách.
  ~~Không giữ tồn.~~ Sửa 15/12/2026 (anh Dũng): hàng đặt **vẫn có tồn** như hàng thường (nhập về cộng,
  giao trừ; khách không lấy, đặt dư thì nằm lại kho, bán bình thường). Khác hàng thường ở chỗ: hết tồn
  vẫn lên đơn được để đặt, không báo hết hàng (áp dụng ở đặc tả bán hàng, kho). Nhà cung cấp hay đặt
  của mỗi hàng (mọi loại) thêm ở đặc tả nhập hàng, nhà cung cấp. Công cụ chuyển đổi không tự đánh dấu;
  báo cáo liệt kê các hàng có chữ "theo đơn" trong tên để chủ đánh dấu.

- **FR-039** (15/12/2026): Mỗi hàng MUST thuộc đúng một loại: hàng thường, hàng chế biến (FR-012),
  hoặc hàng đặt (FR-014). Hàng chế biến MUST không đánh dấu hàng đặt (~~hàng chế biến không giữ tồn, lấy từ nguyên liệu~~ sửa 15/12/2026: hết tồn thì hàng chế biến làm từ nguyên liệu, hàng đặt thì đặt nhà cung cấp; hai cách khác nhau, một hàng một cách). Form thêm,
  sửa theo loại (mục "Form theo loại hàng").

- **FR-040** (15/12/2026): Mỗi hàng MUST có tối đa 10 ảnh khi thêm qua form hoặc tải lên. Hàng đã có
  nhiều hơn (nhập từ file) vẫn giữ, sửa được, chỉ không tải thêm.

**Ngừng kinh doanh, xóa, đổi mã, đổi tên (HH-08)**

- **FR-015**: Hàng MUST ngừng kinh doanh và cho kinh doanh lại được. Hàng ngừng không hiện trong tìm
  kiếm mặc định.
- **FR-016**: Hàng chưa có chứng từ nào MAY bị xóa. Xóa chỉ là đánh dấu (không xóa thật,
  constitution IV): người dùng không thấy hàng đã xóa ở đâu cả; quản trị viên (người có quyền sửa
  thiết lập, xem docs/tai-lieu-chot/phan-quyen.md) xem ~~và khôi phục~~ được (Sửa 16/12/2026 (anh Dũng chốt):
  0.1.0 không khôi phục, chỉ xem; khôi phục tính ở bản sau). Mã của hàng đã xóa được
  dùng lại.
- **FR-017**: Hàng có chứng từ, hoặc đang là nguyên liệu của hàng chế biến, MUST không xóa được.
- **FR-018**: Đổi mã hàng MUST giữ mã cũ làm mã tra cứu; mã cũ không cấp cho hàng khác. Chứng từ lưu
  tên, mã, đơn vị tại lúc lập (constitution IV).

**Công cụ chuyển từ KiotViet (HH-09)**

- **FR-019**: Công cụ MUST đọc file "Danh sách sản phẩm" xuất từ KiotViet (định dạng như file mẫu) và
  tạo file theo mẫu nhập của hệ thống, gồm: nhóm, mã, mã vạch, tên, thương hiệu, đơn vị cơ bản, đơn
  vị quy đổi (với mã KiotViet làm mã cũ), thuộc tính, nhóm cùng loại (từ cột "Mã HH liên quan"), hình
  ảnh, trọng lượng, hàng chế biến (từ combo, cột "Hàng thành phần"), đang kinh doanh. Cột "Mô tả"
  KHÔNG được chuyển (có giá vốn, xem "Quyết định khi lập kế hoạch").
- **FR-020**: Công cụ MUST tự xử lý: gộp đơn vị khác hoa thường thành bản viết thường; đổi mọi mã
  sang in hoa; bỏ khoảng trắng thừa; đổi quy đổi 0,167 thành "1 cây = 6 m" với hàng dài 6000 mm.
- **FR-021**: Công cụ MUST nhận một **bảng sửa tay** do chủ giữ (đổi tên, gộp đơn vị; sửa quy đổi theo
  mã; …) và áp lại mỗi lần chạy.
- **FR-022**: Công cụ MUST tạo báo cáo: số hàng, đơn vị, hàng chế biến, nhóm; mọi quy đổi đã đổi và
  còn lại; danh sách đơn vị và số hàng dùng; hàng nghi là hàng đặt; dòng lỗi và lý do.
- **FR-023**: Công cụ chỉ đọc file vào, không sửa file gốc; chạy được nhiều lần cho cùng kết quả.

**Nhập, xuất theo mẫu của hệ thống (HH-09)**

- **FR-024**: Hệ thống MUST xuất toàn bộ danh mục (trừ hàng đã xóa) ra file theo mẫu, và nhập được
  file theo mẫu đó.
- **FR-025**: Nhập MUST so theo mã: mã chưa có thì thêm; mã đã có thì cập nhật các trường khác đi;
  hàng không có trong file thì giữ nguyên.
- **FR-026**: Nhập MUST qua bước xem trước (số hàng thêm, sửa, không đổi; từng trường sửa; nhóm
  hàng, thương hiệu, đơn vị, tên thuộc tính sẽ tạo mới; dòng lỗi và lý do) và chỉ ghi khi người nhập
  xác nhận. Tên chưa có thì tự tạo mới (quyết định 13/12/2026). Nhập MUST là "đủ cả hoặc không gì cả".

**Quyền, nhật ký (liên quan QT-02, QT-08)**

- **FR-027**: Thêm, sửa, ngừng, xóa hàng và nhập file MUST cần quyền "Sửa danh mục hàng hóa", kiểm ở
  máy chủ. Quyền này được thêm vào bảng quyền mặc định ở docs/tai-lieu-chot/phan-quyen.md và chốt ở
  đặc tả #2. Tới khi có đặc tả #2, chỉ chức vụ chủ có quyền này.
- **FR-028**: Xem, tìm và xuất danh mục MUST mở cho mọi tài khoản đang làm việc (danh mục ở đặc tả
  này không có giá, giá vốn).
- **FR-029**: Mọi thay đổi danh mục MUST ghi nhật ký: ai, lúc nào, hàng nào, trường nào, giá trị cũ,
  giá trị mới (constitution IV).

**Bảo mật đăng nhập (PN-07, constitution X)**

- **FR-031**: Đăng nhập sai MUST bị giới hạn hai lớp: (1) cặp tên đăng nhập + địa chỉ mạng: 5 lần sai
  liên tiếp / 15 phút thì chặn cặp đó 15 phút; (2) cả tên đăng nhập: 10 lần sai / 1 giờ (mọi địa chỉ)
  thì chặn mọi máy lạ với tên đó 1 giờ, máy quen không bị chặn. Không khóa cả địa chỉ mạng. Máy quen:
  máy (cookie riêng) đã đăng nhập đúng tài khoản đó trong 1 năm qua; đổi mật khẩu, khóa tài khoản thì
  bỏ hết máy quen của tài khoản. Đếm lưu ở cơ sở dữ liệu (không
  mất khi khởi động lại máy chủ, đúng khi chạy nhiều máy chủ). Lời báo không lộ tên đăng nhập có tồn
  tại hay không.
- **FR-032**: Mật khẩu MUST dài ít nhất 10 ký tự, không trùng tên đăng nhập, không thuộc danh sách
  mật khẩu hay bị đoán; lưu băm bcrypt, không bao giờ lưu hoặc ghi log mật khẩu.
- **FR-033**: Đăng nhập thành công MUST cấp phiên mới. Phiên hết hạn sau 12 giờ không thao tác hoặc
  7 ngày kể từ lúc đăng nhập. Đăng xuất, đổi mật khẩu, khóa tài khoản MUST hủy phiên ở máy chủ (đổi
  mật khẩu, khóa tài khoản: hủy mọi phiên của tài khoản đó).
- **FR-034**: Đặc tả này cho chủ đổi mật khẩu, khóa, mở khóa tài khoản bằng lệnh quản trị
  (`thuantien user passwd|disable|enable`); màn hình quản lý tài khoản để đặc tả #2.
- **FR-035**: Hệ thống MUST ghi nhật ký đăng nhập (tiêu chí 6.6), chỉ thêm không sửa, và cho chủ xem
  ở trang "Nhật ký đăng nhập".
- **FR-036**: Mọi trang MUST gửi tiêu đề chặn nhúng khung, chặn đoán kiểu nội dung, hạn chế gửi
  đường dẫn sang trang khác; cookie phiên HttpOnly, SameSite, Secure khi chạy HTTPS; biểu mẫu ghi dữ
  liệu từ trang khác bị từ chối.

**Vận hành**

- **FR-037**: Máy chủ MUST ghi log vận hành: mỗi yêu cầu một dòng (giờ, tài khoản, phương thức, địa
  chỉ trang, mã kết quả, thời gian xử lý), mỗi lỗi một dòng kèm chi tiết. Log ra màn hình (Cloud Run tự
  lưu) và ra file theo ngày trong thư mục log (git bỏ qua), tự xóa file cũ hơn 30 ngày. Log không chứa
  mật khẩu, mã phiên, mã máy, nội dung biểu mẫu gửi lên (chuỗi hỏi của trang xem, như chữ tìm và bộ
  lọc, được ghi). Không ghi log vào cơ sở dữ liệu (nhật ký thay đổi và
  nhật ký đăng nhập vẫn ở cơ sở dữ liệu như cũ).

**Ảnh hàng (HH-01)**

- **FR-038**: Ảnh hàng MUST lưu trong kho ảnh của hệ thống, không chỉ lưu link ngoài. Mỗi ảnh lưu 2
  cỡ JPEG (nhỏ khoảng 200 điểm ảnh cho danh sách; lớn tối đa 1200 điểm ảnh để xem), bỏ file gốc. Nhận
  JPEG, PNG, WebP tối đa 10 MB. Ảnh từ link ngoài (KiotViet, Google Drive…) được chép về khi xác nhận
  nhập file; ghi lại link gốc để biết nguồn. Nhập file không bao giờ làm mất ảnh: ô trống hoặc link
  lỗi thì giữ ảnh đang có (tiêu chí 2.14). Ảnh trùng nội dung chỉ lưu một lần. Ảnh chỉ trả cho người
  đã đăng nhập. File xuất ghi địa chỉ ảnh trong hệ thống; nhập lại địa chỉ đó thì nhận ra ảnh đã có.
  Kho ảnh: Google Cloud Storage khi chạy thật (vài trăm MB, dưới 5.000 đ/tháng), thư mục trên máy khi
  phát triển. Ô ảnh trên mọi trang MUST có kích thước đặt trước; không có ảnh hoặc ảnh lỗi thì hiện
  hình giữ chỗ cùng kích thước (tiêu chí 4.11).

**Thiết lập (constitution XIII)**

- **FR-030**: Danh sách nhóm hàng, thương hiệu, đơn vị tính, tên thuộc tính là dữ liệu do người có
  quyền sửa danh mục chỉnh, không viết cứng. Đặc tả này không thêm thiết lập hệ thống nào khác.

### Thực thể chính

- **Hàng**: mã, tên, nhóm, thương hiệu, đơn vị cơ bản, trọng lượng, mô tả, hình ảnh, trạng thái
  (đang kinh doanh / đã ngừng / đã xóa), cờ hàng đặt.
- **Ảnh hàng**: thuộc một hàng, thứ tự, ảnh trong kho (2 cỡ, theo nội dung), link gốc nếu chép từ
  ngoài, ai thêm, lúc nào.
- **Đơn vị quy đổi**: thuộc một hàng; tên đơn vị (từ danh sách đơn vị), quy đổi "1 lớn = N nhỏ",
  mã vạch.
- **Nhóm hàng**: cây nhiều cấp.
- **Nhóm hàng cùng loại**: gom các hàng chung tên, khác thuộc tính.
- **Thuộc tính của hàng**: tên thuộc tính (từ danh sách) + giá trị.
- **Công thức chế biến**: hàng chế biến → một hoặc nhiều nguyên liệu, mỗi nguyên liệu một tỷ lệ;
  nguyên liệu được là hàng chế biến, không thành vòng (sửa 15/12/2026).
- **Mã cũ**: mã hàng đã đổi, hoặc mã KiotViet của một đơn vị; trỏ về hàng (và đơn vị) hiện tại.
- **Lần nhập file**: ai, lúc nào, tên file, kết quả.
- **Nhật ký thay đổi**: ai, lúc nào, đối tượng, trường, giá trị cũ, giá trị mới.

Chừa đường mở rộng (constitution VI): giá theo bảng giá (đặc tả #3), tồn (đặc tả #7), lô và phần dư
gắn với hàng gốc (GĐ2), hệ số hao của hàng chế biến (trước bản cho nhân viên, FR-012), hàng nguyên / lẻ (KH-07, GĐ2),
vị trí kho, tồn tối thiểu (HH-10) gắn vào **Hàng**, **Đơn vị quy đổi**, **Công thức chế biến** mà
không đổi dữ liệu đã có.

## Tiêu chí thành công *(bắt buộc)*

### Kết quả đo được

- **SC-001**: Từ file KiotViet tới danh mục trong hệ thống (chạy công cụ, xem báo cáo, nhập) mất dưới
  10 phút, không kể thời gian chủ sửa bảng sửa tay.
- **SC-002**: Đối chiếu từng trường (FR-019) của 2.356 hàng với file KiotViet cho 0 chỗ lệch, ngoài
  các chỗ công cụ đã sửa và ghi trong báo cáo.
- **SC-003**: Tìm hàng bằng tên và thuộc tính gõ không dấu (vd "sat hop 20x40") ra kết quả dưới 1
  giây trên danh mục 2.356 hàng (constitution VII).
- **SC-004**: Quy đổi qua lại giữa các đơn vị của mọi hàng trong file mẫu lệch 0 (vd 12 mét → 2 cây →
  12 mét).
- **SC-005**: Anh Dũng mở ngẫu nhiên 20 hàng trong hệ thống mới và trên KiotViet, thấy giống nhau về
  tên, nhóm, đơn vị, quy đổi (trừ chỗ đã sửa có chủ đích), thuộc tính, hàng chế biến.

## Giả định

- Đặc tả này làm trước đặc tả #2 (tài khoản, phân quyền). Bản 0.1.0 có tài khoản chủ tối thiểu đủ
  để kiểm quyền và ghi nhật ký "ai"; đặc tả #2 thay bằng phân quyền đầy đủ.
- KiotViet vẫn là nơi nhập liệu chính tới khi thu ngân chuyển sang. Trong lúc xây, công cụ và nhập
  file chạy nhiều lần trên hệ thống thử; lần chuyển thật chạy lại công cụ trên file xuất mới nhất
  với cùng bảng sửa tay. Cái gì sửa được trên KiotViet (tên đơn vị, mã chưa chuẩn) nên sửa ngay trên
  KiotViet (việc của GĐ0).
- Giá không có trong mẫu ở đặc tả này; đặc tả #3 thêm giá vào mẫu và công cụ.
- ~~Hình ảnh chỉ lưu đường dẫn như KiotViet (Google Drive), không tải ảnh về.~~ Thay bằng FR-038
  (quyết định giao diện 14/12/2026): ảnh chép về kho ảnh của hệ thống.
- Tìm theo tên gọi tắt của nhân viên ("tôn 4 dem 5" = tôn dày 0.45mm, "cát chấm 4") để đặc tả #4
  (BH-01).
- Cột "Tên hàng trên hóa đơn điện tử", "Mẫu ghi chú", "Vị trí" trống trong file mẫu nên bỏ. Cột
  "Mô tả" bỏ vì chứa giá vốn (quyết định 12/12/2026).
- Bảng sửa tay chứa tên mã hàng và quy đổi, không có dữ liệu khách, nên được giữ trong repo.
