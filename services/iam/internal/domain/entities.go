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
	// TokenVersion là số thứ tự phiên của người dùng.
	//
	// Mỗi lần người dùng rời khỏi trạng thái ACTIVE thì số này tăng 1. Access
	// token mang claim `token_version` tại thời điểm cấp; Gateway/BFF so sánh
	// claim đó với giá trị đang hiệu lực trong Valkey để thu hồi phiên tức thì
	// khi nhân sự nghỉ việc (`yeucau.md` §5.4).
	TokenVersion int64
	// PasswordHash là chuỗi PHC argon2id của mật khẩu tài khoản.
	//
	// Rỗng nghĩa là tài khoản chưa đặt mật khẩu: chỉ đăng nhập được bằng
	// Google. Sau khi hồ sơ được phê duyệt, hệ thống gửi link đặt mật khẩu,
	// người dùng đặt mật khẩu thì trường này được điền và từ đó đăng nhập
	// được bằng cả hai cách.
	//
	// Không bao giờ trả chuỗi này ra ngoài tầng service.
	PasswordHash string
	// PasswordSetAt là thời điểm mật khẩu được đặt lần cuối.
	PasswordSetAt time.Time
	// GoogleBound là true khi hồ sơ đã gắn Google ID.
	//
	// Hồ sơ tạo trước (không có Google ID) chỉ đăng nhập được bằng mật khẩu
	// cho tới khi lần đăng nhập Google đầu tiên tự liên kết.
	GoogleBound bool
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
