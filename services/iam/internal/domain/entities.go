package domain

import "time"

// User là một tài khoản nghiệp vụ.
type User struct {
	ID                 string
	Email              string
	GoogleSub          string
	FullName           string
	EmployeeCode       string
	TreeID             int64
	OrgNodeID          int64
	OrgPath            string
	Level              int
	LevelCode          string
	DepartmentFunction string
	Status             Status
	ActivatedAt        time.Time
	DeactivatedAt      time.Time
	ReactivatedAt      time.Time
}

// Tree là một cây tổ chức độc lập (mỗi CEO là một cây).
type Tree struct {
	ID              int64
	Code            string
	Name            string
	IsBootstrapMode bool
}

// Node là một nút trong cây tổ chức, định danh bằng đường dẫn ltree.
type Node struct {
	ID                 int64
	TreeID             int64
	OrgPath            string
	NodeName           string
	DepartmentFunction string
}

// InviteLink là link mời do cấp quản lý tạo.
type InviteLink struct {
	Token              string
	CreatedByUserID    string
	TargetNodeID       int64
	DepartmentFunction string
	DefaultLevel       int
	MaxUses            *int
	ExpiresAt          time.Time
}

// GoogleProfile là thông tin đã được xác minh từ Google ID token.
// Tầng transport phải xác minh token trước khi gọi service.
type GoogleProfile struct {
	Sub           string
	Email         string
	FullName      string
	EmailVerified bool
}
