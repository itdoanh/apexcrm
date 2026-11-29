# 06. MA TRẬN CÔNG NGHỆ CHI TIẾT & STACK RECOMMENDATION

**Mục tiêu:** Quy định ngôn ngữ, cơ sở dữ liệu, giao thức cho từng phân hệ; Tích hợp công nghệ tiên tiến (HTTP/3, gRPC, WebGPU, WASM)

---

## 1. MA TRẬN NGÔN NGỮ, DATABASE, GIAO THỨC THEO TỪNG PHÂN HỆ

### 1.1 Bảng Chính (Giai đoạn 1 Core)

| # | Phân hệ / Microservice | Ngôn ngữ Chính | DB Primary | DB Cache/Index | Giao thức & Vai trò |
|---|----------------------|----------------|-----------|----------------|-------------------|
| **1** | **Edge Gateway & BFF** (OAuth2, Rate Limit, Dual Portal Router) | **Envoy Proxy** (Lua scripts)<br>+ **Go 1.24+** (Custom BFF) | Valkey (Redis 8) | — | **HTTP/3 (QUIC)** ngoài → **gRPC (mTLS)** trong; Tách cổng Admin & Business |
| **2** | **IAM & Org Hierarchy** (Tài khoản, 6 cấp `ltree`, Link mời, Bootstrap) | **Go 1.24+** | PostgreSQL 17 (`ltree` + GiST) | Valkey: Org path cache | **gRPC / Connect-RPC**; Kafka: `crm.iam.*` events |
| **3** | **Lead CRUD & Ingestion** (Thêm/sửa/xem, Excel/CSV, Webhooks) | **Go 1.24+** | PostgreSQL 17 | MinIO/S3: File Excel | **HTTP/3 REST** (Webhook) + **gRPC**; Goroutine batch process |
| **4** | **Distribution Engine** (Chia đều/Weighted, Khóa/Xuyên tầng) | **Rust** (`apex-routing-rs`) | PostgreSQL 17 (`distribution_policies`) | Valkey: SWRR pointer, Policy cache | **Kafka Consumer** + **gRPC**; Zero-GC SWRR < 0.5ms/lead |
| **5** | **Data Pool Engine** (Kho số, Tìm kiếm/Sắp xếp, Rate limit 10/1h) | **Rust** (`apex-pool-rs`) | PostgreSQL 17 (Partial Index) | Valkey: Lua Rate Limit, Cooldown | **gRPC** + **Kafka**; Atomic Claim, Anti-hoarding |
| **6** | **SLA & Automation Worker** (Trạng thái động, Đếm, Thu hồi) | **Rust** (`apex-sla-rs`) | Valkey (ZSET Delay Queue) | PostgreSQL: Verify status_version | **Kafka Consumer**; < 100MB RAM cho 100k hẹn giờ |
| **7** | **Notification Center** (7 nhóm, 3 tầng config, Digest Aggregator) | **Rust** (Aggregator)<br>+ **Go** (WebTransport Hub) | PostgreSQL 17 (Partitioned) | Valkey: Unread badges, Pub/Sub | **WebTransport (HTTP/3)** + **WebSocket fallback** + Kafka |
| **8** | **Audit Log Pipeline** (100% thao tác, Visual JSON Diff) | **Go** (Outbox Relay)<br>+ **Rust** (Batch Consumer) | PostgreSQL Outbox | ClickHouse (MergeTree) | **Kafka** → **ClickHouse** Binary; APPEND-ONLY, 1B rows < 200ms |
| **9** | **HR, Ops, Admin** (Nhân sự, Tranh chấp, Giám sát, Tài sản) | **Go 1.24+** | PostgreSQL 17 | MinIO/S3: Ghi âm, Hợp đồng | **gRPC / Connect-RPC**; Row-level security PII |

### 1.2 Phân Tích Chi Tiết Từng Phân Hệ

#### Phân Hệ 1: Edge Gateway & BFF

```
┌─── External Traffic (HTTP/3, TLS 1.3) ───┐
│                                           │
├─── Envoy Proxy (Lua Rate Limiting) ───┤
│  • IP geolocation & DDoS protection    │
│  • JWT token validation & refresh      │
│  • Routing: /admin/* vs /api/*         │
│                                           │
└─── Go BFF (gRPC <-> REST) ──────────────┘
   • Transform REST → gRPC call
   • Inject tenant_id from org_path
   • Audit logging layer 1

Database:
  Valkey (Redis 8):
    - JWT Blacklist (token_version)
    - Rate limit buckets
    - Session metadata

Giao thức:
  - Incoming: HTTP/3 (QUIC)
  - Internal: gRPC (HTTP/2 mTLS)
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
  - Phân bổ 1 lead: < 0.5ms (Rust + Redis Lua)
  - 100 lead/s = < 50ms total
  - Memory < 100MB (tất cả policy cache & state)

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
    db.update_lead(&lead).await?;
    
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
      
      // Dùng ZPOPMIN (atomic pop) thay vì ZRANGEBYSCORE + ZREM.
      // Lý do: nhiều worker chạy song song sẽ cùng đọc được 1 item
      // (race condition) -> thực thi trùng action. ZPOPMIN chỉ 1 worker lấy được.
      while let Some(item) = redis.zpop_min("sla:queue", now).await? {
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
```

#### Phân Hệ 7: Notification Center (Rust + Go)

```
Rust (Digest Aggregator):
  - Mỗi 60s quét notification_events
  - Gom theo (user_id, event_code)
  - Tạo Notification digest
  - Phát Kafka event

Go (WebTransport Hub):
  - Nhận WebTransport connections (HTTP/3)
  - Fallback WebSocket (HTTP/2)
  - Fan-out từ Kafka consumer
  - Real-time delivery

Database:
  PostgreSQL 17 Partitioned (tháng):
    - user_notifications
    - notification_policies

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

#### Phân Hệ 8: Audit Log Pipeline (Go + Rust)

```
Go (Outbox Relay):
  - Polling PostgreSQL outbox table
  - Publish to Kafka (crm.audit.events)
  - Exactly-once semantics

Rust (Batch Consumer):
  - Consume từ Kafka
  - Batch insert vào ClickHouse
  - Nén + tối ưu

Database:
  PostgreSQL 17 (Outbox):
    - outbox_audit_events (ghi trong CÙNG transaction với nghiệp vụ - Zero-Omission)

  ClickHouse (OLAP):
    - audit_log (MergeTree, PARTITION BY toYYYYMM(occurred_at))
    - Query: 1 tỷ dòng < 200ms

Giao thức:
  - Kafka: crm.audit.events  (1 topic duy nhất, phân biệt bằng trường event_type trong payload)
  - ClickHouse Native Binary

Hiệu năng:
  - Outbox poll: Mỗi 5s
  - Kafka throughput: 100k event/s
  - ClickHouse compression: 8-10x
```

**Schema Outbox (PostgreSQL 17) - Zero-Omission:**

```sql
CREATE TABLE outbox_audit_events (
  id BIGSERIAL PRIMARY KEY,
  event_id UUID NOT NULL DEFAULT gen_random_uuid(),
  event_type VARCHAR(60) NOT NULL,     -- USER_APPROVED, LEAD_CLAIMED, POLICY_UPDATED, SLA_RECLAIM...
  actor_id UUID,
  actor_type VARCHAR(20),              -- ADMIN | BUSINESS_USER | SYSTEM
  actor_org_path ltree,
  request_id UUID,
  ip_address INET,
  user_agent TEXT,
  entity_type VARCHAR(40),             -- LEAD | USER | POLICY | SLA_RULE | NOTIFICATION
  entity_id VARCHAR(64),
  before_state JSONB,
  after_state JSONB,
  changed_fields TEXT[],
  latency_ms INT,
  occurred_at TIMESTAMP NOT NULL DEFAULT NOW(),
  published_at TIMESTAMP,              -- NULL = chưa publish
  INDEX idx_unpublished (published_at) WHERE published_at IS NULL,
  INDEX idx_occurred (occurred_at DESC)
);
```

**Schema ClickHouse (Audit Inspector):**

```sql
CREATE TABLE audit_log (
  occurred_at DateTime64(3, 'Asia/Ho_Chi_Minh'),
  event_id UUID,
  event_type LowCardinality(String),
  actor_id UUID,
  actor_type LowCardinality(String),
  actor_org_path String,
  request_id UUID,
  ip_address IPv4,
  user_agent String,
  entity_type LowCardinality(String),
  entity_id String,
  before_state String,                 -- JSON string
  after_state String,
  changed_fields Array(String),
  latency_ms UInt32
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (actor_type, actor_id, occurred_at)
TTL occurred_at + INTERVAL 7 YEAR;     -- Bất biến 7 năm (quy định kế toán)
```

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
  - apex-notification-hub:1.0
  - apex-audit-consumer:1.0
  - apex-gateway-bff:1.0          <- BFF/Edge (mục 1.1 #1)
  - apex-finance-rs:1.0           <- Phase 2: Finance & 3-Stream Commission
  - apex-chat-rs:1.0              <- Phase 3: Internal Messaging
  - apex-mobile-core (Rust crate, không phải container - build thành lib cho iOS/Android)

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

- [ ] **Envoy Proxy** + **Go BFF** (Edge Gateway)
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
