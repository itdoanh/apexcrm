package httpapi

import (
	"net/http"
	"testing"
	"time"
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

// TestTraLeadVeKhoKhongTaoLeadMoCoi kiem tra thao tac tra ve kho.
//
// Lead tra ve kho phai nam trong kho cua nguoi tra va khong con chu so huu. Truoc
// day thao tac nay chi xoá `owner_user_id`, nen lead rơi vao trang thai mo coi:
// khong ai so huu ma cung khong nam trong kho nao, bien mat khoi ca danh sach
// nhan vien lan danh sach kho.
func TestTraLeadVeKhoKhongTaoLeadMoCoi(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	// Tra ve kho: khong chon nguoi nhan.
	status, data := f.do(http.MethodPost, "/api/v1/leads/"+lead.ID+"/transfer", f.staffA(), map[string]any{
		"reason": "tra ve kho sau khi het phien cham soc",
	})
	if status != http.StatusOK {
		t.Fatalf("tra ve kho that bai: %d %s", status, data)
	}

	var isInPool bool
	var ownerUserID, ownerOrgPath, poolOrgPath string
	var enteredPoolAt *time.Time
	if err := f.pool.QueryRow(f.t.Context(),
		`SELECT is_in_pool, COALESCE(owner_user_id::text, ''), COALESCE(owner_org_path::text, ''),
		        COALESCE(pool_org_path::text, ''), entered_pool_at
		 FROM leads WHERE id = $1::uuid`, lead.ID,
	).Scan(&isInPool, &ownerUserID, &ownerOrgPath, &poolOrgPath, &enteredPoolAt); err != nil {
		t.Fatalf("doc lead: %v", err)
	}
	if !isInPool {
		t.Fatal("lead tra ve kho phai co is_in_pool = TRUE")
	}
	if ownerUserID != "" {
		t.Fatalf("lead trong kho khong duoc con chu so huu, nhan %q", ownerUserID)
	}
	if ownerOrgPath != "" {
		t.Fatalf("lead trong kho khong duoc con duong dan chu so huu, nhan %q", ownerOrgPath)
	}
	if poolOrgPath == "" {
		t.Fatal("lead trong kho phai co duong dan kho")
	}
	if enteredPoolAt == nil {
		t.Fatal("lead trong kho phai co thoi diem vao kho")
	}
}
