package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// leadHoldDTOTest là cấu trúc đọc lại phản hồi hộp thư.
type leadHoldDTOTest struct {
	Items []struct {
		LeadID         string `json:"lead_id"`
		HolderOrgPath  string `json:"holder_org_path"`
		Status         string `json:"status"`
		LeadStatus     string `json:"lead_status"`
		OriginalStatus string `json:"original_status"`
		PhoneMasked    string `json:"phone_masked"`
	} `json:"items"`
	NextCursor string `json:"next_cursor"`
	Total      int    `json:"total"`
}

// TestHopThuChoDataChuaChiaVaChiaChoNguoiNhan kiem tra vong doi cua hop thu
// cho chia thu cong:
//
//  1. Data vao hop thu: trang thai chuyen sang "cho chia thu cong".
//  2. Quan ly thay danh sach cho thay.
//  3. Chia xong: data ra khoi hop thu, sang chu so huu moi, tro lai trang thai
//     truoc khi vao hop thu.
func TestHopThuChoDataChuaChiaVaChiaChoNguoiNhan(t *testing.T) {
	f := newFixture(t)

	// Nhan vien tao lead, lead thuoc so huu cua nhan vien nay.
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	// Do co goc cua nhan vien la cap 6, trang thai ban dau la "MOI_TIEP_NHAN".
	// He thong dua data vao hop thu.
	ok, err := f.svc.EnqueueLeadHold(context.Background(), 1, lead.ID, 5, "org_1.org_2.org_5")
	if err != nil {
		t.Fatalf("dua data vao hop thu: %v", err)
	}
	if !ok {
		t.Fatal("phai dua data vao hop thu")
	}

	// Cap tren thay hop thu trong nhanh cua minh.
	status, data := f.do(http.MethodGet, "/api/v1/holds", f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("cap tren phai xem duoc hop thu: %d %s", status, data)
	}
	var page leadHoldDTOTest
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("giai ma phan hoi: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("mong doi 1 muc hop thu, nhan %d (total %d)", len(page.Items), page.Total)
	}
	item := page.Items[0]
	if item.LeadID != lead.ID {
		t.Fatalf("sai lead trong hop thu: %s", item.LeadID)
	}
	if item.Status != "PENDING" {
		t.Fatalf("trang thai muc hop thu sai: %s", item.Status)
	}
	if item.LeadStatus != "PENDING_MANUAL_DISTRIBUTION" {
		t.Fatalf("lead phai o trang thai cho chia thu cong, nhan %q", item.LeadStatus)
	}
	if item.OriginalStatus != "MOI" {
		t.Fatalf("phai nho trang thai truoc khi vao hop thu, nhan %q", item.OriginalStatus)
	}
	if item.PhoneMasked == rawPhone || item.PhoneMasked == "" {
		t.Fatalf("SDT phai duoc che: %q", item.PhoneMasked)
	}

	// Cap tren chia data cho mot sale khac trong nhanh.
	status, data = f.do(http.MethodPost, "/api/v1/holds/assign",
		f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"),
		map[string]any{
			"lead_ids":       []string{lead.ID},
			"to_user_id":     uidStaffB,
			"to_org_node_id": 5,
			"to_org_path":    "org_1.org_2.org_5",
			"reason":         "chia cho sale",
		})
	if status != http.StatusOK {
		t.Fatalf("chia data that bai: %d %s", status, data)
	}
	var result struct {
		Assigned int      `json:"assigned"`
		LeadIDs  []string `json:"lead_ids"`
		ToUserID string   `json:"to_user_id"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("giai ma phan hoi: %v", err)
	}
	if result.Assigned != 1 || result.ToUserID != uidStaffB {
		t.Fatalf("ket qua chia sai: %+v", result)
	}

	// Data da ra khoi hop thu.
	status, data = f.do(http.MethodGet, "/api/v1/holds", f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("mong doi 200, nhan %d: %s", status, data)
	}
	page = leadHoldDTOTest{}
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("giai ma phan hoi: %v", err)
	}
	if len(page.Items) != 0 {
		t.Fatalf("sau khi chia khong con muc hop thu, nhan %d", len(page.Items))
	}

	// Lead da sang chu so huu moi va tro lai trang thai truoc khi vao hop thu.
	var ownerUserID string
	var statusCode string
	var inPool bool
	var noAnswer int
	err = f.pool.QueryRow(context.Background(),
		`SELECT owner_user_id::text, status, is_in_pool, no_answer_count
		   FROM leads WHERE id = $1::uuid`, lead.ID).
		Scan(&ownerUserID, &statusCode, &inPool, &noAnswer)
	if err != nil {
		t.Fatalf("doc lead: %v", err)
	}
	if ownerUserID != uidStaffB {
		t.Fatalf("chu so huu moi sai: %s", ownerUserID)
	}
	if statusCode != "MOI" {
		t.Fatalf("lead phai tro lai trang thai truoc khi vao hop thu, nhan %q", statusCode)
	}
	if inPool {
		t.Fatal("lead co chu khong duoc nam trong kho so")
	}
	if noAnswer != 0 {
		t.Fatalf("chu ky so huu moi phai reset bo dem, nhan %d", noAnswer)
	}
}

// TestNhanVienKhongDuocXemHopThu kiem tra nhan vien cap 6 bi chan.
func TestNhanVienKhongDuocXemHopThu(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)
	if _, err := f.svc.EnqueueLeadHold(context.Background(), 1, lead.ID, 5, "org_1.org_2.org_5"); err != nil {
		t.Fatalf("dua data vao hop thu: %v", err)
	}

	status, data := f.do(http.MethodGet, "/api/v1/holds", f.staffA(), nil)
	if status != http.StatusForbidden {
		t.Fatalf("nhan vien phai bi chan, nhan %d: %s", status, data)
	}
}

// TestQuanLyKhacNhanhKhongThayHopThu kiem tra BOLA guard: quan ly o nhanh khac
// khong thay va khong chia duoc hop thu cua nhanh nay.
func TestQuanLyKhacNhanhKhongThayHopThu(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)
	if _, err := f.svc.EnqueueLeadHold(context.Background(), 1, lead.ID, 5, "org_1.org_2.org_5"); err != nil {
		t.Fatalf("dua data vao hop thu: %v", err)
	}

	// Quan ly nhanh anh em khong thay hop thu.
	status, data := f.do(http.MethodGet, "/api/v1/holds", f.token(uidMgrSib, 1, "org_1.org_3", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("mong doi 200, nhan %d: %s", status, data)
	}
	var page leadHoldDTOTest
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("giai ma phan hoi: %v", err)
	}
	if len(page.Items) != 0 {
		t.Fatalf("quan ly nhanh khac khong duoc thay hop thu, nhan %d", len(page.Items))
	}

	// Quan ly nhanh khac khong chia duoc.
	status, data = f.do(http.MethodPost, "/api/v1/holds/assign",
		f.token(uidMgrSib, 1, "org_1.org_3", 3, "SALES"),
		map[string]any{
			"lead_ids":       []string{lead.ID},
			"to_user_id":     uidStaffA,
			"to_org_node_id": 5,
			"to_org_path":    "org_1.org_2.org_5",
		})
	if status == http.StatusOK {
		t.Fatalf("quan ly nhanh khac khong duoc chia data trong hop thu: %s", data)
	}
}

// TestDataKhongVaoHopThuHaiLan kiem tra idempotent: mot data chi nam trong mot
// hop thu, khong phai nhieu lan.
func TestDataKhongVaoHopThuHaiLan(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	ok, err := f.svc.EnqueueLeadHold(context.Background(), 1, lead.ID, 5, "org_1.org_2.org_5")
	if err != nil {
		t.Fatalf("lan 1: %v", err)
	}
	if !ok {
		t.Fatal("lan 1 phai dua data vao hop thu")
	}

	ok, err = f.svc.EnqueueLeadHold(context.Background(), 1, lead.ID, 5, "org_1.org_2.org_5")
	if err != nil {
		t.Fatalf("lan 2: %v", err)
	}
	if ok {
		t.Fatal("lan 2 khong duoc dua data vao hop thu lai")
	}

	var n int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM lead_holds WHERE lead_id = $1::uuid`, lead.ID).Scan(&n); err != nil {
		t.Fatalf("dem muc hop thu: %v", err)
	}
	if n != 1 {
		t.Fatalf("phai co dung 1 muc hop thu, nhan %d", n)
	}
}

// TestChiaTrungHopThuHaiLanBiTuChoi kiem tra hai quan ly bam chia cung mot data
// thi chi mot nguoi duoc, nguoi con lai bi tu choi.
func TestChiaTrungHopThuHaiLanBiTuChoi(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)
	if _, err := f.svc.EnqueueLeadHold(context.Background(), 1, lead.ID, 5, "org_1.org_2.org_5"); err != nil {
		t.Fatalf("dua data vao hop thu: %v", err)
	}

	// Lan 1: chia thanh cong.
	status, data := f.do(http.MethodPost, "/api/v1/holds/assign",
		f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"),
		map[string]any{
			"lead_ids":       []string{lead.ID},
			"to_user_id":     uidStaffB,
			"to_org_node_id": 5,
			"to_org_path":    "org_1.org_2.org_5",
		})
	if status != http.StatusOK {
		t.Fatalf("chia lan 1 that bai: %d %s", status, data)
	}

	// Lan 2: data da ra khoi hop thu nen bi tu choi.
	status, data = f.do(http.MethodPost, "/api/v1/holds/assign",
		f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"),
		map[string]any{
			"lead_ids":       []string{lead.ID},
			"to_user_id":     uidStaffA,
			"to_org_node_id": 5,
			"to_org_path":    "org_1.org_2.org_5",
		})
	if status == http.StatusOK {
		t.Fatalf("chia lai data da chia phai bi tu choi: %s", data)
	}
}
