// Package service chứa use case IAM. Các cổng (port) bên dưới do tầng repository hiện thực.
package service

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Clock cung cấp thời gian. Được inject để kiểm thử hạn sử dụng link mời.
type Clock interface {
	Now() time.Time
}

// Repository mở transaction và cung cấp các thao tác dữ liệu trong đó.
type Repository interface {
	WithTx(ctx context.Context, fn func(tx Tx) error) error
}

// Tx gom các thao tác dữ liệu chạy trong cùng một transaction.
type Tx interface {
	InsertTree(ctx context.Context, code, name string, bootstrap bool) (domain.Tree, error)
	GetTree(ctx context.Context, id int64) (domain.Tree, error)
	// GetTreeByCode đọc cây theo mã cây. Không có thì trả ErrNotFound.
	GetTreeByCode(ctx context.Context, code string) (domain.Tree, error)
	SetTreeBootstrap(ctx context.Context, id int64, on bool) error

	InsertNode(ctx context.Context, treeID int64, path, name, dept string) (domain.Node, error)
	GetNode(ctx context.Context, id int64) (domain.Node, error)
	// GetNodeByPath đọc nút tổ chức theo đường dẫn ltree trong một cây.
	GetNodeByPath(ctx context.Context, treeID int64, path string) (domain.Node, error)
	NodeExistsByPath(ctx context.Context, treeID int64, path string) (bool, error)
	// ListNodes đọc toàn bộ nút tổ chức của một cây, kèm số nhân sự đang hoạt động.
	//
	// scopePath rỗng nghĩa là đọc toàn bộ cây. Khi có giá trị thì chỉ đọc các
	// nút nằm trong nhánh đó. Ràng buộc nằm ở tầng SQL (toán tử `<@` của ltree)
	// chứ không phải kiểm tra quyền ở tầng ứng dụng.
	ListNodes(ctx context.Context, treeID int64, scopePath string) ([]domain.NodeWithHeadcount, error)

	InsertUser(ctx context.Context, u domain.User) (string, error)
	// GetUser đọc người dùng. Khi lock = true, dòng bị khóa đến hết transaction.
	GetUser(ctx context.Context, id string, lock bool) (domain.User, error)
	// GetUserByGoogleSub đọc người dùng theo google_sub đã xác minh. Không có thì trả ErrNotFound.
	GetUserByGoogleSub(ctx context.Context, sub string) (domain.User, error)
	// GetUserByEmail đọc hồ sơ theo email. Không có thì trả ErrNotFound.
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
	// ListUsers đọc danh sách nhân sự của một cây.
	//
	// scopePath rỗng nghĩa là đọc toàn bộ cây. Khi có giá trị thì chỉ đọc nhân
	// sự nằm trong nhánh đó. status rỗng nghĩa là đọc mọi trạng thái.
	ListUsers(ctx context.Context, treeID int64, scopePath, status string) ([]domain.User, error)
	// BindGoogleSub gắn Google ID vào hồ sơ đã tạo trước.
	//
	// Dùng cho `yeucau.md` §2.1 Cách 2: nhân sự được Admin tạo hồ sơ trước,
	// lần đầu đăng nhập bằng Google thì hệ thống tự liên kết.
	BindGoogleSub(ctx context.Context, id, sub string) error
	SaveUser(ctx context.Context, u domain.User) error
	// BumpTokenVersion tăng số thứ tự phiên của người dùng thêm 1 và trả giá trị mới.
	//
	// Hàm này phải được gọi trong cùng transaction với thay đổi trạng thái hồ sơ,
	// để trạng thái và số thứ tự phiên không bao giờ lệch nhau.
	BumpTokenVersion(ctx context.Context, id string) (int64, error)
	// ListRevokedUsers trả danh sách người dùng đã từng bị thu hồi phiên.
	//
	// Dùng để đồng bộ lại bản sao trên Valkey khi khởi động, phục vụ việc đối
	// soát và báo cáo danh sách nhân sự đã nghỉ việc.
	ListRevokedUsers(ctx context.Context, limit int) ([]domain.User, error)
	NextEmployeeCode(ctx context.Context) (string, error)

	// InsertRefreshToken luu mot refresh token moi.
	InsertRefreshToken(ctx context.Context, t domain.RefreshToken) error
	// GetRefreshTokenByHash doc refresh token theo hash cua secret.
	//
	// Khi lock = true, dong bi khoa den het transaction. Khoa la bat buoc
	// cho thao tac xoay vong: hai request lam moi dong thoi khong duoc ca hai
	// deu thay the cung mot token.
	GetRefreshTokenByHash(ctx context.Context, hash string, lock bool) (domain.RefreshToken, error)
	// MarkRefreshTokenUsed danh dau token da duoc dung va tro toi dong thay the.
	MarkRefreshTokenUsed(ctx context.Context, id, replacedByHash string, now time.Time) error
	// RevokeRefreshTokenFamily thu hoi tat ca token trong mot family.
	//
	// Dung khi phat hien dung lai: refresh token bi copy, nen ca chuoi bi
	// thu hoi va nguoi dung phai dang nhap lai.
	RevokeRefreshTokenFamily(ctx context.Context, familyID string, now time.Time) error
	// RevokeRefreshTokensByUser thu hoi moi refresh token cua mot nguoi dung.
	RevokeRefreshTokensByUser(ctx context.Context, userID string, now time.Time) error

	InsertInvite(ctx context.Context, link domain.InviteLink, createdBy string, createdLevel int) error
	// ConsumeInvite tăng số lần dùng nguyên tử nếu link còn hiệu lực. Link hết hiệu lực trả ErrInviteUnusable.
	ConsumeInvite(ctx context.Context, token string, now time.Time) (domain.InviteLink, error)

	// InsertAudit ghi nhật ký kiểm toán. actorID rỗng nghĩa là không có người thực hiện.
	InsertAudit(ctx context.Context, actorID, action, targetID string, detail map[string]any) error

	// SystemFeatureFlags đọc toàn bộ cờ tính năng cấp hệ thống.
	SystemFeatureFlags(ctx context.Context) (map[string]bool, error)
	// NodeFeatureFlags đọc cờ tính năng của một nút tổ chức.
	NodeFeatureFlags(ctx context.Context, nodeID int64) (map[string]domain.NodeFeatureFlag, error)
	// SetNodeFeatureFlag bật hoặc tắt cờ tính năng của nút. byAdmin phân biệt
	// thao tác của System Admin với thao tác của cấp quản lý.
	SetNodeFeatureFlag(ctx context.Context, nodeID int64, key string, byAdmin, enabled bool) error
	// SetSystemFeatureFlag bật hoặc tắt cờ tính năng cấp hệ thống.
	SetSystemFeatureFlag(ctx context.Context, key string, enabled bool, adminID string) error

	// LookupDirectoryEntry tra cứu nhân sự theo mã nhân viên. Chỉ trả thông tin
	// công khai trong tổ chức.
	LookupDirectoryEntry(ctx context.Context, employeeCode string) (domain.DirectoryEntry, error)

	// --- Cấp quyền theo nút tổ chức ---
	//
	// Quyền không được suy luận từ cấp bậc: nó được cấp tại từng nút và kế
	// thừa xuống cây. Nút cha có thể tắt quyền của nút con.

	// ListNodeCapabilities đọc bản ghi cấp quyền của các nút trên đường đi
	// từ gốc tới nút cần xét, sắp xếp từ gốc xuống.
	ListNodeCapabilities(ctx context.Context, treeID int64, nodePath string) ([]domain.NodeCapability, error)
	// ListNodeCapabilityRows đọc bản ghi cấp quyền gán trực tiếp tại một nút.
	ListNodeCapabilityRows(ctx context.Context, nodeID int64) ([]domain.NodeCapability, error)
	// SetNodeCapability ghi tác động của một quyền tại một nút.
	//
	// Ghi lại nhật ký kiểm toán trong cùng transaction.
	SetNodeCapability(ctx context.Context, nodeID int64, capability, effect, grantedByUserID, actorUserID, actorAdminID string) (string, error)
	// ClearNodeCapability xoá bản ghi cấp quyền tại một nút, đưa nút về trạng
	// thái kế thừa từ nút cha.
	ClearNodeCapability(ctx context.Context, nodeID int64, capability string) error

	// --- Cấp quyền theo tài khoản ---
	//
	// Tầng đặc biệt biệt trong chuỗi phân quyền: quyền gán cho một người
	// cụ thể thắng mọi quyền được cấp ở tầng nút hoặc tầng toàn cây
	// (migration 0013).

	// ListUserCapabilities đọc bản ghi cấp quyền gán cho một tài khoản.
	ListUserCapabilities(ctx context.Context, userID string) ([]domain.UserCapability, error)
	// SetUserCapability ghi tác động của một quyền cho một tài khoản.
	//
	// Ghi lại nhật ký kiểm toán trong cùng transaction.
	SetUserCapability(ctx context.Context, userID, capability, effect, grantedByUserID, actorUserID, actorAdminID string) (string, error)
	// ClearUserCapability xoá bản ghi cấp quyền của một tài khoản, đưa tài
	// khoản về trạng thái kế thừa từ nút tổ chức.
	ClearUserCapability(ctx context.Context, userID, capability string) error
	// ListUsersByCapabilityScope đọc danh sách tài khoản thuộc một phạm vi
	// cấp quyền, dùng cho thao tác gán quyền hàng loạt.
	//
	// scopePath rỗng nghĩa là toàn cây.
	ListUsersByCapabilityScope(ctx context.Context, treeID int64, scopePath string) ([]domain.User, error)

	// ListDistributionPolicies đọc các chính sách phân bổ của một cây.
	//
	// scopePath rỗng nghĩa là đọc toàn bộ cây. Khi có giá trị thì chỉ đọc các
	// chính sách có nút phạm vi nằm trong nhánh đó.
	ListDistributionPolicies(ctx context.Context, treeID int64, scopePath string) ([]domain.DistributionPolicy, error)
	// GetDistributionPolicy đọc một chính sách theo id.
	GetDistributionPolicy(ctx context.Context, id int64) (domain.DistributionPolicy, error)
	// UpsertDistributionPolicy ghi chính sách cho một nút phạm vi và một nguồn.
	//
	// Ràng buộc UNIQUE là `(scope_org_node_id, source_id)`, nên ghi lại cùng
	// cặp thì cập nhật chính sách cũ thay vì tạo bản ghi trùng.
	UpsertDistributionPolicy(ctx context.Context, p domain.DistributionPolicy) (domain.DistributionPolicy, error)
	// DeleteDistributionPolicy xoá một chính sách theo id.
	DeleteDistributionPolicy(ctx context.Context, id int64) error

	// InsertOutbox ghi sự kiện vào outbox trong cùng transaction với nghiệp vụ (Transactional Outbox).
	InsertOutbox(ctx context.Context, ev OutboxEvent) error

	// --- Tài khoản System Admin ---
	//
	// Tài khoản quản trị hệ thống nằm ngoài cây tổ chức kinh doanh, nên có
	// bảng và cổng riêng, tách bạch hoàn toàn với tài khoản nghiệp vụ
	// (`yeucau.md` §2.1).

	// InsertSystemAdmin tạo tài khoản quản trị hệ thống mới.
	InsertSystemAdmin(ctx context.Context, a domain.SystemAdmin) (string, error)
	// GetSystemAdmin đọc tài khoản quản trị theo id.
	//
	// Khi lock = true, dòng bị khóa đến hết transaction.
	GetSystemAdmin(ctx context.Context, id string, lock bool) (domain.SystemAdmin, error)
	// GetSystemAdminByEmail đọc tài khoản quản trị theo email.
	GetSystemAdminByEmail(ctx context.Context, email string) (domain.SystemAdmin, error)
	// ListSystemAdmins đọc danh sách tài khoản quản trị.
	ListSystemAdmins(ctx context.Context) ([]domain.SystemAdmin, error)
	// ListTreeOverviews đọc danh sách cây tổ chức kèm Tổng Giám Đốc gốc.
	//
	// Chỉ System Admin dùng được: tài khoản nghiệp vụ chỉ thấy cây của mình.
	ListTreeOverviews(ctx context.Context) ([]domain.TreeOverview, error)
	// SystemOverviewCounts đếm số liệu toàn hệ thống.
	SystemOverviewCounts(ctx context.Context) (domain.SystemOverviewCounts, error)
	// UpdateSystemAdminPassword đổi mật khẩu của tài khoản quản trị.
	UpdateSystemAdminPassword(ctx context.Context, id, passwordHash string) error
	// SetSystemAdminTOTPSecret lưu bí mật TOTP đã mã hóa và bật 2FA.
	SetSystemAdminTOTPSecret(ctx context.Context, id string, encrypted []byte) error
	// ConfirmSystemAdminTOTP đánh dấu tài khoản đã xác nhận mã TOTP.
	ConfirmSystemAdminTOTP(ctx context.Context, id string, now time.Time) error
	// SetSystemAdminActive bật hoặc tắt tài khoản quản trị.
	SetSystemAdminActive(ctx context.Context, id string, active bool) error
	// BumpAdminTokenVersion tăng số thứ tự phiên của tài khoản quản trị thêm 1.
	BumpAdminTokenVersion(ctx context.Context, id string) (int64, error)
	// RecordAdminLogin ghi một dòng vào nhật ký đăng nhập System Admin.
	RecordAdminLogin(ctx context.Context, adminID, email string, outcome domain.AdminLoginOutcome, ip, userAgent, deviceID string) error
	// UpdateSystemAdminLastLogin ghi thời điểm và IP đăng nhập thành công.
	UpdateSystemAdminLastLogin(ctx context.Context, id, ip string, now time.Time) error

	// InsertAdminRefreshToken lưu một refresh token của System Admin.
	InsertAdminRefreshToken(ctx context.Context, t domain.AdminRefreshToken) error
	// GetAdminRefreshTokenByHash đọc refresh token quản trị theo hash.
	//
	// Khi lock = true, dòng bị khóa đến hết transaction.
	GetAdminRefreshTokenByHash(ctx context.Context, hash string, lock bool) (domain.AdminRefreshToken, error)
	// MarkAdminRefreshTokenUsed đánh dấu token quản trị đã dùng và trỏ tới
	// dòng thay thế.
	MarkAdminRefreshTokenUsed(ctx context.Context, id, replacedByHash string, now time.Time) error
	// RevokeAdminRefreshTokenFamily thu hồi cả họ phiên của một family.
	RevokeAdminRefreshTokenFamily(ctx context.Context, familyID string, now time.Time) error
	// RevokeAdminRefreshTokensByAdmin thu hồi mọi refresh token của một tài
	// khoản quản trị.
	RevokeAdminRefreshTokensByAdmin(ctx context.Context, adminID string, now time.Time) error

	// --- Mật khẩu tài khoản nhân sự và cấu hình phiên ---

	// GetSessionSettings đọc cấu hình thời gian lưu trữ đăng nhập.
	GetSessionSettings(ctx context.Context) (domain.SessionSettings, error)
	// SaveSessionSettings ghi cấu hình thời gian lưu trữ đăng nhập.
	SaveSessionSettings(ctx context.Context, s domain.SessionSettings, updatedBy string) error
	// SetUserPasswordHash ghi mật khẩu của một tài khoản nhân sự.
	SetUserPasswordHash(ctx context.Context, id, passwordHash string, now time.Time) error
	// UpdateUserProfile cập nhật thông tin hồ sơ của một tài khoản nhân sự.
	UpdateUserProfile(ctx context.Context, u domain.User) error

	// InsertPasswordSetupToken lưu token đặt mật khẩu mới.
	InsertPasswordSetupToken(ctx context.Context, tok domain.PasswordSetupToken) error
	// GetPasswordSetupToken đọc token đặt mật khẩu theo hash.
	//
	// Khi lock = true, dòng bị khóa đến hết transaction.
	GetPasswordSetupToken(ctx context.Context, hash string, lock bool) (domain.PasswordSetupToken, error)
	// MarkPasswordSetupTokenUsed đánh dấu token đặt mật khẩu đã dùng.
	MarkPasswordSetupTokenUsed(ctx context.Context, id string, now time.Time) error
	// RevokePasswordSetupTokensByUser thu hồi mọi token đặt mật khẩu còn
	// hiệu lực của một hồ sơ.
	RevokePasswordSetupTokensByUser(ctx context.Context, userID string, now time.Time) error
}

// TokenVersionStore lưu bản sao số thứ tự phiên trên Valkey.
//
// Gateway/BFF đọc bản sao này để thu hồi phiên tức thì mà không phải gọi IAM
// ở mỗi request. Bản gốc nằm trong PostgreSQL; Valkey chỉ là bản sao.
//
// Hợp đồng giữa hai service: cùng một chỉ số database Valkey và cùng tiền tố
// key `gw:tv:`. Xem `services/gateway-bff/internal/platform/valkeycache/cache.go`.
type TokenVersionStore interface {
	// SetTokenVersion ghi số thứ tự phiên đang hiệu lực của một người dùng.
	SetTokenVersion(ctx context.Context, userID string, version int64) error
}

// CapabilityStore lưu bản sao quyền hiệu lực của người dùng trên Valkey.
//
// Gateway/BFF đọc bản sao này để chặn API theo quyền mà không phải gọi IAM ở
// mỗi request. Khi quyền thay đổi, IAM ghi lại bản sao mới để việc thu quyền
// có hiệu lực tức thì.
//
// Hợp đồng giữa hai service: cùng một chỉ số database Valkey và cùng tiền tố
// key `gw:caps:`. Xem `services/gateway-bff/internal/platform/valkeycache/cache.go`.
type CapabilityStore interface {
	// SetCapabilities ghi danh sách mã quyền đang hiệu lực của một người dùng.
	SetCapabilities(ctx context.Context, userID string, capabilities []string) error
}

// LeadDataReader đọc dữ liệu lead của một cây từ service Lead.
//
// Yêu cầu của PO (phiên 38): System Admin phải "xem được cả lead/data khách
// hàng và báo cáo hoa hồng" của mọi cây.
//
// Cổng này **không** phải repository: IAM không sở hữu bảng lead, nên không
// được truy cập trực tiếp. Hiện thực là `platform/leadclient`, gọi HTTP tới
// service Lead qua mạng nội bộ với credential dùng chung.
//
// Hiện thực có thể nil: khi đó các endpoint đọc dữ liệu lead trả lỗi rõ ràng,
// còn phần còn lại của IAM vẫn chạy bình thường.
type LeadDataReader interface {
	// ListLeads đọc một trang lead của một cây.
	ListLeads(ctx context.Context, treeID int64, status string, sourceID int64, cursor string, limit int) ([]LeadRow, string, error)
	// CountLeads đếm số lead của một cây theo bộ lọc trạng thái và nguồn.
	CountLeads(ctx context.Context, treeID int64, status string, sourceID int64) (int, error)
	// ListCommissions đọc sổ cái hoa hồng của một cây.
	ListCommissions(ctx context.Context, treeID int64, userID, stream, period string) ([]CommissionRow, error)
	// Funnel tính số liệu phễu chuyển đổi của một cây.
	Funnel(ctx context.Context, treeID int64, sourceID int64, from, to string) (FunnelRow, error)

	// ListStatuses đọc danh mục trạng thái của một cây.
	ListStatuses(ctx context.Context, treeID int64, includeInactive bool) ([]StatusRow, error)
	// CreateStatus tạo trạng thái mới trong danh mục của một cây.
	CreateStatus(ctx context.Context, treeID int64, ceoUserID string, in StatusInput) (StatusRow, error)
	// UpdateStatus sửa một trạng thái trong danh mục của một cây.
	UpdateStatus(ctx context.Context, treeID int64, ceoUserID, code string, in StatusInput) (StatusRow, error)
	// ListSlaRules đọc danh sách luật SLA của một cây.
	ListSlaRules(ctx context.Context, treeID int64, statusCode string, includeInactive bool) ([]SlaRuleRow, error)
	// CreateSlaRule tạo luật SLA mới trong một cây.
	CreateSlaRule(ctx context.Context, treeID int64, ceoUserID string, in SlaRuleInput) (SlaRuleRow, error)
	// UpdateSlaRule sửa một luật SLA trong một cây.
	UpdateSlaRule(ctx context.Context, treeID int64, ceoUserID string, id int64, in SlaRuleInput) (SlaRuleRow, error)
}

// NotifyPolicyReader là cổng đọc và ghi chính sách thông báo cấp cây.
//
// IAM không sở hữu bảng chính sách thông báo: đó là dữ liệu của service Thông
// báo. Cổng này hiện thực bằng HTTP tới service Thông báo qua credential nội
// bộ.
type NotifyPolicyReader interface {
	// ListTreePolicies đọc chính sách thông báo của một cây.
	ListTreePolicies(ctx context.Context, treeID int64, eventCode string) ([]NotifyPolicyRow, error)
	// SetTreePolicy đặt chính sách thông báo cho một cây.
	SetTreePolicy(ctx context.Context, treeID int64, adminID string, in NotifyPolicyInput) (NotifyPolicyRow, error)
	// DeleteTreePolicy xoá một chính sách thông báo cấp cây.
	DeleteTreePolicy(ctx context.Context, treeID int64, id int64) error
}

// NotifyPolicyRow là một dòng chính sách thông báo cấp cây.
type NotifyPolicyRow struct {
	ID         int64  `json:"id"`
	TreeID     int64  `json:"tree_id"`
	EventCode  string `json:"event_code"`
	DefinedBy  string `json:"defined_by_admin_id"`
	IsEnabled  bool   `json:"is_enabled"`
	Delivery   string `json:"delivery_mode"`
	LockSub    bool   `json:"lock_subordinate_override"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// NotifyPolicyInput là dữ liệu đặt chính sách thông báo cấp cây.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị". Khi sửa, chỉ
// trường khác nil mới được áp dụng.
type NotifyPolicyInput struct {
	EventCode       *string
	IsEnabled       *bool
	DeliveryMode    *string
	Channels        map[string]any
	LockSubordinate *bool
}

// LeadRow là một dòng lead mà System Admin xem được.
//
// Không có trường SĐT thô: chỉ có `PhoneMasked`. Luật Zero-Leakage PII của
// `yeucau.md` §1.2 giữ nguyên cho cả tầng quản trị.
type LeadRow struct {
	ID                  string `json:"id"`
	TreeID              int64  `json:"tree_id"`
	PhoneMasked         string `json:"phone_masked"`
	AliasName           string `json:"alias_name"`
	SourceCode          string `json:"source_code"`
	SourceID            *int64 `json:"source_id"`
	Status              string `json:"status"`
	OwnerUserID         string `json:"owner_user_id"`
	OwnerOrgPath        string `json:"owner_org_path"`
	IsInPool            bool   `json:"is_in_pool"`
	PoolOrgPath         string `json:"pool_org_path"`
	IsConvertedCustomer bool   `json:"is_converted_customer"`
	IsOrphanHold        bool   `json:"is_orphan_hold"`
	OrphanHoldUserID    string `json:"orphan_hold_user_id"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
}

// CommissionRow là một dòng sổ cái hoa hồng mà System Admin xem được.
type CommissionRow struct {
	ID          string `json:"id"`
	TreeID      int64  `json:"tree_id"`
	UserID      string `json:"user_id"`
	Stream      string `json:"stream"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
	Formula     string `json:"formula"`
	Status      string `json:"status"`
	Period      string `json:"period"`
	OccurredAt  string `json:"occurred_at"`
	CreatedAt   string `json:"created_at"`
}

// FunnelRow là số liệu phễu chuyển đổi của một cây.
type FunnelRow struct {
	TreeID        int64  `json:"tree_id"`
	TotalLeads    int    `json:"total_leads"`
	ReachedOut    int    `json:"reached_out"`
	Learned       int    `json:"learned"`
	Deposited     int    `json:"deposited"`
	Converted     int    `json:"converted"`
	OpenedAccount int    `json:"opened_account"`
	Traded        int    `json:"traded"`
	TotalSpend    string `json:"total_spend"`
	TotalRevenue  string `json:"total_revenue"`
}

// StatusRow là một trạng thái trong danh mục của một cây.
type StatusRow struct {
	ID                 int64  `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	Group              string `json:"group"`
	DisplayOrder       int    `json:"display_order"`
	DisplayColor       string `json:"display_color"`
	IsConversionStatus bool   `json:"is_conversion_status"`
	IsCounterStatus    bool   `json:"is_counter_status"`
	MaxCounter         *int   `json:"max_counter"`
	MinIntervalMinutes int    `json:"min_interval_minutes"`
	IsActive           bool   `json:"is_active"`
	CounterStep        int    `json:"counter_step"`
	CounterLabel       string `json:"counter_label"`
}

// SlaRuleRow là một luật SLA trong một cây.
type SlaRuleRow struct {
	ID                int64  `json:"id"`
	StatusCode        string `json:"status_code"`
	CounterStep       *int   `json:"counter_step"`
	DurationMinutes   int    `json:"duration_minutes"`
	BusinessHoursOnly bool   `json:"business_hours_only"`
	Timezone          string `json:"timezone"`
	ActionType        string `json:"action_type"`
	ReturnPoolScope   string `json:"return_pool_scope"`
	HiddenScoreDelta  *int   `json:"hidden_score_delta"`
	Priority          int    `json:"priority"`
	IsActive          bool   `json:"is_active"`
}

// StatusInput là dữ liệu tạo hoặc sửa một trạng thái.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị rỗng". Khi sửa, chỉ
// trường khác nil mới được áp dụng.
type StatusInput struct {
	Code               *string
	Name               *string
	Group              *string
	DisplayOrder       *int
	DisplayColor       *string
	IsConversionStatus *bool
	IsCounterStatus    *bool
	MaxCounter         *int
	MinIntervalMinutes *int
	IsActive           *bool
}

// SlaRuleInput là dữ liệu tạo hoặc sửa một luật SLA.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị rỗng". Khi sửa, chỉ
// trường khác nil mới được áp dụng.
type SlaRuleInput struct {
	StatusCode        *string
	CounterStep       *int
	DurationMinutes   *int
	BusinessHoursOnly *bool
	Timezone          *string
	ActionType        *string
	ReturnPoolScope   *string
	HiddenScoreDelta  *int
	Priority          *int
	IsActive          *bool
}
