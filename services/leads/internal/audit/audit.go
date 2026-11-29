// Package audit hiện thực tầng ghi nhận ký kiểm toán của `yeucau.md` §4.
//
// Kiến trúc hai tầng bất biến:
//
//   - Tầng 1 (Telemetry): middleware `Telemetry` ghi lại mọi yêu cầu HTTP gồm
//     phương thức, đường dẫn, mã trạng thái, người gọi, IP, user agent, độ trễ
//     và cờ rủi ro 401/403/429.
//   - Tầng 2 (Domain mutation): hàm `Emit` ghi một dòng vào bảng
//     `outbox_audit_events` TRONG CÙNG transaction với nghiệp vụ, kèm
//     `before_state`, `after_state` và `changed_fields`.
//
// Cả hai tầng đều đi qua cùng một topic Kafka `crm.audit.events`, nên consumer
// Rust (`apex-audit-rs`) chỉ cần hiểu một định dạng.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/ids"
)

// Topic là topic Kafka chứa toàn bộ sự kiện kiểm toán.
//
// `docs/06` phân hệ 8 quy định đúng một topic duy nhất, phân biệt sự kiện bằng
// trường `event_type` trong phong bì.
const Topic = "crm.audit.events"

// EventTypes của tầng 1 (telemetry truy cập).
const (
	// EventHTTPRequest là sự kiện cho mọi yêu cầu HTTP.
	EventHTTPRequest = "API_REQUEST"
)

// Writer ghi một sự kiện kiểm toán vào outbox.
//
// Cổng này phải được hiện thực bởi tầng repository, và phải được gọi bên trong
// transaction của nghiệp vụ.
type Writer interface {
	// InsertAuditEvent ghi một dòng vào outbox_audit_events.
	InsertAuditEvent(ctx context.Context, ev domain.AuditEvent) error
}

// Emit ghi một sự kiện kiểm toán tầng 2 vào outbox.
//
// Phải gọi bên trong transaction của nghiệp vụ. Nếu ghi sau khi commit thì có
// thể xảy ra trường hợp nghiệp vụ thành công nhưng mất dấu vết, vi phạm
// nguyên tắc Zero-Omission của `yeucau.md` §4.
func Emit(ctx context.Context, w Writer, ev domain.AuditEvent) error {
	if ev.EventType == "" {
		return fmt.Errorf("sự kiện nhật ký thiếu event_type")
	}
	if ev.OccurredAt.IsZero() {
		return fmt.Errorf("sự kiện nhật ký thiếu occurred_at")
	}
	if ev.EventID == "" {
		// Mã sự kiện sinh bằng UUIDv7 để sắp xếp theo thời gian, giống các sự
		// kiện nghiệp vụ khác của hệ thống.
		id, err := ids.NewV7(ev.OccurredAt)
		if err != nil {
			return fmt.Errorf("sinh mã sự kiện nhật ký: %w", err)
		}
		ev.EventID = id
	}
	if ev.ActorType == "" {
		ev.ActorType = domain.ActorTypeSystem
	}
	if err := w.InsertAuditEvent(ctx, ev); err != nil {
		return fmt.Errorf("ghi sự kiện nhật ký: %w", err)
	}
	return nil
}

// StateDiff tính danh sách trường khác nhau giữa hai trạng thái.
//
// Danh sách này là cột `changed_fields` của nhật ký, dùng để dựng So sánh
// Trước/Sau (Visual JSON Diff) mà `yeucau.md` §4 tầng 2 yêu cầu.
//
// Chỉ so sánh các trường có trong `after`: trường chỉ có ở `before` được coi là
// đã bị xoá nên vẫn phải nằm trong danh sách thay đổi.
func StateDiff(before, after map[string]any) []string {
	seen := make(map[string]struct{}, len(before)+len(after))
	fields := make([]string, 0, len(after))
	for key := range before {
		seen[key] = struct{}{}
	}
	for key, giaTriMoi := range after {
		seen[key] = struct{}{}
		giaTriCu, co := before[key]
		if !co || !equalJSON(giaTriCu, giaTriMoi) {
			fields = append(fields, key)
		}
	}
	for key := range before {
		if _, conTai := after[key]; !conTai {
			fields = append(fields, key)
		}
	}
	// Sắp xếp để danh sách ổn định giữa các lần ghi, tránh diff lung tung.
	sortStrings(fields)
	return fields
}

// equalJSON so sánh hai giá trị bằng cách so sánh dạng JSON. Cách này xử lý
// đúng trường hợp một bên là số 1 (float64) và bên kia là "1" (string) là khác
// nhau, đồng thời không cần phải ép kiểu thủ công từng trường.
func equalJSON(a, b any) bool {
	ja, err := json.Marshal(a)
	if err != nil {
		return false
	}
	jb, err := json.Marshal(b)
	if err != nil {
		return false
	}
	return string(ja) == string(jb)
}

// sortStrings sắp xếp chuỗi tăng dần.
func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// Now trả thời điểm hiện tại theo UTC. Tách thành hàm để test có thể kiểm tra
// logic diff mà không phụ thuộc đồng hồ thật.
func Now() time.Time {
	return time.Now().UTC()
}
