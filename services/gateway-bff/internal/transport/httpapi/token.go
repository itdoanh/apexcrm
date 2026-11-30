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
const (
	tokenIssuer   = "apex-iam"
	tokenAudience = "apex-crm-api"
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
	// Claim này chưa được IAM phát trong Giai đoạn 1, nên mặc định là 0. Khi
	// IAM phát claim này, Gateway so với giá trị lưu trong Valkey để thu hồi
	// phiên ngay lập tức (`yeucau.md` §5.4).
	TokenVersion int64 `json:"token_version,omitempty"`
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
}

// ParseCaller xác minh chữ ký, issuer, audience, hạn rồi trả danh tính người gọi.
//
// Mọi lỗi đều trả ErrSessionInvalid, không lộ chi tiết kỹ thuật ra ngoài.
func (tv *TokenVerifier) ParseCaller(raw string) (Caller, error) {
	var claims TokenClaims
	_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
		return tv.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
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
	return Caller{
		UserID:             claims.Subject,
		TreeID:             claims.TreeID,
		OrgPath:            claims.OrgPath,
		Level:              claims.Level,
		DepartmentFunction: claims.DepartmentFunction,
		Portal:             PortalFor(claims.Level, claims.DepartmentFunction),
		TokenVersion:       claims.TokenVersion,
	}, nil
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
