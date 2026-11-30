# BỘ KỸ NĂNG AI VÀ QUY TẮC LÀM VIỆC - APEX FINTECH CRM

Thư mục `.ai/` chứa toàn bộ quy trình, chuẩn code, chuẩn kiểm thử và quy tắc soát lỗi dành cho AI agent làm việc trên dự án này.

## 1. Thứ tự đọc bắt buộc

Mọi AI agent phải đọc theo thứ tự sau trước khi thực hiện bất kỳ việc gì:

1. `yeucau.md` (đặc tả gốc) và `docs/00` đến `docs/07`, tập trung vào tài liệu liên quan đến phân hệ đang làm.
2. `docs/PENDING-QUESTIONS.md`: kiểm tra câu hỏi nào còn mở. Không tự quyết câu đang mở.
3. `.ai/skills/00-quy-trinh-lam-viec.md`: quy trình bắt buộc cho mọi phiên.
4. `.ai/skills/01-tai-lieu-va-yeu-cau.md`: cách đối chiếu yêu cầu với tài liệu.
5. `.ai/logs/`: nhật ký phiên gần nhất, để biết trạng thái đang dở.
6. Các skill theo loại việc (xem bảng dưới).

## 2. Bảng chỉ mục skill

| File | Nội dung | Khi nào đọc |
|---|---|---|
| `skills/00-quy-trinh-lam-viec.md` | Quy trình tổng: đọc, lên kế hoạch, làm, kiểm, báo cáo | Mọi phiên |
| `skills/01-tai-lieu-va-yeu-cau.md` | Đối chiếu yêu cầu với SAD, xử lý câu hỏi mở | Mọi phiên |
| `skills/02-nhat-ky-phien.md` | Cách ghi nhật ký mỗi phiên | Mọi phiên |
| `skills/03-kien-truc-he-thong.md` | Ranh giới phân hệ, ngôn ngữ theo phân hệ, quy tắc bảo mật PII | Khi thiết kế hoặc thay đổi cấu trúc |
| `skills/04-backend-go.md` | Chuẩn code Go cho IAM, Lead, Gateway, HR | Khi viết code Go |
| `skills/05-core-rust.md` | Chuẩn code Rust cho Distribution, Pool, SLA, Notification, WASM | Khi viết code Rust |
| `skills/06-frontend-react.md` | Chuẩn code React 19 + TypeScript + Tailwind v4 | Khi viết code giao diện |
| `skills/07-kiem-thu.md` | Chiến lược kiểm thử thật: unit, integration, E2E, load | Trước khi báo hoàn thành |
| `skills/08-soat-loi-va-bao-mat.md` | Checklist soát lỗi, kiểm tra tài chính, bảo mật | Trước khi commit |
| `skills/09-ngon-ngu-va-ma-hoa-tieng-viet.md` | Tiếng Việt toàn hệ thống, UTF-8, tránh lỗi dấu | Mọi phiên |
| `skills/10-git-va-remote.md` | Hai remote, danh tính commit, lọc file AI | Khi commit hoặc đẩy code |
| `skills/11-ha-tang-docker.md` | Docker Compose, biến môi trường, dịch vụ hạ tầng | Khi chạy hoặc sửa hạ tầng |
| `skills/12-trang-thai-he-thong.md` | **Nguồn sự thật về trạng thái hệ thống hiện tại**: đã có gì, đang chạy gì, còn thiếu gì, lệch ở đâu | Mỗi phiên, sau khi có thay đổi |

## 3. Quy luật tối thượng (áp dụng cho mọi skill)

1. **Tính năng thật.** Không mock, không stub trả dữ liệu giả, không hard-code kết quả để qua test. Mọi hàm phải thực hiện được nghiệp vụ thật với dữ liệu thật trong môi trường thật.
2. **Không viết code khi chưa có lệnh.** Chỉ được tạo file hạ tầng, cấu hình, tài liệu, và skill. Không viết code tính năng nghiệp vụ cho đến khi người dùng nói rõ bắt đầu code.
3. **Tiếng Việt toàn hệ thống.** Xem `skills/09`.
4. **Nhật ký bắt buộc.** Mỗi phiên tạo hoặc cập nhật một file trong `.ai/logs/`.
5. **Cập nhật trạng thái bắt buộc.** Mỗi phiên có thay đổi trạng thái hệ thống đều phải cập nhật `.ai/skills/12-trang-thai-he-thong.md`. Nhật ký ghi quá trình, skill 12 ghi kết quả.
6. **Không làm vượt phạm vi.** Chỉ làm đúng phạm vi người dùng giao. Phát hiện rủi ro thì báo, không tự làm.

## 4. Liên kết giữa các skill

```
00 Quy trình ──► 01 Tài liệu ──► 03 Kiến trúc ──┬──► 04 Go
      │                                          ├──► 05 Rust
      │                                          └──► 06 React
      ▼                                               │
02 Nhật ký                                            ▼
      ▲                                     07 Kiểm thử ──► 08 Soát lỗi
      │                                                        │
      └──────────────── 09 Tiếng Việt, 10 Git, 11 Hạ tầng ◄────┘
      │
      ▼
12 Trạng thái hệ thống  (ghi kết quả trước khi commit)
```

Thứ tự cố định: đọc tài liệu, thiết kế, viết code, kiểm thử, soát lỗi, ghi nhật ký, cập nhật trạng thái hệ thống, commit, đẩy remote.

## 5. Nguyên tắc sửa skill

- Skill chỉ được sửa khi người dùng yêu cầu hoặc khi có quyết định kiến trúc mới đã được ghi trong `docs/`.
- Khi sửa, ghi lại thay đổi vào nhật ký phiên.
