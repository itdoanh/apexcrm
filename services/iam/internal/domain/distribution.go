package domain

// Chính sách phân bổ data (`docs/03`, mục 2).
//
// Chính sách được lưu trong bảng `distribution_policies` của DB IAM, cùng cơ
// sở dữ liệu với cây tổ chức, vì động cơ phân bổ Rust đọc cả hai từ cùng một
// nơi.

// RoutingMode là thuật toán phân bổ tại một nút.
type RoutingMode string

const (
	// RoutingAutoRoundRobin chia đều vòng lặp giữa các nhánh con đủ điều kiện.
	RoutingAutoRoundRobin RoutingMode = "AUTO_ROUND_ROBIN"
	// RoutingAutoWeighted chia theo tỷ lệ bằng Smooth Weighted Round-Robin.
	RoutingAutoWeighted RoutingMode = "AUTO_WEIGHTED"
	// RoutingManual giữ data ở hộp chờ của cấp hiện tại để chia tay.
	RoutingManual RoutingMode = "MANUAL"
	// RoutingDirectPassthrough xuyên tầng, bỏ qua các cấp trung gian bị khóa.
	RoutingDirectPassthrough RoutingMode = "DIRECT_PASSTHROUGH"
)

// RoutingModes là danh sách chế độ hợp lệ, dùng để validate dữ liệu vào.
var RoutingModes = []RoutingMode{
	RoutingAutoRoundRobin,
	RoutingAutoWeighted,
	RoutingManual,
	RoutingDirectPassthrough,
}

// IsValidRoutingMode cho biết chế độ có nằm trong danh sách hợp lệ không.
func IsValidRoutingMode(mode RoutingMode) bool {
	for _, m := range RoutingModes {
		if m == mode {
			return true
		}
	}
	return false
}

// PolicyTarget là một nút đích kèm trọng số của nó.
//
// Trọng số gắn theo `node_id`, không theo thứ tự mảng, vì danh sách nút đích
// được sắp theo id còn cấu hình trọng số mang `node_id`. Gắn theo chỉ số sẽ
// gán sai nhánh khi một nút bị ẩn hoặc khóa.
type PolicyTarget struct {
	// NodeID là mã nút tổ chức đích.
	NodeID int64
	// Weight là trọng số, từ 1 đến 1000.
	Weight int
}

// MaxPolicyWeight là trọng số tối đa cho một nút đích.
const MaxPolicyWeight = 1000

// DistributionPolicy là một chính sách phân bổ của một nút phạm vi.
//
// Mỗi nút phạm vi có tối đa một chính sách cho mỗi nguồn, và một chính sách
// "mọi nguồn" (`SourceID` bằng 0). Chính sách gắn với nguồn cụ thể thắng
// chính sách chung.
type DistributionPolicy struct {
	// ID là mã chính sách.
	ID int64
	// TreeID là cây tổ chức sở hữu chính sách.
	TreeID int64
	// ScopeOrgNodeID là nút tổ chức mà chính sách áp dụng.
	ScopeOrgNodeID int64
	// ScopeOrgPath là bản sao cache của đường dẫn ltree của nút phạm vi.
	ScopeOrgPath string
	// SourceID là nguồn áp dụng. 0 nghĩa là áp dụng cho mọi nguồn.
	SourceID int64
	// DefinedByUserID là người đặt chính sách.
	DefinedByUserID string
	// DefinedByLevel là cấp bậc của người đặt chính sách.
	DefinedByLevel int
	// RoutingMode là thuật toán phân bổ.
	RoutingMode RoutingMode
	// TargetLevel là cấp bậc nhận data sau khi phân bổ (1..6).
	TargetLevel int
	// LockedLevels là các cấp bị cấp trên khóa, không được cấu hình.
	LockedLevels []int
	// AllowSubordinateAutoMode cho phép cấp đích tự bật chế độ tự động.
	AllowSubordinateAutoMode bool
	// IsActive cho biết chính sách còn hiệu lực.
	IsActive bool
	// Targets là danh sách nút đích kèm trọng số (chỉ dùng với AUTO_WEIGHTED).
	Targets []PolicyTarget
}

// IsLockedLevel cho biết cấp bật cho trước có bị khóa bởi chính sách này không.
func (p DistributionPolicy) IsLockedLevel(level int) bool {
	for _, l := range p.LockedLevels {
		if l == level {
			return true
		}
	}
	return false
}

// EffectivePolicy là chính sách đang hiệu lực cho người gọi, kèm quyền sửa.
//
// Kết quả này là kết quả duy nhất mà frontend dùng để quyết định hiển thị
// nút cấu hình hay chỉ hiển thị chế độ chỉ đọc.
type EffectivePolicy struct {
	// Policy là chính sách hiệu lực. Rỗng khi chưa có chính sách nào.
	Policy *DistributionPolicy
	// CanEdit cho biết người gọi có được sửa chính sách này hay không.
	CanEdit bool
	// LockedByAncestor cho biết chính sách bị cấp trên khóa cấp của người gọi.
	LockedByAncestor bool
	// LockedLevel là cấp bị khóa, chỉ có ý nghĩa khi LockedByAncestor là true.
	LockedLevel int
	// Reason giải thích vì sao không sửa được, dùng để hiển thị cho người dùng.
	Reason string
}
