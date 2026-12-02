// Package devauth cung cap co dang nhup phat trien cho IAM.
//
// Co dang nhup nay KHONG phai mock: no van chay qua day use case that
// (`LoginWithGoogle`) va van cap access token JWT that Gateway xac minh
// binh thuong. Khac biet duy nhat la nguon danh tinh la con so trong he
// thong thay vi Google ID token.
//
// Co nay chi bat khi bien `IAM_DEV_LOGIN_ENABLED` duoc dat bang `true`. Mac
// dinh tat. Trong moi truong that bien nay phai khong duoc bat, neu bat thi
// bat ky ai cung co the lay token cua mot tai khoan ACTIVE trong he thong.
package devauth

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// EnvEnable la bien moi truong bat co dang nhup phat trien.
const EnvEnable = "IAM_DEV_LOGIN_ENABLED"

// EnvInsecureCookie la bien moi truong tat thuoc tinh `Secure` cua cookie
// refresh token.
//
// Chi dung ở môi trường phát triển chạy HTTP thuần (không có TLS). Cookie
// `Secure` bị trình duyệt bỏ qua trên kết nối không mã hoá, nên nếu bật
// `Secure` ở môi trường phát triển thì refresh token sẽ không bao giờ được
// gửi lại và phiên sẽ hết hạn sau 15 phút.
//
// Môi trường thật phải để biến này không tồn tại.
const EnvInsecureCookie = "IAM_REFRESH_COOKIE_INSECURE"

// InsecureCookie cho biết có tắt thuoc tinh `Secure` cua cookie refresh
// token hay khong.
//
// Chi khi bien moi truong mang gia tri `true` (khong phan biet hoa thuong)
// thi moi tat. Moi truong that phai bao dam bien nay khong ton tai.
func InsecureCookie(lookup func(string) string) bool {
	return strings.EqualFold(strings.TrimSpace(lookup(EnvInsecureCookie)), "true")
}

// Enabled cho biet co dang nhup phat trien dang bat hay khong.
//
// Chi khi bien moi truong mang gia tri `true` (khong phan biet hoa thuong)
// thi moi bat. Moi truong that phai bao dam bien nay khong ton tai.
func Enabled(lookup func(string) string) bool {
	return strings.EqualFold(strings.TrimSpace(lookup(EnvEnable)), "true")
}

// ProfileFor tra ve ho so gia lap cho mot email da duoc khoi tao trong he
// thong.
//
// `Sub` duoc sinh tu email de o dinh giua cac lan chay. He thong kiem tra
// `google_sub` truoc, roi `email` — ca hai deu khop hon so voi ho so thuong.
func ProfileFor(email string) (domain.GoogleProfile, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return domain.GoogleProfile{}, errors.New("thieu email de dang nhup phat trien")
	}
	if !strings.Contains(email, "@") {
		return domain.GoogleProfile{}, fmt.Errorf("email %q khong hop le", email)
	}
	return domain.GoogleProfile{
		Sub:           "dev:" + email,
		Email:         email,
		FullName:      "",
		EmailVerified: true,
	}, nil
}

// Warn ghi canh bao ra stderr khi co dang nhup phat trien dang bat.
//
// Dung khi khoi dong service de nguoi van hanh biet he thong dang mo co
// dang nhup khong can Google.
func Warn(w *os.File) {
	fmt.Fprintf(w, "CANH BAO: co dang nhup phat trien dang BAT (%s=true). "+
		"Moi truong that khong duoc bat bien nay.\n", EnvEnable)
}
