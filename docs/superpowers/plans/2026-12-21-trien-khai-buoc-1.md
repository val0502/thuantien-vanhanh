# Triển khai bước 1 (staging, test trên GitHub) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Máy chạy thử (staging) trên Cloud Run + Neon chạy được, có ngân sách báo động, và test tự chạy trên GitHub.

**Architecture:** Một `Dockerfile` hai bước; `gcloud run deploy --source .` đóng gói trên Cloud Build. Staging dùng nhánh Neon `staging`, bucket ảnh gắn làm thư mục, bí mật trong Secret Manager, tài khoản dịch vụ riêng. GitHub Actions: test nhanh mỗi push, cả bộ mỗi đêm và khi mở pull request.

**Tech Stack:** Go 1.27, PostgreSQL 18 (Neon), Google Cloud Run / Cloud Build / Artifact Registry / Cloud Storage / Secret Manager / Billing Budgets, GitHub Actions.

**Spec:** docs/superpowers/specs/2026-12-21-trien-khai-design.md

## Global Constraints

- Vùng `asia-southeast1` (Singapore); project Google Cloud `thuantien-vanhanh`; Neon project `sweet-union-59131532`.
- Không file khóa tài khoản dịch vụ; không chuỗi kết nối, mật khẩu trong repo hoặc log; không in giá trị bí mật ra trò chuyện.
- Cloud Run: max instances 1, min 0, môi trường thế hệ 2, 512 MB; `COOKIE_SECURE=1`, `TRUST_PROXY=1`, `LOG_DIR=-`, `IMAGE_DIR` = thư mục gắn bucket.
- `DATABASE_URL` của staging: chuỗi kết nối trực tiếp (không pooler) của nhánh `staging`.
- Ngân sách Google Cloud 250.000 đồng/tháng, báo ở 40% và 80%.
- GitHub Actions: mức chi 0 USD giữ nguyên; push chạy `go vet` + `go test -short`; cả bộ `-p 1 -timeout 45m` với `REQUIRE_BROWSER=1`.
- Commit theo CLAUDE.md: `chore(trien-khai): … [PN-xx]`, dưới 72 ký tự, push sau mỗi commit.

## Review Focus

- Cloud Run thêm địa chỉ khách vào `X-Forwarded-For` ở vị trí nào: nếu không phải giá trị cuối, khóa 5 lần sai mật khẩu bị dùng chung mọi máy (Task 3 bước kiểm).
- Ghi ảnh vào thư mục gắn bucket (file tạm + `os.Rename`): ảnh tải lên phải còn sau khi đưa bản mới (Task 3).
- Lần mở đầu sau khi ngủ (Cloud Run + Neon thức dậy + migration): phải dưới vài giây, không lỗi hết giờ (Task 3, đo).
- Test trên GitHub chạy PostgreSQL 18 trong khi máy phát triển là 17: chỗ nào khác bản phải lộ ra ở đây (Task 4).
- Log không chứa chuỗi kết nối (Task 3: tìm trong log sau khi khởi động).

---

### Task 1: Dockerfile

**Files:**
- Create: `Dockerfile`, `.dockerignore`

- [ ] **Step 1:** `Dockerfile` hai bước: `golang:1.27` dịch `CGO_ENABLED=0 go build -o /thuantien ./cmd/thuantien`; chạy trên `gcr.io/distroless/static-debian12:nonroot` (có chứng chỉ TLS), `ENTRYPOINT ["/thuantien", "serve"]`.
- [ ] **Step 2:** `.dockerignore` loại `.env`, `.neon`, `docs/du-lieu-nhay-cam/`, `images/`, `logs/`, `tmp/`, `data/`, `.git/`.
- [ ] **Step 3: Kiểm** `gcloud builds submit --region=asia-southeast1 --tag asia-southeast1-docker.pkg.dev/thuantien-vanhanh/thuantien/app:thu` (sau Task 2 bước tạo kho). Expected: SUCCESS; `gcloud artifacts docker images list` có ảnh.
- [ ] **Step 4: Commit** `chore(trien-khai): Dockerfile [PN-09]`.

### Task 2: Hạ tầng staging (bật dịch vụ, kho, bí mật, tài khoản dịch vụ, bucket)

- [ ] **Step 1:** Bật dịch vụ: run, cloudbuild, artifactregistry, secretmanager, storage, billingbudgets.
- [ ] **Step 2:** Kho Artifact Registry `thuantien` (Docker, asia-southeast1), luật dọn giữ 5 bản mới nhất.
- [ ] **Step 3:** Nhánh Neon `staging` từ `production` (`neon branches create --name staging`); lấy chuỗi trực tiếp, đưa thẳng vào bí mật `staging-database-url` qua ống (`neon connection-string staging | gcloud secrets create … --data-file=-`), không in ra.
- [ ] **Step 4:** Tài khoản dịch vụ `thuantien-staging@…`; quyền `secretAccessor` chỉ trên bí mật `staging-database-url`; bucket `thuantien-vanhanh-anh-staging` (asia-southeast1, xóa mềm 30 ngày, truy cập đồng nhất), quyền `storage.objectUser` chỉ trên bucket đó.
- [ ] **Step 5: Kiểm** `gcloud secrets get-iam-policy`, `gcloud storage buckets get-iam-policy`: chỉ tài khoản dịch vụ staging có quyền.

### Task 3: Đưa staging lên và kiểm

**Files:**
- Create: `docs/tai-lieu-chot/trien-khai.md` (các lệnh đưa lên, xem log, khôi phục; cập nhật dần)

- [ ] **Step 1:** `gcloud run deploy thuantien-staging --source . --region asia-southeast1 --service-account thuantien-staging@… --max-instances 1 --min-instances 0 --memory 512Mi --execution-environment gen2 --allow-unauthenticated --set-env-vars COOKIE_SECURE=1,TRUST_PROXY=1,LOG_DIR=-,IMAGE_DIR=/anh --set-secrets DATABASE_URL=staging-database-url:latest --add-volume name=anh,type=cloud-storage,bucket=thuantien-vanhanh-anh-staging --add-volume-mount volume=anh,mount-path=/anh`.
- [ ] **Step 2: Kiểm** `curl -sI <url>/login`: 200; cookie có `Secure`; `gcloud logging read` thấy "Đang chạy", "Đã chạy migration" hoặc tương đương, không có chuỗi `postgres://`.
- [ ] **Step 3:** Anh Dũng tạo tài khoản chủ staging: `thuantien user add -username … -role owner` với `DATABASE_URL` tạm trỏ nhánh staging (tự gõ mật khẩu). Nạp danh mục mẫu `docs/du-lieu-mau` qua màn hình nhập.
- [ ] **Step 4: Kiểm X-Forwarded-For:** gõ sai mật khẩu 1 lần từ máy phát triển, đọc log dòng đăng nhập thấy đúng IP công khai của máy (không phải IP của Google).
- [ ] **Step 5: Kiểm ảnh:** tải một ảnh hàng lên; đưa lại bản (deploy lần hai); ảnh vẫn hiện.
- [ ] **Step 6: Đo** lần mở đầu sau khi ngủ ≥ 15 phút: ghi số giây vào `trien-khai.md`.
- [ ] **Step 7: Commit** `chore(trien-khai): staging tren Cloud Run [PN-09]` (gồm `trien-khai.md`).

### Task 4: Ngân sách và test trên GitHub

**Files:**
- Create: `.github/workflows/test.yml`

- [ ] **Step 1:** Ngân sách `gcloud billing budgets create --billing-account=01F552-E50DFD-B3A469 --display-name=thuantien --budget-amount=250000VND --threshold-rule=percent=0.4 --threshold-rule=percent=0.8` (đơn vị tiền theo tài khoản trả tiền; tài khoản không phải VND thì quy đổi khoảng 10 USD).
- [ ] **Step 2:** `test.yml`: job `nhanh` (on push): `actions/setup-go` theo `go.mod`, dịch vụ `postgres:18`, `TEST_DATABASE_URL` trỏ dịch vụ đó, chạy `go vet ./...` và `go test -short -p 1 ./...`. Job `ca-bo` (on `schedule` 19:00 UTC = 02:00 giờ Việt Nam, `pull_request`, `workflow_dispatch`): như trên nhưng `go test -p 1 -timeout 45m ./...`, `REQUIRE_BROWSER=1`, `TEST_BROWSER=/usr/bin/google-chrome`. `concurrency` hủy lần chạy cũ cùng nhánh.
- [ ] **Step 3: Kiểm** push nhánh: job `nhanh` xanh; `gh workflow run test.yml` chạy `ca-bo` xanh (lỗi do PostgreSQL 18 thì sửa code, ghi lại).
- [ ] **Step 4: Commit** `chore(trien-khai): test tren GitHub Actions [PN-09]`.

GitHub đưa bản lên tự động (Workload Identity Federation) thuộc bước 3 của thiết kế, không làm ở đây.
