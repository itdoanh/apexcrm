package domain

// Mã bộ phận chuẩn, lưu ở cột department_function.
const (
	DepartmentExecutive   = "EXECUTIVE"
	DepartmentSales       = "SALES"
	DepartmentMarketing   = "MARKETING"
	DepartmentHR          = "HR"
	DepartmentOperations  = "OPERATIONS"
	DepartmentAdminOffice = "ADMIN_OFFICE"
)

// IsValidDepartment cho biết mã bộ phận có nằm trong danh mục chuẩn hay không.
func IsValidDepartment(dept string) bool {
	switch dept {
	case DepartmentExecutive, DepartmentSales, DepartmentMarketing,
		DepartmentHR, DepartmentOperations, DepartmentAdminOffice:
		return true
	}
	return false
}
