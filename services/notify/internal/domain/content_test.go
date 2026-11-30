package domain

import "testing"

func TestĐườngDẫnHànhĐộngĐúngTheoMãSựKiện(t *testing.T) {
	cases := map[string]string{
		EventManualDataArrived:   "/distribution/queue",
		EventAutoDataDistributed: "/distribution/queue",
		EventLeadAssignedToMe:    "/leads",
		EventSLAComplianceAlert:  "/leads",
		EventLeadReclaimedToPool: "/leads",
		EventPoolCooldownEnded:   "/pool",
		EventUserPendingApproval: "/hr/approvals",
		"SU_KIEN_LA":             "/notifications",
	}
	for code, want := range cases {
		if got := ActionURLForEvent(code); got != want {
			t.Fatalf("mã %s: mong đợi %s, nhận %s", code, want, got)
		}
	}
}

func TestNộiDungGomTinDataMới(t *testing.T) {
	events := []map[string]any{
		{"lead_id": "l1", "source_name": "Facebook"},
		{"lead_id": "l2", "source_name": "Facebook"},
	}
	title, summary := DigestContent(EventManualDataArrived, events)
	if title == "" {
		t.Fatal("tiêu đề không được rỗng")
	}
	if summary != "Nguồn: Facebook" {
		t.Fatalf("mong đợi nguồn Facebook, nhận %s", summary)
	}
}

func TestNộiDungGomTinNhiềuNguồn(t *testing.T) {
	events := []map[string]any{
		{"lead_id": "l1", "source_name": "Facebook"},
		{"lead_id": "l2", "source_name": "TikTok"},
	}
	_, summary := DigestContent(EventManualDataArrived, events)
	if summary != "Nguồn: Facebook, TikTok" {
		t.Fatalf("mong đợi hai nguồn, nhận %s", summary)
	}
}

func TestNộiDungGomTinTựĐộngChiaCộngSốLead(t *testing.T) {
	events := []map[string]any{
		{"lead_count": int64(10)},
		{"lead_count": int64(5)},
	}
	title, summary := DigestContent(EventAutoDataDistributed, events)
	if title != "Hệ thống vừa tự động chia 15 data" {
		t.Fatalf("mong đợi 15 data, nhận %s", title)
	}
	if summary == "" {
		t.Fatal("tóm tắt không được rỗng")
	}
}

func TestNộiDungGomTinKhôngCóLeadCountThìDùngSốSựKiện(t *testing.T) {
	events := []map[string]any{{"lead_id": "l1"}, {"lead_id": "l2"}}
	title, _ := DigestContent(EventAutoDataDistributed, events)
	if title != "Hệ thống vừa tự động chia 2 data" {
		t.Fatalf("mong đợi 2 data, nhận %s", title)
	}
}

func TestNộiDungGomTinMộtSựKiệnCóTiêuĐềRiêng(t *testing.T) {
	events := []map[string]any{{"lead_id": "l1"}}
	title, summary := DigestContent(EventLeadAssignedToMe, events)
	if title != "Bạn vừa được nhận 1 data mới" {
		t.Fatalf("mong đợi tiêu đề một data, nhận %s", title)
	}
	if summary != "Gọi ngay trong 5 phút vàng" {
		t.Fatalf("mong đợi nhắc gọi ngay, nhận %s", summary)
	}
}

func TestNộiDungGomTinSựKiệnLạDùngMẫuTổngQuát(t *testing.T) {
	events := []map[string]any{{"a": 1}, {"b": 2}}
	title, summary := DigestContent("SU_KIEN_LA", events)
	if title != "2 sự kiện mới" {
		t.Fatalf("mong đợi 2 sự kiện, nhận %s", title)
	}
	if summary == "" {
		t.Fatal("tóm tắt không được rỗng")
	}
}

func TestNộiDungTứcThờiTheoMãSựKiện(t *testing.T) {
	title, summary := RealtimeContent(EventManualDataArrived, map[string]any{"source_name": "Facebook"})
	if summary != "Nguồn: Facebook" {
		t.Fatalf("mong đợi nguồn Facebook, nhận %s", summary)
	}
	if title == "" {
		t.Fatal("tiêu đề không được rỗng")
	}
}

func TestNộiDungTứcThờiKhôngCóNguồnThìDùngMẫuChung(t *testing.T) {
	_, summary := RealtimeContent(EventManualDataArrived, map[string]any{})
	if summary != "Nguồn: chưa rõ nguồn" {
		t.Fatalf("mong đợi nguồn chưa rõ, nhận %s", summary)
	}
}

func TestNộiDungTứcThờiTựĐộngChiaCộngSốLead(t *testing.T) {
	title, _ := RealtimeContent(EventAutoDataDistributed, map[string]any{"lead_count": int64(7)})
	if title != "Hệ thống vừa tự động chia 7 data" {
		t.Fatalf("mong đợi 7 data, nhận %s", title)
	}
}
