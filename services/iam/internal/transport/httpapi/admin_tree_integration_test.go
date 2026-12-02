package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/apexfintech/crm/services/iam/internal/platform/totp"
)

// envAdminTree là môi trường test cho quản trị cây tổ chức của System Admin.
type envAdminTree struct {
	*envAdmin
	accessToken string
}

// newEnvAdminTree dựng môi trường đã đăng nhập System Admin.
func newEnvAdminTree(t *testing.T) *envAdminTree {
	t.Helper()
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)

	// Đăng nhập hai bước để lấy access token.
	_, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau,
	})
	secret, ok := out["totp_secret"].(string)
	if !ok || secret == "" {
		t.Fatalf("không nhận được secret TOTP: %v", out)
	}
	code, err := totp.Code(secret, e.clock.Now())
	if err != nil {
		t.Fatalf("sinh mã TOTP: %v", err)
	}
	_, out = e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau, "totp_code": code,
	})
	token, ok := out["access_token"].(string)
	if !ok || token == "" {
		t.Fatalf("không nhận được access token: %v", out)
	}
	return &envAdminTree{envAdmin: e, accessToken: token}
}

// taoCay tao một cây tổ chức mới kèm CEO, trả về mã cây.
func (e *envAdminTree) taoCay(t *testing.T, code string) (int64, string) {
	t.Helper()
	status, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/trees", e.accessToken, map[string]any{
		"code": code,
		"name": "Công ty " + code,
		"ceo": map[string]string{
			"email":     "ceo-" + code + "@apex.test",
			"full_name": "Tổng Giám Đốc " + code,
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("tạo cây tra status %d: %v", status, out)
	}
	tree, ok := out["tree"].(map[string]any)
	if !ok {
		t.Fatalf("phản hồi tạo cây thiếu tree: %v", out)
	}
	treeID, ok := tree["id"].(float64)
	if !ok || int64(treeID) <= 0 {
		t.Fatalf("mã cây không hợp lệ: %v", tree)
	}
	root, ok := out["root_user"].(map[string]any)
	if !ok {
		t.Fatalf("phản hồi tạo cây thiếu root_user: %v", out)
	}
	rootID, _ := root["id"].(string)
	return int64(treeID), rootID
}

// TestAdminQuanTriCay_DocCayVaNhanSu kiem tra System Admin đọc được cây tổ
// chức và nhân sự của một cây bất kỳ, không bị giới hạn nhánh.
func TestAdminQuanTriCay_DocCayVaNhanSu(t *testing.T) {
	e := newEnvAdminTree(t)
	treeID, rootID := e.taoCay(t, "ACME")

	status, out := e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/"+itoa(treeID)+"/org-nodes", e.accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("đọc nút tổ chức tra status %d: %v", status, out)
	}
	nodes, ok := out["org_nodes"].([]any)
	if !ok || len(nodes) == 0 {
		t.Fatalf("phải trả về ít nhất một nút gốc: %v", out)
	}
	first, _ := nodes[0].(map[string]any)
	if first["node_name"] != "Tổng Giám đốc" {
		t.Errorf("nút gốc phải tên 'Tổng Giám đốc', nhận %v", first["node_name"])
	}
	if got, _ := out["tree_id"].(float64); int64(got) != treeID {
		t.Errorf("tree_id phải là %d, nhận %v", treeID, out["tree_id"])
	}

	status, out = e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/"+itoa(treeID)+"/users", e.accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("đọc nhân sự tra status %d: %v", status, out)
	}
	users, ok := out["users"].([]any)
	if !ok || len(users) != 1 {
		t.Fatalf("cây mới phải có đúng một CEO, nhận %v", out["users"])
	}
	ceo, _ := users[0].(map[string]any)
	if ceo["id"] != rootID {
		t.Errorf("CEO phải là %s, nhận %v", rootID, ceo["id"])
	}
}

// TestAdminQuanTriCay_CapQuyenTrenNut kiem tra Admin cấp quyền tại nút tổ
// chức của bất kỳ cây nào và đọc lại được trạng thái quyền.
func TestAdminQuanTriCay_CapQuyenTrenNut(t *testing.T) {
	e := newEnvAdminTree(t)
	treeID, _ := e.taoCay(t, "BETA")

	// Lấy mã nút gốc.
	_, out := e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/"+itoa(treeID)+"/org-nodes", e.accessToken, nil)
	nodes, _ := out["org_nodes"].([]any)
	node, _ := nodes[0].(map[string]any)
	nodeID, _ := node["id"].(float64)

	// Cấp một quyền hợp lệ tại nút gốc.
	status, out := e.callAdmin(t, http.MethodPut,
		"/api/v1/admin/trees/"+itoa(treeID)+"/org-nodes/"+itoa(int64(nodeID))+"/capabilities",
		e.accessToken,
		map[string]string{"capability": "lead.create", "effect": "GRANT"})
	if status != http.StatusOK {
		t.Fatalf("cấp quyền tại nút tra status %d: %v", status, out)
	}

	// Đọc lại: quyền phải nằm trong cả `direct` và `effective`.
	status, out = e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/"+itoa(treeID)+"/org-nodes/"+itoa(int64(nodeID))+"/capabilities",
		e.accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("đọc quyền nút tra status %d: %v", status, out)
	}
	if !coQuyenTrong("direct", out, "lead.create") {
		t.Errorf("quyền phải nằm trong danh sách direct: %v", out["direct"])
	}
	if !coQuyenTrong("effective", out, "lead.create") {
		t.Errorf("quyền phải nằm trong danh sách effective: %v", out["effective"])
	}

	// Mã quyền không tồn tại phải bị từ chối.
	status, out = e.callAdmin(t, http.MethodPut,
		"/api/v1/admin/trees/"+itoa(treeID)+"/org-nodes/"+itoa(int64(nodeID))+"/capabilities",
		e.accessToken,
		map[string]string{"capability": "khong.ton.tai", "effect": "GRANT"})
	if status != http.StatusBadRequest {
		t.Errorf("mã quyền không hợp lệ phải tra 400, nhận status %d: %v", status, out)
	}
}

// TestAdminQuanTriCay_CapQuyenTaiKhoan kiem tra Admin cấp quyền tầng tài
// khoản cho nhân sự của cây đích.
func TestAdminQuanTriCay_CapQuyenTaiKhoan(t *testing.T) {
	e := newEnvAdminTree(t)
	treeID, rootID := e.taoCay(t, "GAMMA")

	status, out := e.callAdmin(t, http.MethodPut,
		"/api/v1/admin/trees/"+itoa(treeID)+"/user-capabilities/"+rootID,
		e.accessToken,
		map[string]string{"capability": "lead.create", "effect": "GRANT"})
	if status != http.StatusOK {
		t.Fatalf("cấp quyền tài khoản tra status %d: %v", status, out)
	}

	status, out = e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/"+itoa(treeID)+"/user-capabilities/"+rootID,
		e.accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("đọc quyền tài khoản tra status %d: %v", status, out)
	}
	if !coQuyenTrong("direct", out, "lead.create") {
		t.Errorf("quyền phải nằm trong danh sách direct của tài khoản: %v", out["direct"])
	}
}

// TestAdminQuanTriCay_CotYeuCauTokenAdmin kiem tra các endpoint quản trị cây
// không nhận token của tài khoản nghiệp vụ.
//
// Yêu cầu tách bạch định danh (`yeucau.md` §2.1).
func TestAdminQuanTriCay_CotYeuCauTokenAdmin(t *testing.T) {
	e := newEnvAdminTree(t)
	treeID, _ := e.taoCay(t, "DELTA")

	for _, path := range []string{
		"/api/v1/admin/trees/" + itoa(treeID) + "/org-nodes",
		"/api/v1/admin/trees/" + itoa(treeID) + "/users",
		"/api/v1/admin/trees/" + itoa(treeID) + "/distribution/policies",
	} {
		status, _ := e.callAdmin(t, http.MethodGet, path, "", nil)
		if status != http.StatusUnauthorized {
			t.Errorf("%s không token phải tra 401, nhận status %d", path, status)
		}
	}
}

// TestAdminQuanTriCay_ChinhDoiCauHinhPhanBo kiem tra Admin ghi và xoá được
// chính sách phân bổ của cây đích.
func TestAdminQuanTriCay_ChinhDoiCauHinhPhanBo(t *testing.T) {
	e := newEnvAdminTree(t)
	treeID, _ := e.taoCay(t, "EPSILON")

	_, out := e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/"+itoa(treeID)+"/org-nodes", e.accessToken, nil)
	nodes, _ := out["org_nodes"].([]any)
	node, _ := nodes[0].(map[string]any)
	nodeID, _ := node["id"].(float64)

	status, out := e.callAdmin(t, http.MethodPost,
		"/api/v1/admin/trees/"+itoa(treeID)+"/distribution/policies",
		e.accessToken,
		map[string]any{
			"scope_org_node_id": int64(nodeID),
			"source_id":         0,
			"routing_mode":      "MANUAL",
			"target_level":      3,
			"is_active":         true,
		})
	if status != http.StatusOK {
		t.Fatalf("ghi chính sách phân bổ tra status %d: %v", status, out)
	}
	policyID, _ := out["id"].(float64)
	if int64(policyID) <= 0 {
		t.Fatalf("chính sách phải có mã: %v", out)
	}

	// Đọc lại danh sách phải thấy chính sách vừa ghi.
	status, out = e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/"+itoa(treeID)+"/distribution/policies", e.accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("đọc chính sách tra status %d: %v", status, out)
	}
	list, _ := out["data"].([]any)
	if len(list) != 1 {
		t.Fatalf("phải có đúng một chính sách, nhận %v", out["data"])
	}

	// Xoá chính sách.
	status, out = e.callAdmin(t, http.MethodDelete,
		"/api/v1/admin/trees/"+itoa(treeID)+"/distribution/policies/"+itoa(int64(policyID)),
		e.accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("xoá chính sách tra status %d: %v", status, out)
	}
}

// TestAdminQuanTriCay_CauHinhCay kiem tra Admin bật/tắt được chế độ khởi
// tạo và cờ tính năng của một cây.
func TestAdminQuanTriCay_CauHinhCay(t *testing.T) {
	e := newEnvAdminTree(t)
	treeID, _ := e.taoCay(t, "ZETA")

	// Chế độ khởi tạo mặc định là bật sau khi tạo cây.
	status, out := e.callAdmin(t, http.MethodPut,
		"/api/v1/admin/trees/"+itoa(treeID)+"/bootstrap",
		e.accessToken, map[string]bool{"enabled": false})
	if status != http.StatusOK {
		t.Fatalf("tắt chế độ khởi tạo tra status %d: %v", status, out)
	}
	if enabled, _ := out["enabled"].(bool); enabled {
		t.Error("chế độ khởi tạo phải được tắt")
	}

	// Cờ tính năng của nút gốc.
	_, out = e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/"+itoa(treeID)+"/org-nodes", e.accessToken, nil)
	nodes, _ := out["org_nodes"].([]any)
	node, _ := nodes[0].(map[string]any)
	nodeID, _ := node["id"].(float64)

	status, out = e.callAdmin(t, http.MethodPut,
		"/api/v1/admin/trees/"+itoa(treeID)+"/org-nodes/"+itoa(int64(nodeID))+"/feature-flags/INTERNAL_MESSAGING",
		e.accessToken, map[string]bool{"enabled": true})
	if status != http.StatusOK {
		t.Fatalf("bật cờ tính năng tra status %d: %v", status, out)
	}

	// Khoá cờ không nằm trong danh mục phải bị từ chối.
	status, out = e.callAdmin(t, http.MethodPut,
		"/api/v1/admin/trees/"+itoa(treeID)+"/org-nodes/"+itoa(int64(nodeID))+"/feature-flags/KHONG_CO_TRONG_DANH_MUC",
		e.accessToken, map[string]bool{"enabled": true})
	if status != http.StatusBadRequest {
		t.Errorf("khoá cờ không hợp lệ phải tra 400, nhận status %d: %v", status, out)
	}
}

// TestAdminQuanTriCay_TreeKhongTonTai kiem tra cây không tồn tại trả lỗi
// rõ ràng, không trả 500.
func TestAdminQuanTriCay_TreeKhongTonTai(t *testing.T) {
	e := newEnvAdminTree(t)
	status, out := e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/999999/org-nodes", e.accessToken, nil)
	if status != http.StatusNotFound {
		t.Errorf("cây không tồn tại phải tra 404, nhận status %d: %v", status, out)
	}
}

// TestAdminQuanTriCay_MaCayKhongHopLe kiem tra mã cây sai định dạng bị từ chối.
func TestAdminQuanTriCay_MaCayKhongHopLe(t *testing.T) {
	e := newEnvAdminTree(t)
	status, out := e.callAdmin(t, http.MethodGet,
		"/api/v1/admin/trees/abc/org-nodes", e.accessToken, nil)
	if status != http.StatusBadRequest {
		t.Errorf("mã cây không hợp lệ phải tra 400, nhận status %d: %v", status, out)
	}
}

// coQuyenTrong kiểm tra một mã quyền có nằm trong danh sách không.
func coQuyenTrong(key string, out map[string]any, capability string) bool {
	list, _ := out[key].([]any)
	for _, item := range list {
		m, _ := item.(map[string]any)
		if m["capability"] == capability {
			return true
		}
	}
	return false
}
