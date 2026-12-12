# Phạm vi và lộ trình bản phát hành (bước 4)

**Trạng thái:** BẢN NHÁP, chờ anh Dũng duyệt (soạn 12/12/2026; đã ghi các quyết định ngày 12/12/2026)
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
- Số dư đầu kỳ (nợ cũ của khách, nợ NCC, tiền quỹ lúc chuyển sang): chưa cần, bàn lại ở đặc tả 11.
- Báo cáo xuất nhập tồn, công nợ riêng: chưa thêm.

## Danh sách đặc tả GĐ1 (thứ tự đề xuất)

| # | Đặc tả | Mã yêu cầu | Dựa vào tài liệu chốt | Bản |
| --- | --- | --- | --- | --- |
| 1 | Danh mục hàng hóa, nhập từ KiotViet | HH-01, 02, 03, 04, 06, 07, 08, 09 | — | 0.1.0 |
| 2 | Tài khoản, phân quyền, nhật ký, thiết lập | QT-01, 02, 07, 08; NS-01 (phần tài khoản) | phan-quyen.md | 0.2.0 |
| 3 | Bảng giá (lẻ, thầu) và làm tròn | HH-05, 13 | quy-tac-gia.md | 0.3.0 |
| 4 | Bán hàng tại quầy, in phiếu mẫu mặc định | BH-01, 02, 07, 09, 12 (mẫu mặc định); TC-02 | mau-in.md | 0.4.0 |
| 5 | Khách, công trình, thông tin giao trên đơn | KHG-01; BH-03, 04; GH-01, 02, 03, 04, 08 | phi-giao-hang.md | 0.5.0 |
| 6 | Đơn đặt, giao nhiều đợt, cọc | BH-05 (đơn đặt), 06; HD-01 | mau-in.md | 0.6.0 |
| 7 | Nhập hàng, nhà cung cấp, kiểm kho | NH-01 (không lô), 02, 04; KH-04 | — | 0.7.0 |
| 8 | Sơn pha | SP-01, 02, 03; NH-03 | quy tắc tiền màu 08/11/2026 | 0.8.0 |
| 9 | Sổ quỹ, công nợ theo đơn | TC-01, 03 (theo đơn) | — | 0.9.0 |
| 10 | Báo cáo bán hàng, sao lưu, xuất Excel | QT-03, 05 | — | 0.10.0 |
| 11 | Chuyển dữ liệu sang, chạy song song | KH-05 (tồn đầu kỳ) | — | 0.11.0 |

Sau đặc tả 11: chạy song song 2–4 tuần (cổng qua GĐ1 trong yeu-cau.md), rồi thu ngân bán trên
hệ thống mới.

## Còn hỏi

1. **HH-05** ghi "giá theo công thức (sắt hộp = barem × đơn giá/kg; giá mét = giá cây ÷ 6 × 1,15)",
   mà anh đã dời bảng giá theo công thức (HH-12) sang GĐ2. GĐ1 có giữ hai công thức này không,
   hay nhập tay hết?
2. **Số dư đầu kỳ** (giải thích): lúc chuyển sang hệ thống mới, khách đang nợ trên KiotViet, quỹ
   đang có tiền. Không nhập các số này thì hệ thống mới coi như khách không nợ, quỹ bằng 0. Chỉ
   cần trước ngày thu ngân chuyển hẳn sang, nên để đặc tả 11 hỏi lại.
3. **Phiên bản 1.0.0**: CLAUDE.md ghi "0.x.y tới ngày tắt KiotViet; dùng thật = 1.0.0". Nay
   KiotViet tắt sau GĐ2. Lên 1.0.0 khi thu ngân bắt đầu bán thật (hết GĐ1), hay khi tắt hẳn
   KiotViet (hết GĐ2)?
