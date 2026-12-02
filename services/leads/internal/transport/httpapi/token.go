package httpapi

import (
	"errors"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
	"github.com/golang-jwt/jwt/v5"
)

// Issuer và audience phải khớp với IAM (services/iam/internal/transport/httpapi/token.go).
const (
	tokenIssuer    = "apex-iam"
	tokenAudience  = "apex-crm-api"
	minSecretBytes = 32
)

// ErrSessionInvalid báo phiên đăng nhập không còn hiệu lực (sai chữ ký, hết hạn, sai issuer, thiếu claim).
var ErrSessionInvalid = errors.New("phiên đăng nhập không còn hiệu lực")

// TokenVerifier xác minh access token JWT HS256 do IAM phát hành và dựng domain.Actor từ claim.
// Lead không gọi lại IAM: cây, cấp và nhánh tổ chức nằm sẵn trong token.
type TokenVerifier struct {
	secret []byte
	clock  service.Clock
}

// NewTokenVerifier tạo bộ xác minh. Khóa dùng chung với IAM phải có ít nhất 32 ký tự.
func NewTokenVerifier(secret string, clock service.Clock) (*TokenVerifier, error) {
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
	DepartmentFunction string `json:"department_function"`
	// Email là email đăng nhập, dùng cho nhật ký kiểm toán tầng 1.
	Email string `json:"email"`
	// Caps là danh sách mã quyền hiệu lực do IAM đặt vào token.
	//
	// IAM đã lọc danh sách này theo đủ ba tầng quyền (toàn cây, nút tổ chức,
	// tài khoản) và đã áp dụng cơ chế khoá module. Service dùng danh sách này
	// để chặn ở tầng service, không chỉ ở tầng edge.
	Caps []string `json:"caps,omitempty"`
}

// ParseActor xác minh chữ ký, issuer, audience, hạn và trả người gọi. Mọi lỗi đều trả ErrSessionInvalid.
func (tv *TokenVerifier) ParseActor(raw string) (domain.Actor, error) {
	var claims TokenClaims
	_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
		return tv.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
		jwt.WithIssuedAt(),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(tv.clock.Now),
	)
	if err != nil {
		return domain.Actor{}, fmt.Errorf("xác minh token: %w", ErrSessionInvalid)
	}
	if !domain.IsUUID(claims.Subject) {
		return domain.Actor{}, fmt.Errorf("token thiếu user_id hợp lệ: %w", ErrSessionInvalid)
	}
	return domain.Actor{
		UserID:             claims.Subject,
		TreeID:             claims.TreeID,
		OrgNodeID:          claims.OrgNodeID,
		OrgPath:            claims.OrgPath,
		Level:              claims.Level,
		DepartmentFunction: claims.DepartmentFunction,
		Email:              claims.Email,
		Capabilities:       capabilitiesFromClaims(claims.Caps),
	}, nil
}

// capabilitiesFromClaims dựng tập quyền từ claim `caps`.
//
// Claim rỗng hoặc nil trả về nil: khi đó service không chặn thêm theo quyền,
// chỉ dựa vào quy tắc cấp bậc và bộ phận.
func capabilitiesFromClaims(codes []string) map[string]bool {
	if len(codes) == 0 {
		return nil
	}
	set := make(map[string]bool, len(codes))
	for _, c := range codes {
		set[c] = true
	}
	return set
}
