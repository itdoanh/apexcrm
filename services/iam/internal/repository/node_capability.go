package repository

import (
	"context"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// ListNodeCapabilities đọc các bản ghi cấp quyền của những nút trên đường đi
// từ nút gốc tới `nodePath`.
//
// `nodePath` là đường dẫn ltree của nút cần xét. Các bản ghi được đọc theo
// thứ tự từ gốc xuống để tầng service giải quyết kế thừa đúng thứ tự.
//
// Ràng buộc phạm vi nằm ở tầng SQL: chỉ đọc nút thuộc cùng cây với đường
// dẫn đã cho, nên không thể đọc cấp quyền của cây khác.
func (t *txStore) ListNodeCapabilities(ctx context.Context, treeID int64, nodePath string) ([]domain.NodeCapability, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT c.org_node_id, c.capability, c.effect,
		       COALESCE(c.granted_by_user_id::text, '')
		FROM org_node_capabilities c
		JOIN org_nodes n ON n.id = c.org_node_id
		WHERE n.tree_id = $1
		  AND n.org_path @> $2::text::ltree
		ORDER BY nlevel(n.org_path), c.capability`,
		treeID, nodePath)
	if err != nil {
		return nil, mapErr("đọc cấp quyền theo nút", err)
	}
	defer rows.Close()

	var ketQua []domain.NodeCapability
	for rows.Next() {
		var c domain.NodeCapability
		if err := rows.Scan(&c.OrgNodeID, &c.Capability, &c.Effect, &c.GrantedByUserID); err != nil {
			return nil, mapErr("đọc cấp quyền theo nút", err)
		}
		ketQua = append(ketQua, c)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("đọc cấp quyền theo nút", err)
	}
	return ketQua, nil
}

// ListNodeCapabilityRows đọc toàn bộ bản ghi cấp quyền của một nút, không
// tính kế thừa.
//
// Dùng cho màn hình cấu hình: hiển thị quyền nào được gán TRỰC TIẾP tại nút
// này, tách biệt với quyền kế thừa từ nút cha.
func (t *txStore) ListNodeCapabilityRows(ctx context.Context, nodeID int64) ([]domain.NodeCapability, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT org_node_id, capability, effect, COALESCE(granted_by_user_id::text, '')
		FROM org_node_capabilities
		WHERE org_node_id = $1
		ORDER BY capability`, nodeID)
	if err != nil {
		return nil, mapErr("đọc cấp quyền của nút", err)
	}
	defer rows.Close()

	var ketQua []domain.NodeCapability
	for rows.Next() {
		var c domain.NodeCapability
		if err := rows.Scan(&c.OrgNodeID, &c.Capability, &c.Effect, &c.GrantedByUserID); err != nil {
			return nil, mapErr("đọc cấp quyền của nút", err)
		}
		ketQua = append(ketQua, c)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("đọc cấp quyền của nút", err)
	}
	return ketQua, nil
}

// SetNodeCapability ghi tác động của một quyền tại một nút.
//
// Dùng `INSERT ... ON CONFLICT` để bật/tắt quyền không tạo bản ghi trùng.
// Ràng buộc UNIQUE là `(org_node_id, capability)`.
//
// `previousEffect` là tác động trước đó để ghi vào nhật ký kiểm toán.
// Trả về tác động mới sau khi ghi.
func (t *txStore) SetNodeCapability(ctx context.Context, nodeID int64, capability, effect, grantedByUserID, actorUserID, actorAdminID string) (string, error) {
	var previous *string
	if err := t.tx.QueryRow(ctx,
		`SELECT effect FROM org_node_capabilities
		 WHERE org_node_id = $1 AND capability = $2`, nodeID, capability,
	).Scan(&previous); err != nil {
		// Không có bản ghi trước đó là trường hợp bình thường (bật quyền mới).
		previous = nil
	}

	if _, err := t.tx.Exec(ctx, `
		INSERT INTO org_node_capabilities
			(org_node_id, capability, effect, granted_by_user_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (org_node_id, capability) DO UPDATE SET
			effect             = EXCLUDED.effect,
			granted_by_user_id = EXCLUDED.granted_by_user_id,
			updated_at         = NOW()`,
		nodeID, capability, effect, nullIfEmpty(grantedByUserID)); err != nil {
		return "", mapErr("ghi cấp quyền theo nút", err)
	}

	// Nhật ký thay đổi quyền.
	var prevValue any
	if previous != nil {
		prevValue = *previous
	}
	if _, err := t.tx.Exec(ctx, `
		INSERT INTO org_node_capability_audit
			(org_node_id, capability, effect, previous_effect, actor_user_id, actor_admin_id)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		nodeID, capability, effect, prevValue,
		nullIfEmpty(actorUserID), nullIfEmpty(actorAdminID)); err != nil {
		return "", mapErr("ghi nhật ký cấp quyền", err)
	}

	return effect, nil
}

// ClearNodeCapability xoá bản ghi cấp quyền của một quyền tại một nút.
//
// Xoá bản ghi (thay vì ghi DENY) nghĩa là nút trở về trạng thái "không tự
// quyết định": quyền sẽ kế thừa từ nút cha.
func (t *txStore) ClearNodeCapability(ctx context.Context, nodeID int64, capability string) error {
	tag, err := t.tx.Exec(ctx,
		`DELETE FROM org_node_capabilities WHERE org_node_id = $1 AND capability = $2`,
		nodeID, capability)
	if err != nil {
		return mapErr("xoá cấp quyền theo nút", err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}

	if _, err := t.tx.Exec(ctx, `
		INSERT INTO org_node_capability_audit
			(org_node_id, capability, effect, previous_effect, actor_user_id, actor_admin_id)
		VALUES ($1, $2, 'DENY', NULL, NULL, NULL)`,
		nodeID, capability); err != nil {
		return mapErr("ghi nhật ký cấp quyền", err)
	}
	return nil
}

// nullIfEmpty trả về nil cho chuỗi rỗng, để cột UUID nhận NULL thay vì chuỗi
// rỗng (Postgres không cast được chuỗi rỗng sang UUID).
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
