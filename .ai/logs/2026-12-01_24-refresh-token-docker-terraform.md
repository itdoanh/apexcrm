# NHẬT KÝ PHIÊN 24: REFRESH TOKEN XOAY VÒNG, DOCKER IMAGE VÀ TERRAFORM/K8S

- Ngày: 2026-12-01
- Trạng thái: Hoàn tất
- Phạm vi: `services/iam`, `services/gateway-bff`, `web/`, `infra/docker/`, `infra/terraform/`

## 1. Yêu cầu của người dùng

### Lượt 1 — "tạm thời bỏ qua phần test lưu lượng và code hoàn thiện hệ thống trước"

**Ý nghĩa đã hiểu:**
1. Tạm dừng hạng mục "test lưu lượng" (kiểm thử tải, đo lưu lượng thật).
2. Tập trung hoàn thiện phần code còn thiếu của Giai đoạn 1 trước.
3. Không báo cáo "xong" nếu chưa kiểm chứng thật.

**Việc phát sinh:** Xác định các hạng mục còn lại của Giai đoạn 1 trong skill 12 mục 8. Trong đó có 3 hạng mục code thật:
- Refresh token xoay vòng (`yeucau.md` §5.4) — chưa có, chỉ làm mới phiên trong Valkey.
- Đóng gói Docker image — chưa build được vì Docker daemon treo.
- Terraform / K8s manifests — Q6.4 đã chốt Terraform nhưng chưa viết.

### Lượt 2 — "tiếp"

**Ý nghĩa đã hiểu:** Tiếp tục các hạng mục còn dang dở của lượt 1.

**Việc phát sinh:** Docker build bị treo >20 phút, daemon trả `500`. Cần tìm cách build khác.

## 2. Cách hiểu và quyết định

### 2.1 Refresh token — vì sao chọn cookie `HttpOnly` + hash SHA-256

Yêu cầu `yeucau.md` §5.4 nói rõ: refresh token xoay vòng, gắn `device_id`, lưu `HttpOnly Secure SameSite Cookie` trên Web.

- **Lưu hash SHA-256 thay vì secret thô.** Nếu bảng `refresh_tokens` bị lộ (SQL injection, sao lưu rò), kẻ tấn công có hash chứ không có token dùng được. Đánh đổi: mỗi lần xác minh phải hash token nhận về rồi tra.
- **Cookie `HttpOnly` thay vì trả token cho JS.** Nếu trả trong body JSON, XSS là lộ token. `HttpOnly` khiến JS không đọc được.
- **Tiền tố `__Host-`.** Chuẩn trình duyệt: cookie phải có `Secure`, `Path=/`, đúng domain ⇒ không bị rò qua đường dẫn con hay cổng trung gian không TLS.

### 2.2 Phát hiện trình lại (reuse detection) — vì sao phải có

Nếu refresh token bị sao chép, kẻ tấn công và chủ nhân sẽ dùng chung token. Khi token đã dùng lại lần hai ⇒ chắc chắn có bản sao. Hành động đúng là **thu hồi toàn bộ họ phiên** (`family_id`), buộc cả hai bên đăng nhập lại. Chỉ thu hồi token hiện tại thì kẻ tấn công vẫn giữ được phiên.

### 2.3 Chống xoay vòng refresh token ở frontend — vì sao cần 3 lớp

Đây là lỗi dễ bỏ sót nhất. Nhiều request song song (React Query, bảng dữ liệu) cùng trả 401 cùng lúc:

1. Cả hai request gọi `POST /session/refresh` với **cùng cookie cũ**.
2. Request thứ nhất thành công, xoay vòng cookie.
3. Request thứ hai dùng cookie cũ ⇒ backend phát hiện trình lại ⇒ **thu hồi cả họ phiên**.
4. Kết quả: người dùng bị đăng xuất oan, dù họ không làm gì sai.

Ba lớp phòng vệ:
- Lớp 1: `refreshOnce()` dùng chung một promise ⇒ các request cùng lúc chỉ xoay vòng 1 lần.
- Lớp 2: so sánh token trước/sau khi nhận 401. Nếu token đã đổi (request khác vừa refresh xong) ⇒ thử lại ngay với token mới, **không** gọi refresh.
- Lớp 3: `refreshOnce` chỉ xoay vòng một lần, không lặp.

### 2.4 Cookie `Secure` trên môi trường dev — vì sao phải có biến cấu hình

Trình duyệt **bỏ qua** cookie `Secure` trên kết nối không mã hoá. Nếu giữ `Secure` ở môi trường dev chạy HTTP thuần ⇒ refresh token không bao giờ được gửi lại ⇒ phiên hết hạn sau 15 phút và người dùng phải đăng nhập lại liên tục.

Mặc định vẫn là `__Host-apex_refresh` + `Secure` (an toàn). Môi trường dev đặt `IAM_REFRESH_COOKIE_NAME=apex_refresh` + `IAM_REFRESH_COOKIE_INSECURE=true`. Môi trường thật **không** được đặt hai biến này.

### 2.5 Docker build — vì sao đổi sang build binary ngoài container

`docker build` với stage `FROM golang:alpine` phải tải toàn bộ module Go và biên dịch trong WSL2. Trên máy dev Windows:
- Lần đầu: >20 phút, không có output.
- Hai lần: daemon trả `rpc error: code = Unavailable desc = error reading from server: EOF` và phải restart Docker Desktop.

Phương án bị loại:
- *Tăng bộ nhớ Docker Desktop*: vẫn phải biên dịch trong WSL2, vẫn chậm.
- *Dùng image build sẵn từ registry*: không có registry nội bộ, và bản image cũ không khớp code vừa sửa.
- *Mount source vào container rồi build*: cùng bản chất, vẫn chậm.

Phương án chọn: **biên dịch bằng toolchain Go đã cài trên Windows** (cross-compile `GOOS=linux`, ~30 giây), sau đó đóng gói binary vào image qua Dockerfile riêng (`Dockerfile.rl`) chỉ có một lệnh `COPY`. Kết quả: build image **60 giây** thay vì treo 20+ phút. Lợi ích phụ: image không cần tầng build nên cache không bị vô hiệu mỗi lần sửa một dòng mã.

### 2.6 Terraform — vì sao chọn module + bảng cấu hình

4 dịch vụ Go có cùng cấu trúc (Deployment + Service + PodDisruptionBudget) khác nhau ở cổng, số bản sao, biến môi trường, secret, giới hạn tài nguyên. Viết lặp 4 lần dễ lệch ⇒ tách module `service`, bảng cấu hình nằm trong `versions.tf`.

Bí mật: Terraform **không** chứa giá trị. Nó chỉ tham chiếu tên Secret qua `secretKeyRef`. Giá trị thật do `scripts/tao-secret.sh` đọc từ biến môi trường rồi `kubectl apply`. Trên môi trường thật thay bằng External Secrets Operator.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Frontend: interceptor 401 → refresh → retry, `X-Device-Id`, `credentials: include` | ✅ |
| 2 | Frontend: test cho interceptor | ✅ |
| 3 | Backend IAM: cấu hình cookie refresh (`IAM_REFRESH_COOKIE_NAME`, `IAM_REFRESH_COOKIE_INSECURE`) | ✅ |
| 4 | Backend IAM: test cho config cookie | ✅ |
| 5 | Docker: script build binary ngoài container + `Dockerfile.rl` | ✅ |
| 6 | Docker: build 4 image Go, kiểm chứng chạy thật | ✅ |
| 7 | Terraform: namespace, module service, 4 dịch vụ, Web App, Ingress, NetworkPolicy | ✅ |
| 8 | Terraform: script tạo Secret, README | ✅ |
| 9 | Cập nhật skill 12 + nhật ký phiên | ✅ |

## 4. Nhật ký thực hiện

### Bước 1 — 12:51 — Sửa `web/src/features/auth/api.ts`

**Suy nghĩ kỹ thuật:** `refreshSession` gọi `apiFetch("/session/refresh")`. Nhưng `apiFetch` (sau khi thêm interceptor) sẽ tự gọi refresh khi gặp 401 ⇒ vòng lặp vô hạn.

**Sửa:** làm `refreshSession` dùng chung `refreshOnce()` của client thay vì nhân bản logic.

### Bước 2 — 13:00 — Sửa `web/src/shared/api/client.ts`

**Thêm:**
- `getDeviceId()`: sinh UUID một lần, lưu `localStorage` (không phải `sessionStorage` — refresh token gắn thiết bị nên phải còn sau khi đóng tab).
- `X-Device-Id` header trên mọi request.
- `credentials: "include"` để browser gửi cookie `HttpOnly`.
- `refreshAccessToken()`: POST `/session/refresh`, lưu access token mới, `clearToken()` nếu thất bại.
- `refreshOnce()`: chia sẻ một promise giữa các request song song.
- `apiFetchWithRetry(path, init, allowRefresh)`: thử lại một lần sau khi refresh.

**Suy nghĩ kỹ thuật — vòng lặp vô hạn:** `apiFetch` → 401 → `refreshOnce` → `POST /session/refresh` → 401 → `apiFetch` lại → … Ngăn bằng cờ `allowRefresh`: lần gọi lại sau khi refresh đã thành công thì truyền `allowRefresh = false`.

**Suy nghĩ kỹ thuật — so sánh token:** thêm điều kiện `if (getToken() !== token) { retry }` trước khi gọi `refreshOnce`. Nếu token đã đổi (request khác vừa refresh xong) thì thử lại ngay với token mới. Đây là lớp phòng vệ quan trọng nhất chống reuse detection.

### Bước 3 — 13:05 — Viết `web/src/shared/api/client.test.ts`

**Suy nghĩ kỹ thuật:** mock backend trong test phải mô phỏng **xoay vòng refresh token** thật, không chỉ trả status. Nếu chỉ trả 401 rồi 200 thì test không bắt được lỗi reuse detection.

**Lần viết đầu (sai):** dùng hàng đợi phản hồi tuần tự cho mọi URL.
**Lỗi:** test "nhieu yeu cau cung tra 401" thất bại — hàng đợi chung bị lệch vì hai request song song không xác định thứ tự.
**Sửa:** mock theo đường dẫn (`/session/refresh` vs `/khac`), mỗi đường dẫn một hàng đợi riêng.

**Lần viết thứ hai (sai):** mock đọc `init.headers` ép kiểu `Headers`, nhưng `refreshAccessToken` truyền object thườn.
**Lỗi:** `headers.get is not a function`.
**Sửa:** thêm helper `headerOf(init, name)` xử lý cả `Headers` lẫn object thường.

**Lần viết thứ ba (sai):** mock trả 401 cho lần refresh thứ hai để mô phỏng reuse — nhưng lớp phòng vệ đã chặn, nên test thất bại.
**Phân tích:** đây là bằng chứng lớp phòng vệ hoạt động, nhưng cách viết test sai — phải khẳng định "chỉ 1 lần refresh" thay vì "lần 2 phải 401".
**Sửa:** mock bám theo trạng thái thật (biến `validAccessToken`, `refreshCalls`), và khẳng định `refreshCalls === 1`.

**Lệnh:** `npx vitest run src/shared/api/client.test.ts`
**Kết quả:** 7/7 pass.

**Lỗi typecheck:** `src/shared/api/client.test.ts(167,18): error TS2532: Object is possibly 'undefined'.`
**Sửa:** dùng `mock.mock.calls[0]?.[1]` và `init?.credentials`.

**Lệnh:** `npm run typecheck` → sạch. `npm test -- --run` → 4 file, 26 test pass.

### Bước 4 — 13:20 — Backend IAM: cấu hình cookie refresh

**Suy nghĩ kỹ thuật:** comment trong `session.go` đã hứa "đổi tên cookie qua `IAM_REFRESH_COOKIE_NAME`" nhưng code chưa hiện thực. Comment nói một đằng, code làm nơi khác là lệch — phải hiện thực hoá.

**Sửa:**
- `config.go`: thêm `RefreshCookieName`, `RefreshCookieSecure`.
- `devauth.go`: thêm `EnvInsecureCookie` + `InsecureCookie(lookup)` — hàm đọc biến môi trường phải nằm trong package chuyên trách, không nhét vào `config`.
- `handler.go`: thêm field `refreshCookieName`, `refreshCookieSecure`; `NewHandlerWithSession` nhận thêm 2 tham số.
- `session.go`: `setRefreshCookie`, `clearRefreshCookie`, `readRefreshToken` dùng `h.refreshCookieName`.
- `main.go`: truyền `cfg.RefreshCookieName`, `cfg.RefreshCookieSecure`.

**Lệnh:** `go build ./...` → thành công. `go vet ./...` → sạch. `go test ./...` → tất cả ok (httpapi mất 103s vì test tích hợp cần PostgreSQL thật).

**Thêm test** `config_test.go`: 3 test (mặc định, insecure chỉ khi được bật, tên rỗng dùng mặc định).

**Lệnh:** `go test ./internal/platform/config/...` → ok.

### Bước 5 — 13:35 — Docker build bị treo (lần 1)

**Lệnh:** `docker build -f infra/docker/iam/Dockerfile -t apex-iam:local .`
**Kết quả:** chạy 431 giây rồi lỗi `failed to receive status: rpc error: code = Unavailable desc = error reading from server: EOF` tại bước `RUN go build`.

**Lần 2:** build lại → chạy >20 phút, vẫn treo ở bước `go build`.

**Chẩn đoán:** Docker daemon bị treo vì biên dịch Go trong WSL2 với 2GB RAM. `docker info` sau đó trả `500 Internal Server Error` cho mọi lệnh.

**Khắc phục tạm:** dừng process build, restart Docker Desktop (`Stop-Process` rồi `Start-Process "Docker Desktop.exe"`). Daemon hồi phục, báo phiên bản 29.9.2.

**Kết luận:** không thể build bằng Dockerfile chuẩn trên máy này → chuyển sang phương án 2.5.

### Bước 6 — 13:45 — Thử cross-compile trực tiếp (sai 2 lần)

**Lần 1 (sai):** `$env:GOOS=linux; $env:GOARCH=amd64; go build ...`
**Lỗi:** PowerShell hiểu `linux` và `amd64` là lệnh — vì `=` trong `$env:X=Y` cần dấu cách, không phải `=`.
**Sửa:** dùng `cmd /c "set CGO_ENABLED=0 && set GOOS=linux && ..."`.

**Lần 2 (sai):** `cmd /c "set GOOS=linux && set GOARCH=amd64 && ..."`
**Lỗi:** `go: unsupported GOOS/GOARCH pair linux /amd64` — dấu cách cuối chuỗi bị `cmd` ăn vào giá trị biến.
**Kết luận:** truyền `GOOS`/`GOARCH` qua biến môi trường trong PowerShell, đặt trong script `.ps1` thay vì dòng lệnh.

### Bước 7 — 13:55 — Viết `scripts/build-image.ps1` + `Dockerfile.rl`

**Suy nghĩ kỹ thuật:** đặt binary vào `infra/docker/<tên>/bin/` để build context chỉ gồm thư mục service (nhỏ gọn) và đường dẫn `BINARY` luôn tương đối với context.

**Sửa lần 1 (sai):** script ban đầu truyền absolute path làm `--build-arg BINARY`. Docker yêu cầu đường dẫn trong context → lỗi.
**Sửa:** build binary vào thư mục `bin/` của service, truyền `BINARY=bin/<tên>`.

**Sửa lần 2:** thêm `Dockerfile.rl` cho `gateway-bff`, `leads`, `notify` (ban đầu chỉ có `iam`).
**Lỗi:** `failed to read dockerfile: open Dockerfile.rl: no such file or directory`.
**Sửa:** tạo 3 file `Dockerfile.rl` còn lại theo đúng tên binary trong Dockerfile gốc (`gateway-bff`, `leads-server`, `notify-server`).

**Lệnh:** `powershell -ExecutionPolicy Bypass -File scripts\build-image.ps1 -Service iam`
**Kết quả:** build thành công trong **60 giây** (thay vì treo 20+ phút). Image `apex-iam:local`, 48.3MB.

**Lệnh:** lặp cho `gateway-bff`, `leads`, `notify` → cả 3 thành công.
**Kết quả:** `apex-gateway-bff:local` 31.3MB, `apex-leads:local` 41.6MB, `apex-notify:local` 42.9MB.

### Bước 8 — 14:10 — Kiểm chứng image IAM thật

**Lệnh:** `docker run --rm --entrypoint /iam-server apex-iam:local -healthcheck`
**Kết quả:** `thiếu biến môi trường IAM_DATABASE_URL` — binary chạy, config chặn đúng.

**Lệnh:** thêm đủ biến → lỗi `hostname resolving error: lookup postgres ... no such host` — đúng, container chưa ở network nào.

**Lệnh:** `docker run -d --network apexcrm-fintech-dev_default ...`
**Kết quả log:**
```
migration đã áp dụng xong
Kafka đã sẵn sàng  brokers=kafka:19092
Valkey đã sẵn sàng  addr=valkey:6379 db=0
đã đồng bộ token_version lên Valkey  written=2 failed=0
IAM lắng nghe  addr=127.0.0.1:8081
```

**Vấn đề:** bind `127.0.0.1` — container khác không gọi được.
**Sửa:** thêm `IAM_HTTP_ADDR=0.0.0.0:8081`.

**Lệnh:** `docker run --rm --network ... curlimages/curl:latest http://apex-iam-check:8081/healthz`
**Kết quả:** `HTTP=200` ✓

**Lưu ý:** host Windows không route được vào network Docker Linux (`Invoke-WebRequest` timeout tới `172.20.0.9`). Phải kiểm tra từ container trong cùng network.

### Bước 9 — 14:20 — Kiểm chứng luồng refresh token trên image

**Lỗi 1:** `docker run ... -d '{"email":"ceo@apexfintech.vn"}'` → `400 nội dung JSON không hợp lệ`.
**Nguyên nhân:** PowerShell ăn dấu nháy kép trong chuỗi truyền cho `docker run`.
**Thử:** `--data-binary "@/dev/stdin"` → `thiếu nội dung yêu cầu`.
**Thử:** ghi file `.run/check/login.json` rồi `--data-binary "@/work/login.json"` → vẫn 400.
**Nguyên nhân thật:** PowerShell 5.1 `Set-Content -Encoding UTF8` ghi **BOM** vào file ⇒ `json.Decoder` từ chối.
**Sửa:** `[System.IO.File]::WriteAllText($path, $json, (New-Object System.Text.UTF8Encoding $false))`.

**Sau khi sửa:** response 200 với `access_token` hợp lệ cho `ceo@apex.test`.

**Kiểm chứng cookie:**
```
Set-Cookie: apex_refresh=fhKog2-L-xwSHfi2WJbJhRGwxjDWne6M-mPI5zV2jJQ; Path=/; Max-Age=604800; HttpOnly; SameSite=Strict
```
Đúng chuẩn: `HttpOnly`, `SameSite=Strict`, `Path=/`, không có `Secure` (dev HTTP — đúng cấu hình).

**Viết script kiểm chứng** `.run/check/refresh-check.sh` (5 bước):
```
--- 1. Dang nhap (nhan cookie refresh) ---
refresh token lan 1: wvfRduXtZ9JH...
--- 2. Xoay vong: POST /api/v1/session/refresh ---
refresh token lan 2: L-OlSHYqfHKo...
access token moi: "access_token":"eyJhbGciOiJIUzI1NiIsInR5...
OK: refresh token da doi (xoay vong thanh cong)
--- 3. Phat hien trinh lai: dung lai token cu (lan 1) ---
HTTP status: 401
phan hoi: {... "detail":"refresh token bi dùng lại, đã thu hồi phiên: refresh token khong hop le"}
OK: trinh lai bi tu choi (401)
--- 4. Ca ho phien bi thu hoi: token moi (lan 2) cung khong dung duoc ---
HTTP status: 401
OK: ca ho phien da bi thu hoi
--- 5. Sai device_id: token cua thiet bi A khong dung duoc tren thiet bi B ---
HTTP status: 401

TAT CA KIEM CHUNG REFRESH TOKEN PASS
```

### Bước 10 — 14:30 — Viết hạ tầng Terraform

**Tạo:** `infra/terraform/versions.tf`, `namespace.tf`, `services.tf`, `web.tf`, `ingress.tf`, `network-policy.tf`, `outputs.tf`, `modules/service/{main.tf,variables.tf}`, `scripts/tao-secret.sh`, `README.md`.

**Suy nghĩ kỹ thuật — NetworkPolicy:** mô hình luồng thật là ingress-nginx → Gateway/BFF → (IAM, Leads, Notify). Đặc biệt quan trọng: **Web App không được gọi thẳng IAM/Lead/Notify**. Nếu không chặn, một XSS trong bundle tĩnh của Web App gọi thẳng service nghiệp vụ là bypass hoàn toàn Gateway (mất giới hạn tần suất, mất kiểm tra `token_version`, mất tách cổng).

**Suy nghĩ kỹ thuật — probe:** `startup_probe` có `failure_threshold = 30`, `period_seconds = 2` ⇒ 60 giây cho service chờ PostgreSQL/Kafka và chạy migration. `readiness_probe`/`liveness_probe` chỉ bắt đầu sau khi startup thành công — nếu không, service đang chạy migration sẽ bị liveness giết.

**Suy nghĩ kỹ thuật — cookie trong Terraform:** đặt `IAM_REFRESH_COOKIE_NAME = "__Host-apex_refresh"` và `IAM_REFRESH_COOKIE_INSECURE = "false"` (mặc định an toàn) — khác với compose dev dùng HTTP.

**Suy nghĩ kỹ thuật — `read_only_root_filesystem`:** IAM cần ghi file tạm khi chạy migration ⇒ module có biến `writable_tmp` cấp `emptyDir` gắn vào `/tmp`. Các service còn lại không cần.

### Bước 11 — 14:40 — Cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Sửa mục 1.2: bỏ Terraform/K8s khỏi danh sách "chưa có".
- Thêm mục 2.2.2 (mới): refresh token xoay vòng — mã nguồn, nguyên tắc bảo mật, 2 lỗi đã sửa, cấu hình, frontend.
- Thêm mục 4.5 (mới): Terraform + Kubernetes.
- Sửa mục 4.2: ghi nhận image đã build + cảnh báo build Go trong container chậm.
- Sửa mục 7: mục 1 (đã build image), mục 5 (đã xử lý), thêm mục 19 (refresh token), mục 20 (cookie `Secure` trên HTTP).
- Sửa mục 8: việc còn lại cập nhật.
- Thêm dòng lịch sử phiên 24 ở mục 9.

### Bước 12 — 14:45 — Viết `infra/docker/README.md`, `.gitignore`, dọn dẹp

- `infra/docker/README.md`: nguyên tắc đóng gói, lệnh build, xử lý sự cố.
- `.gitignore`: thêm `infra/docker/*/bin/` và `services/*/bin/` (binary là sản phẩm build, không phải mã nguồn).
- Dọn container `apex-iam-check` và thư mục `.run/check/`.

## 5. Kiểm chứng

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Web typecheck | `npm run typecheck` | sạch, không lỗi |
| Web test | `npm test -- --run` | 4 file, 26 test pass (7 test mới cho interceptor) |
| IAM build | `go build ./...` | thành công |
| IAM vet | `go vet ./...` | không in ra gì |
| IAM test | `go test ./...` | tất cả ok (httpapi 103s — test tích hợp cần PostgreSQL thật) |
| IAM config test | `go test ./internal/platform/config/...` | ok (3 test mới) |
| Build image IAM | `scripts/build-image.ps1 -Service iam` | thành công, 60 giây, 48.3MB |
| Build image còn lại | `scripts/build-image.ps1 -Service {gateway-bff,leads,notify}` | thành công |
| Image IAM khởi động | `docker run ... apex-iam:local` | migration apply, Kafka/Valkey OK |
| Healthz qua network | `curl http://apex-iam-check:8081/healthz` từ container | HTTP 200 |
| Đăng nhập qua image | `POST /api/v1/auth/dev` | 200, access_token hợp lệ |
| Cookie refresh | header `Set-Cookie` | `HttpOnly; SameSite=Strict; Path=/` |
| Xoay vòng refresh | `POST /api/v1/session/refresh` | token đổi, access token mới |
| Phát hiện trình lại | dùng lại token cũ | 401 `PHIEN_KHONG_HOP_LE` |
| Thu hồi họ phiên | dùng token mới sau reuse | 401 |
| Sai device_id | token thiết bị A trên thiết bị B | 401 |

**Chưa kiểm chứng:**
- `terraform init` / `plan` / `apply` — máy dev chưa cài `terraform` CLI, chưa có cụm K8s.
- `terraform validate` — không chạy được vì thiếu CLI. Cấu trúc HCL đã rà soát bằng mắt: tham chiếu `local.labels` định nghĩa trong `versions.tf`, `local.services.<tên>` có đủ `.port`/`.replicas`/`.cpu`/`.memory`/`.environment`/`.secrets`, module nhận đúng tên biến.
- 4 image Rust (`pool`, `sla`, `audit`, `distribution`) — có sẵn từ lần build trước, không rebuild. `cargo` cross-compile sang Linux cần toolchain riêng, chưa làm trong phiên này.
- Image `web` — có sẵn từ lần build trước.

## 6. Việc còn lại và rủi ro

### Việc còn lại của Giai đoạn 1

1. **Grafana dashboard cho Gateway**: lưu lượng, độ trễ, tỷ lệ 401/403/429.
2. **Test tự động cho nhánh deactivate/reactivate** (đá văng phiên khi nghỉ việc).
3. **Kiểm chứng `terraform apply`** trên cụm K8s thật.
4. **Chạy hệ thống bằng Docker image** thay vì tiến trình native (image đã build xong).
5. **Test lưu lượng** — tạm dừng theo yêu cầu của người dùng.

### Rủi ro

| # | Rủi ro | Mức độ | Ghi chú |
|---|---|---|---|
| 1 | Terraform chưa được `validate`/`apply` | Trung bình | Không có `terraform` CLI trên máy dev. Cấu trúc HCL rà soát bằng mắt. Cần chạy `terraform validate` trước khi dùng thật |
| 2 | `NetworkPolicy` có thể chặn nhầm lưu lượng | Trung bình | Selector `kube-dns` và namespace `ingress-nginx` là giả định về tên. Trên cụm thật phải kiểm tra tên label thực tế |
| 3 | `Dockerfile.rl` không có tầng build | Thấp | Đây là đánh đổi có chủ đích cho máy dev. Pipeline CI nên dùng `Dockerfile` gốc (multi-stage) để có provenance đầy đủ |
| 4 | Cookie refresh token trên môi trường thật | Trung bình | Phải đảm bảo `IAM_REFRESH_COOKIE_INSECURE` **không** được đặt và `__Host-` + `Secure` được giữ. Nếu quên, phiên sẽ hết hạn sau 15 phút |
| 5 | Build Rust image không có script | Thấp | `scripts/build-image.ps1` mới hỗ trợ 4 service Go. 4 image Rust có sẵn từ lần build trước |

### Câu hỏi đang chờ người dùng trả lời

Không có. Tất cả 23 câu hỏi trong `docs/PENDING-QUESTIONS.md` đã chốt.

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Sửa mục 1.2: bỏ "Terraform (IaC)" và "Kubernetes manifests" khỏi danh sách phân hệ chưa có.
- Thêm mục 2.2.2 (mới): refresh token xoay vòng — mã nguồn, nguyên tắc bảo mật, 2 lỗi đã sửa trong quá trình làm, bảng cấu hình, frontend interceptor.
- Sửa mục 4.2: ghi nhận image `apex-iam:local` đã build + cảnh báo build Go trong container chậm trên Windows/WSL2.
- Thêm mục 4.5 (mới): Terraform + Kubernetes — cấu trúc thư mục, bảo mật đã cấu hình, ghi chú chưa chạy `apply`.
- Sửa mục 7: mục 1 (đã build image), mục 5 (đã xử lý), thêm mục 19 (refresh token xoay vòng), mục 20 (cookie `Secure` trên HTTP).
- Sửa mục 8: danh sách việc còn lại cập nhật.
- Thêm dòng lịch sử phiên 24 ở mục 9.
