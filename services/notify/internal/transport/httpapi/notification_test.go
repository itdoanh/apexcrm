package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/apexfintech/crm/services/notify/internal/domain"
)

const (
	// nguoiDung là người dùng nhận thông báo trong test.
	nguoiDung = "11111111-1111-4111-8111-111111111111"
	// nguoiDungKhac là người dùng khác, dùng để kiểm tra rào quyền.
	nguoiDungKhac = "22222222-2222-4222-8222-222222222222"
	// quanLy là quản lý cấp 3, nằm trên nhánh "t1".
	quanLy = "33333333-3333-4333-8333-333333333333"
)

func TestDanhSachThongBaoChiTraVeThongBaoCuaNguoiGoi(t *testing.T) {
	h, pool := thiếtLập(t)
	chènThôngBáo(t, pool, nguoiDung, domain.CategoryDataDistribution, domain.EventLeadAssignedToMe, "Có data mới")
	chènThôngBáo(t, pool, nguoiDungKhac, domain.CategoryDataDistribution, domain.EventLeadAssignedToMe, "Data của người khác")

	token := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec := gọi(t, h, http.MethodGet, "/api/v1/notifications", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("mong đợi 200, nhận %d: %s", rec.Code, rec.Body.String())
	}

	var page notificationPageDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("giải mã phản hồi: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("mong đợi 1 thông báo, nhận %d", len(page.Items))
	}
	if page.Items[0].Title != "Có data mới" {
		t.Fatalf("mong đợi thông báo của chính mình, nhận %q", page.Items[0].Title)
	}
}

func TestThongBaoCuaNguoiKhacTraVeKhongTimThay(t *testing.T) {
	h, pool := thiếtLập(t)
	id := chènThôngBáo(t, pool, nguoiDungKhac, domain.CategoryDataDistribution, domain.EventLeadAssignedToMe, "Data của người khác")

	token := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec := gọi(t, h, http.MethodGet, "/api/v1/notifications/"+id, token, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("mong đợi 404, nhận %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDanhDauDaDocCapNhatBadge(t *testing.T) {
	h, pool := thiếtLập(t)
	chènThôngBáo(t, pool, nguoiDung, domain.CategoryDataDistribution, domain.EventLeadAssignedToMe, "Có data mới")

	token := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec := gọi(t, h, http.MethodGet, "/api/v1/notifications/unread-count", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("mong đợi 200, nhận %d", rec.Code)
	}
	var counts unreadCountsDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &counts); err != nil {
		t.Fatalf("giải mã badge: %v", err)
	}
	if counts.Total != 1 || counts.Data != 1 {
		t.Fatalf("mong đợi badge 1/1, nhận %+v", counts)
	}

	// Lấy id thông báo để đánh dấu đã đọc.
	rec = gọi(t, h, http.MethodGet, "/api/v1/notifications", token, nil)
	var page notificationPageDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("giải mã danh sách: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("mong đợi 1 thông báo, nhận %d", len(page.Items))
	}

	rec = gọi(t, h, http.MethodPost, "/api/v1/notifications/"+page.Items[0].ID+"/read", token, map[string]any{"is_read": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("đánh dấu đã đọc: mong đợi 200, nhận %d: %s", rec.Code, rec.Body.String())
	}

	rec = gọi(t, h, http.MethodGet, "/api/v1/notifications/unread-count", token, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &counts); err != nil {
		t.Fatalf("giải mã badge: %v", err)
	}
	if counts.Total != 0 || counts.Data != 0 {
		t.Fatalf("sau khi đọc badge phải bằng 0, nhận %+v", counts)
	}
}

func TestGhimThongBao(t *testing.T) {
	h, pool := thiếtLập(t)
	id := chènThôngBáo(t, pool, nguoiDung, domain.CategoryDataDistribution, domain.EventLeadAssignedToMe, "Có data mới")

	token := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec := gọi(t, h, http.MethodPost, "/api/v1/notifications/"+id+"/pin", token, map[string]any{"is_pinned": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("ghim: mong đợi 200, nhận %d: %s", rec.Code, rec.Body.String())
	}
	var n notificationDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &n); err != nil {
		t.Fatalf("giải mã thông báo: %v", err)
	}
	if !n.IsPinned {
		t.Fatal("thông báo phải được ghim")
	}
}

func TestThieuTokenBiTuChoi(t *testing.T) {
	h, _ := thiếtLập(t)
	rec := gọi(t, h, http.MethodGet, "/api/v1/notifications", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("mong đợi 401, nhận %d", rec.Code)
	}
}

func TestDatChinhSachCaNhan(t *testing.T) {
	h, _ := thiếtLập(t)
	token := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec := gọi(t, h, http.MethodPost, "/api/v1/notifications/policies", token, map[string]any{
		"scope_type":     "USER_PERSONAL",
		"event_code":     "MANUAL_DATA_ARRIVED",
		"target_user_id": nguoiDung,
		"delivery_mode":  "DIGEST_15M",
		"channels": map[string]any{
			"in_app": true, "sound": false, "vibration": true,
			"web_push": false, "mobile_push": false,
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("đặt chính sách: mong đợi 200, nhận %d: %s", rec.Code, rec.Body.String())
	}
	var p policyDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("giải mã chính sách: %v", err)
	}
	if p.Delivery != "DIGEST_15M" {
		t.Fatalf("mong đợi DIGEST_15M, nhận %s", p.Delivery)
	}
	if p.Channels.Sound {
		t.Fatal("kênh âm thanh phải tắt")
	}
}

func TestDatChinhSachCaNhanChoNguoiKhacBiTuChoi(t *testing.T) {
	h, _ := thiếtLập(t)
	token := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec := gọi(t, h, http.MethodPost, "/api/v1/notifications/policies", token, map[string]any{
		"scope_type":     "USER_PERSONAL",
		"event_code":     "MANUAL_DATA_ARRIVED",
		"target_user_id": nguoiDungKhac,
		"delivery_mode":  "DIGEST_15M",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("mong đợi 403, nhận %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDatChinhSachToanHeThongChiSystemAdmin(t *testing.T) {
	h, _ := thiếtLập(t)
	token := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec := gọi(t, h, http.MethodPost, "/api/v1/notifications/policies", token, map[string]any{
		"scope_type":    "GLOBAL_ADMIN",
		"event_code":    "MANUAL_DATA_ARRIVED",
		"delivery_mode": "DIGEST_5M",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("mong đợi 403, nhận %d: %s", rec.Code, rec.Body.String())
	}
}

func TestChinhSachBatBuocKhongTatDuoc(t *testing.T) {
	h, _ := thiếtLập(t)
	token := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec := gọi(t, h, http.MethodPost, "/api/v1/notifications/policies", token, map[string]any{
		"scope_type":     "USER_PERSONAL",
		"event_code":     "LEAD_ASSIGNED_TO_ME",
		"target_user_id": nguoiDung,
		"delivery_mode":  "OFF",
		"is_enabled":     false,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("mong đợi 200, nhận %d: %s", rec.Code, rec.Body.String())
	}
	var p policyDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("giải mã chính sách: %v", err)
	}
	if !p.IsEnabled {
		t.Fatal("sự kiện bắt buộc không được tắt")
	}
	if p.Delivery != "REALTIME" {
		t.Fatalf("sự kiện bắt buộc phải REALTIME, nhận %s", p.Delivery)
	}
}

func TestChinhSachHieuLucPhanGiaiBaTang(t *testing.T) {
	h, _ := thiếtLập(t)
	tokenCeo := sinhToken(t, quanLy, 1, "t1", "CEO")
	rec := gọi(t, h, http.MethodPost, "/api/v1/notifications/policies", tokenCeo, map[string]any{
		"scope_type":                "GLOBAL_ADMIN",
		"event_code":                "MANUAL_DATA_ARRIVED",
		"delivery_mode":             "DIGEST_5M",
		"lock_subordinate_override": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("đặt chính sách toàn hệ thống: mong đợi 200, nhận %d: %s", rec.Code, rec.Body.String())
	}

	tokenNhanVien := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec = gọi(t, h, http.MethodGet, "/api/v1/notifications/policies/effective?event_code=MANUAL_DATA_ARRIVED", tokenNhanVien, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("đọc chính sách hiệu lực: mong đợi 200, nhận %d: %s", rec.Code, rec.Body.String())
	}
	var overview policyOverviewDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &overview); err != nil {
		t.Fatalf("giải mã tổng hợp: %v", err)
	}
	if overview.Effective.Delivery != "DIGEST_5M" {
		t.Fatalf("mong đợi DIGEST_5M, nhận %s", overview.Effective.Delivery)
	}
	if overview.Effective.DecidedBy != "GLOBAL_ADMIN" {
		t.Fatalf("mong đợi tầng GLOBAL_ADMIN, nhận %s", overview.Effective.DecidedBy)
	}
	if overview.Effective.LockedBy != "GLOBAL_ADMIN" {
		t.Fatalf("mong đợi khóa bởi GLOBAL_ADMIN, nhận %s", overview.Effective.LockedBy)
	}
}

func TestTaoThongBaoBroadcastToanHeThong(t *testing.T) {
	h, _ := thiếtLập(t)
	tokenCeo := sinhToken(t, quanLy, 1, "t1", "CEO")
	rec := gọi(t, h, http.MethodPost, "/api/v1/notifications/broadcasts", tokenCeo, map[string]any{
		"category":      "SYSTEM_MAINTENANCE",
		"target_scope":  "GLOBAL",
		"title":         "Bảo trì hệ thống Thứ 7 23:00",
		"body_markdown": "Hệ thống sẽ không khả dụng trong 3 giờ.",
		"priority":      "CRITICAL",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("tạo broadcast: mong đợi 201, nhận %d: %s", rec.Code, rec.Body.String())
	}
	var b broadcastDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("giải mã broadcast: %v", err)
	}
	if b.ID == "" {
		t.Fatal("broadcast phải có mã")
	}

	// Nhân viên phải nhìn thấy broadcast toàn hệ thống.
	tokenNhanVien := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec = gọi(t, h, http.MethodGet, "/api/v1/notifications/broadcasts", tokenNhanVien, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("mong đợi 200, nhận %d", rec.Code)
	}
	var list broadcastListDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("giải mã danh sách: %v", err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("mong đợi 1 broadcast, nhận %d", len(list.Items))
	}
	if list.Items[0].IsRead {
		t.Fatal("broadcast chưa đọc phải có is_read = false")
	}
}

func TestNhanVienKhongTaoDuocBroadcastToanHeThong(t *testing.T) {
	h, _ := thiếtLập(t)
	token := sinhToken(t, nguoiDung, 6, "t1.d2.b3.p4.g5", "SALE")
	rec := gọi(t, h, http.MethodPost, "/api/v1/notifications/broadcasts", token, map[string]any{
		"category":     "SYSTEM_MAINTENANCE",
		"target_scope": "GLOBAL",
		"title":        "Bảo trì hệ thống",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("mong đợi 403, nhận %d: %s", rec.Code, rec.Body.String())
	}
}
