package domain

// Actor là người thực hiện thao tác, đã được xác thực bởi tầng transport.
//
// Actor được rút ra từ hồ sơ `User` đang hoạt động. Tầng service chỉ dùng
// Actor để quyết định phạm vi dữ liệu được phép đọc, không dùng để quyết
// định người dùng có "được phép" hay không — việc đó do từng use case kiểm
// tra riêng theo nghiệp vụ.
type Actor struct {
	// UserID là mã người dùng.
	UserID string
	// TreeID là cây tổ chức sở hữu dữ liệu.
	TreeID int64
	// OrgPath là vị trí của người dùng trong cây, dạng ltree.
	OrgPath string
	// OrgNodeID là nút tổ chức của người dùng.
	OrgNodeID int64
	// Level là cấp bậc 1..6.
	Level int
	// DepartmentFunction là bộ phận.
	DepartmentFunction string
}

// ActorFromUser rút actor từ hồ sơ người dùng đang hoạt động.
func ActorFromUser(u User) Actor {
	return Actor{
		UserID:             u.ID,
		TreeID:             u.TreeID,
		OrgPath:            u.OrgPath,
		OrgNodeID:          u.OrgNodeID,
		Level:              u.Level,
		DepartmentFunction: u.DepartmentFunction,
	}
}

// Authorize kiểm tra actor có dùng được không: phải có mã người dùng, thuộc
// một cây và có cấp bậc hợp lệ.
func (a Actor) Authorize() error {
	if a.UserID == "" {
		return ErrForbidden
	}
	if a.TreeID <= 0 {
		return ErrForbidden
	}
	if !IsValidLevel(a.Level) {
		return ErrForbidden
	}
	return nil
}

// IsHR cho biết actor thuộc bộ phận nhân sự.
func (a Actor) IsHR() bool {
	return a.DepartmentFunction == DepartmentHR
}

// IsCEO cho biết actor là CEO (cấp bậc 1).
func (a Actor) IsCEO() bool {
	return a.Level == MinLevel
}

// CanManageOrgTree cho biết actor có quyền xem cây tổ chức và danh sách
// nhân sự hay không.
//
// Cấp quản lý (L1..L4) xem được cây tổ chức trong nhánh của mình. HR quản
// lý toàn bộ nhân sự nên thấy toàn cây. Nhân viên cấp 6 không có quyền quản
// lý cây.
func (a Actor) CanManageOrgTree() bool {
	if a.IsHR() {
		return true
	}
	return CanManage(a.Level)
}

// CanSeeWholeTree cho biết actor được xem toàn bộ cây hay chỉ nhánh của mình.
//
// CEO và HR xem toàn bộ cây. Cấp quản lý khác chỉ xem nhánh của mình.
func (a Actor) CanSeeWholeTree() bool {
	if a.IsHR() {
		return true
	}
	return a.Level == MinLevel
}

// CanManageHRLifecycle cho biết cấp bậc và bộ phận có quyền quản lý vòng
// đời nhân sự hay không: kích hoạt hồ sơ bước 2, cho nghỉ việc, điều chuyển.
//
// HR quản lý toàn bộ vòng đời nhân sự trong cây. CEO được can thiệp khi bộ
// phận Nhân sự vắng mặt (`yeucau.md` §2.4.B.1 "Quyền can thiệp").
func CanManageHRLifecycle(level int, dept string) bool {
	return dept == DepartmentHR || level == MinLevel
}

// CanManageHRLifecycle cho biết actor có quyền quản lý vòng đời nhân sự
// hay không: kích hoạt hồ sơ bước 2, cho nghỉ việc, điều chuyển.
func (a Actor) CanManageHRLifecycle() bool {
	return CanManageHRLifecycle(a.Level, a.DepartmentFunction)
}

// CanManagePolicy cho biết actor có quyền quản trị ma trận quyền hay không.
//
// Quyền này cho phép bật tắt chức năng ở ba phạm vi: toàn cây, theo nút
// tổ chức và theo tài khoản.
//
// CEO và HR quản trị toàn bộ cây. Cấp quản lý khác (L2..L4) cũng được quản
// trị trong nhánh của mình, nhưng KHÔNG được đổi quyền toàn cây.
func (a Actor) CanManagePolicy() bool {
	if a.IsHR() {
		return true
	}
	return CanManage(a.Level)
}
