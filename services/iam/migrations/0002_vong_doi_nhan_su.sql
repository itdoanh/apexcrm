-- Vòng đời nghỉ việc và tái kích hoạt (Re-hire), theo docs/02-account-hierarchy-design.md mục 4.
-- Giữ nguyên user_id và employee_code khi tái kích hoạt; ghi thời điểm nghỉ việc và tái kích hoạt gần nhất.

ALTER TABLE users
    ADD COLUMN deactivated_at TIMESTAMPTZ,
    ADD COLUMN reactivated_at TIMESTAMPTZ;
