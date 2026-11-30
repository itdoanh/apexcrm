// Package domain chứa quy tắc định tuyến và tách cổng của Gateway/BFF.
//
// Gateway/BFF không chứa nghiệp vụ. Nó chỉ quyết định: request này đi tới
// service nào, và người gọi có được phép gọi cổng nào.
//
// Nguyên tắc Strict Identity Separation (`yeucau.md` §2.1) được thực hiện ở
// tầng edge: token của người dùng cổng Admin không được dùng để gọi endpoint
// dành riêng cho cổng Business và ngược lại. Quyền nghiệp vụ vẫn do service
// phía sau kiểm tra, vì BFF không biết cấu trúc cây tổ chức.
//
// Bảng định tuyến nằm cố định trong mã, không nạp từ biến môi trường. Lý do:
// đường dẫn nào thuộc service nào và thuộc cổng nào là quy tắc nghiệp vụ,
// cần được kiểm tra khi đọc mã và bằng test. Biến môi trường chỉ cung cấp địa
// chỉ `host:port` của từng service.
package domain

import (
	"errors"
	"strings"
)

// Cổng đăng nhập. Khớp với `services/iam/internal/domain/capability.go`.
const (
	// PortalCRM là Business CRM Portal.
	PortalCRM = "crm"
	// PortalAdmin là System Admin Portal.
	PortalAdmin = "admin"
)

// ErrNoUpstream báo không có service phía sau nào phục vụ đường dẫn này.
var ErrNoUpstream = errors.New("không có service phía sau phục vụ đường dẫn này")

// ErrPortalForbidden báo token của cổng này không được gọi endpoint của cổng khác.
var ErrPortalForbidden = errors.New("token của cổng này không được gọi endpoint của cổng khác")

// Upstream là một service phía sau.
type Upstream struct {
	// Name là tên gọi dùng trong nhật ký và số đo.
	Name string
	// Address là địa chỉ `host:port`.
	Address string
}

// Route là một quy tắc định tuyến của Gateway.
type Route struct {
	// Prefix là tiền tố đường dẫn.
	Prefix string
	// Upstream là service phục vụ tiền tố này.
	Upstream Upstream
	// Portal là cổng được phép gọi route này. Rỗng nghĩa là cả hai cổng.
	//
	// Ví dụ: `/api/v1/organizations` chỉ dành cho cổng Admin, còn
	// `/api/v1/leads` dùng chung cho cả hai cổng vì nhân viên nghiệp vụ cũng
	// cần xem data của mình.
	Portal string
	// RequireAuth yêu cầu Bearer token hợp lệ.
	//
	// Route không cần xác thực là route công khai, ví dụ đăng nhập Google và
	// webhook nạp lead. Mọi route còn lại đều bắt buộc xác thực.
	RequireAuth bool
}

// Router chọn upstream cho một đường dẫn.
type Router struct {
	routes []Route
}

// NewRouter tạo router từ danh sách route. Trả lỗi nếu danh sách rỗng.
func NewRouter(routes []Route) (*Router, error) {
	if len(routes) == 0 {
		return nil, errors.New("cần ít nhất một route")
	}
	return &Router{routes: routes}, nil
}

// Match trả về route khớp với đường dẫn.
//
// Khớp theo tiền tố trên ranh giới segment: `/api/v1/leads` khớp route
// `/api/v1/leads` và `/api/v1/leads/abc`, nhưng không khớp `/api/v1/leads-abc`.
// Nhờ vậy hai route cạnh tranh không bị nhập nhằng.
//
// Trả `ErrNoUpstream` nếu không route nào khớp.
func (r *Router) Match(path string) (Route, error) {
	for _, route := range r.routes {
		if hasPathPrefix(path, route.Prefix) {
			return route, nil
		}
	}
	return Route{}, ErrNoUpstream
}

// hasPathPrefix kiểm tra path có bắt đầu bằng prefix trên ranh giới segment.
func hasPathPrefix(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	if len(path) == len(prefix) {
		return true
	}
	// Ký tự ngay sau prefix phải là dấu gạch chéo để tránh khớp nhầm
	// `/api/v1/leads-abc` với `/api/v1/leads`.
	return path[len(prefix)] == '/'
}

// CheckPortal kiểm tra token của cổng `portal` có được gọi route này không.
//
// Route không giới hạn cổng thì mọi cổng đều được phép.
func (r Route) CheckPortal(portal string) error {
	if r.Portal == "" {
		return nil
	}
	if r.Portal != portal {
		return ErrPortalForbidden
	}
	return nil
}
