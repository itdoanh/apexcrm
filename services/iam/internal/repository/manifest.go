package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// SystemFeatureFlags đọc toàn bộ cờ tính năng cấp hệ thống.
func (t *txStore) SystemFeatureFlags(ctx context.Context) (map[string]bool, error) {
	rows, err := t.tx.Query(ctx, `SELECT feature_key, is_enabled FROM system_feature_flags`)
	if err != nil {
		return nil, mapErr("đọc cờ tính năng hệ thống", err)
	}
	defer rows.Close()

	flags := make(map[string]bool)
	for rows.Next() {
		var key string
		var enabled bool
		if err := rows.Scan(&key, &enabled); err != nil {
			return nil, mapErr("quét cờ tính năng hệ thống", err)
		}
		flags[key] = enabled
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt cờ tính năng hệ thống", err)
	}
	return flags, nil
}

// NodeFeatureFlags đọc cờ tính năng của một nút tổ chức.
func (t *txStore) NodeFeatureFlags(ctx context.Context, nodeID int64) (map[string]domain.NodeFeatureFlag, error) {
	rows, err := t.tx.Query(ctx,
		`SELECT feature_key, enabled_by_admin, enabled_by_manager, config_json
		 FROM org_node_feature_flags WHERE org_node_id = $1`, nodeID)
	if err != nil {
		return nil, mapErr("đọc cờ tính năng của nút", err)
	}
	defer rows.Close()

	flags := make(map[string]domain.NodeFeatureFlag)
	for rows.Next() {
		var f domain.NodeFeatureFlag
		var raw []byte
		if err := rows.Scan(&f.FeatureKey, &f.EnabledByAdmin, &f.EnabledByManager, &raw); err != nil {
			return nil, mapErr("quét cờ tính năng của nút", err)
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &f.Config); err != nil {
				return nil, fmt.Errorf("giải mã cấu hình cờ tính năng %s: %w", f.FeatureKey, err)
			}
		}
		if f.Config == nil {
			f.Config = map[string]any{}
		}
		flags[f.FeatureKey] = f
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt cờ tính năng của nút", err)
	}
	return flags, nil
}

// SetNodeFeatureFlag bật hoặc tắt một cờ tính năng của nút tổ chức.
//
// byAdmin = true là thao tác của System Admin, byAdmin = false là thao tác của
// cấp quản lý tương ứng. Hai quyền độc lập: cả hai phải bật thì cờ mới mở.
func (t *txStore) SetNodeFeatureFlag(ctx context.Context, nodeID int64, key string, byAdmin, enabled bool) error {
	column := "enabled_by_manager"
	if byAdmin {
		column = "enabled_by_admin"
	}
	query := fmt.Sprintf(
		`INSERT INTO org_node_feature_flags (org_node_id, feature_key, %s)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (org_node_id, feature_key)
		 DO UPDATE SET %s = EXCLUDED.%s, updated_at = NOW()`, column, column, column)
	if _, err := t.tx.Exec(ctx, query, nodeID, key, enabled); err != nil {
		return mapErr("lưu cờ tính năng của nút", err)
	}
	return nil
}

// SetSystemFeatureFlag bật hoặc tắt một cờ tính năng cấp hệ thống.
func (t *txStore) SetSystemFeatureFlag(ctx context.Context, key string, enabled bool, adminID string) error {
	var admin *string
	if adminID != "" {
		admin = &adminID
	}
	_, err := t.tx.Exec(ctx,
		`INSERT INTO system_feature_flags (feature_key, is_enabled, updated_by_admin_id)
		 VALUES ($1, $2, $3::uuid)
		 ON CONFLICT (feature_key)
		 DO UPDATE SET is_enabled = EXCLUDED.is_enabled,
		               updated_by_admin_id = EXCLUDED.updated_by_admin_id,
		               updated_at = NOW()`,
		key, enabled, admin)
	return mapErr("lưu cờ tính năng hệ thống", err)
}

// LookupDirectoryEntry tra cứu nhân sự theo mã nhân viên.
//
// Chỉ trả thông tin công khai trong tổ chức: mã nhân viên, họ tên, chức danh
// và tên nút tổ chức. Không trả SĐT, email hay google_sub.
func (t *txStore) LookupDirectoryEntry(ctx context.Context, employeeCode string) (domain.DirectoryEntry, error) {
	var e domain.DirectoryEntry
	err := t.tx.QueryRow(ctx,
		`SELECT u.id::text, u.employee_code, u.full_name,
		        COALESCE(n.node_name, ''), COALESCE(u.level_code, '')
		 FROM users u
		 LEFT JOIN org_nodes n ON n.id = u.org_node_id
		 WHERE u.employee_code = $1 AND u.status = 'ACTIVE'`,
		employeeCode,
	).Scan(&e.UserID, &e.EmployeeCode, &e.FullName, &e.OrgNodeName, &e.Title)
	if err != nil {
		return e, mapErr("tra cứu danh bạ", err)
	}
	return e, nil
}

// Đảm bảo txStore hiện thực đầy đủ các cổng mới.
var _ service.Tx = (*txStore)(nil)
