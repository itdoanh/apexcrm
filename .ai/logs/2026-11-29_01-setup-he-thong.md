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
