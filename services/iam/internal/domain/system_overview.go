package domain

import "time"

// Tổng quan hệ thống cho System Admin.
//
// System Admin nằm ngoài cây tổ chức kinh doanh (`yeucau.md` §2.1), nên
// không có `Actor` của tài khoản nghiệp vụ. Các kiểu dữ liệu dưới đây mô tả
// toàn hệ thống từ góc nhìn của System Admin: danh sách công ty (mỗi cây
// tổ chức do một Tổng Giám Đốc làm gốc) và các số đo vận hành.

// TreeOverview là tổng quan một cây tổ chức (một công ty / khối kinh doanh).
type TreeOverview struct {
	// Tree là thông tin cây gốc.
	Tree
	// Headcount là số nhân sự đang hoạt động trong cây.
	Headcount int
	// NodeCount là số nút tổ chức trong cây.
	NodeCount int
	// RootUser là hồ sơ tài khoản Tổng Giám Đốc (nút gốc `t1`).
	RootUser TreeRootUser
}

// TreeRootUser là hồ sơ tài khoản gốc của một cây tổ chức.
//
// Là tài khoản nghiệp vụ ở cấp 1 (`L1`), bộ phận `EXECUTIVE`. Nó khác
// hoàn toàn với System Admin: nằm trong cây tổ chức, có mã nhân viên, ôm
// dữ liệu khách hàng của công ty mình.
type TreeRootUser struct {
	ID           string
	FullName     string
	Email        string
	EmployeeCode string
	// Status là trạng thái hồ sơ: `ACTIVE`, `INACTIVE`, ...
	Status Status
	// Department là bộ phận chức năng (`EXECUTIVE`).
	Department string
	// Level là cấp bậc (1 = Tổng Giám Đốc).
	Level int
	// LevelCode là mã cấp bậc hiển thị (`L1`).
	LevelCode string
	// ActivatedAt là thời điểm hồ sơ được kích hoạt.
	ActivatedAt time.Time
}

// SystemOverviewCounts là các số đo toàn hệ thống.
//
// Dùng cho thẻ KPI trên bảng điều khiển System Admin.
type SystemOverviewCounts struct {
	// TreeCount là số cây tổ chức (số công ty đang vận hành).
	TreeCount int
	// CEOActiveCount là số tài khoản Tổng Giám Đốc đang hoạt động.
	CEOActiveCount int
	// PersonnelCount là số nhân sự đang hoạt động trong toàn hệ thống.
	PersonnelCount int
	// PersonnelInactiveCount là số nhân sự đã nghỉ việc.
	PersonnelInactiveCount int
	// AdminCount là số tài khoản System Admin.
	AdminCount int
	// AdminActiveCount là số tài khoản System Admin còn hoạt động.
	AdminActiveCount int
	// AdminPendingTOTP là số tài khoản System Admin chưa xác nhận 2FA.
	//
	// `yeucau.md` §2.1 bắt buộc 2FA cho mọi tài khoản quản trị hệ thống,
	// nên số này là chỉ số cần theo dõi.
	AdminPendingTOTP int
}
