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
go test ./internal/catalog -run TestSC003 -v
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
