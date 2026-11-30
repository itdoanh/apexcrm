package domain

import "testing"

// TestCapabilityFor_HRKhongCoQuyenNghiepVu kiểm tra HR không có quyền Data,
// Kho số và Khách hàng, đúng theo docs/07 §3.2.
func TestCapabilityFor_HRKhongCoQuyenNghiepVu(t *testing.T) {
	caps := CapabilityFor(4, DepartmentHR)

	khongDuocCo := []string{
		CapabilityLeadReadOwn,
		CapabilityLeadReadBranch,
		CapabilityLeadReadAll,
		CapabilityLeadCreate,
		CapabilityLeadAssign,
		CapabilityPoolClaim,
		CapabilityPoolReturn,
		CapabilityPoolScopeConfigure,
		CapabilityDistributionConfigure,
	}
	for _, c := range khongDuocCo {
		if caps[c] {
			t.Errorf("HR không được có quyền %q", c)
		}
	}

	phaiCo := []string{
		CapabilityHRManage,
		CapabilitySLAConfigure,
		CapabilityAuditInspect,
		CapabilityOrgTreeManage,
		CapabilityNotificationPolicyConfigure,
	}
	for _, c := range phaiCo {
		if !caps[c] {
			t.Errorf("HR phải có quyền %q", c)
		}
	}
}

// TestCapabilityFor_NhanVienChiCoPhanCuaMinh kiểm tra nhân viên nghiệp vụ
// không có quyền cấp quản lý.
func TestCapabilityFor_NhanVienChiCoPhanCuaMinh(t *testing.T) {
	caps := CapabilityFor(6, DepartmentSales)

	if !caps[CapabilityLeadReadOwn] {
		t.Error("nhân viên phải xem được lead của chính mình")
	}
	if !caps[CapabilityPoolClaim] {
		t.Error("nhân viên phải nhận được số từ kho")
	}
	khongDuocCo := []string{
		CapabilityLeadReadBranch,
		CapabilityLeadReadAll,
		CapabilityLeadCreate,
		CapabilityLeadAssign,
		CapabilityDistributionConfigure,
		CapabilityPoolScopeConfigure,
		CapabilityNotificationBroadcast,
		CapabilityAuditInspect,
		CapabilityHRManage,
		CapabilitySLAConfigure,
		CapabilityOrgTreeManage,
	}
	for _, c := range khongDuocCo {
		if caps[c] {
			t.Errorf("nhân viên không được có quyền %q", c)
		}
	}
}

// TestCapabilityFor_CapQuanLyCoQuyenNhanh kiểm tra cấp quản lý có quyền trong nhánh.
func TestCapabilityFor_CapQuanLyCoQuyenNhanh(t *testing.T) {
	caps := CapabilityFor(4, DepartmentSales)

	phaiCo := []string{
		CapabilityLeadReadOwn,
		CapabilityLeadReadBranch,
		CapabilityLeadCreate,
		CapabilityLeadAssign,
		CapabilityDistributionConfigure,
		CapabilityPoolScopeConfigure,
		CapabilityNotificationBroadcast,
		CapabilityNotificationPolicyManageSubordinates,
	}
	for _, c := range phaiCo {
		if !caps[c] {
			t.Errorf("cấp quản lý phải có quyền %q", c)
		}
	}
	if caps[CapabilityLeadReadAll] {
		t.Error("cấp 4 không được xem toàn bộ cây")
	}
	if caps[CapabilityHRManage] {
		t.Error("quản lý bộ phận Sales không được quản lý nhân sự")
	}
}

// TestCapabilityFor_CEOXemToanBoCay kiểm tra CEO có quyền xem toàn bộ cây.
func TestCapabilityFor_CEOXemToanBoCay(t *testing.T) {
	caps := CapabilityFor(1, DepartmentExecutive)

	phaiCo := []string{
		CapabilityLeadReadAll,
		CapabilityLeadReadBranch,
		CapabilityDistributionConfigure,
		CapabilitySLAConfigure,
		CapabilityAuditInspect,
		CapabilityOrgTreeManage,
	}
	for _, c := range phaiCo {
		if !caps[c] {
			t.Errorf("CEO phải có quyền %q", c)
		}
	}
}

// TestCapabilityFor_TraVeDayDuKhoa kiểm tra manifest luôn trả về đủ khoá
// quyền để frontend không phải đoán quyền không có.
func TestCapabilityFor_TraVeDayDuKhoa(t *testing.T) {
	caps := CapabilityFor(6, DepartmentSales)
	for _, c := range allCapabilities {
		if _, ok := caps[c]; !ok {
			t.Errorf("manifest thiếu khoá quyền %q", c)
		}
	}
}

// TestNavigationFor_ChiHienMenuCoQuyen kiểm tra menu chỉ hiện mục có quyền.
func TestNavigationFor_ChiHienMenuCoQuyen(t *testing.T) {
	caps := CapabilityFor(6, DepartmentSales)
	items := NavigationFor(caps, PortalCRM)

	for _, item := range items {
		switch item.Key {
		case "crm.leads.mine":
			if !caps[CapabilityLeadReadOwn] {
				t.Error("mục Data của tôi hiện dù không có quyền")
			}
		case "crm.leads.branch", "crm.distribution":
			t.Errorf("mục %q không được hiện với nhân viên không có quyền quản lý", item.Key)
		}
	}

	// Nhân viên phải thấy được mục Data của tôi và Kho số.
	var coDataCuaToi, coKhoSo bool
	for _, item := range items {
		if item.Key == "crm.leads.mine" {
			coDataCuaToi = true
		}
		if item.Key == "crm.pool" {
			coKhoSo = true
		}
	}
	if !coDataCuaToi {
		t.Error("nhân viên phải thấy mục Data của tôi")
	}
	if !coKhoSo {
		t.Error("nhân viên phải thấy mục Kho số")
	}
}

// TestNavigationFor_KhongDungRoute cho phép kiểm tra key menu không trùng nhau.
func TestNavigationFor_KhongDungRoute(t *testing.T) {
	for _, portal := range []string{PortalCRM, PortalAdmin} {
		caps := CapabilityFor(1, DepartmentExecutive)
		items := NavigationFor(caps, portal)
		seen := make(map[string]bool, len(items))
		for _, item := range items {
			if seen[item.Key] {
				t.Errorf("cổng %s có key menu trùng: %s", portal, item.Key)
			}
			seen[item.Key] = true
			if item.Label == "" || item.Href == "" || item.Icon == "" {
				t.Errorf("mục menu %s thiếu trường bắt buộc", item.Key)
			}
		}
	}
}

// TestPortalFor_CheDoPhanTachCong kiểm tra tách hai cổng đăng nhập.
func TestPortalFor_CheDoPhanTachCong(t *testing.T) {
	truongHop := []struct {
		level int
		dept  string
		want  string
	}{
		{1, DepartmentExecutive, PortalAdmin},
		{4, DepartmentHR, PortalAdmin},
		{2, DepartmentExecutive, PortalCRM},
		{4, DepartmentSales, PortalCRM},
		{6, DepartmentSales, PortalCRM},
		{6, DepartmentOperations, PortalCRM},
	}
	for _, tc := range truongHop {
		got := PortalFor(tc.level, tc.dept)
		if got != tc.want {
			t.Errorf("PortalFor(%d, %s) = %s, cần %s", tc.level, tc.dept, got, tc.want)
		}
	}
}

// TestNodeFeatureFlag_BatTatKep kiểm tra cơ chế bật tắt kép.
func TestNodeFeatureFlag_BatTatKep(t *testing.T) {
	truongHop := []struct {
		admin   bool
		manager bool
		want    bool
	}{
		{false, false, false},
		{true, false, false},
		{false, true, false},
		{true, true, true},
	}
	for _, tc := range truongHop {
		f := NodeFeatureFlag{EnabledByAdmin: tc.admin, EnabledByManager: tc.manager}
		if got := f.IsEnabled(); got != tc.want {
			t.Errorf("IsEnabled(admin=%v, manager=%v) = %v, cần %v", tc.admin, tc.manager, got, tc.want)
		}
	}
}

// TestIsValidFeatureKey kiểm tra danh mục khoá cờ tính năng.
func TestIsValidFeatureKey(t *testing.T) {
	for _, key := range FeatureKeys {
		if !IsValidFeatureKey(key) {
			t.Errorf("khoá %q phải hợp lệ", key)
		}
	}
	if IsValidFeatureKey("KHOA_KHONG_TON_TAI") {
		t.Error("khoá không có trong danh mục phải bị từ chối")
	}
}
