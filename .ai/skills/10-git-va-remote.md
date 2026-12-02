# SKILL 10: GIT VÀ REMOTE

## Hai remote và quy tắc đẩy

| Remote | URL | Nội dung được đẩy | Danh tính commit |
|---|---|---|---|
| `itdoanh` | `https://github.com/itdoanh/apexcrm.git` | Toàn bộ dự án, gồm `.ai/`, `.cursor/`, `AGENTS.md`, `yeucau.md` | `itdoanh` |
| `apexfintech` | `https://github.com/apexfintech/crm.git` | Dự án, **loại trừ** `.ai/`, `.cursor/`, `AGENTS.md`, `yeucau.md` | `apexfintech` |

Tài liệu hệ thống (`docs/`) có trên cả hai remote. Riêng `yeucau.md` — đặc tả gốc — chỉ nằm ở remote `itdoanh`.

## Danh sách loại trừ khỏi remote `apexfintech`

Được định nghĩa một lần trong `scripts/sync_remotes.py` (mục `EXCLUDED_PATHS`). Không khai báo ở nơi khác để tránh lệch nhau.

- `.ai/`
- `.cursor/`
- `AGENTS.md`
- `docs/PENDING-QUESTIONS.md`
- `docs/PENDING-QUESTIONS-DE-XUAT.md`
- `yeucau.md`

Nếu thêm file AI mới ở nơi khác, cập nhật `EXCLUDED_PATHS` và ghi vào nhật ký.

## Cơ chế đồng bộ

Nhánh `main` là nhánh đầy đủ, đẩy lên remote `itdoanh`.

Remote `apexfintech` nhận nhánh `public`, được tạo bởi script `scripts/sync_remotes.py`:

1. Lấy cây (tree) của `main` tại commit đang đẩy.
2. Loại các đường dẫn trong `EXCLUDED_PATHS` khỏi cây, tạo cây mới bằng index tạm (`GIT_INDEX_FILE`), không đụng working tree.
3. Tạo commit mới trên `public` với `git commit-tree`, cha là commit `public` trước đó, và đặt biến môi trường `GIT_AUTHOR_NAME`, `GIT_AUTHOR_EMAIL`, `GIT_COMMITTER_NAME`, `GIT_COMMITTER_EMAIL` là `apexfintech`.
4. Đẩy `public` lên remote `apexfintech` và nhánh `main` lên `itdoanh`.

Lý do không đẩy lịch sử `main` lên `apexfintech`: lịch sử gốc chứa commit có file AI và có danh tính `itdoanh`. Nhánh `public` cho commit mới, sạch, đúng danh tính.

## Danh tính commit (bắt buộc)

- Commit đẩy lên `itdoanh`: `user.name=itdoanh`, `user.email=157219955+itdoanh@users.noreply.github.com`.
- Commit đẩy lên `apexfintech`: `user.name=apexfintech`, `user.email=apexfintech@users.noreply.github.com`.
- Cấu hình ở cấp repo bằng `git config --local`, không sửa cấu hình toàn cục.
- Script đặt biến môi trường cho từng commit để không phụ thuộc cấu hình cục bộ.
- Trước mỗi commit, kiểm tra `git config user.name` và in ra để xác nhận. Nếu không khớp, dừng.

Lưu ý: địa chỉ `apexfintech@users.noreply.github.com` chưa được xác minh là tài khoản thật. Người dùng cần xác nhận. Nếu tài khoản `apexfintech` có email riêng, thay bằng email đó.

## Quy trình commit

1. Chạy skill `08` (soát lỗi, gitleaks).
2. Kiểm tra `git status` và `git diff --staged`. Không commit file không liên quan.
3. Commit message tiếng Việt có dấu, theo mẫu:
   ```
   feat: thêm bảng cấu hình chu kỳ hạn chế claim
   fix: sửa lỗi làm tròn tỷ lệ SWRR
   docs: cập nhật chuẩn đặt tên theo skill 09
   chore: thêm docker compose cho hạ tầng dev
   ```
   Dòng tiêu đề không quá 72 ký tự. Thân commit ghi lý do và `Ref: yeucau.md §mục`.
4. Dùng `git commit -F` từ file tạm UTF-8 để tránh lỗi mã hóa trên PowerShell.

## Quy tắc an toàn

- Không `git push --force` lên `main` hoặc `public` khi chưa có sự đồng ý rõ ràng.
- Không `git reset --hard`, `git clean -fd`, `git checkout --` lên thay đổi chưa rõ nguồn gốc.
- Không đổi URL remote mà không hỏi lại người dùng.
- Trước khi đẩy, xác nhận lại đúng remote và đúng nhánh. Nếu đích khác với thỏa thuận, dừng và hỏi.
- Không đẩy `.env` hoặc bí mật. Kiểm tra bằng `gitleaks` trước.

## Quyền truy cập đã biết

- `itdoanh/apexcrm`: tài khoản `itdoanh` có quyền ADMIN, repo đang rỗng.
- `apexfintech/crm`: tài khoản `itdoanh` chỉ có quyền READ. Phải được cấp quyền ghi (Write hoặc Maintain) trước khi đẩy. Ghi kết quả thật vào nhật ký.
