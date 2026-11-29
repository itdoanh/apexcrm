-- Chạy một lần khi PostgreSQL khởi tạo volume mới.
-- ltree: cây tổ chức 6 cấp (yeucau.md §2.2, docs/06 phân hệ 2)
-- pgcrypto: gen_random_uuid() và tiện ích mã hóa (docs/06 phần 1.2)
CREATE EXTENSION IF NOT EXISTS ltree;
CREATE EXTENSION IF NOT EXISTS pgcrypto;
