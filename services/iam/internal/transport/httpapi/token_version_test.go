package httpapi

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// dongHoGoc là đồng hồ cố định cho test, không phụ thuộc thời gian thực.
type dongHoGoc struct{ now time.Time }

func (d dongHoGoc) Now() time.Time { return d.now }

// TestTokenPhatHan_TokenVersionTrongClaim kiểm tra claim `token_version` được
// đặt vào access token đúng bằng giá trị của hồ sơ.
//
// Đây là hợp đồng với Gateway/BFF: Gateway đọc claim này rồi so với giá trị
// đang hiệu lực trong Valkey để quyết định có thu hồi phiên hay không.
func TestTokenPhatHan_TokenVersionTrongClaim(t *testing.T) {
	clk := dongHoGoc{now: time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC)}
	issuer, err := NewTokenIssuer("khoa-ky-thu-nghiem-cho-iam-token-version-0123", clk)
	if err != nil {
		t.Fatalf("khởi tạo bộ phát token: %v", err)
	}

	hoSo := domain.User{
		ID:                 "01a22b72-1111-2222-3333-444455556666",
		TreeID:             1,
		OrgNodeID:          1,
		OrgPath:            "t1",
		Level:              4,
		LevelCode:          "L4",
		DepartmentFunction: domain.DepartmentSales,
		TokenVersion:       3,
	}

	raw, err := issuer.Issue(hoSo)
	if err != nil {
		t.Fatalf("phát token: %v", err)
	}
	claims, err := issuer.ParseClaims(raw)
	if err != nil {
		t.Fatalf("xác minh token: %v", err)
	}
	if claims.TokenVersion != 3 {
		t.Errorf("claim token_version = %d, mong đợi 3", claims.TokenVersion)
	}
}

// TestTokenPhatHan_TokenVersionBangKhongPhaiBiBoOmit kiểm tra claim
// `token_version` bằng 0 vẫn xuất hiện trong token.
//
// Gateway dùng `omitempty` trong cấu trúc claim của mình, nên nếu IAM cũng bỏ
// qua giá trị 0 thì token sẽ không mang claim nào. Gateway coi token không có
// claim là phiên bình thường, nên hành vi vẫn đúng — nhưng để hai bên hiểu
// nhau rõ ràng, IAM luôn phát claim kể cả khi bằng 0.
func TestTokenPhatHan_TokenVersionBangKhongPhaiBiBoOmit(t *testing.T) {
	clk := dongHoGoc{now: time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC)}
	issuer, err := NewTokenIssuer("khoa-ky-thu-nghiem-cho-iam-token-version-0123", clk)
	if err != nil {
		t.Fatalf("khởi tạo bộ phát token: %v", err)
	}

	hoSo := domain.User{ID: "01a22b72-1111-2222-3333-444455556666", Level: 6}
	raw, err := issuer.Issue(hoSo)
	if err != nil {
		t.Fatalf("phát token: %v", err)
	}
	claims, err := issuer.ParseClaims(raw)
	if err != nil {
		t.Fatalf("xác minh token: %v", err)
	}
	if claims.TokenVersion != 0 {
		t.Errorf("claim token_version = %d, mong đợi 0", claims.TokenVersion)
	}
	// Token phải chứa khoá claim `token_version` trong phần payload.
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		t.Fatalf("token không đúng cấu trúc JWT: %q", raw)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("giải mã payload token: %v", err)
	}
	if !strings.Contains(string(payload), `"token_version"`) {
		t.Errorf("payload token phải chứa khoá claim token_version, nhận: %s", payload)
	}
}
