package httpapi

import (
	"errors"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/golang-jwt/jwt/v5"
)

const (
	tokenIssuer    = "apex-iam"
	tokenAudience  = "apex-crm-api"
	accessTokenTTL = 15 * time.Minute
	minSecretBytes = 32
)

// TokenIssuer phát hành và xác minh access token JWT ký HS256, hạn 15 phút.
type TokenIssuer struct {
	secret []byte
	clock  service.Clock
}

// NewTokenIssuer tạo bộ phát hành token. Khóa ký phải có ít nhất 32 ký tự.
func NewTokenIssuer(secret string, clock service.Clock) (*TokenIssuer, error) {
	if len(secret) < minSecretBytes {
		return nil, fmt.Errorf("khóa ký token phải có ít nhất %d ký tự", minSecretBytes)
	}
	if clock == nil {
		return nil, errors.New("thiếu đồng hồ để phát hành token")
	}
	return &TokenIssuer{secret: []byte(secret), clock: clock}, nil
}

// TokenClaims là claim của access token. Ngoài sub, token mang vị trí trong cây tổ chức
// để dịch vụ khác (ví dụ Lead) kiểm tra phạm vi truy cập mà không gọi lại IAM.
type TokenClaims struct {
	jwt.RegisteredClaims
	TreeID             int64  `json:"tree_id"`
	OrgNodeID          int64  `json:"org_node_id"`
	OrgPath            string `json:"org_path"`
	Level              int    `json:"level"`
	LevelCode          string `json:"level_code"`
	DepartmentFunction string `json:"department_function"`
	// TokenVersion là số thứ tự phiên tại thời điểm phát token.
	//
	// Gateway/BFF đọc claim này và so với giá trị đang hiệu lực trong Valkey.
	// Token nào có claim nhỏ hơn giá trị hiệu lực đều bị từ chối — đây là cơ
	// chế đá văng phiên khi nhân sự nghỉ việc (`yeucau.md` §5.4).
	TokenVersion int64 `json:"token_version"`
	// Email là email đăng nhập của tài khoản.
	//
	// Nhật ký kiểm toán tầng 1 cần biết ai đã gọi API. Nếu chỉ có `sub` (mã
	// người dùng) thì người đọc nhật ký phải tra cứu bảng nhân sự mới hiểu
	// được, nên claim này đưa sẵn email vào token.
	Email string `json:"email"`
	// Caps là danh sách mã quyền hiệu lực tại thời điểm phát token.
	//
	// Đây là phương án DỰ PHÒNG cho Gateway/BFF: khi không đọc được bản sao
	// quyền trên Valkey (`gw:caps:<user_id>`), Gateway dùng claim này để
	// kiểm tra quyền theo route.
	//
	// Vì sao cần phương án dự phòng: bản sao Valkey có thời gian sống giới
	// hạn và Valkey có thể lỗi. Chặn nhầm người dùng hợp lệ tệ hơn là bỏ
	// qua kiểm tra, nên khi không có nguồn nào đáng tin thì Gateway cho phép
	// request đi tiếp và ghi cảnh báo.
	//
	// Quyền trong claim này đã được lọc theo đủ ba tầng: toàn cây, nút tổ
	// chức và tài khoản. Module đang tắt thì các quyền hành động thuộc
	// module đó không có trong danh sách.
	Caps []string `json:"caps,omitempty"`
}

// Issue phát hành access token cho người dùng. Claim sub là user_id, kèm cây, cấp và nhánh tổ chức.
//
// Claim `token_version` được lấy từ hồ sơ. Giá trị này phải khớp với giá trị
// IAM ghi trong PostgreSQL và bản sao trên Valkey, nếu không token sẽ bị từ chối.
func (ti *TokenIssuer) Issue(user domain.User) (string, error) {
	return ti.IssueWithCapabilities(user, nil)
}

// IssueWithCapabilities phát hành access token kèm danh sách quyền hiệu lực.
//
// `caps` là phương án DỰ PHÒNG cho Gateway/BFF khi không đọc được bản sao
// quyền trên Valkey. Danh sách phải đã được lọc theo đủ ba tầng (toàn cây,
// nút tổ chức, tài khoản) và đã áp dụng cơ chế khoá module.
//
// `caps` rỗng thì claim `caps` không được ghi vào token. Khi đó Gateway chỉ
// dựa vào bản sao Valkey.
func (ti *TokenIssuer) IssueWithCapabilities(user domain.User, caps []string) (string, error) {
	now := ti.clock.Now()
	claims := TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			Issuer:    tokenIssuer,
			Audience:  jwt.ClaimStrings{tokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(accessTokenTTL)),
		},
		TreeID:             user.TreeID,
		OrgNodeID:          user.OrgNodeID,
		OrgPath:            user.OrgPath,
		Level:              user.Level,
		LevelCode:          user.LevelCode,
		DepartmentFunction: user.DepartmentFunction,
		TokenVersion:       user.TokenVersion,
		Email:              user.Email,
		Caps:               caps,
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(ti.secret)
	if err != nil {
		return "", fmt.Errorf("ký token: %w", err)
	}
	return signed, nil
}

// Parse xác minh chữ ký, issuer, audience và hạn, rồi trả user_id. Mọi lỗi đều trả ErrSessionInvalid.
func (ti *TokenIssuer) Parse(raw string) (string, error) {
	claims, err := ti.ParseClaims(raw)
	if err != nil {
		return "", err
	}
	return claims.Subject, nil
}

// ParseClaims xác minh token và trả toàn bộ claim. Mọi lỗi đều trả ErrSessionInvalid.
func (ti *TokenIssuer) ParseClaims(raw string) (TokenClaims, error) {
	var claims TokenClaims
	_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
		return ti.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
		jwt.WithIssuedAt(),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(ti.clock.Now),
	)
	if err != nil {
		return TokenClaims{}, fmt.Errorf("xác minh token: %w", ErrSessionInvalid)
	}
	if !isUUID(claims.Subject) {
		return TokenClaims{}, fmt.Errorf("token thiếu user_id hợp lệ: %w", ErrSessionInvalid)
	}
	return claims, nil
}
