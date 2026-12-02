// Package httpapi chứa lớp HTTP của Gateway/BFF: xác thực token, định tuyến,
// chuyển tiếp request, giới hạn tần suất và ghi tầng 1 audit telemetry.
package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/gateway-bff/internal/domain"
	"github.com/golang-jwt/jwt/v5"
)

// Issuer và audience phải khớp với IAM
// (services/iam/internal/transport/httpapi/token.go).
//
// Hệ thống có hai loại token tách biệt hoàn toàn (Strict Identity Separation,
// `yeucau.md` §2.1):
//
//   - Token tài khoản nghiệp vụ: issuer `apex-iam`, audience `apex-crm-api`.
//   - Token tài khoản System Admin: issuer `apex-admin-system`, audience
//     `apex-admin-api`.
//
// Gateway xác minh được cả hai, nhưng route của System Admin chỉ nhận token
// quản trị. Token nghiệp vụ không được gọi route quản trị và ngược lại.
const (
	tokenIssuer   = "apex-iam"
	tokenAudience = "apex-crm-api"

	// adminTokenIssuer là issuer của token System Admin.
	adminTokenIssuer = "apex-admin-system"
	// adminTokenAudience là audience của token System Admin.
	adminTokenAudience = "apex-admin-api"

	// minSecretBytes là độ dài tối thiểu của khóa xác minh.
	minSecretBytes = 32
)

// ErrSessionInvalid báo phiên đăng nhập không còn hiệu lực.
//
// Mọi nguyên nhân (thiếu token, sai chữ ký, hết hạn, sai issuer, token bị
// thu hồi) đều dùng chung một mã lỗi, để không lộ cho bên ngoài chi tiết nào
// về trạng thái token.
var ErrSessionInvalid = errors.New("phiên đăng nhập không còn hiệu lực")

// ErrPortalMismatch báo token của cổng này không được gọi endpoint của cổng khác.
var ErrPortalMismatch = domain.ErrPortalForbidden

// TokenVerifier xác minh access token JWT HS256 do IAM phát hành.
type TokenVerifier struct {
	secret []byte
	clock  func() time.Time
}

// NewTokenVerifier tạo bộ xác minh. Khóa dùng chung với IAM phải có ít nhất
// 32 ký tự.
func NewTokenVerifier(secret string, clock func() time.Time) (*TokenVerifier, error) {
	if len(secret) < minSecretBytes {
		return nil, fmt.Errorf("khóa xác minh token phải có ít nhất %d ký tự", minSecretBytes)
	}
	if clock == nil {
		return nil, errors.New("thiếu đồng hồ để xác minh token")
	}
	return &TokenVerifier{secret: []byte(secret), clock: clock}, nil
}

// TokenClaims là claim mà IAM đặt vào access token.
type TokenClaims struct {
	jwt.RegisteredClaims
	TreeID             int64  `json:"tree_id"`
	OrgNodeID          int64  `json:"org_node_id"`
	OrgPath            string `json:"org_path"`
	Level              int    `json:"level"`
	LevelCode          string `json:"level_code"`
	DepartmentFunction string `json:"department_function"`
	// TokenVersion là số thứ tự phiên của người dùng.
	//
	// IAM phát claim này kèm access token (`services/iam/internal/transport/httpapi/token.go`).
	// Gateway so sánh với giá trị đang hiệu lực trong Valkey để thu hồi phiên
	// tức thì khi nhân sự nghỉ việc (`yeucau.md` §5.4).
	//
	// Token cũ phát trước khi IAM phát claim này sẽ không có giá trị này, tức là 0.
	// Vậy vẫn được coi là hợp lệ cho tới khi hết hạn.
	TokenVersion int64 `json:"token_version,omitempty"`
	// IsSystemAdmin đánh dấu token thuộc tài khoản System Admin.
	//
	// IAM đặt trường này trong token quản trị
	// (`services/iam/internal/transport/httpapi/admin_token.go`).
	IsSystemAdmin bool `json:"is_system_admin,omitempty"`
	// Caps là danh sách mã quyền hiệu lực lúc token được phát.
	//
	// IAM tính tập quyền này theo đủ ba tầng (toàn cây, nút tổ chức, tài
	// khoản) và đã áp dụng cơ chế khoá module trước khi phát token.
	//
	// Đây là phương án DỰ PHÒNG khi Gateway không đọc được bản sao quyền trên
	// Valkey (`gw:caps:<user_id>`).
	Caps []string `json:"caps,omitempty"`
}

// Caller là danh tính người gọi đã xác thực, lấy từ token.
type Caller struct {
	// UserID là mã người dùng trong claim `sub`.
	UserID string
	// TreeID là cây tổ chức.
	TreeID int64
	// OrgPath là nhánh tổ chức.
	OrgPath string
	// Level là cấp bậc (1..6).
	Level int
	// DepartmentFunction là bộ phận chức năng.
	DepartmentFunction string
	// Portal là cổng mà người dùng đăng nhập.
	//
	// Cổng được suy ra từ cấp bậc và bộ phận, theo đúng quy tắc IAM đang dùng
	// (`domain.PortalFor`). Suy ra ở tầng edge thay vì tin vào header do
	// client gửi, vì client có thể tự giả header.
	Portal string
	// TokenVersion là số thứ tự phiên trong token.
	TokenVersion int64
	// Admin là true khi token thuộc tài khoản System Admin.
	//
	// Token System Admin có issuer riêng (`apex-admin-system`). Cờ này cho
	// Gateway biết token đó không thuộc cây tổ chức nghiệp vụ, nên không
	// được dùng để gọi route của cổng Business.
	Admin bool
	// Caps là danh sách mã quyền hiệu lực lúc token được phát.
	//
	// Đây là phương án DỰ PHÒNG cho kiểm tra quyền: khi không đọc được bản
	// sao quyền trên Valkey, Gateway dùng claim này.
	//
	// Rỗng nghĩa là token không mang thông tin quyền: Gateway coi như không
	// xác định được quyền và cho phép request đi tiếp (fail-open), vì chặn
	// nhầm người dùng hợp lệ tệ hơn là bỏ qua kiểm tra.
	Caps []string
}

// ParseCaller xác minh chữ ký, issuer, audience, hạn rồi trả danh tính người gọi.
//
// Hàm này chấp nhận cả hai loại token của hệ thống: token nghiệp vụ (issuer
// `apex-iam`) và token System Admin (issuer `apex-admin-system`). Loại token
// được đánh dấu trong kết quả trả về, để tầng định tuyến quyết định route
// nào được gọi.
//
// Mọi lỗi đều trả ErrSessionInvalid, không lộ chi tiết kỹ thuật ra ngoài.
func (tv *TokenVerifier) ParseCaller(raw string) (Caller, error) {
	var claims TokenClaims
	// Xác minh chữ ký trước, không ràng buộc issuer. Sau đó kiểm tra issuer
	// và audience theo từng loại token, vì hai loại có audience khác nhau.
	_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
		return tv.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuedAt(),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(tv.clock),
	)
	if err != nil {
		return Caller{}, fmt.Errorf("xác minh token: %w", ErrSessionInvalid)
	}
	if !isUUID(claims.Subject) {
		return Caller{}, fmt.Errorf("token thiếu user_id hợp lệ: %w", ErrSessionInvalid)
	}

	switch claims.Issuer {
	case tokenIssuer:
		if !containsAudience(claims.Audience, tokenAudience) {
			return Caller{}, fmt.Errorf("token sai audience: %w", ErrSessionInvalid)
		}
		return Caller{
			UserID:             claims.Subject,
			TreeID:             claims.TreeID,
			OrgPath:            claims.OrgPath,
			Level:              claims.Level,
			DepartmentFunction: claims.DepartmentFunction,
			Portal:             PortalFor(claims.Level, claims.DepartmentFunction),
			TokenVersion:       claims.TokenVersion,
			Caps:               claims.Caps,
		}, nil
	case adminTokenIssuer:
		if !containsAudience(claims.Audience, adminTokenAudience) {
			return Caller{}, fmt.Errorf("token sai audience: %w", ErrSessionInvalid)
		}
		if !claims.IsSystemAdmin {
			return Caller{}, fmt.Errorf("token không phải của System Admin: %w", ErrSessionInvalid)
		}
		// Token System Admin không thuộc cây tổ chức nghiệp vụ: không có
		// tree, không có cấp bậc, không có bộ phận. Vì vậy nó không được
		// dùng để gọi route của cổng Business.
		return Caller{
			UserID:       claims.Subject,
			Admin:        true,
			TokenVersion: claims.TokenVersion,
		}, nil
	default:
		return Caller{}, fmt.Errorf("token sai issuer: %w", ErrSessionInvalid)
	}
}

// containsAudience kiểm tra audience của token có chứa giá trị yêu cầu.
func containsAudience(audience []string, want string) bool {
	for _, a := range audience {
		if a == want {
			return true
		}
	}
	return false
}

// PortalFor xác định cổng của người dùng theo cấp bậc và bộ phận.
//
// Quy tắc này phải khớp với `services/iam/internal/domain/capability.go`.
// Hai bản sao ở hai service là rủi ro lệch cấu hình, nên bất kỳ thay đổi nào ở
// IAM cũng phải sửa ở đây và ghi vào nhật ký phiên.
func PortalFor(level int, dept string) string {
	// Cổng Admin dành cho CEO (cấp 1) và HR, vì đó là hai bộ phận cấu hình
	// được chính sách phân bổ, luật SLA và cây tổ chức.
	if level == minLevelCEO || dept == departmentHR {
		return domain.PortalAdmin
	}
	return domain.PortalCRM
}

// Các hằng số cấu trúc cây tổ chức, khớp với IAM.
const (
	// minLevelCEO là cấp bậc của Tổng Giám đốc.
	minLevelCEO = 1
	// departmentHR là mã bộ phận Nhân sự.
	departmentHR = "HR"
)

// bearerToken lấy token từ header Authorization.
func bearerToken(r *http.Request) (string, bool) {
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, prefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	return token, token != ""
}

// queryToken lấy token từ query string `?token=`.
//
// Chỉ dùng cho client không phải trình duyệt (script kiểm chứng, client
// di động). Client web dùng header `Sec-WebSocket-Protocol` vì query string
// bị ghi vào log của các tầng trung gian.
func queryToken(r *http.Request) (string, bool) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	return token, token != ""
}

// subprotocolToken lấy token từ header `Sec-WebSocket-Protocol`.
//
// Header này là một danh sách các subprotocol do client yêu cầu, phân tách
// bằng dấu phẩy (RFC 6455 §4.1). Hệ thống dùng đúng một giá trị: chính là
// access token.
//
// Vì sao an toàn hơn query string: header không nằm trong dòng yêu cầu, nên
// không bị ghi vào access log hay error log của reverse proxy. Xem
// `domain.Route.TokenInSubprotocol` để hiểu đầy đủ lý do.
func subprotocolToken(r *http.Request) (string, bool) {
	token := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Protocol"))
	return token, token != ""
}

// requestToken lấy token xác thực từ request, theo quy tắc của route.
//
// Route `TokenInSubprotocol` đọc token từ header `Sec-WebSocket-Protocol`
// (WebSocket); các route còn lại đọc từ header `Authorization`.
func requestToken(r *http.Request, route domain.Route) (string, bool) {
	if route.TokenInSubprotocol {
		return subprotocolToken(r)
	}
	return bearerToken(r)
}

// isUUID kiểm tra chuỗi có phải UUID hợp lệ hay không.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			isHex := (c >= '0' && c <= '9') ||
				(c >= 'a' && c <= 'f') ||
				(c >= 'A' && c <= 'F')
			if !isHex {
				return false
			}
		}
	}
	return true
}
