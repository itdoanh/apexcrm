package httpapi

import (
	"errors"
	"fmt"
	"time"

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

// Issue phát hành access token cho người dùng. Claim sub là user_id.
func (ti *TokenIssuer) Issue(userID string) (string, error) {
	now := ti.clock.Now()
	claims := jwt.RegisteredClaims{
		Subject:   userID,
		Issuer:    tokenIssuer,
		Audience:  jwt.ClaimStrings{tokenAudience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(accessTokenTTL)),
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(ti.secret)
	if err != nil {
		return "", fmt.Errorf("ký token: %w", err)
	}
	return signed, nil
}

// Parse xác minh chữ ký, issuer, audience và hạn, rồi trả user_id. Mọi lỗi đều trả ErrSessionInvalid.
func (ti *TokenIssuer) Parse(raw string) (string, error) {
	var claims jwt.RegisteredClaims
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
		return "", fmt.Errorf("xác minh token: %w", ErrSessionInvalid)
	}
	if !isUUID(claims.Subject) {
		return "", fmt.Errorf("token thiếu user_id hợp lệ: %w", ErrSessionInvalid)
	}
	return claims.Subject, nil
}
