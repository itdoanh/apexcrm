package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// manifestResponse là cấu trúc phản hồi của GET /api/v1/session/manifest,
// khai báo lại ở đây để test kiểm tra đúng hợp đồng mà client sẽ dùng.
type manifestResponse struct {
	Portal       string                       `json:"portal"`
	User         domain.ManifestUser          `json:"user"`
	Navigation   []domain.NavigationItem      `json:"navigation"`
	Permissions  map[string]bool              `json:"permissions"`
	FeatureFlags map[string]bool              `json:"feature_flags"`
	Density      string                       `json:"density"`
}

// getManifest gọi endpoint manifest và trả phản hồi đã giải mã.
func (e *env) getManifest(t *testing.T, bearer string) manifestResponse {
	t.Helper()
	resp := e.call(t, http.MethodGet, "/api/v1/session/manifest", bearer, nil)
	resp.expectStatus(t, http.StatusOK)
	var out manifestResponse
	resp.decode(t, &out)
	return out
}

// setupNhanVien dựng một cây có CEO và một nhân viên kinh doanh đang hoạt động.
// Trả về token của từng người.
func setupNhanVien(t *testing.T, e *env) (ceoToken, nvToken string, nv domain.User) {
	t.Helper()
	ctx := context.Background()
	tree, _ := e.provisionCEO(t)
	node, err := e.svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút: %v", err)
	}
	ceoToken = e.loginToken(t, "token-ceo")
	inviteToken := e.createInvite(t, ceoToken, node.ID, domain.DepartmentSales, 6)
	dto := e.accept(t, "token-nv", inviteToken)
	e.call(t, http.MethodPost, "/api/v1/users/"+dto.ID+"/approve-step1", ceoToken, map[string]any{
		"level": 6, "activate_directly": true,
	}).expectStatus(t, http.StatusOK)
	nvToken = e.loginToken(t, "token-nv")
	return ceoToken, nvToken, domain.User{
		ID: dto.ID, EmployeeCode: "", OrgPath: "t1.d2",
	}
}

func TestManifest_NhanVienChiThayPhanCuaMinh(t *testing.T) {
	e := newEnv(t)
	_, nvToken, _ := setupNhanVien(t, e)

	m := e.getManifest(t, nvToken)

	if m.Portal != domain.PortalCRM {
		t.Fatalf("nhân viên phải vào Business Portal, nhận %q", m.Portal)
	}
	if m.User.EmployeeCode == "" {
		t.Fatal("manifest phải có mã nhân viên")
	}
	if m.Density != domain.DensityCompact {
		t.Fatalf("mật độ mặc định phải là compact, nhận %q", m.Density)
	}

	// Nhân viên có quyền riêng nhưng không có quyền quản lý.
	if !m.Permissions[domain.CapabilityLeadReadOwn] {
		t.Error("nhân viên phải có quyền xem lead của chính mình")
	}
	if !m.Permissions[domain.CapabilityPoolClaim] {
		t.Error("nhân viên phải có quyền nhận số từ kho")
	}
	if m.Permissions[domain.CapabilityLeadReadBranch] {
		t.Error("nhân viên không được có quyền xem lead trong nhánh")
	}
	if m.Permissions[domain.CapabilityDistributionConfigure] {
		t.Error("nhân viên không được có quyền cấu hình phân bổ")
	}
	if m.Permissions[domain.CapabilityHRManage] {
		t.Error("nhân viên không được có quyền quản lý nhân sự")
	}

	// Bản đồ quyền phải có đủ khoá để frontend không phải đoán.
	for _, key := range []string{
		domain.CapabilityLeadReadAll,
		domain.CapabilitySLAConfigure,
		domain.CapabilityAuditInspect,
		domain.CapabilityOrgTreeManage,
	} {
		if _, ok := m.Permissions[key]; !ok {
			t.Errorf("manifest thiếu khoá quyền %q", key)
		}
	}
}

func TestManifest_MenuChuaQuyenKhongHien(t *testing.T) {
	e := newEnv(t)
	_, nvToken, _ := setupNhanVien(t, e)

	m := e.getManifest(t, nvToken)

	var coDataCuaToi, coKhoSo, coPhanBo bool
	for _, item := range m.Navigation {
		switch item.Key {
		case "crm.leads.mine":
			coDataCuaToi = true
		case "crm.pool":
			coKhoSo = true
		case "crm.distribution":
			coPhanBo = true
		}
	}
	if !coDataCuaToi {
		t.Error("phải có mục Data của tôi")
	}
	if !coKhoSo {
		t.Error("phải có mục Kho số")
	}
	if coPhanBo {
		t.Error("mục Phân bổ data không được hiện với nhân viên không có quyền")
	}
}

func TestManifest_CEOVaoCongAdmin(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	ceoToken := e.loginToken(t, "token-ceo")

	m := e.getManifest(t, ceoToken)

	if m.Portal != domain.PortalAdmin {
		t.Fatalf("CEO phải vào System Admin Portal, nhận %q", m.Portal)
	}
	if !m.Permissions[domain.CapabilityLeadReadAll] {
		t.Error("CEO phải có quyền xem toàn bộ cây")
	}
	if !m.Permissions[domain.CapabilityOrgTreeManage] {
		t.Error("CEO phải có quyền quản lý cây tổ chức")
	}
}

func TestManifest_ThieuTokenBiTuChoi(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)

	e.call(t, http.MethodGet, "/api/v1/session/manifest", "", nil).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
	e.call(t, http.MethodGet, "/api/v1/session/manifest", "khong-phai-jwt", nil).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
}

func TestDirectoryLookup_TraTheoMaNhanVien(t *testing.T) {
	e := newEnv(t)
	_, nvToken, _ := setupNhanVien(t, e)

	m := e.getManifest(t, nvToken)
	code := m.User.EmployeeCode

	resp := e.call(t, http.MethodGet, "/api/v1/directory/lookup?employee_code="+code, nvToken, nil)
	resp.expectStatus(t, http.StatusOK)

	var out struct {
		UserID       string `json:"user_id"`
		EmployeeCode string `json:"employee_code"`
		FullName     string `json:"full_name"`
		Title        string `json:"title"`
		OrgNodeName  string `json:"org_node_name"`
	}
	resp.decode(t, &out)
	if out.EmployeeCode != code {
		t.Fatalf("mã nhân viên sai: %+v", out)
	}
	if out.UserID != m.User.ID {
		t.Fatalf("user_id sai: %+v", out)
	}
	if out.FullName == "" {
		t.Error("phải trả họ tên")
	}

	// Không được lộ trường nhạy cảm nào.
	body := string(resp.body)
	for _, cam := range []string{"phone", "email", "google_sub", "@apex.test"} {
		if strings.Contains(strings.ToLower(body), cam) {
			t.Errorf("phản hồi danh bạ lộ trường nhạy cảm %q: %s", cam, body)
		}
	}
}

func TestDirectoryLookup_ThieuThamSoBiTuChoi(t *testing.T) {
	e := newEnv(t)
	_, nvToken, _ := setupNhanVien(t, e)

	e.call(t, http.MethodGet, "/api/v1/directory/lookup", nvToken, nil).
		expectProblem(t, http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE")
}

func TestDirectoryLookup_KhongTimThayBiTuChoi(t *testing.T) {
	e := newEnv(t)
	_, nvToken, _ := setupNhanVien(t, e)

	e.call(t, http.MethodGet, "/api/v1/directory/lookup?employee_code=APX-999999", nvToken, nil).
		expectProblem(t, http.StatusNotFound, "KHONG_TIM_THAY")
}

func TestDirectoryLookup_ThieuTokenBiTuChoi(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)

	e.call(t, http.MethodGet, "/api/v1/directory/lookup?employee_code=APX-000001", "", nil).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
}
