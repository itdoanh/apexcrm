package domain

// Bảng định tuyến của Gateway/BFF.
//
// Mỗi route gồm: tiền tố đường dẫn, service phục vụ, cổng được phép gọi, và
// có bắt buộc xác thực hay không.
//
// Quy tắc tách cổng (Strict Identity Separation, `yeucau.md` §2.1):
//
//   - Route đánh dấu `PortalAdmin` chỉ dành cho CEO và HR. Nhân viên nghiệp vụ
//     dùng cổng Business không được gọi.
//   - Route đánh dấu `PortalCRM` chỉ dành cho nhân viên nghiệp vụ.
//   - Route không giới hạn cổng thì cả hai cổng đều dùng được.
//
// Căn cứ phân loại:
//
//   - Quản lý vòng đời nhân sự (duyệt hồ sơ, kích hoạt, cho nghỉ việc) và cấu
//     hình cây tổ chức là việc của cấp quản lý, nên thuộc cổng Admin.
//   - Quyền cấu hình chính sách phân bổ, luật SLA và cờ tính năng cũng thuộc
//     cổng Admin.
//   - Xem và nhập data, kho số, thông báo là việc nghiệp vụ hằng ngày, dùng
//     chung cho cả hai cổng.
//
// Lưu ý: việc tách cổng ở tầng edge chỉ là lớp phòng thủ đầu tiên. Quyền
// nghiệp vụ thật vẫn do service phía sau kiểm tra theo cây tổ chức.

// RouteSpec mô tả một route trong bảng định tuyến.
type RouteSpec struct {
	// Prefix là tiền tố đường dẫn.
	Prefix string
	// Service là tên service phía sau, khớp với tên trong cấu hình.
	Service string
	// Portal là cổng được phép gọi. Rỗng nghĩa là cả hai cổng.
	Portal string
	// Public là true với route không cần xác thực.
	Public bool
}

// RouteSpecs là bảng định tuyến đầy đủ của Gateway.
//
// Thứ tự KHÔNG quan trọng vì `Router.Match` khớp theo tiền tố trên ranh giới
// segment, và các tiền tố ở đây không lồng nhau.
var RouteSpecs = []RouteSpec{
	// --- IAM: xác thực, hồ sơ nhân sự, cây tổ chức, manifest ---
	// Đăng nhập Google và chấp nhận link mời là route công khai: người dùng
	// chưa có token khi gọi.
	{Prefix: "/api/v1/auth/google", Service: "iam", Public: true},
	{Prefix: "/api/v1/invitations/accept", Service: "iam", Public: true},
	// Thông tin phiên là bản chất của họ: mọi người đã đăng nhập đều cần.
	{Prefix: "/api/v1/me", Service: "iam"},
	{Prefix: "/api/v1/session/manifest", Service: "iam"},
	{Prefix: "/api/v1/directory/lookup", Service: "iam"},
	// Quản lý vòng đời nhân sự và cây tổ chức: chỉ cổng Admin.
	{Prefix: "/api/v1/users", Service: "iam", Portal: PortalAdmin},
	{Prefix: "/api/v1/invitations", Service: "iam", Portal: PortalAdmin},
	{Prefix: "/api/v1/org-nodes", Service: "iam", Portal: PortalAdmin},
	{Prefix: "/api/v1/feature-flags", Service: "iam", Portal: PortalAdmin},

	// --- Lead: CRUD data, nạp liệu, trạng thái, luật SLA ---
	// Danh mục trạng thái và luật SLA: cấu hình thì thuộc cổng Admin, nhưng
	// đọc thì mọi người đều cần để hiển thị trạng thái của lead.
	{Prefix: "/api/v1/leads", Service: "leads"},
	{Prefix: "/api/v1/statuses", Service: "leads"},
	{Prefix: "/api/v1/sla-rules", Service: "leads"},
	// Webhook nạp lead xác thực bằng token đường dẫn và chữ ký HMAC trên body,
	// không dùng Bearer token.
	{Prefix: "/api/v1/webhooks/leads", Service: "leads", Public: true},

	// --- Thông báo: trung tâm thông báo, chính sách, WebSocket ---
	{Prefix: "/api/v1/notifications", Service: "notify"},
	{Prefix: "/api/v1/ws", Service: "notify"},
}

// BuildRoutes dựng danh sách route cuối cùng từ bảng định tuyến và danh sách
// địa chỉ service.
//
// `addresses` là map từ tên service tới địa chỉ `host:port`. Service không có
// trong map thì route vẫn được tạo nhưng không có địa chỉ, và Gateway trả lỗi
// 503 rõ ràng khi có request tới route đó. Nhờ vậy thiếu cấu hình không bị che
// giấu bằng cách chuyển tiếp nhầm nơi.
func BuildRoutes(specs []RouteSpec, addresses map[string]string) []Route {
	routes := make([]Route, 0, len(specs))
	for _, spec := range specs {
		routes = append(routes, Route{
			Prefix: spec.Prefix,
			Upstream: Upstream{
				Name:    spec.Service,
				Address: addresses[spec.Service],
			},
			Portal:      spec.Portal,
			RequireAuth: !spec.Public,
		})
	}
	return routes
}
