package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// orphanHoldDTOTest là cấu trúc đọc lại phản hồi danh sách data treo.
type orphanHoldDTOTest struct {
	Items []struct {
		LeadID       string `json:"lead_id"`
		Label        string `json:"label"`
		OrphanUserID string `json:"orphan_user_id"`
		PhoneMasked  string `json:"phone_masked"`
	} `json:"items"`
	NextCursor string `json:"next_cursor"`
	Total      int    `json:"total"`
}

// TestOrphanHoldListEmptyKhiChuaCoDataTreo kiểm tra danh sách rỗng ban đầu.
func TestOrphanHoldListEmptyKhiChuaCoDataTreo(t *testing.T) {
	f := newFixture(t)
	status, data := f.do(http.MethodGet, "/api/v1/orphan-holds", f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("mong đợi 200, nhận %d: %s", status, data)
	}
	var page orphanHoldDTOTest
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("giải mã phản hồi: %v", err)
	}
	if page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("mong đợi danh sách rỗng, nhận %d dòng", len(page.Items))
	}
}

// TestNhanSuNghiViecDuocTreoVaCauPhepBanGiao kiểm tra toàn bộ vòng đời ORPHAN_HOLD:
//
//  1. Nhân sự nghỉ việc ⇒ data của họ chuyển sang trạng thái treo.
//  2. Cấp trên thấy danh sách data treo.
//  3. Cấp trên bàn giao cho một sale cụ thể ⇒ data ra khỏi trạng thái treo.
//  4. Lịch sử bàn giao được ghi lại.
func TestNhanSuNghiViecDuocTreoVaCauPhepBanGiao(t *testing.T) {
	f := newFixture(t)

	// Nhân viên tạo lead, nên lead thuộc sở hữu của nhân viên này.
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	// Hệ thống đánh dấu treo khi nhân sự nghỉ việc (IAM phát sự kiện).
	n, err := f.svc.MarkOrphanHold(context.Background(), 1, uidStaffA, "org_1.org_2.org_5")
	if err != nil {
		t.Fatalf("đánh dấu data treo: %v", err)
	}
	if n != 1 {
		t.Fatalf("mong đợi treo 1 lead, nhận %d", n)
	}

	// Cấp trên (cấp 3) thấy data treo trong nhánh của mình.
	status, data := f.do(http.MethodGet, "/api/v1/orphan-holds", f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("cấp trên phải xem được data treo: %d %s", status, data)
	}
	var page orphanHoldDTOTest
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("giải mã phản hồi: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("mong đợi 1 data treo, nhận %d (total %d)", len(page.Items), page.Total)
	}
	item := page.Items[0]
	if item.LeadID != lead.ID {
		t.Fatalf("sai lead trong danh sách treo: %s", item.LeadID)
	}
	if item.OrphanUserID != uidStaffA {
		t.Fatalf("sai nhân sự nghỉ việc: %s", item.OrphanUserID)
	}
	if item.Label == "" {
		t.Fatal("data treo phải có nhãn hiển thị")
	}
	if item.PhoneMasked == rawPhone || item.PhoneMasked == "" {
		t.Fatalf("SĐT phải được che: %q", item.PhoneMasked)
	}

	// Cấp trên bàn giao cho một sale khác trong nhánh.
	status, data = f.do(http.MethodPost, "/api/v1/orphan-holds/"+lead.ID+"/transfer",
		f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"),
		map[string]any{
			"to_user_id":     uidStaffB,
			"to_org_node_id": 5,
			"to_org_path":    "org_1.org_2.org_5",
			"reason":         "nhân sự nghỉ việc",
		})
	if status != http.StatusOK {
		t.Fatalf("bàn giao data treo thất bại: %d %s", status, data)
	}

	// Data không còn treo nữa.
	status, data = f.do(http.MethodGet, "/api/v1/orphan-holds", f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("mong đợi 200, nhận %d: %s", status, data)
	}
	page = orphanHoldDTOTest{}
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("giải mã phản hồi: %v", err)
	}
	if len(page.Items) != 0 {
		t.Fatalf("sau khi bàn giao không còn data treo, nhận %d", len(page.Items))
	}

	// Lịch sử bàn giao được ghi lại.
	status, data = f.do(http.MethodGet, "/api/v1/orphan-holds/"+uidStaffA+"/transfers",
		f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("xem lịch sử bàn giao: %d %s", status, data)
	}
	var hist struct {
		Items []struct {
			LeadID       string `json:"lead_id"`
			TransferType string `json:"transfer_type"`
			ToUserID     string `json:"to_user_id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &hist); err != nil {
		t.Fatalf("giải mã lịch sử: %v", err)
	}
	if len(hist.Items) != 1 {
		t.Fatalf("mong đợi 1 dòng lịch sử, nhận %d", len(hist.Items))
	}
	if hist.Items[0].ToUserID != uidStaffB || hist.Items[0].TransferType != "MANUAL_TO_USER" {
		t.Fatalf("lịch sử bàn giao sai: %+v", hist.Items[0])
	}
}

// TestNhanVienKhongDuocXemOrphanHold kiểm tra nhân viên cấp 6 bị chặn.
func TestNhanVienKhongDuocXemOrphanHold(t *testing.T) {
	f := newFixture(t)
	f.mustCreate(f.staffA(), rawPhoneV)
	if _, err := f.svc.MarkOrphanHold(context.Background(), 1, uidStaffA, "org_1.org_2.org_5"); err != nil {
		t.Fatalf("đánh dấu data treo: %v", err)
	}

	status, data := f.do(http.MethodGet, "/api/v1/orphan-holds", f.staffA(), nil)
	if status != http.StatusForbidden {
		t.Fatalf("nhân viên phải bị chặn, nhận %d: %s", status, data)
	}
}

// TestQuanLyKhacNhanhKhongThayBanGiaoDataTreo kiểm tra BOLA guard: quản lý
// ở nhánh khác không thấy và không bàn giao được data treo của nhánh này.
func TestQuanLyKhacNhanhKhongThayBanGiaoDataTreo(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)
	if _, err := f.svc.MarkOrphanHold(context.Background(), 1, uidStaffA, "org_1.org_2.org_5"); err != nil {
		t.Fatalf("đánh dấu data treo: %v", err)
	}

	// Quản lý nhánh anh em không thấy data treo.
	status, data := f.do(http.MethodGet, "/api/v1/orphan-holds", f.token(uidMgrSib, 1, "org_1.org_3", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("mong đợi 200, nhận %d: %s", status, data)
	}
	var page orphanHoldDTOTest
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("giải mã phản hồi: %v", err)
	}
	if len(page.Items) != 0 {
		t.Fatalf("quản lý nhánh khác không được thấy data treo, nhận %d", len(page.Items))
	}

	// Quản lý nhánh khác không bàn giao được.
	status, data = f.do(http.MethodPost, "/api/v1/orphan-holds/"+lead.ID+"/transfer",
		f.token(uidMgrSib, 1, "org_1.org_3", 3, "SALES"),
		map[string]any{
			"to_user_id":     uidStaffA,
			"to_org_node_id": 5,
			"to_org_path":    "org_1.org_2.org_5",
		})
	if status == http.StatusOK {
		t.Fatalf("quản lý nhánh khác không được bàn giao data treo: %s", data)
	}
}

// TestBatchTransferOrphanHoldsVeKho kiểm tra nhánh (b) của `yeucau.md` §2.4.4:
// chuyển hàng loạt data treo về kho số.
func TestBatchTransferOrphanHoldsVeKho(t *testing.T) {
	f := newFixture(t)
	leadA := f.mustCreate(f.staffA(), rawPhoneV)
	leadB := f.mustCreate(f.staffA(), "+84912345679")

	if _, err := f.svc.MarkOrphanHold(context.Background(), 1, uidStaffA, "org_1.org_2.org_5"); err != nil {
		t.Fatalf("đánh dấu data treo: %v", err)
	}

	status, data := f.do(http.MethodPost, "/api/v1/orphan-holds/batch-transfer",
		f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"),
		map[string]any{
			"orphan_user_id": uidStaffA,
		})
	if status != http.StatusOK {
		t.Fatalf("bàn giao hàng loạt thất bại: %d %s", status, data)
	}
	var result struct {
		Transferred int      `json:"transferred"`
		PoolOrgPath string   `json:"pool_org_path"`
		LeadIDs     []string `json:"lead_ids"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("giải mã phản hồi: %v", err)
	}
	if result.Transferred != 2 {
		t.Fatalf("mong đợi chuyển 2 data, nhận %d", result.Transferred)
	}
	if result.PoolOrgPath != "org_1.org_2" {
		t.Fatalf("kho nhận phải là kho của người gọi, nhận %q", result.PoolOrgPath)
	}

	// Hai lead nằm trong kho số của nhóm, không còn chủ sở hữu và không treo.
	var inPool bool
	var poolPath string
	var orphan bool
	err := f.pool.QueryRow(context.Background(),
		`SELECT is_in_pool, COALESCE(pool_org_path::text, ''), is_orphan_hold
		   FROM leads WHERE id = $1::uuid`, leadA.ID).Scan(&inPool, &poolPath, &orphan)
	if err != nil {
		t.Fatalf("đọc lead: %v", err)
	}
	if !inPool || poolPath != "org_1.org_2" || orphan {
		t.Fatalf("lead chưa vào kho đúng: in_pool=%v pool=%q orphan=%v", inPool, poolPath, orphan)
	}

	// Danh sách data treo giờ r��ng.
	status, data = f.do(http.MethodGet, "/api/v1/orphan-holds", f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("mong đợi 200, nhận %d: %s", status, data)
	}
	page := orphanHoldDTOTest{}
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("giải mã phản hồi: %v", err)
	}
	if len(page.Items) != 0 {
		t.Fatalf("sau khi bàn giao hàng loạt không còn data treo, nhận %d", len(page.Items))
	}

	// Cả hai lead đều được ghi vào lịch sử bàn giao.
	status, data = f.do(http.MethodGet, "/api/v1/orphan-holds/"+uidStaffA+"/transfers",
		f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("xem lịch sử bàn giao: %d %s", status, data)
	}
	var hist struct {
		Items []struct {
			LeadID       string `json:"lead_id"`
			TransferType string `json:"transfer_type"`
			PoolOrgPath  string `json:"pool_org_path"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &hist); err != nil {
		t.Fatalf("giải mã lịch sử: %v", err)
	}
	if len(hist.Items) != 2 {
		t.Fatalf("mong đợi 2 dòng lịch sử, nhận %d", len(hist.Items))
	}
	for _, it := range hist.Items {
		if it.TransferType != "BATCH_TO_POOL" || it.PoolOrgPath != "org_1.org_2" {
			t.Fatalf("dòng lịch sử sai: %+v", it)
		}
	}
	_ = leadB
}

// TestDataTreoKhongBiDayVeKhoKhiNhanSuNghiViec kiểm tra nguyên tắc cốt lõi:
// data của nhân sự nghỉ việc KHÔNG bị đẩy vào kho số, mà ở lại trạng thái
// treo và vẫn giữ chủ sở hữu cũ để không mất dấu vết lịch sử.
func TestDataTreoKhongBiDayVeKhoKhiNhanSuNghiViec(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	if _, err := f.svc.MarkOrphanHold(context.Background(), 1, uidStaffA, "org_1.org_2.org_5"); err != nil {
		t.Fatalf("đánh dấu data treo: %v", err)
	}

	var inPool bool
	var ownerUserID string
	var ownerOrgPath string
	var orphanHoldUserID string
	var orphanHoldAt *time.Time
	err := f.pool.QueryRow(context.Background(),
		`SELECT is_in_pool, owner_user_id::text, owner_org_path::text,
		        COALESCE(orphan_hold_user_id::text, ''), orphan_hold_at
		   FROM leads WHERE id = $1::uuid`, lead.ID).
		Scan(&inPool, &ownerUserID, &ownerOrgPath, &orphanHoldUserID, &orphanHoldAt)
	if err != nil {
		t.Fatalf("đọc lead: %v", err)
	}
	if inPool {
		t.Fatal("data của nhân sự nghỉ việc không được đẩy vào kho số")
	}
	if ownerUserID != uidStaffA {
		t.Fatalf("data treo phải giữ chủ sở hữu cũ, nhận %q", ownerUserID)
	}
	if ownerOrgPath != "org_1.org_2.org_5" {
		t.Fatalf("data treo phải neo tại nhánh của nhân sự, nhận %q", ownerOrgPath)
	}
	if orphanHoldUserID != uidStaffA || orphanHoldAt == nil {
		t.Fatalf("thiếu thông tin treo: %q %v", orphanHoldUserID, orphanHoldAt)
	}
}
