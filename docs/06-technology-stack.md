# 06. MA TRẬN CÔNG NGHỆ CHI TIẾT & STACK RECOMMENDATION

**Mục tiêu:** Quy định ngôn ngữ, cơ sở dữ liệu, giao thức cho từng phân hệ; Tích hợp công nghệ tiên tiến (HTTP/3, gRPC, WebGPU, WASM)

---

## 1. MA TRẬN NGÔN NGỮ, DATABASE, GIAO THỨC THEO TỪNG PHÂN HỆ

### 1.1 Bảng Chính (Giai đoạn 1 Core)

| # | Phân hệ / Microservice | Ngôn ngữ Chính | DB Primary | DB Cache/Index | Giao thức & Vai trò |
|---|----------------------|----------------|-----------|----------------|-------------------|
| **1** | **Edge Gateway & BFF** (OAuth2, Rate Limit, Dual Portal Router) | **Go 1.27** (`services/gateway-bff`, đã hiện thực)<br>+ Nginx làm reverse proxy | Valkey (Redis 8): token_version, rate limit buckets | — | **HTTP/1.1 + WebSocket** ngoài → **HTTP/1.1** trong; Tách cổng Admin & Business; Audit tầng 1 |
| **2** | **IAM & Org Hierarchy** (Tài khoản, 6 cấp `ltree`, Link mời, Bootstrap) | **Go 1.24+** | PostgreSQL 17 (`ltree` + GiST) | Valkey: Org path cache | **gRPC / Connect-RPC**; Kafka: `crm.iam.*` events |
| **3** | **Lead CRUD & Ingestion** (Thêm/sửa/xem, Excel/CSV, Webhooks) | **Go 1.24+** | PostgreSQL 17 | MinIO/S3: File Excel | **HTTP/3 REST** (Webhook) + **gRPC**; Goroutine batch process |
| **4** | **Distribution Engine** (Chia đều/Weighted, Khóa/Xuyên tầng) | **Rust** (`apex-routing-rs`) | PostgreSQL 17 (`distribution_policies`) | Valkey: SWRR pointer, Policy cache | **Kafka Consumer** + **gRPC**; Zero-GC SWRR < 0.1ms + `UPDATE leads` 2-8ms → < 10ms end-to-end |
| **5** | **Data Pool Engine** (Kho số, Tìm kiếm/Sắp xếp, Rate limit 10/1h) | **Rust** (`apex-pool-rs`) | PostgreSQL 17 (Partial Index) | Valkey: Lua Rate Limit, Cooldown | **gRPC** + **Kafka**; Atomic Claim, Anti-hoarding |
| **6** | **SLA & Automation Worker** (Trạng thái động, Đếm, Thu hồi) | **Rust** (`apex-sla-rs`) | Valkey (ZSET Delay Queue) | PostgreSQL: Verify status_version | **Kafka Consumer**; < 100MB RAM cho 100k hẹn giờ |
| **7** | **Notification Center** (7 nhóm, 3 tầng config, Digest Aggregator) | **Go 1.24+** (`services/notify`, 100% Go) | PostgreSQL 17 (Partitioned) | Valkey: Unread badges, Pub/Sub | **WebTransport (HTTP/3)** + **WebSocket fallback** + Kafka |
| **8** | **Audit Log Pipeline** (100% thao tác, Visual JSON Diff) | **Rust** (`apex-audit-rs`, 100% Rust) | PostgreSQL Outbox | ClickHouse (MergeTree) | **Outbox trực tiếp** → **ClickHouse** Binary; APPEND-ONLY, 1B rows < 200ms |
| **9** | **HR, Ops, Admin** (Nhân sự, Tranh chấp, Giám sát, Tài sản) | **Go 1.24+** | PostgreSQL 17 | MinIO/S3: Ghi âm, Hợp đồng | **gRPC / Connect-RPC**; Row-level security PII |

### 1.2 Phân Tích Chi Tiết Từng Phân Hệ

#### Phân Hệ 1: Edge Gateway & BFF

**Trạng thái Giai đoạn 1: đã hiện thực bằng Go tại `services/gateway-bff`.**
Envoy chưa được đưa vào Giai đoạn 1; Nginx trong `infra/docker/web/nginx.conf`
đóng vai trò reverse proxy phía trước Gateway.

```
┌─── External Traffic (HTTP/1.1 + WebSocket) ───┐
│                                                 │
└─── Nginx (infra/docker/web/nginx.conf) ────────┘
   • Phục vụ 2 bundle tách biệt: /crm/* và /admin/*
   • Chuyển tiếp /api/ và /ws/ tới Gateway
   • Giữ IP client trong X-Forwarded-For

   ┌─── Go BFF (services/gateway-bff) ──────────┐
   │ • Xác minh JWT HS256 (khóa dùng chung IAM) │
   │ • Giới hạn tần suất theo user_id (Valkey)   │
   │ • Tách cổng Admin / Business               │
   │ • Kiểm tra token_version (thu hồi phiên)    │
   │ • Audit logging tầng 1 (JSON, không PII)    │
   │ • Bảng định tuyến cố định trong mã        │
   └─────────────────────────────────────────────┘
                    │
                    ▼  HTTP/1.1
        IAM (8081) · Lead (8082) · Notify (8083)

Database:
  Valkey (Redis 8):
    - Token version (thu hồi phiên tức thì)
    - Rate limit buckets (Lua script nguyên tử)

Giao thức:
  - Incoming: HTTP/1.1 + WebSocket (nâng cấp tại /api/v1/ws/notify)
  - Internal: HTTP/1.1 tới service phía sau
  - Số đo: Prometheus tại /metrics (apex_gateway_*)

Ghi chú lệch so với thiết kế ban đầu:
  - Không dùng Envoy/Lua ở Giai đoạn 1. Hành vi giới hạn tần suất và
    tách cổng do chính Gateway thực hiện, không phải ở tầng proxy.
  - Chưa chuyển REST sang gRPC. Gateway làm reverse proxy thuần, giữ nguyên
    đường dẫn và body; service phía sau vẫn tự kiểm tra quyền.
  - Chưa có IP geolocation / DDoS protection tầng edge.
```

#### Phân Hệ 2: IAM & Org Hierarchy

```
Ngôn ngữ: Go 1.24+ (Nhanh phát triển, easy to hire)

Database:
  PostgreSQL 17 chính:
    - users (google_sub, org_path, level, status)
    - org_nodes (ltree, GiST index)
    - invite_links (token-based)
    - user_audit_history

  Valkey cache:
    - org_path:<user_id> → (level, dept_func)
    - tree_bootstrap_mode:<org_node_id>
    - invite_link:<token> (TTL = 30 days)

Giao thức:
  - Outbound: gRPC (tonic-generated)
  - Events: Kafka (crm.iam.user_activated, etc)
  - Internal: Connect-RPC (REST wrapper)

Hiệu năng:
  - Create user: < 50ms
  - Approve user: < 100ms
  - Transfer user: < 150ms (vì phải update org_path tree-wide)

Code Pattern:
  ```go
  // Service
  type UserService interface {
    CreateUser(ctx, googleEmail, orgNodeId) (*User, error)
    ApproveUserStep1(ctx, userId, newLevel) error
    TransferUser(ctx, userId, newOrgPath) error
  }
  
  // Event publishing
  func (s *Service) CreateUser(...) {
    user := db.Create(...)
    kafka.Publish("crm.iam.user_created", UserCreatedEvent{...})
  }
  ```
```

#### Phân Hệ 3: Lead CRUD & Ingestion

```
Ngôn ngữ: Go 1.24+ (Goroutine xử lý concurrent Excel import)

Database:
  PostgreSQL 17:
    - leads (phone_encrypted, owner_org_path, is_in_pool)
    - lead_activities (ghi mỗi action)
    - lead_ownership_history (bàn giao tracking)

  MinIO / S3:
    - File Excel upload (tạm thời)

  Valkey:
    - Import job status (progress bar)

Giao thức:
  - Import API: HTTP/3 REST
    POST /api/v1/leads/import
    Content-Type: multipart/form-data
    
  - Webhook: HTTP/3 REST (Facebook, Zalo)
    POST /api/v1/webhooks/leads/{source_token}
    X-Apex-Signature: HMAC-SHA256
    
  - Internal: gRPC (tích hợp Lead Service sang Distribution Engine)

Hiệu năng:
  - Import 50k lead Excel: < 2 phút (batch + parallel Goroutine)
  - Webhook ingestion: 10k lead/phút (Kafka buffer)

Code Pattern:
  ```go
  func (s *Service) ImportExcelLeads(ctx, file) {
    // Parse file
    rows := parseExcel(file)
    
    // Batch insert + concurrent processing
    for chunk := range chunks(rows, 1000) {
      go s.insertBatch(chunk)
    }
    
    // Push Kafka
    kafka.Publish("crm.leads.ingested", ...)
  }
  ```
```

#### Phân Hệ 4: Distribution Engine (Rust)

```
Ngôn ngữ: Rust (Zero GC, hiệu năng cao, an toàn bộ nhớ)

Crate chính:
  - tokio (async runtime)
  - sqlx (compile-time SQL checking)
  - serde (JSON)
  - tonic (gRPC server)

Database:
  PostgreSQL 17:
    - distribution_policies
    - distribution_state (con trỏ SWRR)

  Valkey:
    - policy_cache:{source_id}:{node_id}
    - swrr_pointer:{policy_id} (atomic update)

Giao thức:
  - Kafka Consumer: crm.leads.ingested
  - gRPC Server: DistributionService
    - ComputeDistributionTargets()
    - UpdatePolicy()
  - Kafka Producer: crm.leads.distributed

Hiệu năng mục tiêu:
  - CHỌN ĐÍCH (thuật toán SWRR + CAS trên Valkey): < 0.5ms
  - 100 lead/s = < 50ms total
  - Memory < 100MB (tất cả policy cache & state)

Bảng phân rã độ trễ thực tế (quan trọng, tránh hiểu nhầm):
  | Bước                                   | Độ trễ    | Ghi chú                    |
  |----------------------------------------|------------|----------------------------|
  | Tính SWRR + CAS trên Valkey             | < 0.1ms    | chạy trong bộ nhớ          |
  | `UPDATE leads` tới PostgreSQL + WAL fsync| 2ms – 8ms | bị giới hạn bởi đĩa       |
  | **Tổng thời gian chờ kết quả**           | **~5ms**   | bị giới hạn bởi PostgreSQL |
  | Phát sự kiện `crm.leads.distributed`     | bất đồng bộ| không chặn kết quả          |

  Vì vậy cam kết đúng là: **< 10ms cho một lead, tương đương trên 100 lead/giây**.
  Con số "< 0.5ms" chỉ áp dụng cho riêng bước chọn đích, KHÔNG phải cho cả luồng
  phân bổ. Với nhu cầu dưới 500 lead/giây (đã vượt xa nhu cầu CRM thực tế),
  luồng hiện tại là đủ và không cần thay đổi.

  Nếu sau này cần độ trễ dưới 0.5ms thật sự, hướng đi là: Rust chỉ cập nhật
  con trỏ trên Valkey rồi bắn sự kiện `crm.leads.distributed`, để Go (chủ sở hữu
  bảng `leads`) cập nhật hàng loạt xuống PostgreSQL sau. Xem phân vai cột được
  phân quyền ở mục "Hợp đồng sở hữu schema bảng `leads`".

Thuật toán:
  ```rust
  pub async fn distribute_lead(
    lead: Lead,
    policy: DistributionPolicy,
  ) -> Result<()> {
    // 1. Lấy target node từ policy
    let targets = policy.get_targets().await?;

    // 2. SWRR
    let pointer = get_or_create_pointer(policy.id).await?;
    let next_index = compute_swrr(&policy.weights, &pointer)?;

    // 3. Gán
    lead.owner_org_node_id = targets[next_index].id;
    db.update_lead(&lead).await?;   // <-- bước giới hạn độ trễ: 2ms - 8ms

    // 4. Kafka
    kafka.send("crm.leads.distributed", DistributedEvent{...}).await?;

    Ok(())
  }
  ```
```

#### Phân Hệ 5: Data Pool Engine (Rust)

```
Ngôn ngữ: Rust (Atomic operations, kiểm soát hoàn toàn)

Database:
  PostgreSQL 17:
    - leads (Partial Index WHERE is_in_pool=TRUE)
      CREATE INDEX idx_pool_composite
      ON leads(pool_priority_rank DESC, entered_pool_at ASC)
      WHERE is_in_pool = TRUE AND archived_at IS NULL

  Valkey (Lua Scripts):
    - pool:cooldown:{user_id} (TTL = 3600s)
    - pool:burst:{user_id} (counter 0-10)
    - pool:lock:{lead_id} (NX, EX 5)

Giao thức:
  - gRPC Server: PoolService
    - GetPoolLeads() → PoolLeadSummaryDTO (masked phone)
    - ClaimLead() → (phone_decrypted, details)
  - Kafka Producer: crm.pool.events

Hiệu năng mục tiêu:
  - List pool: Keyset pagination, P95 < 30ms
  - Claim lead: Atomic (Lua + SQL), P99 < 60ms
  - 500 concurrent claims → 0% collision

Atomic Claim Workflow:
  ```
  1. Redis Lua (< 1ms):
     - Check cooldown
     - Increment burst
     - CAS lock
     
  2. PostgreSQL (< 10ms):
     - UPDATE WHERE id = $lead_id AND is_in_pool = TRUE
     
  3. Redis again:
     - Persist state
     
  4. Kafka:
     - Async publish
  ```
```

#### Phân Hệ 6: SLA & Automation (Rust)

```
Ngôn ngữ: Rust (Low latency delay queue)

Database:
  Valkey (ZSET) - Dùng MỘT key toàn cục, không chia theo org_node:
    - sla:queue  = SortedSet
      Score = trigger_epoch_timestamp
      Value = {lead_id, status_id, status_version}
      (Tên key đọc từ biến môi trường `SLA_QUEUE_KEY`; xem ghi chú bên dưới.)
  
  PostgreSQL 17:
    - Verify status_version (chống bắn nhầm)
  
  ClickHouse:
    - Log mỗi trigger event

Giao thức:
  - Kafka Consumer: crm.leads.lifecycle
  - Kafka Producer: crm.sla.triggers
  - Scheduled: Quét ZSET mỗi 1s (< 100ms CPU)

Hiệu năng:
  - Quản lý 100k hẹn giờ: < 100MB RAM
  - Trigger rate: 1000 event/s
  - Latency: P99 < 50ms từ trigger time

Worker Loop:
  ```rust
  pub async fn sla_worker() {
    loop {
      sleep(Duration::from_millis(100)).await;

      let now = Utc::now().timestamp_millis();

      // Pop NGUYÊN TỬ bằng `ZPOPMIN key 1`.
      //
      // Cảnh báo cú pháp: `ZPOPMIN key [count]` lấy tham số thứ hai là SỐ LƯỢNG
      // phần tử, KHÔNG phải điểm số (score). Truyền `now` (mili giây kể từ epoch,
      // khoảng 1.7e12) vào vị trí `count` sẽ khiến Redis bốc sạch toàn bộ hàng
      // đợi ngay lập tức, kể cả hẹn giờ chưa tới hạn.
      //
      // Vì `ZPOPMIN` không lấy theo ngưỡng điểm số, ta pop tối đa 1 phần tử mỗi
      // lần rồi tự đối chiếu điểm số: nếu điểm lớn hơn `now` thì hẹn giờ chưa
      // tới hạn, ta đẩy lại vào hàng đợi và dừng.
      //
      // Lý do không dùng `ZRANGEBYSCORE` + `ZREM`: hai lệnh riêng lẻ, nhiều
      // worker chạy song song sẽ cùng đọc được một phần tử và cùng chạy hành
      // động. `ZPOPMIN` là một lệnh nguyên tử nên chỉ một worker lấy được mỗi
      // hẹn giờ.
      while let Some(item) = zpop_min_1(&mut valkey, "sla:queue").await? {
        if item.score > now {
          // Hẹn giờ chưa tới hạn: trả lại hàng đợi và dừng, vì SortedSet luôn
          // sắp theo điểm tăng dần nên các hẹn giờ sau cũng chưa tới hạn.
          zadd(&mut valkey, "sla:queue", item.score, item.member).await?;
          break;
        }

        // Verify status_version
        let lead = db.get_lead(&item.lead_id).await?;
        if lead.status_version != item.expected_version {
          continue;  // Status đã đổi, skip (đã pop khỏi queue)
        }

        // Execute action
        execute_sla_action(&item).await?;
      }
    }
  }
  ```

Ghi chú về biến thể Lua (đã cân nhắc, KHÔNG dùng):
  ```lua
  local items = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, 100)
  if #items > 0 then
      redis.call('ZREM', KEYS[1], unpack(items))
  end
  return items
  ```
  Đoạn Lua này CHẠY ĐÚNG, nhưng không dùng vì `ZRANGEBYSCORE` + `ZREM` là hai
  lệnh riêng lẻ: nếu worker chết đúng giữa lúc đọc và lúc xoá, các hẹn giờ bị
  đọc ra mà chưa xoá sẽ bị đọc lại ở vòng sau (an toàn, không mất hẹn giờ),
  nhưng nếu `ZREM` chạy trước khi `insert` ghi thông báo thì hẹn giờ mất
  không dấu vết. `ZPOPMIN` tránh được cả hai vì lệnh là nguyên tử.
```

**Ghi chú về `SLA_QUEUE_KEY`**: hàng đợi SLA là MỘT khóa SortedSet dùng chung, nên
worker `ZPOPMIN` sẽ lấy mất phần tử của môi trường khác nếu cùng dùng một Valkey.
Tên key đọc từ biến môi trường `SLA_QUEUE_KEY` (mặc định `sla:queue`) để mỗi môi
trường có hàng đợi riêng. Bộ test tích hợp dùng `sla:queue:test` nên không tranh
nhau với worker đang chạy.

#### Phân Hệ 7: Notification Center (100% Go)

```
services/notify (Go 1.24+):
  - REST API: thông báo cá nhân, broadcast, chính sách 3 tầng
  - Kafka consumer (nhóm `apex-notify`):
      · crm.leads.lifecycle  → data mới tới hàng đợi, data được tự động chia
      · crm.sla.triggers     → cảnh báo SLA, thu hồi về kho
      · crm.pool.events      → sự kiện kho số
  - Phân giải chính sách 3 tầng → chế độ giao (REALTIME / DIGEST_* / OFF)
  - Giao tức thời: ghi `user_notifications` + outbox + đẩy WebSocket
  - Digest Aggregator: mỗi 60s quét `notification_events`, gom theo
    (user_id, event_code), tạo một thông báo tổng hợp
  - Hub WebSocket (fallback cho WebTransport): fan-out theo người dùng

Database:
  PostgreSQL 17 Partitioned (tháng):
    - user_notifications
    - notification_policies
    - notification_events (bảng đệm cho bộ gom tin)

  Valkey:
    - unread_badges:{user_id}
    - Pub/Sub channels per user

Giao thức:
  - REST API: /notifications (GET/POST)
  - WebTransport (HTTP/3 Datagram + Stream)
  - WebSocket fallback
  - Kafka: crm.notifications.created

Hiệu năng:
  - Digest aggregation: < 500ms per batch
  - WebTransport push: < 100ms delivery
  - Concurrent connections: 10k
```

**Vì sao gộp về 100% Go:** trước đây phân hệ này chạy hai ngôn ngữ song song —
Rust `apex-notify-rs` cho bộ gom tin và consumer Kafka, Go `services/notify` cho
API và hub WebSocket. Một service nhỏ chỉ chạy cronjob gom tin mỗi 60 giây thì
không đáng để duy trì hai hệ sinh thái song song: chi phí CI/CD nhân đôi, độ
phức tạp build tăng, và hai bản hiện thực cùng một logic phân giải chính sách
dễ lệch nhau theo thời gian. Go gom vài nghìn thông báo mỗi phút trong chưa
tới 50ms, hoàn toàn đủ.

#### Phân Hệ 8: Audit Log Pipeline (100% Rust)

```
crates/apex-audit-rs (Rust):
  - Đọc trực tiếp bảng outbox của PostgreSQL (không qua Kafka)
  - Gom lô, nén, batch insert vào ClickHouse
  - Chạy nhiều bản sao song song an toàn (FOR UPDATE SKIP LOCKED)

Database:
  PostgreSQL 17 (Outbox):
    - outbox_audit_events (ghi trong CÙNG transaction với nghiệp vụ - Zero-Omission)

  ClickHouse (OLAP):
    - audit_log (MergeTree, PARTITION BY toYYYYMM(occurred_at))
    - Query: 1 tỷ dòng < 200ms

Giao thức:
  - PostgreSQL outbox → ClickHouse Native Binary (không có Kafka ở giữa)

Hiệu năng:
  - Outbox poll: Mỗi 1s (đọc lô 500 dòng, đánh dấu published_at sau khi ghi)
  - ClickHouse compression: 8-10x
```

**Vì sao bỏ bước nhảy qua Kafka:** trước đây Go relay đọc outbox rồi đẩy lên
Kafka, Rust consumer đọc lại từ Kafka rồi ghi vào ClickHouse. Chuỗi đó làm đứt
luồng dữ liệu ở giữa: tốn thêm một bản sao trên broker, thêm độ trễ, và phải
quản lý cả hai điểm ghi (Kafka và ClickHouse) để không mất sự kiện. Một service
Rust duy nhất đọc thẳng outbox PostgreSQL rồi nén bắn vào ClickHouse gọn hơn và
ít tốn RAM hơn hẳn. Xem `docs/11-audit-pipeline.md` để biết chi tiết cách
chống mất dữ liệu khi nhiều bản sao chạy song song.

**Schema Outbox (PostgreSQL 17) - Zero-Omission:**

Nguồn chân lý là `services/leads/migrations/0010_outbox_audit_events.sql`. Bản
tóm tắt:

```sql
CREATE TABLE outbox_audit_events (
  id BIGSERIAL PRIMARY KEY,
  event_id UUID NOT NULL UNIQUE,
  event_type VARCHAR(64) NOT NULL,     -- API_REQUEST, crm.leads.status_changed, ...
  tree_id BIGINT NOT NULL DEFAULT 0,
  actor_type VARCHAR(20) NOT NULL,     -- ADMIN | BUSINESS_USER | SYSTEM
  actor_id UUID NULL,                  -- NULL khi hệ thống tự hành động
  actor_email VARCHAR(255) NOT NULL DEFAULT '',
  actor_org_path ltree NULL,
  action VARCHAR(64) NOT NULL,
  resource_type VARCHAR(40) NOT NULL,  -- LEAD | USER | STATUS | SLA_RULE | API
  resource_id VARCHAR(64) NOT NULL DEFAULT '',
  -- Tầng 1: telemetry truy cập
  http_method VARCHAR(10) NOT NULL DEFAULT '',
  http_path VARCHAR(512) NOT NULL DEFAULT '',
  http_status INT NOT NULL DEFAULT 0,
  ip_address VARCHAR(45) NOT NULL DEFAULT '',
  user_agent VARCHAR(512) NOT NULL DEFAULT '',
  device_id VARCHAR(128) NOT NULL DEFAULT '',
  -- Tầng 2: thay đổi trạng thái nghiệp vụ
  before_state JSONB NULL,
  after_state JSONB NULL,
  changed_fields TEXT[] NOT NULL DEFAULT '{}',
  risk_flag SMALLINT NOT NULL DEFAULT 0,   -- 401/403/429 + truy cập vượt phạm vi
  latency_ms INT NOT NULL DEFAULT 0,
  occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  published_at TIMESTAMPTZ NULL,           -- NULL = chưa ghi vào ClickHouse
  attempts INT NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT '',
  INDEX idx_outbox_audit_chua_gui (id) WHERE published_at IS NULL
);
```

> `ip_address` lưu dạng `VARCHAR(45)` chứ không phải `INET`, vì hệ thống ghi
> cả chuỗi rỗng khi không xác định được IP. Cột `INET` sẽ từ chối chuỗi rỗng và
> làm hỏng lô ghi. Xem `docs/11-audit-pipeline.md` §5.4.

**Schema ClickHouse (Audit Inspector):**

```sql
CREATE TABLE audit_logs (
  occurred_at DateTime64(3, 'Asia/Ho_Chi_Minh'),
  event_id UUID,
  event_type LowCardinality(String),
  tree_id Int64,
  actor_type LowCardinality(String),
  actor_id UUID,
  actor_email String,
  actor_org_path String,
  action LowCardinality(String),
  resource_type LowCardinality(String),
  resource_id String,
  http_method LowCardinality(String),
  http_path String,
  http_status UInt16,
  ip_address String,                        -- cột lưu trữ chính, xem giải thích bên dưới
  ip_address_v6 Nullable(IPv6) MATERIALIZED toIPv6OrNull(ip_address),
  user_agent String,
  device_id String,
  before_json String,                      -- JSON string
  after_json String,
  changed_fields Array(String),
  risk_flag UInt8,
  latency_ms UInt32
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (actor_type, actor_id, occurred_at)
TTL toDateTime(occurred_at) + INTERVAL 7 YEAR;   -- Bất biến 7 năm (quy định kế toán)
```

> **Về cột `ip_address` (đã kiểm chứng trên ClickHouse 24.8):** cột lưu dạng
> `String`, KHÔNG dùng kiểu `IPv4`. Người dùng di động tại Việt Nam (4G/5G
> Viettel, VNPT, MobiFone) được cấp địa chỉ IPv6 mặc định; kiểu `IPv4` sẽ làm
> lô `INSERT` lỗi `CANNOT_PARSE_IPV6` và kẹt cả lô nhật ký. Cột `ip_address_v6`
> kiểu `Nullable(IPv6) MATERIALIZED` được ClickHouse tự tính để truy vấn theo
> địa chỉ dạng nhị phân; nó không bao giờ chặn lô ghi vì chuỗi rỗng cho ra
> `NULL`. Consumer Rust chỉ ghi vào `ip_address`.

> **Lưu ý bảo mật:** ClickHouse user chỉ có quyền `INSERT` + `SELECT`, **KHÔNG** có `ALTER`/`DROP`/`UPDATE`/`DELETE`
> (INSERT-ONLY). Xóa dữ liệu chỉ qua `ALTER TABLE ... DROP PARTITION` do Admin vận hành thực hiện thủ công.

---

## 2. CÔNG NGHỆ TIÊN TIẾN & TÍCH HỢP

### 2.1 HTTP/3 (QUIC) tại Edge & Client-Server

**Triển khai:**
```
Envoy Proxy:
  protocols: [h3, h2, http/1.1]
  
Client Browser/Mobile:
  - Chrome/Edge/Safari 26+ native HTTP/3
  - Fallback HTTP/2 (mạng lươn)

Lợi ích cho Apex Fintech:
  - Head-of-Line Blocking: Giải quyết
    Sale mở: Bảng Lead (stream 1) + Nhận Lead Kho (stream 2) + Thông báo (stream 3)
    Nếu stream 1 bị drop packet → 2 & 3 vẫn hoạt động
    
  - 0-RTT Reconnection:
    Sale từ Wi-Fi → 4G → ô tô
    QUIC tự động migrate IP mà không đứt connection
    Saving cost: 2-3% latency / 20% bandwidth vs TCP
```

### 2.2 gRPC (Protobuf) & Connect-RPC

**Nội bộ (East-West):**
```
Go ↔ Rust
  - gRPC + mTLS
  - Protobuf v3
  - Buf (hợp đồng)

Lợi ích:
  - Type-safe: Compile-time checking
  - Hiệu năng: 60-75% bandwidth nhẹ hơn JSON
  - Server streaming: Phù hợp Kafka-like workflows
```

**Ngoài (North-South):**
```
Web/Mobile ↔ Gateway
  - Connect-RPC (gRPC-compatible nhưng qua HTTP)
  - Hoặc: JSON REST (OpenAPI) cho Webhook
```

**Protobuf Contract (ví dụ):**
```protobuf
syntax = "proto3";

package apex.iam.v1;

service UserService {
  rpc CreateUser(CreateUserRequest) returns (User);
  rpc ApproveUserStep1(ApproveStep1Request) returns (User);
  rpc GetOrganizationTree(GetOrgTreeRequest) returns (stream OrgNode);
}

message User {
  string id = 1;
  string email = 2;
  string employee_code = 3;
  repeated string org_path_parts = 4;
  string level_code = 5;
  string status = 6;
}
```

### 2.3 WebTransport (HTTP/3) + WebSocket Fallback

**Triển khai:**
```
Rust Go Hub:
  - HTTP/3 WebTransport (unreliable datagram + reliable stream)
  - WebSocket (TCP) fallback

Use case:
  1. Unreliable Datagram:
     - Heartbeat (tín hiệu "đang online")
     - Typing indicator (đang gõ)
     - Cursor position
     
  2. Reliable Stream:
     - Lead Eviction từ Kho (Real-time xóa dòng)
     - Thông báo khẩn cấp
     - Chat (Phase 3)

Lợi ích:
  - Giảm latency: UDP 10-50ms vs TCP 100-500ms
  - Giảm bandwidth: Datagram không cần ACK mỗi packet
  - Fallback: Tự động quy về WebSocket nếu UDP bị block
```

### 2.4 WebGPU (GPU Rendering) + Fallback

**Áp dụng:**
```
1. Data Visualization:
   - Biểu đồ phễu chuyển đổi (hàng nghìn điểm)
   - Heatmap nghe máy theo giờ
   - Render 120fps bằng GPU Compute

2. Edge AI (ONNX Runtime Web):
   - OCR đọc Biên lai Chuyển khoản
   - Chạy model < 150KB trên máy Sales
   - < 400ms inference

Fallback:
  - WebGL2 (tất cả trình duyệt)
  - Canvas 2D (máy cũ)
```

### 2.5 Rust → WebAssembly (WASM)

**Compile:**
```
Lõi logic (Decimal tính hoa hồng, SWRR mô phỏng):
  apex-core-rs → apex-core.wasm (< 150KB gzipped)

Nhúng vào React:
  import init, { simulate_distribution } from './apex_core.wasm';
  
  export function DistributionSimulator() {
    const [result, setResult] = useState([]);
    
    const handleSimulate = async (weights) => {
      const [wasmMemory] = await init();
      const result = simulate_distribution(weights, 100);
      setResult(result);
    };
    
    return <input onChange={handleSimulate} />;
  }

Lợi ích:
  - Logic trên Browser = an toàn (không lộ toàn bộ)
  - Tốc độ: Native ~ native (Rust compiled to x86)
  - Pre-validate: Check 50k SĐT Excel trong 1 giây
```

**Nguyên tắc bất di bất dịch:** WASM **phải** được biên dịch từ cùng crate `apex-domain-rs`
với Backend Rust. **KHÔNG** được viết lại thuật toán (SWRR, validate SĐT, tính hoa hồng) bằng JavaScript.
Nếu tồn tại 2 implementation → 2 nguồn sự thật → Bug tài chính.

### 2.6 Kiến trúc Mobile (Phase 3) - Shared Rust Core

> Chi tiết đầy đủ trong `yeucau.md` §6.2. Tóm tắt phần cần chốt cho Phase 3:

```text
+-------------------------------------------------------------------+
|            THIN NATIVE UI SHELL                                    |
|   [iOS: SwiftUI]                     [Android: Jetpack Compose]   |
+---------------------------+---------------------------------------+
                            | Swift FFI / Kotlin FFI (auto-gen)
                            v
+-------------------------------------------------------------------+
|              UniFFI / CRUX BRIDGE LAYER                          |
+-------------------------------------------------------------------+
|              SHARED RUST CORE (`apex-mobile-core`)                |
| - Networking: quinn / reqwest (HTTP/3, connection migration)     |
| - Protocol:   tonic / prost (Protobuf gRPC)                      |
| - Local DB:   SQLite + SQLCipher (AES-256, keychain/keystore)    |
| - Domain:     rust_decimal, SLA countdown, Offline Queue         |
| - Realtime:   WebTransport / WSS multiplexer (pool|notify|chat)  |
| - Shared:     dùng chung `apex-domain-rs` với Backend            |
+-------------------------------------------------------------------+
```

**Yêu cầu bắt buộc cho Phase 3 (đã chốt sẵn):**

| Yêu cầu | Ghi chú |
|---|---|
| `REMOTE_WIPE` khi user → `INACTIVE` | Xóa sạch cache khách hàng trên máy trong < 1s (khớp NFR `yeucau.md` §11.2) |
| Khóa SQLCipher trong iOS Keychain / Android StrongBox | Không lưu key dạng plaintext |
| Không lưu SĐT thô offline quá TTL | Cache chỉ giữ `phone_masked` + `lead_id`; SĐT thô chỉ tải khi cần gọi |
| 1 kết nối realtime, 3 namespace | `pool`, `notify`, `chat` (reserved) — dùng chung, không mở socket thứ 2 |

**Fast-Track Option:** Tauri 2 Mobile (Rust Core + UI React responsive) nếu cần phát hành nhanh hơn,
nhưng chuẩn dài hạn vẫn là UniFFI + Native UI (CallKit / TelecomManager, biometrics, push nền).

---

## 3. INFRASTRUCTURE & DEPLOYMENT

### 3.1 Container & Orchestration

```
Mỗi Microservice = 1 Docker Image:
  - apex-iam-service:1.0
  - apex-leads-service:1.0
  - apex-distribution-rs:1.0
  - apex-pool-rs:1.0
  - apex-sla-rs:1.0
  - apex-notify-service:1.0            <- Phân hệ 7, 100% Go
  - apex-audit-rs:1.0                <- Phân hệ 8, đọc thẳng outbox PostgreSQL
  - apex-gateway-bff:1.0          <- BFF/Edge (mục 1.1 #1)
  - apex-finance-rs:1.0           <- Phase 2: Finance & 3-Stream Commission
  - apex-chat-rs:1.0              <- Phase 3: Internal Messaging
  - apex-mobile-core (Rust crate, không phải container - build thành lib cho iOS/Android)

Dockerfile nằm ở `infra/docker/<ten>/Dockerfile`:
  - Go service (iam, leads, notify): multi-stage, build trên `golang:1.27.4-alpine`,
    chạy trên `gcr.io/distroless/static-debian12:nonroot` (không shell, không package
    manager, user không phải root).
  - Rust crate (distribution, pool, sla, audit): multi-stage, build trên
    `rust:1.98-slim-bookworm`, chạy trên `debian:bookworm-slim` với `ca-certificates`,
    user `nobody:nogroup`. Không cần cài `protoc` hệ thống vì crate dùng
    `protoc-bin-vendored`.
  - Web App: build trên `node:24-alpine`, phục vụ file tĩnh bằng
    `nginxinc/nginx-unprivileged:1.27-alpine` (port 8080, không cần root).

Compose:
  - `infra/compose/docker-compose.yml` - hạ tầng dữ liệu (PostgreSQL, Valkey, Kafka,
    ClickHouse).
  - `infra/compose/docker-compose.app.yml` - ứng dụng (7 service + web). Chạy cùng
    file trên bằng `-f` hai lần.
  - `infra/compose/docker-compose.observability.yml` - quan sát (Prometheus, Grafana,
    valkey-exporter). Chạy cùng 2 file trên bằng `-f` ba lần.

Kubernetes (Single Region Vietnam) - THIẾT KẾ GIAI ĐOẠN 1 (tối giản, vừa quy mô 1-3k nhân sự):
  - 1 Control Plane node (quy mô nhỏ, giảm chi phí & rủi ro split-brain)
  - 3 Worker nodes (t3.xlarge)
  - PostgreSQL managed (1 primary + 1 read replica; Multi-AZ chuyển sang Phase 2)
  - Valkey: 1 instance 6GB (Cluster mode khi > 500k lead trong kho)
  - ClickHouse: 1 node (mở rộng 3 replica khi log vượt 500GB)
  - MinIO: 1 node 4 drive (hoặc S3/Spaces của nhà cung cấp cloud VN)
  - Kafka: 1 broker KRaft (mở rộng 3 broker khi > 50k event/phút)

Network:
  - Envoy ingress gateway (HTTP/3 edge) + mTLS giữa các service
    (Phase 1: Istio sidecar mTLS tối giản; đầy đủ service mesh + traffic policy → Phase 2)
  - Calico/Cilium network policy (zero-trust)
```

### 3.2 Database Sizing

```
PostgreSQL 17:
  - 100GB storage initial (leads + org + audit outbox)
  - 32GB RAM (Shared Buffers 8GB, Work Mem 128MB)
  - 16 vCPU
  - Replication lag < 1s

ClickHouse:
  - 500GB storage (Audit Log OLAP)
  - Query latency: 1B rows < 200ms
  - PARTITION BY toYYYYMM(occurred_at)  + ORDER BY (actor_type, actor_id, occurred_at)
    (chốt theo tháng để quản lý TTL & ALTER DROP PARTITION dễ;
     KHÔNG partition theo ngày vì sinh quá nhiều partition khi log lớn)

Valkey (Redis 8):
  - 16GB RAM (tất cả caching)
  - Cluster mode (sharded)
  - AOF persistence
```

---

## ✅ CHECKLIST CÔNG NGHỆ STACK

- [x] **Envoy Proxy** + **Go BFF** (Edge Gateway) — Giai đoạn 1 dùng Nginx + Go BFF, chưa dùng Envoy
- [ ] **PostgreSQL 17** + **ltree GiST** (Org Hierarchy)
- [ ] **Valkey 8** (Cache, Rate Limit, SWRR state)
- [ ] **ClickHouse** (Audit Log OLAP)
- [ ] **MinIO S3** (File storage)
- [ ] **Kafka** (Event bus, KRaft; 1 broker Phase 1 → 3 broker khi > 50k event/phút)
- [ ] **gRPC** + **Protobuf** (Nội bộ)
- [ ] **HTTP/3 QUIC** (Edge)
- [ ] **WebTransport** + **WebSocket** (Real-time)
- [ ] **React 19** + **TypeScript** (Frontend)
- [ ] **WebGPU** (GPU rendering, fallback WebGL2)
- [ ] **WASM** (Rust logic embedded)
- [ ] **Kubernetes** (Orchestration)
- [ ] **mTLS giữa các service** (Istio service mesh: Phase 2; Phase 1 dùng Istio mTLS sidecar tối giản hoặc SPIFFE)
- [ ] **TLS 1.3** (Encryption everywhere)
- [ ] **Prometheus + Grafana** (SLA Monitoring - chờ chốt Q6.1)
- [ ] **Health check / readiness** cho từng container (`/healthz`, `/readyz`) + K8s probes

---

## 🎯 BƯỚC TIẾP THEO

1. **SLA Monitoring:** Dùng Prometheus + Grafana hay CloudWatch native?
2. **CI/CD:** GitHub Actions hay GitLab CI?
3. **Git Workflow:** Mono-repo (Bazel/Turborepo) hay Multi-repo?
4. **IaC:** Terraform hay Pulumi?

Giờ bạn đã có **9 file thiết kế chi tiết (~215 KB)**. Hãy review tất cả và trả lời 9 câu hỏi pending còn lại trong `PENDING-QUESTIONS.md` trước khi bắt đầu code.
