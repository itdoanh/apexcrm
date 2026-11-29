# NHẬT KÝ PHIÊN 01: SETUP TOÀN BỘ DỰ ÁN

- **Ngày:** 2026-11-29
- **Trạng thái:** Đang thực hiện (cập nhật cuối file khi hoàn tất)
- **Phạm vi:** Setup hạ tầng, AI skills, quy trình, git, tài liệu. Chưa viết code tính năng.

## 1. Yêu cầu gốc của người dùng (nguyên văn tóm tắt)

1. Tạo nhiều file skills và AI agent rules theo chuẩn cao nhất, code không lỗi, quy trình làm việc rõ ràng.
2. Mỗi lần làm việc phải tạo 1 file `.txt` hoặc `.md` ghi lại: yêu cầu, kế hoạch, nội dung đã làm, trạng thái.
3. AI luôn phải đọc tài liệu và file liên quan (`yeucau.md`, `docs/*`) trước khi làm.
4. Kết nối 2 git:
   - `https://github.com/apexfintech/crm.git`: đẩy project, **loại trừ** file AI và skills (vẫn giữ tài liệu hệ thống).
   - `https://github.com/itdoanh/apexcrm.git`: đẩy **toàn bộ** project, gồm file AI và skills.
   - Mọi commit tự động phải đứng tên: `itdoanh` cho remote itdoanh, `apexfintech` cho remote apexfintech.
5. Tạo skills quy trình toàn hệ thống (code, kiểm thử) và skills về cách code, ngôn ngữ, soát lỗi chi tiết. Các skills phải liên kết logic với nhau.
6. Quy luật toàn hệ thống: code phải là tính năng thật, chạy thật, dùng thật. Không code cho có.
7. AI có toàn quyền hoạt động, được cài mọi thứ. Docker đã mở sẵn.
8. Bắt đầu setup toàn bộ trước. Chỉ viết code dự án khi người dùng ra lệnh bắt đầu code.

## 2. Yêu cầu bổ sung (phiên 02, xem file `2026-11-29_02-ngon-ngu-tieng-viet.md`)

- Toàn hệ thống chỉ dùng tiếng Việt, định dạng tiếng Việt đúng chuẩn UTF-8 để tránh lỗi dấu.
- Chú thích trong code có thể viết tiếng Anh hoặc tiếng Việt.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Khởi tạo git, đặt danh tính `itdoanh` cho repo | Xong |
| 2 | Tạo `.gitignore`, `.gitattributes`, `.editorconfig` (UTF-8, LF) | Đang làm |
| 3 | Tạo bộ AI skills trong `.ai/skills/` (10 file, liên kết với nhau) | Đang làm |
| 4 | Tạo `.ai/README.md` (chỉ mục bắt buộc đọc) và `.cursor/rules/` trỏ về `.ai/` | Đang làm |
| 5 | Tạo hạ tầng dev `docker-compose.yml` và `.env.example` (chỉ hạ tầng, không có code nghiệp vụ) | Chờ |
| 6 | Tạo script `scripts/sync-remotes.py` để đẩy 2 remote, lọc file AI cho apexfintech | Chờ |
| 7 | Kiểm tra: `docker compose config`, kiểm tra script ở chế độ không đẩy, kiểm tra không lọt file AI | Chờ |
| 8 | Commit và đẩy 2 remote, xác minh quyền ghi | Chờ |

## 4. Quyết định đã ghi nhận

- Danh tính commit:
  - Remote `itdoanh`: `itdoanh <157219955+itdoanh@users.noreply.github.com>` (ID lấy từ GitHub API của tài khoản đang đăng nhập `gh`).
  - Remote `apexfintech`: `apexfintech <apexfintech@users.noreply.github.com>`. Đây là địa chỉ chưa xác minh, cần người dùng xác nhận.
- Cách lọc cho `apexfintech`: nhánh `public-apexfintech` được tạo bằng cây git đã loại `.ai/`, `.cursor/`, `AGENTS.md`. Mỗi lần đồng bộ tạo một commit mới trên nhánh này, không sao chép từng commit lịch sử.
- Chưa giải quyết 9 câu hỏi trong `docs/PENDING-QUESTIONS.md`. Không tự quyết các điểm này.

## 5. Ghi chú thực hiện

- Quyền GitHub: `apexfintech/crm` đang chỉ có quyền READ với tài khoản `itdoanh`. Khi đẩy có thể bị từ chối, cần người dùng cấp quyền ghi.
- `itdoanh/apexcrm` có quyền ADMIN và đang rỗng.

## 6. Nhật ký thực hiện

- 10:18: Đọc `yeucau.md`, `docs/06`, `docs/07`, `docs/PENDING-QUESTIONS.md`. Kiểm tra công cụ: git, gh, docker, go 1.26, rustc 1.98, node 24, docker compose v5 đều có sẵn.
- 10:20: `git init -b main`, đặt `user.name=itdoanh` cho repo.
- 10:30: Tạo `.gitignore`, `.gitattributes`, `.editorconfig`, `AGENTS.md`, `.ai/README.md`, skills `00` đến `11`, `.cursor/rules/apex-ai.mdc`.
- Kiểm chứng image bằng `docker manifest inspect`: Postgres, Valkey, Kafka, ClickHouse, Envoy, Prometheus, Grafana đều có tag thật. MinIO không lấy được tag nào, nên chưa đưa vào compose.
- `infra/compose/docker-compose.yml` (Postgres, Valkey, Kafka KRaft, ClickHouse): `docker compose config --quiet` thành công.
- Sửa lỗi: script `sync_remotes.py` crash khi in chữ `Đ` trên console cp1252. Đã ép stdout UTF-8.
- Commit `cbe4df3` trên `main`, tác giả `itdoanh <itdoanh@users.noreply.github.com>`.
- `python scripts/sync_remotes.py --dry-run`: 18 file, không có `.ai`, `.cursor`, `AGENTS.md`.
- Đẩy `main` lên `itdoanh`: thành công. Xác minh bằng `git ls-remote`, remote có `cbe4df3`.
- Tạo commit `public` `d8edd2f` tác giả `apexfintech`, không chứa file AI (kiểm tra: 0 file rò rỉ).
- Đẩy `public` lên `apexfintech`: **thất bại, 403**. GitHub báo `Permission to apexfintech/crm.git denied to itdoanh`. Tài khoản `itdoanh` chưa có quyền ghi trên `apexfintech/crm`.

## 7. Kiểm chứng

- `docker compose config --quiet`: thành công.
- `python -m py_compile scripts/sync_remotes.py`: thành công.
- Dry-run lọc file: đúng.
- Remote `itdoanh`: đã có `main` tại `cbe4df3`.
- Remote `apexfintech`: **chưa đẩy được**.
- Chưa chạy container thật (`docker compose up`). Việc này làm sau khi người dùng xác nhận.

## 8. Việc còn lại và rủi ro

- Cần người dùng cấp quyền Write cho `itdoanh` trên `apexfintech/crm`, hoặc đăng nhập tài khoản có quyền. Sau đó chạy lại `python scripts/sync_remotes.py`.
- Cần xác nhận email `apexfintech@users.noreply.github.com`. Đây là địa chỉ chưa kiểm chứng.
- MinIO: chưa có image hợp lệ. Cần người dùng chọn nguồn.
- 9 câu hỏi mở trong `docs/PENDING-QUESTIONS.md` vẫn chưa quyết.
- Chưa có lệnh bắt đầu code, nên chưa viết code tính năng.

- 10:45: Quyền ghi đã được cấp cho cả hai remote. Đẩy thành công: itdoanh/apexcrm main d2e3dbb; apexfintech/crm main bb02466 (17 file, không có .ai, .cursor, AGENTS.md, PENDING-QUESTIONS*). Thêm PENDING-QUESTIONS*.md vào EXCLUDED_PATHS sau khi phát hiện file bị đẩy nhầm lần đầu.
- Người dùng yêu cầu bắt đầu code. Chưa bắt đầu: cần chốt phạm vi module đầu tiên, vì 9 câu hỏi còn mở ảnh hưởng thiết kế.
