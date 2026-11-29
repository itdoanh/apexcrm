# ĐỀ XUẤT ĐÁP ÁN CHO 9 CÂU HỎI CÒN MỞ

**Trạng thái:** Đã xử lý xong. Toàn bộ 23/23 câu hỏi đã được chốt và ghi vào
`docs/PENDING-QUESTIONS.md` (mục "✅ ĐÃ QUYẾT"). File này chỉ giữ lại lịch sử
đề xuất, không còn là nguồn quyết định.

**Lưu ý:** Ba đề xuất dưới đây bị PO/Tech Lead chọn **khác** so với đề xuất
ban đầu, nên phải theo quyết định trong `docs/PENDING-QUESTIONS.md`:

| Câu hỏi | Đề xuất ban đầu | Quyết định cuối |
|---|---|---|
| Q2.4 IP Allowlist Admin | B. Linh hoạt, tùy công ty | **C. Optional, tương lai implement** |
| Q4.2 Định dạng SĐT ẩn | A. `098****412` | **D. `*****` ẩn hết** (vẫn phải cấu hình được) |
| Q6.3 Quản lý mã nguồn | A. Mono-repo | **C. Hybrid: lõi dùng chung, dịch vụ tách riêng** |

**Nguồn:** `docs/PENDING-QUESTIONS.md` (v1.1, 28/11/2026).
**Cách dùng:** PO hoặc Tech Lead xác nhận từng dòng. Khi xác nhận, chuyển câu đó sang mục "ĐÃ QUYẾT" trong `docs/PENDING-QUESTIONS.md`.

Các ô đã tích trong `docs/PENDING-QUESTIONS.md` không được thay đổi ở file này.

---

## Nhóm 1: Nghiệp vụ

### Q1.2: Thời gian lưu dữ liệu import Excel
- **Đề xuất:** A. 30 ngày, sau đó xóa file import gốc.
- **Lý do:** File Excel gốc chứa dữ liệu cá nhân và không cần giữ lâu. Lead đã import vẫn được giữ trong hệ thống. Thông báo tài chính (P1) không bị xóa theo, đúng theo ghi chú trong câu hỏi.
- **Ảnh hưởng:** Cần job dọn file import định kỳ. Dung lượng lưu trữ giảm.

### Q1.4: Chế độ offline trên mobile
- **Đề xuất:** A. Cần offline.
- **Lý do:** `yeucau.md` §6.2 đã đưa Offline Queue và SQLCipher vào Shared Rust Core. Chọn A không cần thiết kế lại kiến trúc. Chọn B thì phải bỏ phần này khỏi core, và khó thêm lại về sau.
- **Ảnh hưởng:** Đồng bộ dữ liệu phức tạp hơn. Chỉ triển khai ở Giai đoạn 3 cùng Mobile.

---

## Nhóm 2: Tài khoản và phân cấp

### Q2.4: Giới hạn IP cho System Admin
- **Đề xuất:** B. Linh hoạt, tùy công ty.
- **Lý do:** `yeucau.md` §2.1 ghi "khuyến nghị" IP Allowlist, không ghi "bắt buộc". Cấu hình được giúp công ty tự chọn mức bảo mật.
- **Ảnh hưởng:** Cần một bảng cấu hình IP Allowlist, mặc định tắt.

---

## Nhóm 3: Phân bổ dữ liệu

### Q3.3: Thay đổi Policy khi đang có lead chờ chia
- **Đề xuất:** C. Giữ nguyên lead đang chờ, áp dụng Policy mới cho lead mới.
- **Lý do:** Trạng thái lead đang chờ không bị thay đổi giữa chừng, nên dễ kiểm tra và ít lỗi. Lead cũ được chia theo Policy đã ghi nhận lúc vào hàng đợi.
- **Ảnh hưởng:** Cần lưu `policy_version` trên mỗi lead khi vào hàng đợi.

---

## Nhóm 4: Kho số và bảo mật

### Q4.2: Định dạng SĐT ẩn
- **Đề xuất:** A. `098****412` (giữ 3 số đầu và 3 số cuối).
- **Lý do:** Đủ để sales nhận ra số khách, nhưng không lộ số đầy đủ. Mặc định theo khuyến nghị trong câu hỏi.
- **Ảnh hưởng:** Định dạng phải cấu hình được, không hard-code. Admin có thể đổi theo cấp.

---

## Nhóm 5: Công nghệ

### Q6.1: Giám sát SLA
- **Đề xuất:** A. Prometheus và Grafana.
- **Lý do:** Image `prom/prometheus:v3.1.0` và `grafana/grafana:11.5.2` đã được kiểm chứng bằng `docker manifest inspect`. Không phụ thuộc AWS, khớp với hạ tầng tự quản lý.
- **Ảnh hưởng:** Thêm 2 service vào `infra/compose/docker-compose.yml` khi bắt đầu code.

### Q6.2: CI/CD
- **Đề xuất:** A. GitHub Actions.
- **Lý do:** Mã nguồn đã đặt trên GitHub (`apexfintech/crm`, `itdoanh/apexcrm`). Không cần thêm hệ thống mới.
- **Ảnh hưởng:** Viết workflow trong `.github/workflows/`.

### Q6.3: Quản lý mã nguồn
- **Đề xuất:** A. Mono-repo.
- **Lý do:** Repo hiện tại đã là mono-repo (Go, Rust, React và hạ tầng cùng một nơi). Chia repo sẽ làm việc đồng bộ thay đổi giữa các service khó hơn.
- **Ảnh hưởng:** Cần công cụ build chung khi số service tăng.

### Q6.4: Infrastructure as Code
- **Đề xuất:** A. Terraform.
- **Lý do:** Terraform là chuẩn phổ biến nhất, có nhiều tài liệu và module sẵn. Chọn C (cả hai) làm tăng độ phức tạp mà chưa có nhu cầu rõ ràng.
- **Ảnh hưởng:** Cần quản lý state an toàn (remote backend có khóa), không lưu state trong git.
