# NHAT KY PHIEN 17: HA TANG TRIEN KHAI (DOCKERFILE, CI/CD) VA WEB FRONTEND

- Ngay: 2026-11-30
- Trang thai: Xong
- Pham vi: `infra/docker/`, `.github/workflows/`, `web/`, `services/*`, `crates/*`

## 1. Yeu cau cua nguoi dung

> "doc tat ca cac file lien quan, kiem tra, xac dinh trang thai hien tai va lam, code tiep cac phan trong pj."

## 2. Trang thai hien tai (da kiem chung)

### 2.1 Da co va chay that

| Phan | Trang thai |
|---|---|
| `services/iam` (Go) | 22 endpoint, migration 0001-0005, co manifest + directory lookup + feature flags |
| `services/leads` (Go) | 26 endpoint, migration 0001-0010, co audit outbox 2 tang |
| `services/notify` (Go) | 16 endpoint, gom 100% Go sau khi bo crate `apex-notify-rs` |
| `crates/apex-routing-rs` | SWRR + khoa/xuyen tang, consumer Kafka `crm.leads.ingested` |
| `crates/apex-pool-rs` | kho so zero-leakage + gRPC `PoolService`, Lua atomic claim |
| `crates/apex-sla-rs` | SLA worker, ZSET delay queue |
| `crates/apex-audit-rs` | doc thang outbox PostgreSQL -> ClickHouse, khong con Kafka hop |
| `crates/apex-domain-rs` | SWRR + policy dung chung |
| `infra/compose/docker-compose.yml` | postgres 17, valkey 8, kafka 3.9 KRaft, clickhouse 24.8 - chay that, healthy |
| `proto/apex/pool/v1/pool.proto` | hop dong gRPC cua kho so |

### 2.2 Chua co (theo `yeucau.md` §11.1 Giai doan 1)

| Phan | Theo tai lieu | Trang thai |
|---|---|---|
| Dockerfile cho 3 service Go + 5 crate Rust | `docs/06` §3.1 | **Chua co** - khong co file Dockerfile nao trong repo |
| CI/CD GitHub Actions | Q6.2 da chot GitHub Actions | **Chua co** - khong co `.github/` |
| Web App React 19 | `docs/07` §1, 8 man hinh | **Chua co** - khong co thu muc `web/` |
| Prometheus + Grafana | Q6.1 da chot | **Chua co** trong compose |
| K8s manifests | `docs/06` §3.1 | **Chua co** |
| Terraform | Q6.4 da chot | **Chua co**, va may khong cai terraform |
| `services/gateway-bff` (Envoy + Go) | `yeucau.md` §7.1 muc 1 | **Chua co** |
| `services/hr-ops` | `yeucau.md` §7.1 muc 10 | **Chua co** |

### 2.3 Tai lieu con lech

- `yeucau.md` §7.1 dong 8 va 9 van ghi kien truc cu (Go relay + Rust consumer qua Kafka cho Audit; Rust aggregator + Go hub cho Notification) - da sua trong phien 16 cho §4 va §5.1 nhung §7.1 chua sua.
- `docs/00` §3.1 van ghi "Audit Log Pipeline: Kafka -> ClickHouse".
- `docs/06` §3.1 liet ke ten container chua co Dockerfile tuong ung.

## 3. Ke hoach

Uu tien theo `yeucau.md` §11.1 va rui ro van hanh: **hạ tầng trien khai truoc** (khong co Dockerfile thi khong deploy duoc gi), **CI/CD truoc** (chong hoi quy), **frontend sau** (lon nhat, can mot luoi cam bien moi).

| Buoc | Noi dung | Trang thai |
|---|---|---|
| p1 | Sua `yeucau.md` §7.1 + `docs/00` cho khop kien truc hien tai | Cho |
| p2 | Dockerfile cho 3 service Go (multi-stage, distroless/scratch) | Cho |
| p3 | Dockerfile cho 5 crate Rust (multi-stage, debian slim) | Cho |
| p4 | `docker-compose.app.yml` - compose app + ha tang, chay that | Cho |
| p5 | GitHub Actions: lint + test Go, lint + test Rust, build image | Cho |
| p6 | Web frontend React 19 + Vite + TS + Tailwind v4 (shell + design tokens + 1 man hinh mau) | Cho |
| p7 | Prometheus + Grafana vao compose | Cho |
| p8 | Kiem chung toan bo | Cho |
| p9 | Nhat ky, commit, dong bo remote | Cho |

## 4. Quyet dinh ky thuat

### 4.1 Dockerfile

- Multi-stage: stage build, stage runtime.
- Go: `golang:1.26-alpine` build -> `gcr.io/distroless/static-debian12` runtime. Distroless khong co shell nen phai dung `scratch` cho truong hop khong can shell, nhung distroless co ca `/tmp` va CA certs nen an toan hon.
- Rust: `rust:1.98-slim-bookworm` build -> `debian:bookworm-slim` runtime. Cần `protoc` cho `tonic-prost-build`; crate `protoc-bin-vendored` da co san nen build khong can cai `protoc` he thong.
- Khong copy file `.env` vao image. Khong chay service khong phai root.
- Moi container co `HEALTHCHECK` goi `/healthz`.

### 4.2 CI/CD

- File `.github/workflows/ci.yml`.
- Job `go`: ma tran 3 service, `gofmt -l`, `go vet`, `golangci-lint`, `go test -race`.
- Job `rust`: `cargo fmt --check`, `cargo clippy -D warnings`, `cargo test`.
- Job `image`: build Docker image, khong push (push can secret, chi nen chay khi co).
- Job `secret`: `gitleaks` (da chot Q6.2 vay nhanh).
- Khong chay job test integration can Postgres/ClickHouse trong CI vi thiet bi self-hosted chua co; ghi ro dieu kien chay.

### 4.3 Frontend

- `web/` Vite + React 19 + TS + Tailwind v4 + TanStack Router + TanStack Query.
- 2 entry point: `admin` va `crm` (Strict Identity Separation).
- Giai doan dau: shell + design tokens + trang login mau + 1 man hinh mau dung token thật, khong hard-code.
- Khong dua secret vao frontend.

## 5. Nhat ky thuc hien

### 5.1 Sua tai lieu lech (buoc p1)

| File | Thay doi |
|---|---|
| `yeucau.md` §7.1 dong 8 | Audit Log Pipeline: `Go (Outbox Relay) + Rust (Batch Consumer)` va `PostgreSQL → Kafka → ClickHouse` → `Rust (apex-audit-rs)` va `PostgreSQL Outbox → ClickHouse` (doc thang, khong qua Kafka) |
| `yeucau.md` §7.1 dong 9 | Notification Center: `Rust (Fan-out & Aggregator) + Go (WS Hub)` → `Go (services/notify)` (100% Go) |
| `yeucau.md` §7.1 dong 4 | Cam ket do tre: `< 0.5ms/lead` → phan tinh SWRR `< 0.1ms`, tong ghi lead end-to-end `< 10ms` (bao gồm WAL fsync) |
| `docs/00` §1.2 | `Kafka → ClickHouse` → `PostgreSQL Outbox → ClickHouse` |
| `docs/00` §3.1 | `Audit Log Pipeline: Kafka → ClickHouse` → `PostgreSQL Outbox → ClickHouse` |
| `docs/06` §3.1 | them bang mo ta vi tri Dockerfile, image base, va co che 2 file compose |

### 5.2 Dockerfile (buoc p2, p3)

Tao 8 file trong `infra/docker/`:

| Thu muc | Image base build | Runtime | Ket qua build |
|---|---|---|---|
| `iam/` | `golang:1.27.4-alpine` | `gcr.io/distroless/static-debian12:nonroot` | **Xong** (`apex-iam:local`, 38.5 MB) |
| `leads/` | `golang:1.27.4-alpine` | `gcr.io/distroless/static-debian12:nonroot` | **Xong** (`apex-leads:local`, 30.2 MB) |
| `notify/` | `golang:1.27.4-alpine` | `gcr.io/distroless/static-debian12:nonroot` | **Xong** (`apex-notify:local`, 29.4 MB) |
| `distribution/` | `rust:1.98-slim-bookworm` | `debian:bookworm-slim` | **Xong** (`apex-distribution:local`, 136 MB) |
| `pool/` | `rust:1.98-slim-bookworm` | `debian:bookworm-slim` | **Xong** (`apex-pool:local`, 138 MB) |
| `sla/` | `rust:1.98-slim-bookworm` | `debian:bookworm-slim` | **Xong** (`apex-sla:local`, 138 MB) |
| `audit/` | `rust:1.98-slim-bookworm` | `debian:bookworm-slim` | **Xong** (`apex-audit:local`, 135 MB) |
| `web/` | `node:24-alpine` | `nginxinc/nginx-unprivileged:1.27-alpine` | **Xong** (`apex-web:local`, 78.9 MB) |

Da xac nhan tag image ton tai bang `docker manifest inspect` truoc khi dung.

#### Loi da phat hien va sua trong qua trinh build

| Loi | Nguyen nhan | Sua |
|---|---|---|
| `protoc failed: Could not make proto path relative` khi build image `pool` | `build.rs` cua `apex-pool-rs` tro toi `../../proto/apex/pool/v1/pool.proto`, nhung Docker context chi copy `crates/` | Them `COPY proto/ /src/proto/` vao `infra/docker/pool/Dockerfile` |
| `unable to find group nobody` khi khoi dong container Rust | `debian:bookworm-slim` co user `nobody` nhung group la `nogroup`, khong phai `nobody` | Doi `USER nobody:nobody` -> `USER nobody:nogroup` o ca 4 Dockerfile Rust |
| Nginx `[emerg] host not found in upstream "gateway-bff"` | `proxy_pass` voi ten may co dinh duoc phan giai luc Nginx khoi dong; container `gateway-bff` chua ton tai | Dung `set $gateway ...` + `resolver 127.0.0.11` de phan giai DNS luc runtime |
| Nginx khong khoi dong duoc voi `USER nginx` | Ban `nginx` chuan can root de bind port duoi 1024 va ghi pid file | Chuyen sang `nginxinc/nginx-unprivileged:1.27-alpine` (port 8080, khong can root) |
| `COPY --from=build .../target/release/apex-audit` khong tim thay file | Cache mount `target` khong nam trong layer image | Copy binary ra `/out` trong cung lenh `RUN` voi cache mount |

#### Ghi chu ve hieu nang build

May dev chi co **4 core / 8 GB RAM**, Docker chi duoc cap **2 GB**. Bien dich Rust
(`sqlx`, `tokio`, `clickhouse`) can vuot qua gioi han này nen:

- Dung `cargo build -j 2` trong Dockerfile de tranh build bi swap.
- Dung BuildKit cache mount cho `/usr/local/cargo/registry` va `target` nen chi
  phu thuoc moi bi bien dich lai. Build lai image thu 2 chi mat **10 giay**.
- KHONG chay nhieu lenh `docker` cung luc: khi chay song song, engine tra 500
  lien tuc va phai khoi dong lai Docker Desktop.


### 5.3 CI/CD (buoc p5)

Tao `.github/workflows/ci.yml` voi 5 job: `go` (ma tran 3 service: gofmt, vet,
build, test -race), `rust` (fmt, clippy -D warnings, test), `secret` (gitleaks),
`web` (typecheck, test, build), `image` (build 8 Docker image, khong push).

### 5.4 Web Frontend (buoc p6)

Tao thu muc `web/` theo FSD (docs/07 §1.2):

```
web/
├── index.crm.html           # entry CRM Portal
├── index.admin.html         # entry System Admin Portal
├── package.json
├── tsconfig.json
├── vite.config.ts
├── vitest.config.ts
└── src/
    ├── app/
    │   ├── main.crm.tsx
    │   ├── main.admin.tsx
    │   ├── router.ts
    │   ├── router.admin.ts
    │   └── styles/tokens.css
    ├── entities/manifest/{types.ts,api.ts,types.test.ts}
    ├── features/auth/{api.ts,store.ts}
    ├── pages/crm/{LoginPage,UnauthorizedPage}.tsx
    ├── pages/crm/DashboardPage.tsx
    ├── pages/admin/{LoginPage,AdminHomePage,UnauthorizedPage}.tsx
    ├── shared/api/client.ts
    ├── shared/config/{density.ts,density.test.ts}
    └── widgets/app-shell/{AppShell,Sidebar,Topbar}.tsx
```

Diem quan trong:
- 2 bundle tach biet (`crm` va `admin`), dung accent Cobalt vs Violet, khong
  dung chung token `primary` (docs/07 §2.1).
- `ui_capability_manifest` la nguon su that cho quyen. Ham `can()` va
  `isFeatureEnabled()` khong bao gio tra true khi manifest rong.
- Token dung cho so lieu tai chinh dung `tabular-nums` (docs/07 §2.2).
- Khong co secret nao trong frontend. `VITE_GOOGLE_CLIENT_ID` la client ID
  cong khai, `VITE_API_BASE_URL` la goc API.
- Icon Chat duoc giu cho Giai doan 3, chi hien khi co tinh nang
  `INTERNAL_MESSAGING` bat (yeucau.md §9.2).

### 5.5 Ha tang (buoc p4, p7)

- `infra/compose/docker-compose.app.yml`: 7 dich vu + web.
- `infra/compose/.env.example`: them bien cho database rieng theo service,
  khoa chung IAM_JWT_SECRET, khoa ma hoa PII, che do che SĐT, cong web.
- `.dockerignore`: loai context build, cam secret vao image.

### 5.7 Quan sat: Prometheus + Grafana (buoc p7, quyet dinh Q6.1)

#### Service Go: bo sung so do Prometheus

Tao `internal/platform/metrics/metrics.go` cho ca 3 service Go. Moi service
co registry Prometheus rieng (khong dung registry mac dinh) de tranh truong hop
dang ky trung ten khi test chay nhieu process.

Chi so phuc vu muc tieu SLA (`yeucau.md` §11.2):

| Chi so | Nhat ky | Y nghia |
|---|---|---|
| `apex_<svc>_http_requests_total` | `method`, `path`, `status` | Luong request, ty le loi |
| `apex_<svc>_http_request_duration_seconds` | `method`, `path` | Do tre; bucket bo sung cho nguong SLA 5ms/10ms/50ms/100ms/500ms/1s/5s |
| `apex_<svc>_http_requests_in_flight` | - | So request dang xu ly |
| `apex_leads_outbox_pending` | - | So dong outbox chua phat |
| `apex_leads_outbox_published_total` | - | So dong outbox da phat |
| `apex_leads_outbox_failed_total` | - | So dong outbox that bai |
| `apex_notify_websocket_connections` | - | So ket noi WebSocket dang mo |
| `apex_notify_notifications_sent_total` | - | So thong bao da gui |
| `apex_notify_digest_rounds_total` | - | So vong gom tin da chay |
| `apex_iam_login_total` | `result` | So lan dang nhap theo ket qua |

Diem quan trong:
- Duong dan duoc **chuan hoa** (`normalizePath`): UUID trong duong dan gom ve
  `{id}` de so do khong phan manh theo gia tri tham so.
- `/metrics` **khong xac thuc** (chi scrape noi bo moi duoc truy cap).
- Khong thu thap gi ca nhan (khong ten, email, so dien thoai, ma nhan dien).

#### Hạ tầng quan sát

| File | Vai tro |
|---|---|
| `infra/compose/docker-compose.observability.yml` | Prometheus + Grafana + valkey-exporter |
| `infra/monitoring/prometheus/prometheus.yml` | 6 job scrape: 3 service Go, Valkey (qua exporter), ClickHouse, Prometheus |
| `infra/monitoring/grafana/provisioning/datasources/prometheus.yml` | Tu dong nap datasource |
| `infra/monitoring/grafana/provisioning/dashboards/apex.yml` | Tu dong nap dashboard |
| `infra/monitoring/grafana/dashboards/apex-overview.json` | Dashboard "Apex CRM - Tong quan", 8 panel |
| `infra/init/clickhouse/config.d/prometheus.xml` | Bat endpoint `/metrics` cua ClickHouse tren cong 9363 |

### 5.8 Loai bo file config.d cua ClickHouse

Bai duong `config.d` cho ClickHouse bi chay sai: ClickHouse chi doc phan tu
`<prometheus>` dau tien trong cau hinh hieu hop, nen file trong `config.d/` bi
merge vao phan tu dang comment o `config.xml` va khong duoc su dung.

Khoi `config.d` cuoi cung giong het phan tu mac dinh:

```xml
<clickhouse>
    <listen_host>0.0.0.0</listen_host>
    <prometheus>
        <endpoint>/metrics</endpoint>
        <port>9363</port>
        <metrics>true</metrics>
        <events>true</events>
        <asynchronous_metrics>true</asynchronous_metrics>
    </prometheus>
</clickhouse>
```

`<listen_host>0.0.0.0</listen_host>` rat quan trong: mac dinh ClickHouse chi
lang nghe loopback, nen container khac khong scrape duoc.

### 5.9 Sua code Go

`services/iam` co 8 file chua dung chuan gofmt (do phien WIP truoc day de lai).
Da chay `gofmt -w .` trong `services/iam`. `gofmt -l` bay gio rong o ca 3 service.

Them `internal/platform/metrics/metrics.go` vao 3 service Go, them
`GET /metrics` vao router, ghi so do trong middleware. `go.mod` them
`github.com/prometheus/client_golang v1.23.2`.

## 6. Kiem chung

| Kiem chung ma nguon | Lenh | Ket qua |
|---|---|---|
| gofmt | `gofmt -l .` trong 3 service | **Rong** |
| go vet | `go vet ./...` trong 3 service | **Khong loi** |
| go test -race | `go test -race ./...` trong 3 service | **Tat ca PASS** (iam 4 pkg, leads 3 pkg, notify 4 pkg) |
| cargo fmt | `cargo fmt --all -- --check` | **Exit 0** |
| cargo clippy | `cargo clippy --workspace --all-targets` | **Khong warning** |
| cargo test | `cargo test --workspace --locked` | **PASS**, 135 test, 0 fail |
| npm audit | `npm audit` trong `web/` | **0 vulnerabilities** |
| typecheck | `npm run typecheck` | **Khong loi** |
| build web | `npm run build` | **Xong**, 2 bundle tach biet |
| test web | `npm run test -- --run` | **PASS**, 2 file / 12 test |
| gitleaks | `gitleaks dir <thu muc>` | **Khong co secret** tren `web/`, `services/*`, `crates/*/src`, `infra/compose/.env.example` |

### 6.2 Kiem chung container that

Da chay `docker compose -f infra/compose/docker-compose.yml -f infra/compose/docker-compose.app.yml -f infra/compose/docker-compose.observability.yml up -d`.
Ket qua: **15 container** deu `Up`, phan lon `(healthy)`.

| Kiem chung | Ket qua |
|---|---|
| 8 Docker image build | **Tat ca Xong** (bang kich thuoc o §5.2) |
| 3 service Go khoi dong trong container | **Xong**: migration da ap dung xong, Kafka san sang, listening `0.0.0.0:8081/8082/8083` |
| 4 service Rust khoi dong trong container | **Xong**: `apex-pool` lang nghe gRPC `0.0.0.0:9090`; `apex-distribution` va `apex-sla` consumer `crm.leads.lifecycle`; `apex-audit` ghi lo vao ClickHouse |
| 6 endpoint `/healthz` + `/readyz` (iam, leads, notify) | **Tat ca HTTP 200** |
| `GET /api/v1/session/manifest` voi JWT HS256 that | **200**, tra `portal=crm`, 5 muc dieu huong, 15 quyen, 5 co tinh nang, `density=compact` |
| `GET /api/v1/directory/lookup?employee_code=` | **200**, tra `user_id`, `full_name`, `title=L6`, `org_node_name` |
| `POST /api/v1/leads` | **200**, SĐT da ma hoa `+84901234567`, ban che `*****`, `owner_user_id` gan dung, `version=1` |
| Kiem tra so lieu (chay that, khong mock) | `leads` = 1 dong; `outbox_audit_events` = 2 dong; `audit.audit_logs` ClickHouse = **66 dong** |
| Duong du lieu day du | HTTP API -> PostgreSQL outbox -> Rust `apex-audit` -> ClickHouse: **Xong** |
| Kafka consumer nhan event lead moi | Offset partition 0 chuyen tu 0 -> 1: **Xong** |
| `GET /healthz` cua web container | **200 "ok"** |
| `GET /` (crm) va `GET /admin/` | **200**, tra dung 2 bundle khac nhau (`crm-*.js` va `admin-*.js`) |
| `GET /metrics` tren 3 service Go | **200**, tra metric dang Prometheus (`apex_iam_*`, `apex_leads_*`, `apex_notify_*`) |
| Prometheus scrape | **6/6 target `up=1`**: apex-iam, apex-leads, apex-notify, clickhouse:9363, valkey-exporter:9121, prometheus |
| Prometheus query metric that | `apex_leads_http_requests_total{method="GET",path="/metrics"} = 121`: **Xong** |
| Grafana datasource | `Prometheus` type=prometheus url=http://prometheus:9090 isDefault=true: **Xong** |
| Grafana dashboard | `Apex CRM - Tong quan` uid=`apex-crm-overview`: **Xong** (tu dong nap qua provisioning) |
| Grafana health | `database=ok version=11.5.2`: **Xong** |

### 6.3 Buoc xac nhan bo sung

- Tao database rieng `apexcrm_iam`, `apexcrm_leads`, `apexcrm_notify` tren
  PostgreSQL dev.
- Tao `infra/compose/.env` (gitignored) voi khoa nham sinh ngau nhien cho dev:
  `IAM_JWT_SECRET`, `LEADS_PHONE_ENC_KEY`, `LEADS_PHONE_HMAC_KEY` (AES-256-GCM
  32 byte, HMAC-SHA256 32 byte), `GRAFANA_ADMIN_PASSWORD`.

## 7. Viec con lai va rui ro

### 7.1 Chua xong trong phiên nay

1. **`gateway-bff` chua ton tai.** `infra/docker/web/nginx.conf` tro
   `proxy_pass` den `gateway-bff:8080`. Da sua de Nginx van len duoc (resolve
   DNS luc runtime qua bien `$gateway`), nhung request toi `/api/` se tra 502
   cho den khi co Gateway. Can lam Gateway/BFF o buoc sau.
2. **Rust crate chua phuc vu endpoint Prometheus.** 4 crate Rust dung log co
   cau truc. `docs/06` §3.4 ghi phuong an thay the; can chot de dung
   `metrics` crate hoac exporter rieng.
3. Manifest K8s va Terraform chua lam (`docs/00` §5 xep "Infra Setup" vao tuan
   1-2).
4. **7 man hinh con lai cua Web** (docs/07 §7) chua lam. Moi co shell + 2 trang
   mau + design tokens.
5. **CI chua chay tren GitHub.** Chi kiem chung cu phap. Job `image` se build 8
   image tren runner cu RAM it hon, can canh `-j 2` da dat trong Dockerfile.
6. **Chua commit, chua dong bo remote.** Can commit va push len `itdoanh` va
   `apexfintech` sau khi review diff.
7. **CI thieu Kafka va ClickHouse.** Job `rust` da co PostgreSQL + Valkey, nhung
   `apex-routing-rs` (consumer Kafka) va `apex-audit-rs` (pipeline ClickHouse)
   can them hai dich vu nay. Xem §9.

### 7.2 Rui ro

- **Docker daemon hay treo khi build nang.** May chi 4 core / 8 GB RAM, Docker
  cap 2 GB. Bien dich Rust song song cao lam engine tra 500. Da giai quyet
  bang `-j 2` + cache mount + khong chay nhieu lenh docker cung luc.
- **Container Rust dung `USER nobody:nogroup`.** Neu doi nen hinh nen kiem tra
  lai user/hop nhom truoc khi chay.
- **Web container chay tren `nginx-unprivileged`.** Khong dung ban `nginx` chuan
  vi can root. Neu can them module nginx phai dung bien do co ban.
- **`/api/` tren web container tra 502** cho den khi co `gateway-bff`. Frontend
  dev nen goi truc tiep `iam`/`leads` bang `VITE_API_BASE_URL` tro thang hoac
  them proxy cho `vite.config.ts`.
- **Config ClickHouse rat nhay.** Chi doc phan tu `<prometheus>` dau tien. Moi
  them `<listen_host>` vao `<prometheus>` se lam server khong khoi dong. Khoi
  `config.d` phai giong het phan tu mac dinh (khong dung dang
  `<metrics><asynchronous_metrics>false</...></metrics>`).
- **Manifest chua kiem chung lai voi DB.** IAM co migration
  `0005_feature_flags.sql` nhung phan hook `org_node_feature_flags` cua
  `yeucau.md` §9.2 chua kiem chung co bang `system_feature_flags` /
  `org_node_feature_flags` trong DB.

## 8. Loi ngau nhien trong test Rust va cach sua

### 8.1 Hien tuong

`cargo test --workspace --locked` that bai ngau nhien o crate `apex-sla-rs`, moi
lan mot test khac nhau:

```
test result: FAILED. 17 passed; 2 failed
thread 'xoa_hen_gio_khoi_hang_doi' panicked at apex-sla-rs\tests\integration.rs:1397:5
thread 'su_kien_sla_khong_lo_du_lieu_nhay_cam' panicked at apex-sla-rs\tests\integration.rs:1176:14
thread 'doi_trang_thai_thi_hen_gio_cu_khong_ban' panicked at apex-sla-rs\tests\integration.rs:445:5
```

Khong ton tai test nao luon fail. Vay do la loi tranh cham tai tai nguyen, khong
phai loi logic.

### 8.2 Truong hop toi tai

| Buoc | Hanh dong | Ket qua |
|---|---|---|
| 1 | Chay `cargo test -p apex-sla-rs` lap 4 lan | 1 lan fail, 3 lan pass |
| 2 | Stop container `apexcrm-fintech-dev-sla-1` | Chay lai 4 lan: **4/4 pass** |
| 3 | Start lai container, chay lai | Fail tro lai, voi test khac nhau |

### 8.3 Nguyen nhan that

Hang doi SLA la **mot** khoa SortedSet `sla:queue` dung chung cho ca he thong
(`docs/06` phan he 6). Worker SLA cua moi truong dev:

1. Doc cung mot Valkey (`redis://127.0.0.1:56379`, db 0) voi bo test.
2. Moi 100 ms goi `ZPOPMIN sla:queue` de lay hen gio den han.

`ZPOPMIN` la lenh nguyen atom, nen worker lay mat phan tu cua bo test **truoc khi**
test kiem tra. Test do lai mot lan nua, nen ket qua thay doi giua cac lan chay.

Day khong phai loi cua worker: worker lam dung nhiem vu. Loi nam o **thieu co lap
giua bo test va he thong dang chay** tren cung mot Valkey.

### 8.4 Cach sua

Sua o tang **hàng đợi**, khong sua logic worker:

1. `crates/apex-sla-rs/src/queue.rs`: them bien `SLA_QUEUE_KEY` va ham
   `khoa_hang_doi()` tra ve ten key theo bien moi truong (mac dinh `sla:queue`).
   Cac ham `them_hen_gio`, `xoa_hen_gio`, `lay_hen_gio_den_han`, `dem_hen_gio` nhan
   `khoa: &str` thay vi dung hang const.
2. `crates/apex-sla-rs/src/worker.rs`: `Worker` them truong `khoa_hang_doi`.
   `Worker::new` lay gia tri mac dinh tu bien moi truong.
3. `crates/apex-sla-rs/src/consumer.rs` va `src/bin/sla.rs`: truyen key xuong.
   Log khoi dong ghi `khoa_hang_doi` de biet dang dung key nao.
4. `crates/apex-sla-rs/tests/integration.rs`: bo test dung key rieng
   `sla:queue:test` qua ham `worker_voi_khoa`. Khong dung bien moi truong trong
   test vi moi tien trinh test la mot tien trinh rieng, dung chung bien moi
   truong se khong tach duoc cac bo test.
5. `infra/compose/docker-compose.app.yml` va `.env.example`: khai bao
   `SLA_QUEUE_KEY` cho container `sla`.

### 8.5 Kiem chung sau khi sua

| Kiem chung | Ket qua |
|---|---|
| `cargo test -p apex-sla-rs` **co** container SLA dang chay, lap 5 lan | **5/5 pass** |
| `cargo test --workspace --locked`, lap 3 lan, co container dang chay | **3/3 pass** |
| `cargo fmt --all -- --check` | **Exit 0** |
| `cargo clippy --workspace --all-targets -- -D warnings` | **Khong loi** |

### 8.6 Bai hoc

- Mot khoa dung chung tren Valkey/Redis la **moi truong tranh cham**, khong phai
  chi la khong gian bi khoa. Bat ky tien trinh nao dung `ZPOPMIN`, `POP` hay
  `DEL` tren cung mot key deu lan nhau.
- Test tich hop chay tren **cung ha tang** voi he thong dang chay phai duoc tach
  theo key hoac database, khong chi tach bang khoa trong ma.
- `docs/06` phan he 6 ghi "Dung MOT key toan cuc" van dung, nhung phai them
  duong dan de moi moi truong dat duoc key rieng.

## 9. Sua CI de test Rust va Go chay that

Truoc khi sua, job `rust` trong `.github/workflows/ci.yml` chay
`cargo test --workspace --locked` ma **khong co ha tang nao**. Ket qua: cac test
tich hop panic voi `thiếu biến SLA_TEST_DATABASE_URL` va job luon fail. Tuong
tu, job `go` chay `go test -race ./...` ma `testdb.New` se `t.Skip` khi thieu
`LEADS_TEST_ADMIN_URL`, nen test tich hop Go bi **bo qua im lang** chu khong chay.

Da sua:

| Job | Thay doi |
|---|---|
| `go` | Them service container `postgres:17-alpine`. Cai `ltree` va `pgcrypto`. Chay `go test -race ./...` voi `IAM_TEST_ADMIN_URL`, `LEADS_TEST_ADMIN_URL`, `NOTIFY_TEST_ADMIN_URL`. |
| `rust` | Them service container `postgres:17-alpine` va `valkey/valkey:8-alpine`. Cai `ltree` va `pgcrypto`. Chay `cargo test --workspace --locked` voi day du bien `*_TEST_DATABASE_URL` va `*_TEST_VALKEY_URL`. |

Chua them Kafka va ClickHouse vao CI: `apex-routing-rs` co test consumer Kafka
va `apex-audit-rs` co test pipeline ClickHouse, ca hai deu can dich vu rieng. Job
nay van chay va **bao loi** khi thieu bien, dung hon la bo qua am tham. Nen bo
sung dich vu cho cac job do o lan sua CI tiep theo.

Kiem chung: YAML parse thanh cong (`yaml.safe_load`), 5 job, service container
dung nhu khai bao. Chay `go test ./...` voi day du bien tren may dev: **tat ca
service pass**, ke ca cac test tich hhop (iam repository 75s, iam httpapi 73s,
leads httpapi 30s, notify httpapi 8s) — truoc day cac test nay bi skip.


