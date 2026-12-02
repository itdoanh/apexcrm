# 02. THIẾT KẾ TÀI KHOẢN & CÂY TỔ CHỨC 6 CẤP

**Mục tiêu:** Thiết kế hoàn toàn 2 loại tài khoản, 6 cấp phân cấp, State Machine, Link mời, Bootstrap Mode

---

## 1. TÁCH BIỆT 2 LOẠI TÀI KHOẢN RIÊNG BIỆT

### 1.1 System Admin Account (Tài khoản Quản trị Hệ thống)

**Bản chất:**
- Nằm **hoàn toàn ngoài** cây tổ chức kinh doanh
- **KHÔNG phải là "CEO có quyền cao nhất"** – nó là **quản trị viên hệ thống**, giống SysAdmin của AWS/Azure

**Đặc điểm Chính:**

| Thuộc tính | Chi tiết |
|-----------|---------|
| **Cổng Truy cập** | `admin-crm.apexfintech.vn` (subdomain riêng biệt) |
| **Xác thực** | Google Workspace SSO nội bộ (hoặc Email/Password + 2FA TOTP/Passkey) |
| **JWT Issuer** | `iss: "apex-admin-system"` (khác hoàn toàn với Business User) |
| **Database** | Cùng DB nhưng schema riêng hoặc được phân tách bằng row-level security |
| **Data** | Không sở hữu dữ liệu khách hàng, không ôm lead, không nhận hoa hồng |
| **Quyền Chính** | (Xem bảng bên dưới) |
| **IP Whitelist** | Khuyến cáo IP cố định, giới hạn từ trụ sở chính |
| **Audit Log** | Mọi hành động bắt buộc ghi vào Audit Log + Alert tức thời nếu xảy ra hành động nguy hiểm |

**Quyền Chính của System Admin:**

```
┌─ QUẢN LÝ CẤU TRÚC GỐC ────────────────────┐
│  • Tạo/Sửa/Xóa nhiều Tổng Giám đốc (CEO) │
│  • Mỗi CEO là 1 nút gốc (Root Node)      │
│  • CEO độc lập hoặc bán độc lập           │
│  • Chuyển CEO từ cây này sang cây khác    │
└─────────────────────────────────────────┘

┌─ CẤU HÌNH THAM SỐ TOÀN HỆ THỐNG ───────────────┐
│  • Công thức tính hoa hồng mặc định             │
│  • Điều kiện "Khách đạt chuẩn" mặc định        │
│  • Trạng thái Data toàn hệ thống (thêm/sửa)    │
│  • Quyền hạn Phân bổ Data (Soft Limit)          │
│  • Rate limit Kho số (10 lead/1h)              │
│  • SLA Automation Rules mặc định                │
│  • Chính sách Thông báo mặc định               │
└─────────────────────────────────────────────┘

┌─ QUẢN LÝ TÀI KHOẢN ────────────────────────┐
│  • Xử lý tài khoản đăng ký tự do            │
│  • Khóa/Mở khóa tài khoản nhân sự          │
│  • Reset mật khẩu / 2FA                     │
│  • Xem chi tiết login history               │
│  • Nhập / Xuất danh sách nhân sự bulk      │
└────────────────────────────────────────────┘

┌─ AUDIT & COMPLIANCE ──────────────────────┐
│  • Xem Audit Log toàn cục (không giới hạn) │
│  • Xuất báo cáo compliance (GDPR, etc)     │
│  • Trích xuất dữ liệu định kỳ              │
│  • Kiểm tra anomaly (nhiều login cùng lúc) │
└─────────────────────────────────────────┘
```

### 1.2 Business User Account (Tài khoản Người dùng Nghiệp vụ)

**Bản chất:**
- Thuộc về **1 cây tổ chức cụ thể** dưới 1 CEO
- Có **chức năng chuyên biệt** (Sales, Marketing, HR, Ops, Admin Văn phòng)
- Có **cấp bậc** (Level 1-6)
- Quyền **hạn chế trong nhánh cây**

**Đặc điểm Chính:**

| Thuộc tính | Chi tiết |
|-----------|---------|
| **Cổng Truy cập** | `crm.apexfintech.vn` (cổng chính duy nhất) |
| **Xác thực** | Google OAuth 2.0 bắt buộc (tự đăng ký hoặc tạo thủ công) |
| **JWT Issuer** | `iss: "apex-business-users"` (khác hoàn toàn với Admin) |
| **Database** | Cùng DB nhưng riêng biệt về row-level security |
| **Data** | Sở hữu dữ liệu khách hàng (Lead), nhận hoa hồng, có Audit Log riêng |
| **Mã Nhân viên** | Chuẩn hóa định dạng toàn công ty (VD: `APX-000182`) |
| **Org Path** | Nằm trong cây `ltree` (VD: `t1.d2.b3.p4.g5.u6`) |

---

## 2. CẤU TRÚC CÂY TỔ CHỨC 6 CẤP (Multi-Tree Hierarchy)

### 2.1 Tổng Quan Cây Phân cấp

```
           ┌───────────────────────────────────┐
           │  SYSTEM ADMIN (Ngoài cây)        │
           └───────────────────────────────────┘

    ┌──────────────────────────┬──────────────────────────┐
    ▼                          ▼                          ▼
┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐
│  CEO (CEO1)     │    │  CEO (CEO2)     │    │  CEO (CEO3)     │
│  Level 1 (Root) │    │  Level 1 (Root) │    │  Level 1 (Root) │
│  t1             │    │  t1'            │    │  t1''           │
└────────┬────────┘    └─────────────────┘    └─────────────────┘
         │
    ┌────┴────┬────────┬─────────┐
    ▼         ▼        ▼         ▼
 (Nhiều Giám đốc Level 2)
  - GĐ Khối KD (t1.d2.a)
  - GĐ Nhân sự (t1.d2.b)
  - GĐ Marketing (t1.d2.c)
  - GĐ Điều hành (t1.d2.d)
  - GĐ Hành chính (t1.d2.e)
    │
    ├─► GĐ KD → Quản lý Ban KD (Level 3: t1.d2.a.b3)
    │          ├─► Ban KD Miền Bắc → Trưởng phòng KD MN (Level 4)
    │          │   └─► Trưởng nhóm (Level 5)
    │          │       └─► Sales/Specialist (Level 6)
    │          └─► Ban KD Miền Nam
    │
    ├─► GĐ Marketing → Quản lý Ban MKT
    │                └─► Trưởng phòng MKT
    │                    └─► Trưởng nhóm MKT
    │                        └─► Sales/Specialist MKT
    │
    └─► GĐ Nhân sự → Quản lý Ban HR
                     └─► Trưởng phòng Tuyển dụng
                         (Quyền duyệt kích hoạt TK)
```

### 2.2 Bảng Chi Tiết 6 Cấp

| Cấp | Chức danh chuẩn | Ký hiệu `ltree` | Mô tả & Phạm vi Kiểm soát | Quyền Đặc thù |
|-----|-----------------|-----------------|-------------------------|----------------|
| **L1** | **Tổng Giám đốc (CEO)** | `t1` | Quản lý toàn bộ 1 cây công ty/chi nhánh. Xem P&L tổng, quyết định luật chia data Marketing. Có thể khóa quyền phân bổ của các cấp dưới (xuyên tầng). | ✅ Tạo link mời<br>✅ Duyệt TK Bước 2 (nếu không có HR)<br>✅ Cấu hình phân bổ toàn cây<br>✅ Xem Audit Log cây |
| **L2** | **Giám đốc (Director)** | `t1.d2` | Quản lý 1 Khối chức năng hoặc Vùng kinh doanh gồm nhiều Ban/Phòng. Phê duyệt định biên, chính sách cấp khối. | ✅ Tạo link mời<br>✅ Duyệt TK Bước 2 (nếu không có HR)<br>✅ Cấu hình phân bổ khối<br>✅ Xem Audit Log khối |
| **L3** | **Quản lý Ban (Division Mgr)** | `t1.d2.b3` | *(Cấp bổ sung mới)* Quản lý 1 Ban gồm nhiều Phòng. Điều phối data & nhân sự giữa các Phòng trong Ban. | ✅ Tạo link mời<br>✅ Duyệt TK Bước 2 (nếu không có HR)<br>✅ Cấu hình phân bổ Ban<br>✅ Xem Audit Log Ban |
| **L4** | **Trưởng phòng (Dept Mgr)** | `t1.d2.b3.p4` | Quản lý trực tiếp 1 Phòng (VD: Phòng KD, Phòng MKT, Phòng Tuyển dụng). **Đây là cấp bậc tối thiểu được phép tạo Link mời** và duyệt nhân sự Bước 1. | ✅ Tạo link mời (Quyền khởi phát!)<br>✅ Duyệt TK Bước 1<br>✅ Cấu hình phân bổ phòng<br>✅ Xem dữ liệu phòng |
| **L5** | **Trưởng nhóm (Team Leader)** | `t1.d2.b3.p4.g5` | Quản lý nhóm 5–15 nhân sự. Chia data cho nhân viên, giám sát KPI ngày, hỗ trợ chốt khách. | ✅ Chia data thủ công<br>✅ Xem Audit Log nhóm<br>✅ Giám sát KPI |
| **L6.1** | **Chuyên viên (Senior)** | `t1...g5.u6` | Nhân sự chính thức bậc cao; nhận data chất lượng cao/hạn mức kho cao. | ✅ Thêm/sửa/xem data cá nhân<br>✅ Lấy từ kho số (quota cao) |
| **L6.2** | **Nhân viên (Staff)** | `t1...g5.u6` | Nhân sự chính thức trực tiếp khai thác data, tư vấn khóa. | ✅ Thêm/sửa/xem data cá nhân<br>✅ Lấy từ kho số (quota bình thường) |
| **L6.3** | **Thực tập sinh (Intern)** | `t1...g5.u6` | Nhân sự thử việc; giới hạn quota nhận data/kho, cấm xuất dữ liệu. | ✅ Thêm/sửa data cá nhân<br>❌ Lấy từ kho số (quota rất thấp hoặc 0)<br>❌ Xuất dữ liệu |

### 2.3 Bảng Chức Năng Chuyên biệt (Department Function)

Mỗi phòng ban được gắn 1 **Mã Chức năng (`department_function`)** quyết định:
- Giao diện nào sẽ hiển thị
- Trường dữ liệu nào được xem/sửa
- Quyền xem thông tin gì

| Chức năng | Mã | Giao diện & Menu Hiển thị | Dữ liệu Hiển thị | Dữ liệu Ẩn |
|-----------|----|-----------------------|-----------------|-----------|
| **Sales (Kinh doanh)** | `SALES` | Bảng Lead, Kho số, SLA, Phễu chuyển đổi | Số điện thoại, Email, Trạng thái, Lịch sử chăm sóc, Tiền cọc/Mua khóa | Điểm đánh giá ẩn, PII chi tiết HR, Lương |
| **Marketing** | `MARKETING` | Thêm Nguồn, Webhooks, Chiến dịch, Báo cáo MKT, Hoa hồng 3 Nguồn | Danh sách Lead cấp, UTM, Chi phí quảng cáo, ROI/CPL, Hoa hồng Tuyển dụng/CPA/Rebate | PII khách hàng chi tiết, Lương Sales |
| **HR & Tuyển dụng** | `HR` | Quản lý Nhân sự, Duyệt kích hoạt TK, Cây tổ chức, Lương & Hoa hồng | Toàn bộ cây nhân sự, Mã NV, Trạng thái (Active/Inactive), Lương tổng hợp | ⛔ **SĐT/Email chi tiết của Khách hàng (Zero PII)** |
| **Điều hành & Giám sát** | `OPERATIONS` | QA Chất lượng, Giám sát Rủi ro, Xử lý Tranh chấp, Khóa quyền | Audit Log cây, Lịch sử chăm sóc, Ghi âm/Call records, Hành vi vi phạm | (Truy cập hoàn toàn, không ẩn) |
| **Hành chính** | `ADMIN_OFFICE` | Quản lý Tài sản, Lưu trữ Hợp đồng | Thông tin cơ bản NV (Họ tên, Phòng, Cấp, Ngày vào/Nghỉ) | ⛔ **Dữ liệu Khách hàng, Lương, Hoa hồng** |

---

## 3. VÒ ĐỜI TÀI KHOẢN & STATE MACHINE

### 3.1 Sơ Đồ Chuyển Trạng thái (State Diagram)

```
                   [Google OAuth đăng ký]
                            │
                            ▼
                    (1) TÀI KHOẢN MỚI
                        (NEW)
                            │
            ┌───────────────┴───────────────┐
            ▼                               ▼
   [Có Link mời hợp lệ?]        [Không Link mời]
     (Trưởng phòng +)                (Admin xử lý)
            │                             │
            ▼                             ▼
  (2a) CHỜ DUYỆT CHUYÊN MÔN    (2b) CHỜ ADMIN XỬ LÝ
  Chủ link / Trưởng phòng       System Admin gắn cây
  gán cấp bậc & duyệt B1        & kích hoạt
            │                             │
            ▼                             │
  (2c) CHỜ DUYỆT NHÂN SỰ                 │
  Trưởng phòng Tuyển dụng       (hoặc bỏ qua nếu
  cấp Mã NV & duyệt B2          Bootstrap Mode)
            │                             │
            └─────────────┬───────────────┘
                          ▼
                (3) ĐANG HOẠT ĐỘNG
                    (ACTIVE)
                          │
           ┌──────────────┤
           │ (Nghỉ việc)  │
           ▼              │
      (4) ĐÃ NGHỈ VIỆC    │
       (INACTIVE)         │
           │ (Reactivate) │
           ├──────────────┘
           ▼
      (3) ĐANG HOẠT ĐỘNG
          (Re-hired)
```

### 3.2 Chi Tiết Các Trạng thái

| Trạng thái | Mã DB | Mô tả | Điều kiện Chuyển | Hành động |
|-----------|-------|-------|-----------------|----------|
| **PRE_PROVISIONED** | `PRE_PROVISIONED` | Admin (hoặc Giám đốc ở Bootstrap Mode) đã tạo hồ sơ trước với `google_email` chính thức; tài khoản chưa từng đăng nhập Google | Admin tạo thủ công | Chờ nhân sự đăng nhập bằng Google → tự bind `google_sub` → chuyển ACTIVE (nếu cấu hình pre-activate) |
| **NEW** | `NEW` | Vừa đăng ký Google OAuth, chưa xác định vị trí trong cây | Đăng ký mới | Hệ thống chờ Link mời hoặc Admin xử lý |
| **PENDING_DEPT_APPROVAL** | `PENDING_DEPT_APPROVAL` | Có Link mời hợp lệ, chờ Chủ link / Trưởng phòng duyệt Bước 1 | Đăng ký qua Link | Thông báo cho Trưởng phòng: *"Có nhân sự mới chờ duyệt"* |
| **PENDING_HR_APPROVAL** | `PENDING_HR_APPROVAL` | Trưởng phòng đã duyệt Bước 1, chờ HR duyệt Bước 2 | Trưởng phòng bấm "Duyệt Bước 1" | HR nhận thông báo: *"Có hồ sơ chờ cấp Mã NV"* |
| **ACTIVE** | `ACTIVE` | Nhân sự đã được kích hoạt, có thể đăng nhập & dùng hệ thống | HR bấm "Kích hoạt" | Gửi Email Welcome, cấp JWT token, có thể lấy data |
| **INACTIVE** | `INACTIVE` | Nhân sự nghỉ việc / Sa thải, không thể đăng nhập | HR chuyển trạng thái "Nghỉ việc" | Thu hồi JWT (< 1s), khóa quyền, giữ lịch sử |

### 3.3 Luồng Chi Tiết: Đăng ký qua Link mời (Standard Path)

**Bước 1: Trưởng phòng tạo Link mời**

```
Trưởng phòng bấm [Tạo Link mời] → Backend sinh token
  ├─ Token ngắn: `ahS9kDm2L` (opaque)
  ├─ Lưu: inviter_user_id, target_org_node_id, target_department_function
  ├─ TTL: Tùy chỉnh (30 ngày default)
  ├─ Max Uses: Vô hạn hoặc giới hạn số lần
  └─ Share link: https://crm.apexfintech.vn/signup?invite=ahS9kDm2L
```

**Bước 2: Người mới đăng ký qua Link**

```
Người mới → Google OAuth → Chọn email
  ├─ Hệ thống xác thực Google Email
  ├─ Kiểm tra Link (còn hạn? Chưa exceed max?)
  ├─ Lấy: inviter_user_id, target_org_node_id, default_level
  ├─ Tạo tài khoản ở trạng thái PENDING_DEPT_APPROVAL
  └─ Thông báo gửi Trưởng phòng: "Có nhân sự mới chờ duyệt: email@..."
```

**Bước 3a: Trưởng phòng duyệt Bước 1**

```
Trưởng phòng vào [Danh sách chờ duyệt] → Thấy người mới
  ├─ Xác nhận: "Đúng người của team tôi"
  ├─ Chọn cấp bậc (Thực tập sinh / Nhân viên / Chuyên viên)
  ├─ Bấm [Duyệt Bước 1]
  ├─ Tài khoản chuyển: PENDING_DEPT_APPROVAL → PENDING_HR_APPROVAL
  └─ Thông báo gửi HR Tuyển dụng: "Có nhân sự chờ cấp Mã NV"
```

**Bước 3b: Điều kiện Khởi tạo (Bootstrap Mode)**

Nếu **Phòng Tuyển dụng chưa có nhân sự nào ở trạng thái ACTIVE**:
- Cờ `tree_bootstrap_mode = TRUE` được bật tự động trên cây
- Trưởng phòng được phép **bỏ qua Bước 3 (HR duyệt)** và bấm thẳng **[Kích hoạt]**
- Tài khoản chuyển: PENDING_DEPT_APPROVAL → ACTIVE (trực tiếp)

Khi **Trưởng phòng Tuyển dụng được kích hoạt lần đầu tiên**:
- Hệ thống tự động: `tree_bootstrap_mode = FALSE`
- Từ lúc đó trở đi, tất cả tài khoản mới **PHẢI** chờ HR duyệt Bước 2 mới thành ACTIVE

**Bước 4: HR duyệt Bước 2**

```
HR Tuyển dụng vào [Danh sách chờ HR duyệt]
  ├─ Kiểm tra hồ sơ: Thông tin email, cấp bậc
  ├─ Sinh Mã NV tự động (VD: APX-002451)
  ├─ Bấm [Kích hoạt]
  ├─ Tài khoản chuyển: PENDING_HR_APPROVAL → ACTIVE
  ├─ Gửi Email Welcome (thông báo đã kích hoạt + hướng dẫn đăng nhập Google)
  │   ⚠️ KHÔNG tạo password tạm: hệ thống CHỈ dùng Google OAuth
  ├─ Tạo Audit Log: `USER_ACTIVATED (by HR)`
  └─ Có thể đăng nhập & dùng hệ thống
```

### 3.4 Luồng Chi Tiết: Đăng ký Tự do (Không Link)

```
Người mới → Google OAuth → Chọn email (không có Link)
  ├─ Hệ thống tạo tài khoản ở trạng thái NEW
  ├─ KHÔNG tự động gán cây (chưa biết người này của ai)
  ├─ Thông báo gửi System Admin: "Tài khoản tự do chờ xử lý: email@..."
  │
System Admin vào [Tài khoản chờ xử lý]
  ├─ Xác minh: Người này thuộc CEO nào? Phòng nào?
  ├─ Chọn CEO từ dropdown → Chọn Phòng → Chọn Cấp bậc
  ├─ Sinh Link mời tạm hoặc gán trực tiếp
  ├─ Bấm [Gán Cây & Kích hoạt]
  ├─ Tài khoản chuyển: NEW → ACTIVE (direct)
  └─ Có thể đăng nhập
```

### 3.5 Quy Tắc Vượt Cấp (Override Approval)

Tại bất kỳ bước duyệt nào, **cấp trên trực tiếp** có thể can thiệp:

```
Nếu Trưởng phòng vắng mặt:
  Giám đốc / Quản lý Ban / CEO có thể:
    1. Xem danh sách tài khoản chờ duyệt
    2. Chỉnh sửa thông tin (cấp bậc, phòng)
    3. Bấm [Duyệt thay]
    4. Tất cả hành động được ghi: "APPROVED_BY_SUPERIOR"

Áp dụng cho cả 2 bước:
  - Bước 1: Nếu Trưởng phòng vắng → Giám đốc/CEO duyệt thay
  - Bước 2: Nếu HR vắng → Giám đốc Nhân sự duyệt thay
```

---

## 4. QUY TRÌNH NGHỈ VIỆC & TÁI KÍCH HOẠT

### 4.1 Chuyển ACTIVE → INACTIVE (Nghỉ việc)

```
HR bấm [Trình Nhân sự → Nghỉ việc / Sa thải]
  ├─ Hệ thống lập tức:
  │  ├─ Set `is_active = FALSE`
  │  ├─ Sinh `deactivated_at = NOW()`
  │  ├─ Lý do: Nghỉ việc / Sa thải / Từ chức (ghi chú)
  │  ├─ Thu hồi JWT Token (< 1 giây):
  │  │   └─ Đẩy user_id vào Redis Blacklist
  │  │   └─ Mở tab nào đang hoạt động cũng bị đá về login
  │  ├─ Khóa quyền truy cập Kho số (nếu có)
  │  ├─ Khóa quyền tạo data mới
  │  └─ Thông báo gửi Trưởng nhóm/Trưởng phòng:
  │     "Nhân viên X vừa nghỉ việc, bạn cần bàn giao Data tồn"
  │
Dữ liệu tồn của nhân sự:
  ├─ Mọi Lead chưa hoàn thành được đánh dấu: ORPHAN_HOLD
  ├─ Vẫn hiển thị ở danh sách nhân sự đó (cấp trên xem được)
  ├─ Trưởng phòng/Nhóm chọn:
  │  ├─ (a) Chuyển thủ công từng Lead cho từng Sale cụ thể
  │  └─ (b) Chuyển hàng loạt về Kho Phòng/Kho Công ty
  └─ Lịch sử toàn bộ giao dịch cũ được GIỮ NGUYÊN (không xóa)
```

### 4.2 Chuyển INACTIVE → ACTIVE (Tái kích hoạt / Re-hire)

```
HR tìm hồ sơ cũ (theo Email hoặc Mã NV)
  ├─ Bấm [Tái kích hoạt]
  ├─ Lựa chọn:
  │  ├─ (a) Giữ nguyên vị trí cũ (phòng/cấp)
  │  └─ (b) Cập nhật vị trí mới (phòng/cấp khác)
  ├─ Hệ thống:
  │  ├─ Set `is_active = TRUE`
  │  ├─ Set `reactivated_at = NOW()` (kèm ngày tái kích hoạt)
  │  ├─ Giữ nguyên `user_id` & `employee_code` cũ (không tạo trùng)
  │  ├─ Cấp JWT token mới
  │  ├─ Lịch sử công tác **NỐI TIẾP KHÔNG GÃY ĐỨT**
  │  └─ Thông báo gửi Trưởng nhóm: "Nhân viên X vừa quay lại làm việc"
  └─ Có thể đăng nhập & dùng lại hệ thống
```

---

## 5. CỬ ĐỘNG & ĐIỀU CHUYỂN NHÂN SỰ

### 5.1 Điều Chuyển Phòng Ban (Transfer)

```
HR bấm [Trình Nhân sự → Điều chuyển]
  ├─ Chọn Nhân sự cần chuyển
  ├─ Chọn Phòng mới (trong cây hoặc cây khác)
  ├─ Chọn Cấp bậc mới (tùy chọn, default giữ nguyên)
  │
  ├─ Hệ thống:
  │  ├─ Cập nhật `org_node_path` (ltree)
  │  ├─ Cập nhật `department_function` (nếu chuyển phòng khác)
  │  ├─ Tạo Audit Log: `USER_TRANSFERRED`
  │  ├─ Nếu chuyển từ Sales → Marketing:
  │  │   └─ **Tất cả Lead đang ôm sẽ được đánh dấu ORPHAN**
  │  │   └─ Cấp trên quyết định: Chuyển Lead hay về Kho?
  │  ├─ Khóa/Mở lại quyền Kho số tương ứng
  │  ├─ Thêm vào Kênh chat cây mới (Phase 3)
  │  └─ Xóa khỏi Kênh chat cây cũ (Phase 3)
  │
  └─ Nếu chuyển qua CEO khác:
     ├─ **Reset toàn bộ Kho số + Data**
     ├─ Lịch sử cũ vẫn được giữ ở Audit Log
     └─ Mã NV có thể cập nhật theo rule của CEO mới
```

### 5.2 Thăng/Giáng Cấp (Promotion / Demotion)

```
HR bấm [Trình Nhân sự → Thăng Cấp]
  ├─ Chọn Nhân sự, Cấp bậc mới
  │
  ├─ Hệ thống:
  │  ├─ Cập nhật `level_code` (L6.2 → L6.1)
  │  ├─ Nếu từ Level 6 → Level 5 (thành Trưởng nhóm):
  │  │   ├─ Có thể bật quyền chia data thủ công
  │  │   ├─ Khôi phục quyền Kho số đầy đủ
  │  │   └─ Có thể tạo Link mời
  │  │
  │  ├─ Nếu từ Level 5 → Level 6 (hạ từ Trưởng nhóm):
  │  │   ├─ Khóa quyền chia data
  │  │   ├─ Giám sát bàn giao Data cho người khác
  │  │   └─ Giữ Kho số nhưng reduced quota
  │  │
  │  ├─ Tạo Audit Log: `USER_PROMOTION` hoặc `USER_DEMOTION`
  │  ├─ Nếu có thay đổi quyền bộ phận, thông báo HR
  │  └─ Update thẻ nhân viên trên hệ thống
  │
  └─ Hiệu lực: Ngay lập tức (nếu chọn)
     hoặc Lên kế hoạch từ ngày cụ thể (nếu có yêu cầu)
```

---

## 6. CÁC CHI TIẾT QUAN TRỌNG CẦN CODE

### 6.1 Cấu trúc Bảng Database Chính

```sql
-- Bảng Users (tất cả nhân sự)
CREATE TABLE users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  google_sub VARCHAR(256) UNIQUE,       -- Google OAuth ID (bất biến)
  email VARCHAR(255) UNIQUE NOT NULL,
  full_name VARCHAR(255),
  avatar_url TEXT,
  
  -- Mã Nhân viên (Phase 1 Readiness Hook - xem yêu cầu nghiệp vụ §9.2)
  -- Sinh tự động bằng sequence, format chuẩn toàn công ty: APX-000182
  employee_code VARCHAR(32) UNIQUE NOT NULL,   -- DEFAULT xem DDL sequence bên dưới
  
  -- Phân cấp
  tree_id BIGINT REFERENCES org_trees(id),
  org_node_id BIGINT REFERENCES org_nodes(id),
  org_path ltree,                       -- VD: t1.d2.b3.p4.g5.u6
  level INT,                            -- 1..6 (dùng để so sánh cấp bậc bằng số)
  level_code VARCHAR(20),               -- L1, L2, L3, L4, L5, L6.1, L6.2, L6.3
  sub_level VARCHAR(20),                -- SENIOR | STAFF | INTERN (chỉ dùng cho L6)
  department_function VARCHAR(50),      -- SALES, MARKETING, HR, OPERATIONS, ADMIN_OFFICE
  
  -- Trạng thái
  status VARCHAR(50),                   -- NEW | PRE_PROVISIONED | PENDING_DEPT_APPROVAL | PENDING_HR_APPROVAL | PENDING_ADMIN | ACTIVE | INACTIVE
  is_active BOOLEAN DEFAULT FALSE,
  created_at TIMESTAMP DEFAULT NOW(),
  activated_at TIMESTAMP,
  deactivated_at TIMESTAMP,
  reactivated_at TIMESTAMP,
  hired_at TIMESTAMP,
  resigned_at TIMESTAMP,
  
  -- Token & khóa
  token_version INT DEFAULT 1,          -- Tăng khi thu hồi token (đá phiên < 1s)
  is_data_intake_frozen BOOLEAN DEFAULT FALSE,  -- Ops khóa nhận data khi vi phạm
  pool_access_path ltree,               -- Phạm vi kho số được cấp (NULL = theo mặc định theo cấp)
  recruited_by_marketing_id UUID,       -- Người MKT giới thiệu (Nguồn 1 hoa hồng tuyển dụng)
  
  -- Cho Bootstrap Mode
  bootstrap_mode BOOLEAN DEFAULT FALSE,
  
  -- Search index
  INDEX idx_email (email),
  -- varchar_pattern_ops: tìm theo tiền tố Mã NV (tìm nhanh trong ô tìm kiếm Chat Phase 3)
  INDEX idx_employee_code (employee_code varchar_pattern_ops),
  INDEX idx_org_path USING GIST (org_path),
  INDEX idx_status (status)
);

-- Sequence sinh Mã Nhân viên chuẩn toàn công ty (Phase 1 Readiness Hook - yêu cầu nghiệp vụ §9.2)
CREATE SEQUENCE employee_code_seq START 1;
ALTER TABLE users ALTER COLUMN employee_code
  SET DEFAULT ('APX-' || LPAD(nextval('employee_code_seq')::TEXT, 6, '0'));

-- Bảng Cây Tổ chức (Multi-Tree: mỗi CEO là 1 root độc lập)
CREATE TABLE org_trees (
  id BIGINT PRIMARY KEY DEFAULT NEXTVAL('org_trees_id_seq'),
  code VARCHAR(50) UNIQUE NOT NULL,    -- VD: APEX_MIEN_BAC
  name VARCHAR(255) NOT NULL,           -- "Apex Fintech Miền Bắc"
  ceo_user_id UUID,                    -- Nút gốc L1
  is_bootstrap_mode BOOLEAN DEFAULT TRUE,
  dedup_policy VARCHAR(30) DEFAULT 'TREE',  -- TREE | COMPANY
  created_at TIMESTAMP DEFAULT NOW()
);

-- Bảng Nút Tổ chức
CREATE TABLE org_nodes (
  id BIGINT PRIMARY KEY DEFAULT NEXTVAL('org_nodes_id_seq'),
  tree_id BIGINT NOT NULL REFERENCES org_trees(id),
  org_path ltree NOT NULL,              -- t1, t1.d2, t1.d2.b3, ... (unique TRONG 1 cây)
  parent_id BIGINT REFERENCES org_nodes(id),
  
  node_name VARCHAR(255),               -- "Tổng Giám đốc", "GĐ KD"
  level_code VARCHAR(20),               -- L1, L2, L3, L4, L5
  department_function VARCHAR(50),      -- SALES, MARKETING, ...
  manager_user_id UUID,
  
  -- Trạng thái & quyền vận hành
  is_active BOOLEAN DEFAULT TRUE,       -- Node còn hoạt động không (ẩn node ≠ xóa)
  data_receive_blocked_at TIMESTAMP,    -- Ops khóa nhánh này nhận data (không auto-distribute xuống)
  is_data_intake_frozen BOOLEAN DEFAULT FALSE,  -- Khoá nhận data của cả nhánh con
  
  -- Cho Bootstrap
  tree_bootstrap_mode BOOLEAN DEFAULT FALSE,
  
  -- Cho Quyền
  parent_can_override_distribution BOOLEAN DEFAULT FALSE,
  
  created_at TIMESTAMP DEFAULT NOW(),
  updated_at TIMESTAMP DEFAULT NOW(),
  
  CONSTRAINT uq_org_nodes_path_per_tree UNIQUE (tree_id, org_path),
  INDEX idx_org_path USING GIST (org_path),
  INDEX idx_level (level_code),
  INDEX idx_tree_active (tree_id, is_active)
);

-- Bảng Cờ tính năng theo nút tổ chức (Phase 1 Readiness Hook - yêu cầu nghiệp vụ §9.2)
-- Cơ chế Bật/Tắt Kép (System Admin + Cấp quản lý) cho các tính năng Phase 3.
CREATE TABLE org_node_feature_flags (
  id BIGINT PRIMARY KEY,
  org_node_id BIGINT NOT NULL REFERENCES org_nodes(id),
  feature_key VARCHAR(50) NOT NULL,    -- ORG_CHAT_CHANNEL | DIRECT_CHAT_BY_CODE | CREATE_CUSTOM_GROUP
  enabled_by_admin BOOLEAN DEFAULT FALSE,
  enabled_by_manager BOOLEAN DEFAULT FALSE,
  config_json JSONB DEFAULT '{}',
  updated_at TIMESTAMP DEFAULT NOW(),
  CONSTRAINT uq_org_node_feature UNIQUE (org_node_id, feature_key)
);

-- Bảng Cờ tính năng toàn hệ thống (Feature Flags cấp hệ thống cho UI Manifest)
CREATE TABLE system_feature_flags (
  feature_key VARCHAR(50) PRIMARY KEY,
  is_enabled BOOLEAN DEFAULT FALSE,
  config_json JSONB DEFAULT '{}',
  updated_by_admin_id UUID,
  updated_at TIMESTAMP DEFAULT NOW()
);

-- Bảng Link Mời
CREATE TABLE invite_links (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  token VARCHAR(32) UNIQUE,             -- Opaque token: ahS9kDm2L
  
  created_by_user_id UUID REFERENCES users(id),
  created_by_level VARCHAR(20),         -- Phải >= L4
  
  target_org_node_id BIGINT REFERENCES org_nodes(id),
  target_department_function VARCHAR(50),
  default_level_code VARCHAR(20),       -- L6.1, L6.2, L6.3
  
  marketing_recruiter_id UUID,          -- Nếu link do MKT chia sẻ
  
  ttl_days INT DEFAULT 30,
  max_uses INT,
  current_uses INT DEFAULT 0,
  
  is_active BOOLEAN DEFAULT TRUE,
  created_at TIMESTAMP DEFAULT NOW(),
  expires_at TIMESTAMP,
  
  INDEX idx_token (token),
  INDEX idx_expires (expires_at)
);

-- Bảng Audit Log (Phase 1)
-- Chi tiết ở file 05-notification-system.md
```

### 6.2 Luồng Code Chính (Pseudocode)

```go
// Handler: Tạo Link mời (POST /api/v1/org/invite-links)
func CreateInviteLink(ctx, req) {
  user := GetCurrentUser(ctx)  // JWT
  
  // Kiểm tra: User >= L4 (Trưởng phòng)?
  // Dùng level SỐ (1..6), KHÔNG so sánh chuỗi level_code
  // ("L6.1" < "L4" theo lexicographic là sai).
  if user.level > 4 {
    return 403 Forbidden
  }
  
  // Sinh token ngắn
  token := GenerateOpaqueToken(16)
  
  // Lưu DB
  link := &InviteLink{
    token: token,
    created_by_user_id: user.id,
    target_org_node_id: req.org_node_id,
    target_department_function: req.dept_func,
    default_level_code: req.level,
    expires_at: now + 30days,
  }
  db.Save(link)
  
  return {invite_url: "https://crm.apexfintech.vn/signup?invite=" + token}
}

// Handler: Đăng ký qua Link (POST /api/v1/auth/signup?invite=TOKEN)
func SignupWithInvite(ctx, googleToken, inviteToken) {
  // Xác thực Google Token
  googleProfile := VerifyGoogleToken(googleToken)
  
  // Kiểm tra Link hợp lệ?
  link := db.FindInviteLink(inviteToken)
  if link.is_expired() || link.current_uses >= link.max_uses {
    return 400 Bad Request
  }
  
  // Tạo User ở trạng thái PENDING_DEPT_APPROVAL
  user := &User{
    google_sub: googleProfile.sub,
    email: googleProfile.email,
    status: PENDING_DEPT_APPROVAL,
    org_path: db.GetOrgPath(link.target_org_node_id),
    level_code: link.default_level_code,
    department_function: link.target_department_function,
  }
  db.Save(user)
  
  // Tăng link usage
  link.current_uses++
  db.Save(link)
  
  // Thông báo Trưởng phòng
  SendNotification(link.created_by_user_id, 
    "NEW_SIGNUP_PENDING_APPROVAL", user.email)
  
  return {user_id: user.id}
}

// Handler: Duyệt Bước 1 (POST /api/v1/hr/approvals/step1)
func ApproveStep1(ctx, userIdToApprove, newLevel) {
  approver := GetCurrentUser(ctx)
  
  // Kiểm tra: Approver có quyền duyệt user này không?
  targetUser := db.GetUser(userIdToApprove)
  if !CanApprove(approver, targetUser) {
    return 403
  }
  
  // Cập nhật Level & chuyển trạng thái
  targetUser.level_code = newLevel
  targetUser.level = LevelNumber(newLevel)   // level số để so sánh cấp bậc
  
  // Bootstrap Mode: duy tri tren ROOT cua cay (org_trees.is_bootstrap_mode),
  // KHONG phai tren node cua approver.
  tree := db.GetTree(targetUser.tree_id)
  if tree.is_bootstrap_mode && targetUser.department_function == "HR" && targetUser.level <= 4 {
    // Bo qua HR -> thang ACTIVE
    targetUser.status = ACTIVE
    targetUser.activated_at = NOW()
    tree.is_bootstrap_mode = FALSE  // tat che do, ban giao quy trinh duyet B2 cho HR
    db.Save(tree)
    Notify("TREE_BOOTSTRAP_COMPLETED", targetUser.tree_id)
  } else if tree.is_bootstrap_mode {
    // Cay moi chua co HR -> duyet thang ACTIVE
    targetUser.status = ACTIVE
    targetUser.activated_at = NOW()
  } else {
    targetUser.status = PENDING_HR_APPROVAL
  }
  
  db.Save(targetUser)
  
  // Tạo Audit Log
  LogEvent("USER_STEP1_APPROVED", map{
    actor_id: approver.id,
    target_user_id: targetUser.id,
    new_level: newLevel,
  })
  
  // Thông báo
  SendNotification(GetHRManagers(targetUser.org_node_id),
    "PENDING_HR_APPROVAL", targetUser.id)
  
  return {status: "ok"}
}
```

---

## ✅ CHECKLIST THIẾT KẾ TÀI KHOẢN

- [ ] Xác định rõ **2 loại tài khoản** & **JWT Issuer** riêng biệt
- [ ] Vẽ sơ đồ **cây `ltree` 6 cấp** với ví dụ thực tế Apex
- [ ] Quy định **chức năng chuyên biệt** cho từng phòng ban
- [ ] State Machine **4 trạng thái** & điều kiện chuyển
- [ ] Luồng **Link mời** từ A tới Z
- [ ] Luồng **Bootstrap Mode** kích hoạt/tắt tự động
- [ ] Luồng **Nghỉ việc & Tái kích hoạt** bàn giao dữ liệu
- [ ] DDL & Index SQL tối ưu
- [ ] Pseudocode các handler chính (Signup, Approve, Transfer)

---

## 🎯 BƯỚC TIẾP THEO

Hãy xác nhận các điểm này rõ ràng (hoặc yêu cầu tôi điều chỉnh):

1. **Link mời TTL:** 30 ngày? hay 15 ngày? hay vô thời hạn?
2. **Bootstrap Mode:** Tự động tắt khi HR đầu tiên được activate? (Như thiết kế hiện tại)
3. **Re-hire:** Giữ nguyên Mã NV? hay sinh Mã mới?
4. **Quyền Override:** Giám đốc có thể override duyệt TK của Trưởng phòng? (Yep)
5. **IP Whitelist:** Dùng cho Admin? (Recommended hay bắt buộc?)

Sau khi bạn confirm, tôi sẽ tiếp tục phần **03-data-distribution-engine.md**.
