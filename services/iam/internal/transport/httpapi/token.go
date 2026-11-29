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
}

// Issue phát hành access token cho người dùng. Claim sub là user_id, kèm cây, cấp và nhánh tổ chức.
func (ti *TokenIssuer) Issue(user domain.User) (string, error) {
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
