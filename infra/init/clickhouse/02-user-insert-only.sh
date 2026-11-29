#!/bin/bash
# Tài khoản ghi Audit Log: chỉ có quyền INSERT và SELECT.
#
# Theo `docs/06` phân hệ 8: *"ClickHouse user chỉ có quyền INSERT + SELECT, KHÔNG có
# ALTER/DROP/UPDATE/DELETE (INSERT-ONLY)"*. Mục đích là chống chỉnh sửa dấu vết:
# kể cả Admin cũng không sửa được nhật ký đã ghi.
#
# Tài khoản này dùng cho consumer Rust (`apex-audit-rs`) nên chỉ cần INSERT vào
# bảng `audit_logs` và SELECT để đọc lại khi kiểm tra. Mọi quyền khác (tạo bảng,
# xoá partition, xem cấu hình) thuộc tài khoản quản trị `CLICKHOUSE_ADMIN_USER`.
#
# Mật khẩu lấy từ biến môi trường `CLICKHOUSE_AUDIT_WRITER_PASSWORD` để không
# phải sửa file trong repo. Biến này khai báo trong `infra/compose/docker-compose.yml`.
#
# Script này được entrypoint của ClickHouse nạp. Không dùng `set -e` vì entrypoint
# có thể nạp (source) script thay vì chạy, và `set -e` lúc đó sẽ làm hỏng luôn
# quá trình khởi động. Thay vào đó, lỗi được kiểm tra tường minh.

if [[ -z "${CLICKHOUSE_AUDIT_WRITER_PASSWORD:-}" ]]; then
    echo "thiếu biến môi trường CLICKHOUSE_AUDIT_WRITER_PASSWORD" >&2
    return 1 2>/dev/null || exit 1
fi

# Tên binary trong image chính thức là `clickhouse-client` (không phải `clickhouseclient`).
#
# Cú pháp GRANT của ClickHouse không có từ khoá `TABLE`: viết `GRANT INSERT ON
# <database>.<table>` sẽ báo lỗi cú pháp. Tên bảng phải kèm tên database.
clickhouse-client --multiquery --host 127.0.0.1 \
    -u "${CLICKHOUSE_USER}" --password "${CLICKHOUSE_PASSWORD}" <<EOT
CREATE USER IF NOT EXISTS apex_audit_writer
    IDENTIFIED BY '${CLICKHOUSE_AUDIT_WRITER_PASSWORD}';

-- INSERT vào bảng audit và SELECT để đọc lại. Không có quyền ALTER/UPDATE/DELETE.
GRANT INSERT ON audit.audit_logs TO apex_audit_writer;
GRANT SELECT ON audit.audit_logs TO apex_audit_writer;
EOT
