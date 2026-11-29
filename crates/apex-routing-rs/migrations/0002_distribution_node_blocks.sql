-- Nút tổ chức đang bị khóa nhận dữ liệu (Operations tạm khóa). Thay cho cột data_receive_blocked_at
-- trong docs/03 mục 3.1, vì bảng org_nodes của IAM không có cột này.
-- Sự tồn tại của dòng nghĩa là nút đang bị chặn. Xóa dòng để mở lại.

CREATE TABLE distribution_node_blocks (
    org_node_id BIGINT       PRIMARY KEY,
    blocked_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
