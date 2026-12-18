# Hướng dẫn chạy và kiểm (Phase 1): Danh mục hàng hóa

Cách chứng minh tính năng chạy đúng từ đầu tới cuối trên dữ liệu thật. Chi tiết mẫu file:
[contracts/mau-nhap-danh-muc.md](contracts/mau-nhap-danh-muc.md),
[contracts/cong-cu-chuyen-doi.md](contracts/cong-cu-chuyen-doi.md); màn hình:
[contracts/man-hinh.md](contracts/man-hinh.md).

## 1. Cài một lần (Windows)

```powershell
winget install GoLang.Go
winget install PostgreSQL.PostgreSQL.17
```

Tạo hai cơ sở dữ liệu `thuantien` (chạy thử) và `thuantien_test` (test). Chép `.env.example` thành
`.env`, điền:

```text
DATABASE_URL=postgres://thuantien:<mat-khau>@localhost:5432/thuantien
TEST_DATABASE_URL=postgres://thuantien:<mat-khau>@localhost:5432/thuantien_test
```

`.env` có trong `.gitignore`, không commit.

## 2. Chạy test

```powershell
go test ./...
```

Kỳ vọng: xanh hết. Test nghiệm thu đọc file mẫu trong `docs/du-lieu-mau/` và chạy trên
`TEST_DATABASE_URL`. Test tốc độ tìm (SC-003):

```powershell
go test ./internal/catalog -run 'TestUS3/TestSC003' -v
```

Kỳ vọng: "sat hop 20x40" trên 2.356 hàng dưới 1 giây.

## 3. Chuyển danh mục từ file mẫu (câu chuyện 1)

```powershell
go run ./cmd/kvconvert -in docs/du-lieu-mau/DanhSachSanPham_KV12122026-154332-781.xlsx `
  -fixes data/kiotviet/bang-sua-tay.csv -out tmp/MauNhap.xlsx -report tmp/BaoCao.xlsx
```

Mở `tmp/BaoCao.xlsx`, trang `TongHop`, kỳ vọng: 2.356 hàng, 213 hàng chế biến, 157 hàng có đơn vị
quy đổi (174 đơn vị), 100 nhóm (15 nhóm cấp 1), 29 thương hiệu, 122 mã vạch. Trang `DonVi`: 22 đơn
vị. Trong `tmp/MauNhap.xlsx` (1 trang), ngay dưới dòng `SH-2X4-12` có dòng đơn vị: `SH-2X4-12`, `mét`,
Đơn vị lớn `cây`, N `6`, Mã cũ đơn vị `SH-2X4-12-MET`.

`tmp/` có trong `.gitignore`.

## 4. Chạy hệ thống và nhập (câu chuyện 2)

```powershell
go run ./cmd/thuantien migrate
go run ./cmd/thuantien user add -username chu -role owner
go run ./cmd/thuantien user add -username thungan -role staff
go run ./cmd/thuantien serve
```

Mật khẩu ít nhất 10 ký tự, không trùng tên, không dễ đoán (FR-032). Đổi mật khẩu, khóa, mở khóa
(đăng xuất mọi máy của tài khoản đó, FR-034):

```powershell
go run ./cmd/thuantien user passwd -username thungan
go run ./cmd/thuantien user disable -username thungan
go run ./cmd/thuantien user enable -username thungan
```

Mở `http://localhost:8080`, đăng nhập `chu`:

1. Hàng hóa → Nhập file → chọn `tmp/MauNhap.xlsx`. Xem trước: 2.356 thêm mới, 0 lỗi; sẽ tạo mới
   121 nhóm, 29 thương hiệu, 22 đơn vị, 23 thuộc tính. Xác nhận.
2. Mở `SH-2X4-12`: đơn vị cây, "1 cây = 6 mét", 5,94 kg/cây (0,99 kg/mét), thuộc tính KÍCH THƯỚC
   20x40mm, ĐỘ DÀY 1.2mm, CHIỀU DÀI 6000mm, 18 hàng cùng loại.
3. Xuất file, nhập lại chính file đó: xem trước 0 thêm, 0 sửa. Hủy.
4. Tìm `sat hop 20x40`: đúng 7 hàng. Tìm `SH-2X4-12-MET`: ra `SH-2X4-12`, ghi "mã cũ của đơn vị mét".

## 5. Kiểm quyền (tiêu chí 4.8)

Đăng nhập `thungan`: xem, tìm, xuất được; không có nút thêm, sửa, nhập. Gửi thẳng
`POST /products/{id}/discontinue` bằng phiên của `thungan` (vd dùng `curl` kèm cookie): máy chủ trả
`403`, hàng không đổi, nhật ký không có dòng mới.

## 6. Đối chiếu với KiotViet (SC-002, SC-005)

Test `TestSC002_DoiChieuTungTruong` so từng trường của 2.356 hàng với file KiotViet; chỉ chấp nhận
khác biệt có trong báo cáo của công cụ. Anh Dũng mở ngẫu nhiên 20 hàng trên hai hệ thống để kiểm
bằng mắt (SC-005).

## Đăng nhập an toàn (câu chuyện 6)

1. Gõ sai mật khẩu `thungan` 5 lần: lần 6 gõ đúng vẫn báo "Đăng nhập tạm khóa, thử lại sau.".
2. Đăng nhập `chu`, mở "Nhật ký đăng nhập": thấy 5 lần sai, 1 lần bị chặn; không có mật khẩu.
3. Đăng nhập `thungan` ở một trình duyệt, chạy `user passwd -username thungan`: bấm gì cũng về
   trang đăng nhập.
4. Chạy thật trên Cloud Run: đặt `COOKIE_SECURE=1`, `TRUST_PROXY=1`; kiểm nhật ký đăng nhập ghi đúng
   địa chỉ máy (không phải địa chỉ của Google).

## Kết quả đo (T074, 16/12/2026, máy phát triển Windows 11, PostgreSQL 17 cùng máy)

Chạy trên schema trống (tài khoản tạm, xóa sau khi đo), máy chủ thật (`thuantien serve`), gửi yêu cầu
bằng `curl` thay cho trình duyệt; ảnh chép thật từ link KiotViet.

| Mục | Kết quả |
| --- | --- |
| 2. `go test ./...` | Xanh hết |
| 2. SC-003 tìm "sat hop 20x40" | ~0,01 giây (giới hạn 1 giây). Lệnh cũ `-run TestSC003` không chạy test nào (test con của `TestUS3`), đã sửa |
| 3. Công cụ chuyển đổi | 2.530 dòng → 2.356 hàng (213 chế biến), 174 đơn vị quy đổi, 100 nhóm, 29 thương hiệu; sửa tay 2 dòng, 0 dòng lỗi |
| 4.1 Xem trước | 2.356 thêm mới, 0 sửa, 0 lỗi, không cảnh báo ảnh |
| 4.1 Xác nhận | Thêm 2.356; 142/142 link ảnh chép được (141 ảnh gắn vào hàng: `TON-TRANG-SV-45D` có 2 link cùng một ảnh, giữ 1) |
| 4.2 `SH-2X4-12` | cây, "1 cây = 6 mét", 5,94 kg/cây (0,99 kg/mét), KÍCH THƯỚC 20x40mm, ĐỘ DÀY 1.2mm, CHIỀU DÀI 6000mm, 18 hàng cùng loại |
| 4.3 Xuất rồi nhập lại | 0 thêm, 0 sửa, 2.356 không đổi; hủy |
| 4.4 Tìm | "sat hop 20x40": 7 hàng; `SH-2X4-12-MET`: ghi "mã cũ của đơn vị mét" |
| 5. Nhân viên | Xem, xuất được; không có nút thêm, nhập; `POST /products/{id}/discontinue` trả 403 |
| 6. SC-002 | `TestSC002_DoiChieuTungTruong`: 2.356 hàng, 88 chỗ lệch có trong báo cáo, 0 chỗ lệch không có |
| **SC-001** | Công cụ 0,5 s + xem trước (có chép ảnh) 5,2 s + xác nhận 4,9 s = **~11 giây** (giới hạn 10 phút), chưa kể thao tác bấm của người dùng |

Chưa làm ở đây: thao tác bằng trình duyệt thật (popup, nút).

**SC-005 (T076, 16/12/2026):** anh Dũng mở xem các mặt hàng trên bản chạy ở máy phát triển, so với
KiotViet: "không có vấn đề gì lớn". Không ghi lại danh sách hàng đã mở, cũng không ghi chỗ lệch nhỏ nào.


## Thanh menu (T080, 16/12/2026)

Chạy với `UI_DEMO_MENU=1`, đăng nhập `chu`, trang `/products`; chụp bằng Edge chạy ngầm (headless).

| Cỡ | Kết quả |
| --- | --- |
| 1600px | Đủ 9 nhóm (Bán hàng … Nhân sự) trên thanh, không có "Thêm"; "Hàng hóa" đậm, có vạch dưới; ⚙ và ảnh + tên sát phải |
| 820px | Bán hàng, Đơn hàng, Hàng hóa, Kho trên thanh; còn lại vào "Thêm ▾": Khách hàng, nhóm Sổ quỹ công nợ (3 trang), Giao hàng, Báo cáo, nhóm Nhân sự (2 trang); không đè ⚙ |
| 1280px, bấm tài khoản | Danh sách: chu, Chủ cửa hàng, Thông tin của tôi, Đổi mật khẩu (ảo), Đăng xuất |
| 360px (khung iframe) | Còn ô logo, ảnh đại diện, ☰; bấm ☰ ra danh sách theo nhóm, Danh mục hàng hóa đánh dấu. Sửa khi chụp: link đơn (Bán hàng, Khách hàng) trước đây trông như mục con của nhóm trên, nay thụt lề bằng tên nhóm |

Có test tự động từ 17/12/2026 (T088, `TestTrinhDuyet_MenuDonMuc`, `TestTrinhDuyet_MenuBanPhim`,
`TestTrinhDuyet_MenuDienThoai`): dồn mục vào "Thêm" khi hẹp và trả lại khi rộng, Tab + Enter mở, Esc
đóng, bấm ra ngoài đóng, ☰ ở 360px, danh sách ☰ ẩn khi rộng quá 600px. Còn thử tay: rê chuột mở danh
sách (CSS `:hover`).

## Thanh lọc bên trái (T085, 17/12/2026)

Danh mục thật trên máy phát triển, đăng nhập `chu`, trang `/products`; lấy trang từ máy chủ, chụp bằng
Edge chạy ngầm, thao tác (bỏ tick, gõ tìm) bằng đoạn JS chạy sau khi trang tải.

| Cỡ, thao tác | Kết quả |
| --- | --- |
| 1280×900, chưa chọn gì (tiêu chí 1) | Đủ 6 mục, không bày danh sách nào ra, thấy hết tới "Ngày thêm hàng" không phải cuộn. 4 thuộc tính nhiều hàng nhất là CHIỀU DÀI, ĐỘ DÀY, MÀU, SÓNG; còn lại sau "Thêm 19 thuộc tính" |
| 1280×900, chọn SẮT THÉP, TÔN LẠNH, TÔN CÁCH NHIỆT, Hoa Sen, Đông Á, độ dày 0.40mm (tiêu chí 2, 3, 6) | Nhãn nằm dưới đúng ô: một nhãn SẮT THÉP (không tách nhóm con), TÔN CÁCH NHIỆT, TÔN LẠNH; Đông Á, Hoa Sen; 0.40mm dưới ĐỘ DÀY; mỗi mục có "Bỏ chọn". Danh sách 54 hàng |
| Bỏ tick SẮT VẰN (tiêu chí 3) | SẮT THÉP thành (–), các nhóm sắt khác vẫn tick |
| Gõ "noi that" trong ô Nhóm hàng (tiêu chí 4) | Còn 7 nhóm "SƠN - CHỐNG THẤM › SƠN … › SƠN NỘI THẤT" (gồm SƠN LÓT NỘI THẤT), ghi cả đường dẫn. Sửa khi chụp: ▾ đè nút xóa chữ của ô tìm, nay ẩn ▾ khi đang gõ |
| 360px (khung iframe), bấm "Bộ lọc" (tiêu chí 8) | Thanh lọc mở trên danh sách, ô chọn, nhãn rộng vừa màn hình |

Có test tự động từ 17/12/2026 (T087, internal/web/browser_test.go `TestTrinhDuyet_ThanhLoc`,
`TestTrinhDuyet_ThanhLocDienThoai`, chạy trong `go test ./...` trên Brave, Chrome hoặc Edge): bước 1–8
dưới đây, trừ phần Safari, iPhone. Test chạy bằng Chromium, nên trên Safari, iPhone vẫn thử tay:

1. Bấm vào ô Nhóm hàng: danh sách bật ra; bấm thẳng vào ô vuông (không bấm chữ) vẫn tick được và danh
   sách không đóng (review T086: Safari không cho ô vuông nhận focus).
2. Tick SẮT THÉP: mọi nhóm sắt tick, địa chỉ trang chỉ có một `category`; tải lại trang thì vẫn tick đủ.
3. Bỏ tick SẮT VẰN: SẮT THÉP thành (–), địa chỉ có các nhóm sắt còn lại, không có SẮT THÉP. Tick lại SẮT
   VẰN: SẮT THÉP tick lại, địa chỉ còn một `category`.
4. Bấm × nhãn TÔN LẠNH: chỉ bỏ nhãn đó, danh sách lọc lại không tải lại cả trang. "Bỏ chọn" ở Nhóm hàng:
   bỏ hết nhóm, thương hiệu giữ nguyên.
5. Tab vào ô chọn: danh sách bật ra; gõ chữ; Esc thì đóng; bấm ra ngoài thì đóng, lần sau mở ra đủ danh
   sách (chữ đã gõ được xóa).
6. Đang mở ô Thương hiệu, tick hai hiệu liên tiếp: danh sách hàng nạp lại mà ô vẫn mở.
7. Nhập một file danh mục rồi quay lại: thanh lọc nạp lại (`part=filters`), các lựa chọn và dấu (–) còn
   đúng.
8. Điện thoại: mở "Bộ lọc", bấm ô Nhóm hàng ở cuối màn hình: danh sách không bị cắt mất.
