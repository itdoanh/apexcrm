# 01. PHÂN TÍCH NGHIỆP VỤ & BỐI CẢNH HỆ THỐNG

**Phạm vi Giai đoạn 1:** IAM + Leads CRUD + Data Pooling + Notification + Audit Log  
**Triển khai:** Single Region (VN)  
**Thời điểm:** Trước khi code – Thiết kế chi tiết từng phần

---

## 1. BỐI CẢNH NGHIỆP VỤ ĐẶC THÙ

### 1.1 Giới thiệu Apex Fintech

Apex Fintech hoạt động trong lĩnh vực công nghệ tài chính và đầu tư hàng hóa phái sinh:
- **Nhân vật trong hệ sinh thái:** Thành viên Kinh doanh của Sở Giao dịch Hàng hóa Việt Nam (MXV)
- **Nền tảng giao dịch:** CQG (Commodity Quote Graphics)
- **Dịch vụ bổ sung:** Khóa đào tạo thực chiến:
  - **BMDTHH** (Bí Mật Đầu Tư Hàng Hóa) – Khóa cơ bản
  - **Khóa học Giao dịch Hàng hóa Chuyên sâu** – Level nâng cao
  - **Master Trading** – Level nhất (Kế hoạch phát triển sau)

### 1.2 Bài toán CRM Độc quyền so với CRM Bán lẻ Thông thường

Hệ thống Apex CRM **KHÔNG phải là CRM bán lẻ tiêu chuẩn**. Nó phải giải quyết **5 bài toán phức tạp cấp doanh nghiệp**:

| # | Bài toán | Độ phức tạp | Ảnh hưởng nếu thiết kế sai |
|---|----------|-----------|--------------------------|
| **1** | Cấu trúc tổ chức **đa cây (Multi-Tree)** với **6 cấp** phân cấp sâu | 🔴 Cực cao | Sẽ dẫn tới việc không thể cô lập dữ liệu giữa các CEO độc lập, để lộ doanh thu & thông tin nhạy cảm |
| **2** | Đa phòng ban chuyên biệt nhưng **tách quyền dữ liệu hoàn toàn** (Sales ≠ Marketing ≠ HR ≠ Ops ≠ Admin) | 🔴 Cực cao | Khách hàng thông tin rò rỉ từ HR/Admin sang Sales hay ngược lại; Hoa hồng bị ghi sai do quyền truy cập sai |
| **3** | **Phân bổ Data phân tầng** có quyền "Khóa / Xuyên tầng" từ cấp trên | 🟠 Rất cao | Nếu không làm đúng, sẽ xảy ra tình trạng: sale gom số không gọi, cấp trên không thể khóa được luồng chia dưới |
| **4** | **Kho số (Data Pool)** an toàn tuyệt đối – chống rò rỉ SĐT thô qua API | 🟠 Rất cao | Sale hoặc Hacker có thể lấy được danh sách SĐT chưa nhận => doanh thu bị thất thoát + vi phạm Luật Bảo vệ Dữ liệu Cá nhân |
| **5** | **Phễu Tài chính & Sổ cái Hoa hồng 3 nguồn** (MKT) liền mạch: Data → BMDTHH → Khóa → MXV → Giao dịch | 🟡 Cao | Nếu không tính đúng hoa hồng hoặc bỏ sót log, sẽ dẫn tới tranh chấp lương và sai lệch sổ cái tài chính |

---

## 2. NĂM NGUYÊN TẮC THIẾT KẾ TỐI THƯỢNG (Architectural Pillars)

Những nguyên tắc này **bắt buộc** phải tuân thủ từ thiết kế tới code:

### 2.1 **Strict Identity Separation** (Tách biệt Tuyệt đối)

```
┌─────────────────────────┐         ┌──────────────────────────┐
│  System Admin Portal     │         │  Business User Portal    │
│  (admin-crm.apexfintech.vn) │         │  (crm.apexfintech.vn)   │
├─────────────────────────┤         ├──────────────────────────┤
│ - Tài khoản riêng       │         │ - Tài khoản cây Org      │
│ - JWT Issuer A          │         │ - JWT Issuer B           │
│ - Database Schema A     │         │ - Database Schema B      │
│ - Quyền: Toàn hệ thống  │         │ - Quyền: Nhánh cây       │
│ - IP Whitelist          │         │ - Quyền: Chức năng riêng │
└─────────────────────────┘         └──────────────────────────┘
```

**Chi tiết:**
- Tách biệt hoàn toàn **bảng dữ liệu**, **cổng đăng nhập**, **JWT Issuer** và **giao diện** giữa System Admin và Business User
- **System Admin:**
  - Nằm **hoàn toàn ngoài** cây tổ chức kinh doanh
  - Không được gán data, không nhận hoa hồng
  - Quyền: Tạo nút gốc CEO, cấu hình tham số toàn hệ thống, xem Audit Log toàn cục
- **Business User:**
  - Nằm trong cây tổ chức (1 trong N cây dưới M CEO)
  - Có chức năng chuyên biệt (Sales, Marketing, HR, Ops, Admin Văn phòng)
  - Quyền: Hạn chế trong nhánh cây & chức năng

### 2.2 **Zero-Trust PII & BOLA Guard** (Bảo vệ Tuyệt đối)

**Quy tắc cứng:**
- Mọi truy vấn API đều kiểm tra **quyền sở hữu / nhánh cây ở tầng Backend + Database**
- **API Kho số tuyệt đối không trả SĐT thô** trong JSON response
- Không được trả `phone_encrypted` hoặc `phone_hash` ở DTO Kho số
- Mỗi API endpoint phải có **Data Scope Guard Middleware**

**Ví dụ:**
```
GET /api/v1/leads/{lead_id}
├─ Level 6 (Nhân viên): WHERE owner_user_id = $current_user_id AND is_in_pool = FALSE
├─ Level 1-5 (Quản lý): WHERE owner_org_path <@ $current_org_path
└─ HR/Admin: 403 Forbidden (không được xem dữ liệu khách hàng)
```

### 2.3 **Policy-Driven Hierarchy** (Quyền Động từ Cây)

**Cơ chế:**
- Quyền xem, quyền chia data, quyền vào kho được **tính toán động** từ cây phân cấp (`ltree`)
- Chính sách ghi đè từ cấp trên (CEO khóa, bỏ qua các cấp giữa)
- **Backend quyết định, Frontend chỉ hiển thị theo manifest**

**Ứng dụng:**
```
CEO → Cấu hình "Nguồn Facebook thẳng xuống Trưởng nhóm (bỏ qua Ban/Phòng)"
  ↓
Cấp Phòng → Tự động bị ẩn UI "Cấu hình Phân bổ"
  ↓
Trưởng nhóm → Nhìn thấy UI "Phân bổ thủ công" vì được CEO mở
```

### 2.4 **Zero-Omission Auditability** (Ghi Log 100%)

**Yêu cầu:**
- **100% thao tác** (kể cả hành động xem, bấm nút thất bại 403, tự động thu hồi) được đẩy bất đồng bộ qua **Kafka vào ClickHouse**
- Bất biến (APPEND-ONLY), không xóa được, không sửa được
- Truy vấn Audit Log từ 1 tỷ dòng trong `< 300ms`

**Kiểu dữ liệu Log:**
```json
{
  "timestamp": "2026-11-28T23:05:14.321Z",
  "actor_user_id": "user_123",
  "actor_org_node_id": "t1.d2.b3.p4",
  "action_code": "LEAD_CLAIMED_FROM_POOL",
  "resource_type": "lead",
  "resource_id": "lead_456",
  "status_code": 200,
  "details": {
    "lead_phone": "098****412",  // Luôn ẩn
    "pool_name": "Team Pool A",
    "cooldown_remaining_sec": 3480
  }
}
```

### 2.5 **Polyglot Performance & Multi-Platform** (Đa công nghệ, Hiệu năng)

**Triết lý:**
- **Go**: Linh hoạt, nhanh deploy, tốt cho nghiệp vụ luồng duyệt phức tạp
- **Rust**: Tốc độ cực đại, an toàn bộ nhớ cho Kho số, Phân bổ, SLA, Tài chính
- **Chuẩn hóa API:** gRPC + Connect-RPC cho Backend, JSON REST cho Webhook
- **Frontend:** Web (React 19) lúc này, Mobile (Rust Core + Native UI) sau

---

## 3. CÁC BÀI TOÁN TRỌNG TÂM CẦN GIẢI QUYẾT TRONG PHASE 1

### 3.1 Bài toán 1: Tách biệt Admin & Business User

**Thách thức:**
- Hai hệ thống đăng nhập hoàn toàn riêng biệt
- Database schema riêng (hoặc ít nhất là Namespace riêng)
- JWT token hoàn toàn không truyền qua lại

**Cách giải:**
→ Chi tiết trong file **02-account-hierarchy-design.md**

### 3.2 Bài toán 2: Quản lý Cây Tổ chức 6 Cấp Động

**Thách thức:**
- Tạo, chỉnh sửa, xóa nút trong cây không làm phá vỡ dữ liệu
- Truy vấn nhanh cây với 10.000 nút
- Điều chuyển nhân viên giữa các nhánh

**Cách giải:**
→ Chi tiết trong file **02-account-hierarchy-design.md** (Phần `ltree` PostgreSQL)

### 3.3 Bài toán 3: Phân bổ Data Phân tầng có Khóa/Xuyên tầng

**Thách thức:**
- Thuật toán chia đều (Round-Robin) hay chia theo tỷ lệ (Weighted)
- CEO khóa quyền chia của Ban/Phòng để buộc xuyên tầng
- Lịch sử chia data, audit trail

**Cách giải:**
→ Chi tiết trong file **03-data-distribution-engine.md**

### 3.4 Bài toán 4: Kho số An toàn - Zero Leakage

**Thách thức:**
- API Kho số tuyệt đối không trả SĐT thô (kiểm tra DevTools)
- Chống Race Condition khi 100 sale bấm cùng lúc
- Rate limit 10 lead/giờ per sale, không bỏ sót

**Cách giải:**
→ Chi tiết trong file **04-pool-engine-security.md**

### 3.5 Bài toán 5: Thông báo 3 Tầng & Chống Bão Spam

**Thách thức:**
- Admin, Cấp trên, Cá nhân đều có quyền cấu hình thông báo
- 300 data trong 2 phút không được bắn 300 thông báo
- Gom thông báo theo khoảng thời gian hoặc số lượng

**Cách giải:**
→ Chi tiết trong file **05-notification-system.md**

---

## 4. PHẠM VI GIAI ĐOẠN 1 (MVP Core)

### ✅ Những gì sẽ làm trong Phase 1:

| Thành phần | Mô tả | Mục tiêu hoàn thành |
|-----------|------|-------------------|
| **IAM & Org Hierarchy** | 2 loại tài khoản, 6 cấp, State Machine, Link mời | Tạo nhân sự, quản lý phân cấp hoàn toàn |
| **Lead CRUD** | Thêm/sửa/xem data, Import Excel, Webhook | Nạp data từ nhiều kênh |
| **Data Distribution** | Phân bổ, cấu hình SWRR, khóa cấp | Chia data tự động/thủ công |
| **Data Pool** | Kho số đa tầng, chống rò rỉ, rate limit | Lấy data an toàn, không bị spam |
| **SLA Automation** | Trạng thái động, tự động đếm, tự động thu hồi | Quản lý vòng đời data tự động |
| **Notification** | 7 nhóm thông báo, 3 tầng cấu hình, Digest | Thông báo đúng người đúng lúc |
| **Audit Log** | 100% ghi log, Kafka → ClickHouse | Truy xuất hoàn toàn, không bỏ sót |

### ❌ Những gì NOT trong Phase 1 (Chuyển sang Phase 2-3):

| Thành phần | Lý do hoãn | Thời điểm dự kiến |
|-----------|----------|------------------|
| **MXV Finance & 3-Stream Commission** | Phức tạp tính toán, cần kiểm thử tài chính kỹ | Phase 2 (Q1 2027) |
| **Internal Messaging System** | Chờ sẵn hook, không code logic chat | Phase 3 (Q2 2027) |
| **Mobile App (Android/iOS)** | Dùng Rust Core sau, Mobile UI native | Phase 3 (Q2-Q3 2027) |
| **Advanced Analytics & BI** | Chờ dữ liệu tích lũy 2-3 tháng | Phase 2 (Q1 2027) |

---

## 5. DANH SÁCH ĐỀ XUẤT CÂU HỎI TĂNG CẢI THIỆN THIẾT KẾ

Trước khi tôi viết chi tiết các phần tiếp theo, có những câu hỏi bạn cần trả lời:

1. **Về Trạng thái Data:**
   - Bạn muốn **Admin tạo thêm trạng thái mới** hay chỉ **sắp xếp lại thứ tự** các trạng thái có sẵn?
   - Liệu có cần **Trạng thái ẩn** (không hiển thị ở dropdown nhưng vẫn tồn tại) hay **Xóa vĩnh viễn**?

2. **Về Phân bổ Data:**
   - Khi **Sale quay lại từ kho số đẩy data về**, bạn muốn **giữ nguyên `marketing_owner_id`** (người MKT mang về) hay **cập nhật thành Sale hiện tại**?

3. **Về Hoa hồng & Điểm đánh giá:**
   - **Điểm ẩn (`hidden_score`)** - bạn có muốn áp dụng từ Phase 1 hay chỉ prepare sơ trong cơ sở dữ liệu, code logic ở Phase 2?

4. **Về Import Data:**
   - Khi import Excel, bạn muốn **nén nó sau 30 ngày không gọi** hay **giữ nguyên**?
   - Có nên áp dụng **Fuzzy match** để check trùng (ví dụ: `0901234567` vs `+84901234567` được coi là cùng SĐT)?

5. **Về Mobile:**
   - Có cần thiết kế **Offline Mode** (Sales vào kho đậu xe, không có mạng vẫn xem được data cache)?

---

## 🎯 BƯỚC TIẾP THEO

Hãy trả lời 5 câu hỏi trên hoặc bỏ qua nếu bạn hoàn toàn tin tôi (tôi sẽ chọn default tối ưu nhất).

Sau đó, tôi sẽ tiếp tục viết **02-account-hierarchy-design.md** chi tiết từng phần.

