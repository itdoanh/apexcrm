package domain

import (
	"errors"
	"testing"
)

// TestRequireCapability_TuChoiKhiThieuQuyen kiểm tra route yêu cầu quyền mà
// người gọi không có thì bị từ chối.
func TestRequireCapability_TuChoiKhiThieuQuyen(t *testing.T) {
	route := Route{
		Prefix:               "/api/v1/leads",
		RequiredCapabilities: []string{"lead.read.own"},
	}

	err := route.RequireCapability(NewCapabilitySet(nil))
	if !errors.Is(err, ErrCapabilityForbidden) {
		t.Fatalf("thiếu quyền phải trả ErrCapabilityForbidden, có %v", err)
	}

	err = route.RequireCapability(NewCapabilitySet([]string{
		"lead.read.own",
		CapabilityModuleSales,
	}))
	if err != nil {
		t.Fatalf("có quyền thì không được chặn, có %v", err)
	}
}

// TestRequireCapability_KhongYeuCauQuyen kiểm tra route không yêu cầu quyền
// thì mọi người đều gọi được.
func TestRequireCapability_KhongYeuCauQuyen(t *testing.T) {
	route := Route{Prefix: "/api/v1/me"}

	if err := route.RequireCapability(nil); err != nil {
		t.Fatalf("route không yêu cầu quyền phải cho qua, có %v", err)
	}
}

// TestRequireCapability_TatModuleChanRoute kiểm tra module đang tắt thì
// route thuộc module đó bị chặn, kể cả khi quyền hành động vẫn còn.
//
// Đây là điều kiện quan trọng nhất của yêu cầu "tắt phần kinh doanh": lệnh
// tắt phải có hiệu lực trọn vẹn ở tầng edge, không chỉ ẩn menu.
func TestRequireCapability_TatModuleChanRoute(t *testing.T) {
	route := Route{
		Prefix:               "/api/v1/leads",
		RequiredCapabilities: []string{"lead.read.own"},
	}

	// Người dùng còn quyền hành động nhưng module đã bị tắt.
	caps := NewCapabilitySet([]string{
		"lead.read.own",
		CapabilityModuleSales,
	})
	caps[CapabilityModuleSales] = false

	err := route.RequireCapability(caps)
	if !errors.Is(err, ErrCapabilityForbidden) {
		t.Fatalf("module tắt phải chặn route, có %v", err)
	}
}

// TestRequireCapability_ModuleMoChoQua kiểm tra module đang mở thì route
// đi tiếp.
func TestRequireCapability_ModuleMoChoQua(t *testing.T) {
	route := Route{
		Prefix:               "/api/v1/leads",
		RequiredCapabilities: []string{"lead.read.own"},
	}
	caps := NewCapabilitySet([]string{
		"lead.read.own",
		CapabilityModuleSales,
	})

	if err := route.RequireCapability(caps); err != nil {
		t.Fatalf("module mở phải cho qua, có %v", err)
	}
}

// TestModuleOfCapability_KhopBangAnhXa kiểm tra bảng ánh xạ quyền sang
// module phải khớp với danh mục module.
func TestModuleOfCapability_KhopBangAnhXa(t *testing.T) {
	cases := map[string]string{
		"lead.read.own":      CapabilityModuleSales,
		"customer.read":      CapabilityModuleSales,
		"pool.claim":         CapabilityModulePool,
		"marketing.manage":   CapabilityModuleMarketing,
		"sla.rule.configure": CapabilityModuleSLA,
		"audit.inspect":      CapabilityModuleAudit,
	}
	for capability, module := range cases {
		got, ok := ModuleOfCapability(capability)
		if !ok {
			t.Fatalf("quyền %q phải thuộc một module", capability)
		}
		if got != module {
			t.Fatalf("quyền %q thuộc module %q, mong đợi %q", capability, got, module)
		}
	}

	if _, ok := ModuleOfCapability("status.read"); ok {
		t.Fatalf("quyền đọc trạng thái không thuộc module nghiệp vụ nào")
	}
	if module, ok := ModuleOfCapability("policy.manage"); !ok || module != CapabilityModulePolicy {
		t.Fatalf("quyền quản trị quyền phải thuộc module quản trị quyền")
	}
}

// TestBuildRoutes_GiuRequiredCapabilities kiểm tra bảng định tuyến giữ nguyên
// yêu cầu quyền khi dựng route.
func TestBuildRoutes_GiuRequiredCapabilities(t *testing.T) {
	routes := BuildRoutes([]RouteSpec{
		{Prefix: "/api/v1/leads", Service: "leads", RequiredCapabilities: []string{"lead.read.own"}},
	}, map[string]string{"leads": "leads:8082"})

	if len(routes) != 1 {
		t.Fatalf("phải dựng 1 route, có %d", len(routes))
	}
	if len(routes[0].RequiredCapabilities) != 1 {
		t.Fatalf("route phải giữ yêu cầu quyền, có %v", routes[0].RequiredCapabilities)
	}
}

// TestRouteSpecs_MoiRouteNghiepVuCoYeuCauQuyen kiểm tra mọi route nghiệp vụ
// đều có yêu cầu quyền.
//
// Route không có yêu cầu quyền nghĩa là ai cũng gọi được, kể cả khi Admin
// đã tắt module tương ứng. Vì vậy route nghiệp vụ phải có yêu cầu quyền.
func TestRouteSpecs_MoiRouteNghiepVuCoYeuCauQuyen(t *testing.T) {
	for _, spec := range RouteSpecs {
		if spec.Public || spec.RequireAdmin {
			continue
		}
		if isPersonalSessionRoute(spec.Prefix) {
			continue
		}
		if len(spec.RequiredCapabilities) == 0 {
			t.Errorf("route %q phải có yêu cầu quyền", spec.Prefix)
		}
	}
}

// isPersonalSessionRoute cho biết route có phụ thuộc vào chính phiên của
// người gọi hay không.
//
// Các route này phải luôn mở cho mọi người đã đăng nhập: chúng là hồ sơ của
// chính người dùng (thông tin tài khoản, manifest quyền, đăng xuất, tra cứu
// danh bạ nội bộ theo mã nhân viên, cấu hình thời gian lưu đăng nhập của
// chính mình). Tắt chúng sẽ khiến người dùng không đăng xuất được và không
// biết mình còn quyền gì.
func isPersonalSessionRoute(prefix string) bool {
	switch prefix {
	case "/api/v1/me",
		"/api/v1/session/manifest",
		"/api/v1/session/logout",
		"/api/v1/directory/lookup",
		"/api/v1/session-settings":
		return true
	}
	return false
}

// TestRouteSpecs_QuyenYeuCauThuocModuleDangBiet kiểm tra mọi quyền yêu cầu
// trong bảng định tuyến đều là quyền đã biết.
func TestRouteSpecs_QuyenYeuCauThuocModuleDangBiet(t *testing.T) {
	for _, spec := range RouteSpecs {
		for _, capability := range spec.RequiredCapabilities {
			if capability == "" {
				t.Errorf("route %q có mã quyền rỗng", spec.Prefix)
				continue
			}
			if _, ok := ModuleOfCapability(capability); ok {
				continue
			}
			// Quyền không thuộc module nghiệp vụ nào: vẫn phải là mã quyền
			// đã biết để tránh gõ sai.
			if !isKnownNonModuleCapability(capability) {
				t.Errorf("route %q yêu cầu quyền lạ %q", spec.Prefix, capability)
			}
		}
	}
}

// isKnownNonModuleCapability kiểm tra mã quyền thuộc nhóm không thuộc module
// nghiệp vụ nào.
//
// `status.read` là dữ liệu dùng chung toàn hệ thống nên không gắn module.
// Các quyền còn lại đều thuộc module tương ứng.
func isKnownNonModuleCapability(capability string) bool {
	return capability == "status.read"
}
