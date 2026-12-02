package httpapi

import (
	"encoding/json"
	"net/http"
	"time"
)

// Danh mục trạng thái động và cơ chế đếm "Không nghe máy" 1/2/3.
//
// Yêu cầu gốc ở `yeucau.md` §3.4.B: hệ thống tự động đánh dấu "Không nghe máy - Lần 1",
// lần tiếp theo tự nhảy "Lần 2", "Lần 3"; đồng thời chống gian lận bằng khoảng cách
// tối thiểu giữa hai lần bấm mà Admin cấu hình.

// seedCounterStatus chèn trực tiếp một trạng thái đếm vào cơ sở dữ liệu.
//
// Chèn trực tiếp thay vì qua API để test đếm không phụ thuộc vào quyền quản trị
// và chạy được với mọi cấp bậc người gọi.
//
// `tree_id` phải khớp với cây của người gọi (xem `seedPlainStatus`).
func (f *fixture) seedCounterStatus(code, name string, maxCounter, minIntervalMinutes int) {
	f.t.Helper()
	_, err := f.pool.Exec(f.t.Context(),
		`INSERT INTO statuses (tree_id, status_code, status_name, status_group, display_order, display_color,
		    is_counter_status, max_counter, min_interval_minutes, is_active, created_by_admin_id)
		 VALUES ($1, $2, $3, 'CONTACT_ATTEMPT', 40, 'danger', TRUE, $4, $5, TRUE, $6::uuid)`,
		testTreeID, code, name, maxCounter, minIntervalMinutes, uidMgrL1)
	if err != nil {
		f.t.Fatalf("chèn trạng thái đếm %s: %v", code, err)
	}
}

// seedPlainStatus chèn một trạng thái thường vào cơ sở dữ liệu.
//
// Danh mục trạng thái là **theo cây** (migration 0015): cùng một mã trạng thái có
// thể mang nghĩa khác nhau giữa các cây, nên mọi truy vấn đều khoá theo cây.
// Vì vậy trạng thái chèn vào phải nằm ở `tree_id = testTreeID`, đúng cây của
// người gọi trong test. Chèn vào cây 0 (mặc định của hệ thống) sẽ khiến mọi
// use case đọc theo cây trả về "không tìm thấy".
func (f *fixture) seedPlainStatus(code, name string) {
	f.t.Helper()
	_, err := f.pool.Exec(f.t.Context(),
		`INSERT INTO statuses (tree_id, status_code, status_name, status_group, display_order, display_color,
		    is_counter_status, max_counter, min_interval_minutes, is_active, created_by_admin_id)
		 VALUES ($1, $2, $3, 'CONTACT_ATTEMPT', 30, 'info', FALSE, NULL, 0, TRUE, $4::uuid)`,
		testTreeID, code, name, uidMgrL1)
	if err != nil {
		f.t.Fatalf("chèn trạng thái %s: %v", code, err)
	}
}

// changeStatus gọi endpoint đổi trạng thái.
func (f *fixture) changeStatus(token, leadID, statusCode string) (int, statusChangeDTO, []byte) {
	f.t.Helper()
	status, data := f.do(http.MethodPut, "/api/v1/leads/"+leadID+"/status", token, map[string]any{
		"status_code": statusCode,
	})
	var dto statusChangeDTO
	if status == http.StatusOK {
		if err := json.Unmarshal(data, &dto); err != nil {
			f.t.Fatalf("giải mã kết quả đổi trạng thái: %v", err)
		}
	}
	return status, dto, data
}

// counterOf đọc bộ đếm và mốc thời gian hiện tại của một lead trong cơ sở dữ liệu.
func (f *fixture) counterOf(leadID string) (int, *time.Time) {
	f.t.Helper()
	var count int
	var last *time.Time
	err := f.pool.QueryRow(f.t.Context(),
		`SELECT no_answer_count, last_counter_at FROM leads WHERE id = $1::uuid`, leadID,
	).Scan(&count, &last)
	if err != nil {
		f.t.Fatalf("đọc bộ đếm của lead %s: %v", leadID, err)
	}
	return count, last
}
