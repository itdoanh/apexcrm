// Package clock cung cấp đồng hồ hệ thống cho dịch vụ IAM.
package clock

import "time"

// System trả thời gian hiện tại theo UTC.
type System struct{}

// Now trả thời điểm hiện tại theo UTC.
func (System) Now() time.Time {
	return time.Now().UTC()
}
