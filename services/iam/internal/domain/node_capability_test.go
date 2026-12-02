package domain

import "testing"

// TestResolveNodeCapabilities_KeThuaTuNutCha kiểm tra quyền cấp ở nút cha
// được kế thừa xuống nút con khi nút con không tự quyết định.
func TestResolveNodeCapabilities_KeThuaTuNutCha(t *testing.T) {
	path := []NodeCapability{
		{OrgNodeID: 1, Capability: CapabilityLeadReadBranch, Effect: CapabilityEffectGrant},
	}

	effective := ResolveNodeCapabilities(path)

	if !effective.IsGranted(CapabilityLeadReadBranch) {
		t.Fatalf("nút con phải kế thừa quyền %q từ nút cha", CapabilityLeadReadBranch)
	}
	if effective.IsGranted(CapabilityLeadReadAll) {
		t.Fatalf("quyền chưa được cấp ở đâu cả không được hiệu lực")
	}
}

// TestResolveNodeCapabilities_NutConChanQuyenCha kiểm tra cấp trên có thể
// quyết định (tắt) quyền của cấp dưới trong cây.
//
// Đây là yêu cầu trực tiếp của người dùng: "cấp trên có thể quyết định cả
// quyền của các cấp dưới".
func TestResolveNodeCapabilities_NutConChanQuyenCha(t *testing.T) {
	path := []NodeCapability{
		{OrgNodeID: 1, Capability: CapabilityLeadReadBranch, Effect: CapabilityEffectGrant},
		{OrgNodeID: 2, Capability: CapabilityLeadReadBranch, Effect: CapabilityEffectDeny},
	}

	effective := ResolveNodeCapabilities(path)

	if effective.IsGranted(CapabilityLeadReadBranch) {
		t.Fatalf("nút con đã chặn quyền thì quyền đó không được hiệu lực")
	}
}

// TestResolveNodeCapabilities_BanGhiGanNhatThang kiểm tra bản ghi gần nút
// đang xét nhất thắng: nút sâu nhất trong đường đi quyết định kết quả.
func TestResolveNodeCapabilities_BanGhiGanNhatThang(t *testing.T) {
	path := []NodeCapability{
		{OrgNodeID: 1, Capability: CapabilityPoolClaim, Effect: CapabilityEffectDeny},
		{OrgNodeID: 2, Capability: CapabilityPoolClaim, Effect: CapabilityEffectGrant},
		{OrgNodeID: 3, Capability: CapabilityPoolClaim, Effect: CapabilityEffectDeny},
	}

	effective := ResolveNodeCapabilities(path)

	if effective.IsGranted(CapabilityPoolClaim) {
		t.Fatalf("bản ghi gần nhất (DENY) phải thắng")
	}
}

// TestResolveNodeCapabilities_QuyenRiengKhongAnhHuong nhìn chứng các quyền
// khác không bị ghi đè bởi một bản ghi.
func TestResolveNodeCapabilities_QuyenRiengKhongAnhHuong(t *testing.T) {
	path := []NodeCapability{
		{OrgNodeID: 1, Capability: CapabilityLeadReadBranch, Effect: CapabilityEffectGrant},
		{OrgNodeID: 1, Capability: CapabilityPoolClaim, Effect: CapabilityEffectGrant},
		{OrgNodeID: 2, Capability: CapabilityPoolClaim, Effect: CapabilityEffectDeny},
	}

	effective := ResolveNodeCapabilities(path)

	if !effective.IsGranted(CapabilityLeadReadBranch) {
		t.Fatalf("quyền không bị ghi đè phải giữ nguyên hiệu lực")
	}
	if effective.IsGranted(CapabilityPoolClaim) {
		t.Fatalf("quyền bị chặn ở nút con không được hiệu lực")
	}
}

// TestResolveNodeCapabilities_KhongCoBanGhi thiếu bản ghi nào thì không quyền
// nào hiệu lực — quyền chưa được cấp thì ẩn đi.
func TestResolveNodeCapabilities_KhongCoBanGhi(t *testing.T) {
	effective := ResolveNodeCapabilities(nil)

	if len(effective.Grants) != 0 {
		t.Fatalf("không có bản ghi thì không được có quyền nào")
	}
	if effective.IsGranted(CapabilityOrgTreeManage) {
		t.Fatalf("quyền chưa cấp không được hiệu lực")
	}
}

// TestEffectiveCapabilities_GrantedCapabilities kiểm tra danh sách quyền hiệu
// lực chỉ chứa quyền GRANT, không chứa quyền bị chặn.
func TestEffectiveCapabilities_GrantedCapabilities(t *testing.T) {
	path := []NodeCapability{
		{OrgNodeID: 1, Capability: CapabilityLeadReadBranch, Effect: CapabilityEffectGrant},
		{OrgNodeID: 1, Capability: CapabilityPoolClaim, Effect: CapabilityEffectDeny},
	}

	effective := ResolveNodeCapabilities(path)
	granted := effective.GrantedCapabilities()

	if len(granted) != 1 || granted[0] != CapabilityLeadReadBranch {
		t.Fatalf("danh sách quyền hiệu lực sai: %v", granted)
	}
}

// TestAllCapabilityCodes_ChuaDanhMucDayDu kiểm tra danh mục quyền trả về đủ
// các mã đã biết, để giao diện hiển thị đủ danh mục quyền cần bật.
func TestAllCapabilityCodes_ChuaDanhMucDayDu(t *testing.T) {
	codes := AllCapabilityCodes()

	if len(codes) != len(allCapabilities) {
		t.Fatalf("danh mục quyền thiếu: có %d, cần %d", len(codes), len(allCapabilities))
	}
	for _, c := range codes {
		if !IsKnownCapability(c) {
			t.Fatalf("mã quyền lạ trong danh mục: %q", c)
		}
	}
	if IsKnownCapability("khong.tone.tai") {
		t.Fatalf("mã quyền lạ không được chấp nhận")
	}
}

// TestIsValidCapabilityEffect kiểm tra tác động chỉ nhận GRANT và DENY.
func TestIsValidCapabilityEffect(t *testing.T) {
	if !IsValidCapabilityEffect(CapabilityEffectGrant) || !IsValidCapabilityEffect(CapabilityEffectDeny) {
		t.Fatalf("GRANT và DENY phải hợp lệ")
	}
	if IsValidCapabilityEffect("") || IsValidCapabilityEffect("MAYBE") {
		t.Fatalf("tác động không hợp lệ phải bị từ chối")
	}
}
