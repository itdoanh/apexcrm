package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Quản trị cây tổ chức cho System Admin.
//
// Yêu cầu của PO (phiên 37): System Admin phải "có phần setup tất cả mọi chức
// năng như tổng giám đốc nhưng còn cần phải đầy đủ, chi tiết, nhiều hơn. Admin
// cũng tùy chỉnh được mọi cây, thông số như của tổng giám đốc".
//
// Nguyên tắc thiết kế:
//   - System Admin nằm ngoài cây tổ chức (`yeucau.md` §2.1), nên không có
//     `tree_id` trong token. Vì vậy mọi endpoint quản trị cây đều nhận
//     `tree_id` trong đường dẫn: `/api/v1/admin/trees/{tree_id}/*`.
//   - Admin thao tác **trực tiếp** trên cây, không phải thông qua tài khoản
//     CEO. Hệ quả là mọi thao tác đều ghi nhật ký với `actor_admin_id` là tài
//     khoản quản trị thật, không giả làm CEO — nếu không thì nhật ký sẽ ghi sai
//     người thực hiện.
//   - Phạm vi dữ liệu vẫn giữ nguyên: Admin quản trị **cấu hình và tổ chức**,
//     không đọc dữ liệu khách hàng.

// AdminTreeActor dựng actor cấp 1 (CEO) của một cây, dùng làm ngữ cảnh cho
// các quy tắc nghiệp vụ đã viết cho cấp quản lý.
//
// Cấp 1 là cấp cao nhất trong cây nên có đầy đủ quyền: xem toàn cây, quản lý
// cây tổ chức, quản trị ma trận quyền, cấu hình phân bổ. Đây là cách tái dùng
// logic nghiệp vụ đã kiểm thử thay vì viết lại cho nhánh quản trị.
//
// `UserID` là mã tài khoản **Tổng Giám Đốc của cây đích**, không phải mã
// tài khoản quản trị. Lý do: một số bảng nghiệp vụ lưu "người đặt cấu hình"
// theo khoá ngoại tới bảng `users` (`distribution_policies.defined_by_user_id`),
// và System Admin nằm ngoài cây tổ chức nên không có mã hồ sơ ở đó.
// Việc quyền được quyết định bởi Admin vẫn được ghi nhật ký riêng ở
// `ADMIN_*_UPDATED` với `admin_id` là tài khoản quản trị thật.
func AdminTreeActor(treeID int64, ceoUserID string) domain.Actor {
	return domain.Actor{
		UserID:             ceoUserID,
		TreeID:             treeID,
		OrgPath:            RootPath,
		Level:              domain.MinLevel,
		DepartmentFunction: domain.DepartmentExecutive,
	}
}

// treeRootCEO đọc mã tài khoản Tổng Giám Đốc (nút gốc) của một cây.
//
// Tài khoản gốc được lấy theo điều kiện `level = 1` (cấp Tổng Giám Đốc),
// không theo đường dẫn `t1`: một cây chỉ có đúng một nút gốc, và điều kiện
// cấp bậc rõ nghĩa hơn khi dữ liệu được nhập tay.
func (s *Service) treeRootCEO(ctx context.Context, treeID int64) (domain.User, error) {
	var users []domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		users, e = tx.ListUsers(ctx, treeID, "", string(domain.StatusActive))
		return e
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("đọc nhân sự của cây: %w", err)
	}
	for _, u := range users {
		if u.Level == domain.MinLevel {
			return u, nil
		}
	}
	return domain.User{}, fmt.Errorf("cây chưa có tài khoản Tổng Giám Đốc: %w", domain.ErrNotFound)
}

// adminTreeActor dựng actor cấp 1 của cây, tự tra cứu CEO gốc.
//
// Trả về lỗi nếu cây chưa có CEO: mọi quy tắc nghiệp vụ dựa trên actor đều
// cần một tài khoản thật trong cây.
func (s *Service) adminTreeActor(ctx context.Context, treeID int64) (domain.Actor, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return domain.Actor{}, err
	}
	ceo, err := s.treeRootCEO(ctx, treeID)
	if err != nil {
		return domain.Actor{}, err
	}
	return AdminTreeActor(treeID, ceo.ID), nil
}

// requireTree bảo đảm cây tồn tại và trả về thông tin cây.
//
// Mọi thao tác quản trị cây đều bắt đầu bằng kiểm tra này: tránh thao tác lên
// cây không tồn tại và trả về lỗi rõ ràng cho giao diện.
func (s *Service) requireTree(ctx context.Context, treeID int64) (domain.Tree, error) {
	if treeID <= 0 {
		return domain.Tree{}, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	var tree domain.Tree
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		found, err := tx.GetTree(ctx, treeID)
		if err != nil {
			return err
		}
		tree = found
		return nil
	})
	if err != nil {
		return domain.Tree{}, fmt.Errorf("đọc cây tổ chức: %w", err)
	}
	return tree, nil
}

// AdminListTreeNodes đọc toàn bộ nút tổ chức của một cây.
//
// System Admin xem được cây của MỌI công ty, không bị giới hạn nhánh như CEO.
func (s *Service) AdminListTreeNodes(ctx context.Context, treeID int64) ([]domain.NodeWithHeadcount, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return nil, err
	}
	var nodes []domain.NodeWithHeadcount
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		nodes, e = tx.ListNodes(ctx, treeID, "")
		return e
	})
	if err != nil {
		return nil, fmt.Errorf("đọc nút tổ chức: %w", err)
	}
	return nodes, nil
}

// AdminListTreeUsers đọc danh sách nhân sự của một cây.
//
// `status` rỗng nghĩa là đọc mọi trạng thái.
func (s *Service) AdminListTreeUsers(ctx context.Context, treeID int64, status string) ([]domain.User, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return nil, err
	}
	var users []domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		users, e = tx.ListUsers(ctx, treeID, "", strings.TrimSpace(status))
		return e
	})
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách nhân sự: %w", err)
	}
	return users, nil
}

// AdminGetNodeCapabilityView đọc trạng thái quyền của một nút trong cây.
//
// Giống hệt cách CEO xem quyền của nút, nhưng không giới hạn nhánh: Admin xem
// được mọi nút của mọi cây.
func (s *Service) AdminGetNodeCapabilityView(ctx context.Context, treeID, nodeID int64) (NodeCapabilityView, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return NodeCapabilityView{}, err
	}

	var view NodeCapabilityView
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		node, err := tx.GetNode(ctx, nodeID)
		if err != nil {
			return err
		}
		if node.TreeID != treeID {
			return fmt.Errorf("nút thuộc cây khác: %w", domain.ErrForbidden)
		}
		pathGrants, err := tx.ListNodeCapabilities(ctx, treeID, node.OrgPath)
		if err != nil {
			return err
		}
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

// AdminSetNodeCapability bật, tắt hoặc xoá một quyền tại một nút của cây.
//
// `effect` nhận GRANT, DENY hoặc chuỗi rỗng (xoá bản ghi, đưa nút về trạng
// thái kế thừa từ nút cha).
//
// Khác với `SetNodeCapability` của cấp quản lý:
//   - Admin không bị giới hạn nhánh.
//   - `granted_by_user_id` để rỗng và `actor_admin_id` ghi tài khoản quản trị,
//     vì người cấp quyền là Admin chứ không phải một tài khoản nghiệp vụ.
//
// Ràng buộc nghiệp vụ giữ nguyên: không thể bật một quyền mà nút cha chưa có.
func (s *Service) AdminSetNodeCapability(
	ctx context.Context, adminID string, treeID, nodeID int64, capability, effect string,
) (NodeCapabilityView, error) {
	if strings.TrimSpace(adminID) == "" {
		return NodeCapabilityView{}, fmt.Errorf("thiếu tài khoản quản trị: %w", domain.ErrInvalidInput)
	}
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return NodeCapabilityView{}, err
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

	err := s.repo.WithTx(ctx, func(tx Tx) error {
		node, err := tx.GetNode(ctx, nodeID)
		if err != nil {
			return err
		}
		if node.TreeID != treeID {
			return fmt.Errorf("nút thuộc cây khác: %w", domain.ErrForbidden)
		}
		pathGrants, err := tx.ListNodeCapabilities(ctx, treeID, node.OrgPath)
		if err != nil {
			return err
		}
		parent := domain.ResolveNodeCapabilities(parentPathGrants(pathGrants, node.ID))

		// Nút gốc của cây không có cha nên được cấp quyền ở bất kỳ mức nào.
		hasParent := node.OrgPath != RootPath
		if effect == domain.CapabilityEffectGrant && hasParent && !parent.IsGranted(capability) {
			return fmt.Errorf("nút cha chưa có quyền %q: %w", capability, domain.ErrInvalidInput)
		}

		if effect == "" {
			if err := tx.ClearNodeCapability(ctx, nodeID, capability); err != nil {
				return err
			}
		} else if _, err := tx.SetNodeCapability(ctx, nodeID, capability, effect, "", "", adminID); err != nil {
			return err
		}
		return tx.InsertAudit(ctx, "", "ADMIN_NODE_CAPABILITY_UPDATED", fmt.Sprintf("%d", nodeID), map[string]any{
			"admin_id":   adminID,
			"tree_id":    treeID,
			"org_path":   node.OrgPath,
			"capability": capability,
			"effect":     effect,
		})
	})
	if err != nil {
		return NodeCapabilityView{}, fmt.Errorf("cấp quyền tại nút: %w", err)
	}
	return s.AdminGetNodeCapabilityView(ctx, treeID, nodeID)
}

// AdminGetUserCapabilityView đọc trạng thái quyền của một tài khoản trong cây.
func (s *Service) AdminGetUserCapabilityView(ctx context.Context, treeID int64, userID string) (domain.UserCapabilityView, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return domain.UserCapabilityView{}, err
	}

	var view domain.UserCapabilityView
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		user, err := tx.GetUser(ctx, userID, false)
		if err != nil {
			return err
		}
		if user.TreeID != treeID {
			return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
		}
		// Giải quyết quyền hiệu lực qua đủ ba tầng: toàn cây, nút tổ chức và
		// tài khoản. Admin cần thấy chính xác quyền đang có và nguồn của nó.
		effective, err := s.resolveCapabilities(ctx, tx, user)
		if err != nil {
			return err
		}
		direct, err := tx.ListUserCapabilities(ctx, user.ID)
		if err != nil {
			return err
		}
		view = domain.UserCapabilityView{
			UserID:       user.ID,
			FullName:     user.FullName,
			EmployeeCode: user.EmployeeCode,
			OrgPath:      user.OrgPath,
			Direct:       direct,
			Effective:    effective.Capabilities,
			Sources:      effective.Sources,
			Available:    domain.AllCapabilityCodes(),
		}
		return nil
	})
	if err != nil {
		return domain.UserCapabilityView{}, fmt.Errorf("đọc cấp quyền tài khoản: %w", err)
	}
	return view, nil
}

// AdminSetUserCapability bật, tắt hoặc xoá một quyền cho một tài khoản trong cây.
//
// Giống `AdminSetNodeCapability`: `actor_admin_id` ghi tài khoản quản trị thật.
func (s *Service) AdminSetUserCapability(
	ctx context.Context, adminID string, treeID int64, userID, capability, effect string,
) (domain.UserCapabilityView, error) {
	if strings.TrimSpace(adminID) == "" {
		return domain.UserCapabilityView{}, fmt.Errorf("thiếu tài khoản quản trị: %w", domain.ErrInvalidInput)
	}
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return domain.UserCapabilityView{}, err
	}

	capability = strings.TrimSpace(capability)
	if capability == "" {
		return domain.UserCapabilityView{}, fmt.Errorf("thiếu mã quyền: %w", domain.ErrInvalidInput)
	}
	if !domain.IsKnownCapability(capability) {
		return domain.UserCapabilityView{}, fmt.Errorf("mã quyền không hợp lệ: %w", domain.ErrInvalidInput)
	}
	effect = strings.ToUpper(strings.TrimSpace(effect))
	if effect != "" && !domain.IsValidCapabilityEffect(effect) {
		return domain.UserCapabilityView{}, fmt.Errorf("tác động không hợp lệ: %w", domain.ErrInvalidInput)
	}

	err := s.repo.WithTx(ctx, func(tx Tx) error {
		user, err := tx.GetUser(ctx, userID, false)
		if err != nil {
			return err
		}
		if user.TreeID != treeID {
			return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
		}
		if effect == "" {
			if err := tx.ClearUserCapability(ctx, user.ID, capability); err != nil {
				return err
			}
		} else if _, err := tx.SetUserCapability(ctx, user.ID, capability, effect, "", "", adminID); err != nil {
			return err
		}
		return tx.InsertAudit(ctx, "", "ADMIN_USER_CAPABILITY_UPDATED", user.ID, map[string]any{
			"admin_id":   adminID,
			"tree_id":    treeID,
			"capability": capability,
			"effect":     effect,
		})
	})
	if err != nil {
		return domain.UserCapabilityView{}, fmt.Errorf("cấp quyền tài khoản: %w", err)
	}
	return s.AdminGetUserCapabilityView(ctx, treeID, userID)
}

// AdminListDistributionPolicies đọc chính sách phân bổ data của một cây.
func (s *Service) AdminListDistributionPolicies(ctx context.Context, treeID int64) ([]domain.DistributionPolicy, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return nil, err
	}
	var policies []domain.DistributionPolicy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		policies, e = tx.ListDistributionPolicies(ctx, treeID, "")
		return e
	})
	if err != nil {
		return nil, fmt.Errorf("đọc chính sách phân bổ: %w", err)
	}
	return policies, nil
}

// AdminUpsertDistributionPolicy ghi chính sách phân bổ cho một cây.
//
// Dùng chung với cấp quản lý qua actor cấp 1, nên toàn bộ ràng buộc nghiệp vụ
// (nút phạm vi thuộc cây, nguồn thuộc cây, chính sách không xung đột) được giữ
// nguyên.
func (s *Service) AdminUpsertDistributionPolicy(
	ctx context.Context, adminID string, treeID int64, in UpsertDistributionPolicyInput,
) (domain.DistributionPolicy, error) {
	actor, err := s.adminTreeActor(ctx, treeID)
	if err != nil {
		return domain.DistributionPolicy{}, err
	}
	policy, err := s.UpsertDistributionPolicy(ctx, actor, in)
	if err != nil {
		return domain.DistributionPolicy{}, err
	}
	if err := s.RecordAdminAction(ctx, adminID, "ADMIN_DISTRIBUTION_POLICY_UPSERTED", fmt.Sprintf("%d", policy.ID), map[string]any{
		"tree_id": treeID,
		"policy":  policy,
	}); err != nil {
		return domain.DistributionPolicy{}, err
	}
	return policy, nil
}

// AdminDeleteDistributionPolicy xoá một chính sách phân bổ của cây.
func (s *Service) AdminDeleteDistributionPolicy(ctx context.Context, adminID string, treeID, policyID int64) error {
	actor, err := s.adminTreeActor(ctx, treeID)
	if err != nil {
		return err
	}
	if err := s.DeleteDistributionPolicy(ctx, actor, policyID); err != nil {
		return err
	}
	return s.RecordAdminAction(ctx, adminID, "ADMIN_DISTRIBUTION_POLICY_DELETED", fmt.Sprintf("%d", policyID), map[string]any{
		"tree_id": treeID,
	})
}

// AdminSetNodeFeatureFlag bật hoặc tắt một cờ tính năng của nút trong cây.
//
// Cờ tính năng là công cụ bật/tắt chức năng theo từng nhánh. Admin bật/tắt
// được ở mọi cây, giống hệt CEO của cây đó.
func (s *Service) AdminSetNodeFeatureFlag(
	ctx context.Context, adminID string, treeID, nodeID int64, key string, enabled bool,
) error {
	if strings.TrimSpace(adminID) == "" {
		return fmt.Errorf("thiếu tài khoản quản trị: %w", domain.ErrInvalidInput)
	}
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return err
	}
	if !domain.IsValidFeatureKey(key) {
		return fmt.Errorf("khoá cờ tính năng không hợp lệ: %w", domain.ErrInvalidInput)
	}

	// Cờ tính năng của nút được bật bởi CEO hoặc HR của cây đó. Với Admin,
	// thao tác ghi thẳng vào nút của cây đích, rồi ghi nhật ký riêng cho Admin.
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		node, err := tx.GetNode(ctx, nodeID)
		if err != nil {
			return err
		}
		if node.TreeID != treeID {
			return fmt.Errorf("nút thuộc cây khác: %w", domain.ErrForbidden)
		}
		if err := tx.SetNodeFeatureFlag(ctx, nodeID, key, true, enabled); err != nil {
			return err
		}
		return tx.InsertAudit(ctx, "", "ADMIN_NODE_FEATURE_FLAG_UPDATED", key, map[string]any{
			"admin_id":    adminID,
			"tree_id":     treeID,
			"org_node_id": nodeID,
			"org_path":    node.OrgPath,
			"enabled":     enabled,
		})
	})
	if err != nil {
		return fmt.Errorf("đổi cờ tính năng của nút: %w", err)
	}
	return nil
}

// AdminSetTreeBootstrap bật hoặc tắt chế độ khởi tạo của cây.
//
// Chế độ khởi tạo cho phép CEO tự tạo và tự duyệt nhân sự cấp dưới khi nhánh
// còn trống (`yeucau.md` §2.4.B). Admin bật/tắt được chế độ này cho bất kỳ cây
// nào — cần thiết khi một cây bị kẹt ở chế độ khởi tạo sau khi tạo nhầm.
func (s *Service) AdminSetTreeBootstrap(ctx context.Context, adminID string, treeID int64, on bool) error {
	if strings.TrimSpace(adminID) == "" {
		return fmt.Errorf("thiếu tài khoản quản trị: %w", domain.ErrInvalidInput)
	}
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return err
	}
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		if err := tx.SetTreeBootstrap(ctx, treeID, on); err != nil {
			return err
		}
		return tx.InsertAudit(ctx, "", "ADMIN_TREE_BOOTSTRAP_UPDATED", fmt.Sprintf("%d", treeID), map[string]any{
			"admin_id": adminID,
			"tree_id":  treeID,
			"enabled":  on,
		})
	})
	if err != nil {
		return fmt.Errorf("đổi chế độ khởi tạo của cây: %w", err)
	}
	return nil
}
