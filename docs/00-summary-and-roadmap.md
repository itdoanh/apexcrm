# 00. TÓM TẮT THIẾT KẾ HỆ THỐNG & ROADMAP PHÁT TRIỂN

**Thời gian:** Tạo tài liệu ngày 28 tháng 11 năm 2026  
**Phạm vi:** Giai đoạn 1 (MVP Core) - Phân tích & Thiết kế CHI TIẾT (KHÔNG CODE)  
**Tác giả:** Kiro AI Design System

---

## 📌 1. TỔNG QUAN HỆ THỐNG

### 1.1 Bản Chất Apex Fintech CRM

Apex Fintech CRM **KHÔNG phải CRM bán lẻ tiêu chuẩn**. Đó là hệ thống quản lý dữ liệu & tài chính cấp doanh nghiệp giải quyết **5 bài toán cực kỳ phức tạp:**

1. **Multi-Tree Org Hierarchy** – Cây 6 cấp, nhiều CEO độc lập
2. **Data Segregation** – Tách quyền từng phòng ban (Sales ≠ Marketing ≠ HR)
3. **Hierarchical Routing** – Phân bổ data với khóa/xuyên tầng
4. **Zero-Leakage Pool** – Kho số chống rò rỉ SĐT thô 100%
5. **Financial Ledger** – Sổ cái hoa hồng 3 nguồn liền mạch

### 1.2 5 Nguyên Tắc Thiết Kế Tối Thượng

| # | Nguyên Tắc | Mục đích | Áp dụng |
|---|-----------|--------|--------|
| **1** | **Strict Identity Separation** | Tách biệt Admin & Business User hoàn toàn | JWT Issuer, DB Schema, Cổng riêng |
| **2** | **Zero-Trust PII & BOLA Guard** | Bảo vệ dữ liệu khách hàng & chống unauthorized access | DTO masked, Data Scope Guard, IDOR test |
| **3** | **Policy-Driven Hierarchy** | Quyền tính từ cây, không hard-code | ltree, Org Path cache, Dynamic manifest |
| **4** | **Zero-Omission Auditability** | 100% ghi log, không bỏ sót | PostgreSQL Outbox → ClickHouse, APPEND-ONLY |
| **5** | **Polyglot Performance** | Dùng đúng công nghệ cho bài toán | Go (IAM), Rust (Distribution/Pool/SLA), React (Web) |

---

## 📂 2. CẤU TRÚC TÀI LIỆU THIẾT KẾ (9 FILES)

```
c:\code\apexcrm\docs\
├── 00-summary-and-roadmap.md      ← Bạn đang đọc
├── 01-business-analysis.md         ← Phân tích bài toán, 5 nguyên tắc, phạm vi Phase 1
├── 02-account-hierarchy-design.md  ← Tài khoản 2 loại, 6 cấp, State Machine, Link mời
├── 03-data-distribution-engine.md  ← Phân bổ data, SWRR, Khóa/Xuyên tầng, Policy Engine
├── 04-pool-engine-security.md      ← Kho số đa tầng, Zero-Leakage, Rate Limit, BOLA
├── 05-notification-system.md       ← 7 nhóm thông báo, 3 tầng config, Digest Aggregator
├── 06-technology-stack.md          ← Ma trận công nghệ, HTTP/3, gRPC, WebGPU, WASM
├── 07-frontend-design-system.md    ← Frontend, Design Tokens, UI Blueprint 8 màn hình
├── README.md                      ← Index & hướng dẫn đọc theo vai trò
└── PENDING-QUESTIONS.md           ← 23 câu hỏi cần PO/Tech Lead trả lời
```

---

## 🎯 3. PHẠM VI GIAI ĐOẠN 1 (MVP Core - 12 tuần)

### 3.1 ✅ Những Gì Sẽ Làm (Phase 1)

| Thành phần | Mô tả | Ưu tiên |
|-----------|------|--------|
| **IAM & Org Hierarchy** | 2 tài khoản, 6 cấp, State Machine, Link mời, Bootstrap Mode | 🔴 P0 |
| **Lead CRUD** | Thêm/sửa/xem, Import Excel, Google Sheets, Webhooks | 🔴 P0 |
| **Data Distribution** | Auto Round-Robin, Weighted SWRR, Manual, Policy Engine | 🔴 P0 |
| **Data Pool (Kho số)** | Đa tầng, Keyset pagination, Atomic claim, Rate limit 10/1h | 🔴 P0 |
| **SLA Automation** | Trạng thái động, Đếm (Lần 1/2/3), Thu hồi tự động | 🔴 P0 |
| **Notification System** | 7 nhóm, 3 tầng config, Digest (5m/15m/1h), Real-time | 🔴 P0 |
| **Audit Log Pipeline** | 100% ghi log, PostgreSQL Outbox → ClickHouse, APPEND-ONLY | 🔴 P0 |
| **Web UI** | Trang chủ, Quản lý nhân sự, Phân bổ data, Kho số, Thông báo | 🔴 P0 |
| **Design System & UI Blueprint** | Tokens, Shell, 8 màn hình trọng yếu (xem file 07) | 🔴 P0 |
| **Infrastructure** | K8s (Single Region VN), PostgreSQL, Valkey, Kafka, ClickHouse | 🔴 P0 |

### 3.2 ❌ Những Gì NOT (Chuyển Phase 2-3)

| Thành phần | Lý do | Thời điểm dự kiến |
|-----------|------|-----------------|
| **MXV Finance & 3-Stream Commission** | Phức tạp tính toán, cần kiểm thử tài chính kỹ | Phase 2 (Q1 2027) |
| **Internal Messaging System** | Chờ sẵn hook, không code logic chat | Phase 3 (Q2 2027) |
| **Mobile App (Android/iOS)** | Dùng Rust Core sau, Mobile UI native | Phase 3 (Q2-Q3 2027) |
| **Advanced Analytics & BI Dashboard** | Chờ dữ liệu tích lũy 2-3 tháng | Phase 2 (Q1 2027) |
| **Multi-Region Replication** | Phase 1 Single Region, Phase 2 mở rộng | Phase 2 (Q4 2026-Q1 2027) |

---

## 🔧 4. MỘT SỐ CÂU HỎI PENDING CẦN CÓ ĐÁP ÁN RỊ

### 4.1 Từ File 01 (Business Analysis)

1. **Trạng thái Data:**
   - Admin tạo thêm trạng thái mới hay chỉ sắp xếp lại?
   - Có trạng thái ẩn hay xóa vĩnh viễn?
   
2. **Phân bổ Data:**
   - Khi Sale quay từ kho → giữ `marketing_owner_id` hay cập nhật?
   
3. **Điểm Ẩn (`hidden_score`):**
   - Phase 1 hay Phase 2?
   
4. **Import Data:**
   - Nén data sau bao lâu? Fuzzy match SĐT?
   
5. **Mobile:**
   - Offline mode cần thiết không?

### 4.2 Từ File 02 (Account & Hierarchy)

1. **Link mời TTL:** 30 ngày? 15 ngày? Vô thời hạn?
2. **Re-hire:** Giữ Mã NV cũ hay sinh mới?
3. **Quyền Override:** Giám đốc override Trưởng phòng OK?
4. **IP Whitelist:** Admin bắt buộc hay recommended?

### 4.3 Từ File 03 (Distribution)

1. **3 mode chia:** Round-Robin, Weighted SWRR, Manual có đủ?
2. **Passthrough:** Phase 1 hay Phase 2?
3. **Thay đổi Policy động:** Áp dụng ngay hay từ lead tới?
4. **Báo cáo Phân bổ:** Phase 1 hay Phase 2?

### 4.4 Từ File 04 (Pool & Security)

1. **Soft Limit:** Dùng? (50 lead đang chăm sóc tối đa?)
2. **Phone Masked:** `098****412` hay `***** *****`?
3. **Pool Priority:** Tính sẵn hay tính runtime?
4. **WebSocket:** WebTransport hay HTTP Polling?

### 4.5 Từ File 05 (Notification)

1. **Realtime:** WebSocket hay HTTP Polling mỗi 10s?
2. **FCM/APNs:** Phase 1 hay Phase 3?
3. **Markdown Body:** Rich text hay plain text?

### 4.6 Từ File 06 (Technology Stack)

1. **SLA Monitoring:** Prometheus hay CloudWatch?
2. **CI/CD:** GitHub Actions hay GitLab CI?
3. **Git Workflow:** Mono-repo hay Multi-repo?
4. **IaC:** Terraform hay Pulumi?

---

## 📊 5. TIMELINE PHÁT TRIỂN PHASE 1 (12 tuần)

> Đã đồng bộ với Master SAD (`yeucau.md` §11.1): Giai đoạn 1 = **10–12 tuần**.
> Nếu giữ mốc 6 tháng thì rủi ro trượt tiến độ cao vì thiếu ~50% nhân lực so với 22 FTE.

```
Tuần 1-2 (Dec 2026):
  [Finalize design] Q&A, approval, SQL DDL + Protobuf contract
  [Infra Setup] K8s cluster, DB, Kafka, Valkey, ClickHouse, MinIO

Tuần 3-6 (Dec 2026 - Jan 2027):
  [Backend Core] Go: IAM + Org Tree (6 cấp), Lead CRUD, Ingestion
                   Rust: Distribution (SWRR + Khóa/Xuyên tầng), Pool (Atomic claim)
  
Tuần 7-9 (Jan 2027):
  [Backend Continuation] SLA Automation, Notification + Digest, Audit Pipeline (ClickHouse)
  [Frontend] React scaffolding, Dual Portal, IAM flows, Layout & Design System

Tuần 10-11 (Feb 2027):
  [Integration] Cross-service, Frontend: Distribution Studio, Pool Arena, Notification Center
  [QA] Functional, Security test (IDOR/BOLA, PII scan), Load test

Tuần 12 (Feb 2027):
  [UAT với nghiệp vụ thật] + [Go-Live Preparation]

Phase 1 Release: **cuối Feb 2027**
```

**Giai đoạn sau (không nằm trong cam kết Phase 1):**
- Phase 2 (Q1-Q2 2027): Quản trị Khách hàng MXV, Tài chính, Hoa hồng 3 nguồn, P&L/ROI.
- Phase 3 (Q2-Q3 2027): Mobile App (Rust Core) + Nhắn tin nội bộ.
- Multi-Region Replication: **chỉ sau Go-Live Phase 1** (không mở trước khi có vận hành thực tế).

---

## 📈 6. ESTIMATE EFFORT & RESOURCE

### 6.1 Phân Công Theo Role

```
Backend (12 engineers):
  - IAM & Org (2 Go engineers) → 1-2 months
  - Lead CRUD (2 Go engineers) → 1-2 months
  - Distribution Engine (2 Rust engineers) → 1.5-2 months
  - Pool & SLA (2 Rust engineers) → 1.5-2 months
  - Notification & Audit (2 engineers) → 1-1.5 months
  - Infra & DevOps (2 engineers) → 2 months (parallel)

Frontend (6 engineers):
  - Layout & Components (2 React engineers) → 2-3 months
  - IAM Flows (1 engineer) → 1 month
  - Distribution UI (1 engineer) → 1-1.5 months
  - Pool & SLA UI (1 engineer) → 1-1.5 months
  - Notification UI (1 engineer) → 1 month

QA (4 engineers):
  - Test planning & strategy (1) → ongoing
  - Functional testing (1) → 2-3 months
  - Load & Security testing (1) → 1.5-2 months
  - Integration testing (1) → 1-2 months

**Total: 22 FTE, 12 tuần (≈ 5.5 tháng công nhân, cần ~16-18 FTE thực tế)**
```

### 6.2 Risk & Mitigation

| Risk | Mức độ | Mitigation |
|------|-------|-----------|
| **Golang ↔ Rust integration complexity** | 🟠 Medium | Protobuf contract từ sớm, mock service |
| **PostgreSQL ltree performance** | 🟠 Medium | Index tối ưu, bench test đầu |
| **Atomic rate limiting (Lua scripting)** | 🟡 Low | Rust unit test, Redis cluster test |
| **Data security (SĐT leak)** | 🔴 High | DTO audit, IDOR test suite (tự động) |
| **Hẹp hẻo timeline** | 🟠 Medium | Start parallel (K8s while designing) |

---

## 🚀 7. BƯỚC TIẾP THEO (IMMEDIATE ACTION)

### 7.1 Tuần Này (Nov 28 - Dec 4)

- [ ] **Bạn review 9 file tài liệu** (00-07 + README + PENDING-QUESTIONS), ghi chú câu hỏi
- [ ] **Trả lời 20+ pending questions** từ các file
- [ ] **Confirm ngôn ngữ, tech stack** (Go vs Rust ratio)
- [ ] **Assign PO, Tech Lead** tham gia review

### 7.2 Tuần Tới (Dec 5-11)

- [ ] **Tech design review** với team
- [ ] **Refine design** dựa vào feedback
- [ ] **Prototype 1 flow** (IAM: Signup → Approve → Active)
- [ ] **SQL DDL draft** (tất cả bảng Phase 1)
- [ ] **Protobuf contracts draft** (IAM, Distribution, Pool)

### 7.3 Tuần Thứ 3 (Dec 12-18)

- [ ] **Final approved design docs** (vào repo)
- [ ] **Infrastructure as Code** (Terraform draft)
- [ ] **Kick-off meeting**: Team + Stakeholder
- [ ] **Sprint 1 planning** (Infra + IAM core)

---

## 📚 8. DANH SÁCH ĐỌC THÊM & REFERENCE

### 8.1 Công nghệ chính

- **PostgreSQL ltree & GiST Index:** [Docs](https://www.postgresql.org/docs/current/ltree.html)
- **Kafka Design Patterns:** [Confluent Blog](https://www.confluent.io)
- **gRPC best practices:** [gRPC docs](https://grpc.io/docs)
- **Rust Tokio async:** [Tokio tutorial](https://tokio.rs)
- **HTTP/3 QUIC:** [RFC 9000](https://datatracker.ietf.org/doc/html/rfc9000)
- **WebAssembly:** [MDN WASM](https://developer.mozilla.org/en-US/docs/WebAssembly)

### 8.2 Security & Testing

- **OWASP BOLA/IDOR:** [OWASP API](https://owasp.org/www-project-api-security)
- **Data encryption best practices:** [NIST 800-175B](https://nvlpubs.nist.gov/nistpubs)
- **Load testing:** [K6 docs](https://k6.io)
- **Chaos engineering:** [Chaos Monkey](https://github.com/Netflix/SimianArmy)

---

## ✅ CHECKLIST TỔNG QUÁT

- [ ] **8 Design Documents** (00-07 + README + PENDING-QUESTIONS) đã tạo xong (~200 KB)
- [ ] **Tất cả Pending Questions** (20+) được liệt kê rõ ràng
- [ ] **Team review** hoàn thành trong 1-2 tuần
- [ ] **Final design approved** từ PO, CTO, Tech Lead
- [ ] **SQL DDL draft** (tất cả bảng) sẵn sàng
- [ ] **Protobuf contracts** xác định
- [ ] **Tech spike** (IAM flow) thành công
- [ ] **Infrastructure** test trong staging

---

## 🎯 TỔNG KẾT

### Những Gì Đạt Được Trong Giai Đoạn Này (Design)

✅ **Phân tích toàn diện:** 5 bài toán phức tạp, 5 nguyên tắc thiết kế tối thượng  
✅ **Kiến trúc chi tiết:** 9 phần hệ thống, hơn 50 bảng dữ liệu, 100+ API endpoint  
✅ **Công nghệ cân bằng:** Go (linh hoạt), Rust (hiệu năng), React (frontend)  
✅ **Bảo mật cấu hình:** Zero-leakage, BOLA guard, PII audit trails  
✅ **Hiệu năng mục tiêu:** Rõ ràng SLA (P95 < 30ms Pool, P99 < 60ms Claim)  
✅ **UI Blueprint:** Design tokens + 8 màn hình trọng yếu chốt trước khi code Frontend  
✅ **Scaling-ready:** Single Region đầu → Multi-Region sau  

### Bước Tiếp Theo

🔜 **Bạn trả lời 20+ pending questions**  
🔜 **Team review design documents**  
🔜 **Approve & lock design**  
🔜 **Bắt đầu development Phase 1**  
🔜 **Target Go-Live: cuối Feb 2027**

---

**Document Version:** v1.0  
**Last Updated:** 28 Nov 2026  
**Next Review:** 2 Dec 2026  
**Status:** ⏳ Pending your Q&A
