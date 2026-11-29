# 📑 INDEX & NAVIGATION - BỘ THIẾT KẾ HỆ THỐNG APEX FINTECH CRM

**Phạm vi:** Giai đoạn 1 (MVP Core) - Phân tích & Thiết kế CHI TIẾT  
**Ngôn ngữ:** Tiếng Việt  
**Cấp độ:** Cho Team Leader, Architect, Senior Dev, PO

---

## 📚 DANH SÁCH 9 DOCUMENTS

### 🎯 [00-summary-and-roadmap.md](00-summary-and-roadmap.md) - **TÓM TẮT & ROADMAP**
**Dành cho:** Everyone (tổng quát, 10 phút đọc)

Nội dung:
- Bản chất hệ thống & 5 bài toán phức tạp
- 5 nguyên tắc thiết kế tối thượng
- Phạm vi Phase 1 ✅ vs Phase 2-3 ❌
- Timeline & Resource estimate (22 FTE, 6 months)
- 20+ Pending questions chờ trả lời
- Checklist & Next steps

**Lý do đọc:** Hiểu rõ big picture, scope, risk, timeline

---

### 💼 [01-business-analysis.md](01-business-analysis.md) - **PHÂN TÍCH NGHIỆP VỤ**
**Dành cho:** PO, Business Analyst, Tech Lead (20 phút)

Nội dung:
- Bối cảnh Apex Fintech (MXV, CQG, Khóa đào tạo)
- 5 bài toán phức tạp cấp doanh nghiệp
  1. Multi-Tree Org Hierarchy
  2. Data Segregation (Sales ≠ Marketing ≠ HR)
  3. Hierarchical Distribution
  4. Zero-Leakage Pool
  5. Financial Ledger
- 5 Nguyên tắc Thiết kế Tối Thượng
  1. Strict Identity Separation
  2. Zero-Trust PII & BOLA Guard
  3. Policy-Driven Hierarchy
  4. Zero-Omission Auditability
  5. Polyglot Performance
- Phạm vi Phase 1 & Pending questions

**Lý do đọc:** Hiểu vấn đề cốt lõi, không phải CRM bán lẻ bình thường

---

### 👥 [02-account-hierarchy-design.md](02-account-hierarchy-design.md) - **TÀI KHOẢN & CÂY TỔ CHỨC 6 CẤP**
**Dành cho:** Architect, Backend Lead (45 phút)

Nội dung:
- **Tách biệt 2 loại tài khoản:**
  - System Admin (Ngoài cây, JWT Issuer A)
  - Business User (Trong cây, JWT Issuer B)
- **Cây 6 Cấp Phân cấp:**
  - L1: CEO (Tổng Giám đốc)
  - L2: Director (Giám đốc)
  - L3: Division Manager (Quản lý Ban)
  - L4: Dept Manager (Trưởng phòng) ← Min level tạo Link mời
  - L5: Team Leader (Trưởng nhóm)
  - L6.1-L6.3: Staff (Sale/Chuyên viên/Thực tập sinh)
- **Chức năng Chuyên biệt:** SALES, MARKETING, HR, OPERATIONS, ADMIN_OFFICE
- **State Machine 4 Trạng thái:**
  - NEW → PENDING_DEPT_APPROVAL → PENDING_HR_APPROVAL → ACTIVE → INACTIVE
- **Luồng Đăng ký qua Link mời (Standard Path)**
- **Luồng Đăng ký Tự do (System Admin xử lý)**
- **Luồng Nghỉ việc & Tái kích hoạt (Bàn giao dữ liệu)**
- **Điều chuyển & Thăng/Giáng cấp**
- **DDL SQL & Pseudocode các handler chính**

**Lý do đọc:** Nền tảng cho tất cả quyền, hậu kiếp dữ liệu, audit trail

---

### 📊 [03-data-distribution-engine.md](03-data-distribution-engine.md) - **CÔNG CỤ PHÂN BỔ DATA ĐA TẦNG**
**Dành cho:** Backend Lead, Routing Architect (45 phút)

Nội dung:
- **Policy Engine:** Tính quyền từ cây (Root → User), 3-Tier resolution
- **Thuật toán Phân bổ:**
  - AUTO_ROUND_ROBIN (Chia đều)
  - AUTO_WEIGHTED với SWRR (Smooth Weighted Round-Robin – Nginx)
  - MANUAL (Holding Queue – Trưởng phòng chia thủ công)
  - DIRECT_PASSTHROUGH (Xuyên tầng, khóa cấp trung gian)
- **Bảng Lưu trữ:** distribution_policies, distribution_state
- **Luồng Từng Lead:** Từ CEO tier tới Sale tier (Real-world example)
- **Bảng Nguồn & Campaign** (Tracking UTM, ROI/CPL, Hoa hồng MKT)
- **Checklist công cụ phân bổ**

**Lý do đọc:** Thuật toán phân bổ sẽ chạy 100.000 lần/ngày, phải tối ưu

---

### 🔐 [04-pool-engine-security.md](04-pool-engine-security.md) - **KỸ THUẬT KHO SỐ & BẢO MẬT ZERO-LEAKAGE**
**Dành cho:** Security Engineer, Backend Lead, Architect (45 phút)

Nội dung:
- **Kho Số là gì?** (Dữ liệu được chia sẻ, giới hạn nhận 10 lead/1h)
- **Kiến trúc Kho Đa tầng:** CEO → GĐ → Ban → Phòng → Nhóm → Sale
- **Bảng Lưu trữ:** leads, lead_ownership_history, status_sla_rules
- **Bảo mật Zero-Leakage:**
  - DTO riêng PoolLeadSummaryDTO (chỉ trả phone_masked)
  - Tuyệt đối KHÔNG trả phone_encrypted, phone_hash
  - Tách Output DTO từ Input DTO
- **Luồng Lấy Lead (Atomic Claim):**
  - Bước 1: Check Rate Limit (Redis Lua)
  - Bước 2: Atomic SQL Update
  - Bước 3: Giải mã SĐT (ĐƯỢC TRẢ LÚC NÀY)
  - Bước 4: Phát Kafka Event
  - Bước 5: WebSocket Real-time Eviction
- **Chống BOLA/IDOR:** Data Scope Guard Middleware
- **Chống Hoarding:** Rate Limit (Sliding Window)
- **Tối ưu SQL:** Partial Composite Index, Keyset Pagination
- **Hiệu năng:** P95 < 30ms (List), P99 < 60ms (Claim)

**Lý do đọc:** SĐT là tài sản quý nhất, phải bảo vệ 100%, không được rò rỉ

---

### 🔔 [05-notification-system.md](05-notification-system.md) - **HỆ THỐNG THÔNG BÁO ĐA TẦNG**
**Dành cho:** Backend Lead, Frontend Lead, Product Manager (45 phút)

Nội dung:
- **7 Nhóm Thông báo:**
  1. Toàn hệ thống (SYSTEM_GLOBAL)
  2. Bảo trì & Cập nhật (SYSTEM_MAINTENANCE)
  3. Nội bộ Công ty (COMPANY_ANNOUNCEMENT)
  4. Data & Phân bổ (DATA_DISTRIBUTION) – 3 loại (Manual/Auto/Assign)
  5. Lương & Hoa hồng (PAYROLL_COMMISSION)
  6. Nhân sự & Phê duyệt (HR_APPROVAL)
  7. SLA & Giám sát (SLA_COMPLIANCE)
- **Cơ chế 3 Tầng Cấu hình:**
  - Tầng 1: System Admin (Lock global)
  - Tầng 2: Ancestor (CEO/GĐ cấu hình cho cấp dưới)
  - Tầng 3: Personal (Cá nhân chọn)
- **Policy Resolution:** Luồng tính quyền hiệu lực từ Root → User
- **Digest Aggregator:** Chống bão thông báo (5m/15m/1h)
  - Nếu 300 lead trong 2 phút → gom thành 1 thông báo tóm tắt
  - Rust Worker quét mỗi 60 giây
- **Trung tâm Thông báo (Notification Center):**
  - Master-Detail 2 cột (giống Email)
  - Tab theo danh mục (Tất cả, Chưa đọc, Data, Lương, Công ty, SLA)
  - Tab Cài đặt (3-tier policy selector)
- **Bảng:** notification_policies, notification_broadcasts, user_notifications, notification_events
- **Checklist**

**Lý do đọc:** Thông báo quản lý kỳ vọng & KPI của người dùng

---

### 🛠️ [06-technology-stack.md](06-technology-stack.md) - **MA TRẬN CÔNG NGHỆ CHI TIẾT**
**Dành cho:** CTO, Tech Lead, DevOps Lead (40 phút)

Nội dung:
- **Ma trận Ngôn ngữ & DB cho 9 Phân hệ:**
  1. Edge Gateway (Envoy Proxy + Go BFF)
  2. IAM (Go 1.24+, PostgreSQL 17)
  3. Lead CRUD (Go 1.24+, PostgreSQL 17, MinIO)
  4. Distribution (Rust, PostgreSQL 17, Valkey)
  5. Pool (Rust, PostgreSQL 17, Valkey Lua)
  6. SLA (Rust, Valkey ZSET, PostgreSQL verify)
  7. Notification (Rust + Go, PostgreSQL, Valkey)
  8. Audit Log (Go Outbox, Rust Consumer, ClickHouse)
  9. HR/Ops (Go 1.24+, PostgreSQL 17)
- **Chi tiết từng Phân hệ:** Ngôn ngữ, DB, Giao thức, Hiệu năng mục tiêu, Code pattern
- **Công nghệ Tiên tiến:**
  - HTTP/3 (QUIC) – Giảm latency, Head-of-Line blocking
  - gRPC + Connect-RPC – Type-safe, 60-75% bandwidth nhẹ
  - WebTransport + WebSocket – Real-time, Fallback
  - WebGPU + WebGL2 – GPU rendering, Edge AI (OCR), Fallback
  - Rust → WASM – Logic phía browser, Security + Speed
- **Infrastructure:** K8s Single Region, Istio service mesh, TLS 1.3
- **Checklist công nghệ**

**Lý do đọc:** Quyết định tech stack ảnh hưởng tới timeline, cost, scalability

---

### 🎨 [07-frontend-design-system.md](07-frontend-design-system.md) - **FRONTEND, DESIGN SYSTEM & UI BLUEPRINT**
**Dành cho:** Frontend Lead, UI Engineer, Product Designer, QA UI (40 phút)

Nội dung:
- **Kiến trúc Frontend:** React 19 + TS + Vite, Feature-Sliced Design (FSD), 2 bundle riêng Admin vs CRM
- **Công nghệ:** TanStack Router/Query/Table/Virtual, Tailwind v4 + shadcn/ui, React Flow, ECharts, Zustand
- **Design Tokens:** Bảng màu Light/Dark/Admin (Cobalt vs Violet), Typography tabular-nums, Spacing/Radius, Density Switcher
- **Global Application Shell:** Sidebar 240/64px, Topbar 56px, Slide-over Drawer, Banner bảo trì
- **UI Capability Manifest:** Schema + contract API, Feature Flags, route động theo quyền
- **Realtime Client:** WebSocket multiplexing theo namespace, auto-reconnect + re-sync
- **High-Velocity Tables:** Virtual scroll, cột ghim, chunk pagination, keyboard nav
- **8 màn hình trọng yếu:** Dual Auth, Org Tree Canvas, Distribution Studio (WASM simulator), My Leads + Drawer, Pool Arena, Marketing/3-Stream Ledger, Admin Portal, Notification Center
- **A11y (WCAG AA) & Performance Budget**
- **Phase 3 Messaging Readiness Hooks**

**Lý do đọc:** Chốt trực quan & chuẩn UI/UX trước khi lập trình Frontend

---

## 🎯 HOW TO USE THESE DOCUMENTS

### Nếu bạn là **Product Owner / Manager**
Đọc theo thứ tự:
1. **00-summary-and-roadmap** (10 min) – Hiểu scope & timeline
2. **01-business-analysis** (20 min) – Vấn đề cốt lõi
3. **02-account-hierarchy** (Skim 15 min) – User management
4. **00 again** – Confirm trả lời pending questions

---

### Nếu bạn là **CTO / Tech Lead / Architect**
Đọc theo thứ tự:
1. **00-summary-and-roadmap** (20 min) – Overview + Risk
2. **01-business-analysis** (30 min) – 5 Principles
3. **02, 03, 04, 05, 06** (2 hours) – Detailed design cho từng domain
4. **Tech spike discussion** – IAM flow, Distribution SWRR, Pool Atomic claim

---

### Nếu bạn là **Backend Engineer (Go)**
Dành cho IAM & Lead CRUD:
1. **02-account-hierarchy** (45 min) – State machine, luồng approval
2. **03-data-distribution** (30 min) – Policy engine design (tích hợp sang IAM)
3. **02 again** – DDL, Pseudocode

---

### Nếu bạn là **Backend Engineer (Rust)**
Dành cho Distribution, Pool, SLA:
1. **03-data-distribution** (45 min) – SWRR algorithm
2. **04-pool-engine-security** (45 min) – Atomic claim, rate limit
3. **03 again** – Policy resolution engine

---

### Nếu bạn là **Frontend Engineer (React)**
1. **00-summary-and-roadmap** (10 min) – Scope
2. **07-frontend-design-system** (40 min) – Design tokens, Shell, Manifest, 8 màn hình ⭐
3. **02-account-hierarchy** (Skim 20 min) – UI flows
4. **03-data-distribution** (30 min) – Distribution UI/Policy config
5. **04-pool-engine-security** (20 min) – Pool UI
6. **05-notification-system** (40 min) – Notification Center 2-column layout

---

### Nếu bạn là **QA / Test Engineer**
1. **00-summary-and-roadmap** (10 min) – Risk & checklist
2. **01-business-analysis** (30 min) – 5 Principles (IDOR, PII)
3. **02, 03, 04, 05** (skim 1 hour) – Test scenarios per module
4. **04-pool-engine-security** (40 min) – BOLA/IDOR test cases
5. **07-frontend-design-system** (30 min) – UI blueprint + a11y + performance budget

---

### Nếu bạn là **DevOps / SRE**
1. **00-summary-and-roadmap** (20 min) – Infra requirement
2. **06-technology-stack** (40 min) – K8s, Istio, DB sizing
3. Tech spike – Infra as Code (Terraform/Pulumi)

---

## 📋 PENDING QUESTIONS TO ANSWER (Bạn trả lời)

### From File 01
- [ ] Trạng thái Data: Custom hay fixed list?
- [ ] Import Excel: Nén sau bao lâu?
- [ ] Điểm Ẩn: Phase 1 hay Phase 2?

### From File 02
- [ ] Link mời TTL: 30 days?
- [ ] Re-hire: Giữ hay sinh Mã NV mới?

### From File 03
- [ ] 3 routing modes đủ không?
- [ ] Passthrough: Phase 1 hay Phase 2?

### From File 04
- [ ] Soft Limit chăm sóc: Dùng không?
- [ ] WebSocket: WebTransport hay HTTP polling?

### From File 05-06
- [ ] FCM/APNs: Phase 1 hay Phase 3?
- [ ] CI/CD: GitHub hay GitLab?

---

## 📞 NEXT STEPS

1. **Review tất cả 9 documents** (2-3 ngày)
2. **Team discussion** (1 session)
3. **Trả lời pending questions** (1 day)
4. **Final approval** từ PO, CTO, Tech Lead
5. **Lock design** → Start development
6. **SQL DDL finalize**
7. **Protobuf contracts finalize**
8. **Tech spike** (1-2 weeks)

---

**Version:** v1.0  
**Last Updated:** 28 Nov 2026  
**Next Review:** 2 Dec 2026  
**Status:** ⏳ Awaiting your feedback

