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
	// adminTokenIssuer là issuer riêng của tài khoản System Admin.
	//
	// `docs/02` §1.1 yêu cầu JWT issuer của System Admin khác hoàn toàn với
	// tài khoản nghiệp vụ (`apex-iam`). Nhờ vậy Gateway/BFF phân biệt được
	// hai loại token, và token của một cổng không thể dùng cho cổng kia.
	adminTokenIssuer = "apex-admin-system"
	// adminTokenAudience là audience của access token System Admin.
	adminTokenAudience = "apex-admin-api"
	// adminAccessTokenTTL là thời gian sống của access token System Admin.
	//
	// Ngắn hơn token nghiệp vụ (15 phút) vì tài khoản quản trị có quyền
	// rộng hơn nhiều.
	adminAccessTokenTTL = 10 * time.Minute
)

// AdminTokenIssuer phát hành và xác minh access token JWT HS256 cho tài
// khoản System Admin.
//
// Khác với `TokenIssuer` của tài khoản nghiệp vụ: token này không mang cây
// tổ chức, không mang cấp bậc, không mang nhánh. System Admin nằm ngoài cây
// tổ chức, nên không có những thông tin đó.
type AdminTokenIssuer struct {
	secret []byte
	clock  service.Clock
}

// AdminTokenClaims là claim của access token System Admin.
type AdminTokenClaims struct {
	jwt.RegisteredClaims
	// Email là email đăng nhập, dùng cho nhật ký kiểm toán.
	Email string `json:"email"`
	// FullName là tên hiển thị.
	FullName string `json:"full_name"`
	// TokenVersion là số thứ tự phiên.
	//
	// Khi tài khoản bị khóa hoặc đổi mật khẩu, số này tăng, khiến mọi
	// token đã cấp mất hiệu lực.
	TokenVersion int64 `json:"token_version"`
	// IsSystemAdmin đánh dấu đây là token của System Admin.
	//
	// Trường này cho phép Gateway/BFF nhận biết loại tài khoản mà không
	// cần suy ra từ issuer.
	IsSystemAdmin bool `json:"is_system_admin"`
}

// NewAdminTokenIssuer tạo bộ phát hành token quản trị.
//
// Khóa ký phải có ít nhất 32 ký tự, giống hệt khóa của tài khoản nghiệp vụ:
// hai loại token dùng chung khóa để Gateway chỉ cần cấu hình một khóa.
func NewAdminTokenIssuer(secret string, clock service.Clock) (*AdminTokenIssuer, error) {
	if len(secret) < minSecretBytes {
		return nil, fmt.Errorf("khóa ký token quản trị phải có ít nhất %d ký tự", minSecretBytes)
	}
	if clock == nil {
		return nil, errors.New("thiếu đồng hồ để phát hành token quản trị")
	}
	return &AdminTokenIssuer{secret: []byte(secret), clock: clock}, nil
}

// Issue phát hành access token cho tài khoản System Admin.
func (ti *AdminTokenIssuer) Issue(admin domain.SystemAdmin) (string, error) {
	now := ti.clock.Now().UTC()
	claims := AdminTokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   admin.ID,
			Issuer:    adminTokenIssuer,
			Audience:  jwt.ClaimStrings{adminTokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(adminAccessTokenTTL)),
		},
		Email:         admin.Email,
		FullName:      admin.FullName,
		TokenVersion:  admin.TokenVersion,
		IsSystemAdmin: true,
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(ti.secret)
	if err != nil {
		return "", fmt.Errorf("ký token quản trị: %w", err)
	}
	return signed, nil
}

// ParseClaims xác minh chữ ký, issuer, audience và hạn, rồi trả toàn bộ claim.
//
// Mọi lỗi đều trả ErrSessionInvalid, không lộ chi tiết kỹ thuật ra ngoài.
func (ti *AdminTokenIssuer) ParseClaims(raw string) (AdminTokenClaims, error) {
	var claims AdminTokenClaims
	_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
		return ti.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(adminTokenIssuer),
		jwt.WithAudience(adminTokenAudience),
		jwt.WithIssuedAt(),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(ti.clock.Now),
	)
	if err != nil {
		return AdminTokenClaims{}, fmt.Errorf("xác minh token quản trị: %w", ErrSessionInvalid)
	}
	if !isUUID(claims.Subject) {
		return AdminTokenClaims{}, fmt.Errorf("token thiếu admin_id hợp lệ: %w", ErrSessionInvalid)
	}
	if !claims.IsSystemAdmin {
		return AdminTokenClaims{}, fmt.Errorf("token không phải của System Admin: %w", ErrSessionInvalid)
	}
	return claims, nil
}
