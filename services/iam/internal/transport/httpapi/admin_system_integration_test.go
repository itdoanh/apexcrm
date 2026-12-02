package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/totp"
	"github.com/apexfintech/crm/services/iam/internal/transport/httpapi"
)

// dangNhapAdmin dang nhap hai buoc va tra access token quan tri.
//
// Dung chung cho moi test endpoint quan tri he thong.
func (e *envAdmin) dangNhapAdmin(t *testing.T, email, matKhau string) string {
	t.Helper()
	_, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau,
	})
	secret, ok := out["totp_secret"].(string)
	if !ok || secret == "" {
		t.Fatalf("khong nhan duoc secret TOTP: %v", out)
	}
	code, err := totp.Code(secret, e.clock.Now())
	if err != nil {
		t.Fatalf("sinh ma TOTP: %v", err)
	}
	_, out = e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau, "totp_code": code,
	})
	token, ok := out["access_token"].(string)
	if !ok || token == "" {
		t.Fatalf("khong nhan duoc access token: %v", out)
	}
	return token
}

// TestAdmin_TaoCongTy_TaoTongGiamDoc kiem tra System Admin tao duoc cong ty
// moi kem tai khoan Tong Giam Doc.
//
// `yeucau.md` §2.1: "Tao nhieu tai khoan Tong Giam doc (CEO) tuong ung voi cac
// chi nhanh doc lap, khoi kinh doanh tu chu hoac cong ty thanh vien".
func TestAdmin_TaoCongTy_TaoTongGiamDoc(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)
	token := e.dangNhapAdmin(t, email, matKhau)

	status, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/trees", token, map[string]any{
		"code": "CTY-A",
		"name": "Cong ty thanh vien A",
		"ceo": map[string]string{
			"email":     "ceo-a@apex.test",
			"full_name": "Nguyen Van A",
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("tao cong ty tra status %d: %v", status, out)
	}
	if out["password_set"] != false {
		t.Errorf("khong dat mat khau thi password_set phai la false, nhan %v", out["password_set"])
	}

	root, ok := out["root_user"].(map[string]any)
	if !ok {
		t.Fatalf("phai tra root_user, nhan %v", out["root_user"])
	}
	if root["email"] != "ceo-a@apex.test" {
		t.Errorf("email CEO = %v, mong doi ceo-a@apex.test", root["email"])
	}
	if root["level_code"] != "L1" {
		t.Errorf("CEO phai o cap L1, nhan %v", root["level_code"])
	}
	if root["status"] != "ACTIVE" {
		t.Errorf("CEO phai ACTIVE, nhan %v", root["status"])
	}
	if root["employee_code"] == "" {
		t.Error("CEO phai duoc cap ma nhan vien")
	}

	// Cong ty phai xuat hien trong danh sach.
	status, out = e.callAdmin(t, http.MethodGet, "/api/v1/admin/trees", token, nil)
	if status != http.StatusOK {
		t.Fatalf("danh sach cong ty tra status %d: %v", status, out)
	}
	trees, ok := out["trees"].([]any)
	if !ok || len(trees) != 1 {
		t.Fatalf("phai co 1 cong ty, nhan %v", out["trees"])
	}
	first, _ := trees[0].(map[string]any)
	if first["code"] != "CTY-A" {
		t.Errorf("ma cong ty = %v, mong doi CTY-A", first["code"])
	}
	if first["is_bootstrap_mode"] != true {
		t.Errorf("cong ty moi phai bat dau o che do khoi tao, nhan %v", first["is_bootstrap_mode"])
	}
}

// TestAdmin_TaoCongTy_MaTrung_ThatBai kiem tra ma cong ty trung bi tu choi.
func TestAdmin_TaoCongTy_MaTrung_ThatBai(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)
	token := e.dangNhapAdmin(t, email, matKhau)

	body := map[string]any{
		"code": "CTY-TRUNG",
		"name": "Cong ty A",
		"ceo":  map[string]string{"email": "ceo-a@apex.test", "full_name": "Nguyen Van A"},
	}
	status, _ := e.callAdmin(t, http.MethodPost, "/api/v1/admin/trees", token, body)
	if status != http.StatusCreated {
		t.Fatalf("tao cong ty dau tien phai thanh cong, nhan %d", status)
	}

	body["name"] = "Cong ty B"
	body["ceo"] = map[string]string{"email": "ceo-b@apex.test", "full_name": "Nguyen Van B"}
	status, _ = e.callAdmin(t, http.MethodPost, "/api/v1/admin/trees", token, body)
	if status != http.StatusConflict {
		t.Errorf("ma cong ty trung phai tra 409, nhan %d", status)
	}
}

// TestAdmin_TaoTongGiamDoc_CoMatKhau kiem tra CEO duoc dat mat khau khoi tao.
func TestAdmin_TaoTongGiamDoc_CoMatKhau(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)
	token := e.dangNhapAdmin(t, email, matKhau)

	const matKhauCEO = "mat-khau-ceo-123456"
	status, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/trees", token, map[string]any{
		"code": "CTY-B",
		"name": "Cong ty B",
		"ceo": map[string]string{
			"email":     "ceo-b@apex.test",
			"full_name": "Nguyen Van B",
			"password":  matKhauCEO,
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("tao cong ty tra status %d: %v", status, out)
	}
	if out["password_set"] != true {
		t.Errorf("dat mat khau roi thi password_set phai la true, nhan %v", out["password_set"])
	}
}

// TestAdmin_TaoTaiKhoanQuanTri kiem tra tao duoc tai khoan System Admin moi.
//
// Tai khoan nay nam ngoai cay to chuc, khong co tree_id va co 2FA bat buoc
// (`yeucau.md` §2.1).
func TestAdmin_TaoTaiKhoanQuanTri(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)
	token := e.dangNhapAdmin(t, email, matKhau)

	status, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/admins", token, map[string]string{
		"email":     "admin2@apex.test",
		"full_name": "Quan tri he thong 2",
		"password":  "mat-khau-quan-tri-23",
	})
	if status != http.StatusCreated {
		t.Fatalf("tao tai khoan quan tri tra status %d: %v", status, out)
	}
	admin, ok := out["admin"].(map[string]any)
	if !ok {
		t.Fatalf("phai tra admin, nhan %v", out["admin"])
	}
	if admin["email"] != "admin2@apex.test" {
		t.Errorf("email = %v, mong doi admin2@apex.test", admin["email"])
	}
	if admin["is_active"] != true {
		t.Errorf("tai khoan moi phai hoat dong, nhan %v", admin["is_active"])
	}

	// Tai khoan moi phai xuat hien trong danh sach.
	status, out = e.callAdmin(t, http.MethodGet, "/api/v1/admin/admins", token, nil)
	if status != http.StatusOK {
		t.Fatalf("danh sach tai khoan quan tri tra status %d: %v", status, out)
	}
	admins, ok := out["admins"].([]any)
	if !ok || len(admins) != 2 {
		t.Fatalf("phai co 2 tai khoan quan tri, nhan %v", out["admins"])
	}
}

// TestAdmin_TaoTaiKhoanQuanTri_EmailTrung_ThatBai kiem tra email trung bi tu choi.
func TestAdmin_TaoTaiKhoanQuanTri_EmailTrung_ThatBai(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)
	token := e.dangNhapAdmin(t, email, matKhau)

	status, _ := e.callAdmin(t, http.MethodPost, "/api/v1/admin/admins", token, map[string]string{
		"email":     email,
		"full_name": "Trung email",
		"password":  "mat-khau-quan-tri-34",
	})
	if status != http.StatusConflict {
		t.Errorf("email trung phai tra 409, nhan %d", status)
	}
}

// TestAdmin_TongQuanHeThong kiem tra so do toan he thong.
//
// Day la chi so cua System Admin: so cong ty, so Tong Giam Doc, so nhan su va
// so tai khoan quan tri. Hai nhom tai khoan tach biet hoan toan.
func TestAdmin_TongQuanHeThong(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)
	token := e.dangNhapAdmin(t, email, matKhau)

	// Tao hai cong ty.
	for _, ct := range []struct{ code, name, ceo string }{
		{"CTY-1", "Cong ty 1", "ceo1@apex.test"},
		{"CTY-2", "Cong ty 2", "ceo2@apex.test"},
	} {
		status, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/trees", token, map[string]any{
			"code": ct.code,
			"name": ct.name,
			"ceo":  map[string]string{"email": ct.ceo, "full_name": "CEO " + ct.code},
		})
		if status != http.StatusCreated {
			t.Fatalf("tao cong ty %s tra status %d: %v", ct.code, status, out)
		}
	}

	status, out := e.callAdmin(t, http.MethodGet, "/api/v1/admin/overview", token, nil)
	if status != http.StatusOK {
		t.Fatalf("tong quan tra status %d: %v", status, out)
	}
	if got, _ := out["tree_count"].(float64); int(got) != 2 {
		t.Errorf("so cong ty = %v, mong doi 2", out["tree_count"])
	}
	if got, _ := out["ceo_active_count"].(float64); int(got) != 2 {
		t.Errorf("so Tong Giam Doc = %v, mong doi 2", out["ceo_active_count"])
	}
	if got, _ := out["personnel_count"].(float64); int(got) != 2 {
		t.Errorf("so nhan su = %v, mong doi 2", out["personnel_count"])
	}
	if got, _ := out["admin_count"].(float64); int(got) != 1 {
		t.Errorf("so tai khoan quan tri = %v, mong doi 1", out["admin_count"])
	}
}

// TestAdmin_EndpointQuanTri_TokenNghiepVu_BiTuChoi kiem tra token cua tai
// khoan nghiep vu khong goi duoc endpoint quan tri he thong.
//
// `yeucau.md` §2.1: token nghiep vu khong duoc goi route `/api/v1/admin/*`.
func TestAdmin_EndpointQuanTri_TokenNghiepVu_BiTuChoi(t *testing.T) {
	e := newEnvAdmin(t)
	tokens, err := httpapi.NewTokenIssuer(testJWTSecret, e.clock)
	if err != nil {
		t.Fatalf("khoi tao bo phat token: %v", err)
	}
	userToken, err := tokens.Issue(domain.User{
		ID:    "01a22b72-1111-2222-3333-444455556666",
		Email: "ceo@apex.test",
	})
	if err != nil {
		t.Fatalf("phat token nghiep vu: %v", err)
	}

	for _, path := range []string{
		"/api/v1/admin/overview",
		"/api/v1/admin/trees",
		"/api/v1/admin/admins",
	} {
		status, _ := e.callAdmin(t, http.MethodGet, path, userToken, nil)
		if status != http.StatusUnauthorized {
			t.Errorf("token nghiep vu goi %s phai bi tu choi, nhan status %d", path, status)
		}
	}
}

// TestAdmin_KhoaTaiKhoanQuanTri_ThuHoiPhien kiem tra khoa tai khoan quan tri
// thu hoi ngay moi phien dang mo.
func TestAdmin_KhoaTaiKhoanQuanTri_ThuHoiPhien(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	adminID := e.taoAdmin(t, email, matKhau)
	token := e.dangNhapAdmin(t, email, matKhau)

	// Tai khoan dang mo phien phai goi duoc.
	status, _ := e.callAdmin(t, http.MethodGet, "/api/v1/admin/me", token, nil)
	if status != http.StatusOK {
		t.Fatalf("truoc khi khoa, /admin/me phai tra 200, nhan %d", status)
	}

	// Khoa tai khoan.
	status, out := e.callAdmin(t, http.MethodPut, "/api/v1/admin/admins/"+adminID+"/active", token, map[string]bool{
		"is_active": false,
	})
	if status != http.StatusOK {
		t.Fatalf("khoa tai khoan tra status %d: %v", status, out)
	}

	// Token cua tai khoan vua khoa phai mat hieu luc ngay.
	status, _ = e.callAdmin(t, http.MethodGet, "/api/v1/admin/me", token, nil)
	if status != http.StatusUnauthorized {
		t.Errorf("token cua tai khoan bi khoa phai bi tu choi, nhan status %d", status)
	}
}

// TestAdmin_TaoCongTy_ThieuTruong kiem tra du lieu vao thieu truong bi tu choi.
func TestAdmin_TaoCongTy_ThieuTruong(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)
	token := e.dangNhapAdmin(t, email, matKhau)

	status, _ := e.callAdmin(t, http.MethodPost, "/api/v1/admin/trees", token, map[string]any{
		"code": "",
		"name": "Cong ty khong ma",
		"ceo":  map[string]string{"email": "ceo@apex.test", "full_name": "CEO"},
	})
	if status != http.StatusBadRequest {
		t.Errorf("thieu ma cong ty phai tra 400, nhan %d", status)
	}
}

// TestAdmin_TaoTaiKhoanQuanTri_ThieuMatKhau kiem tra thieu mat khau bi tu choi.
//
// Tai khoan quan tri khong duoc phep dang nhap bang mat khau rong: 2FA la bat
// buoc, va mat khau la buoc mot.
func TestAdmin_TaoTaiKhoanQuanTri_ThieuMatKhau(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)
	token := e.dangNhapAdmin(t, email, matKhau)

	status, _ := e.callAdmin(t, http.MethodPost, "/api/v1/admin/admins", token, map[string]string{
		"email":     "admin3@apex.test",
		"full_name": "Quan tri 3",
		"password":  "",
	})
	if status != http.StatusBadRequest {
		t.Errorf("thieu mat khau phai tra 400, nhan %d", status)
	}
}
