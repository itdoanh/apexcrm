package domain

import "testing"

// treeCandidate làm sẵn một dòng chính sách cấp cây cho kiểm thử.
func treeCandidate(eventCode string, enabled bool, delivery DeliveryMode, lock bool) *TreePolicyCandidate {
	return &TreePolicyCandidate{
		TreePolicy: TreePolicy{
			TreeID:           7,
			EventCode:        eventCode,
			DefinedByAdminID: "11111111-1111-4111-8111-111111111111",
			IsEnabled:        enabled,
			Delivery:         delivery,
			Channels:         DefaultChannels(),
			LockSubordinate:  lock,
		},
	}
}

// TestPhanGiaiTauCayKhoaHaTangCapTren kiểm tra cấu hình cây khoá thì cấp trên
// và cá nhân trong cây không ghi đè được.
func TestPhanGiaiTauCayKhoaHaTangCapTren(t *testing.T) {
	eff := ResolvePolicyWithTree("MANUAL_DATA_ARRIVED", []PolicyCandidate{
		Candidate(ScopeOrgNodeAncestor, "MANUAL_DATA_ARRIVED", 2, true, DeliveryRealtime, false),
		Candidate(ScopeUserPersonal, "MANUAL_DATA_ARRIVED", 0, true, DeliveryOff, false),
	}, treeCandidate("MANUAL_DATA_ARRIVED", true, DeliveryDigest5M, true))

	if eff.Delivery != DeliveryDigest5M {
		t.Fatalf("tầng cây khoá thì phải dùng DIGEST_5M, nhận %s", eff.Delivery)
	}
	if eff.DecidedBy != ScopeTree {
		t.Fatalf("mong đợi tầng TREE quyết định, nhận %s", eff.DecidedBy)
	}
	if eff.LockedBy != ScopeTree {
		t.Fatalf("mong đợi LockedBy là TREE, nhận %s", eff.LockedBy)
	}
}

// TestPhanGiaiTauCayKhongKhoaThiCaNhanThang kiểm tra cấu hình cây không khoá
// thì lựa chọn cá nhân vẫn thắng.
func TestPhanGiaiTauCayKhongKhoaThiCaNhanThang(t *testing.T) {
	eff := ResolvePolicyWithTree("MANUAL_DATA_ARRIVED", []PolicyCandidate{
		Candidate(ScopeUserPersonal, "MANUAL_DATA_ARRIVED", 0, true, DeliveryDigest15M, false),
	}, treeCandidate("MANUAL_DATA_ARRIVED", true, DeliveryDigest5M, false))

	if eff.Delivery != DeliveryDigest15M {
		t.Fatalf("cá nhân phải thắng khi tầng cây không khoá, nhận %s", eff.Delivery)
	}
	if eff.DecidedBy != ScopeUserPersonal {
		t.Fatalf("mong đợi tầng USER_PERSONAL quyết định, nhận %s", eff.DecidedBy)
	}
}

// TestPhanGiaiTauCayKhongKhoaThiCapTrenThang kiểm tra cấu hình cây không khoá
// thì cấp trên trong cây vẫn thắng.
func TestPhanGiaiTauCayKhongKhoaThiCapTrenThang(t *testing.T) {
	eff := ResolvePolicyWithTree("MANUAL_DATA_ARRIVED", []PolicyCandidate{
		Candidate(ScopeOrgNodeAncestor, "MANUAL_DATA_ARRIVED", 4, true, DeliveryDigestHourly, false),
	}, treeCandidate("MANUAL_DATA_ARRIVED", true, DeliveryDigest5M, false))

	if eff.Delivery != DeliveryDigestHourly {
		t.Fatalf("cấp trên phải thắng khi tầng cây không khoá, nhận %s", eff.Delivery)
	}
	if eff.DecidedBy != ScopeOrgNodeAncestor {
		t.Fatalf("mong đợi tầng ORG_NODE_ANCESTOR quyết định, nhận %s", eff.DecidedBy)
	}
}

// TestPhanGiaiToanHeThongVanThangTrenTauCay kiểm tra cấu hình toàn hệ thống của
// System Admin vẫn mạnh hơn cấu hình theo cây.
func TestPhanGiaiToanHeThongVanThangTrenTauCay(t *testing.T) {
	eff := ResolvePolicyWithTree("MANUAL_DATA_ARRIVED", []PolicyCandidate{
		Candidate(ScopeGlobalAdmin, "MANUAL_DATA_ARRIVED", 0, true, DeliveryDigest15M, true),
	}, treeCandidate("MANUAL_DATA_ARRIVED", true, DeliveryDigest5M, true))

	if eff.Delivery != DeliveryDigest15M {
		t.Fatalf("tầng toàn hệ thống phải thắng, nhận %s", eff.Delivery)
	}
	if eff.DecidedBy != ScopeGlobalAdmin {
		t.Fatalf("mong đợi tầng GLOBAL_ADMIN quyết định, nhận %s", eff.DecidedBy)
	}
}

// TestPhanGiaiKhongCoTauCayThiGiongPhanGiaiBaTang kiểm tra phân giải không có
// tầng cây thì cho kết quả y hệt bản 3 tầng cũ.
func TestPhanGiaiKhongCoTauCayThiGiongPhanGiaiBaTang(t *testing.T) {
	candidates := []PolicyCandidate{
		Candidate(ScopeOrgNodeAncestor, "MANUAL_DATA_ARRIVED", 2, true, DeliveryDigest5M, false),
	}
	withTree := ResolvePolicyWithTree("MANUAL_DATA_ARRIVED", candidates, nil)
	without := ResolvePolicy("MANUAL_DATA_ARRIVED", candidates)
	if withTree != without {
		t.Fatalf("phân giải không có tầng cây phải giống bản 3 tầng: %+v != %+v", withTree, without)
	}
}

// TestPhanGiaiTauCaySuKienBatBuoc khong the tat su kien bat buoc.
func TestPhanGiaiTauCaySuKienBatBuoc(t *testing.T) {
	eff := ResolvePolicyWithTree(EventPayrollLocked, nil,
		treeCandidate(EventPayrollLocked, false, DeliveryOff, false))

	if !eff.Enabled {
		t.Fatal("thông báo chốt lương không được tắt bởi cấu hình cây")
	}
	if eff.Delivery == DeliveryOff {
		t.Fatal("thông báo chốt lương không được đặt chế độ OFF")
	}
}

// TestPhanGiaiTauCayTatThongBao kiểm tra cấu hình cây tắt thì nhân sự trong cây
// không nhận thông báo.
func TestPhanGiaiTauCayTatThongBao(t *testing.T) {
	eff := ResolvePolicyWithTree("AUTO_DATA_DISTRIBUTED", nil,
		treeCandidate("AUTO_DATA_DISTRIBUTED", false, DeliveryRealtime, false))

	if eff.Enabled {
		t.Fatal("cấu hình cây tắt thì thông báo phải tắt")
	}
}

// TestValidateTreePolicy kiem tra rang buoc cua chinh sach cap cay.
func TestValidateTreePolicy(t *testing.T) {
	valid := TreePolicy{
		TreeID:           7,
		EventCode:        "manual_data_arrived",
		DefinedByAdminID: "11111111-1111-4111-8111-111111111111",
		Delivery:         DeliveryRealtime,
	}
	if err := ValidateTreePolicy(&valid); err != nil {
		t.Fatalf("chính sách cây hợp lệ: %v", err)
	}
	if valid.EventCode != "MANUAL_DATA_ARRIVED" {
		t.Fatalf("mã sự kiện phải được chuẩn hoá, nhận %s", valid.EventCode)
	}

	bad := valid
	bad.TreeID = 0
	if err := ValidateTreePolicy(&bad); err == nil {
		t.Fatal("mã cây 0 phải bị từ chối")
	}

	bad = valid
	bad.DefinedByAdminID = "khong-phai-uuid"
	if err := ValidateTreePolicy(&bad); err == nil {
		t.Fatal("mã tài khoản quản trị không hợp lệ phải bị từ chối")
	}
}
