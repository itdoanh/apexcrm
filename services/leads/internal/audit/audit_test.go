package audit

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// đường dẫn tới fixture hợp đồng dữ liệu dùng chung với crate Rust
// `apex-audit-rs` (xem `crates/apex-audit-rs/tests/audit_pipeline.rs`).
//
// Một fixture chung bắt buộc vì định dạng phong bì sự kiện là hợp đồng giữa
// hai ngôn ngữ: nếu một bên đổi kiểu mà bên kia không đổi thì nhật ký tầng 2
// sẽ bị bỏ qua trong im lặng, vi phạm nguyên tắc Zero-Omission.
const duongDanFixture = "testdata/event_contract.json"

// TestPhongBiKiemToanKhopFixture chứng minh cấu trúc phong bì do Go sinh ra
// khớp với fixture mà crate Rust đọc.
//
// Fixture chứa đủ cả hai tầng: trạng thái trước/sau dạng JSON **object**
// (không phải chuỗi), và danh sách `changed_fields`.
func TestPhongBiKiemToanKhopFixture(t *testing.T) {
	raw, err := os.ReadFile(duongDanFixture)
	if err != nil {
		t.Fatalf("đọc fixture hợp đồng: %v", err)
	}

	var fixture map[string]any
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("fixture không phải JSON hợp lệ: %v", err)
	}

	occurredAt, err := time.Parse(time.RFC3339, "2026-11-30T01:00:00Z")
	if err != nil {
		t.Fatalf("thời điểm kiểm thử không hợp lệ: %v", err)
	}

	ev := domain.AuditEvent{
		EventID:      "0192f0c1-1111-7222-8333-444455556666",
		EventType:    "crm.leads.status_changed",
		OccurredAt:   occurredAt,
		TreeID:       42,
		ActorType:    domain.ActorTypeBusinessUser,
		ActorID:      "11111111-1111-4111-8111-111111111111",
		ActorEmail:   "sale@example.vn",
		ActorOrgPath: "t1.d2.b3.p4.g5",
		Action:       "DOI_TRANG_THAI",
		ResourceType: domain.ResourceTypeLead,
		ResourceID:   "33333333-3333-4333-8333-333333333333",
		BeforeState: map[string]any{
			"status":         "MOI_TIEP_NHAN",
			"status_version": float64(1),
		},
		AfterState: map[string]any{
			"status":         "DANG_LIEN_HE",
			"status_version": float64(2),
		},
		ChangedFields: []string{"status", "status_version"},
	}

	body, err := ev.Payload()
	if err != nil {
		t.Fatalf("mã hóa phong bì: %v", err)
	}
	var thucTe map[string]any
	if err := json.Unmarshal(body, &thucTe); err != nil {
		t.Fatalf("phong bì không phải JSON hợp lệ: %v", err)
	}

	for key, want := range fixture {
		got, co := thucTe[key]
		if !co {
			t.Errorf("phong bì thiếu trường %q", key)
			continue
		}
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		if string(gotJSON) != string(wantJSON) {
			t.Errorf("trường %q lệch: phong bì %s, fixture %s", key, gotJSON, wantJSON)
		}
	}
}

// TestPhongBiBoTruongRong chứng minh trường rỗng được bỏ khỏi JSON.
//
// Consumer Rust giải mã bằng `serde(default)`, nên vắng trường cũng được. Nhưng
// nếu trường rỗng lại được ghi thành chuỗi rỗng, consumer sẽ phải phân biệt
// "không có" với "có giá trị rỗng", làm hỏng ngữ nghĩa của cột `before_json`
// và `after_json` trong ClickHouse.
func TestPhongBiBoTruongRong(t *testing.T) {
	ev := domain.AuditEvent{
		EventID:      "0192f0c1-1111-7222-8333-444455556666",
		EventType:    "API_REQUEST",
		OccurredAt:   time.Now().UTC(),
		ActorType:    domain.ActorTypeSystem,
		Action:       "TRUY_CAP_API",
		ResourceType: domain.ResourceTypeAPI,
	}
	body, err := ev.Payload()
	if err != nil {
		t.Fatalf("mã hóa phong bì: %v", err)
	}
	var thucTe map[string]any
	if err := json.Unmarshal(body, &thucTe); err != nil {
		t.Fatalf("phong bì không phải JSON hợp lệ: %v", err)
	}
	for _, key := range []string{"before_state", "after_state", "changed_fields", "actor_id", "device_id"} {
		if _, co := thucTe[key]; co {
			t.Errorf("trường rỗng %q không được có trong JSON", key)
		}
	}
}
