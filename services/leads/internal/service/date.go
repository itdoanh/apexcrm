package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// parseDate chuyển chuỗi ngày YYYY-MM-DD thành time.Time.
//
// Ngày được hiểu là giờ bắt đầu của ngày theo UTC. Dùng UTC cho mọi mốc ngày
// để việc lọc theo ngày không phụ thuộc múi giờ của máy chủ.
func parseDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("ngày không được để trống: %w", domain.ErrInvalidInput)
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("ngày phải có định dạng YYYY-MM-DD: %w", domain.ErrInvalidInput)
	}
	return t.UTC(), nil
}

// parseDateRange chuyểp cặp chuỗi ngày thành hai mốc thời gian.
//
// Chuỗi rỗng nghĩa là không lọc theo mốc đó, trả về nil.
//
// Với mốc kết thúc, trả về đầu ngày kế tiếp để câu truy vấn dùng `<` không
// bỏ sót bản ghi đúng trong ngày đó.
func parseDateRange(from, to string) (*time.Time, *time.Time, error) {
	var fromDate, toDate *time.Time

	if raw := strings.TrimSpace(from); raw != "" {
		t, err := parseDate(raw)
		if err != nil {
			return nil, nil, err
		}
		fromDate = &t
	}
	if raw := strings.TrimSpace(to); raw != "" {
		t, err := parseDate(raw)
		if err != nil {
			return nil, nil, err
		}
		// Cuộn tới đầu ngày kế tiếp để bao gồm trọn ngày cuối.
		next := t.AddDate(0, 0, 1)
		toDate = &next
	}
	if fromDate != nil && toDate != nil && fromDate.After(*toDate) {
		return nil, nil, fmt.Errorf("mốc bắt đầu phải trước mốc kết thúc: %w", domain.ErrInvalidInput)
	}
	return fromDate, toDate, nil
}
