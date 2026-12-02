package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

// TestGhiChuNhanVienGhiDuoc va xuat hien trong nhat ky cham soc.
//
// Ghi chú là nơi nhân viên cấp 6 ghi lại kết quả gọi. Nó phải nằm trong
// `lead_activities` để móc vào dòng thời gian, và phải append-only: không sửa
// được, xoá được.
func TestGhiChuNhanVienGhiDuoc(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	status, data := f.do(http.MethodPost, "/api/v1/leads/"+lead.ID+"/notes", f.staffA(), map[string]any{
		"note": "Đã gọi khách, khách hẹn gọi lại lúc 16h",
	})
	if status != http.StatusCreated {
		t.Fatalf("ghi chú thất bại: %d %s", status, data)
	}

	var dto struct {
		LeadID string `json:"lead_id"`
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if err := json.Unmarshal(data, &dto); err != nil {
		t.Fatalf("giải mã phản hồi: %v (%s)", err, data)
	}
	if dto.LeadID != lead.ID {
		t.Fatalf("lead_id sai: %q", dto.LeadID)
	}
	if dto.Note != "Đã gọi khách, khách hẹn gọi lại lúc 16h" {
		t.Fatalf("nội dung ghi chú sai: %q", dto.Note)
	}

	// Ghi chú phải xuất hiện trong nhật ký chăm sóc.
	status, data = f.do(http.MethodGet, "/api/v1/leads/"+lead.ID+"/activities", f.staffA(), nil)
	if status != http.StatusOK {
		t.Fatalf("đọc nhật ký thất bại: %d %s", status, data)
	}
	if !bytes.Contains(data, []byte("Đã gọi khách")) {
		t.Fatalf("ghi chú phải xuất hiện trong nhật ký: %s", data)
	}
}

// TestGhiChuNhanVienKhongGhiDuocLeadNguoiKhac kiểm tra BOLA.
//
// Nhân viên cấp 6 chỉ ghi được lên lead của chính mình. Ghi lên lead của
// nhân viên khác phải bị từ chối, không được lộ ra lead có tồn tại hay không.
func TestGhiChuNhanVienKhongGhiDuocLeadNguoiKhac(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	staffB := f.token(uidStaffB, 1, "org_1.org_2.org_5", 6, "SALES")
	status, data := f.do(http.MethodPost, "/api/v1/leads/"+lead.ID+"/notes", staffB, map[string]any{
		"note": "ghi chú của nhân viên khác",
	})
	if status != http.StatusNotFound {
		t.Fatalf("nhân viên khác phải bị từ chối, mong đợi 404, nhận %d: %s", status, data)
	}
}

// TestGhiChuRongBiTuChoi kiểm tra ràng buộc đầu vào.
//
// Ghi chú rỗng không có ý nghĩa gì, nên không được chấp nhận.
func TestGhiChuRongBiTuChoi(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	status, data := f.do(http.MethodPost, "/api/v1/leads/"+lead.ID+"/notes", f.staffA(), map[string]any{
		"note": "   ",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("ghi chú rỗng phải bị từ chối, mong đợi 400, nhận %d: %s", status, data)
	}
}
