package httpapi

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testSecret = "khoa-jwt-kiem-thu-dung-chung-voi-iam-0123456789" // gitleaks:allow khóa giả dùng cho test
	testUser   = "11111111-1111-4111-8111-111111111111"
)

// fixedClock là đồng hồ cố định để kiểm tra hạn token ổn định.
type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func validClaims(now time.Time) TokenClaims {
	return TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   testUser,
			Issuer:    tokenIssuer,
			Audience:  jwt.ClaimStrings{tokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
		TreeID:             1,
		OrgNodeID:          5,
		OrgPath:            "org_1.org_2",
		Level:              6,
		DepartmentFunction: "SALES",
	}
}

func signToken(t *testing.T, claims TokenClaims, secret string) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("ký token: %v", err)
	}
	return s
}

func TestParseActorAcceptsIAMToken(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	tv, err := NewTokenVerifier(testSecret, fixedClock{now})
	if err != nil {
		t.Fatalf("tạo bộ xác minh: %v", err)
	}
	actor, err := tv.ParseActor(signToken(t, validClaims(now), testSecret))
	if err != nil {
		t.Fatalf("token hợp lệ bị từ chối: %v", err)
	}
	if actor.UserID != testUser || actor.TreeID != 1 || actor.OrgNodeID != 5 ||
		actor.OrgPath != "org_1.org_2" || actor.Level != 6 || actor.DepartmentFunction != "SALES" {
		t.Fatalf("claim không được dựng đúng: %+v", actor)
	}
}

func TestParseActorRejectsInvalidTokens(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	tv, err := NewTokenVerifier(testSecret, fixedClock{now})
	if err != nil {
		t.Fatalf("tạo bộ xác minh: %v", err)
	}

	cases := map[string]func() string{
		"sai khóa ký": func() string {
			return signToken(t, validClaims(now), "khoa-khac-hoan-toan-khong-khop-voi-iam-00000")
		},
		"hết hạn": func() string {
			c := validClaims(now)
			c.IssuedAt = jwt.NewNumericDate(now.Add(-2 * time.Hour))
			c.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Hour))
			return signToken(t, c, testSecret)
		},
		"sai issuer": func() string {
			c := validClaims(now)
			c.Issuer = "apexcrm-iam"
			return signToken(t, c, testSecret)
		},
		"sai audience": func() string {
			c := validClaims(now)
			c.Audience = jwt.ClaimStrings{"dich-vu-khac"}
			return signToken(t, c, testSecret)
		},
		"thiếu user_id": func() string {
			c := validClaims(now)
			c.Subject = ""
			return signToken(t, c, testSecret)
		},
		"user_id không phải UUID": func() string {
			c := validClaims(now)
			c.Subject = "khong-phai-uuid"
			return signToken(t, c, testSecret)
		},
		"thiếu exp": func() string {
			c := validClaims(now)
			c.ExpiresAt = nil
			return signToken(t, c, testSecret)
		},
		"iat ở tương lai": func() string {
			c := validClaims(now)
			c.IssuedAt = jwt.NewNumericDate(now.Add(time.Hour))
			return signToken(t, c, testSecret)
		},
		"chuỗi rác": func() string {
			return "khong.phai.jwt"
		},
	}
	for name, make := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := tv.ParseActor(make())
			if !errors.Is(err, ErrSessionInvalid) {
				t.Fatalf("mong đợi ErrSessionInvalid, nhận: %v", err)
			}
		})
	}
}

func TestNewTokenVerifierRequiresStrongSecret(t *testing.T) {
	if _, err := NewTokenVerifier("ngan", fixedClock{time.Now()}); err == nil {
		t.Fatal("khóa ngắn phải bị từ chối")
	}
	if _, err := NewTokenVerifier(testSecret, nil); err == nil {
		t.Fatal("thiếu đồng hồ phải bị từ chối")
	}
}
