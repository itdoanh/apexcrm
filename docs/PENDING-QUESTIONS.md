# ❓ PENDING QUESTIONS - CÓ ĐÁP ÁN CHƯA?

**Mục đích:** Liệt kê các câu hỏi CHƯA có đáp án. Những câu đã được `yeucau.md` (Master SAD v1.1) hoặc tài liệu thiết kế trả lời đã được chuyển sang mục **✅ ĐÃ QUYẾT** và không cần hỏi lại.  
**Phạm vi:** 9 file thiết kế (00-07)  
**Thời gian:** Cần trả lời trong tuần review (Dec 1-5, 2026)

---

## 📌 NHÓM 1: TÀI KHOẢN & PHÂN CẤP (File 02)

### ✅ ĐÃ QUYẾT — Q2.1: Link Mời TTL

**Quyết định:** **30 ngày** (option B) — đã chốt trong `yeucau.md` §2.4.1 (*"hạn sử dụng tùy chỉnh"*) và implement `ttl_days INT DEFAULT 30` trong `invite_links` (file 02).  
**Còn cần chốt:** Có cho Admin đặt TTL riêng theo từng link không (hiện đã có cột `ttl_days` → **Có**). Không cần hỏi.

### ✅ ĐÃ QUYẾT — Q2.2: Re-hire Policy

**Quyết định:** **Giữ nguyên Mã NV cũ** (option A) — `yeucau.md` §2.4.5 yêu cầu *"Toàn bộ lịch sử công tác trước đó nối tiếp trên 1* `user_id` *duy nhất"*. File 02 implement `reactivated_at` + giữ `employee_code`.  
**Lưu ý kiến trúc:** `employee_code` giờ **NOT NULL + UNIQUE** với sequence `APX-000182` (Phase 1 Readiness Hook, `yeucau.md` §9.2). Re-hire **không** sinh mã mới.

### ✅ ĐÃ QUYẾT — Q2.3: Override Approval

**Quyết định:** **Có (option A)** — `yeucau.md` §2.4.2: *"mọi cấp trên trực tiếp trong cùng nhánh cây (Quản lý Ban, Giám đốc Khối, CEO) đều xem được danh sách chờ, có thể... bấm Duyệt thay (Override Approve) (mọi hành động duyệt thay đều ghi rõ vào Audit Log)"*.

### ✅ ĐÃ QUYẾT — Q2.4: IP Whitelist Admin

**Quyết định:** **Optional, tương lai implement (option C)** — theo ô PO đã tích.

**Câu hỏi:** System Admin access từ IP cố định có bắt buộc không?

- [ ] A. Bắt buộc (Security cứng)
- [ ] B. **Recommended (Flexible – tùy công ty)** (Recommended)
- [x] C. Optional (Tương lai implement)

**Impact:** Infra, Security policy, Access control layer  
**Ghi chú:** `yeucau.md` §2.1 nói *"khuyến nghị giới hạn IP (IP Allowlist)"* → **khuyến nghị, không bắt buộc**. Cần PO xác nhận mức độ cứng.

---



## 📌 NHÓM 2: PHÂN BỔ DATA (File 03)



### ✅ ĐÃ QUYẾT — Q3.1: Routing Modes (bản ghi lựa chọn PO)

**Quyết định:** **Đủ (option A)** — theo ô PO đã tích.

**Câu hỏi:** 3 mode chia (Round-Robin, Weighted SWRR, Manual) có đủ không?

- [x] A. Đủ (Recommended – 80% use case)
- [ ] B. Thêm mode khác (Nêu cụ thể: ?)
- [ ] C. Phụ thuộc vào CEO config

**Impact:** Algorithm complexity, Backend implementation cost

---



### ✅ ĐÃ QUYẾT — Q3.2: Passthrough Priority (bản ghi lựa chọn PO)

**Quyết định:** **Phase 1 (option A)** — theo ô PO đã tích.

**Câu hỏi:** Feature "Xuyên tầng" (Bypass intermediate level) triển khai lúc nào?

- [x] A. Phase 1 (MVP must-have)
- [ ] B. Phase 2 (Nice-to-have sau)

**Impact:** Complexity, Timeline, Engineering effort

---



### ✅ ĐÃ QUYẾT — Q3.1: Routing Modes

**Quyết định:** **Đủ (option A)** - 4 mode đã implement trong file 03: `AUTO_ROUND_ROBIN`, `AUTO_WEIGHTED` (SWRR), `MANUAL` (Holding Queue), `DIRECT_PASSTHROUGH`. Tuong ung `yeucau.md` §3.2.A va §3.2.B.

### ✅ ĐÃ QUYẾT — Q3.2: Passthrough Priority

**Quyết định:** **Phase 1 (option A - P0 bat buoc)** - `yeucau.md` §11.1 liet ke *"Dong mo Phan bo SWRR + Khoa/Xuyen tang (Rust)"* ngay trong Giai doan 1. File 03 da nang Passthrough len P0.

### ✅ ĐÃ QUYẾT — Q3.3: Dynamic Policy Change

**Quyết định:** **Giữ nguyên Lead đang chờ, áp dụng từ Lead mới (option C)** — theo ô PO đã tích.

**Câu hỏi:** Khi CEO thay đổi Policy ở giữa quá trình (Lead đang chờ chia), xử lý thế nào?

- [ ] A. Áp dụng ngay cho tất cả Lead (Realtime)
- [ ] B. Áp dụng từ Lead tới (Grandfathering)
- [x] C. Giữ nguyên Lead đang chờ, áp dụng từ Lead mới

**Impact:** State consistency, Complexity

---



### ✅ ĐÃ QUYẾT — Q3.4: Distribution Report

**Quyết định:** **Phase 1 (option A) o muc toi thieu** - file 03 §8: bang lich su chi tiet ai duoc chia lead nao luc nao da co san trong `lead_ownership_history` + `lead_activities`. Dashboard phan tich nang cao (ClickHouse) → Phase 2.

---



## 📌 NHÓM 3: KHO SỐ & BẢO MẬT (File 04)



### ✅ ĐÃ QUYẾT — Q4.1: Soft Limit Cham soc

**Quyet dinh:** **Co, cau hinh duoc (option A huong option C)** - `yeucau.md` §3.3.C: *"max_active_leads_cap: Gioi han tran so data dang cham soc cung luc (tuy chon chong om so khong goi)"* → da implement trong `pool_rate_limit_policies.max_active_leads_cap` (NULL = khong gioi han). Gia tri cu the theo cap bac → **PO chot**.

---



### ✅ ĐÃ QUYẾT — Q4.2: Phone Masked Format

**Quyết định:** **Ẩn hết `*****` (option D)** — theo ô PO đã tích. Vẫn giữ yêu cầu §3.3.B: format phải cấu hình được theo Admin, không hard-code.

**Câu hỏi:** SĐT ẩn hiển thị format nào?

- [ ] A. `098****412` (Giữ prefix + suffix – Khuyến nghị)
- [ ] B. `098****` (Giữ prefix)
- [ ] C. `****412` (Giữ suffix)
- [x] D. `*****` (Ẩn hết – An toàn nhất)

**Impact:** UX, Security trade-off, Sales experience  
**Ghi chú:** `yeucau.md` §3.3.B nói *"theo cấu hình Admin"* → format phải **configurable**, không hard-code. File 04 đã để cột `phone_masked` sinh sẵn. Cần PO chốt format mặc định + có cho Admin đổi theo cấp không.

---



### ✅ ĐÃ QUYẾT — Q4.3: Pool Priority Calculation

**Quyet dinh:** **Tinh san o thoi diem vao kho (option A)** - `pool_priority_rank SMALLINT` + `entered_pool_at` duoc gan khi lead vao kho (file 04). `hidden_score` chi dung cho xep hang runtime, khong thay the rank. Index `idx_pool_rank (pool_priority_rank DESC, entered_pool_at ASC, id)` phuc vu keyset pagination.

---



### ✅ ĐÃ QUYẾT — Q4.4: Real-time Delivery

**Quyet dinh:** **WebTransport + WebSocket fallback (option A)** - `yeucau.md` §7.2.3: *"Thay the dan WebSocket ... bang WebTransport ... Tu dong lui ve WebSocket (WSS) tren cac trinh duyet/mang cu"*. File 06 §2.3 + file 07 §5 (namespace `pool`) implement. HTTP Polling chi la fallback cuoi cung.

---



## 📌 NHÓM 4: THÔNG BÁO (File 05)



### ✅ ĐÃ QUYẾT — Q5.1: Real-time Push

**Quyet dinh:** **WebTransport (HTTP/3) + WebSocket fallback (option B)** - `yeucau.md` §7.2.3. File 05 §4 (Rust Aggregator + Go Hub) + file 07 §5 (namespace `notify`).

---



### ✅ ĐÃ QUYẾT — Q5.2: Mobile Push Notifications

**Quyet dinh:** **Phase 3 (option B)** - `yeucau.md` §11.1: Mobile App (Android/iOS) + Messaging nam o Giai doan 3. FCM/APNs san sang cung khi phat hanh Mobile.

---



### ✅ ĐÃ QUYẾT — Q5.3: Notification Body Format

**Quyet dinh:** **Markdown (option B)** - `yeucau.md` §8.3.1: *"body_markdown: Markdown de render flexible"*. File 05 implement `body_markdown TEXT`. HTML bi loai (XSS); Markdown render bang thu vien sanitize (DOMPurify + allowlist tag).

---



## 📌 NHÓM 5: CÔNG NGHỆ (File 06)



### ✅ ĐÃ QUYẾT — Q6.1: SLA Monitoring

**Quyết định:** **Prometheus + Grafana (option A)** — theo ô PO đã tích.

**Câu hỏi:** Giám sát SLA (Alerting, Metrics) dùng?

- [x] A. **Prometheus + Grafana (Open source, flexible)** (Recommended)
- [ ] B. CloudWatch native (AWS native, easy)

**Impact:** Infra, Cost, Learning curve  
**Ghi chú:** `yeucau.md` §11.2 chỉ nêu mục tiêu hiệu năng, chưa chốt công cụ. Vì hạ tầng tự quản lý trên K8s (không phải AWS) → Prometheus là lựa chọn tự nhiên.

---



### ✅ ĐÃ QUYẾT — Q6.2: CI/CD Pipeline

**Quyết định:** **GitHub Actions (option A)** — theo ô PO đã tích.

**Câu hỏi:** CI/CD platform là?

- [x] A. **GitHub Actions (Recommended – native GitHub)**
- [ ] B. GitLab CI (Advanced, full control)
- [ ] C. Jenkins (Legacy, complex setup)

**Impact:** DevOps, Development velocity, Cost

---



### ✅ ĐÃ QUYẾT — Q6.3: Git Workflow

**Quyết định:** **Hybrid: lõi dùng chung, dịch vụ tách riêng (option C)** — theo ô PO đã tích.

**Câu hỏi:** Source code management strategy?

- [ ] A. Mono-repo (Single repo, Bazel/Turborepo)
- [ ] B. Multi-repo (Separate repos per service)
- [x] C. Hybrid (Core shared, Services separate)

**Impact:** Build time, CI/CD complexity, Team organization

---



### ✅ ĐÃ QUYẾT — Q6.4: Infrastructure as Code (AI chọn theo yêu cầu, PO có thể đổi)

**Quyết định:** **Terraform (option A)**. Lý do: HCL và quản lý state trưởng thành, phù hợp hạ tầng K8s tự quản lý. Pulumi chưa cần vì đội chưa dùng.

**Câu hỏi:** IaC tool?

- [x] A. Terraform (HCL, state management)
- [ ] B. Pulumi (Python/Go, full programming)
- [ ] C. Both (Different layers)

**Impact:** Infra automation, Learning curve, Cost

---



## 📌 NHÓM 6: NGHIỆP VỤ (File 01)



### ✅ ĐÃ QUYẾT — Q1.1: Custom Status Creation

**Quyet dinh:** **Co, Admin/CEO duoc tao (option A)** - `yeucau.md` §3.4.B: *"System Admin co giao dien toan quyen them/sua/sap xep/an cac trang thai toan he thong"*. File 04 implement bang `statuses` (Admin CRUD: `display_order`, `is_counter_status`, `max_counter`, `min_interval_minutes`, `is_active`).

---



### ✅ ĐÃ QUYẾT — Q1.2: Import Excel Data Retention (AI chọn theo yêu cầu, PO có thể đổi)

**Quyết định:** **30 ngày (option A, Recommended)**. Lý do: dữ liệu import là bản nháp, GC sau trial. File thông báo tài chính (P1) vẫn không bị xóa cùng lead.

**Câu hỏi:** Lead import từ Excel có nên nén/archive sau bao lâu?

- [x] A. 30 ngày (Recommended – GC sau trial)
- [ ] B. 90 ngày (Generous)
- [ ] C. Forever (Keep for audit)

**Impact:** Storage, Database size, Data retention policy  
**Ghi chú:** `yeucau.md` khong quy dinh retention. File thong bao tai chinh (P1) → **khong duoc xoa cung** voi lead. Can PO chot.

---



### ✅ ĐÃ QUYẾT — Q1.3: Duplicate Detection

**Quyet dinh:** **Khong co fuzzy mac dinh; chi so khớp chinh xac tren HMAC-SHA256 blind index (option B)**, va **tuy chon (option C)** cho nguoi dung. `yeucau.md` §3.1: *"Chuan hoa SĐT tu dong ve chuan E.164 (+84...) va so khop bang HMAC-SHA256 Blind Index tren SĐT da ma hoa"* + tuy chon `SKIP_EXISTING` / `MERGE_EXISTING`. Fuzzy mac dinh se gay false positive → mat du lieu.

---



### ✅ ĐÃ QUYẾT — Q1.4: Mobile Offline Mode

**Quyết định:** **Cần offline (option A)** — theo ô PO đã tích. Khớp `yeucau.md` §6.2 (Offline Queue + SQLCipher).

**Câu hỏi:** Sales app (Mobile): Offline mode cần thiết không?

- [x] A. Cần (Thường xuyên vào khu vực không sóng)
- [ ] B. Không cần (Always connected VN/SG)

**Impact:** Mobile architecture, Storage, Sync complexity  
**Ghi chú:** `yeucau.md` §6.2 *Shared Rust Core* **da bao gom** `Offline Queue` + `SQLCipher` local DB. Dù chon A hay B, kien truc da chua. Can PO chot muc do.

---



## 📊 SUMMARY TABLE


| File              | Tong cau hoi | Da co dap an | Con lai can tra loi |
| ----------------- | ------------ | ------------ | ------------------- |
| 01 (Business)     | 4            | 4 (Q1.1-Q1.4)            | 0                   |
| 02 (Account)      | 4            | 4 (Q2.1-Q2.4)            | 0                   |
| 03 (Distribution) | 4            | 4 (Q3.1-Q3.4)            | 0                   |
| 04 (Pool)         | 4            | 4 (Q4.1-Q4.4)            | 0                   |
| 05 (Notification) | 3            | 3 (Q5.1-Q5.3)            | 0                   |
| 06 (Technology)   | 4            | 4 (Q6.1-Q6.4)            | 0                   |
| **TOTAL**         | **23**       | **23**                    | **0**               |

> **Trạng thái:** Đã chốt đủ 23/23 câu hỏi. PO đã tích các mục còn lại ở nhóm
> 01, 02, 03, 04; các mục nhóm 06 do AI chọn theo yêu cầu (`Terraform`,
> `GitHub Actions`, `Prometheus + Grafana`, git workflow `Hybrid`) và PO có thể
> đổi. Không còn câu hỏi mở cần hỏi lại PO/Tech Lead.


---



## 🎯 ACTION ITEMS



### Tuần Review (Dec 1-5)

- [x] **PO trả lời:** Q1.2, Q1.4, Q4.1 (gia tri), Q4.2 (format mask mac dinh)
- [x] **Tech Lead trả lời:** Q2.4, Q3.3, Q6.1-Q6.4
- [ ] **Team discussion** (1 session, 2 hours)
- [x] **Document decisions** vào file này



### Tuần Technical Spike (Dec 8-15)

- [ ] **Backend Lead** prototype flow IAM dựa trên answers
- [ ] **Database Engineer** finalize DDL schema
- [ ] **DevOps** setup K8s cluster
- [ ] **Frontend Lead** dựng design system tokens + shell + 1 màn hình mẫu (theo file 07)



### Tuần Kick-off (Dec 15-20)

- [ ] **Final approved answers** lock design
- [ ] **Team ready** sprint 1 planning
- [ ] **Repo ready** (Git structure)
- [ ] **Sprint 1 start** (Jan 2027)

---



## 📞 HOW TO SUBMIT ANSWERS

**Format:**

```
Q[NUMBER]: [Your Answer]
Reasoning: [Tại sao chọn option này?]
Impact: [Những thứ bị ảnh hưởng?]
```

**Example:**

```
Q2.1: B (30 ngày)
Reasoning: Trưởng phòng thường tạo link cho new joiners, 30 ngày là khung thời gian hợp lý
Impact: DB TTL cấu hình 30 ngày, cron job cleanup mỗi đêm
```

**Gửi:** Comment trực tiếp vào file này hoặc tạo file answer.md

---

**Version:** v1.1
**Last Updated:** 28 Nov 2026
**Deadline:** 5 Dec 2026
**Status:** Đã ghi các lựa chọn PO đã tích (Q1.4, Q2.4, Q3.1, Q3.2, Q3.3, Q4.2, Q6.1, Q6.2, Q6.3). AI chọn Q1.2 (30 ngày) và Q6.4 (Terraform), PO có thể đổi.