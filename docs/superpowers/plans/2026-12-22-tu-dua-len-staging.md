# Tự đưa lên staging (CI/CD) Implementation Plan

> Xong 23/12/2026. Đổi khi làm: đóng gói bằng Docker trên máy GitHub thay Cloud Build (design mục 12 ghi lý do); quyền Cloud Build đã gỡ.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Commit mới trên main (hoặc bấm nút chạy tay cho một nhánh) → cả bộ test → xanh thì tự đưa lên `thuantien-staging`.

**Architecture:** `test.yml` thành workflow dùng lại được (`workflow_call`); `staging.yml` mới gọi nó rồi mới đưa lên. GitHub vào Google Cloud bằng Workload Identity Federation và một tài khoản dịch vụ chỉ đủ quyền đóng gói và đưa bản lên staging.

**Tech Stack:** GitHub Actions (`google-github-actions/auth@v2`, `setup-gcloud@v2`), Cloud Build, Artifact Registry, Cloud Run.

**Spec:** docs/superpowers/specs/2026-12-21-trien-khai-design.md mục 12 (và mục 8, 9).

## Global Constraints

- Chi phí 0 đồng: trong 2.000 phút GitHub miễn phí, phần miễn phí Cloud Build, Artifact Registry giữ 10 bản.
- Không khóa, không mật khẩu trong repo hay trong GitHub secrets; Workload Identity chỉ nhận repo `val0502/thuantien-vanhanh`.
- Tài khoản dịch vụ đưa lên không đọc được bí mật, không có quyền gì trên production.
- Đưa lên giữ nguyên cấu hình dịch vụ hiện có (chỉ đổi `--image`).
- Không làm trên main; commit `chore(trien-khai): … [PN-09]`.

## Review Focus

- Test đỏ → bước đưa lên không chạy, staging giữ bản cũ (Task 3 bước 3).
- Hai lần merge sát nhau → hai lần đưa lên xếp hàng, lần sau không bị hủy giữa chừng (`concurrency` không `cancel-in-progress`).
- Bản mới lên mà trang không mở được → workflow báo đỏ (kiểm `/login` = 200, thử lại tới 60 giây vì máy ngủ).
- Nhánh khác repo (pull request từ fork) không lấy được quyền đưa lên (điều kiện provider + chỉ `push` main và `workflow_dispatch`).
- Push lên nhánh tính năng không chạy cả bộ (tiết kiệm phút).

---

### Task 1: Hạ tầng Google Cloud cho GitHub

- [x] **Step 1:** Workload Identity pool `github`, provider `github` (OIDC `https://token.actions.githubusercontent.com`, mapping `google.subject=assertion.sub, attribute.repository=assertion.repository`, điều kiện `assertion.repository=='val0502/thuantien-vanhanh'`).
- [x] **Step 2:** Tài khoản dịch vụ `github-deploy`; cho principalSet của repo quyền `roles/iam.workloadIdentityUser` trên nó. Quyền của nó: `roles/run.developer` chỉ trên dịch vụ `thuantien-staging`; `roles/iam.serviceAccountUser` chỉ trên `thuantien-staging@…`; `roles/artifactregistry.writer` chỉ trên kho `thuantien`; `roles/cloudbuild.builds.editor` (project); `roles/storage.objectAdmin` chỉ trên bucket nguồn `thuantien-vanhanh_cloudbuild`; `roles/logging.viewer` hoặc build chạy `--suppress-logs` (chọn cái nào chạy được, ghi lại).
- [x] **Step 3:** Artifact Registry kho `thuantien`: luật dọn giữ 10 bản gần nhất, xóa phần còn lại.
- [x] **Step 4: Kiểm** `gcloud iam service-accounts get-iam-policy`, `gcloud run services get-iam-policy thuantien-staging`, `gcloud secrets get-iam-policy staging-database-url` (không có `github-deploy`).

### Task 2: Workflow

**Files:** Modify `.github/workflows/test.yml`; Create `.github/workflows/staging.yml`.

- [x] **Step 1:** `test.yml`: thêm `workflow_call` (input `full: boolean`); `push` bỏ main (`branches-ignore: [main]`) và chỉ chạy test nhanh; `pull_request`, `workflow_dispatch`, `workflow_call` với `full` → cả bộ. Bỏ luật đọc loại commit.
- [x] **Step 2:** `staging.yml`: `on: push: branches: [main]` và `workflow_dispatch`. Job `test` = `uses: ./.github/workflows/test.yml` với `full: true`. Job `deploy` `needs: test`, `permissions: id-token: write, contents: read`, `concurrency: {group: staging-deploy, cancel-in-progress: false}`: auth → `gcloud builds submit --region=asia-southeast1 --tag …/app:${GITHUB_SHA::7}` → `gcloud run deploy thuantien-staging --image … --region asia-southeast1 --quiet` → `curl` `/login` tới khi 200 (tối đa 60 giây), không được thì đỏ. Tên provider và tài khoản dịch vụ ghi thẳng trong file (không phải bí mật).

### Task 3: Kiểm thật (trước khi có trên main)

- [x] **Step 1:** Nhánh tạm `ci/thu-staging` từ `feat/ban-hang`; thêm tạm `push: branches: [ci/thu-staging]` vào `staging.yml` trên nhánh tạm.
- [x] **Step 2:** Push → test xanh, deploy chạy, có revision mới đúng mã commit, `/login` 200.
- [x] **Step 3: Tái hiện lỗi:** commit thêm một test cố ý đỏ trên nhánh tạm → job `deploy` bị bỏ qua, revision staging không đổi (`gcloud run services describe … --format=value(status.latestReadyRevisionName)` trước = sau).
- [x] **Step 4:** Push lên `feat/ban-hang` (commit `chore`) → chỉ test nhanh chạy.
- [x] **Step 5:** Xóa nhánh tạm (local và remote); đưa staging về bản `feat/ban-hang` hiện tại.

### Task 4: Ghi lại, commit

- [x] **Step 1:** `docs/tai-lieu-chot/trien-khai.md`: mục "Tự đưa lên staging" (khi nào chạy, nút chạy tay, tên pool/provider/tài khoản dịch vụ, cách xem lần chạy). Sửa chú thích đầu `test.yml` theo luật mới.
- [x] **Step 2:** Commit `chore(trien-khai): tu dua len staging khi merge main [PN-09]`, push.
