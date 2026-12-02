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

// ErrAdminForbidden báo token không thuộc tài khoản System Admin.
//
// Tài khoản System Admin nằm ngoài cây tổ chức (`yeucau.md` §2.1). Token của
// tài khoản nghiệp vụ không được gọi route quản trị hệ thống.
var ErrAdminForbidden = errors.New("token không thuộc tài khoản System Admin")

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
	// Methods là danh sách HTTP method được phép gọi route này.
	//
	// Rỗng nghĩa là mọi method đều được phép. Dùng khi cùng một tiền tố
	// phục vụ hai nhóm quyền khác nhau: đọc thì cả hai cổng dùng được, ghi
	// thì chỉ cổng Admin (ví dụ `/api/v1/distribution/policies`: GET để nhân
	// viên CRM xem chính sách đang áp dụng, POST/DELETE để quản trị hệ
	// thống cấu hình).
	Methods []string
	// RequireAuth yêu cầu Bearer token hợp lệ.
	//
	// Route không cần xác thực là route công khai, ví dụ đăng nhập Google và
	// webhook nạp lead. Mọi route còn lại đều bắt buộc xác thực.
	RequireAuth bool
	// RequireAdmin yêu cầu token của tài khoản System Admin.
	//
	// Route quản trị hệ thống chỉ nhận token có issuer `apex-admin-system`.
	// Token của tài khoản nghiệp vụ bị từ chối, kể cả khi token đó hợp lệ
	// và thuộc cổng Admin.
	//
	// Lý do tách riêng: tài khoản System Admin nằm ngoài cây tổ chức
	// (`yeucau.md` §2.1), nên nó không có quyền nghiệp vụ nào cả. Nếu cho
	// token nghiệp vụ gọi route quản trị, ranh giới giữa hai cổng sẽ mờ.
	RequireAdmin bool
	// TokenInSubprotocol cho biết route này nhận token trong header
	// `Sec-WebSocket-Protocol` thay vì header `Authorization`.
	//
	// Lý do: trình duyệt không cho gửi header tùy biện trong yêu cầu
	// WebSocket (RFC 6455 chỉ cho phép một số header định sẵn). Kênh thông
	// báo thời gian thực vì vậy phải truyền token qua header được phép.
	//
	// Vì sao KHÔNG truyền token trong query string `?token=`:
	//
	// Query string nằm trong dòng yêu cầu, và dòng yêu cầu bị ghi vào log
	// của mọi tầng trung gian, kể cả `error_log` của Nginx (khi upstream
	// lỗi, Nginx ghi nguyên văn `$request`). `access_log off` không chặn
	// được `error_log`. Token nằm trong query string nên sẽ bị lưu trên đĩa
	// và có thể bị đọc lại bởi người có quyền đọc log.
	//
	// Header `Sec-WebSocket-Protocol` không nằm trong dòng yêu cầu, nên
	// không bị ghi vào log mặc định. Đổi lại, server phải trả lại đúng giá
	// trị header này trong phản hồi 101, nếu không trình duyệt sẽ hủy kết
	// nối (RFC 6455 §4.1).
	//
	// Khi cờ này bật, Gateway đọc token từ header đó và chuyển tiếp nguyên
	// vẹn header xuống service phía sau, để service đó tự xác minh.
	TokenInSubprotocol bool
	// RequiredCapabilities là danh sách quyền cần có để gọi route này.
	//
	// Rỗng nghĩa là route không yêu cầu quyền nghiệp vụ nào. Route quản
	// trị hệ thống (RequireAdmin) không dùng trường này: tài khoản System
	// Admin nằm ngoài cây tổ chức nên không có quyền nghiệp vụ.
	//
	// Quyền module cũng được kiểm tra kèm: nếu quyền yêu cầu thuộc module
	// đang bị tắt thì route bị chặn. Nhờ vậy tắt module luôn có hiệu lực
	// trọn vẹn ở tầng edge, không chỉ ẩn menu ở giao diện.
	RequiredCapabilities []string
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
// Route giới hạn theo method chỉ khớp khi method của request nằm trong
// danh sách cho phép. Nhờ vậy cùng một tiền tố có thể phục vụ cả đọc (mọi
// cổng) lẫn ghi (chỉ cổng Admin) mà không cần route trùng tiền tố.
//
// Khi nhiều route khớp cùng một đường dẫn, route có tiền tố DÀI NHẤT được
// chọn. Đây là điều kiện cần thiết vì các route con của `/api/v1/users`
// (ví dụ `/api/v1/users/{id}/capabilities`) phải được ưu tiên hơn route mẹ.
//
// Trả `ErrNoUpstream` nếu không route nào khớp.
func (r *Router) Match(path string, method string) (Route, error) {
	var best Route
	bestLen := -1
	for _, route := range r.routes {
		if !route.Matches(path) {
			continue
		}
		if !route.AllowsMethod(method) {
			continue
		}
		if len(route.Prefix) > bestLen {
			best = route
			bestLen = len(route.Prefix)
		}
	}
	if bestLen < 0 {
		return Route{}, ErrNoUpstream
	}
	return best, nil
}

// hasPathPrefix kiểm tra path có bắt đầu bằng prefix trên ranh giới segment.
//
// Tiền tố kết thúc bằng `/` được hiểu là "mọi đường dẫn con": ví dụ
// `/api/v1/users/` khớp `/api/v1/users/abc/capabilities`. Tiền tố không kết
// thúc bằng `/` chỉ khớp khi ký tự ngay sau nó là `/` hoặc hết chuỗi, để
// tránh nhập nhằng giữa `/api/v1/leads` và `/api/v1/leads-abc`.
func hasPathPrefix(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	if len(path) == len(prefix) {
		return true
	}
	if strings.HasSuffix(prefix, "/") {
		return true
	}
	// Ký tự ngay sau prefix phải là dấu gạch chéo để tránh khớp nhầm
	// `/api/v1/leads-abc` với `/api/v1/leads`.
	return path[len(prefix)] == '/'
}

// hasPathPattern khớp path với một prefix có chứa thẻ `{...}`.
//
// Route của Gateway viết theo kiểu `POST /api/v1/users/{id}/activate` nghĩa
// là một segment bất kỳ tại vị trí đó. Khớp theo chuỗi thuần không được vì
// `{id}` không phải là chữ literal.
//
// Mỗi thẻ `{...}` khớp đúng MỘT segment (không rỗng, không chứa `/`), và
// phần còn lại của prefix phải khớp literal.
func hasPathPattern(path, pattern string) bool {
	parts := strings.Split(pattern, "/")
	segs := strings.Split(path, "/")
	if len(parts) != len(segs) {
		return false
	}
	for i, p := range parts {
		if strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}") {
			if segs[i] == "" {
				return false
			}
			continue
		}
		if p != segs[i] {
			return false
		}
	}
	return true
}

// Matches cho biết route này có phục vụ đường dẫn này hay không.
//
// Route có thẻ `{...}` trong tiền tố được khớp theo mẫu: mỗi thẻ khớp đúng
// MỘT segment. Route không có thẻ thì khớp theo tiền tố trên ranh giới
// segment.
func (r Route) Matches(path string) bool {
	if strings.Contains(r.Prefix, "{") {
		return hasPathPattern(path, r.Prefix)
	}
	return hasPathPrefix(path, r.Prefix)
}

// AllowsMethod cho biết route có phục vụ HTTP method này hay không.
//
// Route không giới hạn method thì phục vụ mọi method.
func (r Route) AllowsMethod(method string) bool {
	if len(r.Methods) == 0 {
		return true
	}
	for _, m := range r.Methods {
		if m == method {
			return true
		}
	}
	return false
}

// CheckPortal kiểm tra token của cổng `portal` có được gọi route này không.
//
// Route không giới hạn cổng thì mọi cổng đều được phép.
//
// Token System Admin có `portal` rỗng, vì nó nằm ngoài cây tổ chức nên không
// thuộc cổng nào. Vì vậy route nghiệp vụ (dùng chung cho mọi cổng) phải từ
// chối token quản trị: System Admin không có quyền nghiệp vụ nào cả
// (`yeucau.md` §2.1).
func (r Route) CheckPortal(portal string) error {
	if r.Portal == "" {
		return nil
	}
	if r.Portal != portal {
		return ErrPortalForbidden
	}
	return nil
}

// CheckAdminToken kiem tra token quan tri khong duoc goi route nghiep vu.
//
// Route danh dau `RequireAdmin` chi chap nhan token quan tri. Cac route
// khac — ke ca route dung chung cho moi cong — chi chap nhan token nghiep vu.
func (r Route) CheckAdminToken(isAdmin bool) error {
	if r.RequireAdmin {
		if !isAdmin {
			return ErrAdminForbidden
		}
		return nil
	}
	if isAdmin {
		return ErrAdminForbidden
	}
	return nil
}
