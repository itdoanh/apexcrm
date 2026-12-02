package domain

// Phân quyền ba tầng: toàn cây, theo nút tổ chức, theo tài khoản.
//
// Yêu cầu người dùng: "Admin có thể bật tắt mọi chức năng chi tiết toàn cây
// hay từng acc. Ví dụ có thể tắt phần kinh doanh thì cả cấp đó hoặc cả cây
// hoặc những cấp được chọn hoặc những acc được chọn sẽ không thấy phần đó nữa".
//
// Ba tầng này dùng CHUNG một bảng ghi (bảng `org_node_capabilities` cho nút,
// bảng `user_capabilities` cho tài khoản) và chung một cơ chế tác động
// GRANT/DENY.
//
// Thứ tự ưu tiên, từ cụ thể nhất đến rộng nhất:
//
//	TÀI KHOẢN  >  NÚT (gần nhất trên đường đi)  >  TOÀN CÂY  >  MẶC ĐỊNH THEO CẤP
//
// Nghĩa là:
//
//   - Tắt module ở toàn cây thì mọi người trong cây mất module đó.
//   - Bật lại module ở một nút con thì chỉ nhánh đó có module.
//   - Tắt module ở một tài khoản thì riêng tài khoản đó mất module,
//     không ảnh hưởng người khác cùng nút.
//
// Nguồn sự thật: bảng `org_node_capabilities` (migration 0011) cho tầng nút
// và toàn cây, bảng `user_capabilities` (migration 0013) cho tầng tài khoản.

// Phạm vi áp dụng của một thay đổi quyền.
const (
	// ScopeTree là phạm vi toàn cây: áp dụng cho mọi tài khoản trong cây.
	//
	// Toàn cây chính là nút gốc (đường dẫn ltree `t1`), nên tầng nút và tầng
	// toàn cây dùng chung bảng. Khác biệt chỉ nằm ở chỗ người quản lý được
	// phép ghi vào nút gốc hay không.
	ScopeTree = "TREE"
	// ScopeNode là phạm vi một nút tổ chức và toàn bộ nhánh con của nó.
	ScopeNode = "NODE"
	// ScopeUsers là phạm vi một danh sách tài khoản được chọn.
	ScopeUsers = "USERS"
)

// IsValidScope kiểm tra mã phạm vi có hợp lệ hay không.
func IsValidScope(scope string) bool {
	switch scope {
	case ScopeTree, ScopeNode, ScopeUsers:
		return true
	}
	return false
}

// UserCapability là một bản ghi cấp quyền gắn với một tài khoản.
//
// Đây là tầng đặc biệt biệt của hệ thống: quyền gán cho một người cụ thể
// thắng mọi quyền được cấp ở tầng nút hoặc tầng toàn cây.
type UserCapability struct {
	// UserID là tài khoản được cấp quyền.
	UserID string
	// Capability là mã quyền (hành động hoặc module).
	Capability string
	// Effect là GRANT hoặc DENY.
	Effect string
	// GrantedByUserID là người thao tác. Rỗng khi System Admin thao tác.
	GrantedByUserID string
}

// CapabilityLayer là một tầng quyền trong chuỗi phân quyền.
//
// Tầng có độ ưu tiên cao hơn thắng tầng có độ ưu tiên thấp hơn.
type CapabilityLayer struct {
	// Kind là loại tầng: "tree", "node" hoặc "user".
	Kind string
	// Scope là mã phạm vi của tầng.
	Scope string
	// Grants là các bản ghi quyền của tầng, sắp xếp từ rộng đến hẹp.
	Grants []NodeCapabilityGrant
}

// EffectiveCapability là kết quả phân quyền cuối cùng của một người dùng.
//
// Kết quả này là nguồn sự thật cho cả ba nơi dùng quyền:
//
//   - Manifest trả về cho giao diện (ẩn menu, chặn route).
//   - Bản sao trên Valkey mà Gateway/BFF đọc để chặn API.
//   - Các service nghiệp vụ kiểm tra khi xử lý yêu cầu.
type EffectiveCapability struct {
	// Capabilities là bản đồ quyền cuối cùng.
	Capabilities map[string]bool
	// Modules là bản đơn quyền module cuối cùng.
	Modules map[string]bool
	// Sources là nguồn quyết định của từng quyền: "user", "node", "tree"
	// hoặc "default". Dùng để giao diện giải thích quyền đến từ đâu.
	Sources map[string]string
}

// Can cho biết quyền có hiệu lực hay không.
func (e EffectiveCapability) Can(capability string) bool {
	return e.Capabilities[capability]
}

// CanModule cho biết module có đang mở hay không.
func (e EffectiveCapability) CanModule(module string) bool {
	return e.Modules[module]
}

// GrantedCapabilities trả về danh sách mã quyền đang có.
func (e EffectiveCapability) GrantedCapabilities() []string {
	ketQua := make([]string, 0, len(e.Capabilities))
	for _, code := range allCapabilities {
		if e.Capabilities[code] {
			ketQua = append(ketQua, code)
		}
	}
	return ketQua
}

// CapabilityInput là đầu vào để phân quyền một người dùng.
type CapabilityInput struct {
	// Level là cấp bậc của người dùng (1..6).
	Level int
	// DepartmentFunction là bộ phận của người dùng.
	DepartmentFunction string
	// TreeGrants là bản ghi quyền ở tầng toàn cây (nút gốc).
	TreeGrants []NodeCapabilityGrant
	// NodeGrants là bản ghi quyền ở tầng nút, sắp xếp từ gốc xuống nút
	// của người dùng (nút cha trước, nút đang xét sau).
	NodeGrants []NodeCapabilityGrant
	// UserGrants là bản ghi quyền ở tầng tài khoản.
	UserGrants []NodeCapabilityGrant
}

// ResolveEffectiveCapability phân quyền cuối cùng cho một người dùng.
//
// Quy trình:
//
//  1. Tính quyền mặc định theo cấp bậc và bộ phận.
//  2. Áp dụng tầng toàn cây (nút gốc).
//  3. Áp dụng tầng nút theo đường đi từ gốc xuống, nút gần nhất thắng.
//  4. Áp dụng tầng tài khoản — thắng tất cả.
//  5. Mở module theo quyền hành động, rồi tắt quyền hành động của module
//     đang đóng.
//
// Bước 5 là lớp phòng thủ cuối cùng: tắt module ở bất kỳ tầng nào cũng
// làm mất hiệu lực mọi quyền hành động thuộc module đó, kể cả khi quyền
// hành động được bật ở tầng khác.
func ResolveEffectiveCapability(in CapabilityInput) EffectiveCapability {
	caps := CapabilityFor(in.Level, in.DepartmentFunction)
	sources := make(map[string]string, len(caps))
	for code := range caps {
		sources[code] = "default"
	}

	// Áp dụng từng tầng. Tầng sau ghi đè tầng trước.
	applyLayer := func(kind string, grants []NodeCapabilityGrant) {
		for _, g := range grants {
			caps[g.Capability] = g.Effect == CapabilityEffectGrant
			sources[g.Capability] = kind
		}
	}

	applyLayer("tree", in.TreeGrants)
	applyLayer("node", in.NodeGrants)
	applyLayer("user", in.UserGrants)

	// Mở module theo quyền hành động đang có.
	ApplyModuleDefaults(caps)
	// Tắt quyền hành động của module đang đóng.
	ApplyModuleGates(caps)

	modules := make(map[string]bool, len(capabilityModules))
	for _, m := range capabilityModules {
		modules[m.Code] = caps[m.Code]
	}

	return EffectiveCapability{
		Capabilities: caps,
		Modules:      modules,
		Sources:      sources,
	}
}

// UserCapabilityView là trạng thái quyền của một tài khoản.
//
// Giao diện dùng cấu trúc này để hiển thị: quyền nào đang có, quyền nào bị
// chặn ở tầng tài khoản, và quyền nào đang kế thừa từ nút.
type UserCapabilityView struct {
	// UserID là tài khoản được xét.
	UserID string `json:"user_id"`
	// FullName là tên hiển thị của tài khoản.
	FullName string `json:"full_name"`
	// EmployeeCode là mã nhân viên.
	EmployeeCode string `json:"employee_code"`
	// OrgPath là vị trí trong cây tổ chức.
	OrgPath string `json:"org_path"`
	// Direct là các quyền gán trực tiếp cho tài khoản này.
	Direct []UserCapability `json:"direct"`
	// Effective là bản đồ quyền cuối cùng của tài khoản.
	Effective map[string]bool `json:"effective"`
	// Sources là nguồn quyết định của từng quyền.
	Sources map[string]string `json:"sources"`
	// Available là danh mục quyền mà người quản lý có thể bật.
	Available []string `json:"available"`
}

// EffectAt trả về tác động của một quyền ở tầng tài khoản.
//
// Rỗng nghĩa là tài khoản không tự quyết định quyền này: quyền đến từ nút
// hoặc từ quy tắc mặc định theo cấp bậc.
func (v UserCapabilityView) EffectAt(capability string) string {
	for _, c := range v.Direct {
		if c.Capability == capability {
			return c.Effect
		}
	}
	return ""
}
