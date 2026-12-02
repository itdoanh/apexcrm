package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// TestThongBaoDatMatKhau_LuuDongDauYen kiểm tra trọn vẹn luồng yêu cầu
// "sau khi đăng ký được phê duyệt thành công thì tự động có thông báo đặt
// mật khẩu mới bấm vào ra trang đặt mật khẩu".
//
// Luồng kiểm tra:
//  1. Cấp quản lý tạo link mời cho nhân sự mới.
//  2. Nhân sự đăng ký bằng Google qua link mời.
//  3. Cấp quản lý phê duyệt và kích hoạt hồ sơ.
//  4. Hệ thống phát sự kiện `crm.iam.password_setup_required` kèm
//     `action_url` trỏ tới trang đặt mật khẩu có token.
//  5. Dùng token đó đặt mật khẩu.
//  6. Tài khoản đăng nhập được bằng email + mật khẩu.
//
// Bước 4 và 5 là phần cốt lõi: nếu sự kiện không phát ra hoặc `action_url`
// không mang token thì nhân sự không đặt được mật khẩu và không đăng nhập
// được bằng tài khoản.
func TestThongBaoDatMatKhau_LuuDongDauYen(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	ceoToken := e.loginToken(t, "token-ceo")

	// Bước 1: cấp quản lý tạo link mời cho nhân sự mới.
	invite := e.createInvite(t, ceoToken, 1, domain.DepartmentSales, 6)

	// Bước 2: nhân sự đăng ký bằng Google qua link mời.
	nv := e.accept(t, "token-nv", invite)

	// Bước 3: cấp quản lý phê duyệt và kích hoạt hồ sơ.
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/approve-step1", ceoToken, map[string]any{
		"level": 6, "activate_directly": true,
	}).expectStatus(t, http.StatusOK)

	// Bước 4: hệ thống phát sự kiện kèm đường dẫn hành động.
	actionURL := e.passwordSetupActionURL(t, nv.ID)
	if actionURL == "" {
		t.Fatal("phải phát sự kiện đặt mật khẩu khi hồ sơ được kích hoạt")
	}
	if !strings.Contains(actionURL, "/setup-password?token=") {
		t.Fatalf("action_url phải trỏ tới trang đặt mật khẩu kèm token, nhận %q", actionURL)
	}
	// Đường dẫn phải thuộc một trong hai cổng để người dùng bấm được.
	if !strings.HasPrefix(actionURL, "/crm/") && !strings.HasPrefix(actionURL, "/admin/") {
		t.Fatalf("action_url phải thuộc cổng CRM hoặc Admin, nhận %q", actionURL)
	}

	// Bước 5: dùng token đặt mật khẩu.
	secret := e.setupPasswordToken(t, nv.ID)
	e.call(t, http.MethodPost, "/api/v1/auth/setup-password", "", map[string]string{
		"token": secret, "password": matKhauNhanSu,
	}).expectStatus(t, http.StatusOK)

	// Bước 6: đăng nhập được bằng email + mật khẩu.
	e.call(t, http.MethodPost, "/api/v1/auth/login-password", "", map[string]string{
		"email": "nv@apex.test", "password": matKhauNhanSu,
	}).expectStatus(t, http.StatusOK)
}

// TestThongBaoDatMatKhau_KhongPhatKhiDaCoMatKhau kiểm tra hồ sơ đã có mật
// khẩu thì không phát thông báo đặt mật khẩu nữa.
//
// Lý do: nhân sự đã có cách đăng nhập bằng mật khẩu rồi. Gửi thông báo lặp
// lại chỉ gây nhiễu, và mở ra nhiều link đặt mật khẩu đang có hiệu lực.
func TestThongBaoDatMatKhau_KhongPhatKhiDaCoMatKhau(t *testing.T) {
	e := newEnv(t)
	tree, _ := e.provisionCEO(t)
	ctx := context.Background()

	// HR phải tồn tại thì mới cho nghỉ việc và tái tuyển dụng được.
	nodeHR, err := e.svc.CreateNode(ctx, tree.ID, "t1.n4", "Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	ceoToken := e.loginToken(t, "token-ceo")
	hrInvite := e.createInvite(t, ceoToken, nodeHR.ID, domain.DepartmentHR, 4)
	hr := e.accept(t, "token-nv", hrInvite)
	e.call(t, http.MethodPost, "/api/v1/users/"+hr.ID+"/approve-step1", ceoToken, map[string]any{
		"level": 4, "activate_directly": true,
	}).expectStatus(t, http.StatusOK)
	hrToken := e.loginToken(t, "token-nv")

	// Nhân sự mới qua link mời của HR, được duyệt và kích hoạt: có thông báo.
	nvInvite := e.createInvite(t, hrToken, nodeHR.ID, domain.DepartmentSales, 6)
	nv := e.accept(t, "token-la", nvInvite)
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/approve-step1", hrToken, map[string]any{
		"level": 6, "activate_directly": false,
	}).expectStatus(t, http.StatusOK)
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/activate", hrToken, nil).
		expectStatus(t, http.StatusOK)

	secret := e.setupPasswordToken(t, nv.ID)
	e.call(t, http.MethodPost, "/api/v1/auth/setup-password", "", map[string]string{
		"token": secret, "password": matKhauNhanSu,
	}).expectStatus(t, http.StatusOK)

	// Đếm sự kiện trước khi tái kích hoạt.
	before := e.countPasswordSetupEvents(t, nv.ID)
	if before == 0 {
		t.Fatal("phải có ít nhất một sự kiện đặt mật khẩu sau khi kích hoạt")
	}

	// Tái kích hoạt hồ sơ đã có mật khẩu: không được phát thêm sự kiện.
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/deactivate", hrToken, nil).
		expectStatus(t, http.StatusOK)
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/reactivate", hrToken, map[string]any{
		"level": 6, "department_function": domain.DepartmentSales,
	}).expectStatus(t, http.StatusOK)

	after := e.countPasswordSetupEvents(t, nv.ID)
	if after != before {
		t.Errorf("hồ sơ đã có mật khẩu thì không được phát thêm thông báo: %d -> %d",
			before, after)
	}
}

// passwordSetupActionURL đọc `action_url` của sự kiện đặt mật khẩu gần nhất.
func (e *env) passwordSetupActionURL(t *testing.T, userID string) string {
	t.Helper()
	var raw []byte
	err := e.db().QueryRow(context.Background(),
		`SELECT payload FROM outbox_events
		  WHERE topic = 'crm.iam.password_setup_required'
		    AND payload::jsonb -> 'payload' ->> 'user_id' = $1
		  ORDER BY id DESC LIMIT 1`, userID).Scan(&raw)
	if err != nil {
		t.Fatalf("đọc sự kiện đặt mật khẩu: %v", err)
	}
	var env struct {
		Payload struct {
			ActionURL string `json:"action_url"`
		} `json:"payload"`
	}
	if err := unmarshalJSON(raw, &env); err != nil {
		t.Fatalf("giải mã sự kiện: %v", err)
	}
	return env.Payload.ActionURL
}

// countPasswordSetupEvents đếm số sự kiện đặt mật khẩu của một hồ sơ.
func (e *env) countPasswordSetupEvents(t *testing.T, userID string) int {
	t.Helper()
	var count int
	err := e.db().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM outbox_events
		  WHERE topic = 'crm.iam.password_setup_required'
		    AND payload::jsonb -> 'payload' ->> 'user_id' = $1`, userID).Scan(&count)
	if err != nil {
		t.Fatalf("đếm sự kiện đặt mật khẩu: %v", err)
	}
	return count
}
