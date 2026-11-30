# AGENTS.md: CHỈ DẪN CHO AI AGENT

Dự án Apex Fintech Enterprise CRM. Toàn bộ quy tắc nằm trong `.ai/`.

## Bắt buộc trước khi làm bất cứ việc gì

1. Đọc `.ai/README.md`.
2. Đọc `yeucau.md` và các file trong `docs/` liên quan đến việc đang làm.
3. Đọc `docs/PENDING-QUESTIONS.md`. Không tự quyết câu hỏi đang mở.
4. Đọc `.ai/skills/00-quy-trinh-lam-viec.md`.
5. Đọc `.ai/skills/12-trang-thai-he-thong.md` để biết hệ thống đang ở trạng thái nào.
6. Tạo hoặc cập nhật nhật ký trong `.ai/logs/`.

## Quy luật không được vi phạm

- Code phải là tính năng thật, chạy thật. Không mock, không hàm giả, không dữ liệu hard-code để cho qua.
- Chưa có lệnh bắt đầu code thì chỉ làm hạ tầng, cấu hình, tài liệu, skill.
- Toàn hệ thống dùng tiếng Việt có dấu. Tên định danh trong code dùng tiếng Anh. Chú thích tiếng Anh hoặc tiếng Việt đều được (`.ai/skills/09`).
- File văn bản UTF-8, không BOM, xuống dòng LF.
- Không commit bí mật. Không đẩy file `.ai/` lên remote `apexfintech` (`.ai/skills/10`).
- Sau mỗi phiên có thay đổi trạng thái hệ thống, phải cập nhật `.ai/skills/12-trang-thai-he-thong.md`.
- Hành động khó đảo ngược (xóa, deploy, force push, đổi quyền) phải hỏi trước.
