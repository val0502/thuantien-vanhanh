# Vận hành trên mạng (triển khai)

Thiết kế: docs/superpowers/specs/2026-12-21-trien-khai-design.md (anh Dũng duyệt 21/12/2026). File này ghi
cách làm thật và số đo thật; cập nhật mỗi khi đổi.

## Đang có

| Thứ | Staging | Production |
| --- | --- | --- |
| Địa chỉ | https://thuantien-staging-1072167458137.asia-southeast1.run.app | chưa có |
| Cloud Run | `thuantien-staging` (asia-southeast1) | |
| Neon | nhánh `staging` (br-shiny-feather-bi0vmf0s) | nhánh `production` (trống) |
| Bí mật | `staging-database-url` (chuỗi trực tiếp) | |
| Tài khoản dịch vụ | `thuantien-staging@thuantien-vanhanh.iam.gserviceaccount.com` | |
| Ảnh | bucket `thuantien-vanhanh-anh-staging`, gắn vào `/anh`, xóa mềm 30 ngày | |

Chung: project Google Cloud `thuantien-vanhanh`; kho ảnh Docker `asia-southeast1-docker.pkg.dev/thuantien-vanhanh/thuantien`
(giữ 5 bản mới nhất); Neon project `sweet-union-59131532` (gói miễn phí, Singapore, PostgreSQL 18, lịch sử 6 giờ).

## Máy phát triển

- `gcloud`: `%LOCALAPPDATA%\Google\Cloud SDK\google-cloud-sdk\bin`. Lệnh có dấu phẩy trong tham số
  (`--set-env-vars=A=1,B=2`) phải chạy qua PowerShell (`gcloud.ps1`); qua Git Bash, `gcloud.cmd` đọc sai.
- Neon CLI: cần Node.js (`C:\Program Files\nodejs`), lệnh `neon` ở `%APPDATA%\npm`. Chạy lại `neon init`
  hoặc kéo biến Neon về sẽ ghi đè `DATABASE_URL` trong `.env`: chép dự phòng `.env` trước.
- Chuỗi Neon trong `.env`: `NEON_DATABASE_URL`, `NEON_DATABASE_URL_UNPOOLED` (nhánh production).
  `DATABASE_URL` của máy phát triển trỏ cơ sở dữ liệu trên máy.

## Tự đưa lên staging (GitHub, từ 23/12/2026)

- Có commit mới trên main (merge pull request): GitHub chạy cả bộ test (`.github/workflows/staging.yml` gọi
  `test.yml`); xanh thì đóng gói bằng Docker trên máy GitHub, đẩy lên Artifact Registry
  (`…/thuantien/app:<7 ký tự đầu mã commit>`), đưa lên `thuantien-staging`, mở `/login` phải 200. Đỏ thì
  không đưa lên; GitHub gửi email báo.
- Đưa một nhánh chưa release lên thử: GitHub → Actions → staging → Run workflow → chọn nhánh. Staging giữ
  bản nhánh đó tới lần merge main kế tiếp.
- Push lên nhánh khác main chỉ chạy `go vet` + test nhanh; pull request chạy cả bộ.
- GitHub vào Google Cloud bằng Workload Identity Federation: pool `github`, provider `github` (chỉ nhận repo
  `val0502/thuantien-vanhanh`), tài khoản dịch vụ `github-deploy@thuantien-vanhanh.iam.gserviceaccount.com`.
  Quyền: `artifactregistry.writer` trên kho `thuantien`, `run.developer` trên dịch vụ `thuantien-staging`,
  `iam.serviceAccountUser` trên `thuantien-staging@…`. Không đọc được bí mật, không có quyền production.
- Kho `thuantien` tự xóa ảnh cũ, giữ 10 bản gần nhất.
- Chỉ chạy khi file cấu hình đã nằm trên main (từ bản 0.2.0); trước đó đưa lên bằng tay như mục dưới.
- Thử 22–23/12/2026 trên nhánh tạm: test xanh → lên revision `thuantien-staging-00005`; test cố ý đỏ → không
  đưa lên.

## Đưa bản mới lên staging

```powershell
$g = "$env:LOCALAPPDATA\Google\Cloud SDK\google-cloud-sdk\bin\gcloud.ps1"
$tag = "asia-southeast1-docker.pkg.dev/thuantien-vanhanh/thuantien/app:" + (git rev-parse --short HEAD)
& $g builds submit --region=asia-southeast1 --tag $tag
& $g run deploy thuantien-staging --image $tag --region asia-southeast1
```

Lần đầu (đã chạy 21/12/2026) có đủ cấu hình: `--service-account thuantien-staging@… --max-instances 1
--min-instances 0 --memory 512Mi --execution-environment gen2 --allow-unauthenticated
"--set-env-vars=COOKIE_SECURE=1,TRUST_PROXY=1,LOG_DIR=-,IMAGE_DIR=/anh"
"--set-secrets=DATABASE_URL=staging-database-url:latest"
"--add-volume=name=anh,type=cloud-storage,bucket=thuantien-vanhanh-anh-staging"
"--add-volume-mount=volume=anh,mount-path=/anh"`. Các lần sau Cloud Run giữ cấu hình, chỉ đổi ảnh.

Gói mã nguồn gửi lên bỏ mọi thứ `.gitignore` bỏ (`.gcloudignore`); kiểm bằng `gcloud meta list-files-for-upload`.

## Tạo tài khoản (anh Dũng tự gõ mật khẩu)

Trong cửa sổ PowerShell của anh (không phải trong Claude Code, vì lệnh hỏi mật khẩu):

```powershell
cd C:\Users\valvd\Work\thuantien-vanhanh
$env:PATH = "C:\Program Files\nodejs;$env:APPDATA\npm;C:\Program Files\Go\bin;$env:PATH"
$env:DATABASE_URL = (neon connection-string staging --project-id sweet-union-59131532)
go run ./cmd/thuantien user add -username <tên> -role owner
Remove-Item Env:DATABASE_URL
```

Biến đặt sẵn thắng `.env`, nên lệnh chạy trên staging; đóng cửa sổ là hết.

## Xem nhật ký

```powershell
& $g logging read 'resource.type="cloud_run_revision" AND resource.labels.service_name="thuantien-staging"' --limit 50 --freshness 1h
```

## Đã kiểm (21/12/2026)

- Trang đăng nhập 200; migration chạy đủ khi khởi động; bucket ảnh gắn thành công; log không có chuỗi kết nối.
- `TRUST_PROXY=1`: địa chỉ app ghi ở lần đăng nhập sai khớp địa chỉ Google ghi cho cùng yêu cầu (giá trị
  cuối của `X-Forwarded-For` đúng là máy khách).
