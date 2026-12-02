# Apex Fintech CRM

Hệ thống quản lý dữ liệu khách hàng và phân bổ data theo cây tổ chức nhiều cấp, phục vụ doanh nghiệp tài chính. Data không được chia đều cho cả công ty, mà chảy theo từng cấp quản lý: cấp nào bật tự động thì data tự đi xuống, cấp nào không bật thì data dừng lại ở hộp thư của cấp đó để quản lý tự chia tay.

> **Trạng thái:** Giai đoạn 1 (MVP Core) — đang phát triển. Xem mục 10 để biết phần nào đã chạy thật, phần nào chưa.

---

## Mục lục

1. [Tổng quan hệ thống](#1-tổng-quan-hệ-thống)
2. [Kiến trúc](#2-kiến-trúc)
3. [Cây tổ chức và phân bổ data](#3-cây-tổ-chức-và-phân-bổ-data)
4. [Cấu trúc mã nguồn](#4-cấu-trúc-mã-nguồn)
5. [Yêu cầu môi trường](#5-yêu-cầu-môi-trường)
6. [Khởi động toàn hệ thống](#6-khởi-động-toàn-hệ-thống)
7. [Cách dùng từng phần](#7-cách-dùng-từng-phần)
8. [Kiểm thử và kiểm chứng](#8-kiểm-thử-và-kiểm-chứng)
9. [Triển khai](#9-triển-khai)
10. [Tài liệu tham chiếu](#10-tài-liệu-tham-chiếu)

---

## 1. Tổng quan hệ thống

Apex Fintech CRM giải quyết 5 bài toán cốt lõi:

| # | Bài toán | Cách giải |
|---|---|---|
| 1 | **Cây tổ chức nhiều gốc** | `ltree` trong PostgreSQL, 6 cấp, mỗi CEO một cây riêng |
| 2 | **Tách quyền theo phòng ban** | Sales ≠ Marketing ≠ HR, phạm vi dữ liệu theo nhánh cây |
| 3 | **Phân bổ data có kiểm soát** | Chính sách từng cấp, SWRR có trọng số, hộp thư chờ chia thủ công |
| 4 | **Kho số chống rò rỉ** | Số điện thoại mã hoá, chỉ giải mã khi claim, giới hạn tần suất |
| 5 | **Sổ cái hoa hồng** | Giai đoạn 2 — đã có khung dữ liệu, chưa hiện thực |

### Nguyên tắc thiết kế tối thượng

1. **Tách biệt định danh** — System Admin và nhân sự nghiệp vụ dùng hoàn toàn khác nhau: issuer JWT, schema DB, cổng truy cập.
2. **PII và chống BOLA** — Số điện thoại luôn ở dạng mã hoá/mask trong DTO; mọi truy vấn đều giới hạn theo phạm vi nhánh cây.
3. **Quyền suy ra từ cây** — Không hard-code quyền theo vai trò; manifest điều hướng được sinh động từ cây.
4. **Ghi nhật ký không bỏ sót** — Mọi thao tác ghi vào outbox PostgreSQL, chuyển sang ClickHouse dạng append-only.
5. **Đúng công nghệ cho đúng bài toán** — Go cho dịch vụ nghiệp vụ, Rust cho động cơ hiệu năng cao, React cho giao diện.

---

## 2. Kiến trúc

```
                    ┌──────────────────────┐
   Người dùng ─────▶│  Nginx (tĩnh + API)  │
                    └──────────┬───────────┘
                               │ /api/v1/*
                    ┌──────────▼───────────┐
                    │  Gateway & BFF (Go)  │  xác thực JWT · giới hạn tần suất
                    │  127.0.0.1:8080      │  tách cổng Admin/Business · thu hồi phiên
                    └──┬──────┬──────┬────┘
                       │      │      │
          ┌────────────▼┐ ┌──▼────┐ ┌▼────────────┐
          │ IAM (Go)    │ │ Leads │ │ Notify (Go) │
          │  8081       │ │ (Go)  │ │  8083       │
          │ tài khoản   │ │ 8082  │ │ thông báo   │
          │ cây tổ chức │ │ data  │ │ WebSocket   │
          └──────┬──────┘ └──┬────┘ └──────┬──────┘
                 │           │             │
       ┌─────────▼───────────▼─────────────▼─────────┐
       │  PostgreSQL 17 (ltree) · Valkey 8 · Kafka 3.9 │
       │  ClickHouse 24.8 (audit log)                  │
       └───────────────────────────────────────────────┘
                 │
   ┌─────────────▼─────────────────────────────────┐
   │  Rust: apex-routing-rs (phân bổ)               │
   │        apex-pool-rs (kho số) · apex-sla-rs      │
   │        apex-audit-rs (nhật ký)                  │
   └───────────────────────────────────────────────┘
```

### Các thành phần

| Thành phần | Công nghệ | Cổng | Vai trò |
|---|---|---|---|
| **Gateway & BFF** | Go 1.27 | 8080 | Cổng vào duy nhất: xác thực, giới hạn tần suất, tách cổng, proxy |
| **IAM** | Go 1.27 | 8081 | Tài khoản, cây tổ chức `ltree`, chính sách phân bổ, phân quyền |
| **Leads** | Go 1.27 | 8082 | CRUD data, import, webhook, kho số, hộp thư chờ chia |
| **Notify** | Go 1.27 | 8083 | Trung tâm thông báo, WebSocket hub, gom tin theo digest |
| **Web** | React 19 + TS + Vite | 5173 | Giao diện: cổng CRM `/` và cổng Admin `/admin/` |
| **Routing** | Rust | — | Động cơ phân bổ data nhiều tầng, SWRR trên Valkey |
| **Pool** | Rust | 9090 (gRPC) | Kho số, claim nguyên tử, chống rò rỉ SĐT |
| **SLA** | Rust | — | Hẹn giờ, đếm lần, thu hồi tự động |
| **Audit** | Rust | — | Đọc outbox PostgreSQL → ghi ClickHouse |

---

## 3. Cây tổ chức và phân bổ data

### 3.1 Sáu cấp

```
L1  CEO                    t1
L2  Giám đốc Khối          t1.d2
L3  Quản lý Ban             t1.d2.b3
L4  Trưởng phòng            t1.d2.b3.p4
L5  Trưởng nhóm             t1.d2.b3.p4.g5a
L6  Nhân sự / Sale          t1.d2.b3.p4.g5a.n6a
```

Đường dẫn lưu trong PostgreSQL dưới dạng `ltree`, nên truy vấn "cây con của nút X" là một phép so sánh tiền tố, có GiST index.

### 3.2 Dòng chảy của một data mới

Khi có data mới, hệ thống **không** nhảy thẳng xuống cấp đích. Dòng chảy đi **từng cấp một**, để mọi cấp trên đường đi đều có quyền quyết định:

```
Data mới
   │
   ▼
Điểm vào: nút CAO NHẤT trên đường đi có chính sách (thường là CEO L1)
   │
   ▼
┌─────────────────────────────────────────────────┐
│  Tại mỗi nút: tra chính sách của nút đó         │
│                                                 │
│  MANUAL ──▶ data DỪNG ở hộp thư nút này        │
│             ──▶ thông báo cho quản lý nút này   │
│             ──▶ quản lý gán cho cấp dưới       │
│                  hoặc cho nhân viên              │
│                                                 │
│  TỰ ĐỘNG ──▶ chọn đích ở cấp KẾ TIẾP (SWRR)  │
│             ──▶ đi tiếp xuống nút vừa chọn      │
└─────────────────────────────────────────────────┘
   │                                    │
   │                                    ▼
   │                    Hết cấp kế tiếp hoặc chạm trần
   │                                    │
   ▼                                    ▼
Trả về trạng thái cũ          Giao cho quản lý trực tiếp
                              của nút đích (thường là L5)
```

**Ba loại thông báo phát sinh:**

| Sự kiện | Người nhận | Ý nghĩa |
|---|---|---|
| `crm.leads.hold_enqueued` | Quản lý nút giữ hộp thư | "Có data chờ bạn chia" |
| `crm.leads.cascade_step` | Quản lý nút vừa đẩy data đi | "Data đã tự động đi xuống nhánh dưới" |
| `crm.leads.distributed` | Người nhận cuối cùng | "Data đã giao cho bạn" |

### 3.3 Chế độ phân bổ

| Chế độ | Hành vi |
|---|---|
| `AUTO_ROUND_ROBIN` | Chia đều theo SWRR trong nhánh, mỗi cấp có con trỏ riêng |
| `AUTO_WEIGHTED` | Chia theo trọng số đã cấu hình, đi thẳng tới đích đã chọn |
| `MANUAL` | Dừng lại ở hộp thư, quản lý tự chia tay |

### 3.4 Hộp thư chờ chia

Khi chính sách ở một cấp là `MANUAL`, data dừng lại ở hộp thư của cấp đó và chờ quản lý xử lý tại `/crm/distribution/queue`:

- Chọn một hoặc nhiều data.
- Giao cho **cấp dưới** → data tiếp tục chạy theo chính sách của cấp đó.
- Giao thẳng cho **nhân viên** → data về thẳng người đó.

---

## 4. Cấu trúc mã nguồn

```
apexcrm/
├── services/                 # Dịch vụ Go
│   ├── gateway-bff/          # Cổng vào: xác thực, giới hạn tần suất, tách cổng
│   ├── iam/                  # Tài khoản, cây tổ chức, chính sách phân bổ
│   ├── leads/                # CRUD data, import, webhook, kho số, hộp thư
│   └── notify/               # Thông báo, WebSocket hub, digest
│
├── crates/                   # Động cơ Rust
│   ├── apex-domain-rs/       # Kiểu dữ liệu và quy tắc nghiệp vụ dùng chung
│   ├── apex-routing-rs/      # Phân bổ data nhiều tầng, SWRR
│   ├── apex-pool-rs/         # Kho số, claim nguyên tử
│   ├── apex-sla-rs/          # Hẹn giờ, đếm, thu hồi
│   └── apex-audit-rs/        # Ghi nhật ký vào ClickHouse
│
├── web/                      # Giao diện React 19 + TypeScript + Tailwind v4
│   └── src/
│       ├── app/              # Router, khởi tạo
│       ├── pages/            # Cổng CRM và cổng Admin
│       ├── entities/         # Hook React Query + kiểu dữ liệu theo phân hệ
│       ├── widgets/          # Thành phần dùng lại (app shell, sidebar)
│       └── shared/           # UI kit, design tokens, client API
│
├── infra/
│   ├── compose/              # Docker Compose: hạ tầng dữ liệu, ứng dụng, quan sát
│   ├── docker/               # Dockerfile cho từng dịch vụ
│   ├── terraform/            # Hạ tầng Kubernetes
│   ├── monitoring/           # Prometheus + Grafana
│   └── init/                 # Script khởi tạo PostgreSQL, ClickHouse
│
├── proto/                    # Hợp đồng Protobuf
├── gen/                      # Code Go sinh từ Protobuf
├── docs/                     # Tài liệu thiết kế (00–11)
├── scripts/                  # Script khởi động, seed dữ liệu, kiểm chứng
```

---

## 5. Yêu cầu môi trường

| Công cụ | Phiên bản | Bắt buộc |
|---|---|---|
| Docker Desktop | 24+ | Có — chạy PostgreSQL, Valkey, Kafka, ClickHouse |
| Go | 1.27+ | Có — build 4 dịch vụ Go |
| Rust | 1.98+ | Có — build 4 crate Rust |
| Node.js | 24+ | Có — build và chạy web |
| Python | 3.11+ | Không — chỉ cần cho một số script tiện ích |

**Tài nguyên tối thiểu:** Docker cần 6 GB RAM trở lên. Trên máy chỉ có 2 GB RAM, dùng chế độ chạy native (xem §6.2) — Docker chỉ giữ vai trò hạ tầng dữ liệu.

---

## 6. Khởi động toàn hệ thống

### 6.1 Chuẩn bị lần đầu

```bash
git clone https://github.com/itdoanh/apexcrm.git
cd apexcrm

# Tạo file biến môi trường cho hạ tầng dev
cp infra/compose/.env.example infra/compose/.env
```

Sửa `infra/compose/.env`: thay mọi giá trị `CHANGE_ME` bằng bí mật thật. Sinh khóa bằng:

```bash
openssl rand -hex 32    # cho IAM_JWT_SECRET, LEADS_PHONE_ENC_KEY, ...
openssl rand -base64 32 # cho IAM_ADMIN_TOTP_KEY
```

Biến bắt buộc xem trong `infra/compose/.env.example`.

### 6.2 Chạy native (khuyến nghị cho máy dev)

Script này dựng hạ tầng dữ liệu bằng Docker, còn ứng dụng biên dịch và chạy trực tiếp trên máy:

```powershell
# Khởi động toàn bộ
scripts\run-native.ps1

# Dừng toàn bộ
scripts\run-native.ps1 -Stop
```

Script sẽ: dựng PostgreSQL/Valkey/Kafka/ClickHouse → biên dịch Go và Rust → tạo dữ liệu mẫu (cây tổ chức + tài khoản) → khởi động 8 dịch vụ → chạy Vite dev server → kiểm chứng từng endpoint.

**Cổng sau khi chạy:**

| Dịch vụ | Địa chỉ |
|---|---|
| Web CRM | http://127.0.0.1:5173/ |
| Web Admin | http://127.0.0.1:5173/admin/ |
| Gateway | http://127.0.0.1:8080 |
| IAM | http://127.0.0.1:8081 |
| Leads | http://127.0.0.1:8082 |
| Notify | http://127.0.0.1:8083 |

Nhật ký nằm ở `.run/logs/`.

### 6.3 Chạy bằng Docker Compose

```bash
cd infra/compose

# Hạ tầng dữ liệu
docker compose --env-file .env -f docker-compose.yml up -d

# Ứng dụng
docker compose --env-file .env \
  -f docker-compose.yml \
  -f docker-compose.app.yml up -d --build

# Quan sát (tuỳ chọn)
docker compose --env-file .env \
  -f docker-compose.yml \
  -f docker-compose.app.yml \
  -f docker-compose.observability.yml up -d
```

Grafana: http://127.0.0.1:3000 · Prometheus: http://127.0.0.1:9091

### 6.4 Biên dịch từng phần

```bash
# Dịch vụ Go
cd services/iam && go build ./...
cd services/leads && go build ./...
cd services/notify && go build ./...
cd services/gateway-bff && go build ./...

# Crate Rust
cd crates && cargo build --workspace --release

# Web
cd web && npm install && npm run build
```

---

## 7. Cách dùng từng phần

### 7.1 Đăng nhập

Hệ thống có hai loại tài khoản tách biệt hoàn toàn:

| Loại | Cổng | Cách đăng nhập |
|---|---|---|
| **Nhân sự nghiệp vụ** | `/` | Google OAuth (chế độ dev: `IAM_DEV_LOGIN_ENABLED=true`, dùng `/api/v1/auth/dev`) |
| **System Admin** | `/admin/` | Tài khoản riêng + mật khẩu + mã TOTP 2FA (`/api/v1/admin/auth/login`) |

Tài khoản System Admin nằm **ngoài** cây tổ chức: token của nó không mang `tree_id` và không có `user_id` nghiệp vụ. Vì vậy các route nghiệp vụ trả quyền theo `user_id` nghiệp vụ sẽ không đi qua được — IAM làm cầu nối nội bộ sang service Lead và service Thông báo bằng `X-Internal-Token`.

#### Tài khoản test có sẵn

Dữ liệu mẫu được nạp tự động khi chạy `scripts/run-native.ps1`. Các tài khoản dưới đây **tồn tại sẵn** trên môi trường dev và đã được kiểm chứng đăng nhập thành công.

**System Admin** — cổng `/admin/`, đăng nhập 2 bước (mật khẩu → mã TOTP):

| Email | Mật khẩu | Ghi chú |
|---|---|---|
| `admin@apex.test` | `QuanTriHeThong@2026` | Quản trị hệ thống, đã bật 2FA TOTP |

Mã TOTP lấy bằng lệnh (chỉ đọc, không đổi gì):

```powershell
# Chạy từ thư mục gốc, sau khi .run/iam-seed.exe đã được build
$env:IAM_DATABASE_URL = "postgres://apex:<POSTGRES_PASSWORD>@127.0.0.1:55432/apexcrm_iam"
$env:IAM_ADMIN_TOTP_KEY = "<IAM_ADMIN_TOTP_KEY trong infra/compose/.env>"
$env:IAM_ADMIN_EMAIL = "admin@apex.test"
.\.run\iam-seed.exe admin-totp-code
```

**Nhân sự nghiệp vụ** — cổng `/`, đăng nhập bằng email + mật khẩu (`NhanVien@Apex2026`) hoặc dev login (`POST /api/v1/auth/dev` chỉ cần email):

| Email | Họ tên | Cấp bậc | Nút tổ chức |
|---|---|---|---|
| `ceo@apex.test` | Nguyễn Văn CEO | L1 | Tổng Giám đốc |
| `gd.kd@apex.test` | Trần Thị Giám Đốc KD | L2 | Ban Kinh doanh |
| `truong.phong@apex.test` | Lê Văn Trưởng Phòng | L3 | Phòng Kinh doanh 1 |
| `truong.nhom@apex.test` | Phạm Thị Trưởng Nhóm | L4 | Nhóm Kinh doanh 1 |
| `sale1@apex.test` | Ngô Văn Sale Một | L5 | Nhóm Kinh doanh 2 |
| `sale2@apex.test` | Bùi Thị Sale Hai | L6 | Nhóm Kinh doanh 1 |
| `marketing@apex.test` | Vương Thị Marketing | L3 | Phòng Marketing |
| `vanhanh@apex.test` | Đặng Văn Vận Hành | L3 | Khối Vận hành |
| `hr@apex.test` | Hồ Thị Hà Nhân Sự | L3 | Phòng Nhân sự |

Cây tổ chức mẫu có 8 nút, đủ 6 cấp:

```text
t1 ─── Tổng Giám đốc (CEO)
├── t1.d2 ─── Ban Kinh doanh
│   └── t1.d2.d3 ─── Phòng Kinh doanh 1
│       └── t1.d2.d3.d4 ─── Nhóm Kinh doanh 1
│           └── t1.d2.d3.d4.d5 ─── Nhóm Kinh doanh 2
├── t1.m4 ─── Phòng Marketing
├── t1.n4 ─── Phòng Nhân sự
└── t1.v4 ─── Khối Vận hành
```

> **Lưu ý an toàn.** `IAM_DEV_LOGIN_ENABLED=true` và mật khẩu test ở trên chỉ dùng cho **máy dev**. Môi trường thật phải tắt dev login và đặt lại toàn bộ mật khẩu. Các thông tin đăng nhập trong mục này là **dữ liệu demo công khai** — chúng nằm trong repo và không phải bí mật.

### 7.2 Quản lý cây tổ chức

Tại cổng Admin, tab **Cây tổ chức** cho phép:

- Tạo, sửa, xoá nút tổ chức và gán quản lý cho từng nút.
- Xem cây theo 4 góc nhìn: nhánh, nhân sự, quyền, cấu hình.

Mỗi nút tổ chức có `manager_user_id` — quản lý trực tiếp của nút đó, cũng là người nhận data khi dòng chảy kết thúc tại nút, và người nhận thông báo khi data dừng ở hộp thư của nút.

### 7.3 Cấu hình chính sách phân bổ

Tại cổng Admin, tab **Phân bổ data**:

- Chọn nút phạm vi (cấp nào sẽ quyết định chuyển data của mình).
- Chọn chế độ: `AUTO_ROUND_ROBIN`, `AUTO_WEIGHTED`, `MANUAL`.
- Chọn cấp đích (`target_level`).
- Khoá cấp: cấp bị khoá sẽ không được phân bổ tới (dùng cho phòng ban đặc biệt).
- Riêng `AUTO_WEIGHTED`: chọn đích và trọng số.

Chính sách ở một nút được **kế thừa xuống các nút con** khi nút con không có chính sách riêng. Vì vậy chỉ cần cấu hình ở gốc cây là cây chạy được; muốn một cấp có hành vi riêng thì cấu hình tại chính nút đó.

### 7.4 Hộp thư chờ chia

Tại `/crm/distribution/queue` (menu **Hộp thư chờ chia**):

1. Tick chọn data cần chia.
2. Chọn tab **Cấp dưới** hoặc **Nhân viên**.
3. Chọn người nhận trong danh sách.
4. Bấm **Gửi data**.

Chỉ quản lý (L1–L5) được xem và chia hộp thư. Nhân viên L6 không có hộp thư riêng — hộp thư thuộc về cấp quyết định phân bổ.

### 7.5 Kho số

Tại `/crm/pool`: danh sách data đang trong kho, số điện thoại hiển thị dạng mask (`098****412`). Bấm **Nhận data** sẽ claim nguyên tử — số lượt nhận mỗi chu kỳ và thời gian nghỉ giữa các lần do Admin cấu hình trong bảng cấu hình kho (mặc định 10 lần/giờ). Chỉ khi claim thành công mới giải mã được số điện thoại gốc.

### 7.6 Thông báo

Trung tâm thông báo nhận qua WebSocket. Chính sách giao thông báo có 4 phạm vi, phân giải theo thứ tự ưu tiên: `GLOBAL_ADMIN` (toàn hệ thống) → `TREE` (cấp cây) → `ORG_NODE_ANCESTOR` (cấp trên theo nhánh) → `USER_PERSONAL` (cá nhân). Chế độ giao: `REALTIME`, `DIGEST_5M`, `DIGEST_15M`, `DIGEST_HOURLY`, `OFF`.

Một tầng có thể **khoá** tầng dưới: ví dụ cấp cây bật `lock_subordinate_override` thì cấu hình cá nhân bên trong cây đó không ghi đè được. Ngược lại, cấu hình toàn hệ thống của System Admin vẫn mạnh hơn cấu hình cấp cây.

### 7.7 Quản trị hệ thống (System Admin)

Bảng quản trị cây (7 tab): Cây tổ chức · Ma trận quyền · Phân bổ data · Nhân sự · Trạng thái & SLA · Lead & Hoa hồng · Thông báo.

Đây là cổng quản trị xuyên cây: có thể xem toàn bộ lead của mọi cây, xử lý lead mồ côi (không có người giữ), quản lý kho số và SLA.

### 7.8 Tạo dữ liệu mẫu

Hai cách, tùy mức độ "thật" bạn cần:

```powershell
# Dữ liệu mẫu ĐẦY ĐỦ, tạo qua API thật của từng service (qua Gateway).
# Tạo nguồn data, lead, đổi trạng thái, chuyển đổi khách hàng, chiến dịch
# marketing, chi phí quảng cáo, bút toán hoa hồng. Idempotent: chạy lại không
# tạo trùng. Cần hệ thống đã chạy (scripts\run-native.ps1).
scripts\seed-demo.ps1

# Dữ liệu nền cho môi trường dev: cây tổ chức + tài khoản, seed trực tiếp
# vào database IAM. Chạy tự động bởi run-native.ps1.
cd services/iam && go run ./cmd/seed

# Đặt mật khẩu cho tài khoản nhân sự đã seed
scripts\seed-staff-passwords.ps1

# Seed với biến môi trường tuỳ chỉnh
scripts\seed-with-env.ps1
```

---

## 8. Kiểm thử và kiểm chứng

### 8.1 Kiểm thử đơn vị

```bash
# Rust
cd crates && cargo test --workspace

# Go
cd services/iam && go test ./...
cd services/leads && go test ./...
cd services/notify && go test ./...
cd services/gateway-bff && go test ./...

# Web
cd web && npm run typecheck && npm run test -- --run
```

### 8.2 Kiểm thử tích hợp

Cần PostgreSQL và Valkey thật. Biến môi trường:

```bash
export ROUTING_TEST_DATABASE_URL="postgres://apex:<pass>@127.0.0.1:55432/apexcrm_routing_test"
export LEADS_TEST_DATABASE_URL="postgres://apex:<pass>@127.0.0.1:55432/apexcrm_leads_test"
export ROUTING_TEST_VALKEY_URL="redis://127.0.0.1:56379"
export ROUTING_TEST_KAFKA_BROKERS="127.0.0.1:59092"

cd crates/apex-routing-rs && cargo test
```

### 8.3 Kiểm chứng end-to-end

Các script trong `scripts/` kiểm chứng từng mảng nghiệp vụ bằng request thật:

```powershell
scripts\verify-e2e.ps1                    # Luồng tổng thể
scripts\verify-admin-login.ps1            # Đăng nhập System Admin
scripts\verify-admin-tree.ps1             # Cây tổ chức
scripts\verify-admin-gateway.ps1           # Gateway + định tuyến
scripts\verify-admin-cross-tree.ps1       # Quyền xuyên cây
scripts\verify-capability-matrix.ps1      # Ma trận quyền
scripts\verify-hr-capability.ps1          # Quyền nhân sự
scripts\verify-password-login.ps1         # Đăng nhập bằng mật khẩu
scripts\verify-password-setup-notification.ps1
```

---

## 9. Triển khai

### 9.1 Đóng gói Docker

```bash
docker build -f infra/docker/iam/Dockerfile -t apex-iam:local .
```

Image cuối dùng `distroless/static`, chạy bằng user không phải root, không chứa toolchain.

### 9.2 Kubernetes

```bash
cd infra/terraform
terraform apply -var environment=prod \
  -var registry=registry.apexfintech.vn/apexcrm \
  -var image_tag="$(git rev-parse --short HEAD)"
```

Chi tiết trong `infra/terraform/README.md`.

---

## 10. Tài liệu tham chiếu

| Tài liệu | Nội dung |
|---|---|
| `docs/00-summary-and-roadmap.md` | Tổng quan, phạm vi giai đoạn 1, timeline |
| `docs/01-business-analysis.md` | Phân tích nghiệp vụ, 5 nguyên tắc thiết kế |
| `docs/02-account-hierarchy-design.md` | Tài khoản, 6 cấp, state machine, link mời |
| `docs/03-data-distribution-engine.md` | **Phân bổ data, SWRR, chính sách, hộp thư** |
| `docs/04-pool-engine-security.md` | Kho số, zero-leakage, rate limit, chống BOLA |
| `docs/05-notification-system.md` | 7 nhóm thông báo, 3 tầng cấu hình, digest |
| `docs/06-technology-stack.md` | Ma trận công nghệ theo từng phân hệ |
| `docs/07-frontend-design-system.md` | Design tokens, UI blueprint |
| `docs/10-lead-schema-ownership.md` | Phân quyền sở hữu schema bảng `leads` |
| `docs/11-audit-pipeline.md` | Pipeline nhật ký, chống mất dữ liệu song song |

### Với nhà phát triển AI agent

Đọc mục 10 và tài liệu trong `docs/` trước khi bắt đầu. Quy trình làm việc và quy tắc
chuẩn code được mô tả trong tài liệu thiết kế cùng repo.

---

## Giấy phép

© Apex Fintech. Toàn quyền.
