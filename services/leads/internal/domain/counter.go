package domain

import (
	"fmt"
	"time"
)

// Lỗi nghiệp vụ của cơ chế đếm "Không nghe máy".
var (
	// ErrCounterTooFast nghĩa là người dùng bấm trạng thái đếm quá sớm so với
	// khoảng cách tối thiểu mà Admin cấu hình. Đây là cơ chế chống gian lận.
	ErrCounterTooFast = fmt.Errorf("bấm quá nhanh so với khoảng cách tối thiểu được cấu hình: %w", ErrConflict)
	// ErrCounterExhausted nghĩa là đã đạt trần số lần đếm của trạng thái.
	ErrCounterExhausted = fmt.Errorf("đã đạt trần số lần của trạng thái đếm: %w", ErrConflict)
)

// CounterState là trạng thái bộ đếm của một lead trong chu kỳ sở hữu hiện tại.
//
// `yeucau.md` §3.4.B yêu cầu: "Bộ đếm `no_answer_count` được theo dõi theo từng
// chu kỳ sở hữu của từng sale". Vì vậy khi lead đổi chủ sở hữu thì bộ đếm bắt đầu
// lại từ 0, chứ không cộng dồn qua các chủ sở hữu khác nhau.
type CounterState struct {
	// Count là bậc đếm hiện tại trong chu kỳ sở hữu.
	Count int
	// LastCounterAt là mốc thời gian bấm trạng thái đếm gần nhất. Nil nghĩa là
	// chưa bấm trạng thái đếm lần nào trong chu kỳ này.
	LastCounterAt *time.Time
}

// NextCounterStep tính bậc đếm tiếp theo khi người dùng bấm trạng thái đếm.
//
// Trả lỗi khi:
// - Người dùng bấm quá sớm so với `min_interval_minutes` (chống gian lận).
// - Đã đạt trần `max_counter`.
//
// `now` là thời điểm bấm. `lastCounterAt` là mốc bấm gần nhất trong chu kỳ sở hữu
// hiện tại, có thể nil.
func NextCounterStep(status Status, state CounterState, now time.Time) (int, error) {
	if !status.IsCounterStatus {
		return 0, fmt.Errorf("trạng thái %s không phải trạng thái đếm: %w", status.Code, ErrInvalidInput)
	}
	trần := CounterStatusMaxCounterMặcĐịnh
	if status.MaxCounter != nil {
		trần = *status.MaxCounter
	}
	if state.Count >= trần {
		return 0, fmt.Errorf("%w: tối đa %d lần", ErrCounterExhausted, trần)
	}
	// Chống gian lận: hai lần bấm phải cách nhau ít nhất khoảng cách Admin cấu hình.
	// Nếu không có khoảng cách tối thiểu thì không kiểm tra.
	if status.MinIntervalMinutes > 0 && state.LastCounterAt != nil {
		gioi_han := state.LastCounterAt.Add(time.Duration(status.MinIntervalMinutes) * time.Minute)
		if now.Before(gioi_han) {
			con_lai := gioi_han.Sub(now).Round(time.Second)
			return 0, fmt.Errorf("%w: cần chờ thêm %s", ErrCounterTooFast, con_lai)
		}
	}
	return state.Count + 1, nil
}
