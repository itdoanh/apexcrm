package domain

import "testing"

// Candidate làm sẵn một dòng chính sách cho kiểm thử.
func Candidate(scope ScopeType, eventCode string, depth int, enabled bool, delivery DeliveryMode, lock bool) PolicyCandidate {
	return PolicyCandidate{
		Policy: Policy{
			ScopeType:       scope,
			EventCode:       eventCode,
			IsEnabled:       enabled,
			Delivery:        delivery,
			LockSubordinate: lock,
			Channels:        DefaultChannels(),
		},
		OrgDepth: depth,
	}
}

func TestPhanGiaiKhongCoChinhSachDungMacDinh(t *testing.T) {
	eff := ResolvePolicy("MANUAL_DATA_ARRIVED", nil)
	if eff.Delivery != DeliveryRealtime {
		t.Fatalf("mong đợi REALTIME, nhận %s", eff.Delivery)
	}
	if !eff.Enabled {
		t.Fatal("mong đợi chính sách bật")
	}
	if eff.DecidedBy != ScopeGlobalAdmin {
		t.Fatalf("mong đợi tầng GLOBAL_ADMIN, nhận %s", eff.DecidedBy)
	}
}

func TestPhanGiaiLeadLuonRealtime(t *testing.T) {
	// Người dùng tự tắt thông báo lead, nhưng sự kiện này bắt buộc.
	eff := ResolvePolicy(EventLeadAssignedToMe, []PolicyCandidate{
		Candidate(ScopeUserPersonal, EventLeadAssignedToMe, 0, false, DeliveryOff, false),
	})
	if !eff.Enabled {
		t.Fatal("sự kiện bắt buộc không được tắt")
	}
	if eff.Delivery != DeliveryRealtime {
		t.Fatalf("sự kiện bắt buộc phải REALTIME, nhận %s", eff.Delivery)
	}
	if !eff.Channels.Sound {
		t.Fatal("sự kiện bắt buộc phải bật âm thanh")
	}
}

func TestPhanGiaiTongCucKhoaHaTang(t *testing.T) {
	eff := ResolvePolicy("MANUAL_DATA_ARRIVED", []PolicyCandidate{
		Candidate(ScopeGlobalAdmin, "MANUAL_DATA_ARRIVED", 0, true, DeliveryDigest5M, true),
		Candidate(ScopeOrgNodeAncestor, "MANUAL_DATA_ARRIVED", 2, true, DeliveryRealtime, false),
		Candidate(ScopeUserPersonal, "MANUAL_DATA_ARRIVED", 0, true, DeliveryOff, false),
	})
	if eff.Delivery != DeliveryDigest5M {
		t.Fatalf("tầng 1 khóa thì phải dùng DIGEST_5M, nhận %s", eff.Delivery)
	}
	if eff.DecidedBy != ScopeGlobalAdmin {
		t.Fatalf("mong đợi tầng GLOBAL_ADMIN quyết định, nhận %s", eff.DecidedBy)
	}
	if eff.LockedBy != ScopeGlobalAdmin {
		t.Fatalf("mong đợi LockedBy là GLOBAL_ADMIN, nhận %s", eff.LockedBy)
	}
}

func TestPhanGiaiCapTrenSauHonCapTrenGanNhat(t *testing.T) {
	// Chính sách sâu hơn (gần người dùng hơn) được ưu tiên khi không khóa.
	eff := ResolvePolicy("MANUAL_DATA_ARRIVED", []PolicyCandidate{
		Candidate(ScopeOrgNodeAncestor, "MANUAL_DATA_ARRIVED", 1, true, DeliveryRealtime, false),
		Candidate(ScopeOrgNodeAncestor, "MANUAL_DATA_ARRIVED", 4, true, DeliveryDigest15M, false),
	})
	if eff.Delivery != DeliveryDigest15M {
		t.Fatalf("chính sách sâu hơn phải thắng, nhận %s", eff.Delivery)
	}
	if eff.DecidedBy != ScopeOrgNodeAncestor {
		t.Fatalf("mong đợi tầng ORG_NODE_ANCESTOR, nhận %s", eff.DecidedBy)
	}
}

func TestPhanGiaiCapTrenKhoaCaNhan(t *testing.T) {
	eff := ResolvePolicy("MANUAL_DATA_ARRIVED", []PolicyCandidate{
		Candidate(ScopeOrgNodeAncestor, "MANUAL_DATA_ARRIVED", 4, true, DeliveryDigestHourly, true),
		Candidate(ScopeUserPersonal, "MANUAL_DATA_ARRIVED", 0, true, DeliveryRealtime, false),
	})
	if eff.Delivery != DeliveryDigestHourly {
		t.Fatalf("tầng 2 khóa thì cá nhân bị bỏ qua, nhận %s", eff.Delivery)
	}
	if eff.LockedBy != ScopeOrgNodeAncestor {
		t.Fatalf("mong đợi LockedBy là ORG_NODE_ANCESTOR, nhận %s", eff.LockedBy)
	}
}

func TestPhanGiaiCaNhanThuocTayKhiCapTrenKhongKhoa(t *testing.T) {
	eff := ResolvePolicy("MANUAL_DATA_ARRIVED", []PolicyCandidate{
		Candidate(ScopeOrgNodeAncestor, "MANUAL_DATA_ARRIVED", 4, true, DeliveryDigestHourly, false),
		Candidate(ScopeUserPersonal, "MANUAL_DATA_ARRIVED", 0, true, DeliveryDigest5M, false),
	})
	if eff.Delivery != DeliveryDigest5M {
		t.Fatalf("cá nhân phải thắng khi cấp trên không khóa, nhận %s", eff.Delivery)
	}
	if eff.DecidedBy != ScopeUserPersonal {
		t.Fatalf("mong đợi tầng USER_PERSONAL, nhận %s", eff.DecidedBy)
	}
}

func TestPhanGiaiCheDoTatTatThongBao(t *testing.T) {
	eff := ResolvePolicy("AUTO_DATA_DISTRIBUTED", []PolicyCandidate{
		Candidate(ScopeUserPersonal, "AUTO_DATA_DISTRIBUTED", 0, true, DeliveryOff, false),
	})
	if eff.Enabled {
		t.Fatal("chế độ OFF phải tắt thông báo")
	}
}

func TestPhanGiaiChinhSachTatVanTatThongBao(t *testing.T) {
	eff := ResolvePolicy("AUTO_DATA_DISTRIBUTED", []PolicyCandidate{
		Candidate(ScopeUserPersonal, "AUTO_DATA_DISTRIBUTED", 0, false, DeliveryRealtime, false),
	})
	if eff.Enabled {
		t.Fatal("chính sách tắt phải cho thông báo tắt")
	}
}

func TestPhanGiaiSuKienChotLuongKhongTatDuoc(t *testing.T) {
	eff := ResolvePolicy(EventPayrollLocked, []PolicyCandidate{
		Candidate(ScopeUserPersonal, EventPayrollLocked, 0, false, DeliveryOff, false),
	})
	if !eff.Enabled {
		t.Fatal("thông báo chốt lương không được tắt")
	}
}

func TestDanhMucSuKienDungTheoMau(t *testing.T) {
	cases := map[string]string{
		EventManualDataArrived:   CategoryDataDistribution,
		EventLeadAssignedToMe:    CategoryDataDistribution,
		EventCommissionRecorded:  CategoryPayrollCommission,
		EventUserPendingApproval: CategoryHRApproval,
		EventSLAComplianceAlert:  CategorySLACompliance,
		EventCompanyAnnouncement: CategoryCompanyAnnouncement,
		"SU_KIEN_LA":             CategorySystemGlobal,
	}
	for code, want := range cases {
		if got := CategoryForEvent(code); got != want {
			t.Fatalf("mã %s: mong đợi %s, nhận %s", code, want, got)
		}
	}
}

func TestValidateEventCode(t *testing.T) {
	valid := []string{"MANUAL_DATA_ARRIVED", "LEAD_ASSIGNED_TO_ME", "A1"}
	for _, code := range valid {
		if err := ValidateEventCode(code); err != nil {
			t.Fatalf("mã %s phải hợp lệ: %v", code, err)
		}
	}
	invalid := []string{"", "  ", "co khoang trang", "Mã-Có-Dấu", "a;b"}
	for _, code := range invalid {
		if err := ValidateEventCode(code); err == nil {
			t.Fatalf("mã %q phải bị từ chối", code)
		}
	}
}

func TestValidatePolicyTheoPhamVi(t *testing.T) {
	p := Policy{
		ScopeType:  ScopeUserPersonal,
		EventCode:  "MANUAL_DATA_ARRIVED",
		DefinedBy:  6,
		TargetUser: "11111111-1111-4111-8111-111111111111",
		Delivery:   DeliveryRealtime,
	}
	if err := ValidatePolicy(&p); err != nil {
		t.Fatalf("chính sách cá nhân hợp lệ: %v", err)
	}

	bad := p
	bad.TargetPath = "t1.d2"
	if err := ValidatePolicy(&bad); err == nil {
		t.Fatal("chính sách cá nhân không được có nhánh tổ chức")
	}

	global := Policy{
		ScopeType: ScopeGlobalAdmin,
		EventCode: "MANUAL_DATA_ARRIVED",
		DefinedBy: 1,
		Delivery:  DeliveryRealtime,
	}
	if err := ValidatePolicy(&global); err != nil {
		t.Fatalf("chính sách toàn hệ thống hợp lệ: %v", err)
	}
}
