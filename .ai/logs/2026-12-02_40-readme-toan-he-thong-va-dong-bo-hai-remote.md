# NHẬT KÝ PHIÊN 40: VIẾT README TỔNG QUAN HỆ THỐNG, ĐỒNG BỘ HAI REMOTE

- Ngày: 2026-12-02
- Trạng thái: Hoàn tất
- Phạm vi: `README.md`, `scripts/sync_remotes.py`, `crates/apex-domain-rs`, `crates/apex-routing-rs`

## 1. Yêu cầu của người dùng

> "Trước khi làm tiếp hãy làm điều sau: Thay đổi readme để giới thiệu về toàn hệ
> thống, cách sử dụng từng phần, hướng dẫn khởi động toàn hệ thống. Commit lên git
> apexfintech crm (bỏ file: yeucau.md). Sau đó commit tất cả lên git còn lại. Sau đó
> làm tiếp"

Tách thành 4 việc:

1. Viết `README.md` giới thiệu toàn hệ thống.
2. Loại `yeucau.md` khỏi remote `apexfintech` (giữ file trong repo).
3. Đẩy nhánh `public` lên `apexfintech`.
4. Đẩy nhánh `main` lên `itdoanh`.

## 2. Việc đã làm trước đó trong phiên (nối tiếp phiên 39)

Phiên 39 còn dở 3 việc kỹ thuật. Đã hoàn tất trong phiên này:

### 2.1 Nối `cap_tran_cua_duong_dien` vào dòng chảy

`crates/apex-domain-rs/src/routing.rs` và `crates/apex-routing-rs/src/lib.rs`:
trần của dòng chảy giờ được tính **theo từng bước**, dựa trên đường dẫn hiện
tại của dòng chảy — không phải đường dẫn của người tạo lead.

Lý do: dòng chảy đi xuống theo **nhánh được chọn**, mà nhánh đó chỉ biết được
lúc chạy. Lấy trần từ đường dẫn người tạo lead có thể lấy nhầm trần của một
nhánh khác trong cây. Trần chỉ được **nới ra** (đi sâu hơn), không được siết
lại — nếu không, một chính sách ở cấp sâu có `target_level` nhỏ sẽ chặn dòng
chảy trước khi tới được cấp đó.

### 2.2 Sửa khoá trạng thái SWRR (phát hiện qua test)

Test `round_robin_chia_deu_qua_cac_truong_nhom` thất bại: 9 lead rơi hết vào
một nhóm thay vì 3/3/3.

Nguyên nhân: khoá Valkey dùng `scoped.scope_node_id` (nút phạm vi của **chính
sách**). Một chính sách ở gốc được kế thừa xuống mọi cấp con, nên L3, L4, L5
dùng **chung một con trỏ**. Mỗi lần đẩy xuống lại làm con trỏ nhảy thêm một
vòng → 3 bước/lần phân bổ × 3 nhóm = 9 lượt, luôn rơi vào cùng một nhóm.

Sửa: khoá theo **nút hiện tại** (nơi đang chọn đích), để mỗi cấp có con trỏ
quay vòng riêng. Đổi cả ở `crates/apex-routing-rs/src/lib.rs`
(`swrr_state_key`) và `crates/apex-domain-rs/src/routing.rs` (trait `ChonDich`).

### 2.3 Xử lý chế độ `AUTO_WEIGHTED`

`AUTO_WEIGHTED` khác `AUTO_ROUND_ROBIN`: danh sách đích được cấu hình tường minh
trong `distribution_policy_targets`, thường nằm ở cấp **sâu hơn** cấp kế tiếp.
Đi từng cấp một ở đây sẽ không có đích ở cấp kế tiếp và dòng chảy dừng sai
(`KhongCoDichHopLe`).

Sửa: khi chính sách là `AUTO_WEIGHTED` và có đích đã cấu hình, đi **thẳng**
tới đích đó (vẫn kiểm tra đích nằm trong cây con và đi xuống, không đi ngược
lên tổ tiên).

## 3. README

Tạo `README.md` ở gốc repo — trước đó repo **chưa có** README. Nội dung gồm
10 mục:

1. Tổng quan hệ thống — 5 bài toán cốt lõi, 5 nguyên tắc thiết kế.
2. Kiến trúc — sơ đồ, bảng thành phần và cổng.
3. Cây tổ chức và phân bổ data — 6 cấp, sơ đồ dòng chảy, 3 chế độ, hộp thư.
4. Cấu trúc mã nguồn.
5. Yêu cầu môi trường.
6. Khởi động toàn hệ thống — native (`run-native.ps1`) và Docker Compose.
7. Cách dùng từng phần — đăng nhập, cây tổ chức, chính sách phân bổ, hộp thư,
   kho số, thông báo, quản trị hệ thống, seed dữ liệu.
8. Kiểm thử và kiểm chứng — unit, integration, script E2E.
9. Triển khai — Docker, Kubernetes, quy trình hai remote.
10. Tài liệu tham chiếu.

### 3.1 Các chi tiết đã đối chiếu với mã nguồn thật

Không viết theo cảm tính. Đã kiểm chứng từng chi tiết:

| Chi tiết trong README | Nguồn kiểm chứng |
|---|---|
| Khoá SWRR theo nút hiện tại | `crates/apex-routing-rs/src/lib.rs` |
| Chế độ giao `DIGEST_HOURLY` (không phải `DIGEST_1H`) | `services/notify/internal/domain/notification.go` |
| 4 phạm vi chính sách: `GLOBAL_ADMIN`, `TREE`, `ORG_NODE_ANCESTOR`, `USER_PERSONAL` | `services/notify/internal/domain/notification.go`, `tree_policy.go` |
| 7 tab quản trị cây, đúng thứ tự | `web/src/pages/admin/system/SystemAdminTreePanel.tsx` |
| Hạn mức kho số do Admin cấu hình, **không** hard-code 10/giờ | `crates/apex-pool-rs/src/lua.rs` (script không chứa sẵn giá trị) |
| Đường dẫn `/crm/pool`, `/crm/distribution/queue` | `web/src/app/router.ts` |
| `seed-demo.ps1` tạo dữ liệu **qua API thật**, không ghi thẳng DB | `scripts/seed-demo.ps1` |
| Cổng dịch vụ 8080/8081/8082/8083, web 5173 | `scripts/run-native.ps1` |

## 4. Loại `yeucau.md` khỏi remote `apexfintech`

`yeucau.md` được tham chiếu trong khoảng 200 file (comment trong code, tham chiếu
trong docs). Người dùng chốt: **giữ file trong repo**, chỉ **không commit lên
`apexfintech`**.

Cách làm: thêm `"yeucau.md"` vào `EXCLUDED_PATHS` trong `scripts/sync_remotes.py`.
Đây là nguồn duy nhất quy định danh sách loại trừ, nên không khai báo ở nơi khác
để tránh lệch nhau (theo `.ai/skills/10-git-va-remote.md`).

## 5. Kiểm chứng đã chạy

| Bộ kiểm thử | Kết quả |
|---|---|
| `cargo test` (apex-domain-rs) | 18/18 pass |
| `cargo test` (apex-routing-rs, unit) | 20/20 pass |
| `cargo test --test integration` (apex-routing-rs) | 18/18 pass — PostgreSQL + Valkey thật |
| `cargo test --test kafka_consumer` (apex-routing-rs) | 3/3 pass — Kafka thật |
| `cargo build --workspace` | pass |
| `go build ./...` + `go test ./...` (iam, leads, notify, gateway-bff) | pass |
| `npx tsc --noEmit` (web) | pass |
| `npm run test -- --run` (web) | 38/38 pass |

## 6. Lỗi gặp phải trong phiên này

| Lỗi | Nguyên nhân | Cách sửa |
|---|---|---|
| 2 test unit fail: `Het { node_id: 2 }` thay vì `{ node_id: 5 }` | Trần tính từ đường dẫn người tạo lead, không phải nhánh dòng chảy | Tính trần theo từng bước theo đường dẫn hiện tại |
| Test `round_robin...` fail: 9/9 vào một nhóm | Khoá SWRR dùng nút phạm vi chính sách, các cấp dùng chung con trỏ | Khoá theo nút hiện tại |
| `phan_bo` fail với `KhongCoDichHopLe` | `AUTO_WEIGHTED` đi từng cấp, không có đích ở cấp kế tiếp | `AUTO_WEIGHTED` đi thẳng tới đích đã cấu hình |
| Test `dong_chay_đi_qua_nhieu_cap` fail: 3 bước thay vì 2 | Test viết theo ngữ nghĩa cũ (nhảy cóc L3→L5) | Cập nhật test theo hành vi đúng: L2→L3→L4→L5 |

## 7. Còn lại

- Đẩy `public` lên `apexfintech` (sau khi commit).
- Đẩy `main` lên `itdoanh`.
- Nối tiếp phiên 39: còn một số việc tinh chỉnh chưa làm xong.
