package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// PolicyEngine phân bổ data (`docs/03`, mục 2 và 4).
//
// Chính sách được cấu hình ở một nút tổ chức và áp dụng xuống các cấp dưới.
// Cấp trên có thể khóa cấp giữa (passthrough) bằng cách liệt kê cấp bị khóa
// trong `locked_levels`.

// SourceAll là giá trị `source_id` cho chính sách áp dụng cho mọi nguồn.
const SourceAll int64 = 0

// ListDistributionPolicies đọc các chính sách phân bổ trong phạm vi người gọi.
//
// Cấp quản lý (L1..L4) xem được chính sách trong nhánh của mình. CEO và HR
// xem toàn bộ cây.
func (s *Service) ListDistributionPolicies(ctx context.Context, actor domain.Actor) ([]domain.DistributionPolicy, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if !actor.CanManageOrgTree() {
		return nil, fmt.Errorf("cấp bậc %d không được xem chính sách phân bổ: %w", actor.Level, domain.ErrForbidden)
	}

	scopePath := ""
	if !actor.CanSeeWholeTree() {
		scopePath = actor.OrgPath
	}

	var policies []domain.DistributionPolicy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		raw, err := tx.ListDistributionPolicies(ctx, actor.TreeID, scopePath)
		if err != nil {
			return err
		}
		policies = raw
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc chính sách phân bổ: %w", err)
	}
	return policies, nil
}

// EffectivePolicy tính chính sách đang hiệu lực cho người gọi với một nguồn.
//
// Quy trình (theo `docs/03` mục 2.2):
//  1. Duyệt các nút tổ tiên từ gốc xuống nút hiện tại.
//  2. Với mỗi nút, tìm chính sách khớp nguồn; nếu không có thì tìm chính sách
//     "mọi nguồn".
//  3. Chính sách ở nút sâu hơn (gần người gọi hơn) được ưu tiên.
//  4. Nếu cấp của người gọi nằm trong `locked_levels` thì trả về
//     `LockedByAncestor`, người gọi chỉ được xem.
//
// `sourceID` bằng `SourceAll` nghĩa là xem chính sách chung.
func (s *Service) EffectivePolicy(ctx context.Context, actor domain.Actor, sourceID int64) (domain.EffectivePolicy, error) {
	if err := actor.Authorize(); err != nil {
		return domain.EffectivePolicy{}, err
	}
	if !actor.CanManageOrgTree() {
		return domain.EffectivePolicy{}, fmt.Errorf("cấp bậc %d không được xem cấu hình phân bổ: %w", actor.Level, domain.ErrForbidden)
	}

	var policies []domain.DistributionPolicy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		raw, err := tx.ListDistributionPolicies(ctx, actor.TreeID, "")
		if err != nil {
			return err
		}
		policies = raw
		return nil
	})
	if err != nil {
		return domain.EffectivePolicy{}, fmt.Errorf("đọc chính sách phân bổ: %w", err)
	}

	// Chỉ giữ các chính sách đang hoạt động và có nút phạm vi là tổ tiên của
	// người gọi (hoặc chính nút của người gọi).
	applicable := make([]domain.DistributionPolicy, 0, len(policies))
	for _, p := range policies {
		if !p.IsActive {
			continue
		}
		if !domain.IsAncestorPath(p.ScopeOrgPath, actor.OrgPath) {
			continue
		}
		applicable = append(applicable, p)
	}

	// Chọn chính sách hiệu lực: sâu nhất trước, trong cùng độ sâu thì chính
	// sách gắn nguồn cụ thể thắng chính sách chung.
	best := pickEffectivePolicy(applicable, sourceID)
	if best == nil {
		return domain.EffectivePolicy{
			Policy:  nil,
			CanEdit: actor.Level <= domain.MaxManagerLevel,
			Reason:  "Chưa có chính sách phân bổ nào cho nguồn này.",
		}, nil
	}

	result := domain.EffectivePolicy{Policy: best}

	if best.IsLockedLevel(actor.Level) {
		result.LockedByAncestor = true
		result.LockedLevel = actor.Level
		result.CanEdit = false
		result.Reason = fmt.Sprintf("Cấp L%d bị khóa bởi chính sách cấp trên.", actor.Level)
		return result, nil
	}

	// Cấp cao hơn (số nhỏ hơn) luôn có toàn quyền. Cấp thấp hơn chỉ được sửa
	// khi cấp đích cho phép tự cấu hình.
	if actor.Level < best.TargetLevel {
		result.CanEdit = true
		result.Reason = "Cấp của bạn cao hơn cấp đích nên có toàn quyền."
		return result, nil
	}
	if actor.Level == best.TargetLevel {
		result.CanEdit = true
		result.Reason = "Bạn đang cấu hình cho chính cấp đích của mình."
		return result, nil
	}

	// Cấp thấp hơn cấp đích: chỉ được sửa nếu cấp trên cho phép chế độ tự động.
	if best.AllowSubordinateAutoMode {
		result.CanEdit = true
		result.Reason = "Cấp trên cho phép cấp đích tự cấu hình."
		return result, nil
	}
	result.CanEdit = false
	result.Reason = fmt.Sprintf("Cấp L%d không đủ quyền cấu hình cho cấp L%d.", actor.Level, best.TargetLevel)
	return result, nil
}

// pickEffectivePolicy chọn chính sách hiệu lực trong danh sách đã lọc.
//
// Ưu tiên theo thứ tự:
//  1. Chính sách gắn nguồn cụ thể thắng chính sách "mọi nguồn".
//  2. Trong cùng nhóm nguồn, nút phạm vi sâu hơn (gần người gọi hơn) thắng.
//
// Độ sâu được so bằng số đoạn của đường dẫn ltree, không so chuỗi: so chuỗi
// ltree là lexicographic nên "t1.d2.b3" > "t1.d2.b10" sai nghĩa.
func pickEffectivePolicy(policies []domain.DistributionPolicy, sourceID int64) *domain.DistributionPolicy {
	var best *domain.DistributionPolicy
	bestDepth := -1
	bestSourceSpecific := false

	for i := range policies {
		p := policies[i]
		if p.SourceID != sourceID && p.SourceID != SourceAll {
			continue
		}
		sourceSpecific := p.SourceID == sourceID && sourceID != SourceAll
		depth := pathDepth(p.ScopeOrgPath)

		switch {
		case best == nil:
		case sourceSpecific && !bestSourceSpecific:
		case sourceSpecific == bestSourceSpecific && depth > bestDepth:
		default:
			continue
		}
		best = &p
		bestDepth = depth
		bestSourceSpecific = sourceSpecific
	}
	return best
}

// pathDepth trả số đoạn của đường dẫn ltree. `t1.d2` là 2.
func pathDepth(orgPath string) int {
	if orgPath == "" {
		return 0
	}
	return strings.Count(orgPath, ".") + 1
}

// UpsertDistributionPolicyInput là dữ liệu đầu vào khi lưu chính sách.
type UpsertDistributionPolicyInput struct {
	// ActorID là người thực hiện.
	ActorID string
	// ScopeOrgNodeID là nút phạm vi áp dụng.
	ScopeOrgNodeID int64
	// SourceID là nguồn áp dụng. 0 nghĩa là mọi nguồn.
	SourceID int64
	// RoutingMode là thuật toán phân bổ.
	RoutingMode domain.RoutingMode
	// TargetLevel là cấp nhận data sau khi phân bổ.
	TargetLevel int
	// LockedLevels là các cấp bị khóa.
	LockedLevels []int
	// AllowSubordinateAutoMode cho phép cấp đích tự bật chế độ tự động.
	AllowSubordinateAutoMode bool
	// IsActive cho biết chính sách còn hiệu lực.
	IsActive bool
	// Targets là danh sách nút đích kèm trọng số (dùng với AUTO_WEIGHTED).
	Targets []domain.PolicyTarget
}

// UpsertDistributionPolicy lưu chính sách phân bổ cho một nút và một nguồn.
//
// Trước khi ghi, hàm kiểm tra quyền theo chính sách đang hiệu lực của người
// gọi: nếu cấp của họ bị khóa bởi cấp trên thì từ chối.
func (s *Service) UpsertDistributionPolicy(ctx context.Context, actor domain.Actor, in UpsertDistributionPolicyInput) (domain.DistributionPolicy, error) {
	if err := actor.Authorize(); err != nil {
		return domain.DistributionPolicy{}, err
	}
	if actor.Level > domain.MaxManagerLevel {
		return domain.DistributionPolicy{}, fmt.Errorf("cấp bậc %d không được cấu hình phân bổ: %w", actor.Level, domain.ErrForbidden)
	}
	if !domain.IsValidRoutingMode(in.RoutingMode) {
		return domain.DistributionPolicy{}, fmt.Errorf("chế độ phân bổ không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if !domain.IsValidLevel(in.TargetLevel) {
		return domain.DistributionPolicy{}, fmt.Errorf("cấp đích không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if in.SourceID < 0 {
		return domain.DistributionPolicy{}, fmt.Errorf("mã nguồn không hợp lệ: %w", domain.ErrInvalidInput)
	}
	for _, level := range in.LockedLevels {
		if !domain.IsValidLevel(level) {
			return domain.DistributionPolicy{}, fmt.Errorf("cấp bị khóa không hợp lệ: %w", domain.ErrInvalidInput)
		}
	}
	// `locked_levels` là cột NOT NULL. Slice nil từ JSON sẽ thành NULL và làm
	// PostgreSQL từ chối, nên chuẩn hoá về slice rỗng trước khi ghi.
	if in.LockedLevels == nil {
		in.LockedLevels = []int{}
	}
	if in.RoutingMode == domain.RoutingAutoWeighted {
		if len(in.Targets) == 0 {
			return domain.DistributionPolicy{}, fmt.Errorf("chế độ theo tỷ lệ cần ít nhất một nút đích: %w", domain.ErrInvalidInput)
		}
		seen := make(map[int64]bool, len(in.Targets))
		for _, target := range in.Targets {
			if target.Weight < 1 || target.Weight > domain.MaxPolicyWeight {
				return domain.DistributionPolicy{}, fmt.Errorf("trọng số phải trong khoảng 1 đến %d: %w", domain.MaxPolicyWeight, domain.ErrInvalidInput)
			}
			if seen[target.NodeID] {
				return domain.DistributionPolicy{}, fmt.Errorf("nút đích bị lặp: %w", domain.ErrInvalidInput)
			}
			seen[target.NodeID] = true
		}
	}

	// Kiểm tra quyền theo chính sách hiệu lực.
	effective, err := s.EffectivePolicy(ctx, actor, in.SourceID)
	if err != nil {
		return domain.DistributionPolicy{}, err
	}
	if effective.Policy != nil && effective.LockedByAncestor {
		return domain.DistributionPolicy{}, fmt.Errorf(
			"phân bổ nguồn này đã bị khóa bởi cấp trên (L%d): %w",
			effective.LockedLevel, domain.ErrForbidden)
	}

	// Đọc thông tin nút phạm vi để lấy đường dẫn ltree và kiểm tra nằm trong
	// phạm vi của người gọi.
	var node domain.Node
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		found, err := tx.GetNode(ctx, in.ScopeOrgNodeID)
		if err != nil {
			return err
		}
		node = found
		return nil
	})
	if err != nil {
		return domain.DistributionPolicy{}, fmt.Errorf("đọc nút phạm vi: %w", err)
	}
	if node.TreeID != actor.TreeID {
		return domain.DistributionPolicy{}, fmt.Errorf("nút phạm vi không thuộc cây của bạn: %w", domain.ErrForbidden)
	}
	if !domain.IsAncestorPath(node.OrgPath, actor.OrgPath) {
		return domain.DistributionPolicy{}, fmt.Errorf("nút phạm vi không nằm trong nhánh của bạn: %w", domain.ErrForbidden)
	}

	var saved domain.DistributionPolicy
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		out, err := tx.UpsertDistributionPolicy(ctx, domain.DistributionPolicy{
			TreeID:                   actor.TreeID,
			ScopeOrgNodeID:           node.ID,
			ScopeOrgPath:             node.OrgPath,
			SourceID:                 in.SourceID,
			DefinedByUserID:          actor.UserID,
			DefinedByLevel:           actor.Level,
			RoutingMode:              in.RoutingMode,
			TargetLevel:              in.TargetLevel,
			LockedLevels:             in.LockedLevels,
			AllowSubordinateAutoMode: in.AllowSubordinateAutoMode,
			IsActive:                 in.IsActive,
			Targets:                  in.Targets,
		})
		if err != nil {
			return err
		}
		saved = out
		return nil
	})
	if err != nil {
		return domain.DistributionPolicy{}, fmt.Errorf("lưu chính sách phân bổ: %w", err)
	}
	return saved, nil
}

// DeleteDistributionPolicy xoá một chính sách.
func (s *Service) DeleteDistributionPolicy(ctx context.Context, actor domain.Actor, id int64) error {
	if err := actor.Authorize(); err != nil {
		return err
	}
	if actor.Level > domain.MaxManagerLevel {
		return fmt.Errorf("cấp bậc %d không được cấu hình phân bổ: %w", actor.Level, domain.ErrForbidden)
	}

	var policy domain.DistributionPolicy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		found, err := tx.GetDistributionPolicy(ctx, id)
		if err != nil {
			return err
		}
		policy = found
		return nil
	})
	if err != nil {
		return fmt.Errorf("đọc chính sách phân bổ: %w", err)
	}
	if policy.TreeID != actor.TreeID {
		return fmt.Errorf("chính sách không thuộc cây của bạn: %w", domain.ErrForbidden)
	}
	if !domain.IsAncestorPath(policy.ScopeOrgPath, actor.OrgPath) {
		return fmt.Errorf("chính sách không nằm trong nhánh của bạn: %w", domain.ErrForbidden)
	}

	err = s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.DeleteDistributionPolicy(ctx, id)
	})
	if err != nil {
		return fmt.Errorf("xoá chính sách phân bổ: %w", err)
	}
	return nil
}
