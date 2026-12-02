package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Quản lý cấp quyền theo nút tổ chức.
//
// Yêu cầu người dùng: quyền phải được cấp tại từng cấp, ẩn đi khi chưa
// được cấp, kế thừa xuống khi cấp trên bật, và cấp trên được quyết định
// quyền của cấp dưới trong cây.

// NodeCapabilityView là trạng thái quyền của một nút, đã giải quyết kế thừa.
//
// Giao diện dùng cấu trúc này để hiển thị: quyền nào đang có, quyền nào bị
// chặn, quyền nào kế thừa từ nút cha.
type NodeCapabilityView struct {
	// OrgNodeID là nút được xét.
	OrgNodeID int64
	// OrgPath là đường dẫn của nút.
	OrgPath string
	// NodeName là tên nút.
	NodeName string
	// Effective là các quyền hiệu lực sau khi giải quyết kế thừa.
	Effective []domain.NodeCapabilityGrant
	// Direct là các quyền được gán TRỰC TIẾP tại nút này.
	Direct []domain.NodeCapability
	// Available là danh mục quyền mà người quản lý có thể bật.
	Available []string
}

// IsGranted cho biết quyền có hiệu lực tại nút hay không.
func (v NodeCapabilityView) IsGranted(capability string) bool {
	for _, g := range v.Effective {
		if g.Capability == capability {
			return g.Effect == domain.CapabilityEffectGrant
		}
	}
	return false
}

// EffectAt trả về tác động của một quyền tại nút.
//
// Rỗng nghĩa là nút không tự quyết định quyền này: quyền được kế thừa từ
// nút cha, hoặc chưa được cấp ở đâu cả.
func (v NodeCapabilityView) EffectAt(capability string) string {
	for _, g := range v.Effective {
		if g.Capability == capability {
			return g.Effect
		}
	}
	return ""
}

// GetNodeCapabilityView đọc trạng thái quyền của một nút, đã giải quyết kế thừa.
//
// Quyền xem phạm vi:
//   - CEO (cấp 1) và HR thấy toàn bộ cây.
//   - Cấp quản lý khác chỉ thấy nhánh của mình.
//
// Ràng buộc phạm vi nằm ở tầng SQL trong repository.
func (s *Service) GetNodeCapabilityView(ctx context.Context, actor domain.Actor, nodeID int64) (NodeCapabilityView, error) {
	if err := actor.Authorize(); err != nil {
		return NodeCapabilityView{}, err
	}
	if !actor.CanManageOrgTree() {
		return NodeCapabilityView{}, fmt.Errorf("cấp bậc %d không được xem cấp quyền: %w", actor.Level, domain.ErrForbidden)
	}

	node, err := s.nodeInScope(ctx, actor, nodeID)
	if err != nil {
		return NodeCapabilityView{}, err
	}

	var view NodeCapabilityView
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		// Bản ghi cấp quyền của các nút trên đường đi từ gốc tới nút này.
		pathGrants, err := tx.ListNodeCapabilities(ctx, actor.TreeID, node.OrgPath)
		if err != nil {
			return err
		}
		// Bản ghi gán trực tiếp tại nút này.
		direct, err := tx.ListNodeCapabilityRows(ctx, nodeID)
		if err != nil {
			return err
		}

		effective := domain.ResolveNodeCapabilities(pathGrants)
		view = NodeCapabilityView{
			OrgNodeID: node.ID,
			OrgPath:   node.OrgPath,
			NodeName:  node.NodeName,
			Effective: effective.Grants,
			Direct:    direct,
			Available: domain.AllCapabilityCodes(),
		}
		return nil
	})
	if err != nil {
		return NodeCapabilityView{}, fmt.Errorf("đọc cấp quyền của nút: %w", err)
	}
	return view, nil
}

// SetNodeCapability bật, tắt hoặc xoá một quyền tại một nút.
//
// `effect` nhận GRANT, DENY hoặc chuỗi rỗng (xoá bản ghi, đưa nút về trạng
// thái kế thừa từ nút cha).
//
// Ràng buộc nghiệp vụ:
//   - Người thao tác phải có quyền quản lý cây tổ chức và nằm trong phạm vi.
//   - Không thể bật một quyền mà nút cha chưa có: cấp quyền phải đi xuống
//     từ trên xuống, không thể tự "nâng" quyền cho cấp dưới.
//   - Không thể tự tắt quyền của chính mình nếu đó là quyền duy nhất còn
//     giữ được quyền quản lý cây — tránh tự khoá mình ra khỏi hệ thống.
func (s *Service) SetNodeCapability(ctx context.Context, actor domain.Actor, nodeID int64, capability, effect string) (NodeCapabilityView, error) {
	if err := actor.Authorize(); err != nil {
		return NodeCapabilityView{}, err
	}
	if !actor.CanManageOrgTree() {
		return NodeCapabilityView{}, fmt.Errorf("cấp bậc %d không được cấp quyền: %w", actor.Level, domain.ErrForbidden)
	}

	capability = strings.TrimSpace(capability)
	if capability == "" {
		return NodeCapabilityView{}, fmt.Errorf("thiếu mã quyền: %w", domain.ErrInvalidInput)
	}
	if !domain.IsKnownCapability(capability) {
		return NodeCapabilityView{}, fmt.Errorf("mã quyền không hợp lệ: %w", domain.ErrInvalidInput)
	}

	effect = strings.ToUpper(strings.TrimSpace(effect))
	if effect != "" && !domain.IsValidCapabilityEffect(effect) {
		return NodeCapabilityView{}, fmt.Errorf("tác động không hợp lệ: %w", domain.ErrInvalidInput)
	}

	node, err := s.nodeInScope(ctx, actor, nodeID)
	if err != nil {
		return NodeCapabilityView{}, err
	}

	err = s.repo.WithTx(ctx, func(tx Tx) error {
		pathGrants, err := tx.ListNodeCapabilities(ctx, actor.TreeID, node.OrgPath)
		if err != nil {
			return err
		}
		parent := domain.ResolveNodeCapabilities(parentPathGrants(pathGrants, node.ID))

		// Chỉ cấp quyền mà nút cha đang có.
		//
		// Không chặn việc TẮT quyền: cấp trên luôn có quyền tắt quyền của
		// cấp dưới, kể cả quyền mà cấp dưới đang được kế thừa.
		//
		// Nút gốc của cây không có cha, nên được cấp quyền ở bất kỳ mức nào.
		// Nếu không ngoại lệ này thì không ai cấp được quyền đầu tiên, và cả
		// cây sẽ không bao giờ có quyền nào.
		hasParent := node.OrgPath != RootPath
		if effect == domain.CapabilityEffectGrant && hasParent && !parent.IsGranted(capability) {
			return fmt.Errorf("nút cha chưa có quyền %q: %w", capability, domain.ErrInvalidInput)
		}

		if effect == "" {
			if err := tx.ClearNodeCapability(ctx, nodeID, capability); err != nil {
				return err
			}
			return nil
		}

		// Chặn tự tắt quyền quản lý cây tổ chức của chính mình.
		//
		// Nếu không chặn, người quản lý có thể tự khoá mình ra khỏi hệ
		// thống và không ai còn sửa lại được.
		if capability == domain.CapabilityOrgTreeManage && actor.OrgNodeID == nodeID {
			return fmt.Errorf("không thể tự tắt quyền quản lý cây tổ chức của chính mình: %w", domain.ErrInvalidInput)
		}

		if _, err := tx.SetNodeCapability(ctx, nodeID, capability, effect, actor.UserID, actor.UserID, ""); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return NodeCapabilityView{}, err
	}

	return s.GetNodeCapabilityView(ctx, actor, nodeID)
}

// nodeInScope đọc một nút và bảo đảm nút nằm trong phạm vi được phép của actor.
//
// CEO và HR được xem mọi nút của cây. Cấp quản lý khác chỉ được xem nút trong
// nhánh của mình — nếu không, họ có thể cấp quyền cho nhánh ngoài phạm vi.
func (s *Service) nodeInScope(ctx context.Context, actor domain.Actor, nodeID int64) (domain.NodeWithHeadcount, error) {
	var node domain.NodeWithHeadcount
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		nodes, err := tx.ListNodes(ctx, actor.TreeID, "")
		if err != nil {
			return err
		}
		for _, n := range nodes {
			if n.ID == nodeID {
				node = n
				return nil
			}
		}
		return domain.ErrNotFound
	})
	if err != nil {
		return domain.NodeWithHeadcount{}, fmt.Errorf("đọc nút tổ chức: %w", err)
	}

	if !actor.CanSeeWholeTree() && !isInSubtree(node.OrgPath, actor.OrgPath) {
		return domain.NodeWithHeadcount{}, fmt.Errorf("nút nằm ngoài phạm vi quyền: %w", domain.ErrForbidden)
	}
	return node, nil
}

// parentPathGrants lọc ra các bản ghi cấp quyền của các nút TỔ TIÊN.
//
// Bản ghi của chính nút đang xét bị loại bỏ, vì đó là nơi đang ghi quyền —
// không phải nơi thừa kế quyền.
func parentPathGrants(pathGrants []domain.NodeCapability, selfNodeID int64) []domain.NodeCapability {
	ketQua := make([]domain.NodeCapability, 0, len(pathGrants))
	for _, g := range pathGrants {
		if g.OrgNodeID == selfNodeID {
			continue
		}
		ketQua = append(ketQua, g)
	}
	return ketQua
}

// isInSubtree cho biết đường dẫn con có nằm trong nhánh cha hay không.
//
// So sánh theo tiền tố theo đoạn: "t1.d2" nằm trong "t1" nhưng "t1.d20"
// không nằm trong "t1.d2".
func isInSubtree(childPath, parentPath string) bool {
	if parentPath == "" {
		return false
	}
	return childPath == parentPath || strings.HasPrefix(childPath, parentPath+".")
}
