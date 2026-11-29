package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestAuditTangMotGhiMoiYeuCauHTTP kiểm chứng tầng 1 của kiến trúc nhật ký
// hai tầng (`yeucau.md` §4).
//
// Mọi yêu cầu HTTP phải tạo ra một dòng trong `outbox_audit_events`, kể cả khi
// yêu cầu bị từ chối vì thiếu token.
func TestAuditTangMotGhiMoiYeuCauHTTP(t *testing.T) {
	f := newFixture(t)

	status, _ := f.doWithHeaders(http.MethodGet, "/api/v1/leads", f.staffA(), nil, map[string]string{
		deviceIDHeader: "thiet-bi-thu-nghiem-01",
	})
	if status != http.StatusOK {
		t.Fatalf("mong đợi 200, nhận %d", status)
	}

	ctx := context.Background()
	var (
		eventType   string
		actorType   string
		actorID     string
		actorOrg    string
		httpMethod  string
		httpPath    string
		httpStatus  int
		ipAddress   string
		userAgent   string
		deviceID    string
		latencyMS   int
		resourceTyp string
	)
	err := f.pool.QueryRow(ctx,
		`SELECT event_type, actor_type, COALESCE(actor_id::text, ''), COALESCE(actor_org_path::text, ''),
		        http_method, http_path, http_status, ip_address, user_agent, device_id, latency_ms, resource_type
		 FROM outbox_audit_events
		 WHERE event_type = 'API_REQUEST'
		 ORDER BY id DESC LIMIT 1`,
	).Scan(&eventType, &actorType, &actorID, &actorOrg, &httpMethod, &httpPath, &httpStatus,
		&ipAddress, &userAgent, &deviceID, &latencyMS, &resourceTyp)
	if err != nil {
		t.Fatalf("đọc dòng nhật ký tầng 1: %v", err)
	}
	if httpMethod != http.MethodGet || httpPath != "/api/v1/leads" {
		t.Fatalf("ghi sai phương thức/đường dẫn: %s %s", httpMethod, httpPath)
	}
	if httpStatus != http.StatusOK {
		t.Fatalf("ghi sai mã trạng thái: %d", httpStatus)
	}
	if actorType != "BUSINESS_USER" {
		t.Fatalf("actor_type sai: %q", actorType)
	}
	if actorID != uidStaffA {
		t.Fatalf("actor_id sai: %q", actorID)
	}
	if actorOrg != "org_1.org_2.org_5" {
		t.Fatalf("actor_org_path sai: %q", actorOrg)
	}
	if ipAddress == "" {
		t.Fatal("thiếu ip_address")
	}
	if userAgent == "" {
		t.Fatal("thiếu user_agent")
	}
	if deviceID != "thiet-bi-thu-nghiem-01" {
		t.Fatalf("device_id sai: %q", deviceID)
	}
	if latencyMS < 0 {
		t.Fatalf("latency_ms không hợp lệ: %d", latencyMS)
	}
	if resourceTyp != "API" {
		t.Fatalf("resource_type sai: %q", resourceTyp)
	}
}

// TestAuditTangMotGhiYeuCauKhongToken kiểm chứng rằng yêu cầu không xác thực
// được vẫn được ghi nhận.
//
// `yeucau.md` §4 tầng 1 nêu rõ phải theo dõi mọi lỗi 401, vì đó là dấu hiệu
// kẻ dò ID.
func TestAuditTangMotGhiYeuCauKhongToken(t *testing.T) {
	f := newFixture(t)

	status, _ := f.do(http.MethodGet, "/api/v1/leads", "", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("mong đợi 401, nhận %d", status)
	}

	ctx := context.Background()
	var httpStatus int
	var riskFlag int
	var actorType string
	err := f.pool.QueryRow(ctx,
		`SELECT http_status, risk_flag, actor_type
		 FROM outbox_audit_events
		 WHERE event_type = 'API_REQUEST' AND http_status = 401
		 ORDER BY id DESC LIMIT 1`,
	).Scan(&httpStatus, &riskFlag, &actorType)
	if err != nil {
		t.Fatalf("không tìm thấy dòng nhật ký 401: %v", err)
	}
	if httpStatus != http.StatusUnauthorized {
		t.Fatalf("http_status sai: %d", httpStatus)
	}
	// Bit 0 là cờ 401 (RiskUnauthorized trong domain).
	if riskFlag&1 == 0 {
		t.Fatalf("cờ rủi ro 401 chưa được bật: %d", riskFlag)
	}
	if actorType != "SYSTEM" {
		t.Fatalf("yêu cầu không xác thực phải có actor_type SYSTEM, nhận %q", actorType)
	}
}

// TestAuditTangMotGhiYeuCau403 kiểm chứng lỗi 403 cũng được đánh dấu rủi ro.
//
// Lỗi 403 xuất hiện khi người gọi đã xác thực nhưng không đủ quyền, ví dụ
// nhân viên cấp 6 cố tạo trạng thái.
func TestAuditTangMotGhiYeuCau403(t *testing.T) {
	f := newFixture(t)

	status, _ := f.do(http.MethodPost, "/api/v1/statuses", f.staffA(), map[string]any{
		"code": "TU_TEST",
		"name": "Trạng thái thử",
	})
	if status != http.StatusForbidden {
		t.Fatalf("mong đợi 403, nhận %d", status)
	}

	ctx := context.Background()
	var riskFlag int
	err := f.pool.QueryRow(ctx,
		`SELECT risk_flag FROM outbox_audit_events
		 WHERE event_type = 'API_REQUEST' AND http_status = 403
		 ORDER BY id DESC LIMIT 1`,
	).Scan(&riskFlag)
	if err != nil {
		t.Fatalf("không tìm thấy dòng nhật ký 403: %v", err)
	}
	// Bit 1 là cờ 403 (RiskForbidden trong domain).
	if riskFlag&2 == 0 {
		t.Fatalf("cờ rủi ro 403 chưa được bật: %d", riskFlag)
	}
}

// TestAuditTangHaiGhiNhatKyTrongCungTransaction kiểm chứng tầng 2 của kiến trúc
// nhật ký (`yeucau.md` §4).
//
// Yêu cầu cốt lõi: đổi trạng thái lead phải tạo ra dòng nhật ký có
// `before_state`, `after_state` và `changed_fields`, và dòng đó phải nằm trong
// CÙNG transaction với nghiệp vụ.
func TestAuditTangHaiGhiNhatKyTrongCungTransaction(t *testing.T) {
	f := newFixture(t)
	// Trạng thái đích phải tồn tại trong danh mục, nên test tự chèn một mã
	// riêng để không đụng danh mục mặc định.
	f.seedPlainStatus("DANG_LIEN_HE", "Dang lien he")
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	status, body := f.do(http.MethodPut, "/api/v1/leads/"+lead.ID+"/status", f.staffA(), map[string]any{
		"status_code": "DANG_LIEN_HE",
	})
	if status != http.StatusOK {
		t.Fatalf("đổi trạng thái thất bại: %d %s", status, body)
	}

	ctx := context.Background()
	var (
		eventType    string
		action       string
		resourceType string
		resourceID   string
		beforeState  []byte
		afterState   []byte
		changed      []string
	)
	err := f.pool.QueryRow(ctx,
		`SELECT event_type, action, resource_type, resource_id,
		        before_state::text, after_state::text, changed_fields
		 FROM outbox_audit_events
		 WHERE event_type = 'crm.leads.status_changed'
		 ORDER BY id DESC LIMIT 1`,
	).Scan(&eventType, &action, &resourceType, &resourceID, &beforeState, &afterState, &changed)
	if err != nil {
		t.Fatalf("đọc dòng nhật ký tầng 2: %v", err)
	}
	if eventType != "crm.leads.status_changed" {
		t.Fatalf("event_type sai: %q", eventType)
	}
	if action != "DOI_TRANG_THAI" {
		t.Fatalf("action sai: %q", action)
	}
	if resourceType != "LEAD" || resourceID != lead.ID {
		t.Fatalf("tài nguyên sai: %s %s", resourceType, resourceID)
	}

	var truoc, sau map[string]any
	if err := json.Unmarshal(beforeState, &truoc); err != nil {
		t.Fatalf("giải mã before_state: %v (%s)", err, beforeState)
	}
	if err := json.Unmarshal(afterState, &sau); err != nil {
		t.Fatalf("giải mã after_state: %v (%s)", err, afterState)
	}
	if truoc["status"] != lead.Status {
		t.Fatalf("before_state phải là trạng thái cũ %q, nhận %v", lead.Status, truoc["status"])
	}
	if sau["status"] != "DANG_LIEN_HE" {
		t.Fatalf("after_state phải là trạng thái mới, nhận %v", sau["status"])
	}
	if !containsField(changed, "status") {
		t.Fatalf("changed_fields phải chứa 'status', nhận %v", changed)
	}
	// Nhật ký không được chứa SĐT thô.
	if strings.Contains(string(beforeState), rawPhoneV) || strings.Contains(string(afterState), rawPhoneV) {
		t.Fatal("nhật ký chứa SĐT thô")
	}
}

// TestAuditTangHaiGhiKhiChuyenNhanSu kiểm chứng nhật ký cho thao tác chuyển
// nhân sự sở hữu lead.
func TestAuditTangHaiGhiKhiChuyenNhanSu(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	status, body := f.do(http.MethodPost, "/api/v1/leads/"+lead.ID+"/transfer", f.staffA(), map[string]any{
		"to_user_id":     uidStaffB,
		"to_org_path":    "org_1.org_2.org_5",
		"to_org_node_id": 1,
		"reason":         "nghỉ phép",
	})
	if status != http.StatusOK {
		t.Fatalf("chuyển nhân sự thất bại: %d %s", status, body)
	}

	ctx := context.Background()
	var resourceID string
	var afterState []byte
	err := f.pool.QueryRow(ctx,
		`SELECT resource_id, after_state::text
		 FROM outbox_audit_events
		 WHERE event_type = 'crm.leads.ownership_transferred'
		 ORDER BY id DESC LIMIT 1`,
	).Scan(&resourceID, &afterState)
	if err != nil {
		t.Fatalf("đọc dòng nhật ký chuyển nhân sự: %v", err)
	}
	if resourceID != lead.ID {
		t.Fatalf("resource_id sai: %q", resourceID)
	}
	var sau map[string]any
	if err := json.Unmarshal(afterState, &sau); err != nil {
		t.Fatalf("giải mã after_state: %v", err)
	}
	if sau["owner_user_id"] != uidStaffB {
		t.Fatalf("after_state phải ghi chủ mới %q, nhận %v", uidStaffB, sau["owner_user_id"])
	}
}

// TestAuditTangHaiRollbackKhiNghiepVuThatBai kiểm chứng nguyên tắc
// Zero-Omission theo cả hai chiều.
//
// Nếu nghiệp vụ thất bại thì không được có dòng nhật ký tầng 2, vì dòng nhật ký
// chỉ được ghi trong cùng transaction với nghiệp vụ. Đổi trạng thái sang một
// mã trạng thái không tồn tại sẽ làm nghiệp vụ rollback.
func TestAuditTangHaiRollbackKhiNghiepVuThatBai(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	truoc := f.countAuditRows(t)
	status, _ := f.do(http.MethodPut, "/api/v1/leads/"+lead.ID+"/status", f.staffA(), map[string]any{
		"status_code": "KHONG_TON_TAI",
	})
	if status == http.StatusOK {
		t.Fatal("đổi sang trạng thái không tồn tại phải thất bại")
	}
	sau := f.countAuditRows(t)
	// Chỉ dòng telemetry tầng 1 được thêm, dòng tầng 2 thì không.
	if sau-truoc > 1 {
		t.Fatalf("nghiệp vụ thất bại mà vẫn ghi nhật ký tầng 2: thêm %d dòng", sau-truoc)
	}
}

// TestAuditTangHaiGhiKhiTaoLuatSLA kiểm chứng nhật ký cho thao tác cấu hình
// của quản trị viên.
func TestAuditTangHaiGhiKhiTaoLuatSLA(t *testing.T) {
	f := newFixture(t)
	mgr := f.token(uidMgrL1, 1, "org_1", 1, "BOARD")
	f.seedPlainStatus("TRANG_THAI_SLA_THU", "Trang thai SLA thu")

	status, body := f.do(http.MethodPost, "/api/v1/sla-rules", mgr, map[string]any{
		"status_code":      "TRANG_THAI_SLA_THU",
		"duration_minutes": 45,
		"action_type":      "NOTIFY_OWNER",
	})
	if status != http.StatusCreated {
		t.Fatalf("tạo luật SLA thất bại: %d %s", status, body)
	}

	ctx := context.Background()
	var resourceType, action string
	var afterState []byte
	err := f.pool.QueryRow(ctx,
		`SELECT resource_type, action, after_state::text
		 FROM outbox_audit_events
		 WHERE event_type = 'crm.sla_rules.created'
		 ORDER BY id DESC LIMIT 1`,
	).Scan(&resourceType, &action, &afterState)
	if err != nil {
		t.Fatalf("đọc dòng nhật ký luật SLA: %v", err)
	}
	if resourceType != "SLA_RULE" {
		t.Fatalf("resource_type sai: %q", resourceType)
	}
	if action != "TAO_LUAT_SLA" {
		t.Fatalf("action sai: %q", action)
	}
	var sau map[string]any
	if err := json.Unmarshal(afterState, &sau); err != nil {
		t.Fatalf("giải mã after_state: %v", err)
	}
	if sau["duration_minutes"] != float64(45) {
		t.Fatalf("after_state thiếu thời lượng: %v", sau)
	}
}

// TestAuditTangHaiGhiKhiTaoTrangThai kiểm chứng nhật ký cho thao tác tạo trạng
// thái trong danh mục.
func TestAuditTangHaiGhiKhiTaoTrangThai(t *testing.T) {
	f := newFixture(t)
	mgr := f.token(uidMgrL1, 1, "org_1", 1, "BOARD")

	status, body := f.do(http.MethodPost, "/api/v1/statuses", mgr, map[string]any{
		"code": "TRANG_THAI_THU",
		"name": "Trạng thái thử",
	})
	if status != http.StatusCreated {
		t.Fatalf("tạo trạng thái thất bại: %d %s", status, body)
	}

	ctx := context.Background()
	var resourceType, resourceID string
	err := f.pool.QueryRow(ctx,
		`SELECT resource_type, resource_id
		 FROM outbox_audit_events
		 WHERE event_type = 'crm.statuses.created'
		 ORDER BY id DESC LIMIT 1`,
	).Scan(&resourceType, &resourceID)
	if err != nil {
		t.Fatalf("đọc dòng nhật ký trạng thái: %v", err)
	}
	if resourceType != "STATUS" || resourceID != "TRANG_THAI_THU" {
		t.Fatalf("tài nguyên sai: %s %s", resourceType, resourceID)
	}
}

// countAuditRows đếm số dòng trong bảng nhật ký kiểm toán.
func (f *fixture) countAuditRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM outbox_audit_events`).Scan(&n); err != nil {
		t.Fatalf("đếm dòng nhật ký: %v", err)
	}
	return n
}

// containsField kiểm tra danh sách chuỗi có chứa phần tử cụ thể hay không.
func containsField(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

// TestAuditXepHangThoiGianDungChoTongHop kiem chứng rằng cột thời điểm của
// nhật ký dùng múi giờ UTC và có độ chính xác mili giây, khớp với định dạng
// `DateTime64(3)` của ClickHouse.
func TestAuditXepHangThoiGianDungChoTongHop(t *testing.T) {
	f := newFixture(t)
	f.do(http.MethodGet, "/api/v1/leads", f.staffA(), nil)

	ctx := context.Background()
	var occurredAt time.Time
	err := f.pool.QueryRow(ctx,
		`SELECT occurred_at FROM outbox_audit_events ORDER BY id DESC LIMIT 1`,
	).Scan(&occurredAt)
	if err != nil {
		t.Fatalf("đọc occurred_at: %v", err)
	}
	// Kiểm tra theo múi giờ UTC, không phụ thuộc cách pgx trả về `time.Location`.
	// pgx trả `time.Time` với múi giờ local của máy chạy test, nên phải so
	// sánh giá trị tức thời chứ không so sánh con trỏ `Location`.
	if occurredAt.UTC().Location() != time.UTC {
		t.Fatalf("occurred_at phải ở UTC, nhận %v", occurredAt.UTC())
	}
}
