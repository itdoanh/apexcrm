package domain

// NodeWithHeadcount là một nút tổ chức kèm số nhân sự đang hoạt động.
//
// Số nhân sự được tính bằng truy vấn con (subtree) nên dùng toán tử `<@` của
// ltree: nhánh cha bao gồm mọi nút con.
type NodeWithHeadcount struct {
	Node
	// Headcount là số nhân sự ACTIVE thuộc nhánh này.
	Headcount int
	// ManagerUserID là mã người quản lý nút. Rỗng khi nút chưa có quản lý.
	ManagerUserID string
	// ManagerFullName là tên người quản lý nút.
	ManagerFullName string
	// ManagerEmployeeCode là mã nhân viên của người quản lý nút.
	ManagerEmployeeCode string
}
