-- Migration 0004: người quản lý trực tiếp của nút tổ chức.
-- Khi lead được phân bổ tới một nút (ví dụ nhóm L5), người phụ trách lead là quản lý trực tiếp của nút đó.
-- Cột nullable: nút chưa gán quản lý thì phân bổ sẽ ghi nhận thiếu quản lý, không gán sai người.

ALTER TABLE org_nodes
    ADD COLUMN manager_user_id UUID NULL REFERENCES users(id);

CREATE INDEX idx_org_nodes_manager ON org_nodes (manager_user_id) WHERE manager_user_id IS NOT NULL;
