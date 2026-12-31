# Hệ thống vận hành Thuận Tiến – Vấn đề, nhu cầu, yêu cầu

Dec 12, 2026 · @Dung · Bản nháp v0.5

> v0.6 (20/12/2026, xong đặc tả #4 bán hàng tại quầy, bản 0.2.0): đã làm BH-01 (tìm hàng khi bán), BH-02 (khách lẻ; chưa khách đứng tên, công trình), BH-07, BH-09 (hóa đơn bán, phiếu trả, phiếu tạm tính có QR; chưa phiếu giao, báo giá), BH-12 (mẫu mặc định), TC-02, HH-05 (giá tay: giá lẻ, giá sàn), HH-13, QT-07 (phần thiết lập bán hàng). Chi tiết: specs/002-ban-hang-tai-quay.

> v0.5 (16/12/2026): thêm HD-06 (giá vốn theo đơn nhập cho hàng đặt chưa biết trước mẫu, giá; chưa xếp giai đoạn) và câu hỏi mở kèm theo.

> v0.4 (12/12/2026, khi viết đặc tả #1): HH-04 bỏ combo, chỉ còn hàng chế biến một bước; HH-08 thêm xóa mềm cho hàng nhập sai chưa có chứng từ; HH-09 nhập qua công cụ chuyển file KiotViet sang mẫu nhập của hệ thống; thêm KH-07 (hàng nguyên / lẻ, GĐ2).

> v0.3 (12/12/2026, chốt phạm vi bước 4, xem docs/pham-vi.md): dời KH-01, 02, 03 (lô, giá vốn theo lô), SX-01, 02, 03 (phiếu cắt, phần dư), HH-12 (bảng giá theo công thức), phần sửa mẫu của BH-12 sang GĐ2; thêm KHG-01 (danh mục khách); TC-03 GĐ1 tính nợ theo đơn; KiotViet tắt hẳn sau GĐ2 (còn dùng chấm công tới lúc đó). HH-05 GĐ1 nhập giá tay; QT-04 lên GĐ1 (nhập hóa đơn cũ thay số dư đầu kỳ); 1.0.0 = ngày tắt hẳn KiotViet.
> v0.2 (12/12/2026): thêm HH-12, HH-13 (bảng giá theo công thức, làm tròn là thiết lập), BH-12 (mẫu in tùy chỉnh), QT-07, QT-08 (thiết lập hệ thống, quyền chi tiết); mở rộng QT-01 (chức vụ); chốt PN-09 = 250.000 đ/tháng; thêm mục "Tài liệu và dữ liệu cần bổ sung".

## Lộ trình phát triển

Đang ở bước 1–3. Mỗi bước có đầu ra riêng; anh Dũng duyệt xong mới sang bước sau.

1. **Vấn đề** – viết rõ chuyện gì đang hỏng, ai chịu, bằng chứng. *(tài liệu này)*
2. **Người dùng và nhu cầu** – ai dùng, họ cần làm gì. *(tài liệu này)*
3. **Yêu cầu** – hệ thống phải làm gì (chức năng), làm tốt cỡ nào (phi chức năng), ưu tiên P1/P2/P3. *(tài liệu này)*
4. **Phạm vi và lộ trình bản phát hành** – chốt cái gì vào bản 1, bản 2; tiêu chí "xong".
5. **Thiết kế** – sơ đồ dữ liệu (công trình, đơn, chuyến, nhân viên), luồng công việc, phác màn hình, cách nối KiotViet.
6. **Chọn công nghệ và cách làm** – nền tảng, nơi chạy, ai làm, ai bảo trì, chi phí.
7. **Xây dựng theo vòng lặp** – mỗi vòng 1–2 tuần ra 1 phần dùng được.
8. **Thử nghiệm** – chạy song song với cách cũ 1–2 tuần, đối chiếu.
9. **Triển khai và đào tạo** – hướng dẫn 1 trang cho từng vai trò.
10. **Vận hành và cải tiến** – đo theo mục tiêu ở mục "Mục tiêu và cách đo", sửa theo phản hồi.

## Vấn đề

Phần việc con người của cửa hàng (phân việc giao hàng, tính lương, theo dõi nội quy, tính hoa hồng) đang chạy bằng trí nhớ và công sức của anh Dũng. Lý do gốc: thông tin cần để làm những việc đó không được ghi lại có cấu trúc ở đâu cả.

**Phát biểu vấn đề:** Anh Dũng muốn rút khỏi vận hành hằng ngày trong 1–2 năm. Nhưng hiện mỗi đơn giao, mỗi kỳ lương, mỗi khoản hoa hồng đều cần anh nhớ, hỏi lại hoặc đọc ghi chú tay. KiotViet ghi được hàng bán, giá, khách đứng tên, nhưng không ghi được những gì xảy ra quanh đơn hàng.

### KiotViet không ghi được

| Thông tin cần | Ví dụ | Hiện ghi ở đâu |
| --- | --- | --- |
| Công trình | Nhà ông A ở kênh Quốc Gia | Không có; khách đứng tên = chủ nhà |
| Vai trò quanh đơn | Chủ nhà trả tiền, thầu B dẫn khách, thợ C nhận hàng | Không có; nhớ trong đầu |
| Một thầu nhiều công trình | Thầu B làm 3 nhà cùng lúc | Không tách được |
| Nhiều địa chỉ giao | Cùng đơn giao 2 nơi | Ghi chú tự do |
| Cách giao | Khách tự lấy / xe nhà / xe lôi | Ghi chú tự do, 352 đơn không ghi |
| Người đi giao | Tài xế + 1 hoặc nhiều phụ | Ghi chú tự do, viết tắt không dấu ("tinh" = Tín) |
| Số chuyến | Cát 5 chuyến | 1 phiếu, không đếm được chuyến |
| Phí giao | Thu khách, trả xe lôi | "Thu khác"; 110/169 đơn xe lôi không ghi |
| Phiếu in có các trường trên | Phiếu giao cho tài xế | Mẫu in KiotViet không có chỗ |

### KiotViet cũng không quản lý được hàng hóa kiểu VLXD

- **Phần dư sau khi cắt:** cắt hoặc chẻ tôn, cắt sắt, cắt tấm nano/poly xong, phần còn lại không tự vào kho, khó tìm lại, phải tự tạo mã tôn lẻ.
- **Lô hàng:** gạch khác lô lệch tông, tôn khác cuộn lệch màu. Không giữ được hàng cùng lô cho khách đặt, không có giá vốn riêng từng lô.
- **Sơn pha:** base + tiền màu, màu của từng thùng theo khách. Đang phải dùng mã tiền màu + ghi chú tay.
- **Đối soát chuyển khoản:** đánh dấu đơn đã trả bằng tay.
- **Không gắn thêm hệ thống bên cạnh được:** KiotViet không hỗ trợ kết nối API, mẫu in không thêm trường riêng.

### Hệ quả đang thấy (số liệu 22/7–10/12/2026)

- Không tính được lương hay phụ cấp theo chuyến, theo người: phải đọc ghi chú từng đơn.
- Không tính được hoa hồng thầu/thợ theo công trình, không biết thầu nào dẫn bao nhiêu doanh thu.
- Không biết chi phí thật một chuyến giao, nên không biết phí giao đang thu có đủ không.
- Chấm công tự chấm mới đạt \~68%; khoảng 78% lương bị tạm ứng trước ngày trả. Lương đang tính tay.
- Nội quy mới (từ 07/12/2026) có quỹ chuyên cần, ngày nghỉ, bồi thường, nhưng chưa có chỗ ghi để áp dụng đều tay.
- Mọi quyết định phân xe, phân người trong ngày đi qua anh Dũng hoặc ba.

## Mục tiêu và cách đo

Mục tiêu chung: phần việc con người chạy được khi anh Dũng không có mặt, và người quản lý thuê mới tiếp quản được chỉ bằng hệ thống và tài liệu. Số hiện tại để trống là chưa có số liệu; cần đo trước khi làm để so sánh sau.

| Mã | Mục tiêu | Cách đo | Hiện tại | Đích sau 3 tháng chạy |
| --- | --- | --- | --- | --- |
| M1 | Mọi đơn giao có đủ dữ liệu có cấu trúc | % đơn có cách giao, người giao, địa chỉ, công trình | \~80% có ghi cách giao (dạng ghi chú; 352/1.815 đơn không ghi) | ≥ 98% |
| M2 | Lương tính từ dữ liệu, không tính tay | Số giờ anh Dũng bỏ ra mỗi kỳ lương | \~1 giờ/tháng | ≤ 1 giờ, chỉ duyệt |
| M3 | Phân việc giao hàng không cần anh Dũng | Số lần mỗi ngày anh Dũng hoặc ba phải quyết phân xe, phân người | Nhiều lần mỗi ngày, việc tốn thời gian nhất (cần đo số giờ) | 0, người quản lý hoặc thu ngân tự làm |
| M4 | Hoa hồng, công nợ theo công trình tính được ngay | Thời gian trả lời câu "thầu B tháng này được bao nhiêu" | Phải lục sổ | < 1 phút |
| M5 | Nội quy áp dụng đều | % ngày nghỉ, vi phạm có ghi nhận trong hệ thống | ? | 100% |
| M6 | Thu ngân không chậm hơn | Thời gian bán 1 đơn 5 dòng hàng, so với KiotViet | ? | Không chậm hơn KiotViet |

M6 là điều kiện bắt buộc: hệ thống mới mà làm thu ngân chậm hơn thì nhân viên sẽ quay lại bấm KiotViet và bỏ trống thông tin.

## Người dùng và nhu cầu

Có 6 nhóm người dùng trực tiếp. Khách hàng (chủ nhà, thầu, thợ) không dùng hệ thống ở giai đoạn 1, nhưng là đối tượng được ghi nhận.

| Người dùng | Số người | Thiết bị (giả định) | Việc cần làm trên hệ thống | Khó khăn hiện nay |
| --- | --- | --- | --- | --- |
| Chủ (anh Dũng, ba) | 2 | Điện thoại, máy tính | Xem tình hình ngày, duyệt lương, duyệt nợ và giảm giá vượt mức, xem hoa hồng | Phải có mặt hoặc hỏi lại mới biết |
| Quản lý cửa hàng (sẽ thuê) | 1 | Máy tính, điện thoại | Điều phối chuyến giao, duyệt nghỉ, ghi vi phạm, chốt công | Chưa có người; mọi việc đang nằm ở anh Dũng |
| Thu ngân | 2 | Máy tính quầy | Bán hàng, gắn công trình và vai trò, chia chuyến, in phiếu giao, thu tiền | Phải nhớ cách ghi chú; mẫu in thiếu trường |
| Tài xế | 3 | Điện thoại riêng | Xem chuyến được giao, xác nhận đã giao, ghi người nhận, chụp ảnh | Nhận việc bằng miệng; không có bằng chứng giao |
| Công nhân, phụ xe | 2 | Điện thoại riêng | Chấm công, xem lịch, xem chuyến mình đi phụ | Không thấy công của mình được tính thế nào |
| Kế toán thuê ngoài | 1 | Máy tính | Lấy bảng lương, tạm ứng, số liệu BHXH | Nhận số liệu rời rạc |

Thứ tự đưa vào dùng: **thu ngân** trước, vì bán hàng là việc chính và là bước ghi nhận nhiều thông tin nhất. Sau đó đến quản lý hàng hóa và tồn kho. Điều phối giao hàng và các nhóm còn lại dùng từ GĐ2.

### Nhu cầu chính (dạng câu chuyện người dùng)

- Là **thu ngân**, tôi muốn chọn công trình có sẵn khi bán, để không phải gõ lại địa chỉ và tên thầu mỗi lần.
- Là **thu ngân**, tôi muốn chia một đơn thành nhiều chuyến giao (khác ngày, khác địa chỉ), để biết còn bao nhiêu hàng chưa giao.
- Là **thu ngân**, tôi muốn in phiếu giao có địa chỉ, người nhận, tài xế, phụ, để tài xế không phải hỏi lại.
- Là **quản lý**, tôi muốn thấy bảng chuyến chờ giao trong ngày và gán xe, tài xế, phụ, để không cần hỏi chủ.
- Là **tài xế**, tôi muốn xem chuyến của mình trên điện thoại và bấm "đã giao", để chuyến được tính công.
- Là **công nhân**, tôi muốn xem công, ngày nghỉ, tạm ứng và quỹ chuyên cần của mình, để không phải hỏi lại.
- Là **chủ**, tôi muốn biết thầu B tháng này dẫn bao nhiêu doanh thu, đã thu bao nhiêu, được hoa hồng bao nhiêu.
- Là **chủ**, tôi muốn bảng lương cuối tháng tự tính từ công, chuyến, phụ cấp, tạm ứng, quỹ chuyên cần, và tôi chỉ việc duyệt.
- Là **chủ**, tôi muốn được báo khi có đơn bán dưới giá vốn, giảm giá vượt mức hoặc thiếu thông tin giao.

## Giai đoạn đề xuất

Không có API nên hệ thống mới không chạy cạnh KiotViet từng phần được. Đến ngày chuyển, hệ thống mới phải làm được mọi việc hằng ngày KiotViet đang làm. Trước ngày đó, KiotViet vẫn là nơi nhập liệu và lưu trữ chính.

1. **GĐ0 – Chuẩn bị dữ liệu (đang làm, trên KiotViet):** chuẩn hóa danh mục, chốt sổ quỹ, kiểm kê tồn, nhân viên nhập đúng. Dữ liệu sạch thì mới chuyển sang được.
   - Cổng qua: tồn nhóm giá trị cao (sắt, tôn, xi măng, sơn, gạch) khớp thực tế; sổ quỹ khớp tiền thật.
2. **GĐ1 – Bản chạy được đầu tiên:** chỉ những gì cần để thu ngân bỏ KiotViet và bán trên hệ thống mới. Làm theo thứ tự: bán hàng (khách, công trình, cách giao, chia chuyến, in phiếu) → hàng hóa và bảng giá → tồn kho (giá vốn bình quân), nhập hàng, công nợ theo đơn. Mỗi đơn ghi đủ thông tin giao (địa chỉ, khu vực, cách giao, xe, người đi giao) để GĐ2 có sẵn dữ liệu. Hóa đơn điện tử tạm làm tay.
   - Cổng qua: chạy thử 2–4 tuần, đối chiếu cuối ngày với KiotViet, lệch tồn và tiền = 0, thu ngân không chậm hơn. Sau đó thu ngân bán trên hệ thống mới; KiotViet còn dùng cho chấm công (chốt 12/12/2026).
     Đổi 31/12/2026: không chạy hai nơi. Nhân viên bán bằng phiếu giấy, KiotViet chỉ nhập lại từ phiếu; từ ngày chốt chuyển, phiếu nhập vào hệ thống mới. Đối chiếu bằng đếm két, kiểm kho; sửa chỗ cần sửa; ổn rồi thu ngân bán trực tiếp trên máy (đặc tả 011, câu chuyện 4).
   - Tắt hẳn KiotViet khi GĐ2 làm xong chấm công (NS-03).
3. **GĐ2 – Bổ sung từng phần:** điều phối giao hàng (bảng chuyến, danh mục xe), hóa đơn điện tử, nhân sự và lương, tồn theo lô và giá vốn theo lô, phiếu cắt và phần dư, hàng đặt theo lô, bảng giá theo công thức, sửa mẫu in, đối soát chuyển khoản, hoa hồng, cảnh báo giá.
4. **GĐ3 – Mở rộng:** gợi ý xếp xe tự động theo khoảng cách và tải trọng, dự báo tồn kho, quản lý khách hàng, sale ngoài, Zalo OA, bán online, website.

Nguyên tắc: GĐ1 chỉ gồm những gì cần để hệ thống bắt đầu chạy; mỗi bản cập nhật sau thêm một phần nhỏ. Tính lương hiện chỉ mất khoảng 1 giờ/tháng nên chưa ưu tiên. Điều phối giao hàng cần thêm dữ liệu về nơi giao, khoảng cách, xe đang có, xe nào chạy được, nên để GĐ2; GĐ1 chỉ ghi nhận đủ thông tin giao trên từng đơn để tích dữ liệu.

## Danh mục yêu cầu chức năng

Toàn bộ nhu cầu đã biết, cột GĐ là đề xuất để anh Dũng sắp lại. Mã giữ cố định để sau này dẫn chiếu.

### A. Hàng hóa và danh mục

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| HH-01 | Hàng hóa: mã, mã vạch, tên, nhóm nhiều cấp, thương hiệu, hình ảnh, mô tả | 1 |
| HH-02 | Đơn vị tính cơ bản + đơn vị quy đổi (cây/m, hộp/que, thùng/viên/m²), mỗi đơn vị một giá | 1 |
| HH-03 | Hàng cùng loại: sản phẩm cha + thuộc tính (độ dày, màu, sóng, khổ, mô đun, loại…) | 1 |
| HH-04 | Hàng chế biến ~~một bước~~ (tôn sóng = cuộn phẳng × 1, cát Loại 2 = Loại 1 × 1). Không dùng combo: combo trên KiotViet chỉ là cách lách (chốt 12/12/2026). Sửa 15/12/2026: một hoặc nhiều nguyên liệu; nguyên liệu được là hàng chế biến (tôn chẻ trữ lại, sau làm máng xối, hộp chụp đầu), không thành vòng; hàng chế biến có tồn | 1 |
| HH-05 | Bảng giá: giá lẻ, giá thầu; giá theo công thức (sắt hộp = barem × đơn giá/kg; giá mét = giá cây ÷ 6 × 1,15). GĐ1 nhập giá tay (chốt 12/12/2026) | 1 (giá tay) · 2 (công thức) |
| HH-06 | Trọng lượng / barem theo mã để quy đổi kg ↔ cây ↔ m | 1 |
| HH-07 | Mã hàng đặt: có trong danh mục, không trữ sẵn; vẫn có tồn (hàng khách không lấy, đặt dư), hết tồn vẫn bán được để đặt (sửa 15/12/2026) | 1 |
| HH-08 | Ngừng kinh doanh thay vì xóa; đổi mã, đổi tên không làm sai đơn cũ. Hàng nhập sai, chưa có chứng từ thì xóa được: chỉ đánh dấu xóa, người dùng không thấy, quản trị viên xem ~~và khôi phục~~ được (chốt 12/12/2026). Sửa 16/12/2026: bản 0.1.0 không khôi phục được hàng đã xóa, chỉ xem lại; khôi phục tính ở bản sau | 1 |
| HH-09 | Nhập danh mục từ file xuất KiotViet (nhóm, thuộc tính, đơn vị, hàng chế biến, giá). Chốt 12/12/2026: công cụ chuyển file KiotViet sang mẫu nhập của hệ thống (dùng lúc chuyển sang); hệ thống nhập, xuất danh mục theo mẫu của mình | 1 |
| HH-10 | Vị trí trong kho, tồn tối thiểu, cảnh báo sắp hết | 2 |
| HH-11 | Dự báo tồn kho theo tốc độ bán, gợi ý số lượng và thời điểm đặt hàng | 3 |
| HH-12 | Bảng giá do quản trị viên thiết lập: nhiều bảng giá (lẻ, thầu…); giá từng hàng nhập tay hoặc tính bằng công thức; công thức dùng được biến thông tin hàng (giá vốn, barem/trọng lượng, thuộc tính như độ dày, khổ, dài, giá ở bảng giá khác…); xem trước kết quả trước khi lưu; đổi bảng giá có nhật ký và không làm đổi đơn cũ | 2 |
| HH-13 | Quy tắc làm tròn giá là thiết lập (mức làm tròn, lên/xuống/gần nhất, theo dòng hay theo đơn), quản trị viên chỉnh được | 1 |

### B. Kho và lô hàng

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| KH-01 | Tồn theo lô: mỗi lần nhập tạo lô (số lô NCC, ngày, tông màu gạch, số cuộn tôn) | 2 |
| KH-02 | Bán chọn lô hoặc tự lấy lô cũ trước; cảnh báo khi một đơn phải lấy từ 2 lô khác tông, khác cuộn | 2 |
| KH-03 | Giá vốn đích danh theo lô cho hàng có lô (gạch, tôn cuộn, sơn pha); bình quân cho hàng rời (cát, đá, xi măng) | 2 |
| KH-04 | Kiểm kho, điều chỉnh tồn có lý do và người duyệt | 1 |
| KH-05 | Nhập tồn đầu kỳ khi chuyển từ KiotViet (sau kiểm kê) | 1 |
| KH-06 | Hàng hỏng, bỏ đi gắn với biên bản bồi thường theo nội quy | 2 |
| KH-07 | Hàng nguyên / lẻ (que hàn hộp / que, bát nano bịch / cái, sơn xịt thùng / chai…): tồn nguyên và lẻ riêng; phiếu xé lẻ (1 hộp → số lẻ đếm thực); cảnh báo xé hộp mới khi còn hàng lẻ; nhắc xé khi bán thiếu hàng lẻ | 2 |

### C. Sản xuất và cắt hàng

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| SX-01 | Phiếu cắt: lấy nguyên liệu (cuộn, tấm, cây) → thành phẩm theo quy cách khách + phần dư + hao hụt; kho tự trừ và cộng | 2 |
| SX-02 | Quy tắc theo loại hàng: tôn cuộn cắt theo chiều dài, chẻ theo khổ (khổ thành phẩm ≤ khổ nguyên liệu, dư = khổ còn lại × dài); sắt cây 6 m (đoạn dư theo m); tấm nano, poly, panel (dài × rộng); cán sóng (phẳng → sóng, có hệ số hao) | 2 |
| SX-03 | Phần dư tự thành hàng trong danh mục, gắn với hàng gốc, có kích thước và giá theo công thức (vd tôn lẻ theo tấc); tìm được theo kích thước | 2 |
| SX-04 | Trước khi cắt nguyên liệu mới, gợi ý phần dư vừa quy cách | 2 |
| SX-05 | Giá vốn phân bổ theo chiều dài, diện tích; hao hụt ghi riêng để biết tỷ lệ hao thật | 2 |
| SX-06 | Ghi người cắt, máy (máy cán tôn) trên phiếu cắt, làm dữ liệu công cán tôn | 2 |
| SX-07 | Thanh lý phần dư quá nhỏ hoặc tồn quá lâu (phế liệu, bán ký) | 3 |
| SX-08 | Dập tôn hình (ý tưởng 15/12/2026, anh Dũng): nhân viên vẽ, nhập hình chấn/dập tôn (máng xối, hộp chụp đầu, diềm…) trên máy, có kích thước từng cạnh, in kèm phiếu; khỏi vẽ tay. Bổ sung 27/12/2026: hình hiện lên màn hình cho thợ thấy cần làm gì, cách nhập phải dễ để nhân viên tự nhập được; làm sau. Câu hỏi: mục "Câu hỏi mở", SX-08 | 2 |

### D. Bán hàng

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| BH-01 | Tìm hàng gõ không dấu, theo mã, thuộc tính, kích thước (tìm cả phần dư) | 1 |
| BH-02 | Hóa đơn bán: nhiều đơn vị tính, giảm giá theo dòng và theo đơn, thu khác (phụ xe; không in chữ "phí giao", xem mau-in.md), nhiều hình thức trả | 1 |
| BH-03 | Khách đứng tên hóa đơn (thường là chủ nhà) tách với người liên quan nội bộ: thầu, thợ, người dẫn khách, người trả tiền | 1 |
| BH-04 | Công trình: địa chỉ, chủ nhà, thầu, thợ; một thầu nhiều công trình; tạo công trình ngay lúc bán | 1 |
| BH-05 | Báo giá → đơn đặt → hóa đơn, theo mẫu đã chốt | 1 (đơn đặt) · 2 (báo giá) |
| BH-06 | Đơn đặt giao nhiều đợt, mỗi đợt một hóa đơn; tự tính phần còn lại | 1 |
| BH-07 | Trả hàng, đổi hàng (đã làm ở 0.2.0) | 1 |
| BH-08 | Hóa đơn điện tử: kết nối nhà cung cấp HĐĐT, đúng thuế suất từng nhóm (sắt 10%, hàng khác 8% tới 31/12/2026) | 2 (GĐ1 làm tay) |
| BH-09 | In hóa đơn, phiếu giao, báo giá có các trường riêng và mã QR chuyển khoản | 1 |
| BH-10 | Cảnh báo bán dưới giá vốn, giảm vượt mức, đơn vị bất thường; giảm vượt mức cần người duyệt | 2 |
| BH-11 | Quà công trình (mỗi 70 triệu đã thu, hàng có lời) | 2 |
| BH-12 | Mẫu in tùy chỉnh (như KiotViet): quản trị viên sửa mẫu hóa đơn, phiếu giao, báo giá, phiếu cắt…; mẫu có chỗ trống (biến) hệ thống tự điền khi in; có mẫu mặc định, xem trước, chọn khổ giấy; nhiều mẫu cho một loại phiếu | 1 (mẫu mặc định) · 2 (sửa mẫu) |
| KHG-01 | Danh mục khách: mã, tên, điện thoại, địa chỉ, nhóm (lẻ, thầu…); nhập danh sách khách từ file xuất KiotViet; xem các đơn của khách, đơn nào chưa trả, tổng nợ | 1 |

### E. Hàng đặt

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| HD-01 | Thu cọc trên đơn đặt, trừ khi giao | 1 |
| HD-02 | Khách đặt vượt tồn hoặc cần cùng lô (vd còn 10 m² gạch, khách cần 100 m²): đề xuất đặt mới đủ số, giao cùng một lô; phần cũ giữ lại bán lẻ | 2 |
| HD-03 | Đơn mua NCC gắn với đơn khách; hàng về thành lô giữ riêng cho khách đó, người khác không bán nhầm; giá vốn theo lô mới | 2 |
| HD-04 | Tôn cùng cuộn (vd cuộn còn 20 m, khách cần 50 m): chọn cắt từ cuộn mới, ghi số cuộn trên đơn; đoạn cũ ở lại kho | 2 |
| HD-05 | Nhắc khi hàng đặt quá hẹn chưa về hoặc khách chưa lấy | 2 |
| HD-06 | Giá vốn theo đơn nhập cho hàng đặt chưa biết trước mẫu, giá (vd gạch theo mẫu: đặt về mới biết mẫu nào, giá bao nhiêu). Cần cơ chế: tạo hoặc gắn mẫu vào danh mục khi hàng về; áp giá vốn của đơn nhập vào đơn bán đã lập trước; một đơn nhập nhiều mẫu; phần đặt về không bán hết thành tồn kho với giá vốn nào. Cách làm chưa chốt, xem câu hỏi mở (thêm 16/12/2026) | chưa xếp |

### F. Sơn pha và sơn đặt

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| SP-01 | (Cả nhóm F dời sang GĐ3, anh Dũng 27/12/2026: quá phức tạp cho GĐ1.) Đơn sơn pha: hãng, dòng, base, quy cách, mã màu, số thùng, cọc | 3 |
| SP-02 | Nhập sơn pha: mỗi thùng = base + tiền màu (mức nhạt / trung / đậm); giá vốn theo thùng; gắn với đơn khách | 3 |
| SP-03 | Giá bán tiền màu cố định theo hãng, mức, cỡ (quy tắc 08/11/2026) | 3 |
| SP-04 | Nhãn dán thùng có tên khách và mã màu; lịch sử màu theo khách và công trình để pha lại đúng màu | 3 |

### G. Nhập hàng và nhà cung cấp

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| NH-01 | Phiếu nhập tạo lô; chi phí nhập (vận chuyển, bốc dỡ) phân bổ vào giá vốn | 1 (không lô, giá vốn bình quân) · 2 (tạo lô) |
| NH-02 | Nhập theo kg thực, bán theo cây / m theo barem; ghi kg thực so với barem để biết NCC giao thiếu | 1 |
| NH-03 | Hàng đặt gắn với đơn khách (xem E); phần nhập sơn pha dời sang GĐ3 cùng nhóm F (27/12/2026) | 1 |
| NH-04 | Công nợ NCC, phiếu trả NCC | 1 |
| NH-05 | Đơn mua NCC; nhận đủ hay thiếu; số đo thực tế kèm ảnh (cát, đá đo trên thùng xe) | 2 |
| NH-06 | Lịch sử giá nhập theo NCC; giá nhập đổi thì đề xuất sửa giá bán | 2 |

### H. Thu tiền, công nợ, sổ quỹ

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| TC-01 | Sổ quỹ tách tiền mặt và ngân hàng; mọi khoản chi có phiếu và loại (xăng theo xe, sửa xe, lương, hoa hồng, trả NCC) | 1 |
| TC-02 | Mã QR VietQR trên hóa đơn, nội dung chuyển khoản = mã đơn | 1 |
| TC-03 | Công nợ khách theo khách, theo công trình, theo đợt giao. GĐ1 (chốt 12/12/2026): nợ tính theo đơn; khách trả tiền thì chọn trả đơn nào cũng được, không chọn thì trừ vào đơn cũ nhất trước | 1 (theo đơn) · 2 (theo công trình) |
| TC-04 | Đối soát chuyển khoản tự động: tiền vào đúng tài khoản ngân hàng của cửa hàng (thiết lập trong hệ thống), nội dung có mã đơn, đủ tiền → đơn tự chuyển "đã thanh toán". Lệch tiền hoặc sai cú pháp → danh sách chờ xử lý | 2 |
| TC-05 | Hạn mức nợ theo khách; người bán không tự duyệt nợ | 2 |
| TC-06 | Hoa hồng thầu/thợ theo công trình, tính trên tiền đã thu; chủ duyệt trước khi chi | 2 |

### I. Giao hàng

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| GH-01 | Mỗi đơn có cách giao bắt buộc: khách tự lấy / xe nhà / xe lôi | 1 |
| GH-02 | Chia đơn thành nhiều chuyến: hàng, số lượng, địa chỉ, ngày | 1 |
| GH-03 | Mỗi chuyến ghi xe, tài xế, 0 đến nhiều phụ, giờ hẹn, người nhận, số điện thoại | 1 |
| GH-04 | Phí giao (in ra gọi là "phụ xe", xem mau-in.md): phần thu khách, phần trả xe lôi; gợi ý theo bảng phí | 1 |
| GH-05 | Bảng điều phối theo ngày: chuyến chờ giao, gán xe và người, xe nào đang bận | 2 |
| GH-06 | Tài xế xem chuyến trên điện thoại, bấm "đã giao", chụp ảnh | 2 |
| GH-07 | Chi phí chuyến (xăng dầu, phí xe lôi) → chi phí một chuyến | 2 |
| GH-08 | Địa chỉ giao có khu vực (xã, ấp) hoặc vị trí trên bản đồ; chọn lại địa chỉ cũ của công trình | 1 |
| GH-09 | Danh mục xe: biển số, loại xe, tải trọng, xăng hay dầu, đường nào vào được, trạng thái (rảnh, đang giao, đang sửa) | 2 |
| GH-10 | Gợi ý xếp xe và ghép chuyến tự động theo khoảng cách, tải trọng, xe rảnh, giờ hẹn | 3 |

### J. Nhân sự

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| NS-01 | Hồ sơ nhân viên: chức vụ, lương, phụ cấp, ngày vào làm; dữ liệu nhạy cảm chỉ chủ xem | 1 (tài khoản, chức vụ) · 2 (lương, hồ sơ) |
| NS-02 | Tạm ứng, công nợ nhân viên; tự trừ vào lương | 2 |
| NS-03 | Chấm công trên điện thoại (thay chấm công KiotViet) | 2 |
| NS-04 | Ngày nghỉ theo nội quy: báo trước ≥ 3 ngày, 4 ngày/tháng, tự cộng hoặc trừ quỹ chuyên cần | 2 |
| NS-05 | Tính lương tháng, xuất phiếu lương theo mẫu đã chốt | 2 |
| NS-06 | Lịch làm và phân việc trong ngày (quầy, cán tôn, xe) | 2 |
| NS-07 | Khoản lương theo chuyến, theo công cắt (lấy từ I và C) | 2 |
| NS-08 | Vi phạm, biên bản, bồi thường hàng hỏng (80% / 50% / 100%) | 2 |

### K. Quản trị và báo cáo

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| QT-01 | Phân quyền: mỗi người một tài khoản; mỗi tài khoản đúng một chức vụ (chủ, quản lý, thu ngân, tài xế, công nhân…); mỗi chức vụ trỏ tới một bộ quyền, tài khoản mặc định dùng chung bộ đó; sửa quyền cho riêng một tài khoản thì sao bộ quyền chức vụ thành bộ mới (id mới) của riêng tài khoản đó rồi thêm, bớt, sửa trên bộ mới | 1 |
| QT-02 | Nhật ký sửa (ai, gì, lúc nào); không xóa cứng dữ liệu | 1 |
| QT-03 | Báo cáo bán hàng, lãi gộp theo ngày, tháng, nhóm hàng, người bán (thay file phân tích xuất tay) | 1 |
| QT-04 | Nhập lịch sử hóa đơn KiotViet cũ để tra cứu và so sánh. Chốt 12/12/2026: nhập toàn bộ hóa đơn cũ, không mất lịch sử; hệ thống mới dùng các thông tin dùng được của hóa đơn cũ (vd công nợ theo đơn); công nợ lệch thì sửa bằng phiếu thu trên hệ thống mới; thay cho nhập số dư đầu kỳ | 1 |
| QT-05 | Sao lưu tự động (dời sang GĐ sau, anh Dũng 28/12/2026), xuất Excel mọi danh sách | 1 |
| QT-06 | Báo cáo ngày gửi Zalo: đơn, chuyến, tiền, cảnh báo | 2 |
| QT-07 | Màn hình thiết lập cho quản trị viên (bảng giá, làm tròn, mẫu in, quyền…); mỗi thiết lập có giá trị mặc định; đổi thiết lập có nhật ký (ai, từ giá trị nào sang giá trị nào, lúc nào) | 1 |
| QT-08 | Quyền chi tiết bật/tắt theo chức vụ và quyền riêng từng tài khoản: xem giá vốn, xem lãi, xem lương và hồ sơ, giảm giá vượt mức, cho nợ, điều chỉnh tồn, sửa thiết lập. Kiểm quyền ở máy chủ | 1 |
| QT-09 | API và MCP cho toàn hệ thống (anh Dũng chốt 22/12/2026): mọi phần (hàng hóa, bán hàng, khách hàng, công nợ, kho, giao hàng, nhân sự, báo cáo, thiết lập) có API có bảo mật và công cụ MCP để AI agent (Claude hoặc bên thứ ba) đọc và làm việc thay người, vd agent chuyên quản lý danh mục hàng. Mỗi agent một tài khoản, khóa riêng, thu hồi được; quyền theo từng phần, cùng hệ thống quyền với nhân viên (QT-01, QT-08), kiểm ở máy chủ; mọi việc ghi nhật ký đứng tên agent; giới hạn số lần gọi. Mặc định: đọc tự do; ghi chờ người duyệt (theo lô, xem cũ → mới rồi áp dụng); việc dính tiền (hóa đơn, phiếu thu, hủy đơn, lương) agent chỉ soạn, người xác nhận; từng đặc tả quyết riêng. Làm phần nền (tài khoản agent, khóa, máy chủ MCP) sau phân quyền và tài khoản nhân viên, rồi tới các phần đã xong (hàng hóa, bán hàng trước) | 1 |

### L. Mở rộng sau

| Mã | Yêu cầu | GĐ |
| --- | --- | --- |
| MR-01 | Quản lý khách hàng: lịch sử mua theo giai đoạn xây, nhắc chăm sóc lại | 3 |
| MR-02 | Sale ngoài, cộng tác viên: tài khoản riêng, khách của ai, hoa hồng | 3 |
| MR-03 | Zalo OA: nhắn khách từ hệ thống, chia hội thoại cho nhân viên, gửi báo giá và hóa đơn | 3 |
| MR-04 | Bán online, sàn, website | 3 |
| MR-05 | Kết nối đơn vị vận chuyển ngoài | 3 |
| MR-06 | Quyền riêng có thời hạn: hết hạn tự thu lại (vd cho quyền duyệt giảm giá khi chủ đi vắng) | 3 |

## Yêu cầu phi chức năng

Những điều này quyết định nhân viên có chịu dùng hay không, và hệ thống có chạy được khi anh Dũng rút ra hay không.

| Mã | Yêu cầu | Mức cần đạt |
| --- | --- | --- |
| PN-01 | Tốc độ bán | Bán 1 đơn 5 dòng không chậm hơn KiotViet; tìm hàng ra kết quả dưới 1 giây |
| PN-02 | Dễ dùng | Tiếng Việt, chữ to, ít bước; người mới dùng được sau 1 buổi hướng dẫn; chỉ bắt buộc những trường thật cần |
| PN-03 | Chạy khi có sự cố | Mất mạng vẫn bán được (chế độ ngoại tuyến hoặc phiếu tay nhập lại khi có mạng); không mất đơn |
| PN-04 | Không lệch dữ liệu | Tồn kho, công nợ, sổ quỹ luôn khớp nhau; có báo cáo đối chiếu cuối ngày |
| PN-05 | Thiết bị | Thu ngân trên máy tính quầy; tài xế, công nhân, chủ trên điện thoại (Android phổ thông), không cần cài ứng dụng nếu được |
| PN-06 | In | In phiếu giao trên máy in hiện có của cửa hàng (khổ giấy cần xác nhận) |
| PN-07 | Bảo mật | Mỗi người 1 tài khoản; lương, CCCD chỉ chủ xem; tài khoản quản trị đứng tên công ty |
| PN-08 | Sao lưu | Sao lưu tự động mỗi ngày; khôi phục được trong 1 ngày |
| PN-09 | Chi phí | Tổng chi phí chạy (máy chủ, API, tên miền…) tối đa 250.000 đồng/tháng, ngang KiotViet (chốt 12/12/2026) |
| PN-10 | Bảo trì được bởi người khác | Công nghệ phổ biến, có tài liệu; một lập trình viên thuê ngoài tiếp quản được trong 1 tuần. Không phụ thuộc anh Dũng (điều cốt lõi 4) |
| PN-11 | Chuyển từ KiotViet sang | Nhập được hàng hóa, khách, NCC, công nợ, tồn và lịch sử hóa đơn từ file xuất KiotViet; chạy thử song song trước ngày chuyển |

## Ràng buộc, giả định, ngoài phạm vi

### Ràng buộc

- KiotViet không hỗ trợ kết nối API, nên không gắn được hệ thống bên cạnh. Đến ngày chuyển, hệ thống mới phải thay được việc bán hàng, hàng hóa, tồn kho, nhập hàng, thu tiền.
- Trước ngày chuyển, KiotViet là nơi nhập liệu và lưu trữ chính. Dữ liệu chuyển sang bằng file xuất của KiotViet.
- Hóa đơn điện tử tạm làm tay trên trang của nhà cung cấp; kết nối vào hệ thống ở GĐ2.
- Tiền mặt eo hẹp: làm từng phần, chi phí chạy thấp.
- Cửa hàng không được ngừng bán ngày nào vì hệ thống mới.
- Nội quy (từ 07/12/2026), mẫu chứng từ và phiếu lương đã chốt là luật nghiệp vụ hệ thống phải theo.

### Giả định cần kiểm tra

| Giả định | Cách kiểm tra | Nếu sai |
| --- | --- | --- |
| Nhà cung cấp HĐĐT đang dùng có API | Hỏi kế toán, hỏi nhà cung cấp | Đổi sang nhà cung cấp có API |
| File xuất KiotViet đủ để chuyển dữ liệu (đơn vị quy đổi, thuộc tính, combo, công nợ) | Xuất thử, nhập thử | Nhập tay phần thiếu |
| Có dịch vụ báo giao dịch tự động dùng được với tài khoản Sacombank | Thử một dịch vụ trung gian | Đối soát bằng sao kê tải về |
| Tài xế, công nhân có điện thoại thông minh và dùng được | Hỏi từng người | Quản lý xác nhận thay |
| Cửa hàng có internet ổn định | Kiểm tại chỗ | Thêm mạng dự phòng 4G |
| Máy in ở quầy in được từ trình duyệt | In thử | Mua máy in nhiệt |

### Ngoài phạm vi

- Kế toán, thuế, BHXH: chỉ xuất số liệu cho kế toán, không tự tính.
- Các mục giai đoạn 3 (nhóm L) chỉ ghi để thiết kế dữ liệu không chặn đường, chưa làm.

## Câu hỏi mở cho anh Dũng

Cần trả lời trước khi sang bước 4 (phạm vi). Anh trả lời thẳng dưới từng câu hoặc bình luận vào đây.

**Đặc tả 011: chuyển dữ liệu sang, chạy song song (QT-04, KH-05; trả lời 29/12/2026)**

- [x] Hóa đơn cũ không trừ tồn kho. Giai đoạn đầu tồn kho theo kiểm kê; hóa đơn nhập vào có ngày sau ngày kiểm kê đợt
  đầu của mặt hàng đó mới trừ tồn kho (29/12/2026).
- [x] Lấy từ hóa đơn cũ: khách, công nợ, hàng, giá. Người bán để dạng chữ, không tạo nhân viên mới, không nối với
  nhân viên; nối sau (29/12/2026).
- [x] Hóa đơn cũ có món đã ngừng bán thì vẫn nhập, nối tới món đó (ngừng bán vẫn nối được, chỉ món đã xóa mới không).
  Khách cũng vậy (29/12/2026).
- [x] Quỹ tiền mặt: đợt nhập đầu tiên anh Dũng tự tạo (29/12/2026).
- [x] Trước khi nhập phải làm sạch dữ liệu: dữ liệu cũ rất loạn dù được nhập trên KiotViet (29/12/2026).
- [x] Dữ liệu xuất lại 30/12/2026 (bản gốc ở docs/du-lieu-nhay-cam/du-lieu-30-12/). Đặt hàng trên KiotViet là nhân
  viên nhập sai: không nhập (30/12/2026).
- [x] Gộp khách: chỉ gộp khách không có số điện thoại. Khách cùng tên mà khác số thường là người khác nhau, không gộp
  (30/12/2026).
- [x] Giá nhập và số kg: làm tôn, sắt trước. Anh Dũng gửi giá nhập tôn sắt gần đây và số kg trên phiếu nhập
  (30/12/2026).
- [x] Giá vốn tính theo kg trên phiếu nhập; barem dùng để nhân ra giá bán (công thức làm sau, HH-12). Lần này chỉ
  ghi nhận giá nhập và kg. Số liệu, nơi nhập ghi ở docs/noi-bo/quy-tac-gia.md (30/12/2026).
- [x] Hàng thường: sắt Cường Phát, Tây Nam, Titan gộp chung một mã, lấy barem Cường Phát làm chuẩn (30/12/2026).
- [x] Thép vằn nhập theo cây, kg chỉ để tham khảo. Sắt la, sắt V nhập theo kg, không có barem. Tôn PU, tấm panel bán
  theo mét, không có kg. Tôn các cuộn khác: ghi kg/m khi cuộn về kho (30/12/2026).
- [x] Chuyến tự đi lấy hàng tính vào giá vốn: công, dầu, hao mòn xe; chia theo kg của chuyến (NH-01) (30/12/2026).
- [x] Mặt hàng còn thiếu kg, giá nhập (anh Dũng chưa tìm được số): để trống. Sau này AI agent nhập phiếu nhập giúp
  (QT-09), gặp món còn thiếu thì phải hỏi lại anh Dũng, không tự đoán, không lấy barem thay (30/12/2026).
- [x] Mã ghi "chưa nhập" = 3 tháng gần đây không nhập nhưng trên kệ còn, hàng bán chậm: giữ đang bán, không đổi
  ngừng bán (30/12/2026).
- [x] Xi măng: trước đây Hà Tiên An Giang và Hà Tiên Kiên Giang gộp chung mã `ximang-hatien`. Mã cũ giữ cho hóa đơn
  cũ rồi để ngừng bán; tạo 2 mã mới, tồn theo kiểm kê (31/12/2026).
- [x] Gộp khách không số: chỉ gộp KH000374 vào KH000048 (anh Dũng xác nhận cùng một người); các khách khác giữ
  nguyên, vì không phân biệt được (31/12/2026).
- [x] Tìm khách theo số điện thoại thay vì theo tên (đổi luật đặc tả 003, làm trong đặc tả 011): thu ngân gõ số; có
  thì chọn, chưa có thì thêm khách mới với số đó. Khách mới bắt buộc có số; khách không cho số thì bán khách lẻ (trả
  đủ, không nợ). Một số chỉ thuộc một khách: không cho lưu số trùng, máy chỉ ra khách đang giữ số đó. Người nhà dùng
  chung số thì là một khách, mua riêng hay chung là chuyện nhà họ. Khách cũ không số vẫn dùng, chọn tới thì máy nhắc
  xin số (31/12/2026; dữ liệu 30/12: 438/554 khách có số, không số nào trùng; 116 khách không số).
- [x] Chạy song song: không chạy hai nơi. Từ ngày chốt chuyển, phiếu giấy nhập vào hệ thống mới thay KiotViet;
  có chỗ cần sửa thì sửa, ổn rồi mới bán trực tiếp trên máy (31/12/2026).
- [x] Đơn khách lẻ còn nợ / trả dư (4 đơn trong file 30/12): cân cả 4 đơn về 0, coi như đã trả đủ; anh Dũng cho là
  nhân viên quên ghi (31/12/2026).
- [x] Khách cũ số điện thoại sai dạng: bỏ số, giữ khách (xóa khách thì hóa đơn cũ lỗi); số nhập sau này phải đúng
  dạng 10 chữ số. File hóa đơn KiotViet (kể cả bản ẩn danh) không đưa lên repo công khai (31/12/2026).
- [x] Mã ngừng kinh doanh trên KiotViet phần lớn là mã tạm (tồn kho chưa quản được, nhân viên chọn bừa): không gộp,
  không đưa sang hệ thống mới; mã đã xóa và mẫu gạch ốp lát cũ cũng vậy. Hóa đơn cũ giữ để xem doanh thu, không
  tính lợi nhuận. Gạch xây giữ (một mẫu, nhiều lò gạch, lò nào tiện lấy lò đó) (31/12/2026).
- [x] Gạch mới: anh Dũng kiểm kho lại các mẫu tồn rồi nhập; bán theo thùng hay m², bán lẻ theo viên, mẫu tồn không
  rõ nhà cung cấp, mẫu đặt (chỉ bán tiếp mẫu biết đặt được, đặt từ nhà cung cấp nào): đặc tả riêng sau (31/12/2026).
- [x] Phiếu chi cũ: xăng dầu, nhân công là chi phí; trả nhà cung cấp, trả khách chỉ là dòng tiền (31/12/2026).
- [x] Hàng cũ, phiếu chi cũ xử ở bước làm sạch ngoài hệ thống, chỉ đưa dữ liệu đã sạch vào; không làm chức năng
  trên hệ thống chỉ để dùng một lần (31/12/2026).
- [x] Hệ thống mới có ô "tính vào chi phí" trên phiếu chi như KiotViet, mặc định theo loại phiếu chi; có sẵn vài loại,
  người lập thêm được loại khác. Làm sau đặc tả 011 (bổ sung đặc tả 009) (31/12/2026).

**Đặc tả 010: báo cáo, sao lưu, xuất Excel (QT-03, QT-05; hỏi và trả lời 28/12/2026)**

- [x] Báo cáo xem theo thầu, theo khách, theo món hàng, theo thời gian; mỗi kiểu một công thức. Có ô lọc, ô chọn:
  đổi lọc thì bảng báo cáo đang hiện tự tính lại. Có biểu đồ; biểu đồ cũng đổi theo lọc đang chọn (28/12/2026).
- [x] Báo cáo hay xem: lời lỗ; chi phí và các loại chi phí; sổ quỹ; công nợ (28/12/2026).
- [x] Ai xem: chủ và quản lý (28/12/2026).
- [x] Số liệu báo cáo tính sẵn trong cơ sở dữ liệu; máy chủ chỉ lấy ra, trình bày cho đẹp (lúc xem, lúc xuất)
  (28/12/2026).
- [x] Sao lưu tự động: anh Dũng 28/12/2026 "để giai đoạn sau" (ý đã nói: mỗi đêm một bản, giữ 30 bản, giữ ở cơ sở
  dữ liệu; chỗ lưu cụ thể hỏi lại khi làm).
- [x] Xuất Excel: mọi danh sách có nút "Xuất Excel", xuất đúng các dòng đang lọc (28/12/2026).
- [x] Sửa bản vẽ 17 (28/12/2026): "lời lỗ" đổi tên "Lợi nhuận", biểu đồ có cả doanh thu; xem theo khách, thầu có ô
  tìm để xem từng người; bấm một dòng (vd món hàng) thì dòng sáng lên, biểu đồ chỉ hiện cái đó; bấm thêm cái khác thì
  thêm vào, cái cũ vẫn còn; bấm lại lần nữa mới bỏ.
- [x] Trang chính sau đăng nhập (28/12/2026): bỏ danh sách đường dẫn tạm; hiện các số quan trọng nhất (anh Dũng để Claude
  chọn, xem bản vẽ 17 tab Trang chính). Người không có quyền xem thì vào thẳng trang khác (thu ngân: Bán hàng; soạn hàng:
  Chờ giao).
- [ ] (Giai đoạn sau) Sao lưu "giữ ở cơ sở dữ liệu" (hỏi lại 28/12/2026): giữ thành bản chụp/nhánh trong cùng dự án Neon (đề xuất),
  hay thành bảng nằm trong chính cơ sở dữ liệu đang chạy (mất cơ sở dữ liệu là mất luôn bản sao lưu, và ăn vào
  dung lượng gói miễn phí)? Có cần thêm một bản tải về máy mỗi tuần không?

**Đặc tả 009: sổ quỹ, công nợ (TC-01, TC-02, TC-03; hỏi và trả lời 27/12/2026)**

Anh Dũng 27/12/2026: "các việc bạn nói ra, có vẻ ổn" (đồng ý các đề xuất 1–11; câu 12 để sau).

- [x] Quỹ: một quỹ tiền mặt (két quầy), mỗi tài khoản ngân hàng một quỹ. Thêm nhiều tài khoản ngân hàng được;
  thêm, sửa tài khoản ở Thiết lập, không nằm ở màn bán hàng. Lúc thanh toán có chuyển khoản, người bán chọn tài
  khoản nhận ở ô chọn (dropdown).
- [x] Số dư đầu: ngày bắt đầu dùng nhập số thật một lần (đếm két, số dư ngân hàng); sau đó máy tự cộng trừ.
- [x] Loại chi: xăng (chọn xe), sửa xe (chọn xe), lương, tạm ứng lương (chọn nhân viên), hoa hồng (chọn thầu),
  trả nhà cung cấp, tiền xe nhập, điện nước, ăn uống, khác. Thu khác: bán phế liệu, khác. Chủ thêm, bớt loại ở
  thiết lập.
- [x] Phiếu chi: thu ngân lập được, vào sổ ngay, không chờ duyệt; chủ xem nhật ký. Hạn mức: là thiết lập, mặc định
  để trống (không giới hạn); có số thì phiếu chi vượt số đó chỉ chủ, quản lý lập (chốt 27/12/2026).
- [x] Chốt quỹ cuối ngày: đếm két, nhập số thật; lệch so với sổ thì ghi lý do; chủ xem lịch sử chốt. Mỗi ngày
  chốt một lần, không bàn giao ca (chốt 27/12/2026).
- [x] Nộp tiền mặt vào ngân hàng, rút ra: phiếu chuyển quỹ, không tính thu chi.
- [x] Lương, tạm ứng, hoa hồng GĐ1: chỉ ghi phiếu chi đúng loại kèm người nhận; bảng lương, hoa hồng tự tính
  (GĐ2) đọc lại các phiếu này.
- [x] Phiếu không sửa, chỉ hủy kèm lý do; chủ, quản lý hủy.
- [x] Xem: chủ, quản lý xem đủ các quỹ, mọi ngày; thu ngân chỉ thấy quỹ tiền mặt hôm nay (để chốt két).
- [x] In phiếu chi, phiếu thu khác theo khổ hóa đơn hiện có, có chỗ ký người nhận; ảnh chứng từ để GĐ2.
- [x] Trang Công nợ tổng: khách nợ mình (số đơn, tổng, đơn cũ nhất bao nhiêu ngày), mình nợ nhà cung cấp, nút sang
  thu hoặc trả.
- [ ] Xuất sổ quỹ KiotViet (vài tuần) để làm danh sách loại thu chi cho sát: để sau (anh Dũng 27/12/2026).
- [x] Mã QR chuyển khoản (anh Dũng 27/12/2026 hỏi vì chưa thấy QR khi chọn chuyển khoản): làm trong đặc tả 009,
  xem ghi chú dưới mục này.

- [x] Danh sách ngân hàng (chốt 27/12/2026): dùng đủ danh sách thành viên NAPAS do VietQR công bố (78 ngân hàng,
  ví; 50 cái tạo được QR), nằm sẵn trong phần mềm, cập nhật bằng lệnh; ô chọn có tìm (tên viết tắt, mã, tên đầy
  đủ). Dùng chung cho tài khoản cửa hàng, hồ sơ nhân viên, nhà cung cấp (thêm ô ngân hàng cho nhà cung cấp). Tài
  khoản cửa hàng chọn ngân hàng không tạo được QR thì vẫn lưu, máy báo. Tên ngân hàng gõ tay cũ: máy tự khớp,
  không khớp thì giữ chữ cũ, gắn nhãn "chọn lại ngân hàng".
- [x] Làm đặc tả 009 khi anh vắng (27/12/2026): anh chọn "làm hết, duyệt sau": em vẽ bản vẽ 16, viết đặc tả, kế
  hoạch, việc, làm code theo các câu đã chốt; chỗ tự quyết ghi trong đặc tả; anh xem lại, chưa release 0.10.0 khi
  anh chưa duyệt.

Ghi chú mã QR (xem 27/12/2026): QR hiện ở khung xem trước sau F9 và trên hóa đơn in còn nợ, không hiện lúc chọn
Chuyển khoản ở ô trả tiền. Máy thử chưa ghi tên ngân hàng và số tài khoản nên chỉ hiện "Chưa có thông tin tài
khoản để tạo mã QR". Tên ngân hàng hiện gõ tay, phải đúng một trong 9 tên máy biết (Vietcombank, BIDV…), gõ khác
thì không có QR mà không báo rõ. Đặc tả 009 đề xuất: tài khoản thêm ở Thiết lập, ngân hàng chọn trong danh sách;
chọn chuyển khoản ở ô trả tiền thì hiện ngay QR của tài khoản đã chọn với số tiền chuyển.

**Đặc tả #7: nhập hàng, nhà cung cấp, kiểm kho (NH-01, 02, 04; KH-04; ghi 26/12/2026)**

- [x] Ai lập phiếu nhập (trả lời 26/12/2026): thực tế là thủ kho; hiện chưa có thủ kho và chưa bàn phân quyền,
  nên tài khoản nào cũng nhập được. Lưu phiếu nhập là tự cộng tồn, không có bước duyệt.
- [x] Chi phí nhập (trả lời 26/12/2026): tiền xe, bốc dỡ tính hết vào giá vốn, chia theo đơn vị cơ bản. Sắt, tôn
  nhập theo kg: chia tiền xe theo kg. Giá vốn một đơn vị bán = (giá nhập một kg + tiền xe một kg) × số kg của
  đơn vị đó (vd 1 cây sắt, 1 mét tôn). Nhập tôn ghi cả số kg và số mét.
  Bổ sung 26/12/2026: xe ngoài tính tiền theo kg, giá một kg tùy nơi; hàng ít khi bán theo kg. Kg lấy theo cân
  thực, cân mẫu (cân một tấm nhân lên), barem, số nhà máy báo hoặc ước tính; tôn theo số ghi trên phiếu. Phiếu NCC
  thường ghi 2, 3 cột đơn vị tự quy đổi (gạch: thùng, m²; tôn: mét, kg; sắt: kg, bó, cây).
- [x] Cách ghi phiếu nhập (chốt 26/12/2026, anh duyệt đề xuất đơn giản, mục đích là biết giá vốn từng đơn vị):
  mỗi dòng có hàng; số lượng + đơn vị (chọn trong các đơn vị của hàng, máy quy về đơn vị cơ bản để cộng tồn);
  tổng kg (máy điền = số lượng × trọng lượng trong danh mục, sửa được theo số trên phiếu hoặc số cân; khác danh mục
  thì hiện "nặng/nhẹ hơn barem x%" để biết NCC giao thiếu, NH-02); thành tiền (số trên phiếu). Cả phiếu một ô
  tiền xe: giá một kg hoặc tổng tiền, chia theo kg. Giá vốn một đơn vị cơ bản = (thành tiền + tổng kg × tiền xe
  một kg) / số lượng quy về đơn vị cơ bản. Không chọn "nguồn kg". Hàng thiếu trọng lượng trong danh mục: nhắc gõ kg.
  Anh chấp nhận mặc định barem cho bây giờ (26/12/2026). Ý sau này: tôn cùng số dem nhưng mỗi cuộn in số kg khác
  nhau (hàng nhẹ ký, hàng đủ ký) nên cần hiệu chỉnh kg theo từng cuộn, đi cùng quản lý lô (KH-01, GĐ2).
- [x] Tiền xe hai cách (chốt 26/12/2026; bỏ cách "Từng dòng" anh thử rồi thấy rối): Theo kg (giá một kg, xe ngoài);
  Tổng tiền (xe nhà, thuê chuyến; chia theo kg). Gửi chành: anh cộng phí chành vào thành tiền của dòng, tiền xe 0.
  NCC chở tới, phí nằm trong giá: tiền xe 0. Tiền xe 0 thì không bắt nhập kg (hàng đặt bao phí khó biết kg, số
  lượng ít). Có tiền xe mà dòng thiếu kg: bắt gõ kg (cố gắng tìm kg khi lấy hàng), không chia tạm theo tiền; lưu
  xong hỏi có ghi kg vào trọng lượng của hàng trong danh mục không.
- [x] Bán khi tồn không đủ (trả lời 26/12/2026): cho bán âm. Ý sau này: tồn kho đã kiểm soát được thì thẻ không
  vào Soạn hàng được khi kho thiếu; giai đoạn đầu (chưa kiểm kho kỹ) không chặn, để hệ thống không bị khựng.
- [x] Kiểm kho (chốt 26/12/2026, anh duyệt đề xuất của Claude): kiểm dần từng nhóm hàng hoặc vài mặt hàng; đang
  kiểm vẫn bán, tồn máy lấy lúc nhập số đếm từng dòng (hàng đã soạn chờ xe vẫn là tồn, phải đếm); người kiểm nhập
  số đếm theo đơn vị bất kỳ của hàng, mỗi dòng lệch có lý do (đếm sai lần trước, hư hỏng, mất, nhập sai, hao cắt
  hoặc đo không chính xác, chưa rõ); chủ duyệt cả phiếu một lần rồi tồn mới đổi; dòng đánh dấu "số ước tính" cho
  tôn cuộn, hàng theo mét (cân được cuộn thì nhập kg, quy ra mét theo barem); mỗi hàng ghi "kiểm lần cuối", sau
  này có thể chỉ chặn soạn hàng với hàng đã kiểm. Để sau: in phiếu đếm theo kệ, kiểm bằng điện thoại, mức lệch
  nhỏ không cần duyệt.
- [x] Công nợ NCC (trả lời 26/12/2026): vừa số tổng, vừa xem từng phiếu nhập đã trả hết chưa. Nhà cung cấp là
  một trang riêng. Trả NCC phải có phiếu chi. Thiết kế tách hai luồng: giá vốn, lợi nhuận (trên giấy) và tiền
  thực tế (dòng tiền).
- [x] Trả hàng lỗi cho NCC (trả lời 26/12/2026): lỗi phát hiện lúc nhập thì trả ngay, phiếu nhập ghi số nhận
  thấp hơn, không cần phiếu riêng. Lỗi phát hiện sau một thời gian: NCC đồng ý đổi thì xử lý riêng (anh chưa
  rành, bàn sau); không đồng ý thì làm phiếu hủy.
- [x] Dữ liệu NCC (trả lời 26/12/2026): KiotViet không có danh sách NCC hay công nợ NCC; hiện anh quản lý chưa
  tốt, không có dữ liệu để nhập.
- [x] Đổi đơn vị cơ bản khi đã có hóa đơn hoặc tồn (trả lời 26/12/2026): gác lại, sau này làm chức năng riêng.
  Giờ cần thì làm tay: tạo hàng mới, sửa đơn sang, xóa hàng cũ.
- [x] Hệ số hao hàng chế biến (trả lời 26/12/2026): ô nguyên liệu của hàng chế biến có thêm hệ số = số đơn vị
  mỗi nguyên liệu cần để làm ra 1 đơn vị hàng chế biến, mặc định 1.
- Ý để sau (anh Dũng 26/12/2026): phiếu hủy hàng (hư hỏng nặng không bán được), phiếu xuất dùng nội bộ.

**Vấn đề và mục tiêu**

- [ ] **Sửa đơn cũ** (ghi 22/12/2026): anh nói sửa = hủy đơn cũ, lập đơn mới thay thế, giữ ngày bán cũ, chỉ
  ngày cập nhật khác. Còn hỏi: đưa vào đặc tả bán hàng (#4) trước khi dùng thật hay để đặc tả đơn hàng (#6);
  ai được sửa; đơn mới mã mới hay giữ mã cũ kèm đuôi; tiền đã trả, phiếu thu chuyển sang đơn mới thế nào;
  đơn đã có phiếu đổi trả có sửa được không.
- [ ] Phân việc giao hàng hiện mất khoảng bao nhiêu giờ mỗi ngày, gồm những việc gì (gọi khách, xếp xe, gọi tài xế, xếp hàng lên xe…)? (điền M3)
- [x] Đã chốt 12/12/2026: ưu tiên bán hàng → hàng hóa, tồn kho → điều phối giao hàng. Dự báo tồn kho làm sau.
- [ ] Ai là người quản lý sẽ dùng hệ thống: đã có người dự kiến chưa? Ba có dùng không?

**Luật nghiệp vụ cần chốt**

- [x] Khách trên đơn (đặc tả #5a; trả lời 23/12/2026):
  - Trùng số điện thoại: cho phép, lọc lại sau khi có dữ liệu.
  - Nhân viên được tạo khách, tạo ngay ở màn hình bán hàng (khách mới tới đặt hàng luôn).
  - Hóa đơn luôn đứng tên khách (chủ nhà); áp thành nội quy. Thầu tự kêu đồ, tự xây thì thầu là khách.
  - Một khách nhiều công trình; một thầu nhiều công trình của nhiều khách. Chọn khách thì địa chỉ giao tự
    điền theo lần giao gần nhất, sửa tay được.
  - Thầu bảo lãnh mà khách trả, hoặc thầu kêu đồ, thu tiền khách rồi trả cửa hàng: đơn cần ghi thầu nào và
    vai trò của thầu; ai chịu nợ tùy người trả tiền.
  - Không có đơn khách trả một phần, thầu trả một phần: mỗi đơn một người chịu nợ (thầu đứng ra thay thì
    thầu chịu nợ).
  - Gộp thầu và thợ làm một (tính chất như nhau). Khách tự tới mua mà biết thầu của khách thì vẫn ghi thầu
    vào đơn (vai trò "khách tự kêu"), để biết mối kết nối.
  - Sửa cùng ngày, thay các ý về vai trò ở trên: chỉ có hai loại, **khách** và **thầu** (thợ gộp vào thầu).
    Thầu đứng ra kêu đồ thì thầu là khách của đơn đó (đứng tên, chịu nợ). Thầu dẫn khách tới thì thầu bảo
    đảm cho đơn. Khách tự tìm tới thì không có thầu. Người chịu nợ luôn là khách của đơn.
  - Ô Thầu trên đơn chỉ có một nghĩa: thầu dẫn khách, bảo đảm cho đơn (cách A). Quen thầu của khách sau đó
    thì chỉ ghi thầu vào các đơn sau, đơn trước không tính. Chọn khách thì ô Thầu (như địa chỉ giao) tự điền
    theo đơn gần nhất của khách, sửa được.
  - Bán nợ phải chọn khách: ô Khách trống là khách lẻ, khách lẻ không được nợ (máy không cho thanh toán thiếu).
  - Thanh toán có bước xem trước (anh Dũng đề xuất 23/12/2026, làm ở 5a): F9 hiện hóa đơn xem trước, chưa
    lưu, có QR theo tiền chuyển khoản hoặc còn nợ; thu ngân kiểm tiền rồi bấm Hoàn thành (F9/Enter) hoặc Hủy
    (Esc, về màn hình như cũ). Lần xem trước đầu tiên giữ sẵn mã BH cho nháp, Hủy rồi xem lại dùng đúng mã đó;
    dãy số hóa đơn nhảy cóc khi nháp đã giữ mã bị xóa: chấp nhận. Khách chuyển khoản lúc nhận hàng hoặc vài
    ngày sau: lập phiếu thu chuyển khoản (đã có), QR trên hóa đơn in.

- [ ] Lương tài xế và phụ: cố định theo ngày công, hay có thêm khoản theo chuyến? Theo chuyến thì tính theo số chuyến, khoảng cách, hay tải nặng?
- [x] Bảng phí giao thu khách: theo cách giao, khoảng cách, hay giá trị đơn? Đơn bao nhiêu thì miễn phí?
  Trả lời 24/12/2026 (theo đề xuất): GĐ1 thu ngân gõ tay "Phụ xe", máy chưa tự tính; bảng phí khi anh
  Dũng chốt (docs/noi-bo/phi-giao-hang.md).
- [x] Xe lôi: cửa hàng trả hay khách trả? Mức trả cố định hay thỏa thuận từng chuyến? Trả lời 24/12/2026:
  tùy trường hợp. Khách trả thì đưa vào phụ thu của đơn (in ra cho khách); cửa hàng trả thì ghi ở ô
  thông tin riêng, chỉ nội bộ biết, không in. Số tiền gõ tay từng chuyến.
  Đổi 25/12/2026: gọi là **xe ngoài**; Phụ xe là tiền thu khách (in), ô Xe thu của chuyến là tiền xe ngoài
  thu cửa hàng (nội bộ, để trống được, ghi bổ sung sau); hai số khác nhau được (specs/004-giao-hang quyết định 3).
- [ ] Hàng nào cho đổi trả (ghi 20/12/2026)? Ví dụ tôn đã cắt thì không trả, chưa cắt thì đổi sang tôn
  mỏng hơn được. Ghi theo nhóm hàng, từng mặt hàng, hay theo cách bán (bán theo mét = đã cắt)? Hiện máy
  không chặn, nhân viên quyết định (đặc tả 002 tiêu chí 6.13).
- [x] Ghi chuyến (ghi 21/12/2026): nhân viên quen ghi hết những gì khách đặt ra giấy hoặc ghi chú, không
  lập đơn đặt; cơ chế đơn đặt, chia chuyến (GH-02, GH-03) cần làm lại cho hợp thói quen đó. Anh Dũng dời
  việc này tới sau khi xong công nợ và khách hàng; tới đó hỏi lại cách nhân viên đang ghi.
  Anh Dũng kể 24/12/2026:
  - Cách đang làm: khách đặt, nhân viên viết tay phiếu, dán lên bảng; ai rảnh nhìn bảng soạn hàng; hai thu
    ngân xếp đơn nào giao trước, lúc nào; người soạn tự sắp nhau đi hoặc bắt cặp; đơn cần hơn 1 phụ thì hỏi
    thu ngân. Tài xế, phụ có điện thoại thông minh.
  - Cách dùng được ngay (GĐ1): thu ngân nhận đơn trước, lúc sắp chuyến thì gán xe, tài xế, phụ kho; thường
    ghi thêm các thông tin đó sau, khi xe đi giao.
  - Trường hợp gặp 24/12/2026: hẹn giao hết trong ngày, rồi chỉ giao một phần, phần còn lại chuyến sau. Phải
    xử lý được (đơn đặt, giao nhiều đợt: đặc tả #6, BH-06, GH-02).
  - Bản lý tưởng (GĐ2–3, GH-05, 06, 09, 10): máy biết xe nào đang giao, sắp trống, tài xế và phụ đi làm hôm
    nay, tự tính giờ hẹn và nói đơn có nhận giao hôm nay được không; tự chia chuyến sao cho đơn vẫn có lời,
    tính phụ thu; tự xếp mỗi chuyến đi mấy nhà (hoặc một phần cho nhà nào), gán tài xế, phụ; tài xế, phụ
    nhận chuyến trên app (có giới hạn thời gian), soạn hàng, đang giao (khách thấy vị trí hoặc trạng thái),
    tới nơi, giao xong; máy tính giờ về, nối chuyến tiếp ở chỗ gần mà không về kho; dữ liệu dùng để tính
    lương, đãi ngộ. GĐ1 nên ghi lại được dữ liệu cho bản này (giờ soạn, đi, tới, xong; ai đi chuyến nào).
  - Tiền và ký nhận khi giao nhiều chuyến (24/12/2026): hiện chuyến cuối mới ký nhận, thu tiền; có khách
    trả trước lúc đặt. Anh Dũng muốn giao tới đâu ký nhận tới đó, tiền chuyến cuối trả cũng được. Hai cách,
    anh Dũng để tới đặc tả #6 (đơn đặt) mới chọn:
    1. (Claude đề xuất) Đơn đặt giữ hàng, giá; mỗi chuyến một phiếu giao = hóa đơn của chuyến (khách ký,
       ghi "đã giao tới nay / còn lại"); tiền trả trước, trả chuyến cuối đều ghi vào đơn đặt, máy tự trừ vào
       các chuyến đã giao, cũ trước; nợ chỉ tính hàng đã giao, trả dư là tiền gửi; chuyến cuối in bảng kê
       cả đơn. Khớp BH-06, dùng lại nợ theo đơn, trả hàng, tồn kho trừ lúc hàng rời kho.
    2. Một hóa đơn cho cả đơn, các chuyến chỉ là phiếu xuất: khách chỉ có một tờ, nhưng nợ, tồn, hạn trả
       lệch với hàng thực giao; phải làm lại phần nợ, hóa đơn cho hóa đơn chưa giao hết.
    Đơn giao một chuyến (đa số) gắn thẳng vào hóa đơn ở phần 5b.
  Chốt 25/12/2026 (đặc tả #6, bản vẽ 12 docs/tai-lieu-chot/giao-dien/ban-ve-12-don-dat-chia-chuyen.html; anh
  Dũng chọn theo đề xuất):
  - Mọi đơn có giao (Xe nhà, Xe ngoài, Hẹn lấy) là **đơn đặt**: màn bán hàng nút cuối là "Lưu đơn đặt", chưa ra
    hóa đơn. Khách lấy ngay: "Hoàn thành", ra hóa đơn như cũ.
  - Trang Chờ giao: cột Đơn đặt → Soạn hàng → Đang giao → Xong hôm nay. Thẻ là **phần giao** của một đơn đặt:
    chọn món, số lượng để tách; hai phần cùng đơn ở cùng cột, chưa lên xe thì tự gom. **Chuyến xe** gom một hay
    nhiều phần giao (nhiều đơn), mỗi chuyến một màu; xe, tài xế, phụ, Xe thu ghi theo chuyến.
  - Tiền khách trả lúc đặt (cọc hay trả hết) là tiền trả trước của đơn đặt (HD-01). Mỗi phần giao ra một hóa
    đơn lúc Xe đi (hẹn lấy: lúc Khách đã lấy), khách ký phần đó; tồn kho trừ lúc đó. Nợ chỉ tính hàng đã giao;
    tiền đã trả tự trừ vào các phần, cũ trước (cách 1 ở trên).
  - Đơn đặt giữ giá lúc đặt. Không giữ hàng trong kho; trang hàng hóa có cột "đang đặt".
  - Khung chi tiết thẻ làm được mọi việc của đơn đang giao: lập phiếu thu, trả hàng đã giao, bớt hàng chưa
    giao, Khách không lấy.
  - Đơn bán ở bản 0.5.0 trở về trước giữ nguyên cách cũ. Báo giá để GĐ2.
- [ ] Xe đi giao (ghi 21/12/2026): anh Dũng muốn ô giao hàng ở màn hình bán hàng có chọn xe theo biển số,
  xe lấy từ một bảng xe riêng trong cơ sở dữ liệu (GH-03, GH-09). Còn hỏi khi viết đặc tả #5: bảng xe GĐ1
  cần những trường nào (GH-09 đủ là GĐ2); xe lôi thuê ngoài có nằm trong bảng không; đơn chia nhiều
  chuyến thì chọn xe theo đơn hay theo từng chuyến. Anh Dũng (21/12/2026): để sau nhưng giữ trong phạm vi;
  màn hình bán hàng chừa chỗ ô Xe (đặc tả 002 tiêu chí 11.26) để sau này thảo luận.
  Trả lời 24/12/2026 (theo đề xuất, viết đặc tả giao hàng 5b): bảng xe GĐ1 chỉ biển số, tên gọi, còn dùng;
  xe lôi không vào bảng, ghi tên hoặc số điện thoại người chở; tài xế, phụ chọn từ danh sách nhân viên đánh
  dấu "đi giao" (chưa cần tài khoản); công trình GĐ1 chỉ là địa chỉ giao, máy gợi ý địa chỉ cũ của khách;
  làm trang "Chờ giao" bản đơn giản thay bảng dán phiếu. Chọn xe theo từng chuyến: đặc tả #6.
- [ ] Hoa hồng thầu/thợ: tỷ lệ bao nhiêu, tính trên nhóm hàng nào, trả khi nào? Thầu không dẫn khách có được không (nhật ký ghi: không trả)?
- [x] Công nợ công trình giao nhiều đợt: tính theo hóa đơn hay theo đợt đã giao? Đã chốt 12/12/2026 cho GĐ1: theo đơn, đơn sơ trước; khách chọn trả đơn nào cũng được, mặc định trừ đơn cũ nhất trước (TC-03).
- [x] Mức giảm giá tối đa thu ngân được tự cho, theo nhóm hàng? Trả lời 18/12/2026: là thiết lập; có
  thiết lập cho phép thu ngân bán dưới giá sàn hay không, cho mọi tài khoản hoặc cho từng mặt hàng (bán
  tháo). Giá sàn thuộc bảng giá. Xem docs/noi-bo/quy-tac-gia.md.

**Kỹ thuật và nguồn lực**

- [x] Đã chốt 12/12/2026: nhân sự làm ở GĐ2 (lương chỉ mất \~1 giờ/tháng).
- [ ] Nhà cung cấp hóa đơn điện tử đang dùng là ai, có API không? (hỏi cô Hường; không gấp, cho GĐ2)
- [ ] Ai xây và ai bảo trì: anh tự làm cùng Claude, hay thuê lập trình viên?
- [x] Đã chốt 12/12/2026: ngân sách chạy tối đa 250.000 đồng/tháng (PN-09).
- [x] Đã chốt 12/12/2026 (bước 6, khi lập kế hoạch đặc tả #1): Go + PostgreSQL, trang dựng ở máy
  chủ + htmx, không làm ứng dụng một trang (SPA); giao diện đơn giản. 0.1.0 chạy trên máy phát triển,
  nơi chạy chốt khi lên staging (dự kiến Cloud Run + Neon). Lý do và phương án đã cân nhắc: specs/001-danh-muc-hang-hoa/research.md.
- [x] Đã chốt 12/12/2026: quyền = việc được làm; chức vụ = chức vụ hành chính, mang bộ quyền; tài khoản có thêm quyền riêng khi cần.
- [x] Đã chốt 12/12/2026: một tài khoản một chức vụ; quyền riêng = bộ quyền sao từ chức vụ, id mới, sửa tự do; quản trị viên = người có quyền sửa thiết lập và sửa phân quyền; quyền có thời hạn để sau (MR-06).

- [ ] Tài xế, công nhân có điện thoại thông minh không? Máy in ở quầy khổ gì? (Máy in: trả lời 18/12/2026,
  hiện A4, khổ giấy là thiết lập; xem docs/tai-lieu-chot/mau-in.md. Điện thoại: chưa trả lời.)

**Phân quyền** (chi tiết: docs/tai-lieu-chot/phan-quyen.md; trả lời khi viết đặc tả QT-01, QT-08)

- [ ] Quyền mặc định của từng chức vụ (các ô "?" trong bảng ở phan-quyen.md).
- [ ] Có nút "trả về quyền của chức vụ" (bỏ bộ quyền riêng, dùng lại bộ của chức vụ) không? Đề xuất: có.
- [ ] Đổi chức vụ của tài khoản đang có quyền riêng: giữ bộ riêng hay dùng bộ của chức vụ mới? Đề xuất: dùng bộ của chức vụ mới, cảnh báo trước khi đổi.
- [ ] Khi sửa bộ quyền chức vụ, có báo danh sách tài khoản đang có quyền riêng (sẽ không nhận thay đổi) không? Đề xuất: có.

**Hàng hóa, cắt hàng, hàng đặt**

- [ ] Gia công trên dòng bán (chẻ 2/3/4, vòm 20/25/30, máng xối, bo đầu…; ghi 21/12/2026): anh Dũng có ý riêng,
  hỏi lại khi làm chi tiết. Dữ liệu KiotViet 22/7–10/12/2026: 40 hóa đơn có cùng mã tôn ở 2 dòng (một dòng cắt
  theo quy cách, một dòng ghi gia công), có đơn hai dòng khác giá (100.000 và 34.000). Cần biết gia công có tính
  thêm tiền không, ghi ở đâu (đoạn quy cách, dòng riêng, hàng chế biến HH-04).
- [ ] Tôn: khổ cuộn đang nhập là bao nhiêu, khách hay chẻ khổ nào? Phần dư nhỏ hơn bao nhiêu thì bỏ, không đưa vào kho?
- [ ] Giá phần dư tính theo công thức nào cho sắt đoạn, tấm nano, poly (tôn lẻ đã có quy tắc theo tấc)?
- [ ] Ngoài gạch, tôn cuộn, sơn pha, hàng nào cần quản lý theo lô? Lô cần ghi gì (số lô in trên thùng, tông màu, số cuộn)?
- [x] (Trả lời 26/12/2026, xem mục đặc tả #7: hệ số trong ô nguyên liệu, mặc định 1.) Hệ số hao của hàng chế biến (vd tôn phẳng cán sóng): ghi theo phần trăm (hao 5%) hay số cụ thể? Bán 1 m tôn sóng thì trừ nguyên liệu = tỷ lệ × (1 + hao)? Hao tính lúc bán hay lúc làm phiếu cán? (Phải chốt trước bản cho nhân viên dùng, 15/12/2026.)
- [ ] Hàng đặt lô mới đắt hoặc rẻ hơn lô cũ: khách trả giá bán hiện hành, hay giá theo lô mới?
- [ ] Phần lô cũ còn lại (vd 10 m² gạch, 20 m tôn): bán lẻ bình thường hay hạ giá?
- [ ] HD-06 hàng đặt chưa biết trước mẫu, giá (gạch theo mẫu; thêm 16/12/2026, tính sau):
  - Mỗi mẫu là một mã hàng riêng (tạo lúc hàng về), hay một mã chung "gạch đặt theo mẫu" và ghi mẫu ở
    dòng nhập, dòng bán?
  - Đơn bán lập trước khi biết giá: báo khách giá tạm rồi chốt khi hàng về, hay chốt giá bán ngay?
  - Giá vốn dòng bán lấy lúc nào: cập nhật theo phiếu nhập khi hàng về (đích danh theo đơn nhập), hay
    bình quân như hàng thường?
  - Một đơn nhập nhiều mẫu, chung tiền xe, bốc dỡ: phân bổ theo giá trị, số lượng hay m²?
  - Đặt về không bán hết: phần dư vào tồn bán lẻ với giá vốn của đơn nhập đó? Mẫu không nhập lại nữa thì
    ngừng kinh doanh khi hết tồn? Có hạ giá phần dư không?
  - Khách không lấy hoặc lấy ít hơn số đã đặt: hàng thành tồn kho, tiền cọc xử lý thế nào?
- [x] (Trả lời 26/12/2026: gác lại, đổi tay; xem mục đặc tả #7.) Tồn kho (đặc tả #7; ghi 18/12/2026): hàng đã có hóa đơn bán theo đơn vị cơ bản cũ (vd cây) rồi đổi
  đơn vị cơ bản sang mét: tồn kho quy các dòng hóa đơn cũ về đơn vị mới thế nào (dòng hóa đơn có lưu số
  quy đổi lúc bán)? Hay cấm đổi đơn vị cơ bản khi hàng đã có hóa đơn hoặc tồn?
- [ ] Đối soát chuyển khoản: cú pháp nội dung anh muốn (vd chỉ mã đơn, hay mã đơn + tên)? Khách trả gộp nhiều đơn thì xử lý thế nào?
- [x] Trả lời 18/12/2026: chưa cần lo mất mạng, cửa hàng đang lắp hệ thống mạng mới ổn định hơn; đặc tả
  bán hàng (#4) không làm phần này. Câu gốc giữ dưới đây để xét lại khi cần.
- [ ] PN-03 mất mạng vẫn bán (anh Dũng muốn đánh giá, 14/12/2026; chốt khi viết đặc tả #4): cửa hàng mất
  mạng bao lâu một lần, mỗi lần bao lâu? Chọn: (a) phiếu tay nhập lại; (b) màn hình bán hàng chạy trên
  máy khi mất mạng rồi đồng bộ (kiểu Odoo POS); (c) máy chủ đặt tại cửa hàng, mạng nội bộ vẫn chạy khi
  rớt Internet, đồng bộ lên mây. Cần chốt kèm: bán khi mất mạng có kiểm tồn không, số phiếu đặt thế nào,
  giá đổi trong lúc mất mạng, hạn mức nợ của khách.

- [ ] SX-08 dập tôn hình (ghi 27/12/2026, hỏi khi viết đặc tả phần này):
  - Hình nào hay làm nhất (máng xối, diềm, chụp đầu hồi, ốp nóc…)? Anh gửi vài phiếu vẽ tay chụp lại làm mẫu.
  - Nhập cách nào: chọn hình mẫu có sẵn rồi điền số đo từng cạnh (đề xuất, nhân viên dễ làm), hay vẽ tự do?
  - Có góc chấn khác 90° không, có cần ghi góc, chiều chấn (lên/xuống) không?
  - Ai nhập (thu ngân lúc bán?), ai làm (thợ chấn ở xưởng?); thợ xem trên giấy in, hay màn hình ở xưởng?
  - Tính tiền thế nào: theo mét dài × khổ triển khai (tổng các cạnh), theo cái, hay giá tay?
  - Lấy tôn từ đâu: tôn phẳng cuộn hay tấm; có trừ tồn theo khổ triển khai không (gắn với SX-01, phiếu cắt)?

## Tài liệu và dữ liệu cần bổ sung

Cách làm đã thống nhất 12/12/2026: vừa làm vừa chốt dần. Placeholder đã tạo sẵn; tính năng nào
dựa vào phần chưa chốt thì chốt phần đó khi viết đặc tả tính năng.

- Tài liệu nghiệp vụ: docs/tai-lieu-chot/ — quy tắc giá, mẫu in, phí giao hàng, nội quy, lương,
  phân quyền. Phân quyền ĐANG CHỐT, còn lại CHƯA CHỐT.
- Dữ liệu mẫu: docs/du-lieu-mau/README.md — còn thiếu danh sách NCC và công nợ NCC, lịch sử nhập
  hàng, tồn kho hiện tại, sổ quỹ, trả hàng và đặt hàng, dữ liệu nhân viên và lương.
