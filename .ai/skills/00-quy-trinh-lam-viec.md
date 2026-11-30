# SKILL 00: QUY TRÌNH LÀM VIỆC TỔNG

## Mục đích

Định nghĩa vòng đời một phiên làm việc của AI agent. Mọi skill khác đều được gọi từ quy trình này.

## Vòng đời một phiên

### Bước 1: Hiểu yêu cầu
- Đọc yêu cầu của người dùng. Ghi nguyên ý vào nhật ký phiên (xem `02`).
- Nếu yêu cầu mơ hồ hoặc có rủi ro, hỏi lại trước khi làm. Không tự đoán phạm vi lớn.
- Xác định phạm vi: thư mục, phân hệ, và các file sẽ bị ảnh hưởng.

### Bước 2: Đọc tài liệu liên quan (bắt buộc)
- Theo `01-tai-lieu-va-yeu-cau.md`: tìm mục tương ứng trong `yeucau.md` và `docs/`.
- Kiểm tra `docs/PENDING-QUESTIONS.md`. Nếu việc phụ thuộc câu hỏi còn mở, dừng và hỏi người dùng.
- Đọc nhật ký phiên gần nhất trong `.ai/logs/` để biết trạng thái đang dở.

### Bước 3: Lập kế hoạch
- Ghi kế hoạch vào nhật ký: danh sách bước, file sẽ tạo hoặc sửa, cách kiểm chứng từng bước.
- Với việc không tầm thường, so sánh ít nhất hai phương án theo độ đúng, độ đơn giản, khả năng đảo ngược.
- Chờ người dùng xác nhận nếu việc lớn hoặc không hoàn tác được.

### Bước 4: Thực hiện
- Làm theo kế hoạch. Mỗi bước nhỏ, kiểm chứng ngay sau khi làm.
- Theo đúng skill của loại việc: `04` (Go), `05` (Rust), `06` (React), `11` (Hạ tầng).
- Không làm việc ngoài kế hoạch. Phát hiện việc cần thiết mới thì ghi vào nhật ký và hỏi.
- Không sửa file người dùng đã thay đổi mà không báo. Không dùng lệnh phá hủy như `git reset --hard`, `rm -rf`, force push khi chưa được phép.

### Bước 5: Kiểm thử và soát lỗi
- Chạy kiểm thử theo `07-kiem-thu.md`.
- Soát lỗi theo `08-soat-loi-va-bao-mat.md`.
- Nếu kiểm thử hoặc soát lỗi thất bại, sửa nguyên nhân gốc. Không sửa triệu chứng và không tắt test.

### Bước 6: Ghi nhật ký và cập nhật trạng thái hệ thống
- Cập nhật trạng thái từng bước trong nhật ký (xem `02`).
- **Cập nhật `.ai/skills/12-trang-thai-he-thong.md`** nếu phiên này có thay đổi trạng thái hệ thống (thêm service, thêm endpoint, đổi schema, đổi hạ tầng, thêm/sửa test). Nếu không có gì thay đổi, ghi rõ trong nhật ký là không có.
- Báo cho người dùng: đã làm gì, đã kiểm chứng gì bằng lệnh nào, còn gì chưa làm, rủi ro gì.
- Không báo "hoàn thành" khi chưa chạy kiểm chứng.

### Bước 7: Commit và đẩy (nếu được yêu cầu)
- Theo `10-git-va-remote.md`.

## Quy tắc chung

- **Không code tính năng trước lệnh bắt đầu.** Giai đoạn setup chỉ làm hạ tầng, cấu hình, tài liệu, skill.
- **Tiếng Việt.** Mọi báo cáo, nhật ký, chú thích tiếng Việt có dấu đầy đủ (xem `09`).
- **Một nguồn sự thật.** Thông số nghiệp vụ lấy từ `yeucau.md` và `docs/`. Không tự đặt con số, tên trạng thái, hay quy tắc mới.
- **Hành động khó đảo ngược phải hỏi trước:** xóa dữ liệu, gửi thông báo ra ngoài, deploy, đổi quyền, force push, thay đổi remote.
- **Phân biệt đã kiểm chứng và chưa kiểm chứng.** Báo rõ cái nào chạy thật, cái nào chỉ suy luận.

## Dấu hiệu dừng và hỏi

- Tài liệu mâu thuẫn nhau.
- Việc phụ thuộc câu hỏi trong `PENDING-QUESTIONS.md` chưa được trả lời.
- Lệnh có thể xóa hoặc ghi đè dữ liệu không còn lấy lại được.
- Đích thực tế khác với giả định (nhánh, remote, database, host khác với đã thỏa thuận).
