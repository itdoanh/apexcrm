package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Đọc trạng thái quyền theo phạm vi để giao diện hiển thị đúng.
//
// Giao diện cần biết quyền nào đang bật ở phạm vi đang chọn, để hiển thị
// công tắc bật/tắt mà không đoán. Phạm vi:
//
//   - TREE: trạng thái ghi tại nút gốc của cây.
//   - NODE: trạng thái ghi tại từng nút được chọn (không tính kế thừa).
//   - USERS: trạng thái ghi trực tiếp cho từng tài khoản được chọn.
//
// Quyền không có bản ghi trực tiếp ở phạm vi đó thì trả về rỗng: nghĩa là
// phạm vi này không tự quyết định quyền đó.

// ScopeCapabilityState là trạng thái của một quyền ở một phạm vi.
type ScopeCapabilityState struct {
	// Capability là mã quyền.
	Capability string `json:"capability"`
	// Effect là "GRANT", "DENY" hoặc rỗng (không có bản ghi trực tiếp).
	Effect string `json:"effect"`
}

// ScopeCapabilityView là trạng thái quyền của một phạm vi.
type ScopeCapabilityView struct {
	// Scope là phạm vi đã xét.
	Scope string `json:"scope"`
	// Entries là trạng thái từng quyền, kèm mã định danh phạm vi con
	// (node_id hoặc user_id) để giao diện biết áp dụng cho ai.
	Entries []ScopeCapabilityEntry `json:"entries"`
}

// ScopeCapabilityEntry là trạng thái quyền của một mục trong phạm vi.
type ScopeCapabilityEntry struct {
	// Scope là phạm vi con: "NODE" hoặc "USERS".
	Scope string `json:"scope"`
	// OrgNodeID là mã nút tổ chức. 0 khi phạm vi là USERS.
	OrgNodeID int64 `json:"org_node_id"`
	// UserID là mã tài khoản. Rỗng khi phạm vi là NODE.
	UserID string `json:"user_id"`
	// Label là tên hiển thị của mục phạm vi.
	Label string `json:"label"`
	// Capabilities là trạng thái các quyền gán trực tiếp tại mục này.
	Capabilities []ScopeCapabilityState `json:"capabilities"`
}

// GetScopeCapabilityView đọc trạng thái quyền gán trực tiếp của một phạm vi.
//
// Ràng buộc phạm vi giống `ApplyCapabilityScope`: người thao tác phải có quyền
// quản trị ma trận quyền, và các nút/tài khoản phải nằm trong phạm vi quản
// lý của họ.
func (s *Service) GetScopeCapabilityView(
	ctx context.Context,
	actor domain.Actor,
	scope string,
	orgNodeIDs []int64,
	userIDs []string,
) (ScopeCapabilityView, error) {
	if err := actor.Authorize(); err != nil {
		return ScopeCapabilityView{}, err
	}
	if !actor.CanManagePolicy() {
		return ScopeCapabilityView{}, fmt.Errorf(
			"cấp bậc %d không được xem cấu hình quyền: %w", actor.Level, domain.ErrForbidden)
	}

	scope = strings.ToUpper(strings.TrimSpace(scope))
	if !domain.IsValidScope(scope) {
		return ScopeCapabilityView{}, fmt.Errorf("phạm vi không hợp lệ: %w", domain.ErrInvalidInput)
	}

	view := ScopeCapabilityView{Scope: scope, Entries: []ScopeCapabilityEntry{}}

	err := s.repo.WithTx(ctx, func(tx Tx) error {
		switch scope {
		case domain.ScopeTree:
			root, err := tx.GetNodeByPath(ctx, actor.TreeID, RootPath)
			if err != nil {
				return fmt.Errorf("đọc nút gốc cây: %w", err)
			}
			if !actor.CanSeeWholeTree() {
				return fmt.Errorf("chỉ CEO hoặc HR được xem quyền toàn cây: %w", domain.ErrForbidden)
			}
			entry, err := s.scopeEntryForNode(ctx, tx, domain.NodeWithHeadcount{Node: root}, domain.ScopeTree)
			if err != nil {
				return err
			}
			view.Entries = append(view.Entries, entry)

		case domain.ScopeNode:
			if len(orgNodeIDs) == 0 {
				return fmt.Errorf("chưa chọn nút tổ chức nào: %w", domain.ErrInvalidInput)
			}
			for _, nodeID := range orgNodeIDs {
				node, err := s.nodeInScope(ctx, actor, nodeID)
				if err != nil {
					return err
				}
				entry, err := s.scopeEntryForNode(ctx, tx, node, domain.ScopeNode)
				if err != nil {
					return err
				}
				view.Entries = append(view.Entries, entry)
			}

		case domain.ScopeUsers:
			if len(userIDs) == 0 {
				return fmt.Errorf("chưa chọn tài khoản nào: %w", domain.ErrInvalidInput)
			}
			for _, userID := range userIDs {
				target, err := tx.GetUser(ctx, userID, false)
				if err != nil {
					return fmt.Errorf("đọc hồ sơ nhân sự: %w", err)
				}
				if target.TreeID != actor.TreeID {
					return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
				}
				if !actor.CanSeeWholeTree() && !isInSubtree(target.OrgPath, actor.OrgPath) {
					return fmt.Errorf("hồ sơ nằm ngoài phạm vi quyền: %w", domain.ErrForbidden)
				}
				rows, err := tx.ListUserCapabilities(ctx, target.ID)
				if err != nil {
					return err
				}
				entry := ScopeCapabilityEntry{
					Scope:        domain.ScopeUsers,
					UserID:       target.ID,
					Label:        target.FullName,
					Capabilities: make([]ScopeCapabilityState, 0, len(rows)),
				}
				for _, r := range rows {
					entry.Capabilities = append(entry.Capabilities, ScopeCapabilityState{
						Capability: r.Capability,
						Effect:     r.Effect,
					})
				}
				view.Entries = append(view.Entries, entry)
			}
		}
		return nil
	})
	if err != nil {
		return ScopeCapabilityView{}, fmt.Errorf("đọc cấu hình quyền theo phạm vi: %w", err)
	}
	return view, nil
}

// scopeEntryForNode dựng trạng thái quyền gán trực tiếp tại một nút.
func (s *Service) scopeEntryForNode(
	ctx context.Context,
	tx Tx,
	node domain.NodeWithHeadcount,
	scope string,
) (ScopeCapabilityEntry, error) {
	rows, err := tx.ListNodeCapabilityRows(ctx, node.ID)
	if err != nil {
		return ScopeCapabilityEntry{}, err
	}
	entry := ScopeCapabilityEntry{
		Scope:        scope,
		OrgNodeID:    node.ID,
		Label:        node.NodeName,
		Capabilities: make([]ScopeCapabilityState, 0, len(rows)),
	}
	for _, r := range rows {
		entry.Capabilities = append(entry.Capabilities, ScopeCapabilityState{
			Capability: r.Capability,
			Effect:     r.Effect,
		})
	}
	return entry, nil
}
