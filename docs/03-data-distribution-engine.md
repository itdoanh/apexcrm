# 03. THIẾT KẾ CÔNG CỤ PHÂN BỔ DATA ĐA TẦNG & CƠ CHẾ KHÓA/XUYÊN TẦNG

**Mục tiêu:** Thiết kế thuật toán chia data phân cấp, cơ chế khóa, cấu hình policy ghi đè từ cấp trên

---

## 1. TỔNG QUAN CÔNG CỤ PHÂN BỔ DATA

### 1.1 Bài Toán Thực Tế

**Kịch bản 1:** Marketing đổ về **500 lead/ngày** từ chiến dịch Facebook → Cần phân về các Giám đốc KD → Các Trưởng phòng → Các Trưởng nhóm → Các Nhân viên

**Kịch bản 2:** CEO muốn chia Nguồn Facebook **thẳng từ CEO xuống Trưởng nhóm** (bỏ qua Giám đốc/Ban/Phòng vì họ đang xử lý chiến dịch khác) → Tất cả cấp trung gian phải **bị khóa quyền cấu hình Nguồn Facebook**

**Kịch bản 3:** Trưởng nhóm chỉ chọn được **chia đều hay phân bổ thủ công** (CEO đã cấu hình từ đó) → Trưởng nhóm **không thể bật chia tự động** dù muốn

Vậy cần **Policy Engine** động, từ dưới lên được tính toán quyền từ cây phân cấp.

---

## 2. KIẾN TRÚC POLICY ENGINE

### 2.1 Bảng Lưu Trữ Chính Sách Phân Bổ

```sql
CREATE TABLE distribution_policies (
  id BIGINT PRIMARY KEY DEFAULT NEXTVAL('distribution_policies_id_seq'),
  
  -- Phạm vi áp dụng
  scope_org_node_id BIGINT REFERENCES org_nodes(id),
  scope_org_path ltree,                 -- Sao lưu cache
  source_id BIGINT REFERENCES sources(id),  -- Nguồn Marketing (hoặc NULL = tất cả)
  
  -- Ai tạo luật
  defined_by_user_id UUID REFERENCES users(id),
  defined_by_level VARCHAR(20),         -- L1, L2, L3...
  defined_at TIMESTAMP DEFAULT NOW(),
  
  -- Cấu hình Thuật toán
  routing_mode VARCHAR(50),             -- AUTO_ROUND_ROBIN | AUTO_WEIGHTED | MANUAL | DIRECT_PASSTHROUGH
  
  -- Nếu WEIGHTED
  weighted_config JSONB,                -- {targets: [{node_id: 123, weight: 1}, {node_id: 456, weight: 2}]}
  
  -- Cấp đích nhận data
  target_level VARCHAR(20),             -- L1, L2, L3, L4, L5, L6
  
  -- Các cấp bị khóa không được cấu hình
  locked_levels JSON,                   -- [2, 3, 4] = Cấp L2, L3, L4 không được modify
  
  -- Cho phép cấp đích có thể tự cấu hình tiếp không
  allow_subordinate_auto_mode BOOLEAN DEFAULT FALSE,
  
  -- Trạng thái
  is_active BOOLEAN DEFAULT TRUE,
  created_at TIMESTAMP DEFAULT NOW(),
  updated_at TIMESTAMP DEFAULT NOW(),
  
  INDEX idx_scope (scope_org_node_id, source_id),
  INDEX idx_routing_mode (routing_mode)
);

-- Bảng Trạng thái Con trỏ cho SWRR (Smooth Weighted Round-Robin)
CREATE TABLE distribution_state (
  id BIGINT PRIMARY KEY,
  policy_id BIGINT REFERENCES distribution_policies(id),
  current_pointer BIGINT,               -- Vị trí con trỏ hiện tại
  last_updated TIMESTAMP,
  
  UNIQUE(policy_id)
);
```

### 2.2 Luồng Tính Toán Quyền Phân Bổ (Policy Resolution)

**Khi User muốn cấu hình phân bổ cho Nguồn A:**

```
1. Backend nhận request: 
   {user_id, source_id, new_routing_mode, weighted_config}

2. Lấy user & org_path từ DB

3. Truy ngược từ Root (CEO) xuống nút hiện tại:
   ancestor_nodes = SELECT * FROM org_nodes 
                    WHERE org_path @> user.org_path
                    ORDER BY nlevel(org_path) DESC
   
   Có nghĩa: Lấy CEO + Giám đốc + Ban + Phòng + Nhóm (nếu có)

4. Với mỗi ancestor_node từ Root tới hiện tại:
   policies = SELECT * FROM distribution_policies
              WHERE scope_org_node_id = ancestor_node.id
              AND source_id IN (source_id, NULL)  -- NULL = tất cả nguồn
              AND is_active = TRUE
              ORDER BY nlevel(scope_org_path) DESC  -- chính sách gần nhất (sâu nhất) được ưu tiên
              -- LƯU Ý: KHÔNG dùng "ORDER BY scope_org_path DESC" vì ltree so sánh
              -- theo thứ tự lexicographic ("t1.d2" > "t1.d2.b3"), không theo độ sâu.
   
   Nếu tìm thấy policy:
     - Kiểm tra: user.level có nằm trong policy.locked_levels?
       YES → Return 403 POLICY_LOCKED_BY_ANCESTOR
     - Nếu user.level == policy.target_level:
       Cho phép sửa, nhưng kiểm tra allow_subordinate_auto_mode
     - Nếu user.level > policy.target_level (cấp cao hơn):
       Cho phép sửa (vì cấp cao có toàn quyền)
     - Nếu user.level < policy.target_level (cấp thấp hơn):
       Return 403 INSUFFICIENT_LEVEL

5. Trả về effective_policy (chính sách hiệu lực)
```

**Thứ tự ưu tiên nguồn chính sách (Source-specific thắng Default):**
1. Policy có `source_id = <Nguồn cụ thể>` (gắn chặt hơn)
2. Policy có `source_id = NULL` (áp dụng cho mọi nguồn)

Nếu cả hai cùng tồn tại ở cùng một node → ưu tiên (1).

**So sánh cấp bậc:** dùng giá trị số `level` (1..6), **không** so sánh chuỗi `level_code`
(vì `"L6.1" < "L4"` theo lexicographic là sai).

### 2.3 Ví Dụ Thực Tế: CEO Khóa Phân bổ Chéo

**Scenario:**

```
CEO (L1: t1) 
  └─ GĐ Khối KD (L2: t1.d2)
      ├─ Ban KD Miền Bắc (L3: t1.d2.b3)
      │   └─ Trưởng phòng KD MN (L4: t1.d2.b3.p4)
      └─ Ban KD Miền Nam (L3: t1.d2.b3')
          └─ Trưởng phòng KD MN (L4: t1.d2.b3'.p4')

CEO tạo Policy: "Nguồn Facebook thẳng từ GĐ Khối (L2) xuống Trưởng nhóm (L5)"
  - scope_org_node_id = GĐ Khối (t1.d2)
  - source_id = Facebook_source
  - target_level = L5
  - locked_levels = [3, 4]  // Cấp Ban & Phòng bị khóa
  - allow_subordinate_auto_mode = TRUE
```

**Hậu quả:**

```
Ban/Phòng lấy API /api/v1/distribution/config?source_id=Facebook_source
  ├─ Backend tính quyền
  ├─ Thấy: target_level = L5 > my_level (L3 or L4)
  ├─ Thấy: my_level IN locked_levels
  └─ Return 403 POLICY_LOCKED_BY_ANCESTOR

Frontend nhận 403 → Tự động:
  ├─ Ẩn toàn bộ tab "Cấu hình Phân bổ"
  ├─ Hiển thị banner: "Phân bổ Nguồn Facebook được cấu hình từ cấp CEO"
  └─ Chỉ cho phép xem (read-only) hoặc hiển thị "Chờ xuyên tầng từ cấp trên"
```

---

## 3. THUẬT TOÁN PHÂN BỔ TRÊN MỖI NÚT (Routing Algorithms)

### 3.1 Chia Đều (AUTO_ROUND_ROBIN)

**Mô tả:** Lần lượt gán data cho các nhánh con đủ điều kiện (đang ACTIVE, không bị khóa).

```
Policy: "Chia Facebook từ GĐ Khối (L2) xuống Ban (L3)"
  Các Ban con:
    1. Ban KD Miền Bắc
    2. Ban KD Miền Nam
    3. Ban KD Miền Trung

Data incoming: 15 lead
  
Round 1: Ban MN nhận 1, Ban MN nhận 1, Ban MT nhận 1
Round 2: Ban MN nhận 1, Ban MN nhận 1, Ban MT nhận 1
...
Round 5: Ban MN nhận 1, Ban MN nhận 1, Ban MT nhận 1
```

**Chi tiết Code:**

```rust
// apex-routing-rs (Rust)
pub async fn round_robin_distribute(
  policy: &DistributionPolicy,
  incoming_leads: Vec<Lead>,
) -> Result<()> {
  let targets = GetValidTargetNodes(policy).await?;
  let mut pointer = get_or_create_pointer(policy.id).await?;
  
  for lead in incoming_leads {
    // Chọn nút next từ con trỏ hiện tại
    let target = &targets[pointer % targets.len()];
    
    // Gán Lead cho target
    lead.owner_org_node_id = target.id;
    lead.owner_org_path = target.org_path;
    db.save(lead).await?;
    
    // Tăng con trỏ
    pointer = (pointer + 1) % targets.len();
    
    // Lưu con trỏ (Atomic update ở Redis hoặc DB)
    update_pointer(policy.id, pointer).await?;
    
    // Phát sự kiện
    kafka.send("crm.leads.distributed", LeadDistributedEvent {
      lead_id: lead.id,
      target_node_id: target.id,
      timestamp: now(),
    }).await?;
  }
  
  Ok(())
}

fn GetValidTargetNodes(policy: &DistributionPolicy) -> Vec<OrgNode> {
  // Tìm tất cả nút ở level = policy.target_level
  // trong cây con của policy.scope_org_node_id
  // Chỉ lấy những nút ACTIVE, không bị khóa nhận data
  
  db.query(
    "SELECT org_nodes.* FROM org_nodes 
     WHERE org_path <@ :scope_path
       AND level_code = :target_level
       AND is_active = TRUE
       AND data_receive_blocked_at IS NULL
     ORDER BY org_nodes.id"
  )
}
```

### 3.2 Chia Theo Tỷ Lệ Vòng lặp (AUTO_WEIGHTED with SWRR)

**Mô tả:** Sử dụng **Smooth Weighted Round-Robin** (thuật toán Nginx) để phân bổ theo tỷ lệ trọng số.

**Tại sao SWRR thay vì Weighted Round-Robin đơn giản?**
- **Weighted Round-Robin đơn giản:** Nếu tỷ lệ 1:2:3, sẽ chia: C, C, C, B, C, C, C, B... (dồn cục bộ)
- **Smooth Weighted Round-Robin:** Chia: C, B, C, B, C, C... (mượt mà hơn, không 3 số liên tiếp dồn vào cùng nhánh)

**Ví dụ:**

```
Policy: "Chia Facebook từ CEO xuống GĐ Khối theo tỷ lệ"
  GĐ Khối 1: weight = 1
  GĐ Khối 2: weight = 2
  GĐ Khối 3: weight = 3
  Total weight = 6

Công thức SWRR:
  1. Khởi tạo: effective_weight[i] = 0
  2. Mỗi lead:
     a. Tăng: effective_weight[i] += weight[i] cho tất cả i
     b. Chọn: max_i = arg max(effective_weight)
     c. Giảm: effective_weight[max_i] -= total_weight
     d. Gán lead cho targets[max_i]

Lead 1: ew = [0, 0, 0] → (+1, +2, +3) = [1, 2, 3] → Chọn Khối 3 (ew -= 6) = [1, 2, -3] ✓ Khối 3
Lead 2: ew = [1, 2, -3] → (+1, +2, +3) = [2, 4, 0] → Chọn Khối 2 (ew -= 6) = [2, -2, 0] ✓ Khối 2
Lead 3: ew = [2, -2, 0] → (+1, +2, +3) = [3, 0, 3] → Chọn Khối 1 (tie-break: index nhỏ hơn) → ew -= 6 tại idx0 = [-3, 0, 3] ✓ Khối 1
Lead 4: ew = [-3, 0, 3] → (+1, +2, +3) = [-2, 2, 6] → Chọn Khối 3 (ew -= 6 tại idx2) = [-2, 2, 0] ✓ Khối 3
Lead 5: ew = [-2, 2, 0] → (+1, +2, +3) = [-1, 4, 3] → Chọn Khối 2 (ew -= 6 tại idx1) = [-1, -2, 3] ✓ Khối 2
Lead 6: ew = [-1, -2, 3] → (+1, +2, +3) = [0, 0, 6] → Chọn Khối 3 (ew -= 6 tại idx2) = [0, 0, 0] ✓ Khối 3

Kết quả sau 6 lead: Khối 1 (1 lead), Khối 2 (2 lead), Khối 3 (3 lead) = Đúng tỷ lệ 1:2:3!
Thứ tự: 3, 2, 1, 3, 2, 3 = Mượt mà & cân bằng! (tỷ lệ 1:2:3 đúng sau 6 lead)
```

**Chi tiết Code (Rust):**

```rust
pub async fn weighted_round_robin_distribute(
  policy: &DistributionPolicy,
  incoming_leads: Vec<Lead>,
) -> Result<()> {
  let targets = GetValidTargetNodes(policy).await?;
  
  // QUAN TRỌNG: map weight theo node_id (không theo thứ tự mảng),
  // vì targets được sắp xếp theo id còn weighted_config mang node_id.
  // Nếu index theo thứ tự -> gán sai nhánh khi node bị ẩn/khóa.
  let weight_map: HashMap<i64, i64> = policy.weighted_config["targets"]
    .as_array()
    .unwrap()
    .iter()
    .map(|t| (t["node_id"].as_i64().unwrap(), t["weight"].as_i64().unwrap()))
    .collect();
  let weights: Vec<i64> = targets.iter()
    .map(|t| *weight_map.get(&t.id).unwrap_or(&0))
    .collect();
  
  // Lấy state con trỏ từ Redis (atomic)
  let mut effective_weights = get_effective_weights_state(policy.id).await?;
  if effective_weights.is_empty() {
    effective_weights = vec![0; targets.len()];
  }
  
  let total_weight: i64 = weights.iter().sum();
  if total_weight == 0 {
    return Err(AppError::NoValidTarget);  // không có target nào có weight > 0
  }
  
  for lead in incoming_leads {
    // Step 1: Tăng effective_weight
    for (i, w) in weights.iter().enumerate() {
      effective_weights[i] += *w;
    }
    
    // Step 2: Chọn index max
    let max_idx = effective_weights.iter()
      .enumerate()
      .max_by_key(|(_, &w)| w)
      .map(|(i, _)| i)
      .unwrap();
    
    // Step 3: Giảm effective_weight[max_idx]
    effective_weights[max_idx] -= total_weight;
    
    // Gán Lead
    let target = &targets[max_idx];
    lead.owner_org_node_id = target.id;
    db.save(lead).await?;
    
    // Phát sự kiện
    kafka.send("crm.leads.distributed", ...).await?;
  }
  
  // Lưu state (atomic) trên Redis
  // Dùng WATCH/MULTI hoặc Lua script để tránh mất update khi nhiều consumer
  // của cùng policy chạy song song (Kafka partition theo lead_id).
  set_effective_weights_state_atomic(policy.id, effective_weights).await?;
  
  Ok(())
}
```

### 3.3 Chia Thủ công (MANUAL Holding Queue)

**Mô tả:** Data dừng lại tại hộp thư đến của cấp đó để quản lý tự tích chọn chia tay cho cấp dưới.

```
Policy: routing_mode = MANUAL

Workflow:
  1. Lead đổ về → Hệ thống gán status = PENDING_MANUAL_DISTRIBUTION
  2. Data nằm ở "Hộp chờ chia" của Trưởng phòng/Ban/Giám đốc
  3. UI hiển thị danh sách data chờ chia (kèm thông báo chương trình)
  4. Trưởng phòng bấm [Chia Dữ liệu] → Chọn từng lead → Chọn người nhận → [Gửi]
  5. Lead chuyển status = ACTIVE, owner = Sale được chọn
  6. Sale nhận thông báo: "Bạn vừa được nhận X lead"
```

**UI Mockup (React):**

```
┌─────────────────────────────────────┐
│ Phân bổ dữ liệu chủ động             │
├─────────────────────────────────────┤
│                                     │
│ Chế độ: ◉ Thủ công  ○ Tự động      │
│                                     │
│ Danh sách chờ chia (28 lead)        │
│ ┌───────────────────────────────┐  │
│ │ ☐ Trần Văn A | 0901234567    │  │
│ │ ☐ Lê Thị B   | 0912345678    │  │
│ │ ☑ Phạm Minh C | 0923456789    │  │
│ │ ☑ Đặng Văn D | 0934567890    │  │
│ ├───────────────────────────────┤  │
│ │ [< Trang 1/3 >]  [Chọn tất cả] │  │
│ └───────────────────────────────┘  │
│                                     │
│ Gửi cho:                            │
│ ┌──────────────────────────────┐   │
│ │ Chọn Trưởng nhóm... ▼       │   │
│ └──────────────────────────────┘   │
│                                     │
│ [Hủy]  [Phân bổ 2 lead]             │
└─────────────────────────────────────┘
```

**Ghi chú triển khai (phiên 39, 2026-12-02):**

| Mục | Thực tế | Mã nguồn |
|---|---|---|
| API danh sách hộp thư | `GET /api/v1/holds` (không phải `/distribution/queue`) | `services/leads/internal/transport/httpapi/hold.go` |
| API giao data | `POST /api/v1/holds/assign` | `services/leads/internal/transport/httpapi/hold.go` |
| Màn hình | `/crm/distribution/queue` (cổng CRM) | `web/src/pages/crm/HoldQueuePage.tsx` |
| Người nhận thông báo | **quản lý của nút giữ hộp thư**, không phải người tạo lead | `crates/apex-routing-rs/src/phan_bo.rs` |

Dòng chảy nhiều tầng (mỗi cấp quyết định độc lập) mô tả ở `docs/03-data-distribution-engine.md` §2.3.3.

---

## 4. CƠCHẾ PASSTHROUGH (Xuyên Tầng)

### 4.1 Khái Niệm

```
Bình thường:
  CEO → GĐ Khối → Ban → Phòng → Nhóm → Sale
  
Xuyên tầng (Passthrough):
  CEO → GĐ Khối → _____ → _____ → Nhóm → Sale
       (Data thẳng xuống Nhóm, bỏ qua Ban/Phòng)
```

### 4.2 Cơ Chế Khóa Cấp Trung Gian

**Policy:**

```
{
  routing_mode: "DIRECT_PASSTHROUGH",
  target_level: L5,                 // Nhóm (xuyên qua Ban/Phòng)
  locked_levels: [3, 4],             // Ban & Phòng bị khóa
  allow_subordinate_auto_mode: TRUE  // Nhóm được phép tự cấu hình
}
```

**Hậu quả:**

```
Ban bấm GET /api/v1/distribution/config?source_id=X
  ├─ Backend kiểm tra: Ban là L3
  ├─ Policy.locked_levels = [3, 4]
  ├─ 3 IN [3, 4] → TRUE
  └─ Return 403 + Error: "POLICY_LOCKED_BY_ANCESTOR"

Frontend:
  ├─ Ẩn toàn bộ [Cấu hình Phân bổ] button
  ├─ Hiển thị: "Phân bổ dữ liệu Nguồn X đã được khóa bởi CEO"
  ├─ Nếu có quyền xem (read-only):
  │   └─ Hiển thị: "Dữ liệu được tự động chia xuống Nhóm"
  └─ Không hiển thị bất kỳ option chia thủ công hay cấu hình gì
```

---

## 5. CẤU TRÚC BẢNG NGUỒN (Sources) & KHOA (Campaigns)

### 5.1 Bảng Sources

```sql
CREATE TABLE sources (
  id BIGINT PRIMARY KEY,
  
  -- Thông tin cơ bản
  source_name VARCHAR(255),            -- "Facebook BMDTHH", "Zalo OA"
  source_type VARCHAR(50),             -- FACEBOOK | ZALO | GOOGLE_FORMS | LANDING_PAGE | DIRECT_IMPORT | ...
  
  -- Chủ sở hữu Nguồn
  created_by_user_id UUID REFERENCES users(id),  -- Người MKT tạo
  owner_org_node_id BIGINT REFERENCES org_nodes(id),
  
  -- Tracking & UTM
  utm_source VARCHAR(100),
  utm_campaign VARCHAR(100),
  utm_medium VARCHAR(100),
  utm_content VARCHAR(100),
  
  -- Webhook (nếu là loại Webhook)
  webhook_endpoint_url TEXT,
  webhook_secret_key TEXT,             -- Dùng để sign X-Apex-Signature
  webhook_last_triggered_at TIMESTAMP,
  
  -- Cấu hình phân bổ mặc định
  default_distribution_policy_id BIGINT REFERENCES distribution_policies(id),
  
  -- Trạng thái
  is_active BOOLEAN DEFAULT TRUE,
  created_at TIMESTAMP DEFAULT NOW(),
  
  INDEX idx_owner (owner_org_node_id),
  INDEX idx_source_type (source_type)
);
```

### 5.2 Bảng Campaigns

```sql
CREATE TABLE campaigns (
  id BIGINT PRIMARY KEY,
  
  -- Thông tin Campaign
  campaign_name VARCHAR(255),
  source_id BIGINT REFERENCES sources(id),
  
  -- Chi phí quảng cáo
  ad_spend DECIMAL(15, 2),             -- VND
  ad_spend_updated_at TIMESTAMP,
  
  -- Chu kỳ
  start_date DATE,
  end_date DATE,
  
  -- Tính toán ROI/CPL (Phase 2)
  total_leads_acquired INT,
  total_leads_qualified INT,            -- Đạt chuẩn (CPA)
  calculated_roi DECIMAL(10, 2),
  calculated_cpl DECIMAL(12, 2),
  
  -- Trạng thái
  status VARCHAR(50),                  -- ACTIVE | PAUSED | ENDED
  created_by_user_id UUID,
  created_at TIMESTAMP,
  
  INDEX idx_source (source_id),
  INDEX idx_dates (start_date, end_date)
);
```

---

## 6. LUỒNG PHÂN BỔ REAL-WORLD EXAMPLE

### 6.1 Scenario Đầy đủ

**Người chơi:**
- Marketing tạo Nguồn "Facebook BMDTHH" → Phát hành 500 lead/ngày
- CEO → Giám đốc KD → Ban KD MN → Phòng KD MN → Trưởng nhóm → 5 Sale

**Cấu hình CEO:**
```
Policy: Nguồn Facebook thẳng từ CEO (L1) xuống Giám đốc KD (L2)
  routing_mode: AUTO_ROUND_ROBIN
  target_level: L2
  locked_levels: NULL
  allow_subordinate_auto_mode: TRUE
```

**Cấu hình GĐ KD:**
```
Policy: Nguồn Facebook từ GĐ KD xuống Ban (L3)
  routing_mode: AUTO_WEIGHTED
  target_level: L3
  weighted_config: {
    targets: [
      {node_id: ban_mn, weight: 1},
      {node_id: ban_ms, weight: 2},
      {node_id: ban_mt, weight: 3}
    ]
  }
  locked_levels: NULL
```

**Cấu hình Ban:**
```
Policy: Từ Ban xuống Phòng (L4)
  routing_mode: MANUAL
  target_level: L4
  (Trưởng phòng tự chia)
```

**Cấu hình Phòng:**
```
Policy: Từ Phòng xuống Trưởng nhóm (L5)
  routing_mode: AUTO_ROUND_ROBIN
  target_level: L5
  (Có 2 trưởng nhóm, chia đều)
```

**Cấu hình Trưởng nhóm:**
```
Policy: Từ Trưởng nhóm xuống Sale (L6)
  routing_mode: MANUAL
  target_level: L6
  (Sale mới được chia thủ công, Trưởng nhóm can thiệp trực tiếp)
```

### 6.2 Luồng Từng Lead

```
┌─────────────────────────────────────────────────┐
│ Lead #1 từ Facebook (0901234567)                │
└──────────────────────────┬──────────────────────┘
                           │
                           ▼ (Step 1: CEO tier)
                 CEO (Auto Round-Robin L2)
                 Có 1 GĐ KD → Gán cho GĐ KD
                           │
                           ▼ (Step 2: GĐ KD tier)
                GĐ KD (Auto Weighted L3)
         Weights: Ban MN=1, Ban MS=2, Ban MT=3
         SWRR pointer = [0, 0, 0]
         ew += [1, 2, 3] = [1, 2, 3]
         Chọn Ban MT (max=3)
         ew -= 6 = [1, 2, -3]
         Gán Lead → Ban MT
                           │
                           ▼ (Step 3: Ban tier)
              Ban MT (Manual L4)
              Lead nằm trong "Hộp chờ chia"
              Trưởng phòng lấy API /distribution/queue
              Thấy 1 lead chờ
                           │
        (Trưởng phòng tích chọn & chia)
                           │
                           ▼ (Step 4: Phòng tier)
             Phòng KD MT (Auto Round-Robin L5)
             Có 2 Trưởng nhóm → Gán cho Nhóm 1
                           │
                           ▼ (Step 5: Nhóm tier)
           Trưởng nhóm 1 (Manual L6)
           Lead trong "Hộp chờ chia"
           Trưởng nhóm chọn Sale X
           Gán: owner_user_id = Sale X, status = ACTIVE
                           │
                           ▼ (Step 6: Sale)
           Sale X nhận thông báo:
           "Bạn vừa được nhận 1 lead: 0901234567"
           Có thể gọi ngay hoặc lấy từ Kho nếu chưa có
```

---

## 7. BẢNG NGỮ PHÁP (Glossary)

| Từ | Mô tả |
|----|------|
| **Policy** | Luật phân bổ data cho 1 Nguồn ở 1 cấp nhất định |
| **Target Level** | Cấp bậc sẽ nhận data sau khi phân bổ (VD: L5 = Nhóm) |
| **Locked Level** | Các cấp không được phép chỉnh sửa policy (do cấp trên khóa) |
| **Routing Mode** | Thuật toán chia: Round-Robin, Weighted, Manual, Passthrough |
| **SWRR** | Smooth Weighted Round-Robin – thuật toán Nginx |
| **Passthrough** | Data xuyên tầng, bỏ qua các cấp trung gian |
| **Holding Queue** | Hộp thư đến chứa data chờ chia thủ công |
| **Effective Weight** | Trọng số hiệu dụng trong mỗi vòng lặp SWRR |
| **Bootstrap Mode** | Chế độ khởi tạo cây: Giám đốc được tự duyệt TK không phải chờ HR |

---

## 8. BẢNG CHI TIẾT CÔNG CỤ PHÂN BỔ DATA

| Chức năng | Chi tiết | Priority |
|-----------|---------|----------|
| **Tạo Policy** | CEO/Giám đốc tạo luật chia cho Nguồn cụ thể | 🔴 P0 |
| **Chỉnh sửa Policy** | Thay đổi routing mode, weights, locked levels | 🔴 P0 |
| **Xem Policy Hiệu lực** | Cấp dưới xem chính sách được áp dụng (read-only hoặc editable) | 🔴 P0 |
| **Phân bổ Auto Round-Robin** | Thuật toán chia đều vòng lặp | 🔴 P0 |
| **Phân bổ Auto Weighted** | Thuật toán SWRR | 🔴 P0 |
| **Phân bổ Manual** | UI Holding Queue để chia thủ công | 🔴 P0 |
| **Passthrough** | Khóa cấp trung gian, xuyên tầng | 🔴 P0 |
| **Thay đổi Policy Động** | Thay đổi policy **không gây mất dữ liệu** đang chờ chia | 🟡 P2 |
| **Báo cáo Phân bổ** | Xem lịch sử lead được chia cho ai, khi nào | 🟡 P2 |

---

## ✅ CHECKLIST CÔNG CỤ PHÂN BỔ DATA

- [ ] Thiết kế **Policy Engine** lưu luật chia & tính quyền từ cây
- [ ] Triển khai **AUTO_ROUND_ROBIN** (chia đều)
- [ ] Triển khai **AUTO_WEIGHTED với SWRR** (chia theo tỷ lệ mượt mà)
- [ ] Triển khai **MANUAL Holding Queue** (chia thủ công)
- [ ] Triển khai **PASSTHROUGH** (xuyên tầng, khóa cấp)
- [ ] Tính toán **Effective Policy** từ Root xuống cấp hiện tại
- [ ] Kiểm tra quyền: `is_locked?` `allow_auto?` `sufficient_level?`
- [ ] API `/distribution/config` (GET, POST, PUT)
- [ ] API `/distribution/queue` (GET danh sách chờ)
- [ ] API `/distribution/assign` (POST gán lead)
- [ ] Kafka event `crm.leads.distributed`
- [ ] UI "Cấu hình Phân bổ" tự động ẩn/hiển thị theo policy
- [ ] Audit Log mọi thay đổi policy
- [ ] Báo cáo phân bổ (History & Analytics)

---

## 🎯 BƯỚC TIẾP THEO

1. Xác nhận **3 mode chia: Round-Robin, Weighted SWRR, Manual** là đủ hay cần thêm?
2. **Passthrough**: đã chốt là **P0 trong Phase 1** (yêu cầu nghiệp vụ bắt buộc của CEO).
3. **Thay đổi Policy động**: chốt **Giữ nguyên lead đang chờ chia, áp dụng policy mới từ lead kế tiếp** (Grandfathering) — tránh data bị phân bổ lại ngoài ý muốn và giữ tính nhất quán của holding queue.
4. **Báo cáo Phân bổ** (History & Analytics): đưa vào **Phase 1** ở mức tối thiểu — bảng lịch sử chi tiết ai được chia lead nào, lúc nào (dữ liệu này đã có sẵn trong `lead_ownership_history` + `lead_activities`). Dashboard phân tích nâng cao (ClickHouse) để Phase 2.

Sau khi bạn confirm, tôi tiếp tục phần **04-pool-engine-security.md** (Kho số & Bảo mật).
