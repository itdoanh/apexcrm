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
	// Methods là danh sách HTTP method được phép gọi. Rỗng nghĩa là mọi method.
	Methods []string
	// TokenInSubprotocol cho phép truyền token trong header
	// `Sec-WebSocket-Protocol`.
	//
	// Dùng cho route WebSocket: trình duyệt không cho gửi header
	// `Authorization` trong yêu cầu WebSocket, nhưng cho phép gửi
	// `Sec-WebSocket-Protocol`. Header này không bị ghi vào log của reverse
	// proxy, nên access token không bị lưu trên đĩa.
	TokenInSubprotocol bool
	// Public là true với route không cần xác thực.
	Public bool
	// RequireAdmin là true với route chỉ nhận token System Admin.
	//
	// Token System Admin có issuer riêng (`apex-admin-system`), tách biệt
	// hoàn toàn với token của tài khoản nghiệp vụ.
	RequireAdmin bool
	// RequiredCapabilities là danh sách quyền cần có để gọi route này.
	//
	// Rỗng nghĩa là route không yêu cầu quyền nghiệp vụ nào.
	RequiredCapabilities []string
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
	// Đăng nhập phát triển: IAM chỉ phục vụ route này khi
	// `IAM_DEV_LOGIN_ENABLED=true`. Route vẫn khai báo ở đây để Gateway
	// chuyển tiếp được; khi IAM tắt, IAM trả 404.
	{Prefix: "/api/v1/auth/dev", Service: "iam", Public: true},
	// Đăng ký phát triển qua link mời: bản tương đương
	// `POST /api/v1/invitations/accept` nhưng không cần Google ID token.
	// IAM chỉ phục vụ route này khi `IAM_DEV_LOGIN_ENABLED=true`; khi IAM
	// tắt, IAM trả 404.
	{Prefix: "/api/v1/invitations/dev-accept", Service: "iam", Public: true},
	// Đăng nhập bằng email + mật khẩu: lựa chọn thứ hai bên cạnh Google.
	// Route công khai vì chính email + mật khẩu là bằng chứng xác thực.
	{Prefix: "/api/v1/auth/login-password", Service: "iam", Public: true},
	// Đặt mật khẩu qua link trong thông báo: token trong body là bằng chứng
	// xác thực nên route cũng công khai.
	{Prefix: "/api/v1/auth/setup-password", Service: "iam", Public: true},
	// Cấu hình thời gian lưu trữ đăng nhập: đọc thì ai cũng được, sửa thì
	// cần cấp quản lý cấp cao.
	{Prefix: "/api/v1/session-settings", Service: "iam", Methods: []string{"GET"}},
	{Prefix: "/api/v1/session-settings", Service: "iam", Portal: PortalAdmin, RequiredCapabilities: []string{"hr.manage"}},
	// Danh sách nhân sự kèm cờ "đã đặt mật khẩu".
	//
	// Cả hai cổng đều dùng được: cổng CRM là cấp quản lý nhánh nghiệp vụ
	// (Trưởng phòng xem nhân sự trong nhánh của mình), cổng Admin là
	// CEO/HR theo dõi toàn hệ thống. Phạm vi đọc do service giới hạn theo
	// nhánh, không phải ở tầng edge.
	{Prefix: "/api/v1/personnel", Service: "iam", RequiredCapabilities: []string{"hr.personnel.manage"}},
	// Thông tin phiên là bản chất của họ: mọi người đã đăng nhập đều cần.
	{Prefix: "/api/v1/me", Service: "iam"},
	{Prefix: "/api/v1/session/manifest", Service: "iam"},
	{Prefix: "/api/v1/session/logout", Service: "iam"},
	// Làm mới phiên: client gửi refresh token (cookie HttpOnly), KHÔNG gửi
	// access token — access token của lần trước đã hết hạn. Vì vậy route
	// này công khai, và chính IAM xác thực bằng refresh token.
	//
	// Cookie phải đi qua Gateway: `ReverseProxy` giữ nguyên header `Cookie`
	// của request gốc, nên không cần cấu hình gì thêm.
	{Prefix: "/api/v1/session/refresh", Service: "iam", Public: true},
	{Prefix: "/api/v1/directory/lookup", Service: "iam"},
	// Danh sách tài khoản trong phạm vi quản lý.
	//
	// Cả hai cổng đều dùng được: cổng CRM là cấp quản lý nhánh nghiệp vụ,
	// cổng Admin là CEO/HR. Phạm vi đọc do service lọc theo nhánh cây.
	{Prefix: "/api/v1/users", Service: "iam", RequiredCapabilities: []string{"hr.personnel.manage"}},
	// Tạo link mời nhân sự.
	//
	// `yeucau.md` §2.4.B.1: chỉ cấp Trưởng phòng (L3) trở lên mới có nút
	// tạo link mời. Cấp quản lý ở cổng CRM cũng cần tính năng này, nên route
	// không giới hạn cổng — quyền nghiệp vụ do service kiểm tra theo nhánh.
	{Prefix: "/api/v1/invitations", Service: "iam", RequiredCapabilities: []string{"hr.invite.create"}},
	// Duyệt hồ sơ bước 1: cấp quản lý trong nhánh xác nhận "đúng người của
	// team tôi" và gán cấp bậc ban đầu (`yeucau.md` §2.4.B.1).
	{Prefix: "/api/v1/users/{id}/approve-step1", Service: "iam", RequiredCapabilities: []string{"hr.approve"}},
	// Kích hoạt hồ sơ (bước 2), cho nghỉ việc và điều chuyển: việc của bộ
	// phận Nhân sự (và CEO theo quyền can thiệp).
	//
	// Phạm vi cụ thể hơn route `/api/v1/users` nên được khai báo trước: khi
	// nhiều route khớp cùng một đường dẫn, route có tiền tố DÀI NHẤT thắng.
	{Prefix: "/api/v1/users/{id}/activate", Service: "iam", RequiredCapabilities: []string{"hr.manage"}},
	{Prefix: "/api/v1/users/{id}/deactivate", Service: "iam", RequiredCapabilities: []string{"hr.manage"}},
	{Prefix: "/api/v1/users/{id}/transfer", Service: "iam", RequiredCapabilities: []string{"hr.manage"}},
	// Tái tuyển dụng: `yeucau.md` §2.4.B "HR hoặc Quản lý cấp cao của nhánh
	// đó có thể bấm Kích hoạt lại trên chính hồ sơ cũ". Nên quyền rộng
	// hơn `hr.manage`: mọi cấp quản lý trong nhánh đều làm được.
	{Prefix: "/api/v1/users/{id}/reactivate", Service: "iam", RequiredCapabilities: []string{"hr.personnel.manage"}},
	// Xem và sửa hồ sơ, đặt lại mật khẩu: giới hạn theo nhánh quản lý nên
	// mọi cấp quản lý đều làm được với nhân sự trong nhánh của mình.
	{Prefix: "/api/v1/users/{id}/profile", Service: "iam", RequiredCapabilities: []string{"hr.personnel.manage"}},
	{Prefix: "/api/v1/users/{id}/password", Service: "iam", RequiredCapabilities: []string{"hr.personnel.manage"}},
	{Prefix: "/api/v1/users/{id}", Service: "iam", RequiredCapabilities: []string{"hr.personnel.manage"}},
	// Cây tổ chức: đọc thì cả hai cổng dùng được (nhân viên CRM xem cây
	// trong nhánh của mình), ghi cờ tính năng thì chỉ cổng Admin.
	{Prefix: "/api/v1/org-nodes", Service: "iam", Methods: []string{"GET"}, RequiredCapabilities: []string{"org.tree.manage"}},
	{Prefix: "/api/v1/org-nodes", Service: "iam", Portal: PortalAdmin, RequiredCapabilities: []string{"org.tree.manage"}},
	{Prefix: "/api/v1/feature-flags", Service: "iam", Portal: PortalAdmin, RequiredCapabilities: []string{"org.tree.manage"}},

	// Ma trận quyền & tính năng: chỉ người có quyền quản trị quyền.
	//
	// Route này đặt ở cả hai cổng vì CEO và HR thuộc cổng Admin, còn cấp
	// quản lý khác thuộc cổng CRM nhưng vẫn có thể quản trị trong nhánh
	// của mình.
	{Prefix: "/api/v1/capabilities", Service: "iam", RequiredCapabilities: []string{"policy.manage"}},
	{Prefix: "/api/v1/user-capabilities/", Service: "iam", RequiredCapabilities: []string{"policy.manage"}},
	// Chính sách phân bổ data và khóa xuyên tầng.
	//
	// Đọc thì cả hai cổng: nhân viên CRM cần xem chính sách đang áp dụng cho
	// mình (màn hình `/crm/distribution` chỉ đọc), còn ghi/xoá thì chỉ cổng
	// Admin vì đó là cấu hình của toàn hệ thống.
	{Prefix: "/api/v1/distribution", Service: "iam", Methods: []string{"GET"}, RequiredCapabilities: []string{"distribution.configure"}},
	{Prefix: "/api/v1/distribution", Service: "iam", Portal: PortalAdmin, RequiredCapabilities: []string{"distribution.configure"}},

	// --- IAM: System Admin Portal ---
	//
	// Tài khoản quản trị hệ thống nằm ngoài cây tổ chức và dùng JWT issuer
	// riêng (`apex-admin-system`). Vì vậy các route dưới đây đánh dấu
	// `RequireAdmin`: chỉ token quản trị mới gọi được, token của tài khoản
	// nghiệp vụ bị từ chối dù hợp lệ.
	//
	// Route đăng nhập quản trị là công khai: người dùng chưa có token khi
	// đăng nhập.
	{Prefix: "/api/v1/admin/auth/login", Service: "iam", Public: true},
	// Đăng nhập quản trị đã xong, mọi thao tác quản trị còn lại đều cần
	// token quản trị hợp lệ.
	{Prefix: "/api/v1/admin", Service: "iam", RequireAdmin: true},

	// --- Lead: CRUD data, nạp liệu, trạng thái, luật SLA ---
	// Danh mục trạng thái và luật SLA: cấu hình thì thuộc cổng Admin, nhưng
	// đọc thì mọi người đều cần để hiểu thị trạng thái của lead.
	//
	// Quyền bắt buộc gắn theo route để Admin tắt được chức năng ở mọi
	// phạm vi: tắt module ở tầng nút hay tầng tài khoản thì route này bị
	// chặn với 403, không chỉ ẩn menu.
	{Prefix: "/api/v1/leads", Service: "leads", RequiredCapabilities: []string{"lead.read.own"}},
	{Prefix: "/api/v1/lead-sources", Service: "leads", RequiredCapabilities: []string{"lead.read.own"}},
	{Prefix: "/api/v1/customers", Service: "leads", RequiredCapabilities: []string{"customer.read"}},
	// Trình khám phá nhật ký kiểm toán: đọc nhật ký đã ghi trong ClickHouse.
	{Prefix: "/api/v1/audit-logs", Service: "leads", Portal: PortalAdmin, RequiredCapabilities: []string{"audit.inspect"}},
	// Danh mục trạng thái: đọc thì mọi người đã xác thực đều cần (màn hình
	// CRM hiển thị trạng thái của lead), ghi thì chỉ người cấu hình SLA.
	{Prefix: "/api/v1/statuses", Service: "leads", Methods: []string{"GET"}, RequiredCapabilities: []string{"status.read"}},
	{Prefix: "/api/v1/statuses", Service: "leads", RequiredCapabilities: []string{"sla.rule.configure"}},
	// Luật SLA: đọc thì cấp quản lý xem được để hiểu vận hành, ghi thì chỉ
	// người cấu hình.
	{Prefix: "/api/v1/sla-rules", Service: "leads", Methods: []string{"GET"}, RequiredCapabilities: []string{"status.read"}},
	{Prefix: "/api/v1/sla-rules", Service: "leads", RequiredCapabilities: []string{"sla.rule.configure"}},
	// Trạng thái treo ORPHAN_HOLD: data của nhân sự nghỉ việc chờ cấp trên
	// bàn giao. Cả hai cổng đều dùng được: cổng CRM là cấp quản lý nhánh
	// nghiệp vụ, cổng Admin là CEO/HR theo dõi toàn hệ thống.
	{Prefix: "/api/v1/orphan-holds", Service: "leads", RequiredCapabilities: []string{"lead.read.branch"}},
	// Hộp thư chờ chia thủ công (MANUAL Holding Queue). Cả hai cổng dùng được:
	// cổng CRM là cấp quản lý nhánh nghiệp vụ, cổng Admin là cấp cao nhất
	// theo dõi toàn hệ thống.
	{Prefix: "/api/v1/holds", Service: "leads", RequiredCapabilities: []string{"lead.read.branch"}},
	// Webhook nạp lead xác thực bằng token đường dẫn và chữ ký HMAC trên body,
	// không dùng Bearer token.
	{Prefix: "/api/v1/webhooks/leads", Service: "leads", Public: true},
	// Kho số: service Lead là cầu nối HTTP tới động cơ kho số Rust.
	{Prefix: "/api/v1/pool", Service: "leads", RequiredCapabilities: []string{"pool.claim"}},
	// Module Marketing: chiến dịch, chi phí quảng cáo, sổ cái hoa hồng 3 nguồn.
	{Prefix: "/api/v1/marketing", Service: "leads", RequiredCapabilities: []string{"marketing.manage"}},

	// --- Thông báo: trung tâm thông báo, chính sách, WebSocket ---
	//
	// Mọi người đều cần xem thông báo của chính mình, nên route này yêu cầu
	// quyền đọc thông báo — tắt module thông báo thì không ai xem được.
	{Prefix: "/api/v1/notifications", Service: "notify", RequiredCapabilities: []string{"notification.policy.configure"}},
	// Kênh WebSocket thời gian thực. Token truyền qua header
	// `Sec-WebSocket-Protocol` vì trình duyệt không cho gửi header
	// `Authorization` trong yêu cầu WebSocket, và query string sẽ bị ghi
	// vào log của reverse proxy.
	//
	// Yêu cầu quyền thông báo: tắt module thông báo thì kênh thời gian thực
	// cũng phải đóng, không phải để người dùng nhận thông báo của module đã
	// bị tắt.
	{Prefix: "/api/v1/ws", Service: "notify", TokenInSubprotocol: true, RequiredCapabilities: []string{"notification.policy.configure"}},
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
			Portal:               spec.Portal,
			Methods:              spec.Methods,
			TokenInSubprotocol:   spec.TokenInSubprotocol,
			RequireAuth:          !spec.Public,
			RequireAdmin:         spec.RequireAdmin,
			RequiredCapabilities: spec.RequiredCapabilities,
		})
	}
	return routes
}
