package repository

import (
	"context"
	"fmt"
	"strconv"

	"github.com/apexfintech/crm/services/leads/internal/platform/clickhouse"
	"github.com/apexfintech/crm/services/leads/internal/service"
)

// cauTruyVanAudit là câu lệnh đọc nhật ký từ ClickHouse.
//
// `FORMAT JSONEachRow` trả mỗi dòng là một JSON object, dễ giải mã ở Go.
//
// Bảng `audit_logs` là append-only: tài khoản ClickHouse dùng ở đây không có
// quyền INSERT/UPDATE/DELETE, nên không có đường nào sửa được nhật ký đã ghi.
const cauTruyVanAudit = `
SELECT
    toString(occurred_at)              AS occurred_at,
    toString(event_id)                AS event_id,
    event_type                        AS event_type,
    tree_id                           AS tree_id,
    actor_type                        AS actor_type,
    toString(actor_id)                AS actor_id,
    actor_email                       AS actor_email,
    actor_org_path                    AS actor_org_path,
    action                            AS action,
    resource_type                     AS resource_type,
    resource_id                       AS resource_id,
    http_method                       AS http_method,
    http_path                         AS http_path,
    http_status                       AS http_status,
    ip_address                        AS ip_address,
    user_agent                        AS user_agent,
    device_id                         AS device_id,
    before_json                       AS before_json,
    after_json                        AS after_json,
    changed_fields                    AS changed_fields,
    risk_flag                         AS risk_flag,
    latency_ms                        AS latency_ms
FROM audit.audit_logs`

// AuditReader đọc nhật ký đã ghi trong ClickHouse.
//
// Cấu hình lấy từ biến môi trường:
//   - `AUDIT_CLICKHOUSE_URL`: địa chỉ ClickHouse.
//   - `AUDIT_CLICKHOUSE_USER` / `AUDIT_CLICKHOUSE_PASSWORD`: tài khoản đọc.
//   - `AUDIT_CLICKHOUSE_DATABASE`: database chứa bảng `audit_logs`.
type AuditReader struct {
	client *clickhouse.Client
}

// NewAuditReader tạo reader nhật ký từ cấu hình ClickHouse.
func NewAuditReader(url, user, password, database string) (*AuditReader, error) {
	client, err := clickhouse.New(url, user, password, database)
	if err != nil {
		return nil, err
	}
	return &AuditReader{client: client}, nil
}

// QueryAudit đọc một trang nhật ký theo bộ lọc cho trước.
func (r *AuditReader) QueryAudit(ctx context.Context, q service.AuditQuery) ([]service.AuditEntry, error) {
	filter, params := service.BuildAuditFilter(q)
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	params["limit"] = strconv.Itoa(limit)

	query := cauTruyVanAudit + filter + " ORDER BY occurred_at DESC LIMIT {limit:UInt32} FORMAT JSONEachRow"

	rows, err := r.client.Query(ctx, query, params)
	if err != nil {
		return nil, fmt.Errorf("truy vấn nhật ký kiểm toán: %w", err)
	}
	out := make([]service.AuditEntry, 0, len(rows))
	for _, row := range rows {
		entry, err := auditEntryFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, nil
}

// CountAudit đếm tổng số dòng khớp bộ lọc, không giới hạn theo Limit.
func (r *AuditReader) CountAudit(ctx context.Context, q service.AuditQuery) (int, error) {
	filter, params := service.BuildAuditFilter(q)
	query := "SELECT count() AS total FROM audit.audit_logs" + filter + " FORMAT JSONEachRow"

	rows, err := r.client.Query(ctx, query, params)
	if err != nil {
		return 0, fmt.Errorf("đếm nhật ký kiểm toán: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	total, err := strconv.Atoi(fmt.Sprintf("%v", rows[0]["total"]))
	if err != nil {
		return 0, fmt.Errorf("đọc tổng số dòng nhật ký: %w", err)
	}
	return total, nil
}

// auditEntryFromRow đổi một dòng JSON của ClickHouse thành AuditEntry.
//
// ClickHouse trả số kiểu JSON: `UInt16` và `UInt32` là số, `Int64` là số.
func auditEntryFromRow(row map[string]any) (service.AuditEntry, error) {
	entry := service.AuditEntry{
		OccurredAt:   textOf(row["occurred_at"]),
		EventID:      textOf(row["event_id"]),
		EventType:    textOf(row["event_type"]),
		ActorType:    textOf(row["actor_type"]),
		ActorID:      textOf(row["actor_id"]),
		ActorEmail:   textOf(row["actor_email"]),
		ActorOrgPath: textOf(row["actor_org_path"]),
		Action:       textOf(row["action"]),
		ResourceType: textOf(row["resource_type"]),
		ResourceID:   textOf(row["resource_id"]),
		HTTPMethod:   textOf(row["http_method"]),
		HTTPPath:     textOf(row["http_path"]),
		IPAddress:    textOf(row["ip_address"]),
		UserAgent:    textOf(row["user_agent"]),
		DeviceID:     textOf(row["device_id"]),
		BeforeJSON:   textOf(row["before_json"]),
		AfterJSON:    textOf(row["after_json"]),
	}
	var err error
	if entry.TreeID, err = int64Of(row["tree_id"]); err != nil {
		return service.AuditEntry{}, err
	}
	if entry.HTTPStatus, err = intOf(row["http_status"]); err != nil {
		return service.AuditEntry{}, err
	}
	if entry.RiskFlag, err = intOf(row["risk_flag"]); err != nil {
		return service.AuditEntry{}, err
	}
	if entry.LatencyMS, err = intOf(row["latency_ms"]); err != nil {
		return service.AuditEntry{}, err
	}
	entry.ChangedFields = stringsOf(row["changed_fields"])
	return entry, nil
}

// int64Of đọc một giá trị số 64 bit từ dòng JSON.
func int64Of(v any) (int64, error) {
	switch n := v.(type) {
	case nil:
		return 0, nil
	case float64:
		return int64(n), nil
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	case string:
		parsed, err := strconv.ParseInt(n, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("giá trị số không hợp lệ %q: %w", n, err)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf("giá trị số không hợp lệ: %v", v)
	}
}

// textOf đọc một giá trị chuỗi từ dòng JSON.
func textOf(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

// intOf đọc một giá trị số từ dòng JSON.
func intOf(v any) (int, error) {
	switch n := v.(type) {
	case nil:
		return 0, nil
	case float64:
		return int(n), nil
	case int64:
		return int(n), nil
	case int:
		return n, nil
	case string:
		parsed, err := strconv.Atoi(n)
		if err != nil {
			return 0, fmt.Errorf("giá trị số không hợp lệ %q: %w", n, err)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf("giá trị số không hợp lệ: %v", v)
	}
}

// stringsOf đọc một mảng chuỗi từ dòng JSON.
func stringsOf(v any) []string {
	switch arr := v.(type) {
	case nil:
		return nil
	case []any:
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			out = append(out, textOf(item))
		}
		return out
	case []string:
		return arr
	default:
		return nil
	}
}
