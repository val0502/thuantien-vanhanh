# Thiết kế: đưa phần mềm lên mạng (triển khai)

Ngày: 21/12/2026. Trạng thái: **anh Dũng duyệt 21/12/2026** ("cứ tiếp tục làm đi"), duyệt làm liền bước 1.
Còn mở: mất tối đa bao lâu dữ liệu thì chấp nhận được (anh trả lời sau, trước ngày dùng thật). Bổ sung cho specs/001-danh-muc-hang-hoa/research.md
mục R13 (nơi chạy, chốt 13/12/2026); duyệt xong thì sửa R13 trỏ về đây.

## Mục đích

Anh Dũng muốn đưa phần mềm lên mạng để **bắt đầu dùng thật**. Mốc dùng thật: xong các phần xe (GH-09
tối thiểu), thông tin nhân viên, khách hàng, công nợ (anh Dũng nói 21/12/2026). Phần lên mạng chuẩn bị
ngay, song song với các phần đó, để lúc xong là chạy được, không phải lo hạ tầng vào phút chót.

## Mục tiêu

- Có **máy chạy thử (staging)** ngay: anh Dũng và nhân viên mở được trên máy quầy và điện thoại, thử bản
  mới trước khi lên máy chạy thật.
- Có **máy chạy thật (production)** sẵn sàng trước mốc dùng thật.
- Đưa bản mới lên bằng một lệnh, không cần Docker trên máy phát triển (8 GB RAM).
- Sao lưu cơ sở dữ liệu mỗi ngày, khôi phục được trong 1 ngày (PN-08), đã diễn tập khôi phục ít nhất
  một lần trước khi dùng thật.
- Test chạy trên GitHub mỗi lần push, không bắt máy phát triển gánh bộ test 15–40 phút.
- Chi phí chạy hằng tháng tối đa 250.000 đồng (PN-09), có báo động khi tiền vượt ngưỡng.

## Không làm (lúc này)

- Bán khi mất mạng (PN-03): anh Dũng chốt 18/12/2026 chưa làm.
- Tên miền riêng: dùng địa chỉ miễn phí `…run.app` (anh Dũng chốt 21/12/2026); gắn tên miền sau khi cần.
- Chạy nhiều vùng, nhiều máy để chống sập: một cửa hàng, vài người dùng.
- Tự đưa bản mới lên máy chạy thật khi push: máy chạy thật chỉ nhận bản khi anh Dũng nói "release".

## Không được xảy ra

- Mất hóa đơn, mất công nợ, mất ảnh hàng khi máy khởi động lại hoặc đưa bản mới lên.
- Mật khẩu, chuỗi kết nối cơ sở dữ liệu, file khóa nằm trong repo hoặc trong log.
- Hóa đơn Google Cloud bất ngờ vượt ngân sách mà không ai biết.
- Máy chạy thử đụng vào dữ liệu thật, hoặc bản chưa duyệt lên máy chạy thật.

## Ràng buộc

- Đã chốt 13/12/2026: Google Cloud Run + PostgreSQL trên Neon, cả hai ở Singapore; không tự quản lý máy.
- Project Google Cloud `thuantien-vanhanh` (anh Dũng tạo 21/12/2026, đã gắn tài khoản trả tiền).
  Neon: project `thuantien-vanhanh` (sweet-union-59131532), tổ chức org-noisy-salad-58779649, **gói miễn
  phí**, vùng **AWS Singapore** (aws-ap-southeast-1), **PostgreSQL 18**, giữ lịch sử khôi phục **6 giờ**;
  có một nhánh `production` (kiểm bằng Neon CLI 21/12/2026). Máy phát triển và test đang chạy
  PostgreSQL 17: phải nâng lên 18 trước khi dùng thật (hoặc cho test trên GitHub chạy bản 18).
- Neon CLI cài trên máy phát triển (21/12/2026, cần Node.js). `neon init` chạy với `--no-config` (không
  thêm `neon.ts`, gói JavaScript vào repo); file `.neon` (chỉ mã project, nhánh) bị git bỏ qua. Chuỗi kết
  nối Neon trong `.env` của máy phát triển mang tên `NEON_DATABASE_URL`, `NEON_DATABASE_URL_UNPOOLED`;
  `DATABASE_URL` của máy phát triển vẫn trỏ cơ sở dữ liệu trên máy.
- Làm việc với Google Cloud qua `gcloud` bằng tài khoản anh Dũng đăng nhập; không tạo file khóa tài
  khoản dịch vụ. Việc tốn tiền hoặc mở ra Internet: hỏi anh Dũng trước từng việc.
- App đã sẵn cho Cloud Run: cổng từ `PORT`; `LOG_DIR=-` chỉ ghi log ra màn hình; `IMAGE_DIR` đổi được;
  `COOKIE_SECURE`, `TRUST_PROXY`; migration tự chạy khi `serve` khởi động; template, file tĩnh,
  migration đều nhúng trong file chạy (go:embed); giờ Việt Nam dùng `time.FixedZone` (không cần tzdata).

## Các cách đã xem (lưu ảnh hàng)

Trên Cloud Run ổ đĩa mất khi máy khởi động lại, nên ảnh hàng (hiện ~5 MB, sau này có thể vài trăm MB)
phải nằm chỗ khác.

| Cách | Được | Mất |
| --- | --- | --- |
| **A. Bucket Cloud Storage gắn vào Cloud Run làm thư mục** (chọn) | Code ảnh giữ nguyên, chỉ đặt `IMAGE_DIR`; vài nghìn đồng/tháng | Thêm một dịch vụ; ảnh sao lưu riêng với cơ sở dữ liệu |
| B. Cất ảnh trong Neon | Một bản sao lưu có đủ; không thêm dịch vụ | Sửa phần lưu ảnh; cơ sở dữ liệu phình, gói miễn phí 0,5 GB hết sớm |
| C. Sang Fly.io / Railway có ổ đĩa giữ được | Không sửa code, không ngủ | 2–5 USD/tháng; đổi quyết định đã chốt |

Anh Dũng chọn A (21/12/2026).

## Thiết kế

### 1. Hai môi trường

| | Chạy thử (staging) | Chạy thật (production) |
| --- | --- | --- |
| Cloud Run | dịch vụ `thuantien-staging` | dịch vụ `thuantien` |
| Neon | nhánh `staging` | nhánh chính |
| Ảnh | bucket ảnh riêng của staging | bucket ảnh riêng của production |
| Dữ liệu | dữ liệu mẫu ẩn danh (docs/du-lieu-mau) | dữ liệu thật của cửa hàng |
| Nhận bản mới | mỗi khi một việc xong và commit (đưa lên bằng lệnh, sau là tự động) | chỉ khi anh Dũng nói "release" |

Tất cả ở vùng `asia-southeast1` (Singapore), cùng project. Thử một migration trên dữ liệu thật: tạo nhánh
Neon tạm từ production, thử xong xóa, không dùng nhánh `staging` cho việc này.

*Tự quyết:* staging nạp dữ liệu mẫu một lần bằng màn hình nhập danh mục (file mẫu đã ẩn danh trong repo),
không xóa nạp lại mỗi lần đưa bản mới. Staging mở công khai như production, nên tài khoản staging cũng đặt
mật khẩu mạnh; chỉ anh Dũng và người anh cho phép có tài khoản.

### 2. Đóng gói và đưa lên

- Repo thêm `Dockerfile` hai bước: dịch bằng ảnh Go chính thức (`CGO_ENABLED=0`), chạy trên ảnh nhỏ
  có sẵn chứng chỉ TLS (cần cho kết nối Neon và tải ảnh từ link). Lệnh chạy: `thuantien serve`.
- Đưa lên: `gcloud run deploy --source .`. Google Cloud Build đóng gói trên máy của Google, cất vào
  Artifact Registry; máy phát triển không cần Docker. Artifact Registry đặt luật dọn, chỉ giữ vài bản gần
  nhất để không vượt phần miễn phí.
- *Tự quyết:* production không đóng gói lại từ mã nguồn mà dùng đúng ảnh (cùng mã băm) đã chạy trên
  staging, để thứ đã thử chính là thứ lên chạy thật. Tới bước 3 vẫn làm tay: tôi chạy lệnh sau khi anh
  Dũng nói "release".

### 3. Cấu hình Cloud Run

- Tối đa **1 máy** (max instances = 1): đủ cho cửa hàng; migration khi khởi động không chạy chồng; các
  bộ đếm trong bộ nhớ (vd khóa tên sau 5 lần sai mật khẩu) nhất quán. Không ai dùng thì ngủ (min = 0).
- Môi trường chạy thế hệ 2 (cần để gắn bucket làm thư mục). Bộ nhớ 512 MB. CPU chỉ tính lúc xử lý yêu cầu.
- Biến môi trường: `COOKIE_SECURE=1`, `TRUST_PROXY=1`, `LOG_DIR=-`, `IMAGE_DIR=<thư mục gắn bucket>`.
  `DATABASE_URL` lấy từ Secret Manager, không ghi thẳng vào cấu hình.
- *Tự quyết:* `DATABASE_URL` dùng chuỗi kết nối **trực tiếp** của Neon, không qua bộ gom kết nối
  (pooler): chỉ một máy, ít kết nối; migration và `pg_dump` cần kết nối trực tiếp.
- Chạy bằng một tài khoản dịch vụ riêng cho app, chỉ có quyền: đọc bí mật `DATABASE_URL` của môi trường
  đó, đọc ghi bucket ảnh của môi trường đó. Staging không đọc được bí mật, ảnh của production.
- Mở công khai trên Internet (ai có địa chỉ cũng tới được trang đăng nhập); bảo vệ bằng đăng nhập của app.

### 4. Ảnh hàng

- Mỗi môi trường một bucket ở Singapore, gắn vào Cloud Run làm thư mục (Cloud Storage FUSE).
- Bật xóa mềm (soft delete) của bucket để lỡ xóa nhầm còn lấy lại được; ảnh đã có trên máy phát triển
  (`images/`) chép lên bằng `gcloud storage cp` khi cần.

### 5. Nhật ký

`LOG_DIR=-`: log ra màn hình, Cloud Logging tự lưu (phần miễn phí dư cho cửa hàng). Xem bằng Logs Explorer
hoặc `gcloud logging read`.

### 6. Máy ngủ, lần mở đầu chậm

Cloud Run ngủ khi không có ai dùng; Neon gói miễn phí cũng ngủ sau vài phút. Lần mở đầu sau khi ngủ chờ
khoảng 1–3 giây. Bước đầu **không** đánh thức định kỳ; đo trên staging. Nếu chờ làm phiền thu ngân thì
thêm Cloud Scheduler gọi một trang có đọc cơ sở dữ liệu vài phút một lần trong giờ mở cửa, sau khi tính
lại giờ chạy miễn phí của Neon (đánh thức cả ngày có thể vượt phần miễn phí của Neon).

### 7. Sao lưu và khôi phục (PN-08)

- Mỗi ngày 22:00 giờ Việt Nam: Cloud Scheduler chạy một Cloud Run Job `sao-luu`. Job dùng ảnh PostgreSQL
  chính thức (`pg_dump` cùng bản với Neon), xuất `pg_dump -Fc` của production vào một bucket sao lưu
  riêng ở Singapore.
- Bucket sao lưu tự xóa bản quá 30 ngày. Chỉ tài khoản dịch vụ của job ghi được; app không đọc được.
- *Tự quyết:* job dùng một vai đăng nhập Neon **chỉ đọc** riêng (bí mật riêng), không dùng `DATABASE_URL`
  của app. Anh Dũng tạo vai này trong trang Neon theo lệnh tôi đưa.
- *Tự quyết:* job chép luôn bucket ảnh production sang bucket sao lưu (chỉ chép ảnh mới); bucket ảnh bật
  xóa mềm 30 ngày.
- Thêm vào đó Neon tự giữ lịch sử khôi phục ngắn theo gói (khôi phục tới một thời điểm gần).
- Gói miễn phí giữ lịch sử 6 giờ: sự cố phát hiện trong 6 giờ thì khôi phục được tới gần lúc hỏng;
  quá 6 giờ thì chỉ còn bản 22:00 hôm trước.
- `pg_dump` phải là bản 18 (cùng bản Neon).
- Trước ngày dùng thật: diễn tập một lần, khôi phục bản sao lưu mới nhất vào một nhánh Neon tạm, mở
  staging trỏ vào đó, kiểm số hóa đơn, công nợ khớp; ghi cách làm thành một trang hướng dẫn ngắn.

### 8. Bí mật

- `DATABASE_URL` của mỗi môi trường là một bí mật trong Secret Manager. Anh Dũng tự dán chuỗi kết nối vào
  bí mật (tôi đưa lệnh), không gửi qua trò chuyện.
- `.env` chỉ có trên máy phát triển, như hiện nay.
- GitHub nối với Google Cloud bằng Workload Identity Federation (không file khóa, không mật khẩu trong
  repo); chỉ được đưa bản lên staging và (bước 3) production.

### 9. Test trên GitHub

- Repo `val0502/thuantien-vanhanh` là repo riêng tư: GitHub cho 2.000 phút chạy miễn phí mỗi tháng, hết
  thì dừng (mức chi mặc định 0 USD, không tự tính tiền; giữ nguyên mức này). Chạy cả bộ (15–20 phút) sau
  mỗi lần push (khoảng 10 lần một ngày) sẽ hết phút giữa tháng. *Tự quyết:*
  - mỗi lần push: `go vet` và test không cần trình duyệt (vài phút);
  - cả bộ có trình duyệt (`go test -p 1 -timeout 70m ./...`, `REQUIRE_BROWSER=1`; 45m cũ không đủ, anh Dũng duyệt nâng 24/12/2026): mỗi commit loại `feat`,
    `fix`, `refactor`, `db` (đổi code thật), khi mở pull request, và khi chạy tay. (Đổi 22/12/2026: lịch chạy
    hằng đêm của GitHub chỉ chạy trên nhánh main, mà không được làm trên main);
  - ước khoảng 1.500 phút/tháng; ghi số phút thật sau tháng đầu, cần thì giảm.
- Test dùng PostgreSQL chạy trong máy của GitHub và Chrome có sẵn trên máy Ubuntu của GitHub.
- Không có dữ liệu thật hay bí mật nào trong bước test (dữ liệu mẫu đã ẩn danh nằm trong repo).
- Máy phát triển vẫn chạy được test như cũ. Quy tắc "không commit khi test đỏ" giữ nguyên: trước mỗi
  commit vẫn chạy phần liên quan trên máy; cả bộ do GitHub chạy hằng đêm, đỏ thì sửa trước việc khác.

### 10. Dữ liệu ban đầu cho chạy thật

- Migration tự chạy khi máy chạy thật khởi động lần đầu.
- Tài khoản chủ trên production: anh Dũng chạy `thuantien user add` trên máy mình, trỏ tạm `DATABASE_URL` vào production,
  tự gõ mật khẩu (không qua tôi).
- Danh mục hàng: xuất từ KiotViet, chuyển bằng `kvconvert`, nhập bằng màn hình nhập danh mục. Dữ liệu
  thật chỉ vào production, không vào repo, không vào staging.

### 11. Tiền và báo động

Ước (kiểm lại giá lúc làm, ghi số thật vào đây): Cloud Run, Cloud Build, Artifact Registry, Secret
Manager, Cloud Scheduler, Cloud Logging nằm trong phần miễn phí ở mức dùng của cửa hàng; Cloud Storage
vài nghìn đồng; Neon theo gói anh Dũng chọn. Đặt ngân sách Google Cloud 250.000 đồng/tháng, báo email ở
40% và 80%.

### 12. Tự đưa lên staging (CI/CD, thêm 22/12/2026)

Anh Dũng muốn: merge vào main thì test tự chạy, xanh thì tự lên staging, không tốn thêm tiền.

- **Khi nào lên staging:**
  - Mỗi lần có commit mới trên main (tức là merge pull request): chạy cả bộ test; xanh thì tự đưa lên
    staging, đỏ thì không đưa, GitHub gửi email báo đỏ.
  - Nút chạy tay "Đưa lên staging" trên GitHub, chọn một nhánh: chạy cả bộ test của nhánh đó, xanh thì đưa
    lên. Dùng khi anh muốn thử một phần chưa release. Staging giữ bản nhánh đó tới lần merge main kế tiếp.
- **Cách khác đã xem:** nhánh tính năng cứ xanh là tự lên staging. Không chọn: làm hai nhánh cùng lúc thì
  staging nhảy qua lại.
- **Phút test (đổi mục 9):** push lên nhánh tính năng chỉ chạy `go vet` và test nhanh; cả bộ chạy khi mở
  hoặc cập nhật pull request, khi có commit mới trên main, và khi bấm nút chạy tay. Ước dưới 1.000
  phút/tháng (2.000 miễn phí). Quy tắc "không commit khi test đỏ" giữ nguyên: phần liên quan chạy trên máy
  trước mỗi commit.
- **Đưa lên làm gì:** đóng gói bằng Docker ngay trên máy chạy của GitHub (ảnh gắn mã commit), đẩy lên
  Artifact Registry, `gcloud run deploy thuantien-staging --image …` giữ nguyên cấu hình hiện có, rồi mở
  `/login` phải trả 200; không được thì báo đỏ. Hai lần đưa lên không chạy chồng nhau (xếp hàng).
  (Đổi 23/12/2026 khi làm: ban đầu định đóng gói bằng Cloud Build, nhưng cách đó bắt tài khoản của GitHub
  có quyền liệt kê mọi kho lưu trữ và dùng tài khoản đóng gói mặc định của Google, rộng hơn cần.)
- **GitHub vào Google Cloud:** Workload Identity Federation như mục 8, chỉ nhận repo
  `val0502/thuantien-vanhanh`. Tài khoản dịch vụ riêng cho việc đưa lên, chỉ có quyền: ghi kho ảnh
  `thuantien`, đưa bản lên dịch vụ `thuantien-staging` (và chạy nó bằng tài khoản dịch vụ của staging). Không đọc được bí mật, không đụng production.
- **Chi phí:** GitHub Actions trong 2.000 phút miễn phí (đóng gói thêm khoảng 2–3 phút mỗi lần); Artifact Registry đặt luật dọn giữ 10 bản gần nhất (dưới 0,5 GB miễn phí); Workload Identity
  Federation miễn phí.
- **Lưu ý:** GitHub chỉ nhận cách chạy mới khi file cấu hình nằm trên main. Main hiện chưa có; tới lúc
  release 0.2.0 (bán hàng) thì có. Trước đó tôi vẫn đưa lên staging bằng tay như hiện nay.
- **Không làm lúc này:** tự lên production khi gắn tag (production chưa có, làm ở bước 2–3).

## Làm theo bước

1. **Ngay** (trong lúc làm xe, nhân viên, khách hàng, công nợ): Dockerfile; staging (Cloud Run, bucket
   ảnh, bí mật, tài khoản dịch vụ); ngân sách và báo động; test trên GitHub.
2. **Trước ngày dùng thật**: production; sao lưu hằng ngày; diễn tập khôi phục; tài khoản thật; nhập danh
   mục thật; hướng dẫn 1 trang (yêu cầu mục 9 "Triển khai và đào tạo").
3. **Sau**: GitHub tự đưa lên staging (đổi 22/12/2026: khi merge vào main, xem mục 12), và lên production
   khi gắn tag release.

## Anh Dũng đã chốt

- Cloud Run + Neon ở Singapore (13/12/2026); ảnh cách A; chưa cần tên miền riêng; dùng thật sau khi xong
  xe, nhân viên, khách hàng, công nợ (21/12/2026).

## Để người làm tự quyết

Tên cụ thể của bucket, bí mật, tài khoản dịch vụ; ảnh chạy cụ thể trong Dockerfile; giờ chạy sao lưu
chính xác; luật dọn Artifact Registry.

## Cần kiểm lại khi làm

- Giá và phần miễn phí hiện tại của từng dịch vụ; giờ chạy miễn phí và thời gian giữ lịch sử của gói Neon.
- Cloud Run đặt địa chỉ khách ở đâu trong `X-Forwarded-For` (app hiện lấy giá trị cuối khi
  `TRUST_PROXY=1`, xem .env.example): sai thì mọi máy chung một địa chỉ, khóa sai mật khẩu bị dùng chung.
- Đổi tên file (`os.Rename`) và ghi file tạm trong thư mục gắn bucket hoạt động đúng với kho ảnh.
- Bản PostgreSQL của Neon để chọn đúng bản `pg_dump`.
