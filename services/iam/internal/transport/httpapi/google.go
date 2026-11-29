package httpapi

import (
	"context"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"google.golang.org/api/idtoken"
)

const googleVerifyTimeout = 10 * time.Second

// googleIssuers là các issuer hợp lệ của Google ID token theo tài liệu OpenID Connect của Google.
var googleIssuers = map[string]bool{
	"accounts.google.com":         true,
	"https://accounts.google.com": true,
}

// GoogleVerifier xác minh Google ID token và trả hồ sơ đã xác minh.
type GoogleVerifier interface {
	Verify(ctx context.Context, idToken string) (domain.GoogleProfile, error)
}

type googleIDTokenVerifier struct {
	clientID string
}

// NewGoogleVerifier tạo bộ xác minh dùng chứng chỉ công khai của Google và kiểm tra audience bằng clientID.
func NewGoogleVerifier(clientID string) GoogleVerifier {
	return googleIDTokenVerifier{clientID: clientID}
}

// Verify kiểm tra chữ ký, audience, hạn và issuer của token. Mọi lỗi đều trả ErrTokenInvalid.
func (v googleIDTokenVerifier) Verify(ctx context.Context, raw string) (domain.GoogleProfile, error) {
	ctx, cancel := context.WithTimeout(ctx, googleVerifyTimeout)
	defer cancel()
	payload, err := idtoken.Validate(ctx, raw, v.clientID)
	if err != nil {
		return domain.GoogleProfile{}, fmt.Errorf("%w: %w", ErrTokenInvalid, err)
	}
	return profileFromClaims(payload.Issuer, payload.Subject, payload.Claims)
}

// profileFromClaims lấy hồ sơ từ claim đã có chữ ký hợp lệ. Thư viện Google không kiểm tra issuer nên phải kiểm ở đây.
func profileFromClaims(issuer, sub string, claims map[string]any) (domain.GoogleProfile, error) {
	if !googleIssuers[issuer] {
		return domain.GoogleProfile{}, fmt.Errorf("issuer %q không phải Google: %w", issuer, ErrTokenInvalid)
	}
	if sub == "" {
		return domain.GoogleProfile{}, fmt.Errorf("token thiếu sub: %w", ErrTokenInvalid)
	}
	email, _ := claims["email"].(string)
	if email == "" || !emailVerified(claims["email_verified"]) {
		return domain.GoogleProfile{}, fmt.Errorf("email chưa được Google xác minh: %w", ErrTokenInvalid)
	}
	name, _ := claims["name"].(string)
	return domain.GoogleProfile{
		Sub:           sub,
		Email:         email,
		FullName:      name,
		EmailVerified: true,
	}, nil
}

// emailVerified đọc claim email_verified. Google đôi khi trả giá trị dạng chuỗi "true".
func emailVerified(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "true"
	default:
		return false
	}
}
