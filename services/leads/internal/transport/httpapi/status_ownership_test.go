package httpapi

import (
	"net/http"
	"testing"
)

// TestCounterStatusBatDauLaiKhiLeadDoiChuSoHuu kiem chuoi dem theo tung chu ky so huu.
//
// `yeucau.md` §3.4.B: "Bộ đếm `no_answer_count` được theo dõi theo từng chu kỳ sở hữu
// của từng sale". Khi lead đổi chủ sở hữu thì chu kỳ mới bắt đầu, bộ đếm về 0.
func TestCounterStatusBatDauLaiKhiLeadDoiChuSoHuu(t *testing.T) {
	f := newFixture(t)
	f.seedCounterStatus("KHONG_NGHE_MAY", "Khong nghe may", 3, 0)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	status, dto, data := f.changeStatus(f.staffA(), lead.ID, "KHONG_NGHE_MAY")
	if status != http.StatusOK {
		t.Fatalf("doi trang thai that bai: %d %s", status, data)
	}
	if dto.CounterStep != 1 {
		t.Fatalf("counter_step phai la 1, nhan %d", dto.CounterStep)
	}

	// Chuyển sang nhân viên B trong cùng nhánh: chu kỳ sở hữu mới bắt đầu.
	status, data = f.do(http.MethodPost, "/api/v1/leads/"+lead.ID+"/transfer", f.staffA(), map[string]any{
		"to_user_id":     uidStaffB,
		"to_org_node_id": 1,
		"to_org_path":    "org_1.org_2.org_5",
		"reason":         "điều phối lại phân công",
	})
	if status != http.StatusOK {
		t.Fatalf("chuyen nhan su that bai: %d %s", status, data)
	}

	count, _ := f.counterOf(lead.ID)
	if count != 0 {
		t.Fatalf("bo dem phai ve 0 khi doi chu so huu, nhan %d", count)
	}

	// Nhân viên B bấm lần đầu trong chu kỳ của mình: phải là "Lần 1" chứ không phải "Lần 2".
	staffB := f.token(uidStaffB, 1, "org_1.org_2.org_5", 6, "SALES")
	status, dto, data = f.changeStatus(staffB, lead.ID, "KHONG_NGHE_MAY")
	if status != http.StatusOK {
		t.Fatalf("nhan vien B doi trang thai that bai: %d %s", status, data)
	}
	if dto.CounterStep != 1 {
		t.Fatalf("chu ky so huu moi phai bat dau lai o Lan 1, nhan %d", dto.CounterStep)
	}
}
