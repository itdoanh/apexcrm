# 04. KỸ THUẬT KHO SỐ ĐA TẦNG & BẢO MẬT ZERO-LEAKAGE

**Mục tiêu:** Thiết kế Kho số (Data Pool) an toàn tuyệt đối, chống rò rỉ SĐT thô qua API, chống IDOR/BOLA, chống spam/hoarding

---

## 1. KHÁI NIỆM KHO SỐ

### 1.1 Kho Số là gì?

**Định nghĩa:**
Kho số là **bộ sưu tập dữ liệu khách hàng được chia sẻ** mà nhân sự bị giới hạn:
- Chỉ lấy được **10 lead/giờ** (tùy cấp bậc)
- Không được lấy liên tục (cooldown 1 giờ sau 10 lead)
- Mỗi lead lấy được 1 lần duy nhất
- Không được nhìn được SĐT thô trước khi lấy (**Zero-Leakage**)

### 1.2 Lý do tồn tại Kho số

**Vấn đề nếu không có Kho số:**

```
Scenario 1: Nhân viên A thấy danh sách 1.000 lead với SĐT thật
  → A bấm "Export CSV" (hoặc DevTools soi API)
  → A có được 1.000 SĐT chưa gọi, bán cho đối thủ
  → Công ty mất doanh thu + rò rỉ dữ liệu

Scenario 2: Nhân viên B không gọi nhưng cứ lấy lead liên tục
  → "Hoarding" (gom số không gọi)
  → Các sale khác không được lấy lead mới
  → KPI chung bị ảnh hưởng
```

**Giải pháp = Kho số:**
- API **không bao giờ trả SĐT thô** trong JSON
- Giới hạn lấy **10 lead/1 giờ** (Rate Limit Atomic)
- Lấy được lead → Trả SĐT riêng → Database ghi nhận (Audit Log)
- Mọi lần lấy đều bị kiểm tra quyền (không phải của bạn → 403)

---

## 2. KIẾN TRÚC KHO SỐ ĐA TẦNG

### 2.1 Phân cấp Kho Số

Mỗi cấp tổ chức đều có **1 Kho riêng** chứa Lead của cấp đó:

```
CEO Level 1
  └─ Kho CEO (chứa tất cả Lead cấp)
     
GĐ Khối Level 2
  ├─ Kho GĐ (chứa Lead được chia cho GĐ)
  │
  └─ Ban Level 3
      ├─ Kho Ban (chứa Lead được chia cho Ban)
      │
      └─ Phòng Level 4
          ├─ Kho Phòng (chứa Lead được chia cho Phòng)
          │
          └─ Nhóm Level 5
              ├─ Kho Nhóm (chứa Lead được chia cho Nhóm)
              │
              └─ Sale Level 6
                  └─ **Sale sở hữu Lead cá nhân (không phải Kho)**
```

### 2.3 Bảng Lưu Trữ

```sql
-- Bảng Lead (mở rộng từ file 02)
CREATE TABLE leads (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),  -- UUIDv7 sinh ở tầng app (Rust: uuid v7)
  
  -- Liên hệ (Mã hóa)
  phone_encrypted BYTEA,                -- AES-256-GCM
  phone_hash VARCHAR(64),               -- HMAC-SHA256 (Blind Index)
  phone_masked VARCHAR(32),             -- 098****412 hoặc ***** ẩn hết
  
  -- Chủ sở hữu Hiện tại
  owner_user_id UUID,                   -- Sale hiện tại (nếu không trong kho)
  owner_org_node_id BIGINT,             -- Cấp hiện tại sở hữu lead
  owner_org_path ltree,                 -- Sao lưu cache
  
  -- Chủ sở hữu Tiếp thị (Vĩnh viễn)
  marketing_owner_id UUID,              -- Người MKT mang data về (không đổi)
  
  -- Trạng thái Kho
  is_in_pool BOOLEAN DEFAULT FALSE,     -- Lead đang trong kho?
  pool_org_path ltree,                  -- Nằm ở kho nào? (VD: t1.d2.b3.p4 = Kho Phòng)
  pool_priority_rank SMALLINT,          -- 0-1000 (ưu tiên lấy lead nào?; NULL = chưa chấm điểm)
  entered_pool_at TIMESTAMP,            -- Khi nào vào kho
  claimed_at TIMESTAMP,                 -- Khi nào được nhận ra khỏi kho
  returned_count INT DEFAULT 0,         -- Mấy lần bị trả về kho?
  
  -- Điểm Ẩn & Scoring
  hidden_score SMALLINT,                -- 0-1000 (không exposed qua API)
  score_factors JSONB,                  -- {quality: 85, freshness: 92, ...}
  
  -- Trạng thái
  current_status_id BIGINT REFERENCES statuses(id),
  status_version INT DEFAULT 0,         -- Tăng mỗi lần đổi status (chống SLA bắn nhầm)
  no_answer_count INT DEFAULT 0,        -- "Không nghe máy" lần 1/2/3
  last_contacted_at TIMESTAMP,
  updated_at TIMESTAMP DEFAULT NOW(),

  -- Nguồn & Liên kết
  source_id BIGINT REFERENCES sources(id),
  tree_id BIGINT REFERENCES org_trees(id),
  alias_name VARCHAR(255),              -- Tên gợi nhớ do sale đặt
  info JSONB,                           -- Dữ liệu mở rộng: email, UTM, form answers
  is_converted_customer BOOLEAN DEFAULT FALSE,
  customer_id UUID,
  
  -- Audit & Lịch sử
  created_at TIMESTAMP DEFAULT NOW(),
  archived_at TIMESTAMP,                -- Khi nào ngừng chăm sóc (không xóa cứng)
  
  -- Index tối ưu cho Kho (xem giải thích ở mục 6.1)
  -- LƯU Ý: bảng leads KHÔNG có cột is_active / deleted_at.
  -- "Đã xóa" = archived_at IS NOT NULL (soft delete, không xóa cứng theo nguyên tắc chung).
  INDEX idx_pool_gi (pool_org_path gist_ltree_ops),
  INDEX idx_pool_rank (pool_priority_rank DESC, entered_pool_at ASC, id) WHERE is_in_pool = TRUE,
  INDEX idx_phone_hash (phone_hash),
  INDEX idx_org_path (owner_org_path gist_ltree_ops),
  INDEX idx_status_version (status_version)
};

-- Bảng Nhật ký Hoạt động của 1 Lead (Timeline bất biến)
CREATE TABLE lead_activities (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  lead_id UUID NOT NULL REFERENCES leads(id),
  actor_user_id UUID,                   -- NULL nếu hành động do SYSTEM thực hiện
  actor_org_path ltree,
  activity_type VARCHAR(40) NOT NULL,   -- NOTE | STATUS_CHANGE | ASSIGN | CLAIM_POOL | RETURN_POOL | SLA_RECLAIM | REIMPORT | TRANSFER
  from_status_id BIGINT,
  to_status_id BIGINT,
  counter_step INT,                     -- Bậc đếm (Lần 1/2/3) nếu activity_type = STATUS_CHANGE
  note_content TEXT,
  metadata JSONB,
  created_at TIMESTAMP DEFAULT NOW(),
  INDEX idx_lead_created (lead_id, created_at DESC),
  INDEX idx_actor (actor_user_id)
);

-- Bảng Lịch sử Sở hữu Lead (Audit Trail)
CREATE TABLE lead_ownership_history (
  id BIGINT PRIMARY KEY,
  
  lead_id UUID REFERENCES leads(id),
  
  -- Chủ sở hữu Cũ
  previous_owner_user_id UUID,
  previous_owner_org_node_id BIGINT,
  previous_owner_org_path ltree,
  
  -- Chủ sở hữu Mới
  new_owner_user_id UUID,
  new_owner_org_node_id BIGINT,
  new_owner_org_path ltree,
  
  -- Lý do chuyển
  transfer_reason VARCHAR(100),         -- SYSTEM_SLA_RECLAIM, USER_MANUAL_TRANSFER, POOL_CLAIM, etc
  transferred_by_user_id UUID,          -- Ai thực hiện chuyển?
  transferred_at TIMESTAMP DEFAULT NOW(),
  
  INDEX idx_lead (lead_id),
  INDEX idx_transferred_at (transferred_at)
};

-- Bảng Quy tắc SLA (Tự động đếm, thu hồi)
CREATE TABLE status_sla_rules (
  id BIGINT PRIMARY KEY,
  
  status_id BIGINT REFERENCES statuses(id),
  
  -- Điều kiện kích hoạt
  status_specific_level VARCHAR(20),    -- Ví dụ: "NO_ANSWER_LEVEL_1" = Không nghe máy lần 1
  duration_seconds INT,                 -- Kích hoạt sau N giây không cập nhật
  only_business_hours BOOLEAN,          -- Chỉ tính trong giờ làm việc?
  
  -- Hành động tự động
  actions JSONB,                        -- [
                                        --   {type: "NOTIFY_OWNER"},
                                        --   {type: "NOTIFY_MANAGER"},
                                        --   {type: "AUTO_RETURN_TO_POOL", target_pool_level: "L4"},
                                        --   {type: "ADJUST_SCORE", delta: -10}
                                        -- ]
  
  created_by_user_id UUID,
  created_at TIMESTAMP,
  
  INDEX idx_status (status_id)
};
```

### 2.4 Phạm vi Truy cập Kho Lồng Ghép (Nested Pool Scope)

- **Kho cấp Nhóm** = lead có `pool_org_path` nằm trong subtree Nhóm.
- **Kho cấp Phòng** = hợp của Kho Phòng + toàn bộ Kho các Nhóm con (tức `pool_org_path <@ 't1.d2.b3.p4'`).
- Tương tự lên Ban, Khối và **Kho Công ty (CEO)**.

**Bảng cấu hình phạm vi kho (do cấp trên thiết lập cho nhánh/cá nhân con):**

CREATE TABLE pool_access_scopes (
  id BIGINT PRIMARY KEY,
  subject_type VARCHAR(20) NOT NULL,     -- ORG_NODE | USER
  subject_id BIGINT NOT NULL,            -- org_node_id hoặc user_id
  scope_level VARCHAR(20) NOT NULL,      -- OWN_TEAM | OWN_DEPT | OWN_BLOCK | OWN_TREE | COMPANY_ROOT
  granted_by_user_id UUID,
  is_active BOOLEAN DEFAULT TRUE,
  created_at TIMESTAMP DEFAULT NOW(),
  UNIQUE(subject_type, subject_id, scope_level)
);

Mặc định theo yêu cầu gốc: nhân viên/thực tập sinh chỉ thấy kho Nhóm của mình (OWN_TEAM). Cấp trên có thể mở rộng lên OWN_DEPT / OWN_BLOCK / OWN_TREE.

```sql
CREATE TABLE statuses (
  id BIGINT PRIMARY KEY,
  
  status_name VARCHAR(100),             -- "Không nghe máy", "Đang chăm sóc"
  status_code VARCHAR(50) UNIQUE,       -- NO_ANSWER, CARING, INTERESTED, ...
  
  status_group VARCHAR(50),             -- CONTACT_ATTEMPT | QUALIFICATION | CONVERSION
  display_order INT,                    -- Thứ tự hiển thị ở dropdown
  display_color VARCHAR(20),            -- Màu badge (hex/semantic token) - nguồn sự thật cho UI
                                          -- (Frontend KHÔNG hard-code map trạng thái -> màu)
  is_conversion_status BOOLEAN DEFAULT FALSE,  -- Trạng thái chuyển đổi khách hàng (mở Modal giao dịch)
  is_counter_status BOOLEAN,            -- Có phải trạng thái đếm (Lần 1/2/3)?
  max_counter INT,                      -- Đếm tối đa bao nhiêu lần?
  min_interval_minutes INT,             -- Ít nhất N phút giữa 2 lần đếm (chống spam)
  
  is_active BOOLEAN DEFAULT TRUE,
  created_by_admin_id UUID,
  created_at TIMESTAMP,
  
  INDEX idx_status_code (status_code),
  INDEX idx_is_counter (is_counter_status),
  INDEX idx_display_order (is_active, display_order)
};
```

---

## 3. BẢO MẬT ZERO-LEAKAGE (Chống Rò rỉ SĐT thô)

### 3.1 Vấn đề: SĐT Có Thể Rò rỉ Qua Nhiều Cách

```
Cách 1: Chrome DevTools → Network tab → Xem API Response
        {leads: [{id: "123", phone: "0901234567"}, ...]}
        → Dùng regex lấy tất cả SĐT

Cách 2: Postman gọi trực tiếp API
        GET /api/v1/pool/leads
        → Copy SĐT thô từ response JSON

Cách 3: Dùng Frontend Framework DevTools (React DevTools)
        Xem state → data tree → SĐT
```

### 3.2 Giải Pháp: Tách Output DTO Riêng (Strict)

**PoolLeadSummaryDTO** (Dùng cho Kho số):

```json
{
  "pool_item_id": "uuid-123",
  "phone_masked": "098****412",          ← Chỉ được phép trả phone_masked
  "source_name": "Facebook BMDTHH",
  "alias_hint": "Khách nam, học F&B",
  "last_status": "Chưa liên hệ",
  "returned_count": 2,
  "entered_pool_at": "2026-11-28T10:30:00Z",
  "tags": ["hot_lead", "high_priority"]
  // ❌ KHÔNG BỎ: phone_encrypted, phone_hash, email, hidden_score, tracking_id
}
```

**Chi tiết Bảo mật SQL:**

```sql
-- Query lấy danh liệu Kho số cho UI (Output DTO: chỉ trả trường đã mask)
SELECT 
  l.id                AS pool_item_id,
  l.phone_masked,                          -- Chi tra phone_masked
  l.source_id,
  s.source_name,
  l.current_status_id,
  st.status_name         AS last_status,
  CASE 
    WHEN l.entered_pool_at < NOW() - interval '7 days' 
    THEN 'Chờ lâu rồi'
    ELSE 'Mới vào'
  END                     AS age_hint,
  l.returned_count,
  l.entered_pool_at,
  l.info -> 'tags'        AS tags
FROM leads l
LEFT JOIN sources s  ON s.id = l.source_id
LEFT JOIN statuses st ON st.id = l.current_status_id
WHERE 
  l.is_in_pool = TRUE
  AND l.pool_org_path <@ :user_pool_scope
  AND l.is_converted_customer = FALSE
ORDER BY l.pool_priority_rank DESC, l.entered_pool_at ASC, l.id ASC
LIMIT :page_size
OFFSET :offset;   -- Phase 1 dung offset; xem muc 6.2 cho Keyset Pagination

-- Tuyet doi KHONG SELECT:
-- phone_encrypted, phone_hash, info->>'email', hidden_score, score_factors,
-- marketing_owner_id, customer_id
```

### 3.3 Luồng Lấy Lead (Claiming) - Tách Quyền

**Bước 1: Lấy Lead từ Kho (GET /api/v1/pool/leads)**

```go
// Handler: Lấy danh sách lead kho (ĐỘ GIẢI TÍNH đã mask)
func GetPoolLeads(ctx, pageSize, offset) {
  user := GetCurrentUser(ctx)  // JWT
  
  // Tính phạm vi Kho được xem (đã quy về ltree path)
  pool_access_scope := ComputePoolAccessScope(user)
  
  // Query với DTO Masked — dùng prepared statement + allowlist cột
  leads := db.Query(PoolLeadSummaryDTO, `
    SELECT l.id, l.phone_masked, l.source_id, s.source_name,
           l.current_status_id, st.status_name,
           l.returned_count, l.entered_pool_at, l.info->'tags' AS tags
    FROM leads l
    LEFT JOIN sources s  ON s.id = l.source_id
    LEFT JOIN statuses st ON st.id = l.current_status_id
    WHERE l.is_in_pool = TRUE
      AND l.pool_org_path <@ $1
      AND l.is_converted_customer = FALSE
    ORDER BY l.pool_priority_rank DESC, l.entered_pool_at ASC, l.id ASC
    LIMIT $2 OFFSET $3`, pool_access_scope, pageSize, offset)
  
  return JSON(leads)  // Trả phone_masked, không có SĐT thô
}
```

**Bước 2: Bấm [Nhận Lead] → Atomic Claim (POST /api/v1/pool/leads/{pool_item_id}/claim)**

```go
// Handler: Nhận Lead từ Kho (CÓ ĐƯỢC TRẢ SĐT ThẬT)
func ClaimLeadFromPool(ctx, poolItemId) {
  user := GetCurrentUser(ctx)  // JWT
  
  // ===== BUOC 1: Kiem tra Rate Limit (Redis Lua - ATOMIC) =====
  // Lua Script dam bao nguyen tu:
  // 1. Kiem tra cooldown
  // 2. TANG burst counter ngay trong Lua (khong Incr o Go -> tranh vut kem)
  // 3. Lock phan tan (CAS)
  // 4. Khi dat rate limit: set cooldown + reset burst
  // Tham so truyen tuoi (admin config), khong hardcode:
  //   ARGV[3] = max_claims_per_burst, ARGV[4] = cooldown_seconds

  checkRateLimit := `
  local user_id       = ARGV[1]
  local lead_id       = ARGV[2]
  local max_burst     = tonumber(ARGV[3])
  local cooldown_sec  = tonumber(ARGV[4])

  local cooldown_key = "pool:cooldown:" .. user_id
  local burst_key    = "pool:burst:" .. user_id
  local lock_key     = "pool:lock:" .. lead_id

  -- Kiem tra cooldown
  if redis.call('EXISTS', cooldown_key) == 1 then
    return {err = "RATE_LIMITED", retry_after = redis.call('TTL', cooldown_key)}
  end

  -- Lock phan tan truoc khi tang counter (dam bao 1 lead chi co 1 nguoi giu)
  if redis.call('SET', lock_key, 1, 'NX', 'EX', 5) ~= 1 then
    return {err = "CONFLICT", retry_after = 1}
  end

  -- Tang burst counter ATOMIC trong Lua
  local burst_count = redis.call('INCR', burst_key)
  if burst_count == 1 then
    redis.call('EXPIRE', burst_key, cooldown_sec * 2)  -- tu hinh han tu khi khong dung
  end

  if burst_count > max_burst then
    -- Vuot han muc: khoa 1 lan, tra burst ve 0 de reset
    redis.call('SET', cooldown_key, 1, 'EX', cooldown_sec)
    redis.call('DEL', burst_key)
    redis.call('DEL', lock_key)   -- nha lock, khong giu lead
    return {err = "RATE_LIMITED", retry_after = cooldown_sec}
  end

  return {ok = true, burst_count = burst_count, retry_after = 0}
  `
  
  redisResult := redis.Eval(checkRateLimit, 0, 
    user.id, poolItemId, maxBurst, cooldownSeconds)
  
  if redisResult.error != nil {
    // Neu rate limited
    if redisResult.error == "RATE_LIMITED" {
      return 429 TooManyRequests {
        retry_after: redisResult.retry_after
      }
    }
    return 409 Conflict  // Lock conflict
  }
  
  // ===== BƯỚC 2: Atomic SQL Update =====
  // Đảm bảo chỉ 1 user được claim
  
  result := db.Exec(`
  UPDATE leads 
  SET 
    is_in_pool = FALSE,
    owner_user_id = $1,
    owner_org_node_id = $2,
    owner_org_path = $3,
    claimed_at = NOW(),
    status_version = status_version + 1
  WHERE 
    id = $4
    AND is_in_pool = TRUE
    AND pool_org_path <@ $5
    AND is_converted_customer = FALSE
  RETURNING *;
  `, user.id, user.org_node_id, user.org_path, 
     poolItemId, user.pool_access_scope)
  
  if result.RowsAffected == 0 {
    // Có thể: lead không tồn tại, hoặc bị claim trước
    lead := db.QueryOne(`SELECT is_in_pool FROM leads WHERE id = $1`, poolItemId)
    if lead == nil {
      return 404 Not Found
    }
    if !lead.is_in_pool {
      return 409 Conflict {error: "ALREADY_CLAIMED"}
    }
    return 403 Forbidden {error: "NO_ACCESS"}
  }
  
  claimedLead := result.Rows[0]
  
  // ===== BƯỚC 3: Giải mã SĐT (CÓ ĐƯỢC TRẢ RỒI) =====
  // Lưu ý: burst counter đã được tăng ATOMIC trong Lua ở Bước 1 (không Incr lần 2 ở đây)
  decryptedPhone, _ := DecryptAES256(claimedLead.phone_encrypted)
  
  // ===== BƯỚC 5: Phát Kafka Event =====
  kafka.Send("crm.pool.events", map{
    event_type: "LEAD_CLAIMED",
    lead_id: claimedLead.id,
    claimer_user_id: user.id,
    claimer_level: user.level,
    claimed_at: NOW(),
    phone_masked: claimedLead.phone_masked,
  })
  
  // ===== BƯỚC 6: WebSocket Realtime Eviction =====
  // Noti tất cả client khác: Lead này đã bị claim, xóa khỏi UI
  ws.Broadcast("pool:eviction", map{
    pool_item_id: claimedLead.id,
    claimer_name: user.full_name,
    timestamp: NOW(),
  })
  
  // ===== BƯỚC 7: Tạo Audit Log =====
  LogEvent("LEAD_CLAIMED_FROM_POOL", map{
    actor_id: user.id,
    lead_id: claimedLead.id,
    phone_hint: claimedLead.phone_masked,
    source: claimedLead.source_name,
  })
  
  // ===== BƯỚC 8: Trả Response =====
  // Output DTO riêng cho Claim: DUOC phep tra SBT that + thong tin lien he
  return 200 OK {
    lead_id: claimedLead.id,
    phone: decryptedPhone,            -- Chi sau khi claim thanh cong moi tra
    name: claimedLead.alias_name,
    email: claimedLead.info["email"],  -- lay tu JSONB info
    source_id: claimedLead.source_id,
    status_id: claimedLead.current_status_id,
    created_at: claimedLead.created_at,
    info: claimedLead.info
  }
}
```

---

## 4. CHỐNG BOLA/IDOR (Kiểm tra Quyền Truy cập)

### 4.1 Vấn đề BOLA/IDOR

```
Hacker biết Lead ID = "uuid-456"
(Lead này sở hữu bởi Sale khác, cây CEO khác)

Hacker gọi: GET /api/v1/leads/uuid-456?format=json
  → Backend không kiểm tra quyền
  → Trả lại toàn bộ thông tin Lead
  → Hacker có được SĐT, email, lịch sử chăm sóc
```

### 4.2 Giải Pháp: Data Scope Guard Middleware

**Middleware: CheckDataAccess**

```go
// Middleware: Kiểm tra quyền trước mọi API data
func CheckDataAccess(user, resourceType, resourceId) {
  if resourceType == "lead" {
    lead := db.GetLead(resourceId)
    if lead == nil {
      return 404 Not Found
    }
    
    // Nếu Lead đang trong kho
    if lead.is_in_pool {
      // Chỉ được xem (read-only) nếu Kho này thuộc phạm vi
      if !IsWithinPoolScope(user, lead.pool_org_path) {
        return 403 FORBIDDEN
      }
      return  // OK
    }
    
    // Nếu Lead không trong kho (sở hữu bởi someone)
    if lead.owner_user_id == user.id {
      // Chính mình → OK
      return
    }
    
    // Kiểm tra cấp cao hơn trong cùng cây
    // Dùng toán tử <@ của ltree (KHÔNG dùng StartsWith/prefix chuỗi:
    // "t1.d2" là prefix của "t1.d20" -> sai, gây lỗ hổng BOLA)
    if lead.owner_org_path <@ user.org_path {
      // Cây con của user → OK (cấp trên có quyền xem)
      return
    }
    
    // Khác cây → 403
    return 403 FORBIDDEN
  }
  
  // Tương tự cho resourceType khác...
}
```

**Áp dụng vào từng Endpoint:**

```go
// GET /api/v1/leads/{lead_id}
func GetLead(ctx, leadId) {
  user := GetCurrentUser(ctx)
  
  // Check access
  err := CheckDataAccess(user, "lead", leadId)
  if err != nil {
    return 403 Forbidden
  }
  
  lead := db.GetLead(leadId)
  
  // Nếu HR / Admin Văn phòng → Ẩn tuyệt đối SĐT/Email
  if user.department_function == "HR" || user.department_function == "ADMIN_OFFICE" {
    lead.phone_encrypted = nil
    lead.phone_hash = nil
    lead.email = nil
  }
  
  return 200 OK lead
}
```

---

## 5. CHỐNG HOARDING (Giới Hạn Nhận Số)

### 5.1 Luật Rate Limit (Cấu hình được bởi Admin – KHÔNG hardcode)

> Theo yêu cầu gốc: *"khi nhân sự vào kho số có thể nhận data về nhưng không được nhận liên tục đến 10 data bị giới hạn 1h sau mới nhận lại được hay thời gian tùy chỉnh do admin setup"*.
> Vì vậy **không được hardcode `10` / `3600` trong code hay trong Lua Script**. Giá trị được đọc từ bảng cấu hình và cache trong Valkey.

CREATE TABLE pool_rate_limit_policies (
  id BIGINT PRIMARY KEY,
  scope_type VARCHAR(30) NOT NULL,       -- GLOBAL | BY_LEVEL | BY_TREE | BY_USER
  scope_ref VARCHAR(64),                 -- level_code / tree_id / user_id (NULL neu GLOBAL)
  max_claims_per_burst INT NOT NULL DEFAULT 10,
  cooldown_duration_seconds INT NOT NULL DEFAULT 3600,
  max_active_leads_cap INT,              -- soft limit so data dang cham soc (NULL = khong gioi han)
  is_active BOOLEAN DEFAULT TRUE,
  updated_by_admin_id UUID,
  updated_at TIMESTAMP DEFAULT NOW(),
  UNIQUE(scope_type, scope_ref)
);

Thứ tự áp dụng (cấp cụ thể đè lên cấp tổng quát):
BY_USER → BY_TREE → BY_LEVEL → GLOBAL

Giá trị mặc định khi Admin chưa cấu hình:

| Cấp bậc | max_claims_per_burst | cooldown_duration_seconds |
| :--- | :--- | :--- |
| Level 6.1 (Chuyên viên) | 10 | 3600 |
| Level 6.2 (Nhân viên) | 10 | 3600 |
| Level 6.3 (Thực tập sinh) | 5 | 3600 |
| Level 5 (Trưởng nhóm) | 20 | 1800 |
| Level 1-4 (Quản lý) | 50 | 600 |

Soft Limit chăm sóc (tùy chọn):
- Tối đa max_active_leads_cap lead đang chăm sóc (chưa chuyển sang trạng thái chuyển đổi).
- Nếu vượt → không cho lấy thêm (trả 429 với mã ACTIVE_CAP_EXCEEDED).

### 5.2 Cơ Chế Cooldown (Redis Sliding Window)

**Sliding Window (Đơn giản, Chính xác):**

```
Redis:
  pool:burst:{user_id} = counter (0-max_burst)
  pool:cooldown:{user_id} = flag (locked khi dat han muc)

Logic:
  1. Khi lay lead -> INCR burst (trong Lua, atomic)
  2. Neu burst > max_burst -> set cooldown TTL = cooldown_duration_seconds
  3. Neu cooldown ton tai -> 429 TooManyRequests
  4. Cooldown timeout -> burst tu reset (key co TTL)
```

**Phương án Token Bucket (dành cho giai đoạn sau, không chọn cho Phase 1):** cho phép linh hoạt hơn nhưng phức tạp hơn, cần thêm 1 key `pool:tokens:{user_id}` và `pool:refill_at:{user_id}`.

**Chọn: Sliding Window** (Đơn giản, đủ cho Phase 1).

---

## 6. CỨ CHỈ HIỆU NĂNG & TỐI ƯU SQL

### 6.1 Index Composite

```sql
-- Chi muc 1: GIST cho ltree -> phuc vu dieu kien pool_org_path <@ :scope
CREATE INDEX idx_leads_pool_gi ON leads USING GIST (pool_org_path)
WHERE is_in_pool = TRUE AND is_converted_customer = FALSE;

-- Chi muc 2: BTREE cho ORDER BY + keyset cursor (Partial)
CREATE INDEX idx_leads_pool_rank
ON leads (pool_priority_rank DESC, entered_pool_at ASC, id ASC)
WHERE is_in_pool = TRUE AND is_converted_customer = FALSE;

-- Ly do tach 2 chi muc:
-- 1. pool_org_path <@ :scope la dieu kien LOC DUONG GIANG -> can GIST/gist_ltree_ops.
--    BTREE tren ltree KHONG ho tro toan tu <@ (chi ho tro =, <, >, <=, >=).
-- 2. is_in_pool la hang so -> dat dau cot vao BTREE la thua.
-- 3. Chi muc rank phuc vu ORDER BY + cursor keyset.
-- 4. Partial index -> chi luu ~10% du lieu (lead dang trong kho), vua RAM.
```

### 6.2 Keyset Pagination

```sql
-- Thay thế: OFFSET/LIMIT (chậm khi OFFSET lớn)
-- Thành: Keyset Pagination (mượt mà ở trang bất kỳ)

-- Query trang 1:
SELECT * FROM leads 
WHERE is_in_pool = TRUE AND pool_org_path <@ :scope
ORDER BY pool_priority_rank DESC, entered_pool_at ASC, id ASC
LIMIT 20;

-- Query trang 2 (giả sử trang 1 cuối cùng là: priority=50, entered=2026-11-28, id=uuid-123):
-- LUU Y: cursor phai so sanh theo DUNG thu tu sort (rank DESC, entered ASC, id ASC)
-- -> khong dung (a,b,c) > (x,y,z) (se sai khi sort direction khac nhau)
SELECT * FROM leads
WHERE is_in_pool = TRUE AND pool_org_path <@ :scope
  AND (
        pool_priority_rank < :cursor_rank
     OR (pool_priority_rank = :cursor_rank AND entered_pool_at > :cursor_entered)
     OR (pool_priority_rank = :cursor_rank AND entered_pool_at = :cursor_entered AND id > :cursor_id)
  )
ORDER BY pool_priority_rank DESC, entered_pool_at ASC, id ASC
LIMIT 20;

-- Lợi ích:
-- - Luôn O(limit) không phụ thuộc page number
-- - Frontend lưu cursor (priority, entered, id) thay vì page number
```

### 6.3 SQL Explain Plan

```sql
-- Kiểm tra query Kho số chạy tối ưu không?
EXPLAIN ANALYZE
SELECT l.id, l.phone_masked, s.source_name, l.returned_count, l.entered_pool_at
FROM leads l
LEFT JOIN sources s ON s.id = l.source_id
WHERE l.is_in_pool = TRUE 
  AND l.pool_org_path <@ 't1.d2.b3.p4'
  AND l.is_converted_customer = FALSE
ORDER BY l.pool_priority_rank DESC, l.entered_pool_at ASC, l.id ASC
LIMIT 20;

-- Kỳ vọng: Index Scan (không Full Table Scan)
-- Query Cost < 50ms ở 1 triệu lead
```

---

## 7. BẢNG NGỮ PHÁP POOL (Glossary)

| Từ | Mô tả |
|----|------|
| **Pool** | Kho số – Dữ liệu được chia sẻ chung, bị giới hạn nhận |
| **Claim** | Lấy 1 lead từ kho → Chủ sở hữu (nhân sự sẽ gọi) |
| **Pool Item** | 1 Lead trong kho (trước khi claim) |
| **Burst** | Số lần lấy trong cửa sổ 1 giờ (mặc định 10) |
| **Cooldown** | Thời gian khóa sau khi vượt burst (mặc định 1 giờ) |
| **Hoarding** | Gom số không gọi (hành vi lươn) |
| **Pool Access Scope** | Phạm vi Kho được xem (Kho Nhóm? Kho Phòng? Kho Công ty?) |
| **Pool Priority Rank** | Điểm ưu tiên (lead nào lấy trước?) |
| **Phone Masked** | SĐT ẩn 098****412 (không phải SĐT thật) |
| **Leakage** | Rò rỉ dữ liệu (SĐT bị lộ ngoài) |
| **BOLA** | Broken Object-Level Authorization (kỹ sư/hacker access data không phải của họ) |

---

## ✅ CHECKLIST KỸ THUẬT KHO SỐ

- [ ] Bảng **leads** mở rộng: `is_in_pool`, `pool_org_path`, `pool_priority_rank`, `hidden_score`
- [ ] DTO riêng **PoolLeadSummaryDTO** (chỉ trả trường masked, KHÔNG trả SĐT thô)
- [ ] Partial Composite Index tối ưu Kho số
- [ ] Keyset Pagination (Cursor-based, không dùng OFFSET)
- [ ] API `GET /api/v1/pool/leads` (trả DTO masked)
- [ ] API `POST /api/v1/pool/leads/{id}/claim` (Atomic, Rate limit)
- [ ] Redis Lua Script Rate Limit (Sliding Window)
- [ ] Middleware **CheckDataAccess** (chống IDOR/BOLA)
- [ ] Logic ẩn SĐT cho HR/Admin
- [ ] Kafka event `crm.pool.events` (Lead claimed)
- [ ] WebSocket Realtime Eviction (Xóa lead khỏi UI khi bị claim)
- [ ] Audit Log mọi claim, return
- [ ] Tính toán **Pool Access Scope** từ org_path động

---

## 🎯 BƯỚC TIẾP THEO

1. **Soft Limit Chăm sóc:** Dùng hay không? (50 lead cùng lúc?)
2. **SĐT Masked:** `098****412` hay `***** *****` hay ẩn hoàn toàn?
3. **Pool Priority Rank:** Tính sẵn hay tính runtime?
4. **WebSocket Realtime:** Dùng HTTP/3 WebTransport hay WebSocket fallback?

Sau khi confirm, tôi tiếp tục phần **05-notification-system.md**.
