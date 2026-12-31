# Thay đổi

Ghi theo từng bản phát hành: Thêm / Sửa / Thay đổi, kèm mã yêu cầu (docs/yeu-cau.md).
Phiên bản 0.x.y tới ngày tắt hẳn KiotViet.

## [0.12.0] - chưa phát hành

Chuyển dữ liệu KiotViet, khách theo số điện thoại (đặc tả specs/011-chuyen-du-lieu).

### Thêm

- Thiết lập cửa hàng, tab Dữ liệu KiotViet: ngày chốt chuyển, nhập hóa đơn cũ (nhập lại được tới ngày chốt; giống
  thì bỏ qua, khác thì vào danh sách lệch), so nợ với file khách KiotViet, các lần nhập [QT-04]
- Hóa đơn cũ xem, tìm (mã HD, HDO), in như hóa đơn, nhãn "Nhập từ KiotViet"; tính nợ khách, báo cáo; không vào sổ
  quỹ; trừ tồn khi bán sau lần kiểm kê đầu của món [QT-04, KH-05]
- Phiếu chi cũ vào báo cáo chi phí, phiếu trả hàng cũ, giá vốn đầu kỳ [QT-04]
- Nợ đầu kỳ nhà cung cấp, trả bằng phiếu chi [QT-04]
- Lệnh `kvhoadon`: đổi file hóa đơn, sổ quỹ, trả hàng KiotViet + file làm sạch sang mẫu nhập; báo chỗ chưa xử; mẫu
  danh mục cho mã đã xóa; file khách bỏ khách gộp [QT-04]
- Ô Khách màn bán hàng: tìm theo số trước, "Thêm khách mới với số này", xin số khách chưa có số [KHG-01]

### Thay đổi

- Mỗi số điện thoại một khách; số 10 chữ số bắt đầu bằng 0 (+84 coi như 0); thêm khách phải có số; nhập khách
  KiotViet báo dòng số sai dạng, trùng [KHG-01]

## [0.11.0] - chưa phát hành

Báo cáo, trang chính, xuất Excel (đặc tả specs/010-bao-cao).

### Thêm

- Trang Báo cáo: Lợi nhuận (doanh thu, giá vốn, lãi gộp, chi phí, thu khác, lợi nhuận theo tháng, tuần, ngày), Bán
  hàng theo thời gian, khách, thầu dẫn khách, món, nhóm, người bán (tìm, chọn tối đa 8 dòng để so), Chi phí theo loại,
  Sổ quỹ theo ngày, Công nợ theo tuổi; lọc khách, thầu, nhóm, món, người bán đổi số ngay [QT-03]
- Trang chính theo quyền: số hôm nay, tháng này, biểu đồ 14 ngày, hàng bán chạy, việc cần để ý, quỹ lúc này; bản rút
  gọn cho nhân viên (đơn, tiền mình thu, két) [QT-03]
- Sau đăng nhập vào trang theo quyền (thu ngân vào màn bán hàng) [QT-03]
- Nút Xuất Excel ở báo cáo và các danh sách (đơn bán, đơn còn nợ, khách, thầu, chờ giao, phiếu nhập, nhà cung cấp,
  kiểm kho, sổ quỹ, công nợ, nhân viên) [QT-05]
- Thủ kho (quyền Xem danh mục) xem được Chờ giao, chỉ xem, không thao tác [QT-03]
- Quyền mới: Xem báo cáo (Giám đốc, Quản lý) [QT-03]
- Lệnh `thuantien reports rebuild [-check]`: tính lại số liệu báo cáo từ chứng từ, hoặc chỉ báo chỗ lệch [QT-03]

### Thay đổi

- Bỏ trang chính tạm (danh sách đường dẫn); thiết lập vào bằng nút ⚙ [QT-03]
- Trang Hàng hóa còn một nút Xuất Excel: ra đúng các cột đang hiện, nhập lại được; tên file hang-hoa-<ngày>.xlsx
  (trước: DanhMucHangHoa_<ngày-giờ>.xlsx) [QT-05]
- Nhập file hàng hóa thiếu cột không bắt buộc thì giữ nguyên trường đó; cột chỉ xem được bỏ qua
  [QT-05]

## [0.10.0] - 2026-12-29

Sổ quỹ, tài khoản ngân hàng, công nợ (đặc tả specs/009-so-quy).

### Thêm

- Thiết lập, tab Tài khoản ngân hàng: nhiều tài khoản, một tài khoản mặc định, thôi dùng; ô chọn ngân hàng có tìm
  theo danh sách đầy đủ của NAPAS/VietQR [TC-01]
- Mọi chứng từ chuyển khoản (bán, phiếu thu, đơn đặt, đổi trả, hủy đơn, phiếu chi nhập hàng, tiền xe) ghi tài khoản
  nhận hay chi; chọn chuyển khoản ở ô trả tiền là hiện ngay mã QR theo tài khoản đã chọn [TC-01]
- Trang Sổ quỹ: quỹ Tiền mặt và mỗi tài khoản một quỹ; tồn đầu, thu, chi, tồn cuối theo khoảng ngày; số dư đầu nhập
  một lần ở Thiết lập, tab Sổ quỹ [TC-01]
- Phiếu chi, phiếu thu khác theo loại thu chi (thêm, đổi tên, thôi dùng), in khổ hóa đơn có chỗ ký, hủy kèm lý do;
  hạn mức phiếu chi của thu ngân (mặc định không giới hạn); quỹ tiền mặt sắp âm thì hỏi trước [TC-01]
- Chuyển quỹ giữa tiền mặt và tài khoản [TC-01]
- Chốt quỹ tiền mặt mỗi ngày một lần, lệch ghi lý do; lịch sử chốt [TC-01]
- Trang Công nợ: khách nợ mình (bao nhiêu, nợ từ bao lâu), mình nợ nhà cung cấp [TC-01]
- Nhà cung cấp có ngân hàng, số, chủ tài khoản [TC-01]
- Quyền mới: Lập phiếu thu chi; Quản lý quỹ; Xem công nợ [TC-01]

### Thay đổi

- Thông tin ngân hàng cũ ở Thiết lập tự chuyển thành tài khoản mặc định khi chạy bản mới (nếu tên ngân hàng khớp
  danh sách); chứng từ chuyển khoản cũ tính vào tài khoản mặc định [TC-01]
- Hồ sơ nhân viên: ô ngân hàng thành ô chọn; tên cũ gõ tay không khớp danh sách thì giữ, kèm nhãn "chọn lại ngân
  hàng" [TC-01]
- Menu: Sổ quỹ, Công nợ thành trang thật (bỏ trang ảo) [TC-01]

## [0.9.0] - 2026-12-27

Sổ địa chỉ giao của khách (đặc tả specs/008-so-dia-chi-giao).

### Thêm

- Mỗi khách có sổ địa chỉ giao (tối đa 100 dòng): địa chỉ, SĐT nhận, lần dùng gần nhất; địa chỉ từ đơn giao,
  đơn đặt cũ đã chuyển vào sổ [GH-08]
- Màn bán hàng: ô địa chỉ giao hiện đủ chữ; bấm (hoặc Enter) mở khung chọn địa chỉ có ô tìm, ↑↓ Enter chọn,
  "+ Thêm địa chỉ mới" (lưu vào sổ ngay, kể cả khi bỏ đơn); trùng địa chỉ thì chọn dòng cũ [GH-08]
- Trang Khách hàng: mục Địa chỉ giao (n): sửa tại chỗ, xóa có hỏi, thêm; ghi nhật ký khách [GH-08]
- Khung Sửa ở Chờ giao dùng cùng khung chọn địa chỉ [GH-08]

### Thay đổi

- Điền sẵn địa chỉ giao theo lần giao gần nhất trong sổ; khách lẻ gõ địa chỉ nhiều dòng [GH-08]
- Bỏ danh sách thả xuống "địa chỉ cũ" (tối đa 8) và hàng nút "Địa chỉ cũ:" ở Chờ giao [GH-08]

## [0.8.0] - 2026-12-27

Tài khoản, phân quyền, nhân viên, nhật ký, thiết lập cửa hàng (đặc tả specs/007-tai-khoan-phan-quyen).

### Thêm

- Tài khoản: tạo, gắn nhân viên, mật khẩu tạm (đổi ở lần đăng nhập đầu), đặt lại mật khẩu, khóa, mở khóa;
  đổi mật khẩu của tôi [QT-01]
- Vai trò và quyền: bật tắt từng quyền của vai trò; quyền riêng từng tài khoản (bật riêng, tắt riêng, trả về
  theo vai trò); không ai tự nâng quyền cho mình hay cho người khác vượt quyền mình có [QT-01]
- Quyền áp ở mọi trang, mọi nút và cả phía máy chủ (gọi thẳng đường dẫn thiếu quyền bị chặn) [QT-01]
- Nhân viên: mã NV001, chức vụ, hồ sơ (thông tin chung, công việc, giấy tờ và ngân hàng chỉ người có quyền
  xem), nhắc hết hạn hợp đồng, bằng lái [NS-01]
- Ngưng làm việc: liệt kê việc đang dở, giao cho người thay hoặc bỏ gán; làm lại [NS-01]
- Trang Nhật ký: lọc người, loại việc, ngày; tên ô, cũ → mới; đăng nhập sai chữ đỏ [QT-02]
- Thiết lập cửa hàng: tên, địa chỉ, điện thoại, ngân hàng (tên cửa hàng để trống tới khi cài) [PN-07]

### Thay đổi

- Người đi giao (tài xế, phụ xe) chỉ quản lý ở Nhân sự; bỏ trang thiết lập người đi giao riêng [NS-01]
- Chế độ thử bỏ trang ảo Bán hàng, Đơn bán (đã có trang thật); "Mẫu in, làm tròn giá" đổi tên "Mẫu in"
- Lộ trình: sơn pha dời sang GĐ3 [SP-01]

## [0.7.0] - 2026-12-27

Nhập hàng, tồn kho, nhà cung cấp, kiểm kho (đặc tả specs/006-nhap-hang).

### Thêm

- Tồn kho theo từng hàng: bán trừ tồn, hủy đơn và trả hàng cộng lại; sổ kho ghi từng lần đổi; giá vốn bình
  quân, chỉ đổi khi nhập; bán theo đơn vị quy đổi (mét của hàng tính theo cây) trừ đúng [NH-01, NH-02]
- Phiếu nhập mới: tìm hàng, số lượng theo đơn vị bất kỳ, kg theo barem (sửa được), tiền xe theo kg hoặc theo
  tổng chia theo kg, trả nhà cung cấp ngay trên phiếu; gợi ý ghi trọng lượng cho hàng chưa có [NH-01, NH-02]
- Danh sách phiếu nhập (lọc nhà cung cấp, trạng thái, tìm), xem phiếu, hủy phiếu (trả tồn, trả giá vốn; chặn
  khi đã trả tiền) [NH-01]
- Nhà cung cấp: thêm, sửa, công nợ, lập phiếu chi trả nợ cũ trước [NH-04]
- Kiểm kho: phiếu kiểm theo nhóm hoặc hàng chọn, nhập số đếm theo đơn vị hoặc kg, tồn máy giữ lúc nhập số,
  lệch phải có lý do, gửi chủ duyệt, duyệt mới cộng trừ tồn; vẫn bán trong lúc kiểm [KH-04]
- Trang hàng hóa: cột Tồn (âm màu đỏ), Giá vốn (chỉ chủ), Kiểm lần cuối; lọc Tồn âm, Chưa kiểm; tab Tồn kho ở
  chi tiết hàng (50 lần đổi gần nhất) [NH-01, KH-04]
- Ô Hệ số ở nguyên liệu hàng chế biến, kèm dòng giải thích "làm 1 … cần …" [NH-01]

### Thay đổi

- Menu có Nhập hàng, Nhà cung cấp, Kiểm kho; chế độ thử bỏ nhóm ảo Kho, Khách hàng (đã có trang thật)
- Giá vốn chỉ người có quyền xem giá vốn thấy, ở mọi trang và cột [NH-01]

## [0.6.0] - 2026-12-27

Đơn đặt, giao nhiều đợt, trả trước (đặc tả specs/005-don-dat).

### Thêm

- Lưu đơn đặt ở màn bán hàng: ghi hàng, tiền trả trước, cách giao; chưa ra hóa đơn; đơn đặt đang mở hiện ở
  trang khách và trang Đơn hàng [BH-05, BH-06]
- Tách phần, gom phần, soạn hàng một phần trước [BH-06]
- Xếp chuyến: một chuyến chở nhiều đơn hoặc một phần của đơn; lên xe một phần; xe đi [GH-02, BH-06]
- Giao xong, giao thiếu (phần còn lại về cột Đơn đặt), liên ký, lùi, khách lấy; mỗi lần giao ra một hóa
  đơn phần (BH000012-1, -2…), tiền trả trước trừ dần vào hóa đơn phần [BH-06, HD-01]
- Trong khung thẻ: lập phiếu thu, bớt hàng, khách không lấy, hoàn tiền trả trước [BH-06]
- In hóa đơn phần (Đặt / Đã giao tới nay / Còn lại, "Trả trước đã trừ") và bảng kê chuyến [BH-06]
- Cột Đang đặt ở trang hàng hóa [BH-06]

### Thay đổi

- Trang Chờ giao thành bốn cột Đơn đặt, Soạn hàng, Đang giao, Xong hôm nay; thẻ theo phần, khung thẻ, khung
  chuyến (bản vẽ 12); đơn giao một lần cũ vẫn hiện [GH-02]

### Sửa

- Đơn đặt giao hết tự đóng; không hủy được đơn đã có hóa đơn phần (hủy qua Lùi, Giao thiếu) [BH-06]
- Phiếu thu đơn đặt trừ cả tiền khách đã trả hóa đơn phần cách khác [BH-06]

## [0.5.0] - 2026-12-27

Giao hàng, phần thêm 2 (đặc tả specs/004-giao-hang, câu chuyện 7–9).

### Thêm

- Chọn xe, tài xế, phụ (Xe ngoài: người chở, Xe thu) ngay lúc bán, điền sau được; Hoàn thành thì chuyến mang
  luôn người đã chọn [GH-02, GH-03]
- Khung chi tiết chuyến trượt ra khi bấm thẻ: thanh bước, giao tới, hàng còn phải giao, người đi giao (đổi là
  lưu), tiền, nhật ký; đáy khung có nút bước kế, Lùi, Sửa, Khách không lấy, In [GH-02]
- Kéo thả thẻ sang cột khác trên trang Chờ giao (tới nhiều bước, lùi một cột); thiếu người thì thẻ về chỗ cũ
  và mở khung [GH-02]
- Khách hẹn lấy: ô Giao hàng có Lấy ngay / Hẹn lấy kèm ngày; thẻ "khách lấy" với nút Khách đã lấy; hóa đơn
  ghi "Khách hẹn lấy ngày …"; trang Đơn hàng lọc Hẹn lấy, bước Khách đã lấy [GH-02, BH-04]
- Đổi cách giao trên thẻ: Xe nhà ↔ Xe ngoài, sang Khách tự lấy (trước khi xe đi), từ hẹn lấy sang giao [GH-02]

### Thay đổi

- Cột phải màn bán hàng chia khối; ô Giao hàng thu gọn thành hai dòng khi đủ địa chỉ, số (Sửa hoặc F10 để
  mở) [BH-02, GH-01]
- Bỏ ô Người nhận; số điện thoại nhận tự điền số lần giao trước hoặc số của khách [GH-01]
- Cột cuối trang Chờ giao đổi tên "Xong hôm nay" (gồm cả thẻ khách đã lấy); không còn khung Gán người riêng
  [GH-02]

### Sửa

- Khung Khách không lấy và chi tiết chuyến kê hàng đổi mới đã trừ số trả lại [GH-02]
- Ô ghi chú đơn ở màn bán hàng canh trái [BH-02]

## [0.4.1] - 2026-12-25

### Sửa

- Màn bán hàng: ô đơn vị tính, ô số lượng, ô giá trên dòng hàng cùng cao, thẳng hàng với tên cột; ô số
  lượng gọn lại, nút −, ô số, nút + liền một khối; giá bán không còn sát ô số lượng [BH-02]
- Test phím Tab trên thanh menu theo đúng menu có mục Chờ giao [GH-02]

## [0.4.0] - 2026-12-25

Giao hàng một chuyến (đặc tả specs/004-giao-hang).

### Thêm

- Ô Giao hàng ở màn bán hàng: khách tự lấy, xe nhà, xe ngoài; địa chỉ giao gợi ý địa chỉ cũ của khách;
  người nhận, số điện thoại, ngày giao, ghi chú; Phụ xe thu khách ghi vào đơn [GH-01, GH-04, BH-04, GH-08]
- Trang Chờ giao thay bảng dán phiếu: thẻ theo bước Chờ soạn, Đã soạn, Đang giao, Đã giao hôm nay; bấm
  bước, lùi khi bấm nhầm, tự làm mới khi máy khác đổi; nhật ký chuyến ghi giờ và người [GH-02, GH-05]
- Gán xe, tài xế, phụ cho chuyến; xe ngoài ghi người chở và Xe thu (nội bộ, không in) [GH-03, GH-04]
- Bảng xe và danh sách người đi giao [GH-03]
- Trên thẻ: nút Sửa thông tin giao (giữ mã đơn), nút Khách không lấy (lập phiếu đổi trả toàn bộ, không
  phí, có lý do); đơn trả hết hàng rời bảng; thẻ ghi hàng còn phải giao [GH-02]
- Trang Đơn hàng: lọc theo cách giao, bước, người giao (đếm chuyến đã giao theo ngày giao); cột Xe thu
  ẩn (nội bộ); hóa đơn in ghi người giao

## [0.3.0] - 2026-12-25

Khách hàng, thầu (đặc tả specs/003-khach-hang).

### Thêm

- Danh bạ khách và thầu (một danh sách, đánh dấu "là thầu"); trang Khách hàng, trang Thầu; sửa, xóa
  khách có nhật ký [BH-03]
- Chọn khách, thầu khi bán: khách đứng tên hóa đơn là người nợ; ô Thầu là người dẫn khách, tự điền theo
  đơn trước của khách; khách lẻ không được nợ [BH-03, TC-03]
- Thanh toán có bước xem trước (mã QR, Hoàn thành / Hủy); mã đơn giữ cho nháp từ lần xem trước đầu
- Thu nợ theo khách trên trang Khách hàng [TC-03]
- Nhập danh sách khách từ file xuất KiotViet (một lần, ngày chuyển) [QT-04]
- Hóa đơn in có khách, thầu
- Nhập đơn ngày cũ (lùi ngày bán, giới hạn số ngày là thiết lập), lọc "Đơn lùi ngày" [QT-04]
- Đổi trả hiện tiền hai bên; khách lẻ trả đủ mới lưu được phiếu đổi trả

### Sửa

- Màn bán hàng kiểm hạn giữ nháp theo cùng một đồng hồ với phần còn lại

## [0.2.0] - 2026-12-25

Bán hàng tại quầy (đặc tả specs/002-ban-hang-tai-quay).

### Thêm

- Giá lẻ và giá sàn của từng hàng, từng đơn vị; bán dưới giá sàn phải có chủ duyệt; làm tròn giá theo
  thiết lập [HH-05, HH-13]
- Màn hình bán hàng: nhiều đơn nháp cùng lúc, tìm hàng gõ không dấu theo mã, tên, kích thước; nhiều đơn
  vị tính, quy cách (đoạn cắt), giảm giá theo dòng và theo đơn, thu khác; làm được chỉ bằng bàn phím
  [BH-01, BH-02]
- Phiếu tạm tính, thanh toán tiền mặt, chuyển khoản, bán nợ; thu nợ sau bằng phiếu thu [TC-03]
- In hóa đơn khổ A5 có mã QR VietQR, nội dung chuyển khoản là mã đơn; thông tin ngân hàng là thiết lập
  [BH-09, TC-02]
- Trả hàng, đổi hàng bằng phiếu đổi trả (mã TR…), phí trả hàng và số ngày được trả là thiết lập [BH-07]
- Hủy đơn có lý do, ghi nhật ký; không xóa cứng dữ liệu [QT-02]
- Trang Đơn hàng: lọc theo thời gian, loại, trạng thái, thanh toán, người bán; dòng tổng; xem chi tiết
  đơn; lọc Đơn còn nợ
- Thiết lập bán hàng (giữ nháp bao nhiêu ngày, ai được trả hàng, phí trả hàng…)
- Đưa lên staging tự động khi merge vào main; nút đưa một nhánh lên staging

## [0.1.1] - 2026-12-22

### Sửa

- Trang Hàng hóa: chọn nhiều hàng thì thanh "Đã chọn N hàng" không còn làm bảng tụt xuống khi chữ
  rộng hơn thường (phông khác, phóng to trình duyệt); thanh nút giữ nguyên chiều cao [HH-01]
- Trang Hàng hóa: chữ rộng hoặc phóng to trình duyệt thì nút "Cột ▾" không còn rớt xuống dòng riêng,
  khung chọn cột không còn bị thanh lọc che, bấm được [HH-01]

## [0.1.0] - 2026-12-18

Bản đầu tiên: danh mục hàng hóa (đặc tả specs/001-danh-muc-hang-hoa). Dùng để kiểm, chưa bán hàng.

### Thêm

- Đăng nhập theo tài khoản, chủ và nhân viên có quyền khác nhau; khóa tài khoản, đổi mật khẩu thì
  các máy đang đăng nhập bị đẩy ra; tạm khóa khi đăng nhập sai nhiều lần; nhật ký đăng nhập.
  Tạo tài khoản, đổi mật khẩu bằng lệnh `thuantien user …` [PN-07, QT-08]
- Chuyển danh mục từ file xuất KiotViet sang mẫu nhập của hệ thống (lệnh `kvconvert`), nhập vào
  hệ thống; kiểm bằng file xuất KiotViet thật [HH-09]
- Nhập, xuất danh mục bằng Excel theo mẫu của hệ thống: xem trước trước khi lưu, báo lỗi từng
  dòng, nhập lại file vừa xuất thì không đổi gì; file mẫu có hướng dẫn [HH-09]
- Hàng hóa: mã, mã vạch, tên, nhóm nhiều cấp, thương hiệu, ảnh, mô tả, trọng lượng [HH-01]
- Đơn vị tính cơ bản và đơn vị quy đổi [HH-02]. (Sửa 18/12/2026: bản này chưa có giá; dòng cũ ghi
  nhầm "mỗi đơn vị một giá; giá lẻ, giá thầu nhập tay".)
- Hàng cùng loại: hàng cha và các thuộc tính (độ dày, màu, sóng, khổ…), gộp thành nhóm trong
  bảng [HH-03]
- Hàng chế biến từ một hoặc nhiều nguyên liệu (nguyên liệu được là hàng chế biến, không thành
  vòng) [HH-04]
- Hàng đặt: có trong danh mục, không trữ sẵn [HH-07]
- Form thêm, sửa hàng theo loại hàng (hàng thường, hàng chế biến, hàng đặt) [HH-01, HH-04]
- Ngừng kinh doanh; xóa hàng nhập sai chưa có chứng từ (xóa mềm); đổi mã, đổi tên có nhật ký.
  Hàng còn là nguyên liệu của hàng chế biến thì không xóa được, báo tên hàng chế biến dùng nó
  [HH-08, QT-02]
- Trang Hàng hóa:
  - tìm không dấu theo mã, tên, mã vạch;
  - thanh lọc bên trái theo nhóm, thương hiệu, thuộc tính, trạng thái, loại hàng, ngày thêm;
  - xem nhanh chi tiết từng hàng ngay trong bảng.
  [HH-01]
- Bảng danh sách hàng:
  - chọn cột, kéo đổi chỗ, kéo đổi độ rộng, nhớ theo tài khoản;
  - chọn nhiều dòng, chọn cả các hàng đang lọc;
  - ngừng kinh doanh, xóa nhiều hàng một lần (luôn hỏi lại, báo hàng bị từ chối và lý do);
  - xuất Excel theo bộ lọc hoặc theo hàng đã chọn.
  [HH-01]
- Giao diện tiếng Việt, chữ to, dùng được trên máy tính quầy và điện thoại [PN-02, PN-05]

### Ghi chú

- Chưa khôi phục được hàng đã xóa, chỉ xem lại (HH-08, sửa 16/12/2026).
- Chạy cả bộ test bằng `go test -p 1 ./...`.
