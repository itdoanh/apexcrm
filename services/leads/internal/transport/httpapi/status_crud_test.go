package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestTaoTrangThaiChoQuanLy kiem chuoi tao trang thai trong danh muc.
//
// `yeucau.md` §3.4.B: System Admin có giao diện toàn quyền thêm/sửa/sắp xếp/ẩn các
// trạng thái toàn hệ thống. Ở phân hệ Lead, quyền này thuộc cấp quản lý 1 đến 5.
func TestTaoTrangThaiChoQuanLy(t *testing.T) {
	f := newFixture(t)
	mgr := f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES")

	status, data := f.do(http.MethodPost, "/api/v1/statuses", mgr, map[string]any{
		"code":          "THEO_DOI_MOI",
		"name":          "Theo dõi mới",
		"group":         "QUALIFICATION",
		"display_order": 15,
		"display_color": "info",
	})
	if status != http.StatusCreated {
		t.Fatalf("tao trang thai phai thanh cong, nhan %d: %s", status, data)
	}

	var dto statusDTO
	if err := json.Unmarshal(data, &dto); err != nil {
		t.Fatalf("giai ma trang thai: %v", err)
	}
	if dto.Code != "THEO_DOI_MOI" || dto.Name != "Theo dõi mới" {
		t.Fatalf("trang thai tra ve sai: %+v", dto)
	}
	if dto.Group != "QUALIFICATION" || dto.DisplayOrder != 15 {
		t.Fatalf("truong hien thi sai: %+v", dto)
	}
}
