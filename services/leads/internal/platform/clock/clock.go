// Package clock cung cấp đồng hồ hệ thống. Tầng nghiệp vụ nhận Clock qua interface để kiểm thử.
package clock

import "time"

// System là đồng hồ dùng thời gian thực của máy.
type System struct{}

// Now trả thời điểm hiện tại.
func (System) Now() time.Time {
	return time.Now()
}
