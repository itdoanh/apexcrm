package httpapi_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// capabilityView là phản hồi của GET/PUT /api/v1/org-nodes/{id}/capabilities.
type capabilityView struct {
	OrgNodeID int64  `json:"org_node_id"`
	OrgPath   string `json:"org_path"`
	NodeName  string `json:"node_name"`
	Effective []struct {
		Capability   string `json:"capability"`
		Effect       string `json:"effect"`
		Inherited    bool   `json:"inherited"`
		SourceNodeID int64  `json:"source_node_id"`
	} `json:"effective"`
	Direct []struct {
		Capability string `json:"capability"`
		Effect     string `json:"effect"`
	} `json:"direct"`
	Available []string `json:"available"`
}

// effectOf tra tác động của một quyền trong danh sách quyền hiệu lực.
func (v capabilityView) effectOf(capability string) string {
	for _, g := range v.Effective {
		if g.Capability == capability {
			return g.Effect
		}
	}
	return ""
}

// isGranted cho biết quyền có đang hiệu lực trong phản hồi hay không.
func (v capabilityView) isGranted(capability string) bool {
	return v.effectOf(capability) == domain.CapabilityEffectGrant
}

// readCapabilities đọc trạng thái quyền của một nút.
func (e *env) readCapabilities(t *testing.T, bearer string, nodeID int64) capabilityView {
	t.Helper()
	resp := e.call(t, http.MethodGet, "/api/v1/org-nodes/"+itoa(nodeID)+"/capabilities", bearer, nil)
	resp.expectStatus(t, http.StatusOK)
	var out capabilityView
	resp.decode(t, &out)
	return out
}

// setCapability ghi tác động của một quyền tại một nút.
func (e *env) setCapability(t *testing.T, bearer string, nodeID int64, capability, effect string) response {
	t.Helper()
	return e.call(t, http.MethodPut, "/api/v1/org-nodes/"+itoa(nodeID)+"/capabilities", bearer, map[string]string{
		"capability": capability,
		"effect":     effect,
	})
}

// itoa đổi số nguyên sang chuỗi, tránh import strconv chỉ để dựng path.
func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// TestCapQuyen_KeThuaVaCapTrenQuyetDinh kiểm tra vòng đời cấp quyền theo cây:
//
//   - Bật quyền ở nút cha thì nút con KẾ THỪA (chưa cấp ở nút con).
//   - Nút con tự cấp quyền thì ghi đè quyền kế thừa.
//   - Nút cha TẮT quyền thì nút con bị chặn dù đã kế thừa.
//
// Đây là yêu cầu trực tiếp của người dùng về quyền theo cấp trong cây.
func TestCapQuyen_KeThuaVaCapTrenQuyetDinh(t *testing.T) {
	e := newEnv(t)
	tree, ceo := e.provisionCEO(t)
	ctx := context.Background()

	// Nút gốc của cây (CEO đứng ở đó) và nút con.
	rootNodeID := ceo.OrgNodeID
	nodeChild, err := e.svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút con: %v", err)
	}
	ceoToken := e.loginToken(t, "token-ceo")

	// 1. Chưa cấp gì: quyền không hiệu lực ở cả hai nút.
	rootView := e.readCapabilities(t, ceoToken, nodeChild.ID)
	if rootView.isGranted(domain.CapabilityLeadReadBranch) {
		t.Fatalf("quyền chưa được cấp ở đâu cả không được hiệu lực")
	}
	if len(rootView.Available) == 0 {
		t.Fatalf("phải trả về danh mục quyền để người quản lý biết có quyền nào để bật")
	}

	// 2. CEO bật quyền ở nút gốc của cây.
	e.setCapability(t, ceoToken, rootNodeID, domain.CapabilityLeadReadBranch, domain.CapabilityEffectGrant).
		expectStatus(t, http.StatusOK)

	// 3. Nút con kế thừa quyền từ nút cha.
	childView := e.readCapabilities(t, ceoToken, nodeChild.ID)
	if !childView.isGranted(domain.CapabilityLeadReadBranch) {
		t.Fatalf("nút con phải kế thừa quyền từ nút cha")
	}

	// 4. Nút con tự TẮT quyền: ghi đè quyền kế thừa.
	e.setCapability(t, ceoToken, nodeChild.ID, domain.CapabilityLeadReadBranch, domain.CapabilityEffectDeny).
		expectStatus(t, http.StatusOK)

	childView = e.readCapabilities(t, ceoToken, nodeChild.ID)
	if childView.isGranted(domain.CapabilityLeadReadBranch) {
		t.Fatalf("nút con đã tắt quyền thì quyền không được hiệu lực")
	}
	if childView.effectOf(domain.CapabilityLeadReadBranch) != domain.CapabilityEffectDeny {
		t.Fatalf("nút con phải ghi nhận tác động DENY, nhận %q",
			childView.effectOf(domain.CapabilityLeadReadBranch))
	}

	// 5. Xoá cấu hình tại nút con: quyền trở lại kế thừa từ nút cha.
	e.setCapability(t, ceoToken, nodeChild.ID, domain.CapabilityLeadReadBranch, "").
		expectStatus(t, http.StatusOK)

	childView = e.readCapabilities(t, ceoToken, nodeChild.ID)
	if !childView.isGranted(domain.CapabilityLeadReadBranch) {
		t.Fatalf("xoá cấu hình thì quyền phải trở lại kế thừa từ nút cha")
	}
}

// TestCapQuyen_KhongCapQuaQuyenChaCuaMinh kiểm tra không thể bật một quyền mà
// nút cha chưa có.
//
// Nếu không chặn, người quản lý có thể tự "nâng" quyền cho cấp dưới — trái
// với ý nghĩa của phân cấp quyền theo cây.
func TestCapQuyen_KhongCapQuaQuyenChaCuaMinh(t *testing.T) {
	e := newEnv(t)
	tree, _ := e.provisionCEO(t)
	ctx := context.Background()

	nodeChild, err := e.svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút con: %v", err)
	}
	ceoToken := e.loginToken(t, "token-ceo")

	// Nút cha chưa có quyền này nên không thể cấp cho nút con.
	e.setCapability(t, ceoToken, nodeChild.ID, domain.CapabilityAuditInspect, domain.CapabilityEffectGrant).
		expectProblem(t, http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE")
}

// TestCapQuyen_MaQuyenLaiBiTuChoi kiểm tra mã quyền không nằm trong danh mục bị từ chối.
func TestCapQuyen_MaQuyenLaiBiTuChoi(t *testing.T) {
	e := newEnv(t)
	tree, _ := e.provisionCEO(t)
	ctx := context.Background()

	nodeChild, err := e.svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút con: %v", err)
	}
	ceoToken := e.loginToken(t, "token-ceo")

	e.setCapability(t, ceoToken, nodeChild.ID, "khong.ton.tai", domain.CapabilityEffectGrant).
		expectProblem(t, http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE")

	e.setCapability(t, ceoToken, nodeChild.ID, domain.CapabilityLeadReadBranch, "MAYBE").
		expectProblem(t, http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE")
}

// TestCapQuyen_NhanVienCap6BiTuChoi kiểm tra nhân viên cấp 6 không xem được
// cấu hình quyền.
func TestCapQuyen_NhanVienCap6BiTuChoi(t *testing.T) {
	e := newEnv(t)
	tree, _ := e.provisionCEO(t)
	ctx := context.Background()

	nodeHR, err := e.svc.CreateNode(ctx, tree.ID, "t1.n4", "Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	ceoToken := e.loginToken(t, "token-ceo")

	// Nhân viên kinh doanh đăng ký vào nhánh HR để cùng nhánh với HR.
	hrInvite := e.createInvite(t, ceoToken, nodeHR.ID, domain.DepartmentHR, 4)
	hr := e.accept(t, "token-nv", hrInvite)
	e.call(t, http.MethodPost, "/api/v1/users/"+hr.ID+"/approve-step1", ceoToken, map[string]any{
		"level": 4, "activate_directly": true,
	}).expectStatus(t, http.StatusOK)
	hrToken := e.loginToken(t, "token-nv")

	nvInvite := e.createInvite(t, hrToken, nodeHR.ID, domain.DepartmentSales, 6)
	nv := e.accept(t, "token-la", nvInvite)

	// Cây đã kết thúc chế độ khởi tạo, nên hồ sơ phải qua đủ hai bước:
	// HR duyệt bước 1 rồi HR kích hoạt.
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/approve-step1", hrToken, map[string]any{
		"level": 6, "activate_directly": false,
	}).expectStatus(t, http.StatusOK)
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/activate", hrToken, nil).
		expectStatus(t, http.StatusOK)

	nvToken := e.loginToken(t, "token-la")

	// Nhân viên cấp 6 không được xem cấu hình quyền.
	e.call(t, http.MethodGet, "/api/v1/org-nodes/"+itoa(nodeHR.ID)+"/capabilities", nvToken, nil).
		expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")

	// Cũng không được tự cấp quyền cho chính mình.
	e.call(t, http.MethodPut, "/api/v1/org-nodes/"+itoa(nodeHR.ID)+"/capabilities", nvToken, map[string]string{
		"capability": domain.CapabilityOrgTreeManage, "effect": domain.CapabilityEffectGrant,
	}).expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")
}
