package httpapi

import (
	"net/http"
	"testing"
)

// TestNhanVienCap6KhongTaoDuocTrangThai kiem chuoi phan quyen tren danh muc trang thai.
//
// Trạng thái là danh mục toàn hệ thống. Nhân viên cấp 6 chỉ dùng trạng thái để ghi
// nhận công tác chăm sóc, không thay đổi danh mục.
func TestNhanVienCap6KhongTaoDuocTrangThai(t *testing.T) {
	f := newFixture(t)

	status, data := f.do(http.MethodPost, "/api/v1/statuses", f.staffA(), map[string]any{
		"code": "TRANG_THAI_TU_TAO",
		"name": "Trạng thái tự tạo",
	})
	if status != http.StatusForbidden {
		t.Fatalf("nhan vien cap 6 phai bi tu choi, nhan %d: %s", status, data)
	}
}

// TestTrangThaiDemPhaiCoTran kiem chuoi rang buoc cau hinh trang thai dem.
//
// Trạng thái đếm mà không có trần số lần thì không xác định được khi nào dừng đếm,
// nên phải bị từ chối.
func TestTrangThaiDemPhaiCoTran(t *testing.T) {
	f := newFixture(t)
	mgr := f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES")

	status, data := f.do(http.MethodPost, "/api/v1/statuses", mgr, map[string]any{
		"code":              "DEM_KHONG_TRAN",
		"name":              "Đếm không trần",
		"is_counter_status": true,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("trang thai dem khong tran phai bi tu choi, nhan %d: %s", status, data)
	}
}
