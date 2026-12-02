package domain

import "testing"

// TestResolveEffectiveCapability_TaiKhoanThangTatVaNut kiểm tra tầng tài
// khoản thắng tầng nút.
//
// Yêu cầu người dùng: "những acc được chọn sẽ không thấy phần đó nữa". Nghĩa
// là quyết định ở tầng tài khoản phải thắng quyết định ở tầng nút.
func TestResolveEffectiveCapability_TaiKhoanThangTatVaNut(t *testing.T) {
	effective := ResolveEffectiveCapability(CapabilityInput{
		Level: 3,
		NodeGrants: []NodeCapabilityGrant{
			{Capability: CapabilityLeadReadBranch, Effect: CapabilityEffectGrant},
		},
		UserGrants: []NodeCapabilityGrant{
			{Capability: CapabilityLeadReadBranch, Effect: CapabilityEffectDeny},
		},
	})

	if effective.Can(CapabilityLeadReadBranch) {
		t.Fatalf("tầng tài khoản DENY phải thắng tầng nút GRANT")
	}
	if effective.Sources[CapabilityLeadReadBranch] != "user" {
		t.Fatalf("nguồn quyết định phải là \"user\", có %q", effective.Sources[CapabilityLeadReadBranch])
	}
}

// TestResolveEffectiveCapability_NutGanDayHonNutCha kiểm tra nút gần người
// dùng hơn thắng.
//
// Đường đi truyền vào phải sắp xếp từ gốc xuống: bản ghi gần hơn nằm sau.
func TestResolveEffectiveCapability_NutGanDayHonNutCha(t *testing.T) {
	effective := ResolveEffectiveCapability(CapabilityInput{
		Level: 3,
		NodeGrants: []NodeCapabilityGrant{
			{Capability: CapabilityPoolClaim, Effect: CapabilityEffectGrant},
			{Capability: CapabilityPoolClaim, Effect: CapabilityEffectDeny},
		},
	})

	if effective.Can(CapabilityPoolClaim) {
		t.Fatalf("bản ghi của nút gần hơn (DENY) phải thắng")
	}
}

// TestResolveEffectiveCapability_TatModuleDongTatQuyenHanhDong kiểm tra tắt
// module thì mọi quyền hành động thuộc module đó bị tắt theo.
//
// Yêu cầu người dùng: "có thể tắt phần kinh doanh thì cả cấp đó hoặc cả cây
// hoặc những cấp được chọn hoặc những acc được chọn sẽ không thấy phần đó
// nữa".
func TestResolveEffectiveCapability_TatModuleDongTatQuyenHanhDong(t *testing.T) {
	effective := ResolveEffectiveCapability(CapabilityInput{
		Level: 1,
		TreeGrants: []NodeCapabilityGrant{
			{Capability: CapabilityModuleSales, Effect: CapabilityEffectDeny},
		},
	})

	if effective.CanModule(CapabilityModuleSales) {
		t.Fatalf("module kinh doanh phải đang tắt")
	}
	if effective.Can(CapabilityLeadReadAll) {
		t.Fatalf("quyền xem toàn bộ lead phải bị tắt theo khi module kinh doanh tắt")
	}
	if effective.Can(CapabilityCustomerRead) {
		t.Fatalf("quyền xem khách hàng phải bị tắt theo khi module kinh doanh tắt")
	}
	// Module khác không bị ảnh hưởng.
	if !effective.Can(CapabilityAuditInspect) {
		t.Fatalf("module khác không được bị ảnh hưởng")
	}
	if !effective.CanModule(CapabilityModuleAudit) {
		t.Fatalf("module nhật ký kiểm toán phải vẫn mở")
	}
}

// TestResolveEffectiveCapability_TatModuleTaiKhoanDongTatCaTầng kiểm tra tắt
// module ở tầng tài khoản cũng đóng luôn quyền hành động được cấp ở tầng
// khác.
func TestResolveEffectiveCapability_TatModuleTaiKhoanDongTatCaTầng(t *testing.T) {
	effective := ResolveEffectiveCapability(CapabilityInput{
		Level: 1,
		TreeGrants: []NodeCapabilityGrant{
			{Capability: CapabilityLeadReadAll, Effect: CapabilityEffectGrant},
		},
		UserGrants: []NodeCapabilityGrant{
			{Capability: CapabilityModuleSales, Effect: CapabilityEffectDeny},
		},
	})

	if effective.Can(CapabilityLeadReadAll) {
		t.Fatalf("quyền được cấp ở tầng cây vẫn phải bị tắt khi module bị tắt ở tầng tài khoản")
	}
}

// TestResolveEffectiveCapability_MoModuleTheoQuyenHanhDong kiểm tra quyền
// module mở theo quyền hành động khi chưa được quyết định rõ ràng.
func TestResolveEffectiveCapability_MoModuleTheoQuyenHanhDong(t *testing.T) {
	effective := ResolveEffectiveCapability(CapabilityInput{
		Level: 6,
	})

	if !effective.CanModule(CapabilityModuleSales) {
		t.Fatalf("module kinh doanh phải mở cho nhân viên nghiệp vụ")
	}
	if !effective.Can(CapabilityLeadReadOwn) {
		t.Fatalf("nhân viên cấp 6 phải có quyền xem lead của mình")
	}
}

// TestResolveEffectiveCapability_BatLaiModuleOThuHang con kiểm tra bật lại
// module ở một nút con không ảnh hưởng các nhánh khác.
func TestResolveEffectiveCapability_BatLaiModuleOThuHangCon(t *testing.T) {
	// Nhánh A: module tắt ở tầng cây, không bật lại.
	nhanhA := ResolveEffectiveCapability(CapabilityInput{
		Level: 3,
		TreeGrants: []NodeCapabilityGrant{
			{Capability: CapabilityModuleSales, Effect: CapabilityEffectDeny},
		},
	})
	// Nhánh B: module tắt ở tầng cây nhưng bật lại ở tầng nút.
	nhanhB := ResolveEffectiveCapability(CapabilityInput{
		Level: 3,
		TreeGrants: []NodeCapabilityGrant{
			{Capability: CapabilityModuleSales, Effect: CapabilityEffectDeny},
		},
		NodeGrants: []NodeCapabilityGrant{
			{Capability: CapabilityModuleSales, Effect: CapabilityEffectGrant},
		},
	})

	if nhanhA.CanModule(CapabilityModuleSales) {
		t.Fatalf("nhánh không bật lại module phải vẫn bị tắt")
	}
	if !nhanhB.CanModule(CapabilityModuleSales) {
		t.Fatalf("nhánh đã bật lại module phải được mở")
	}
	if !nhanhB.Can(CapabilityLeadReadOwn) {
		t.Fatalf("mở module phải kéo theo quyền hành động của nó")
	}
}

// TestResolveEffectiveCapability_QuyenModuleLaCapabilityThat kiểm tra quyền
// module nằm trong danh mục capability nên có thể ghi bản ghi cấp quyền.
func TestResolveEffectiveCapability_QuyenModuleLaCapabilityThat(t *testing.T) {
	if !IsKnownCapability(CapabilityModuleSales) {
		t.Fatalf("quyền module phải nằm trong danh mục capability")
	}
	if !IsKnownCapability(CapabilityModulePolicy) {
		t.Fatalf("quyền module quản trị phải nằm trong danh mục capability")
	}
}

// TestGrantedCapabilities_ChiChuaQuyenDangCo kiểm tra danh sách quyền hiệu
// lực không chứa quyền bị tắt.
func TestGrantedCapabilities_ChiChuaQuyenDangCo(t *testing.T) {
	effective := ResolveEffectiveCapability(CapabilityInput{
		Level: 6,
		UserGrants: []NodeCapabilityGrant{
			{Capability: CapabilityPoolClaim, Effect: CapabilityEffectDeny},
		},
	})

	for _, code := range effective.GrantedCapabilities() {
		if code == CapabilityPoolClaim {
			t.Fatalf("quyền bị tắt không được có trong danh sách quyền hiệu lực")
		}
	}
}

// TestIsValidScope kiểm tra ba phạm vi hợp lệ.
func TestIsValidScope(t *testing.T) {
	if !IsValidScope(ScopeTree) || !IsValidScope(ScopeNode) || !IsValidScope(ScopeUsers) {
		t.Fatalf("ba phạm vi TREE, NODE, USERS phải hợp lệ")
	}
	if IsValidScope("KHAC") || IsValidScope("") {
		t.Fatalf("phạm vi lạ phải bị từ chối")
	}
}

// TestApplyModuleGates_DongQuyenHanhDongCuaModuleDangTat kiểm tra lớp phòng
// thủ cuối cùng: module đóng thì mọi quyền hành động của nó bị tắt.
func TestApplyModuleGates_DongQuyenHanhDongCuaModuleDangTat(t *testing.T) {
	caps := map[string]bool{
		CapabilityModuleSales:  false,
		CapabilityLeadReadOwn:  true,
		CapabilityCustomerRead: true,
		CapabilityPoolClaim:    true,
		CapabilityModulePool:   true,
	}

	ApplyModuleGates(caps)

	if caps[CapabilityLeadReadOwn] || caps[CapabilityCustomerRead] {
		t.Fatalf("quyền hành động của module đang tắt phải bị tắt")
	}
	if !caps[CapabilityPoolClaim] {
		t.Fatalf("quyền của module đang mở không được bị tắt")
	}
}
