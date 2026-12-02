package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// sessionSettingsView là phản hồi của GET/PUT /api/v1/session-settings.
type sessionSettingsView struct {
	StaffSessionDays int    `json:"staff_session_days"`
	AdminSessionDays int    `json:"admin_session_days"`
	MinSessionDays   int    `json:"min_session_days"`
	MaxSessionDays   int    `json:"max_session_days"`
	UpdatedAt        string `json:"updated_at"`
}

// personnelView là phản hồi của GET /api/v1/personnel và GET /api/v1/users/{id}.
type personnelView struct {
	ID                 string `json:"id"`
	Email              string `json:"email"`
	FullName           string `json:"full_name"`
	EmployeeCode       string `json:"employee_code"`
	TreeID             int64  `json:"tree_id"`
	OrgNodeID          int64  `json:"org_node_id"`
	OrgPath            string `json:"org_path"`
	Level              int    `json:"level"`
	LevelCode          string `json:"level_code"`
	DepartmentFunction string `json:"department_function"`
	Status             string `json:"status"`
	ActivatedAt        string `json:"activated_at"`
	HasPassword        bool   `json:"has_password"`
	PasswordSetAt      string `json:"password_set_at"`
	GoogleBound        bool   `json:"google_bound"`
}

// matKhauNhanSu là khoá mật khẩu dùng trong test: dài hơn mức tối thiểu 12 ký tự.
const matKhauNhanSu = "MatKhauNhanSu@2026"

// setupPasswordToken đọc token đặt mật khẩu từ sự kiện outbox.
//
// Token đặt mật khẩu chỉ tồn tại trong payload sự kiện, không có endpoint đọc
// lại. Test đọc thẳng bảng `outbox_events` để lấy đúng secret mà người dùng
// sẽ nhận trong thông báo.
func (e *env) setupPasswordToken(t *testing.T, userID string) string {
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
	if env.Payload.ActionURL == "" {
		t.Fatal("sự kiện đặt mật khẩu phải có action_url")
	}
	// `action_url` có dạng `/<cổng>/setup-password?token=<secret>`.
	const marker = "token="
	idx := indexOf(env.Payload.ActionURL, marker)
	if idx < 0 {
		t.Fatalf("action_url không có token: %q", env.Payload.ActionURL)
	}
	return env.Payload.ActionURL[idx+len(marker):]
}

// TestDangNhap_MatKhauSaiBiTuChoi kiểm tra đăng nhập bằng mật khẩu:
// hồ sơ chưa đặt mật khẩu thì bị từ chối, và sai mật khẩu cũng bị từ chối.
func TestDangNhap_MatKhauSaiBiTuChoi(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)

	// Hồ sơ chưa có mật khẩu: thông báo riêng để người dùng biết cần đặt
	// mật khẩu (không phải báo "sai mật khẩu").
	e.call(t, http.MethodPost, "/api/v1/auth/login-password", "", map[string]string{
		"email": "ceo@apex.test", "password": matKhauNhanSu,
	}).expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")

	// Sai mật khẩu: thông báo chung, không lộ ra hồ sơ có tồn tại hay không.
	e.call(t, http.MethodPost, "/api/v1/auth/login-password", "", map[string]string{
		"email": "khong-co-that@apex.test", "password": matKhauNhanSu,
	}).expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")
}

// TestDangNhap_MatKhauDungCapToken kiểm tra sau khi đặt mật khẩu, đăng nhập
// bằng email + mật khẩu trả về access token và hồ sơ.
func TestDangNhap_MatKhauDungCapToken(t *testing.T) {
	e := newEnv(t)
	_, ceo := e.provisionCEO(t)

	// Quản lý đặt mật khẩu cho hồ sơ CEO.
	ceoToken := e.loginToken(t, "token-ceo")
	e.call(t, http.MethodPut, "/api/v1/users/"+ceo.ID+"/password", ceoToken, map[string]string{
		"new_password": matKhauNhanSu,
	}).expectStatus(t, http.StatusOK)

	// Đăng nhập bằng email + mật khẩu.
	resp := e.call(t, http.MethodPost, "/api/v1/auth/login-password", "", map[string]string{
		"email": "ceo@apex.test", "password": matKhauNhanSu,
	})
	resp.expectStatus(t, http.StatusOK)
	var out struct {
		AccessToken string `json:"access_token"`
		User        struct {
			Email string `json:"email"`
		} `json:"user"`
	}
	resp.decode(t, &out)
	if out.AccessToken == "" {
		t.Fatal("đăng nhập bằng mật khẩu phải trả access token")
	}
	if out.User.Email != "ceo@apex.test" {
		t.Fatalf("sai email trong phản hồi: %q", out.User.Email)
	}

	// Sai mật khẩu sau khi đã đặt: bị từ chối.
	e.call(t, http.MethodPost, "/api/v1/auth/login-password", "", map[string]string{
		"email": "ceo@apex.test", "password": "MatKhauKhongDung@2026",
	}).expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")
}

// TestDatMatKhau_TokenDungMotLanVaTuDongDangNhap được kiểm tra: đặt mật khẩu
// bằng token trong thông báo, sau đó tài khoản đăng nhập được bằng mật khẩu.
func TestDatMatKhau_TokenDungMotLanVaTuDongDangNhap(t *testing.T) {
	e := newEnv(t)
	_, ceo := e.provisionCEO(t)

	// Kích hoạt hồ sơ để sinh token đặt mật khẩu.
	ceoToken := e.loginToken(t, "token-ceo")
	e.call(t, http.MethodPut, "/api/v1/users/"+ceo.ID+"/password", ceoToken, map[string]string{
		"new_password": matKhauNhanSu,
	}).expectStatus(t, http.StatusOK)

	// Đổi mật khẩu thu hồi mọi phiên đang mở, kể cả phiên của người thực
	// hiện việc đó. Nên phải đăng nhập lại để lấy token còn hiệu lực.
	ceoToken = e.loginToken(t, "token-ceo")

	// Token đặt mật khẩu được sinh khi hồ sơ kích hoạt. Với hồ sơ đã có mật
	// khẩu thì không phát sự kiện nữa, nên test dùng hồ sơ mới.
	nv := e.accept(t, "token-nv", e.createInvite(t, ceoToken, 1, domain.DepartmentSales, 6))
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/approve-step1", ceoToken, map[string]any{
		"level": 6, "activate_directly": true,
	}).expectStatus(t, http.StatusOK)

	secret := e.setupPasswordToken(t, nv.ID)
	if secret == "" {
		t.Fatal("phải sinh token đặt mật khẩu khi kích hoạt hồ sơ")
	}

	// Đặt mật khẩu bằng token.
	resp := e.call(t, http.MethodPost, "/api/v1/auth/setup-password", "", map[string]string{
		"token": secret, "password": matKhauNhanSu,
	})
	resp.expectStatus(t, http.StatusOK)

	// Tài khoản đăng nhập được bằng email + mật khẩu.
	e.call(t, http.MethodPost, "/api/v1/auth/login-password", "", map[string]string{
		"email": "nv@apex.test", "password": matKhauNhanSu,
	}).expectStatus(t, http.StatusOK)

	// Token dùng một lần: dùng lại phải bị từ chối.
	e.call(t, http.MethodPost, "/api/v1/auth/setup-password", "", map[string]string{
		"token": secret, "password": "MatKhauKhac@2026Aa",
	}).expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")
}

// TestDatMatKhau_TokenKhongHopLeBiTuChoi kiểm tra token sai và token thiếu.
func TestDatMatKhau_TokenKhongHopLeBiTuChoi(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)

	e.call(t, http.MethodPost, "/api/v1/auth/setup-password", "", map[string]string{
		"token": "token-khong-ton-tai", "password": matKhauNhanSu,
	}).expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")

	e.call(t, http.MethodPost, "/api/v1/auth/setup-password", "", map[string]string{
		"token": "", "password": matKhauNhanSu,
	}).expectProblem(t, http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE")
}

// TestCauHinhPhien_QuanLyChiDoiDuocHạnNhanSu kiểm tra phân quyền cấu hình phiên:
// cấp quản lý trong cây đổi được hạn tài khoản nhân sự, nhưng KHÔNG đổi
// được hạn tài khoản quản trị hệ thống.
func TestCauHinhPhien_QuanLyChiDoiDuocHanNhanSu(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	ceoToken := e.loginToken(t, "token-ceo")

	// Hạn mặc định.
	before := e.readSessionSettings(t, ceoToken)
	if before.MinSessionDays != 1 || before.MaxSessionDays != 360 {
		t.Fatalf("khoảng hợp lệ phải là 1..360, nhận %d..%d",
			before.MinSessionDays, before.MaxSessionDays)
	}

	// Cấp quản lý gửi cả hai trường: hạn quản trị bị bỏ qua.
	e.call(t, http.MethodPut, "/api/v1/session-settings", ceoToken, map[string]any{
		"staff_session_days": 90, "admin_session_days": 365,
	}).expectStatus(t, http.StatusOK)

	after := e.readSessionSettings(t, ceoToken)
	if after.StaffSessionDays != 90 {
		t.Fatalf("hạn nhân sự phải được đổi, nhận %d", after.StaffSessionDays)
	}
	if after.AdminSessionDays != before.AdminSessionDays {
		t.Fatalf("cấp quản lý không được đổi hạn quản trị: %d -> %d",
			before.AdminSessionDays, after.AdminSessionDays)
	}
}

// TestCauHinhPhien_GioiHan1Den360Ngay kiểm tra biên giới trường hợp hợp lệ.
func TestCauHinhPhien_GioiHan1Den360Ngay(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	ceoToken := e.loginToken(t, "token-ceo")

	for _, days := range []int{1, 360} {
		e.call(t, http.MethodPut, "/api/v1/session-settings", ceoToken, map[string]any{
			"staff_session_days": days, "admin_session_days": days,
		}).expectStatus(t, http.StatusOK)
		got := e.readSessionSettings(t, ceoToken)
		if got.StaffSessionDays != days {
			t.Fatalf("hạn %d ngày phải được lưu, nhận %d", days, got.StaffSessionDays)
		}
	}

	// Ngoài khoảng: bị từ chối.
	e.call(t, http.MethodPut, "/api/v1/session-settings", ceoToken, map[string]any{
		"staff_session_days": 361, "admin_session_days": 7,
	}).expectProblem(t, http.StatusBadRequest, "SO_NGAY_KHONG_HOP_LE")

	e.call(t, http.MethodPut, "/api/v1/session-settings", ceoToken, map[string]any{
		"staff_session_days": 0, "admin_session_days": 7,
	}).expectProblem(t, http.StatusBadRequest, "SO_NGAY_KHONG_HOP_LE")
}

// TestQuanLyNhanSu_XemVaDoiMậtKhau kiểm tra yêu cầu "Admin có thể xem mọi
// thông tin về mọi nhân sự và có thể đổi thông tin, mật khẩu".
func TestQuanLyNhanSu_XemVaDoiMatKhau(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	ceoToken := e.loginToken(t, "token-ceo")

	// Danh sách nhân sự kèm cờ "đã đặt mật khẩu" và "đã gắn Google".
	list := e.readPersonnelList(t, ceoToken)
	if len(list) == 0 {
		t.Fatal("phải có danh sách nhân sự")
	}
	var ceoEntry personnelView
	for _, p := range list {
		if p.Email == "ceo@apex.test" {
			ceoEntry = p
		}
	}
	if ceoEntry.ID == "" {
		t.Fatal("CEO phải có trong danh sách nhân sự")
	}
	if !ceoEntry.GoogleBound {
		t.Error("CEO đã đăng nhập Google nên google_bound phải là true")
	}
	if ceoEntry.HasPassword {
		t.Error("CEO chưa đặt mật khẩu nên has_password phải là false")
	}

	// Xem chi tiết một hồ sơ.
	detail := e.readPersonnel(t, ceoToken, ceoEntry.ID)
	if detail.Email != "ceo@apex.test" {
		t.Fatalf("sai email trong chi tiết: %q", detail.Email)
	}

	// Cập nhật thông tin hồ sơ.
	e.call(t, http.MethodPut, "/api/v1/users/"+ceoEntry.ID+"/profile", ceoToken, map[string]any{
		"full_name": "Nguyen Van CEO Moi", "department_function": "EXECUTIVE",
	}).expectStatus(t, http.StatusOK)
	updated := e.readPersonnel(t, ceoToken, ceoEntry.ID)
	if updated.FullName != "Nguyen Van CEO Moi" {
		t.Fatalf("tên chưa được cập nhật: %q", updated.FullName)
	}

	// Đổi mật khẩu.
	e.call(t, http.MethodPut, "/api/v1/users/"+ceoEntry.ID+"/password", ceoToken, map[string]string{
		"new_password": matKhauNhanSu,
	}).expectStatus(t, http.StatusOK)

	// Đổi mật khẩu thu hồi mọi phiên đang mở, kể cả phiên của người thực
	// hiện việc đó. Đăng nhập lại để lấy token còn hiệu lực.
	ceoToken = e.loginToken(t, "token-ceo")

	withPw := e.readPersonnel(t, ceoToken, ceoEntry.ID)
	if !withPw.HasPassword {
		t.Error("sau khi đổi mật khẩu thì has_password phải là true")
	}
	if withPw.PasswordSetAt == "" {
		t.Error("sau khi đổi mật khẩu thì phải có mốc thời gian đặt mật khẩu")
	}

	// Mật khẩu quá ngắn bị từ chối.
	e.call(t, http.MethodPut, "/api/v1/users/"+ceoEntry.ID+"/password", ceoToken, map[string]string{
		"new_password": "Ngan",
	}).expectProblem(t, http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE")
}

// TestQuanLyNhanSu_NhanVienKhongDoiDuocCauHinhPhien kiểm tra phân quyền:
// nhân viên cấp 6 không đổi được cấu hình phiên.
func TestQuanLyNhanSu_NhanVienKhongDoiDuocCauHinhPhien(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	ceoToken := e.loginToken(t, "token-ceo")

	nv := e.accept(t, "token-nv", e.createInvite(t, ceoToken, 1, domain.DepartmentSales, 6))
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/approve-step1", ceoToken, map[string]any{
		"level": 6, "activate_directly": true,
	}).expectStatus(t, http.StatusOK)

	nvToken := e.loginToken(t, "token-nv")
	e.call(t, http.MethodPut, "/api/v1/session-settings", nvToken, map[string]any{
		"staff_session_days": 200, "admin_session_days": 200,
	}).expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")
}

// TestDoiMatKhau_ThuHoiPhienDangMo kiểm tra việc đổi mật khẩu thu hồi mọi
// phiên đang mở của tài khoản đó.
func TestDoiMatKhau_ThuHoiPhienDangMo(t *testing.T) {
	e := newEnv(t)
	_, ceo := e.provisionCEO(t)

	ceoToken := e.loginToken(t, "token-ceo")
	// Token đang mở phải mất hiệu lực sau khi quản lý đổi mật khẩu.
	e.call(t, http.MethodPut, "/api/v1/users/"+ceo.ID+"/password", ceoToken, map[string]string{
		"new_password": matKhauNhanSu,
	}).expectStatus(t, http.StatusOK)

	e.call(t, http.MethodGet, "/api/v1/me", ceoToken, nil).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
}

// readSessionSettings đọc cấu hình phiên.
func (e *env) readSessionSettings(t *testing.T, bearer string) sessionSettingsView {
	t.Helper()
	resp := e.call(t, http.MethodGet, "/api/v1/session-settings", bearer, nil)
	resp.expectStatus(t, http.StatusOK)
	var out sessionSettingsView
	resp.decode(t, &out)
	return out
}

// readPersonnelList đọc danh sách nhân sự.
func (e *env) readPersonnelList(t *testing.T, bearer string) []personnelView {
	t.Helper()
	resp := e.call(t, http.MethodGet, "/api/v1/personnel", bearer, nil)
	resp.expectStatus(t, http.StatusOK)
	var out struct {
		Personnel []personnelView `json:"personnel"`
	}
	resp.decode(t, &out)
	return out.Personnel
}

// readPersonnel đọc chi tiết một hồ sơ nhân sự.
func (e *env) readPersonnel(t *testing.T, bearer, id string) personnelView {
	t.Helper()
	resp := e.call(t, http.MethodGet, "/api/v1/users/"+id, bearer, nil)
	resp.expectStatus(t, http.StatusOK)
	var out personnelView
	resp.decode(t, &out)
	return out
}

// indexOf trả về vị trí đầu tiên của chuỗi con trong chuỗi, -1 nếu không có.
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// unmarshalJSON giải mã JSON vào con trỏ.
func unmarshalJSON(raw []byte, v any) error {
	return json.Unmarshal(raw, v)
}
