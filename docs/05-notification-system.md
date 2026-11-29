# 05. HỆ THỐNG THÔNG BÁO ĐA TẦNG & TRUNG TÂM THÔNG BÁO

**Mục tiêu:** Thiết kế 7 nhóm thông báo, 3 tầng cấu hình, cơ chế Digest chống spam

---

## 1. 7 NHÓM THÔNG BÁO & PHÂN LOẠI

### 1.1 Bảng Phân loại Thông báo

| # | Nhóm | Mã | Đối tượng | Kịch bản | Tính bắt buộc |
|---|------|----|---------|---------|----|
| **1** | Toàn hệ thống | `SYSTEM_GLOBAL` | System Admin → Tất cả cây CEO | Quy định bảo mật mới, thay đổi tính năng CRM | Bắt buộc (MANDATORY) |
| **2** | Bảo trì & Cập nhật | `SYSTEM_MAINTENANCE` | System Admin → Tất cả người dùng | Hẹn lịch bảo trì, thông báo nâng cấp | Bắt buộc (MANDATORY) |
| **3** | Nội bộ Công ty | `COMPANY_ANNOUNCEMENT` | CEO/GĐ/HR → Toàn cây hoặc chọn lọc | Chính sách thưởng, lịch nghỉ, vinh danh | Tùy người gửi & người nhận |
| **4** | Data & Phân bổ | `DATA_DISTRIBUTION` | Hệ thống Routing → Quản lý & Sale | Có data mới, tự động chia, Lead mới được giao | Cấu hình 3 tầng (Admin/Cấp trên/Cá nhân) |
| **5** | Lương & Hoa hồng | `PAYROLL_COMMISSION` | Hệ thống Finance → Nhân sự | Hoa hồng mới, chốt lương, điều chỉnh | Mặc định Bật (có thể tắt) |
| **6** | Nhân sự & Phê duyệt | `HR_APPROVAL` | IAM Engine → Admin, HR, Quản lý | TK mới chờ duyệt, nhân sự nghỉ việc | Bắt buộc |
| **7** | SLA & Giám sát | `SLA_COMPLIANCE` | SLA Worker / Ops → Sale, Quản lý | Data sắp hết hạn, bị thu hồi, hết Cooldown | Bắt buộc thu hồi, tùy thông báo |

### 1.2 Chi Tiết Từng Nhóm

#### Nhóm 1: Toàn Hệ thống (SYSTEM_GLOBAL)

```
Ví dụ:
- "Quy định mới: Từ 01/12 trở đi, không được gom số quá 48h"
- "Tính năng mới: Các số bị từ chối nghe 3 lần sẽ được nâng lên 'Không quan tâm'"
- "Thông báo an ninh: Phát hiện 5 account login bất thường từ IP lạ"

Quyền Cấu hình:
- ✅ System Admin phát
- ❌ Không được tắt (MANDATORY)
- ✅ Người dùng chỉ xem thôi
```

#### Nhóm 2: Bảo trì & Cập nhật (SYSTEM_MAINTENANCE)

```
Ví dụ:
- "Bảo trì hệ thống Thứ 7 23:00-02:00, hệ thống sẽ không khả dụng"
- "Nâng cấp phiên bản v2.1 → v2.2, một số tính năng thay đổi"
- "Hoàn tất bảo trì thành công"

Quyền Cấu hình:
- ✅ System Admin lên kế hoạch & phát
- ❌ Không được tắt (MANDATORY)
- ✅ Hiển thị banner đếm ngược ở top trang
- ⏱️ Có hạn thời gian (tự xóa sau bảo trì)
```

#### Nhóm 3: Nội bộ Công ty (COMPANY_ANNOUNCEMENT)

```
Ví dụ từ CEO:
- "Đạt mục tiêu tháng 11, thưởng ngay 10 triệu cho toàn công ty"
- "Từ ngày 02/12 kỳ nghỉ Tết bắt đầu từ 15/12"
- "Vinh danh Top 5 Sales: Trần Văn A, Lê Thị B, ..."

Quyền Cấu hình:
- ✅ CEO → gửi toàn cây
- ✅ GĐ Khối → gửi khối con
- ✅ Trưởng phòng → gửi phòng con
- ⚙️ Cấp trên set: Bắt buộc hay Tùy chọn?
- ⚙️ Cá nhân set: Tắt âm thanh, nhưng vẫn thấy badge
```

#### Nhóm 4: Data & Phân bổ (DATA_DISTRIBUTION)

**4A: Có data mới chờ chia (MANUAL_DATA_ARRIVED)**
```
Ví dụ:
- "Có 25 lead mới chờ bạn phân bổ thủ công"
- "Nguồn Facebook BMDTHH: 50 lead mới vừa đổ về"

Kích hoạt:
- Khi Policy.routing_mode = MANUAL
- Lead được gán vào "Hộp chờ chia" của Trưởng phòng/Ban/GĐ

Cấu hình 3 tầng:
- Admin: Cấu hình default toàn hệ thống
- Cấp trên: Có thể tắt/bật cho cấp dưới
- Cá nhân: Có thể chọn tức thời hay Digest 5/15/30 phút
```

**4B: Dữ liệu được tự động chia (AUTO_DATA_DISTRIBUTED)**
```
Ví dụ:
- "Hệ thống vừa tự động chia 145 lead nguồn Facebook xuống 4 Phòng KD"
- "Ban KD MN nhận 36 lead từ chiến dịch BMDTHH tháng 11"

Kích hoạt:
- Khi Policy.routing_mode = AUTO_ROUND_ROBIN hoặc AUTO_WEIGHTED
- Lead được phân bổ tự động xuống nút con

Cấu hình:
- ⚙️ Admin: Chế độ Realtime hay Digest?
- ⚙️ Cấp trên: Có thể khóa tính năng thông báo cho cấp dưới
- ⚙️ Cá nhân: Tức thời / Digest / Tắt âm
```

**4C: Được nhận lead cá nhân mới (LEAD_ASSIGNED_TO_ME)**
```
Ví dụ:
- "Bạn vừa được nhận 1 lead: 0901234567 – Gọi ngay trong 5 phút vàng!"
- "5 lead vừa được chia cho bạn: Khách nam, học F&B"

Kích hoạt:
- Trưởng nhóm/Ban chia thủ manual
- Hệ thống tự động chia (last level)
- Sale nhận từ Kho số

Cấu hình:
- ⚙️ **Luôn REALTIME** (tức thời) vì cấp thiết
- ⚙️ Âm thanh/Chuông **mặc định BẬT** (Sales phải nghe)
- ⚙️ Cá nhân: Chỉ có thể chọn âm thanh (loại chuông, volume)
```

#### Nhóm 5: Lương & Hoa hồng (PAYROLL_COMMISSION)

```
Ví dụ:
- "Hoa hồng khóa học BMDTHH: +150.000đ (11/11)"
- "Hoa hồng khách đạt điều kiện (CPA): +250.000đ (11/12)"
- "Bảng lương tháng 11 đã được chốt: 25.000.000đ (gồm hoa hồng)"
- "Điều chỉnh hoa hồng: -50.000đ do tranh chấp Lead (11/13)"

Quyền Cấu hình:
- ⚙️ Hoa hồng lẻ: Mặc định Bật, Cá nhân có thể tắt
- ⚙️ Chốt lương tháng: **Luôn Bắt buộc** (không được tắt)
- ⚙️ Điều chỉnh/Clawback: **Luôn Bắt buộc** (cảnh báo quan trọng)
```

#### Nhóm 6: Nhân sự & Phê duyệt (HR_APPROVAL)

```
Ví dụ cho Trưởng phòng:
- "TK mới chờ duyệt Bước 1: Phạm Minh C (email@gmail.com)"

Ví dụ cho HR:
- "TK chờ cấp Mã NV: Phạm Minh C, Level 6.2"

Ví dụ cho GĐ/HR:
- "Nhân viên Trần Văn A vừa nghỉ việc, bạn cần bàn giao Data tồn"

Quyền Cấu hình:
- ⚙️ **Bắt buộc** cho tất cả cấp có quyền duyệt
- ⚙️ Người dùng thường: Không thấy
```

#### Nhóm 7: SLA & Giám sát (SLA_COMPLIANCE)

```
Ví dụ cho Sale:
- "Lead #123 đang chăm sóc 7 ngày không cập nhật, hãy gọi lại"
- "Không nghe máy lần 2, hãy gọi lại sau 24h"
- "Lead #456 vừa bị hệ thống thu hồi về Kho Phòng do quá hạn SLA"

Ví dụ cho Trưởng nhóm:
- "2 Sale trong nhóm vừa vượt quá cooldown Kho số, chờ 1h mới lấy được"

Ví dụ cho Ops:
- "Phát hiện Sale X gom 50 lead chưa gọi, bạn có thể khóa quyền Kho"

Quyền Cấu hình:
- ⚙️ Thu hồi & Điều hành: **Bắt buộc**
- ⚙️ Thông báo SLA cảnh báo: Cá nhân chọn (tức thời / Digest / Tắt)
```

---

## 2. CƠ CHẾ 3 TẦNG CẤU HÌNH THÔNG BÁO

### 2.1 Sơ Đồ 3 Tầng

```
                    [TẦNG 1]
            SYSTEM ADMIN POLICY
        (Cấu hình toàn hệ thống + Lock)
                        │
        ┌───────────────┴───────────────┐
        │ Nếu Admin không lock_subordinate? │
        │                               │
        ▼                               │
    [TẦNG 2]                            │
 ANCESTOR POLICY                        │
(CEO/GĐ cấu hình cho cấp dưới)      │
  - Bật/Tắt từng loại thông báo       │
  - Tắt âm thanh, Chế độ Digest       │
  - Có thể lock_subordinate_override   │
        │                               │
        ├─ Nếu không bị lock ──────────┘
        │                               
        ▼                               
    [TẦNG 3]                            
 PERSONAL PREFERENCE                    
(Cá nhân chọn tùy thích)                
  - Realtime / Digest 5/15/30m / Off   
  - Âm thanh / Rung / Im lặng          
  - Ghim thông báo quan trọng          
```

### 2.2 Bảng Lưu Trữ Chính Sách

```sql
CREATE TABLE notification_policies (
  id BIGINT PRIMARY KEY,
  
  -- Phạm vi cấu hình
  scope_type VARCHAR(50),               -- GLOBAL_ADMIN | ORG_NODE_ANCESTOR | USER_PERSONAL
  defined_by_actor_id UUID,
  defined_by_level VARCHAR(20),         -- L1, L2, L3...
  target_org_path ltree,                -- Nếu scope = ORG_NODE_ANCESTOR
  target_user_id UUID,                  -- Nếu scope = USER_PERSONAL
  
  -- Loại thông báo
  event_code VARCHAR(100),              -- MANUAL_DATA_ARRIVED, LEAD_ASSIGNED_TO_ME, ...
  
  -- Trạng thái
  is_enabled BOOLEAN DEFAULT TRUE,
  delivery_mode VARCHAR(50),            -- REALTIME | DIGEST_5M | DIGEST_15M | DIGEST_HOURLY | OFF
  
  -- Các kênh
  channels JSONB,                       -- {in_app: true, sound: true, web_push: false, ...}
  
  -- Khóa cấp dưới
  lock_subordinate_override BOOLEAN,    -- Cấp dưới có được sửa không?
  
  created_at TIMESTAMP,
  updated_at TIMESTAMP,
  
  -- NULL-safe uniqueness: dùng COALESCE để tránh Postgres cho phép trùng lặp
  -- khi target_org_path / target_user_id là NULL (NULL <> NULL trong UNIQUE constraint).
  CONSTRAINT uq_notification_policy UNIQUE (
    scope_type, event_code, defined_by_actor_id,
    COALESCE(target_org_path::text, '-'),
    COALESCE(target_user_id::text, '-')
  )
);

-- Bảng Thông báo Toàn hệ thống (Fan-out on Read)
CREATE TABLE notification_broadcasts (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  
  category VARCHAR(100),                -- SYSTEM_GLOBAL, SYSTEM_MAINTENANCE, ...
  target_scope VARCHAR(50),             -- GLOBAL | TREE | ORG_SUBTREE | DEPT_FUNCTION
  target_org_path ltree,                -- Nếu scope = TREE/ORG_SUBTREE
  target_department_function VARCHAR(50), -- Nếu scope = DEPT_FUNCTION
  
  title VARCHAR(500),
  body_markdown TEXT,                   -- Markdown để render flexible
  attachments_json JSONB,               -- {icon, images, links}
  
  priority VARCHAR(20),                 -- CRITICAL, HIGH, NORMAL, LOW
  starts_at TIMESTAMP,
  expires_at TIMESTAMP,
  
  created_by_admin_id UUID,
  created_at TIMESTAMP DEFAULT NOW(),
  
  INDEX idx_expires (expires_at),
  INDEX idx_target_scope (target_scope)
);

-- Bảng Thông báo Cá nhân (Fan-out on Write)
-- Ghi chú Partitioning: bảng này CHƯA partition trong Phase 1 (volume ước tính
-- < 5 triệu dòng/năm → 1 bảng + 3 index là đủ, truy vấn theo recipient + created_at
-- đã được index idx_recipient_created).
-- Khi vượt ~20 triệu dòng: chuyển sang PARTITION BY RANGE (created_at) theo tháng.
-- Lưu ý khi partition: khóa chính phải chứa cột partition -> dùng
--   PRIMARY KEY (id, created_at) và bỏ REFERENCES tới users (dùng FK riêng qua trigger hoặc
--   app-layer validation) để tuân thủ ràng buộc của PostgreSQL.
CREATE TABLE user_notifications (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),   -- UUIDv7 sinh ở app layer (sort theo thời gian)
  
  recipient_user_id UUID REFERENCES users(id),
  category VARCHAR(100),
  event_code VARCHAR(100),
  
  priority VARCHAR(20),
  title VARCHAR(500),
  summary TEXT,
  
  payload_json JSONB,                   -- {action_url, lead_id, batch_count, ...}
  
  is_read BOOLEAN DEFAULT FALSE,
  read_at TIMESTAMP,
  is_pinned BOOLEAN DEFAULT FALSE,
  
  created_at TIMESTAMP DEFAULT NOW(),
  
  INDEX idx_recipient_created (recipient_user_id, created_at DESC),
  INDEX idx_is_read (is_read),
  INDEX idx_category (category)
);

-- Bảng đánh dấu đã đọc cho thông báo Broadcast (Fan-out on Read)
-- Chỉ ghi 1 dòng khi user thực sự bấm đọc, thay vì nhân bản thông báo cho 5.000 user.
CREATE TABLE notification_broadcast_reads (
  broadcast_id UUID NOT NULL REFERENCES notification_broadcasts(id),
  user_id UUID NOT NULL REFERENCES users(id),
  read_at TIMESTAMP DEFAULT NOW(),
  PRIMARY KEY (broadcast_id, user_id),
  INDEX idx_user_read (user_id, read_at DESC)
);

-- Bảng Dòng sự kiện cho Digest Aggregator
CREATE TABLE notification_events (
  id BIGINT PRIMARY KEY,
  
  event_code VARCHAR(100),
  user_id UUID,
  org_node_id BIGINT,
  
  event_data JSONB,                     -- Dữ liệu chi tiết event
  event_timestamp TIMESTAMP,
  
  aggregated_into_notification_id UUID,  -- Nếu đã được gộp vào notification
  discarded_at TIMESTAMP,                -- Nếu bị bỏ qua do policy = OFF (tránh quét lại)
  
  INDEX idx_event_code_user (event_code, user_id, event_timestamp DESC),
  INDEX idx_aggregated (aggregated_into_notification_id),
  INDEX idx_pending (aggregated_into_notification_id, discarded_at, event_timestamp)
);

-- Bảng Đếm Unread
CREATE TABLE user_notification_unread_counts (
  user_id UUID PRIMARY KEY REFERENCES users(id),
  
  total_unread INT DEFAULT 0,
  data_unread INT DEFAULT 0,
  payroll_unread INT DEFAULT 0,
  system_unread INT DEFAULT 0,
  company_unread INT DEFAULT 0,
  hr_sla_unread INT DEFAULT 0,
  
  updated_at TIMESTAMP DEFAULT NOW()
);
```

### 2.3 Luồng Policy Resolution

**Khi Thông báo được tạo ra, hệ thống tính:**

```
Input: event_code = "MANUAL_DATA_ARRIVED", user_id = "user_123"

Step 1: Lấy User & Org Path
  user = SELECT * FROM users WHERE id = "user_123"
  → user.org_path = "t1.d2.b3.p4.g5"

Step 2: Truy ngược từ Root tìm Ancestor Policy
  ancestor_policies = SELECT * FROM notification_policies
    WHERE scope_type = "ORG_NODE_ANCESTOR"
      AND event_code = "MANUAL_DATA_ARRIVED"
      AND target_org_path IN (
        't1',                   -- CEO
        't1.d2',                -- GĐ
        't1.d2.b3',             -- Ban
        't1.d2.b3.p4',          -- Phòng
        't1.d2.b3.p4.g5'        -- Nhóm
      )
      AND is_enabled = TRUE
    ORDER BY nlevel(target_org_path) DESC  -- chính sách gần nhất (sâu nhất) ưu tiên
  LIMIT 1;
  
  Nếu tìm thấy ancestor_policy:
    - Kiểm tra lock_subordinate_override = TRUE?
      → Cấp dưới KHÔNG được override → Dùng ancestor_policy
    - Nếu FALSE:
      → Cấp dưới ĐƯỢC override → Tiếp tục Step 3

Step 3: Lấy Personal Policy
  personal_policy = SELECT * FROM notification_policies
    WHERE scope_type = "USER_PERSONAL"
      AND target_user_id = "user_123"
      AND event_code = "MANUAL_DATA_ARRIVED"
    LIMIT 1;
  
  Nếu tìm thấy:
    effective_policy = personal_policy  ← Dùng cấp nhân
  Nếu không:
    effective_policy = ancestor_policy (hoặc admin default)

Step 4: Lấy Global Admin Policy
  admin_policy = SELECT * FROM notification_policies
    WHERE scope_type = "GLOBAL_ADMIN"
      AND event_code = "MANUAL_DATA_ARRIVED"
    LIMIT 1;
  
  Nếu admin_policy.lock_subordinate_override = TRUE:
    effective_policy = admin_policy  (Override tất cả)

Output: effective_policy
  ├─ delivery_mode: "DIGEST_5M"
  ├─ channels: {in_app: true, sound: true, web_push: false}
  └─ Hệ thống sẽ: Gom thông báo 5 phút rồi mới gửi, có âm thanh, không web push
```

---

## 3. CÔNG CỤ GOM THÔNG BÁO (Digest Aggregator)

### 3.1 Vấn đề: Bão Thông báo

```
Scenario:
  Marketing đẩy 300 lead trong 2 phút
  → Nếu tạo 300 thông báo tức thời
  → Trưởng phòng nhận 300 chuông liên tiếp trong 2 phút
  → Giao diện bị treo, Trưởng phòng bị điều điên

Giải pháp = Digest Aggregator
```

### 3.2 Luồng Digest

**Mode: REALTIME (Không gom)**
```
1. Lead được tạo → Kafka event
2. Backend phát hiện event_code = "LEAD_ASSIGNED_TO_ME"
3. Tạo thông báo tức thời → Lưu DB
4. Push notification → WebSocket gửi tức thì
5. Frontend nhận → Chuông rung ngay

⚠️ REALTIME: KHÔNG ghi vào notification_events.
   Nếu ghi, Aggregator sẽ gom lần 2 → sinh thông báo trùng.
   Mọi event đã xử lý REALTIME phải được đánh dấu "delivered" ngay.
```

**Mode: DIGEST_5M (Gom 5 phút)**
```
1. Lead được tạo #1 → Kafka event
2. Backend kiểm tra Policy → delivery_mode = DIGEST_5M
3. Lưu vào bảng notification_events (chưa tạo notification chính thức)
4. Rust Aggregator Worker quét mỗi 1 phút (< 1 phút cost):
   SELECT * FROM notification_events
   WHERE event_code = "MANUAL_DATA_ARRIVED"
     AND user_id = $user
     AND aggregated_into_notification_id IS NULL
     AND event_timestamp >= NOW() - 5 minutes
5. Nếu gom được 3 events:
   - Tạo 1 Notification chính thức:
     "Phòng Marketing: 28 lead mới chờ bạn chia (Nguồn Facebook BMDTHH: 15, Zalo: 13)"
   - Lưu notification_events.aggregated_into_notification_id = notification.id
6. Push notification 1 cái duy nhất
```

**Mode: OFF (Tắt)**
```
1. Event vẫn được log vào notification_events
2. Nhưng KHÔNG tạo notification chính thức
3. Frontend vẫn có thể xem ở mục "Hoạt động" (Activity Log)
```

**Vấn đề "event mồ côi" (orphan) cần xử lý:**
Aggregator chỉ quét event trong cửa sổ thời gian của chính policy.
Event nằm ngoài cửa sổ sẽ không bao giờ được gom, dẫn đến mất thông báo.
1. Aggregator phải quét theo **cửa sổ tối thiểu** (ví dụ `NOW() - interval '2 hours'`) để bắt được event mồ côi.
2. Nếu quét thấy event đã quá hạn cửa sổ gom → tạo thông báo ngay lập tức với số lượng thực tế.
3. Nếu event thuộc chế độ OFF → đánh dấu `discarded_at` để không quét lại vô hạn.

### 3.3 Rust Aggregator (Pseudocode)

```rust
// apex-sla-rs / notification-aggregator
pub async fn digest_aggregation_worker() {
  loop {
    // Mỗi 60 giây
    sleep(Duration::from_secs(60)).await;
    
    // Lấy danh sách (user, event_code) cần gom
    let pending_events = db.query(
      "SELECT DISTINCT user_id, event_code FROM notification_events
       WHERE aggregated_into_notification_id IS NULL
         AND discarded_at IS NULL
         AND event_timestamp >= NOW() - interval '2 hours'
       GROUP BY user_id, event_code
       HAVING COUNT(*) > 1"
    ).await?;
    
    for (user_id, event_code) in pending_events {
      // Lấy Policy của user này
      let policy = compute_notification_policy(user_id, event_code).await?;
      
      if policy.delivery_mode == DeliveryMode::Off {
        // Đánh dấu discarded để không quét lại vô hạn
        db.execute(
          "UPDATE notification_events SET discarded_at = NOW()
           WHERE user_id = $1 AND event_code = $2
             AND aggregated_into_notification_id IS NULL AND discarded_at IS NULL",
          user_id, event_code
        ).await?;
        continue;
      }
      
      // Gom event theo cửa sổ thời gian
      let time_window = match policy.delivery_mode {
        DeliveryMode::Realtime => Duration::from_secs(0),  // Không gom
        DeliveryMode::Digest5M => Duration::from_secs(300),
        DeliveryMode::Digest15M => Duration::from_secs(900),
        DeliveryMode::DigestHourly => Duration::from_secs(3600),
      };
      
      let events = db.query(
        "SELECT * FROM notification_events
         WHERE user_id = $1
           AND event_code = $2
           AND aggregated_into_notification_id IS NULL
           AND event_timestamp >= NOW() - $3::interval",
        user_id, event_code, time_window
      ).await?;
      
      if events.is_empty() {
        continue;
      }
      
      // Tạo Notification Digest
      let digest_summary = match event_code {
        "MANUAL_DATA_ARRIVED" => {
          let count = events.len();
          let sources: Vec<String> = events
            .iter()
            .filter_map(|e| e.payload["source_name"].as_str())
            .collect();
          format!("{} lead mới chờ chia (Nguồn: {})", count, sources.join(", "))
        },
        "AUTO_DATA_DISTRIBUTED" => {
          let count = events.iter()
            .filter_map(|e| e.payload["lead_count"].as_i64())
            .sum::<i64>();
          format!("Hệ thống vừa tự động chia {} lead", count)
        },
        _ => format!("{} sự kiện {}", events.len(), event_code),
      };
      
      let notification = UserNotification {
        id: generate_uuid_v7(),
        recipient_user_id: user_id,
        category: policy.category.clone(),
        event_code: event_code.clone(),
        title: digest_summary.clone(),
        summary: digest_summary,
        priority: "NORMAL".to_string(),
        payload_json: json!({
          "action_url": format!("/distribution/queue"),
          "batch_count": events.len(),
          "individual_events": events.len(),
        }),
        is_read: false,
        is_pinned: false,
        created_at: Utc::now(),
      };
      
      // Lưu Notification
      db.insert(&notification).await?;
      
      // Ghi vào notification_events rằng đã được gom
      db.execute(
        "UPDATE notification_events
         SET aggregated_into_notification_id = $1
         WHERE user_id = $2 AND event_code = $3
           AND aggregated_into_notification_id IS NULL
           AND event_timestamp >= NOW() - $4::interval",
        notification.id, user_id, event_code, time_window
      ).await?;
      
      // Push notification
      push_notification(user_id, &notification, &policy).await?;
      
      // Phát Kafka event (để frontend listener)
      kafka.send(
        "crm.notifications.created",
        NotificationCreatedEvent {
          notification_id: notification.id,
          user_id,
          event_code: event_code.clone(),
          created_at: Utc::now(),
        }
      ).await?;
    }
  }
}
```

---

## 4. TRUNG TÂM THÔNG BÁO (Notification Center UI)

### 4.1 Bố Cục 2 Cột

```
┌─────────────────────────────────────────────────────────────┐
│ [🔔 Thông báo] [< Back]                       [⚙️ Cài đặt] │
├──────────────────┬──────────────────────────────────────────┤
│ DANH SÁCH        │ CHI TIẾT                                 │
│ (Master)         │ (Detail)                                 │
├──────────────────┼──────────────────────────────────────────┤
│ 📌 Tabs:         │ ┌────────────────────────────────────┐  │
│ • Tất cả (28)    │ │ ☐ [📌] [👁] Data chờ chia (Digest)   │
│ • Chưa đọc (3)   │ │                                    │  │
│ • Data (8)       │ │ Phòng Marketing: 28 lead mới       │  │
│ • Lương (5)      │ │ chờ bạn phân bổ thủ công           │  │
│ • Công ty (2)    │ │                                    │  │
│ • Hệ thống (10)  │ │ Nguồn:                             │  │
│ • SLA (12)       │ │ • Facebook BMDTHH: 15 lead         │  │
│                  │ │ • Zalo OA: 13 lead                 │  │
│ 🔍 Tìm kiếm...   │ │                                    │  │
│                  │ │ [Đi tới Phân bổ dữ liệu]           │  │
│ ┌──────────────┐ │ │                                    │  │
│ │ ☐ Chủ đề 1   │ │ │ Thời gian: 11:30 (hôm nay)       │  │
│ │ ☐ Chủ đề 2   │ │ │                                    │  │
│ │ ☑ Chủ đề 3   │ │ └────────────────────────────────────┘  │
│ │ ☐ Chủ đề 4   │ │ [Đánh dấu chưa đọc] [Ghim]          │
│ │ ☐ Chủ đề 5   │ │ [Xóa]                               │
│ ├──────────────┤ │                                        │
│ │ [< 1 2 >]    │ │                                        │
│ │ [Chọn tất cả] │ │                                        │
│ └──────────────┘ │                                        │
│                  │                                        │
└──────────────────┴──────────────────────────────────────────┘
```

### 4.2 Tab Cài đặt Thông báo

```
┌──────────────────────────────────────────────────┐
│ [⚙️ Cài đặt Thông báo]        [< Quay lại]     │
├──────────────────────────────────────────────────┤
│                                                  │
│ [I] Những mục này bị khóa bởi Tổng Giám đốc    │
│ ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━ │
│                                                  │
│ ☑ Thông báo Hệ thống         [🔒 Bắt buộc]   │
│   Thông báo an ninh, bảo trì, quy định hệ thống │
│                                                  │
│ ☑ Có Data mới chờ chia                         │
│   ◉ Realtime   ○ Digest 5m   ○ Digest 15m    │
│   ☑ Âm thanh   ☑ Rung        ☑ Thông báo app  │
│                                                  │
│ ☑ Dữ liệu được tự động chia                     │
│   ◉ Realtime   ○ Digest 5m   ○ Digest 15m    │
│   ☐ Âm thanh   ☑ Rung        ☑ Thông báo app  │
│   [!] Khóa bởi CEO: Chế độ Digest 15m bắt buộc │
│                                                  │
│ ☑ Được nhận lead cá nhân                        │
│   ◉ Realtime   ○ Digest 5m   ○ Digest 15m    │
│   ☑ Âm thanh   ☑ Rung        ☑ Thông báo app  │
│   [!] Âm thanh luôn BẬT (không được tắt)       │
│                                                  │
│ ☑ Hoa hồng & Lương                              │
│   ◉ Realtime   ○ Digest 5m   ○ Digest 15m    │
│   ☑ Âm thanh   ☑ Rung        ☑ Thông báo app  │
│   [!] Thông báo chốt lương: Bắt buộc            │
│                                                  │
│ ☑ Thông báo Công ty nội bộ                      │
│   ◉ Realtime   ○ Digest 5m   ○ Digest 15m    │
│   ☑ Âm thanh   ☐ Rung        ☑ Thông báo app  │
│   [!] Khóa bởi Trưởng phòng: Realtime bắt buộc │
│                                                  │
│ ☑ Cảnh báo SLA & Giám sát                       │
│   ◉ Realtime   ○ Digest 5m   ○ Digest 15m    │
│   ☐ Âm thanh   ☑ Rung        ☑ Thông báo app  │
│                                                  │
│ ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━ │
│                                                  │
│ [Quản lý quyền Thông báo cho cấp dưới]  (Nếu  │
│  bạn là cấp quản lý)                           │
│                                                  │
│ Tạo Luật cho: [Trưởng nhóm ▼]                  │
│                                                  │
│ Có Data mới chờ chia: ◉ Cho phép  ○ Khóa     │
│ Dữ liệu được tự động chia: ◉ Cho phép ○ Khóa │
│ ...                                             │
│ [Lưu Quyền]                                     │
│                                                  │
└──────────────────────────────────────────────────┘
```

---

## ✅ CHECKLIST HỆ THỐNG THÔNG BÁO

- [ ] Bảng **notification_policies** (3 scope: GLOBAL, ANCESTOR, PERSONAL)
- [ ] Bảng **notification_broadcasts** (Fan-out on Read)
- [ ] Bảng **user_notifications** (Fan-out on Write, Partitioned)
- [ ] Bảng **notification_events** (Buffer cho Aggregator)
- [ ] Luồng **Policy Resolution** động từ Root tới User
- [ ] **Rust Aggregator** (Digest 5m, 15m, 1h)
- [ ] API `GET /api/v1/notifications` (Master list)
- [ ] API `GET /api/v1/notifications/{id}` (Detail)
- [ ] API `POST /api/v1/notifications/{id}/read` (Mark read)
- [ ] API `POST /api/v1/notifications/{id}/pin` (Ghim)
- [ ] API `POST /api/v1/notifications/policies` (Cấu hình)
- [ ] API `GET /api/v1/notifications/unread-count` (Badge)
- [ ] WebSocket event `notif:created` (Real-time UI)
- [ ] Kafka event `crm.notifications.created`
- [ ] UI Notification Center (2 cột Master-Detail)
- [ ] Tab Cài đặt Thông báo (3 tầng Selector)
- [ ] Badge đếm chưa đọc theo danh mục

---

## 🎯 BƯỚC TIẾP THEO

1. **Realtime Mode:** Có cần dùng WebSocket/WebTransport hay HTTP Polling mỗi 10 giây đủ?
2. **FCM/APNs Push:** Phase 1 hay Phase 3 (cùng Mobile)?
3. **Markdown Body:** Có cần format rich text (bold, link, list) hay plain text đủ?

Sau khi confirm, tôi tiếp tục phần **06-technology-stack.md**.
