# Phạm vi và lộ trình bản phát hành (bước 4)

**Trạng thái:** ĐÃ CHỐT (12/12/2026)
**Dựa trên:** docs/yeu-cau.md v0.3 (cột GĐ), constitution v1.0.0

## Nguyên tắc chia

- GĐ1 = đủ để thu ngân bán trên hệ thống mới thay KiotViet. Đơn sơ trước.
- KiotViet còn dùng cho chấm công tới khi GĐ2 làm xong chấm công (NS-03), rồi mới tắt hẳn
  (chốt 12/12/2026).
- Mỗi đặc tả (một lần chạy `/speckit-specify`) là một phần nhỏ, làm xong trong 1–2 tuần, ra một
  phiên bản 0.x.0, dùng thử được dù chưa thay KiotViet.
- Thứ tự: phần nào phần sau cần thì làm trước. Bán hàng cần danh mục, tài khoản, bảng giá.

## Đã quyết 12/12/2026

- Dời sang GĐ2: tồn theo lô và giá vốn theo lô (KH-01, 02, 03), phiếu cắt và phần dư
  (SX-01, 02, 03), bảng giá theo công thức (HH-12), sửa mẫu in (phần sửa của BH-12).
  GĐ1 dùng giá vốn bình quân cho mọi hàng, mẫu in mặc định, giá nhập tay.
- Thêm KHG-01 (danh mục khách) vào GĐ1.
- Công nợ GĐ1 đơn sơ (TC-03): nợ tính theo đơn; xem được các đơn của khách, đơn nào chưa trả, tổng
  nợ; khách trả tiền thì chọn trả đơn nào cũng được, không chọn thì trừ vào đơn cũ nhất trước.
- Chấm công: GĐ1 vẫn chấm trên KiotViet.
- Không nhập số dư đầu kỳ. Thay vào đó nhập toàn bộ hóa đơn cũ từ KiotViet (QT-04, lên GĐ1) để
  không mất lịch sử; hệ thống mới dùng các thông tin dùng được của hóa đơn cũ; công nợ lệch thì
  sửa bằng phiếu thu trên hệ thống mới.
- GĐ1 nhập giá tay (HH-05); công thức giá để GĐ2, cùng HH-12.
- Phiên bản: GĐ1 thu ngân bán thật nhưng mới xoay quanh bán hàng, vẫn là 0.x. Lên 1.0.0 khi tắt
  hẳn KiotViet (hết GĐ2). Đã sửa constitution (1.0.1) và CLAUDE.md cho khớp.
- Báo cáo xuất nhập tồn, công nợ riêng: chưa thêm.

## Danh sách đặc tả GĐ1 (thứ tự đề xuất)

| # | Đặc tả | Mã yêu cầu | Dựa vào tài liệu chốt | Bản |
| --- | --- | --- | --- | --- |
| 1 | Danh mục hàng hóa, nhập từ KiotViet | HH-01, 02, 03, 04, 06, 07, 08, 09 | — | 0.1.0 |
| 2 | Tài khoản, phân quyền, nhật ký, thiết lập | QT-01, 02, 07, 08; NS-01 (phần tài khoản) | phan-quyen.md | 0.2.0 |
| 3 | Bảng giá (lẻ, thầu) nhập tay và làm tròn | HH-05 (giá tay), 13 | noi-bo/quy-tac-gia.md | 0.3.0 |
| 4 | Bán hàng tại quầy, in phiếu mẫu mặc định | BH-01, 02, 07, 09, 12 (mẫu mặc định); TC-02 | mau-in.md | 0.4.0 |
| 5 | Khách, công trình, thông tin giao trên đơn | KHG-01; BH-03, 04; GH-01, 02, 03, 04, 08 | noi-bo/phi-giao-hang.md | 0.5.0 |
| 6 | Đơn đặt, giao nhiều đợt, cọc | BH-05 (đơn đặt), 06; HD-01 | mau-in.md | 0.6.0 |
| 7 | Nhập hàng, nhà cung cấp, kiểm kho | NH-01 (không lô), 02, 04; KH-04 | — | 0.7.0 |
| 8 | ~~Sơn pha~~: dời sang GĐ3 (anh Dũng 27/12/2026); thay bằng sổ địa chỉ giao của khách (GH-08) | ~~SP-01, 02, 03; NH-03~~ · GH-08 | — | 0.9.0 |
| 9 | Sổ quỹ, công nợ theo đơn | TC-01, 03 (theo đơn) | — | 0.10.0 |
| 10 | Báo cáo, trang chính, xuất Excel (~~sao lưu tự động~~: dời sang GĐ sau, anh Dũng 28/12/2026) | QT-03, 05 (xuất Excel) | — | 0.11.0 |
| 11 | Chuyển dữ liệu sang (hóa đơn cũ, tồn đầu kỳ), chạy song song | QT-04; KH-05 | — | 0.12.0 |

Sau đặc tả 11: chạy song song 2–4 tuần (cổng qua GĐ1 trong yeu-cau.md), rồi thu ngân bán trên
hệ thống mới.

## Để hỏi khi viết đặc tả 11 (nhập hóa đơn cũ)

Đã trả lời 29/12/2026: xem docs/yeu-cau.md, mục "Đặc tả 011".

- Hóa đơn cũ có trừ tồn kho không? Đề xuất: không; tồn lấy từ kiểm kê (KH-05), hóa đơn cũ chỉ để
  tra cứu, báo cáo và công nợ.
- "Thông tin dùng được" gồm những gì: khách, công nợ, hàng đã bán, người bán, giá…?
- Hóa đơn cũ có hàng đã ngừng bán hoặc khách không còn trong danh mục thì xử lý thế nào?
- Quỹ tiền mặt và ngân hàng lúc chuyển sang: bắt đầu bằng 0 hay nhập số thật?
