package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Quản lý cấp quyền theo tài khoản và gán quyền hàng loạt theo phạm vi.
//
// Yêu cầu người dùng: "Admin có thể bật tắt mọi chức năng chi tiết toàn cây
// hay từng acc. Ví dụ có thể tắt phần kinh doanh thì cả cấp đó hoặc cả cây
// hoặc những cấp được chọn hoặc những acc được chọn sẽ không thấy phần đó nữa".
//
// Ba phạm vi được phục vụ bởi một hàm `ApplyCapabilityScope`:
//
//   - TREE: áp dụng cho toàn bộ cây (ghi vào nút gốc).
//   - NODE: áp dụng cho một nút và nhánh con của nó.
//   - USERS: áp dụng cho một danh sách tài khoản được chọn.
//
// Tài khoản nào bị ảnh hưởng thì bản sao quyền của họ trên Valkey được cập
// nhật lại, để Gateway/BFF chặn API tức thì.

// ApplyCapabilityScopeInput là dữ liệu để gán hoặc thu quyền theo phạm vi.
type ApplyCapabilityScopeInput struct {
	// Scope là phạm vi: TREE, NODE hoặc USERS.
	Scope string
	// OrgNodeIDs là danh sách nút tổ chức được chọn.
	//
	// Dùng cho phạm vi NODE và TREE. Với TREE, chỉ cần nút gốc.
	OrgNodeIDs []int64
	// UserIDs là danh sách tài khoản được chọn. Dùng cho phạm vi USERS.
	UserIDs []string
	// Capability là mã quyền cần thay đổi.
	Capability string
	// Effect là "GRANT", "DENY" hoặc chuỗi rỗng (xoá cấu hình, đưa về
	// trạng thái kế thừa).
	Effect string
}

// ApplyCapabilityScopeResult là kết quả của thao tác gán quyền hàng loạt.
type ApplyCapabilityScopeResult struct {
	// Scope là phạm vi đã áp dụng.
	Scope string `json:"scope"`
	// Capability là mã quyền đã thay đổi.
	Capability string `json:"capability"`
	// Effect là tác động mới.
	Effect string `json:"effect"`
	// AffectedUserIDs là danh sách tài khoản bị ảnh hưởng.
	AffectedUserIDs []string `json:"affected_user_ids"`
	// AffectedCount là số tài khoản bị ảnh hưởng.
	AffectedCount int `json:"affected_count"`
}

// ApplyCapabilityScope gán hoặc thu quyền cho một phạm vi người dùng.
//
// Phạm vi:
//   - TREE: ghi vào nút gốc của cây, áp dụng cho toàn bộ cây.
//   - NODE: ghi vào từng nút được chọn, áp dụng cho nút đó và nhánh con.
//   - USERS: ghi vào từng tài khoản được chọn.
//
// Ràng buộc nghiệp vụ:
//   - Người thao tác phải có quyền quản trị ma trận quyền (`policy.manage`).
//   - Với phạm vi TREE: chỉ CEO hoặc HR được phép, vì thay đổi này ảnh
//     hưởng toàn bộ cây.
//   - Với phạm vi NODE: nút phải nằm trong phạm vi quản lý của người thao tác.
//   - Với phạm vi USERS: tài khoản phải thuộc cây của người thao tác và nằm
//     trong phạm vi quản lý.
//   - Không thể tự tắt quyền quản trị ma trận quyền của chính mình.
func (s *Service) ApplyCapabilityScope(ctx context.Context, actor domain.Actor, in ApplyCapabilityScopeInput) (ApplyCapabilityScopeResult, error) {
	if err := actor.Authorize(); err != nil {
		return ApplyCapabilityScopeResult{}, err
	}
	if !actor.CanManagePolicy() {
		return ApplyCapabilityScopeResult{}, fmt.Errorf(
			"cấp bậc %d không được quản trị ma trận quyền: %w", actor.Level, domain.ErrForbidden)
	}

	scope := strings.ToUpper(strings.TrimSpace(in.Scope))
	if !domain.IsValidScope(scope) {
		return ApplyCapabilityScopeResult{}, fmt.Errorf("phạm vi không hợp lệ: %w", domain.ErrInvalidInput)
	}

	capability := strings.TrimSpace(in.Capability)
	if capability == "" {
		return ApplyCapabilityScopeResult{}, fmt.Errorf("thiếu mã quyền: %w", domain.ErrInvalidInput)
	}
	if !domain.IsKnownCapability(capability) {
		return ApplyCapabilityScopeResult{}, fmt.Errorf("mã quyền không hợp lệ: %w", domain.ErrInvalidInput)
	}

	effect := strings.ToUpper(strings.TrimSpace(in.Effect))
	if effect != "" && !domain.IsValidCapabilityEffect(effect) {
		return ApplyCapabilityScopeResult{}, fmt.Errorf("tác động không hợp lệ: %w", domain.ErrInvalidInput)
	}

	// Chặn tự tắt quyền quản trị ma trận quyền của chính mình: nếu không,
	// người quản lý có thể tự khoá mình ra khỏi hệ thống.
	if capability == domain.CapabilityPolicyManage && effect == domain.CapabilityEffectDeny {
		return ApplyCapabilityScopeResult{}, fmt.Errorf(
			"không thể tự tắt quyền quản trị ma trận quyền của chính mình: %w", domain.ErrInvalidInput)
	}

	result := ApplyCapabilityScopeResult{
		Scope:           scope,
		Capability:      capability,
		Effect:          effect,
		AffectedUserIDs: []string{},
	}

	var affected []string
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		switch scope {
		case domain.ScopeTree:
			// Toàn cây: ghi vào nút gốc.
			//
			// Nút gốc là nơi quyền toàn cây được đặt, nên mọi tài khoản trong
			// cây đều kế thừa. Ghi ở đây cũng giữ nguyên cơ chế kế thừa
			// sẵn có của tầng nút.
			root, err := tx.GetNodeByPath(ctx, actor.TreeID, RootPath)
			if err != nil {
				return fmt.Errorf("đọc nút gốc cây: %w", err)
			}
			if !actor.CanSeeWholeTree() {
				return fmt.Errorf("chỉ CEO hoặc HR được đổi quyền toàn cây: %w", domain.ErrForbidden)
			}
			if err := setOrClearNodeCapability(ctx, tx, root.ID, capability, effect, actor.UserID); err != nil {
				return err
			}
			users, err := tx.ListUsersByCapabilityScope(ctx, actor.TreeID, "")
			if err != nil {
				return err
			}
			for _, u := range users {
				affected = append(affected, u.ID)
			}

		case domain.ScopeNode:
			if len(in.OrgNodeIDs) == 0 {
				return fmt.Errorf("chưa chọn nút tổ chức nào: %w", domain.ErrInvalidInput)
			}
			for _, nodeID := range in.OrgNodeIDs {
				node, err := s.nodeInScope(ctx, actor, nodeID)
				if err != nil {
					return err
				}
				if err := setOrClearNodeCapability(ctx, tx, node.ID, capability, effect, actor.UserID); err != nil {
					return err
				}
				users, err := tx.ListUsersByCapabilityScope(ctx, actor.TreeID, node.OrgPath)
				if err != nil {
					return err
				}
				for _, u := range users {
					affected = append(affected, u.ID)
				}
			}

		case domain.ScopeUsers:
			if len(in.UserIDs) == 0 {
				return fmt.Errorf("chưa chọn tài khoản nào: %w", domain.ErrInvalidInput)
			}
			for _, userID := range in.UserIDs {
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
				if effect == "" {
					if err := tx.ClearUserCapability(ctx, target.ID, capability); err != nil {
						return err
					}
				} else if _, err := tx.SetUserCapability(ctx, target.ID, capability, effect, actor.UserID, actor.UserID, ""); err != nil {
					return err
				}
				affected = append(affected, target.ID)
			}
		}

		affected = dedupeStrings(affected)
		result.AffectedUserIDs = affected
		result.AffectedCount = len(affected)

		if err := tx.InsertAudit(ctx, actor.UserID, "CAPABILITY_SCOPE_UPDATED", capability, map[string]any{
			"scope":          scope,
			"effect":         effect,
			"org_node_ids":   in.OrgNodeIDs,
			"user_ids":       in.UserIDs,
			"affected_count": len(affected),
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		return nil
	})
	if err != nil {
		return ApplyCapabilityScopeResult{}, err
	}

	// Cập nhật bản sao quyền trên Valkey, để Gateway/BFF chặn API tức thì
	// với những tài khoản vừa bị ảnh hưởng.
	s.syncCapabilities(ctx, result.AffectedUserIDs)

	return result, nil
}

// GetUserCapabilityView đọc trạng thái quyền của một tài khoản, đã giải quyết
// đủ ba tầng: toàn cây, nút tổ chức và tài khoản.
//
// Ràng buộc phạm vi:
//   - CEO (cấp 1) và HR thấy toàn bộ cây.
//   - Cấp quản lý khác chỉ thấy tài khoản trong nhánh của mình.
func (s *Service) GetUserCapabilityView(ctx context.Context, actor domain.Actor, userID string) (domain.UserCapabilityView, error) {
	if err := actor.Authorize(); err != nil {
		return domain.UserCapabilityView{}, err
	}
	if !actor.CanManagePolicy() {
		return domain.UserCapabilityView{}, fmt.Errorf(
			"cấp bậc %d không được xem cấp quyền tài khoản: %w", actor.Level, domain.ErrForbidden)
	}

	var view domain.UserCapabilityView
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		user, err := tx.GetUser(ctx, userID, false)
		if err != nil {
			return err
		}
		if user.TreeID != actor.TreeID {
			return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
		}
		if !actor.CanSeeWholeTree() && !isInSubtree(user.OrgPath, actor.OrgPath) {
			return fmt.Errorf("hồ sơ nằm ngoài phạm vi quyền: %w", domain.ErrForbidden)
		}

		effective, err := s.resolveCapabilities(ctx, tx, user)
		if err != nil {
			return err
		}
		direct, err := tx.ListUserCapabilities(ctx, userID)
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

// SetUserCapability bật, tắt hoặc xoá một quyền cho một tài khoản.
//
// `effect` nhận GRANT, DENY hoặc chuỗi rỗng (xoá bản ghi, đưa tài khoản về
// trạng thái kế thừa từ nút tổ chức).
//
// Ràng buộc nghiệp vụ:
//   - Người thao tác phải có quyền quản trị ma trận quyền.
//   - Hồ sơ phải nằm trong phạm vi quản lý của người thao tác.
//   - Không thể tự tắt quyền quản trị ma trận quyền của chính mình.
func (s *Service) SetUserCapability(ctx context.Context, actor domain.Actor, userID, capability, effect string) (domain.UserCapabilityView, error) {
	if err := actor.Authorize(); err != nil {
		return domain.UserCapabilityView{}, err
	}
	if !actor.CanManagePolicy() {
		return domain.UserCapabilityView{}, fmt.Errorf(
			"cấp bậc %d không được cấp quyền: %w", actor.Level, domain.ErrForbidden)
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

	if capability == domain.CapabilityPolicyManage && effect == domain.CapabilityEffectDeny && userID == actor.UserID {
		return domain.UserCapabilityView{}, fmt.Errorf(
			"không thể tự tắt quyền quản trị ma trận quyền của chính mình: %w", domain.ErrInvalidInput)
	}

	err := s.repo.WithTx(ctx, func(tx Tx) error {
		target, err := tx.GetUser(ctx, userID, false)
		if err != nil {
			return err
		}
		if target.TreeID != actor.TreeID {
			return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
		}
		if !actor.CanSeeWholeTree() && !isInSubtree(target.OrgPath, actor.OrgPath) {
			return fmt.Errorf("hồ sơ nằm ngoài phạm vi quyền: %w", domain.ErrForbidden)
		}

		if effect == "" {
			if err := tx.ClearUserCapability(ctx, target.ID, capability); err != nil {
				return err
			}
		} else if _, err := tx.SetUserCapability(ctx, target.ID, capability, effect, actor.UserID, actor.UserID, ""); err != nil {
			return err
		}

		if err := tx.InsertAudit(ctx, actor.UserID, "USER_CAPABILITY_UPDATED", target.ID, map[string]any{
			"capability": capability,
			"effect":     effect,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.UserCapabilityView{}, err
	}

	// Cập nhật bản sao quyền trên Valkey để Gateway/BFF chặn API tức thì.
	s.syncCapabilities(ctx, []string{userID})

	return s.GetUserCapabilityView(ctx, actor, userID)
}

// resolveCapabilities phân quyền cuối cùng của một hồ sơ nhân sự.
//
// Đọc ba tầng theo thứ tự ưu tiên: toàn cây (nút gốc), nút tổ chức (đường
// đi từ gốc xuống nút của người dùng) và tài khoản.
func (s *Service) resolveCapabilities(ctx context.Context, tx Tx, user domain.User) (domain.EffectiveCapability, error) {
	var treeGrants, nodeGrants, userGrants []domain.NodeCapabilityGrant

	if user.OrgNodeID != 0 && user.OrgPath != "" {
		// Tầng toàn cây: bản ghi của nút gốc (đường dẫn `t1`).
		root, err := tx.GetNodeByPath(ctx, user.TreeID, RootPath)
		if err == nil {
			rootRows, err := tx.ListNodeCapabilityRows(ctx, root.ID)
			if err != nil {
				return domain.EffectiveCapability{}, err
			}
			for _, g := range rootRows {
				treeGrants = append(treeGrants, domain.NodeCapabilityGrant{
					Capability:   g.Capability,
					Effect:       g.Effect,
					Inherited:    true,
					SourceNodeID: g.OrgNodeID,
				})
			}
		}

		// Tầng nút: bản ghi của các nút trên đường đi từ gốc tới nút của
		// người dùng. Bản ghi của nút gốc bị loại bỏ vì đã xử lý ở tầng
		// toàn cây.
		pathGrants, err := tx.ListNodeCapabilities(ctx, user.TreeID, user.OrgPath)
		if err != nil {
			return domain.EffectiveCapability{}, err
		}
		for _, g := range pathGrants {
			if root.ID != 0 && g.OrgNodeID == root.ID {
				continue
			}
			nodeGrants = append(nodeGrants, domain.NodeCapabilityGrant{
				Capability:   g.Capability,
				Effect:       g.Effect,
				Inherited:    true,
				SourceNodeID: g.OrgNodeID,
			})
		}
	}

	userRows, err := tx.ListUserCapabilities(ctx, user.ID)
	if err != nil {
		return domain.EffectiveCapability{}, err
	}
	for _, r := range userRows {
		userGrants = append(userGrants, domain.NodeCapabilityGrant{
			Capability:   r.Capability,
			Effect:       r.Effect,
			Inherited:    false,
			SourceNodeID: 0,
		})
	}

	return domain.ResolveEffectiveCapability(domain.CapabilityInput{
		Level:              user.Level,
		DepartmentFunction: user.DepartmentFunction,
		TreeGrants:         treeGrants,
		NodeGrants:         nodeGrants,
		UserGrants:         userGrants,
	}), nil
}

// setOrClearNodeCapability ghi hoặc xoá một quyền tại một nút tổ chức.
//
// Tác động rỗng nghĩa là XOÁ bản ghi, đưa nút về trạng thái "không tự quyết
// định": quyền sẽ kế thừa từ nút cha. Không xoá mà ghi effect rỗng sẽ vi
// phạm ràng buộc `CHECK (effect IN ('GRANT','DENY'))` của cơ sở dữ liệu.
//
// Hàm này dùng chung cho tầng TREE và tầng NODE, vì cả hai đều ghi vào
// cùng bảng `org_node_capabilities` (nút gốc chính là tầng toàn cây).
func setOrClearNodeCapability(
	ctx context.Context,
	tx Tx,
	nodeID int64,
	capability string,
	effect string,
	actorUserID string,
) error {
	if effect == "" {
		return tx.ClearNodeCapability(ctx, nodeID, capability)
	}
	_, err := tx.SetNodeCapability(ctx, nodeID, capability, effect, actorUserID, actorUserID, "")
	return err
}

// syncCapabilities cập nhật bản sao quyền của một danh sách tài khoản trên
// Valkey.
//
// Lỗi ghi chỉ được ghi nhận, không trả về: PostgreSQL là nguồn sự thật, và
// Gateway sẽ fail-open nếu không đọc được Valkey. Việc này không làm hỏng
// nghiệp vụ cấp quyền.
func (s *Service) syncCapabilities(ctx context.Context, userIDs []string) {
	if s.capabilityCache == nil || len(userIDs) == 0 {
		return
	}
	for _, userID := range userIDs {
		if err := s.syncOneCapability(ctx, userID); err != nil {
			s.logger.Warn("không ghi được bản sao quyền lên Valkey",
				"user_id", userID, "error", err)
		}
	}
}

// syncOneCapability tính và ghi bản sao quyền của một tài khoản.
func (s *Service) syncOneCapability(ctx context.Context, userID string) error {
	effective, err := s.EffectiveCapabilities(ctx, userID)
	if err != nil {
		return err
	}
	return s.capabilityCache.SetCapabilities(ctx, userID, effective.GrantedCapabilities())
}

// EffectiveCapabilities tính và trả về tập quyền hiệu lực của một người dùng.
//
// Đây là nguồn sự thật cho ba nơi dùng quyền:
//
//   - Manifest trả về cho giao diện (ẩn menu, chặn route).
//   - Bản sao trên Valkey mà Gateway/BFF đọc để chặn API.
//   - Claim `caps` trong access token, làm phương án dự phòng.
func (s *Service) EffectiveCapabilities(ctx context.Context, userID string) (domain.EffectiveCapability, error) {
	var effective domain.EffectiveCapability
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		user, err := tx.GetUser(ctx, userID, false)
		if err != nil {
			return err
		}
		if user.Status != domain.StatusActive {
			return fmt.Errorf("tài khoản không còn hoạt động: %w", domain.ErrForbidden)
		}
		effective, err = s.resolveCapabilities(ctx, tx, user)
		return err
	})
	if err != nil {
		return domain.EffectiveCapability{}, fmt.Errorf("tính quyền hiệu lực: %w", err)
	}
	return effective, nil
}

// syncCapabilityForUser ghi bản sao quyền của một tài khoản lên Valkey.
//
// Dùng lúc đăng nhập và làm mới phiên, để Gateway/BFF biết quyền hiệu lực
// ngay khi phiên bắt đầu.
func (s *Service) syncCapabilityForUser(ctx context.Context, userID string) {
	if s.capabilityCache == nil {
		return
	}
	if err := s.syncOneCapability(ctx, userID); err != nil {
		s.logger.Warn("không ghi được bản sao quyền lên Valkey",
			"user_id", userID, "error", err)
	}
}

// SyncCapabilityForUser ghi bản sao quyền của một tài khoản lên Valkey.
//
// Lỗi ghi chỉ được ghi nhận: PostgreSQL là nguồn sự thật, và Gateway sẽ
// fail-open nếu không đọc được Valkey.
func (s *Service) SyncCapabilityForUser(ctx context.Context, userID string) {
	s.syncCapabilityForUser(ctx, userID)
}

// dedupeStrings loại bỏ các chuỗi trùng lặp, giữ nguyên thứ tự.
func dedupeStrings(items []string) []string {
	seen := make(map[string]bool, len(items))
	ketQua := make([]string, 0, len(items))
	for _, s := range items {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		ketQua = append(ketQua, s)
	}
	return ketQua
}
