# Giao diện chung: chữ, màu, menu, thanh lọc, bảng

**Trạng thái:** ĐANG CHỐT (chữ, màu, thanh menu chốt 16/12/2026; thanh lọc trái, bảng danh sách chốt
17/12/2026)
**Áp cho:** mọi trang của hệ thống, từ đặc tả #1 trở đi. Trang mới dùng đúng thông số ở đây; cần cỡ
chữ, màu ngoài bảng này thì sửa file này trước (anh Dũng duyệt), không đặt thông số riêng trong trang.
**Bản vẽ đã duyệt:** [giao-dien/ban-ve-1-co-chu.html](giao-dien/ban-ve-1-co-chu.html) (kiểu A),
[giao-dien/ban-ve-2-menu.html](giao-dien/ban-ve-2-menu.html) (thanh menu màu 2),
[giao-dien/ban-ve-3-thanh-loc.html](giao-dien/ban-ve-3-thanh-loc.html) (thanh lọc trái),
[giao-dien/ban-ve-4-bang-hang.html](giao-dien/ban-ve-4-bang-hang.html) (bảng danh sách),
[giao-dien/ban-ve-5-ban-hang.html](giao-dien/ban-ve-5-ban-hang.html) (màn hình bán hàng),
[giao-dien/ban-ve-6-hoa-don-a4.html](giao-dien/ban-ve-6-hoa-don-a4.html) (hóa đơn A4). Mở bằng trình duyệt.
**Trong code:** biến CSS ở đầu `internal/web/static/style.css` (`--fs-*`, `--c-*`); mọi chỗ khác dùng
biến, không gõ cỡ chữ, mã màu trực tiếp.

## Đã chốt 16/12/2026

### Chữ (kiểu A: giữ cỡ chữ đang dùng, gom về một thang)

Anh Dũng chọn kiểu A (như bản đang chạy). Bản cũ có khoảng 15 cỡ chữ rải rác (12,5px, .78rem, .82rem,
.85rem, .88rem…); gom về 6 cỡ, mỗi cỡ lệch bản cũ dưới 1px nên nhìn không khác.

Ghi chú: trong bản vẽ 1, khung A vẽ tiêu đề cột, mã hàng, chữ phụ, nhãn nhỏ hơn bản thật khoảng 1px
(vẽ nhầm). Thông số dưới đây lấy theo bản thật đang chạy, là cái anh Dũng đã dùng thử.

Font: font có sẵn của máy (`system-ui`: Segoe UI trên Windows, Roboto trên Android), không tải font
ngoài. Mã hàng dùng font chữ đều (`ui-monospace, Consolas`) để dễ dò từng ký tự. Chưa có branding;
khi có font riêng thì đổi một chỗ ở biến `--font`.

| Biến | Cỡ | Dùng cho |
| --- | --- | --- |
| `--fs-xs` | 12px | Nhãn tròn (hàng đặt, chế biến, đã ngừng), ô ngày trong thanh lọc |
| `--fs-sm` | 12.8px | Tiêu đề cột bảng (IN HOA, giãn chữ .02em), tên trường ở phần chi tiết, lời báo lỗi dưới ô, nhóm trong danh sách thả xuống |
| `--fs-md` | 13.6px | Thanh lọc, mã hàng, thuộc tính dưới tên, nhóm hàng trong bảng, nhãn ô form |
| `--fs-base` | 14.5px | Chữ chính: bảng, menu, nút, ô nhập; chữ phụ (ghi chú xám), bảng trong popup, lịch sử thay đổi |
| `--fs-lg` | 16.8px | Tiêu đề popup, tên hàng ở phần chi tiết, tiêu đề phần trong popup, tên "Thuận Tiến" trên menu |
| `--fs-xl` | 20.8px | Tiêu đề trang (h1) |

Trên điện thoại (màn hình hẹp hơn 600px) giữ thang này; ô nhập dùng 16px để điện thoại không tự phóng
to khi bấm vào ô (`--fs-phone-input`).

### Màu (màu chính: màu 2, xanh rêu ngọc)

Chưa có branding; chọn màu dịu, dễ nhìn. Cả trang chỉ một màu nhấn: thanh menu, nút chính, chữ link,
tab đang chọn, dòng đang mở dùng cùng tông xanh rêu ngọc (trước đây nút, link màu xanh dương
`#1f5fbf`). Màu báo (đỏ lỗi, nhãn hàng đặt vàng, chế biến xanh lá, đã ngừng đỏ nhạt) giữ nguyên.

| Biến | Màu | Dùng cho |
| --- | --- | --- |
| `--c-nav` | `#22605e` | Nền thanh menu |
| `--c-nav-fg` / `--c-nav-dim` | `#ffffff` / `#d5ebe8` | Chữ menu: mục đang mở / mục khác |
| `--c-nav-on` | `#8fdccf` | Vạch dưới mục đang mở |
| `--c-primary` | `#22605e` | Nút chính (+ Thêm hàng, Lưu), tab đang chọn |
| `--c-primary-hover` | `#1a4b4a` | Nút chính khi rê chuột |
| `--c-link` | `#1d6b67` | Chữ link |
| `--c-tint` | `#e6f2f1` | Nền dòng đang mở, mục danh sách thả xuống khi rê chuột |
| `--c-tint-soft` | `#f2f8f7` | Nền dòng bảng khi rê chuột |
| `--c-text` / `--c-muted` | `#1d2433` / `#667` | Chữ chính / chữ phụ |
| `--c-line` / `--c-line-soft` | `#e3e6ec` / `#f0f1f4` | Viền khung / viền giữa các dòng |
| `--c-danger` | `#c62828` | Lỗi, nút xóa |

### Thanh menu trên cùng

Nhìn vào là biết thanh điều hướng: nền màu `--c-nav`, cao 48px, chữ trắng, sát mép trên trang.

1. **Ô logo** bên trái: ô vuông bo góc 30px (chữ "TT" cho tới khi có logo) + chữ "Thuận Tiến".
   Bấm về trang chính.
2. **Mục menu** nối dài theo thanh ngang, theo thứ tự đặt sẵn trong code (một chỗ khai báo cho cả hệ
   thống). Mỗi mục là một nhóm trang:
   - Nhóm chỉ có **một trang** tài khoản được vào: bấm vào thẳng trang đó.
   - Nhóm có **từ hai trang** trở lên: có dấu ▾; rê chuột hoặc bấm thì xổ danh sách trang con.
     Bấm ra ngoài hoặc nhấn Esc thì đóng.
   - Trang tài khoản không có quyền vào thì không hiện; nhóm không còn trang nào thì không hiện.
   - Nhóm chứa trang đang mở: chữ đậm, có vạch `--c-nav-on` bên dưới; trang đang mở trong danh sách
     thả xuống in đậm.
   - Thứ tự (sửa 24/12/2026, đặc tả 003): **Bán hàng** (một trang `/sell`, bấm vào thẳng), **Đơn hàng**
     (một trang `/sales`, bấm vào thẳng; không có mục "Đơn còn nợ" riêng, anh Dũng 22/12/2026),
     **Chờ giao** (một trang `/deliveries`, đặc tả 004, 25/12/2026), **Khách hàng** (một trang `/customers`), **Thầu** (một trang `/contractors`), rồi **Hàng hóa ▾**; ⚙ Thiết lập có thêm Thiết lập bán hàng, Xe-người đi giao (chỉ chủ). Chế độ thử menu thêm trang ảo vào nhóm Bán hàng (thành ▾) và nhóm Đơn hàng ngay sau.
   - Ví dụ: "Hàng hóa" hôm nay có Danh mục hàng hóa, Nhóm-thương hiệu-đơn vị, Hàng đã xóa nên là
     danh sách thả xuống; về sau thêm Bảng giá, Nhập hàng… vào nhóm phù hợp.
3. **Không đủ chỗ:** mục cuối dãy dồn vào nút **Thêm ▾** đứng cuối dãy mục. Trong danh sách của
   "Thêm", nhóm có trang con hiện thành tiêu đề nhóm và các trang con bên dưới. Trang đang mở nằm
   trong phần bị dồn thì "Thêm" được đánh dấu như mục đang mở. Dãy mục không bao giờ lấn qua phần bên
   phải (⚙ và tài khoản). Đổi cỡ cửa sổ thì tính lại.
4. **⚙ Thiết lập** (bên phải): danh sách thả xuống các trang thiết lập cửa hàng, hệ thống (hôm nay:
   Nhật ký đăng nhập). Tài khoản không vào được trang thiết lập nào thì không hiện nút.
5. **Tài khoản** (sát mép phải): ảnh đại diện tròn 28px (chưa có ảnh thì hình giữ chỗ hình người, cùng
   kiểu ô ảnh hàng chưa có ảnh) + tên đăng nhập ▾. Danh sách: tên và chức vụ ở đầu; các trang, cài
   đặt của tài khoản (thêm khi có: thông tin của tôi, đổi mật khẩu, máy đã tin cậy…); Đăng xuất ở cuối.
6. **Điện thoại** (hẹp hơn 600px): ẩn dãy mục, ⚙ và tên; còn ô logo, ảnh đại diện, nút ☰. Bấm ☰ xổ
   danh sách đầy đủ theo nhóm (các nhóm mục, Thiết lập, tài khoản). Không có rê chuột nên mọi danh
   sách mở bằng bấm.
7. **Bàn phím:** Tab đi qua các mục, Enter hoặc Space mở danh sách, Esc đóng.
8. **Chế độ thử menu** (chỉ máy phát triển, anh Dũng yêu cầu 16/12/2026): bật bằng `UI_DEMO_MENU=1`
   trong `.env`, menu có thêm nhóm và trang ảo của các phần sau (Bán hàng, Đơn hàng ▾, Kho ▾,
   Khách hàng, Sổ quỹ ▾…), mở ra trang "Trang ảo để thử menu", để thử dồn mục, danh sách thả xuống
   trước khi các trang thật có. Không bật thì không có mục ảo nào và địa chỉ trang ảo trả 404. Bản chạy
   thật không bật (constitution: không làm trước giao diện của tính năng chưa tới).
   Trang thật làm xong thì bỏ trang ảo của nó; chưa xong thì giữ (anh Dũng 27/12/2026). Đã bỏ: Bán hàng
   (có /sell), Đơn bán (có /sales); "Mẫu in, làm tròn giá" còn "Mẫu in" (làm tròn ở Thiết lập cửa hàng).

## Thanh lọc bên trái (chốt 17/12/2026)

Áp cho mọi trang danh sách có lọc (hàng hóa, sau này khách hàng, đơn hàng…). Thanh cũ bày hết lựa chọn
(121 nhóm, 29 thương hiệu, 23 thuộc tính) nên dài, rối. Anh Dũng xem thanh lọc KiotViet: giữ ý mỗi mục
là một ô chọn có tìm; sửa các chỗ chưa ổn của nó (ô thuộc tính mất tên khi đã gõ, mục ít lựa chọn cũng
bắt mở danh sách, không thấy đang lọc gì nếu không cuộn).

1. **Đầu thanh:** "Bộ lọc" (đậm, `--fs-base`) và link "Bỏ lọc" bên phải (bỏ mọi lựa chọn, về mặc định).
   Không có ô "Đang lọc" chung (anh Dũng: đã chọn gì thì nằm ở đúng mục đó, dễ tìm để đổi).
2. **Mục:** tiêu đề đậm `--fs-md`, các mục cách nhau bằng đường kẻ `--c-line-soft`. Đang chọn gì thì bên
   phải tiêu đề có link "Bỏ chọn" (bỏ lựa chọn của riêng mục đó).
3. **Mục nhiều lựa chọn (trên 5): ô chọn có tìm.** Ô ghi "Chọn …", có ▾. Bấm vào thì danh sách bật ra
   dưới ô (cao tối đa 300px, nhóm hàng 460px; trên màn hình thấp thì tối đa 45%, nhóm hàng 60% chiều
   cao màn hình, sửa 17/12/2026 theo review), mỗi dòng một ô vuông, chọn được nhiều; gõ vào ô thì lọc
   danh sách, gõ không dấu được. Esc hoặc bấm ra ngoài thì đóng.
4. **Đã chọn hiện thành nhãn ngay dưới ô của mục đó** (nền `--c-tint`, bo tròn, chữ `--fs-sm`, có ×
   để bỏ). Nhãn dài thì cắt "…", rê chuột thấy đủ.
5. **Mục ít lựa chọn (5 trở xuống): bày sẵn**, bấm một lần: chọn một thì nút tròn, chọn nhiều thì ô
   vuông; 2–3 lựa chọn ngắn xếp cùng dòng. Khoảng ngày: một ô chọn; chọn "Từ ngày… đến ngày…" thì hiện
   thêm 2 ô ngày.
6. **Cây nhiều cấp (nhóm hàng):** trong danh sách, nhóm con thụt vào, nhóm có con in đậm. Tick nhóm lớn
   thì mọi nhóm con tick theo; bỏ bớt nhóm con thì ô nhóm lớn thành dấu (–). Nhãn gộp: chọn đủ cả nhóm
   lớn thì một nhãn tên nhóm lớn, không hiện từng nhóm con. Gõ tìm thì dòng ghi cả đường dẫn
   ("SƠN - CHỐNG THẤM › SƠN DULUX › SƠN NỘI THẤT") vì nhiều nhóm con trùng tên.
7. **Nhiều mục cùng loại (thuộc tính):** mỗi cái một ô chọn có tên nằm trên ô (`--fs-sm`, `--c-muted`),
   không để tên làm chữ mờ trong ô. Hiện 4 cái dùng nhiều nhất, còn lại sau link "Thêm N thuộc tính ▾";
   cái đang chọn luôn hiện.
8. **Rộng 260px** trên máy tính, cuộn riêng, nền `--c-bg-subtle`. Điện thoại: ẩn, mở bằng nút "Bộ lọc"
   như trước.
9. Chọn, bỏ chọn là lọc lại ngay, không có nút áp dụng; địa chỉ trang ghi lại lựa chọn.

## Bảng danh sách (chốt 17/12/2026)

Áp cho mọi trang danh sách dạng bảng (hàng hóa, sau này khách hàng, đơn hàng…).

1. **Đứng yên:** thanh tìm và nút, dòng tên cột đứng yên khi kéo xuống. Bảng rộng hơn chỗ thì kéo ngang;
   cột ô chọn và cột mã (cột nhận diện dòng) đứng yên bên trái. Không kẻ vạch ngăn riêng sau cột đứng yên
   (anh Dũng: nhìn kỳ).
2. **Dòng tên cột:** chữ `--fs-sm`, in hoa, đậm vừa, nền `--c-bg-soft`. Dòng hàng chữ `--fs-md`.
3. **Chia trang:** 20 (mặc định, mức nhỏ nhất), 50, 100 dòng hoặc Tất cả; dưới bảng bên phải: "1–20 / D
   dòng · N hàng" (chia theo dòng, dòng nhóm tính 1; N là số hàng thật; anh Dũng 17/12/2026), nút ‹ trang ›, "Mỗi trang". Đổi lọc, tìm thì về trang 1.
4. **Nút "Cột ▾"** cuối thanh nút: danh sách cột theo nhóm, ô vuông bật tắt; cột nhận diện luôn hiện (ô
   tick mờ, ghi "luôn hiện"); "Về mặc định". Mặc định chỉ vài cột chính; cột của tính năng sau thêm vào
   danh sách khi có.
5. **Kéo đổi chỗ cột:** giữ chuột ở tên cột; nhích quá 5px mới bắt đầu; bản mờ của tên cột bám theo
   chuột, cột gốc mờ đi; vạch xanh (`--c-primary`, 3px) ở chỗ sẽ thả, tính theo chuột: qua nửa cột nào thì
   sang bên kia cột đó; thả ở đâu cũng được; Esc hủy; sát mép (60px) thì tự cuộn ngang.
6. **Kéo đổi độ rộng:** vùng 7px ở mép phải tên cột, con trỏ ↔, sáng màu khi rê; tối thiểu 50px.
7. **Nhớ theo tài khoản:** cột hiện, thứ tự, độ rộng, số dòng một trang.
8. **Chọn nhiều dòng:** ô vuông đầu dòng; ô ở dòng tên cột chọn cả trang (có dấu (–) khi chọn một phần).
   Đã chọn thì cụm nền `--c-tint` hiện trong thanh nút, thay chỗ các nút + Thêm hàng, Nhập file, Xuất
   Excel; Bộ lọc, ô tìm, Cột ▾ giữ nguyên. Thanh nút không đổi chiều cao, bảng không nhích (anh Dũng chốt
   18/12/2026, hướng 1). Cụm có "Đã chọn N", "Chọn cả M đang lọc", "Bỏ chọn", rồi các nút việc (nút xóa
   viền đỏ). Bỏ chọn hết thì các nút hiện lại. Dòng đã chọn nền `--c-tint-soft`. Việc làm nhiều dòng luôn
   hỏi lại, ghi số dòng sẽ làm và dòng bị từ chối kèm lý do.

## Màn hình bán hàng (duyệt trên bản vẽ 20–21/12/2026)

Bản vẽ: [giao-dien/ban-ve-5-ban-hang.html](giao-dien/ban-ve-5-ban-hang.html) (màn hình),
[giao-dien/ban-ve-6-hoa-don-a4.html](giao-dien/ban-ve-6-hoa-don-a4.html) (hóa đơn in). Hành vi ở đặc tả
002 câu chuyện 11; ở đây là cách nhìn. Dùng đúng chữ, màu đã chốt ở trên.

1. **Bố cục B** (anh Dũng chọn 20/12/2026): thanh menu; thanh tab chứng từ; dải bước; bên dưới hai phần,
   trái co giãn (ô tìm, dòng hàng), phải rộng 360px (khách, tiền, nút). Hai phần là khung trắng viền
   `--c-line`, bo 8px, trên nền `--c-bg-soft`. Trang không cuộn cả trang: dòng hàng và cột phải cuộn
   riêng; nút Thanh toán luôn thấy.
2. **Tab chứng từ:** nhãn loại tròn chữ `--fs-xs` đậm: Nháp nền `--c-tag`, Hóa đơn nền `--c-tag-proc`,
   Đổi trả nền `--c-tag-mto` (vàng). Tab đang mở nền trắng, nối liền khung bên dưới; tab khác nền
   `--c-bg-soft`. Bên phải thanh tab: "Nháp chờ (n) ▾", ô "Mở đơn", rồi cụm công cụ ↩ Đổi trả, 🖨 In, ⌨,
   ngăn bằng vạch đứng `--c-line`. Phím tắt ghi trong ô `kbd` nhỏ (`--fs-xs`, viền, chữ đơn cách).
3. **Màu vàng** (`--c-tag-mto`): ở danh mục là "hàng đặt"; ở màn hình bán hàng dùng cho những gì cần để
   ý: tab đổi trả, chữ khớp khi tìm hóa đơn, "quá N ngày", nhãn "sau" của phần chưa làm. Không dùng vàng
   cho thuộc tính hàng.
4. **Dòng hàng:** lưới 7 cột `28px | tên co giãn | ĐVT 84px | Số lượng 100px | Giá bán 124px | Thành tiền
   108px | 30px thùng rác`, cách cột 16px (anh Dũng 25/12/2026: gọn, hài hòa hơn). Ô ĐVT, ô số lượng
   (nút −, ô số, nút + liền một khối, rộng đúng cột), nút giá cùng cao 32px, mép thẳng với tên cột;
   số thứ tự, thành tiền canh giữa theo chiều cao ô; số căn phải, chữ số đều (`tabular-nums`); dòng tên cột theo
   "Bảng danh sách" mục 2. Ô tên: tên `--fs-base` đậm vừa; dưới là mã (chữ đơn cách, `--c-muted`) rồi
   các thuộc tính, mỗi cái một **nhãn xanh nhạt** (nền `--c-tint`, chữ `--c-primary` đậm, `--fs-sm`, bo
   tròn, cách nhau 4px; anh Dũng chọn 21/12/2026 trong 4 cách để nhân viên dễ nhìn); bấm nhãn mở khung chi
   tiết, rê thì viền `--c-primary`. Trang in vẫn ghi thuộc tính bằng chữ thường; rồi quy cách; ghi chú nghiêng;
   hàng nút mờ "📐 Quy cách · ⓘ Chi tiết · ✎ Ghi chú" rõ khi rê dòng. Dòng cách nhau đường `--c-line-soft`.
5. **Số lượng:** nút − và + rộng 30px nền `--c-bg-soft` chữ `--c-primary`, ô số ở giữa; dòng theo quy cách
   thì cả ô thành chữ "32,4 📐 theo QC" bấm được. **Giá bán:** trông như ô nhập; dưới ô chữ `--fs-xs`:
   "giảm …" màu `--c-muted`, "cao hơn lẻ …" màu `--c-ok`. **Thùng rác** xám, rê thì đỏ `--c-danger`.
6. **Khung nổi** (giá, Nháp chờ, In, gợi ý tìm): nền trắng, viền `--c-line`, bo 8px, bóng menu; khung giá
   rộng 300px, nhãn trái 74px. **Hộp giữa màn hình** (quy cách, chọn hóa đơn, phím tắt): nền phía sau tối
   mờ. **Khung chi tiết** trượt từ phải, rộng nửa màn hình, phía sau tối mờ, bấm ra ngoài là đóng; trong
   khung hai cột (ảnh 180px | thông tin), dòng thông tin nhãn 110px, ngăn bằng gạch đứt; giá trị thuộc
   tính là nút viền, đang dùng nền `--c-tint` viền `--c-primary`, không có mẫu khớp đủ thì viền đứt.
7. **Cột phải:** mỗi phần một tiêu đề `--fs-sm` in hoa `--c-muted` như dòng tên cột; dòng tiền cao 36px,
   nhãn trái, số phải; ô nhập tiền rộng 140px căn phải thẳng với các số; "Khách cần trả" `--fs-lg` đậm;
   Còn nợ chữ `--c-danger`, Tiền thối `--c-ok`. Ba tab trả tiền là một dải nút liền (đang chọn nền
   `--c-tint`). Link ("+ Thu khác", "Khách trả đủ …") căn trái. Ô "Chừa chỗ" của đặc tả sau: mờ, nhãn
   "Chừa chỗ" nhỏ.
   **Ô Ngày bán** (đặc tả 003 câu chuyện 9, anh Dũng 24/12/2026): dòng đầu cột phải, trên phần Khách; nhãn
   "Ngày bán" trái, ô chọn ngày (`type=date`, rộng 140px như ô tiền) phải, mặc định hôm nay, giới hạn
   từ ngày được lùi xa nhất tới hôm nay. Khác hôm nay: ô nền `--c-warn` viền `--c-warn-line` chữ
   `--c-warn-fg` (cam), dưới ô ghi "Đơn ngày 20/12" cùng màu; khung xem trước ghi "Đơn ngày 20/12" ở dòng
   tiêu đề. Trang Đơn hàng: khung ☰ có ô "Đơn lùi ngày"; xem đơn lùi ngày ghi "Bán 20/12, nhập 24/12 bởi …".
8. **Nút cuối cột phải:** hàng nút phụ (Xóa nháp viền đỏ, In tạm tính, Lưu đơn đặt mờ) rồi nút lớn
   Thanh toán nền `--c-primary`, chữ trắng, cao 44px, ghi số tiền và (F9).
9. **Viền khi bấm vào ô** (focus): vòng 2px `--c-tint-line`, không dùng viền đen mặc định của trình duyệt;
   ô chọn (select) cùng kiểu ô nhập.
10. **Màn hình hẹp** (bản vẽ có nút thử "Điện thoại"): một cột, cột phải xuống dưới; làm sau ("Còn để mở"
    của đặc tả 002).

### Hóa đơn in (bản vẽ 6, anh Dũng xem 21/12/2026: "tạm được")

A4 dọc, lề trái phải 14mm; chữ 10pt, phụ 8,5pt; chỉ đen trắng, kẻ bảng 1px đen. Cột: STT 9mm, Mã hàng 30mm,
Tên hàng co giãn, ĐVT 14mm, SL 14mm, Đơn giá 20mm, Giảm 15mm, Thành tiền 24mm. Góc trên phải ô "Liên …";
chân trang "<mã> · Trang i/n · <liên>" và giờ in; trang sau ghi "(tiếp theo trang trước)". Khối cuối: QR
và thông tin chuyển khoản bên trái, bảng tiền 72mm bên phải; câu xác nhận nghiêng; hai ô ký cao 24mm.
Luật ở mau-in.md và contracts/phieu-in.md của đặc tả 002.

## Danh sách đơn (bản vẽ 7, anh Dũng duyệt 22/12/2026)

Bản vẽ: [giao-dien/ban-ve-7-danh-sach-don.html](giao-dien/ban-ve-7-danh-sach-don.html). Tiêu chí: đặc tả
002 câu chuyện 9 (9.3–9.11). Bố cục như trang Hàng hóa: thanh lọc trái, thanh nút trên bảng (ô tìm, Xuất
Excel), dòng tổng, bảng, phân trang.

1. **Ô tìm chính** tìm mã đơn; nút ☰ cạnh ô mở khung thêm ô Hàng, Khách, Ghi chú-giao hàng (kiểu khung
   tìm của KiotViet). Ô có chữ thì nhãn có × dưới ô tìm, nút ☰ nền màu nhấn.
2. **Thanh lọc:** mục **chọn một** dùng ô chọn (Loại, Người bán) hoặc chấm tròn (Thời gian); mục **chọn
   nhiều** dùng nút viên thuốc có ✓ (Thanh toán, Cách trả, Trạng thái, Giao hàng), đang chọn nền
   `--c-primary` chữ trắng (anh Dũng 22/12/2026: chọn một thì không làm dạng nút như chọn nhiều).
3. **Thời gian** hai dòng như KiotViet: chấm tròn + ô "Tháng này ›" (bấm mở danh sách mốc chia nhóm Theo
   ngày, Theo tuần, Theo tháng, Khác; khung nổi ra ngoài thanh lọc, không bị cắt), chấm tròn + ô "Tùy
   chỉnh 📅" (bấm mở khung từ ngày-đến ngày, nút Hủy, Áp dụng; áp dụng xong ô ghi khoảng đã chọn).
4. **Dòng tổng** trên bảng: số đơn, khách cần trả, đã trả, còn nợ (số đỏ). Tiền chỉ cộng hóa đơn: Loại Nháp, Phiếu đổi
   trả chỉ ghi số đơn; Loại Tất cả ghi thêm "tiền chỉ tính hóa đơn" (tiêu chí 9.9).
5. **Đơn đã hủy** (khi tick Đã hủy): chữ gạch, mờ, nhãn đỏ "Đã hủy".

## Giao hàng (bản vẽ 9, anh Dũng duyệt 25/12/2026)

Bản vẽ: [giao-dien/ban-ve-9-giao-hang.html](giao-dien/ban-ve-9-giao-hang.html). Tiêu chí: đặc tả 004.

1. **Ô Giao hàng** trên màn bán hàng, dưới ô Khách, phím **F10** (F6 đã là ô Mở đơn). Ba nút chọn một:
   Khách lấy (mặc định, ẩn các ô), Xe nhà, Xe ngoài. Ô bắt buộc có dấu `*` (Địa chỉ giao, SĐT nhận, Ngày
   giao). Ngày giao mặc định ngày bán; ô giờ mờ ("chưa có ở bản này"). Bấm ô địa chỉ mở danh sách địa chỉ cũ
   của khách (mới trước; ↑ ↓ Enter chọn), chọn là điền cả người nhận, số.
2. **Xe ngoài** thêm Người chở và ô **Xe thu** trong khung nền cam viền đứt (nội bộ, không in), lề trái
   thẳng với các ô trên. Phụ xe (thu khách) vẫn là dòng Thu khác ở phần Tiền.
3. **Khung xem trước, hóa đơn in, tab hóa đơn**: khối "Giao tới" (địa chỉ, người nhận, SĐT, cách giao, ngày
   giao, ghi chú). Không có Xe thu, không chữ "phí giao", "vận chuyển", "cước".
4. **Trang Chờ giao**: 4 cột như bảng dán phiếu (Chờ soạn · Đã soạn · Đang giao · Đã giao hôm nay), mỗi
   thẻ một đơn; nút bước tiếp (nền màu chính), Tới nơi, ↶ Lùi. Nhãn nền cam: "chưa nhận liên ký", "chưa ghi
   xe thu", "có đổi trả"; "trễ" chữ đỏ; "Còn nợ" chữ đỏ. Bấm thẻ mở khung chi tiết bên phải (như khung
   chi tiết đơn), Esc đóng. Gán người là khung giữa màn hình: Xe nhà/Xe ngoài, xe, tài xế, phụ (nút viên
   thuốc chọn nhiều). Trang tự làm mới 5 giây một lần; mất mạng thì dòng trạng thái chữ đỏ.
5. **Trang Đơn hàng**: mục lọc **Giao hàng** (Có giao, Không giao; Bước; Xe; Người đi giao). Lọc theo người
   thì dòng tổng ghi thêm số chuyến. Khung chi tiết đơn có khối giao (Xe thu nền cam).

## Giao hàng phần thêm 2 (bản vẽ 10, 11, anh Dũng chốt 25/12/2026, bản 0.5.0)

Bản vẽ: [giao-dien/ban-ve-10-cot-phai.html](giao-dien/ban-ve-10-cot-phai.html) (kiểu D),
[giao-dien/ban-ve-11-chi-tiet-chuyen.html](giao-dien/ban-ve-11-chi-tiet-chuyen.html). Tiêu chí: đặc tả 004
câu chuyện 7, 8. Thay mục "Giao hàng" 1, 2, 4 ở các chỗ khác nhau dưới đây.

1. **Cột phải màn bán hàng**: nền cột xám nhạt (biến mới `--c-gutter`), mỗi phần một khối nền trắng, viền
   `--c-line`, bo 8px, đệm 10px 12px, cách nhau 8px. Tiêu đề khối `--fs-sm` in hoa đậm `--c-muted`, nút của
   khối (Đổi, Sửa (F10)) bên phải tiêu đề. "Khách cần trả" nền `--c-tint`. Ba nút phụ trên một hàng.
2. **Ô Giao hàng**: không còn ô Người nhận. Đủ địa chỉ và số thì thu thành hai dòng tóm tắt (dòng hai chữ
   `--c-muted`). Nhóm **Người đi giao · điền sau được**: nền `--c-tint-soft`, viền đứt `--c-tint-line`, bo
   6px; nhãn 96px trái; Phụ là nút viên thuốc chọn nhiều (đang chọn nền `--c-tint`). Xe ngoài: Người chở, Xe
   thu (nhãn "nội bộ, không in"), Phụ.
3. **Khung chi tiết chuyến**: trượt từ phải (0,28 giây), rộng 520px, cách mép 8px, bo 14px, nền `--c-gutter`,
   bóng đổ; chữ 15px, mã đơn 20px đậm, nhãn bước viên thuốc nền `--c-tint`. Thanh bước 5 ô, gạch trên 3px
   (đã qua, đang ở: `--c-primary`; đang ở chữ đậm). Thân cuộn, các khối như mục 1 (bo 10px). Đáy khung
   nền trắng, dính dưới: nút bước kế tiếp (nền màu chính, cao 38px, kèm phím Enter), ↶ Lùi, Sửa, Khách
   không lấy (chữ đỏ viền đỏ nhạt), In hóa đơn bên phải. Khối Người đi giao lưu ngay khi đổi, chữ "✓ Đã
   lưu" `--c-ok` hiện 1,5 giây cạnh tiêu đề khối.
4. **Kéo thả thẻ**: đang kéo thì thẻ mờ 50%, cột thả được nền `--c-tint-soft` viền đứt `--c-tint-line`, cột
   không thả được mờ đi. Khung Sửa, Khách không lấy bo 14px, chữ 15px.
5. **Khách lấy · Hẹn lấy** (câu chuyện 9): dưới ba nút cách giao, khi chọn Khách lấy có hai nút chọn một
   Lấy ngay / Hẹn lấy, Hẹn lấy kèm ô ngày. Thẻ hẹn lấy có nhãn "khách lấy" (nền `--c-tag`); cột cuối trang Chờ
   giao tên "Xong hôm nay". Khung Sửa trên thẻ có hàng nút Xe nhà / Xe ngoài / Khách tự lấy ở đầu khung.

## Đơn đặt, chia chuyến (bản vẽ 12, anh Dũng chốt 25/12/2026, bản 0.6.0)

Bản vẽ: [giao-dien/ban-ve-12-don-dat-chia-chuyen.html](giao-dien/ban-ve-12-don-dat-chia-chuyen.html). Tiêu chí:
đặc tả 005. Thay mục "Giao hàng" 4 và "Giao hàng phần thêm 2" 3, 4 ở trang Chờ giao.

1. **Trang Chờ giao**: 4 cột Đơn đặt · Soạn hàng · Đang giao · Xong hôm nay; mỗi thẻ là một phần giao của
   đơn đặt (nhãn "phần n" khi đơn có nhiều phần). Bảng cao vừa màn hình, mỗi cột thanh cuộn riêng, tên cột
   dính trên; làm mới 5 giây giữ chỗ cuộn và thẻ đang chọn. Đơn cũ 0.5.0 hiện như thẻ thường với bước cũ,
   không kéo, không gom chuyến được.
2. **Khung chuyến** trong cột Soạn hàng, Đang giao: viền và dải màu theo chuyến (năm màu `--trip-1..5`, lặp
   lại), tên "Chuyến n" và xe, tài xế; thẻ trong khung có chấm màu chuyến. Bấm cả khung mở khung chi tiết
   chuyến. Nút "Xe đi" trên khung mờ khi còn thẻ chưa soạn xong ("còn n thẻ chưa soạn xong").
3. **Thẻ**: một nút bước tiếp theo cột (Soạn cả đơn, Soạn xong, Giao xong, Khách đã lấy, Đã nhận liên ký), ô
   chọn ở góc thẻ. Chọn một hay nhiều thẻ hiện **thanh chọn** dưới bảng: Xếp lên xe mới · Thêm vào chuyến n
   · Bỏ chọn. Không có nút "chọn hàng", "lên xe một phần" trên thẻ: việc theo món làm trong khung thẻ.
4. **Khung thẻ** (trượt từ phải như khung chuyến): bảng món có ô số từng món (mặc định cả số), nút theo cột:
   Đưa món đã chọn sang Soạn hàng, Món bỏ chọn về Đơn đặt, Lên xe mới / Lên chuyến n, Khách đã lấy số đã
   chọn, Chỉ giao số đã nhập (phần thiếu về Đơn đặt). Các khối: Các phần khác của đơn, Chuyến, **Tiền** (đã
   trả trước, còn nợ tính tới hết phần này, Lập phiếu thu ngay trong khung), **Đổi trả** (Bớt hàng chưa giao
   kèm lý do và trả lại tiền; Trả hàng đã giao mở trang trả hàng của từng hóa đơn phần), Khách không lấy,
   Nhật ký. Đáy khung: nút ⋯ (In hóa đơn phần này, In phiếu đơn đặt, Rút khỏi xe) và nút **Xong** đóng khung
   như dấu ✕.
5. **Khung chuyến**: khối Người đi giao (lưu khi đổi, "✓ Đã lưu"; chỉ sửa khi chuyến còn ở Soạn hàng), danh
   sách "Trên xe · n thẻ". Đáy: Xe đi, ↶ Lùi chuyến, ⋯ (In bảng kê chuyến, Bỏ xếp), Xong.
6. **Kéo thả**: Đơn đặt ↔ Soạn hàng; thả thẻ vào khung chuyến là lên xe; kéo thẻ ra khỏi khung về cột Soạn
   hàng là rút khỏi xe; thẻ hẹn lấy thả vào khung chuyến báo "Khách hẹn lấy: thẻ không lên xe được".
7. **Phím**: Enter mở thẻ đang chọn; trong khung, Enter bấm nút chính ở đáy; Esc đóng menu ⋯ rồi đóng khung.
8. **Trang hàng hóa**: cột chọn thêm **Đang đặt** (nhóm Bán hàng trong "Cột ▾"): số chưa giao theo đơn vị cơ
   bản, 0 thì trống; bấm số mở danh sách đơn đặt có món đó.
9. **In** (mẫu in chưa có, dùng trang in hóa đơn): hóa đơn phần thêm dòng "Đơn đặt … · phần n", bảng Đặt / Đã
   giao tới nay / Còn lại, dòng "Trả trước đã trừ"; bảng kê chuyến in thẻ trên xe và ô ký nhận. Không chữ
   "phí giao", "phí vận chuyển", "cước".

## Nhập hàng, nhà cung cấp, kiểm kho (bản vẽ 13, anh Dũng chốt 26/12/2026, bản 0.7.0)

Bản vẽ: [giao-dien/ban-ve-13-nhap-hang-kiem-kho.html](giao-dien/ban-ve-13-nhap-hang-kiem-kho.html). Tiêu chí:
đặc tả 006.

1. **Menu**: thêm Nhập hàng, Nhà cung cấp, Kiểm kho. Nhập hàng mở trang Phiếu nhập (danh sách); nút "+ Phiếu
   nhập mới".
2. **Phiếu nhập mới**: hai cột như màn bán hàng. Trái: khối đầu (Nhà cung cấp là ô chọn, dòng cuối "+ Thêm nhà
   cung cấp mới…", không để link cạnh ô; Số hóa đơn NCC; Ngày nhập là ô chọn ngày) và bảng dòng (Hàng · Số
   lượng + ô chọn đơn vị · Tổng kg · Thành tiền · Tiền xe · Giá vốn / đơn vị · ×). Dưới tên hàng ghi nhỏ tồn và
   vốn hiện tại; dưới số lượng khác đơn vị cơ bản ghi "= n [đơn vị cơ bản]"; dưới ô kg ghi "theo barem",
   "nặng/nhẹ hơn barem x%" (ô đã sửa nền vàng nhạt) hoặc "chưa có trọng lượng: gõ kg" (đỏ, chỉ khi có tiền xe).
   Ô "+ Thêm hàng" một hàng riêng dưới các dòng; **dòng Tổng** (tổng kg, tổng tiền, tiền xe) tách riêng ở cuối
   bảng, nền nhạt. Phải: khối **Tiền xe** (nút Theo kg / Tổng tiền; Giá một kg hoặc Tổng tiền xe; Tổng kg hoặc
   Một kg; Tiền xe; ô "Đã trả tiền xe") và khối **Trả nhà cung cấp** (Tiền hàng; Trả ngay, link "Trả đủ" dưới
   ô; Cách trả; Còn nợ phiếu này dưới đường kẻ; nút Lưu phiếu nhập). Hai khối cùng kiểu nhãn trái, số phải.
3. **Phiếu nhập (danh sách)**: lọc NCC, trạng thái, ô tìm; cột Mã · Ngày · Nhà cung cấp (bấm sang trang NCC) ·
   Tiền hàng · Tiền xe · Đã trả · Còn nợ · nhãn (đã trả hết xanh, trả một phần vàng, chưa trả đỏ).
4. **Nhà cung cấp**: danh sách với số phiếu, số phiếu chưa trả hết, đang nợ, dòng tổng. Trang chi tiết: trái
   bảng Phiếu nhập và Phiếu chi; phải khối **Công nợ** (chỉ xem) và khối riêng **Trả tiền nhà cung cấp** (nền
   xanh nhạt, có tiêu đề: Số tiền trả, link Trả hết, Cách trả, Trừ vào, Ghi chú, Lập phiếu chi).
5. **Kiểm kho**: danh sách phiếu kiểm (nhãn đang kiểm, chờ chủ duyệt, đã duyệt), bảng nhóm hàng · kiểm lần
   cuối, khối Phiếu kiểm mới (chọn nhóm, Bắt đầu kiểm). Phiếu kiểm: Hàng · Tồn máy (ghi "lấy lúc nhập số đếm"
   hoặc "đang chạy theo bán") · Số đếm + đơn vị + ô "số ước tính" · Lệch · Lệch thành tiền · Lý do. Đáy: Bỏ
   phiếu, Gửi chủ duyệt (mờ khi dòng lệch chưa có lý do); chủ: Trả lại người kiểm, Duyệt.
6. **Trang hàng hóa**: cột chọn thêm Tồn (âm đỏ), Giá vốn, Kiểm lần cuối. Sửa hàng chế biến: khối Nguyên liệu
   có ô Hệ số và dòng "làm 1 [đơn vị] hàng này cần [hệ số] [đơn vị] [nguyên liệu]".

## Tài khoản, nhân viên, phân quyền (bản vẽ 14, anh Dũng chốt 27/12/2026, bản 0.8.0)

Bản vẽ: [giao-dien/ban-ve-14-tai-khoan-phan-quyen.html](giao-dien/ban-ve-14-tai-khoan-phan-quyen.html). Tiêu chí:
đặc tả 007.

1. **Menu**: nhóm **Nhân sự** (trang Nhân viên; Chấm công, Bảng lương ở GĐ2). ⚙ có Tài khoản, Vai trò và quyền,
   Nhật ký, Thiết lập cửa hàng, Xe giao hàng (người đi giao quản lý ở Nhân viên), Đổi mật khẩu của tôi (mọi tài khoản); mỗi mục chỉ hiện khi có
   quyền.
2. **Tài khoản**: bảng Tên đăng nhập · Nhân viên · Vai trò · Quyền riêng (nhãn vàng "n quyền riêng") · Đăng nhập
   lần cuối · Trạng thái; khung "+ Tài khoản" (chọn nhân viên thì gợi ý vai trò theo chức vụ; mật khẩu tạm gợi ý
   sẵn). Trang một tài khoản: ô Vai trò, nút Đặt lại mật khẩu, Khóa, Trả về quyền của vai trò; bảng quyền theo
   nhóm: Quyền · Vai trò (✓/✗) · Tài khoản này (Theo vai trò / Bật riêng / Tắt riêng) · Kết quả; dòng có quyền
   riêng nền vàng nhạt; nút mờ kèm lý do khi người sửa không có quyền đó.
3. **Vai trò và quyền**: danh sách vai trò (số quyền, số tài khoản, số tài khoản có quyền riêng); trang một vai
   trò: ô chọn từng quyền theo nhóm, lưu ngay khi bấm; Giám đốc luôn đủ quyền, không sửa.
4. **Nhân viên**: tab Đang làm / Đã nghỉ; cột Mã (NV001) · Họ tên + nhãn hết hạn hợp đồng, bằng lái (còn 30 ngày
   vàng, quá hạn đỏ) · Chức vụ · Điện thoại · Vào làm · Tài khoản; chức vụ thêm, xóa ở cuối trang. Hồ sơ: khối
   Thông tin chung, Công việc (một nút Lưu), khối **Giấy tờ, ngân hàng** viền vàng, nút Lưu riêng, chỉ người có
   quyền Xem hồ sơ riêng mới thấy; khối Tài khoản đăng nhập bên phải. Nút **Ngưng làm việc** mở trang riêng:
   máy sẽ làm gì, ngày nghỉ, bảng Việc đang dở · là gì · Giao cho (ô chọn người thay hoặc bỏ gán).
5. **Nhật ký**: lọc người, loại việc, từ ngày, đến ngày, ô tìm; cột Lúc · Người · Loại việc · Việc · Đối tượng ·
   Chi tiết (tên ô, cũ → mới); 100 dòng một trang, Trang trước / Trang sau; đăng nhập sai chữ đỏ.
6. **Thiết lập cửa hàng**: hai tab Cửa hàng (tên, địa chỉ, điện thoại, ngân hàng, số tài khoản, chủ tài khoản) và
   Bán hàng (trang thiết lập bán hàng có sẵn).

## Sổ địa chỉ giao (bản vẽ 15, anh Dũng chốt 27/12/2026, bản 0.9.0)

Bản vẽ: [giao-dien/ban-ve-15-so-dia-chi-giao.html](giao-dien/ban-ve-15-so-dia-chi-giao.html). Tiêu chí: đặc tả 008.

1. **Ô địa chỉ giao** (màn bán hàng, khung Sửa ở Chờ giao), khách có mã: ô bấm hiện đủ địa chỉ đang chọn (dài thì
   xuống dòng), dòng nhỏ "Đổi, thêm địa chỉ"; không gõ thẳng vào được. Khách lẻ: ô gõ nhiều dòng, không có sổ.
   Ô SĐT nhận vẫn sửa được.
2. **Khung chọn địa chỉ** (bấm ô, hoặc Enter khi ô đang chọn): tiêu đề "Địa chỉ giao · KH…", ô tìm ở trên (con trỏ
   ở đây, gõ là lọc), danh sách đủ chữ: địa chỉ, dòng nhỏ SĐT · ngày (mã đơn) hoặc "chưa dùng"; dòng đang chọn nền
   xanh nhạt "✓ đang chọn"; địa chỉ của khách ghi "(địa chỉ của khách)". ↑↓ Enter chọn, Esc đóng. Cuối khung
   "+ Thêm địa chỉ mới": ô địa chỉ nhiều dòng, SĐT nhận, Hủy, **Lưu và chọn** (Ctrl+Enter, hoặc Enter ở ô SĐT).
   Tìm không khớp thì Enter mở phần thêm, chữ đã gõ điền sẵn.
3. **Trang Khách hàng**, khung chi tiết: mục **Địa chỉ giao (n)** sau Đơn còn nợ: bảng Địa chỉ · SĐT nhận · Dùng
   gần nhất · Sửa, Xóa (đỏ); Sửa đổi dòng thành ô sửa tại chỗ (Lưu, Hủy, Esc); Xóa hỏi trước; "+ Thêm địa chỉ
   giao" thêm dòng ở đầu bảng.

## Sổ quỹ, công nợ (bản vẽ 16, anh Dũng chốt 27/12/2026, bản 0.10.0)

Bản vẽ: [giao-dien/ban-ve-16-so-quy.html](giao-dien/ban-ve-16-so-quy.html) (tab Quy tắc là luật). Tiêu chí: đặc tả 009.

1. **Thiết lập, tab Tài khoản ngân hàng**: bảng tài khoản (ngân hàng, số, chủ, tên gọi, mặc định, đang dùng); khung
   thêm: ô chọn ngân hàng có tìm (gõ không dấu theo tên, tên viết tắt, mã; ↑↓ Enter chọn; ngân hàng không tạo được QR
   thì ô báo). Ô chọn này dùng chung ở hồ sơ nhân viên (khối Giấy tờ, ngân hàng) và trang nhà cung cấp (khung Sửa
   thông tin); tên cũ gõ tay không khớp danh sách thì giữ chữ cũ kèm nhãn "chọn lại ngân hàng".
2. **Thiết lập, tab Sổ quỹ**: số dư đầu mỗi quỹ (nhập một lần), hạn mức phiếu chi của thu ngân (trống = không giới
   hạn), loại thu chi theo nhóm (thêm, đổi tên, thôi dùng).
3. **Trả tiền ở màn bán hàng**: chọn chuyển khoản là hiện ngay QR theo tài khoản trong ô chọn tài khoản (chỉ một tài
   khoản thì tự lấy, không có ô chọn); xem trước F9 và hóa đơn in dùng cùng tài khoản.
4. **Trang Sổ quỹ** (menu Sổ quỹ): khoảng ngày, ô chọn quỹ; thẻ mỗi quỹ: tồn đầu, thu, chi, tồn cuối (thẻ Tiền mặt
   ghi "đã chốt lúc…" hoặc "chưa chốt hôm nay"); bảng thu chi theo giờ, bấm mã mở chứng từ. Nút: Phiếu chi, Phiếu thu
   khác (thu ngân); Chuyển quỹ, Lịch sử chốt (chủ, quản lý); Chốt quỹ hôm nay.
5. **Phiếu chi, phiếu thu khác**: loại thu chi, số tiền, quỹ; loại cần xe, nhân viên, thầu thì hiện ô đó; quỹ tiền
   mặt sắp âm thì hỏi "Vẫn lưu?". Trang phiếu: In (khổ hóa đơn, có chỗ ký), Hủy kèm lý do (chủ, quản lý).
6. **Chốt quỹ**: sổ tính, ô tiền đếm được, lệch hiện ngay khi gõ; lệch thì bắt ghi lý do. Chốt lại chỉ chủ, quản lý.
7. **Trang Công nợ** (menu Công nợ): tab Khách nợ mình (mỗi khách: số đơn nợ, tổng, đơn cũ nhất và số ngày; tìm mã,
   tên, SĐT; sắp theo nợ lâu nhất hoặc tổng nợ; "Thu nợ" mở khung khách), tab Mình nợ nhà cung cấp ("Trả nợ" mở trang
   nhà cung cấp).

## Báo cáo, trang chính, xuất Excel (bản vẽ 17, anh Dũng chốt 28/12/2026, bản 0.11.0)

Bản vẽ: [giao-dien/ban-ve-17-bao-cao.html](giao-dien/ban-ve-17-bao-cao.html) (tab Quy tắc là luật). Tiêu chí: đặc tả 010.

1. **Trang chính** (`/`): người có quyền Xem báo cáo thấy bản đầy đủ: nút Hôm nay / Tháng này, ô số (doanh thu có ▲▼
   so cùng kỳ, lãi gộp và %, số đơn, lợi nhuận tạm tính khi xem tháng, khách nợ và phần quá 90 ngày, nợ nhà cung cấp),
   biểu đồ cột doanh thu, lãi gộp 14 ngày, bảng hàng bán chạy, khung "Việc cần để ý" (mỗi dòng có nhãn và nút Mở),
   khung "Quỹ lúc này" (người quản lý quỹ). Người khác thấy bản rút gọn: đơn mình bán hôm nay, tiền mặt, chuyển khoản
   mình thu, két theo sổ (người lập phiếu thu chi), việc của mình.
2. **Sau đăng nhập**: có Xem báo cáo → trang chính; có Bán hàng → màn bán hàng; còn lại → trang chính rút gọn.
3. **Trang Báo cáo** (menu Báo cáo): cột trái 5 báo cáo (Lợi nhuận, Bán hàng theo…, Chi phí, Sổ quỹ, Công nợ); hàng ô
   lọc một dòng (từ ngày, đến ngày, gộp theo, khách, thầu, nhóm, món, người bán, Bỏ lọc), đổi ô nào số đổi ngay (không
   tải lại trang, địa chỉ giữ lọc); nút Xuất Excel góc phải tiêu đề.
4. **Lợi nhuận**: ô số, biểu đồ cột doanh thu và lợi nhuận theo kỳ, bảng theo kỳ có dòng Cộng; đang lọc khách, thầu,
   nhóm, món, người bán thì chỉ tới lãi gộp, ô chi phí "—", dòng ghi vì sao; dòng chưa có giá vốn có dòng ghi riêng.
5. **Bán hàng theo…**: nút xem theo (thời gian, khách, thầu dẫn khách, món, nhóm, người bán) và so (doanh thu, lãi gộp,
   số đơn); ô tìm khách, thầu, món; chưa chọn dòng → thanh ngang 10 cao nhất; bấm dòng → đường theo kỳ, mỗi dòng một màu
   giữ tới khi bỏ chọn, tối đa 8.
6. **Chi phí**: thanh ngang theo loại chi, bảng loại, số phiếu, tiền, tỷ lệ; bấm tên loại mở sổ quỹ lọc loại đó.
7. **Sổ quỹ** (báo cáo): ô chọn quỹ (có "Tất cả các quỹ", không tính chuyển quỹ), cột thu, chi mỗi ngày (bấm cột mở sổ
   quỹ ngày đó), đường tồn cuối ngày, bảng theo ngày.
8. **Công nợ theo tuổi**: nút Khách / Thầu dẫn khách / Nhà cung cấp; cột 0–30, 31–60, 61–90, trên 90 ngày; nhãn đỏ
   "quá 90 ngày".
9. **Xuất Excel**: nút ở góc mỗi danh sách; file `<trang>-<ngày>.xlsx`, mọi dòng khớp lọc, cột như trang, tiền là số;
   báo cáo có dòng ghi khoảng ngày, ô lọc ở đầu file. Trang Hàng hóa: một nút "Xuất Excel" ra bảng đang xem, kèm 4
   cột bắt buộc, nhập lại được; muốn sửa thêm trường thì thêm cột theo file mẫu (khung Nhập file). Chốt 28/12/2026.
10. **Chờ giao chỉ xem**: người có "Xem hàng hóa" không có "Bán hàng" (Thủ kho) vào Chờ giao sau đăng nhập, thấy
   thẻ, mở đơn, không có nút thao tác.

## Khách theo số, dữ liệu KiotViet (đặc tả 011, bản 0.12.0, chờ anh Dũng xem)

Không có bản vẽ mới: theo kiểu các trang đang có. Tiêu chí: đặc tả 011.

1. **Ô Khách màn bán hàng**: gõ chữ số thì tìm số trước; đúng đủ số của một khách thì khách đó đứng đầu, Enter là
   chọn. Số chưa có ai: dòng "+ Thêm khách mới với số này" (mở khung thêm khách, số điền sẵn); số đã có thì không có
   dòng thêm. Trong khung thêm khách, gõ số của khách khác: "Số này là của KH…" kèm nút chọn khách đó (không tạo khách).
2. **Xin số**: khách đã chọn chưa có số thì thẻ khách có dòng "Khách chưa có số – xin số", ô nhập số và nút "Lưu số".
3. **Dữ liệu KiotViet** (tab của Thiết lập cửa hàng, chỉ Giám đốc): ngày chốt chuyển (Chưa đặt / ngày); khung Nhập
   hóa đơn cũ (file mẫu do công cụ `kvhoadon` tạo; lỗi thì "File có lỗi, chưa nhập gì" và danh sách dòng lỗi); khung
   So nợ với file khách KiotViet ("Khớp N khách · Lệch M khách" và bảng lệch theo mã); Danh sách lệch của lần nhập mới
   nhất; Các lần nhập.
4. **Hóa đơn cũ**: trong danh sách đơn và khi mở đơn có nhãn "Nhập từ KiotViet", dòng "Hóa đơn cũ KiotViet · Bảng giá
   … · Sửa từ … / Đã sửa thành …"; bản in tiêu đề "HÓA ĐƠN CŨ KIOTVIET", không có mã QR.
5. **Nợ đầu kỳ nhà cung cấp**: trang nhà cung cấp, Giám đốc thấy khung "Nợ đầu kỳ" (ngày nợ, số nợ, ghi chú) khi nhà
   cung cấp chưa có khoản nào; khoản đã nhập hiện ở bảng phiếu nhập với nhãn "Nợ đầu kỳ", trả bằng Trả tiền như
   phiếu nhập.

## Chưa chốt

- Độ dày dòng, dòng nhóm cùng loại, phần chi tiết mở dưới dòng: giữ như hiện nay, anh Dũng chưa yêu cầu
  đổi.
