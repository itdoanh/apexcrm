package domain

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	// LevelStaff là cấp nhân viên (Level 6). Nhân viên chỉ thấy lead do chính mình sở hữu.
	LevelStaff = 6
	// levelMin là cấp cao nhất (CEO). Cấp 1 đến 5 là quản lý, thấy lead trong nhánh cây của mình.
	levelMin = 1
	// DepartmentHR là phòng Nhân sự, bị chặn hoàn toàn khỏi dữ liệu Lead.
	DepartmentHR = "HR"
	// TreeCatalogTemplateID là cây mẫu chứa bộ trạng thái và luật SLA mặc định.
	//
	// Từ migration 0015, mỗi cây tổ chức có bộ trạng thái và luật SLA riêng. Cây 0
	// là **bộ mẫu** của hệ thống: nơi lưu danh mục mặc định, và nơi sinh bản sao
	// cho mỗi cây mới. Nó không phải một công ty thật.
	TreeCatalogTemplateID int64 = 0
	// SystemUserID là mã người dùng hệ thống dùng cho thao tác tự động lúc khởi
	// động dịch vụ (chèn danh mục trạng thái và luật SLA mặc định).
	//
	// Người dùng hệ thống là ngoại lệ DUY NHẤT được phép trỏ tới cây mẫu. Mọi
	// tài khoản thật đều phải thuộc một cây tổ chức có `TreeID > 0`.
	SystemUserID = "00000000-0000-4000-8000-000000000001"
)

var (
	uuidPattern      = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	ltreePathPattern = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)
)

// IsUUID cho biết chuỗi có đúng định dạng UUID 8-4-4-4-12 hay không.
func IsUUID(s string) bool {
	return uuidPattern.MatchString(s)
}

// Actor là người gọi API, lấy từ claim của access token do IAM phát hành.
type Actor struct {
	UserID             string
	TreeID             int64
	OrgNodeID          int64
	OrgPath            string
	Level              int
	DepartmentFunction string
	// Email là email đăng nhập, lấy từ claim `email` của access token.
	//
	// Dùng để ghi nhật ký kiểm toán tầng 1: người đọc nhật ký cần thấy được
	// tài khoản đã gọi API mà không phải tra cứu bảng nhân sự.
	Email string
	// Capabilities là tập quyền hiệu lực của người gọi, lấy từ claim `caps`
	// của access token do IAM phát hành.
	//
	// Danh sách này đã được IAM lọc theo đủ ba tầng (toàn cây, nút tổ chức,
	// tài khoản) và đã áp dụng cơ chế khoá module. Service dùng nó để chặn
	// ở tầng service, không chỉ ở tầng edge.
	//
	// Rỗng nghĩa là token không mang claim `caps` (token cũ hoặc token do
	// dịch vụ khác phát hành). Khi đó service chỉ dựa vào quy tắc cấp bậc
	// và bộ phận trong `Authorize`, không chặn thêm.
	Capabilities map[string]bool
}

// IsSystemActor cho biết người gọi là người dùng hệ thống cho thao tác tự động.
//
// Người dùng hệ thống là ngoại lệ DUY NHẤT được phép dùng cây mẫu (cây 0).
// Mọi tài khoản thật đều phải thuộc một cây tổ chức có `TreeID > 0`.
func IsSystemActor(a Actor) bool {
	return a.UserID == SystemUserID
}

// Authorize kiểm tra người gọi có được phép dùng module Lead không.
// Phòng HR và cấp bậc ngoài 1 đến 6 bị từ chối.
//
// Ngoại lệ: người dùng hệ thống được phép trỏ tới cây mẫu (cây 0) vì các
// thao tác tự động lúc khởi động nhắm vào bộ danh mục mẫu, không nhắm vào một
// công ty cụ thể.
func (a Actor) Authorize() error {
	switch {
	case !IsUUID(a.UserID):
		return fmt.Errorf("mã người dùng không hợp lệ: %w", ErrForbidden)
	case a.TreeID < 0:
		return fmt.Errorf("người dùng không thuộc cây tổ chức nào: %w", ErrForbidden)
	case a.TreeID == TreeCatalogTemplateID && !IsSystemActor(a):
		return fmt.Errorf("người dùng không thuộc cây tổ chức nào: %w", ErrForbidden)
	case !ltreePathPattern.MatchString(a.OrgPath):
		return fmt.Errorf("nhánh tổ chức không hợp lệ: %w", ErrForbidden)
	case a.DepartmentFunction == DepartmentHR:
		return fmt.Errorf("phòng Nhân sự không được truy cập dữ liệu Lead: %w", ErrForbidden)
	case a.Level < levelMin || a.Level > LevelStaff:
		return fmt.Errorf("cấp bậc không được phép truy cập Lead: %w", ErrForbidden)
	}
	return nil
}

// IsStaff cho biết người gọi có phải nhân viên cấp 6 hay không.
func (a Actor) IsStaff() bool {
	return a.Level == LevelStaff
}

// CanAccess áp dụng BOLA guard. Nhân viên cấp 6 chỉ truy cập lead do mình sở hữu.
// Quản lý cấp 1 đến 5 truy cập lead có owner_org_path nằm trong nhánh của mình, cùng cây.
// Phải gọi Authorize trước.
func (a Actor) CanAccess(l Lead) bool {
	if l.TreeID != a.TreeID {
		return false
	}
	if a.IsStaff() {
		return l.OwnerUserID == a.UserID
	}
	return l.OwnerOrgPath == a.OrgPath || strings.HasPrefix(l.OwnerOrgPath, a.OrgPath+".")
}

// CanInspectAudit cho biết người gọi có quyền tra cứu nhật ký kiểm toán hay không.
//
// Theo `docs/07` §7.7 mục 2, Trình khám phá Nhật ký dành cho CEO, HR và bộ phận
// Vận hành. Quyền này độc lập với BOLA guard của lead: nhật ký là dữ liệu hệ
// thống, không phải dữ liệu thuộc một nhánh cây.
//
// Phải gọi Authorize trước.
func (a Actor) CanInspectAudit() bool {
	switch {
	case a.Level == levelMin:
		// CEO.
		return true
	case a.DepartmentFunction == DepartmentHR:
		return true
	case a.DepartmentFunction == DepartmentOperations:
		return true
	default:
		return false
	}
}

// DepartmentOperations là bộ phận Vận hành, được quyền tra cứu nhật ký kiểm toán.
const DepartmentOperations = "OPERATIONS"
