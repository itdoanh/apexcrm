package kafka

import (
	"errors"
	"testing"
)

func TestGiảiMãSựKiệnDataMới(t *testing.T) {
	raw := []byte(`{"event_type":"crm.leads.lead_created","payload":{"lead_id":"l1","tree_id":7,"owner_user_id":"u1","owner_org_path":"t1.d2","source_code":"FB"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeManualDataArrived {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeManualDataArrived, ev.EventCode)
	}
	if ev.RecipientUserID != "u1" {
		t.Fatalf("mong đợi u1, nhận %s", ev.RecipientUserID)
	}
	if ev.OrgPath != "t1.d2" {
		t.Fatalf("mong đợi t1.d2, nhận %s", ev.OrgPath)
	}
	if ev.Data["source_name"] != "FB" {
		t.Fatalf("mong đợi source_name là FB, nhận %v", ev.Data["source_name"])
	}
}

func TestGiảiMãSựKiệnĐãPhânBố(t *testing.T) {
	raw := []byte(`{"event_type":"crm.leads.distributed","payload":{"lead_id":"l1","tree_id":7,"owner_user_id":"u2","owner_org_path":"t1.d2.b3","lead_count":12}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeAutoDataDistributed {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeAutoDataDistributed, ev.EventCode)
	}
	if ev.Data["lead_count"] != int64(12) {
		t.Fatalf("mong đợi lead_count là 12, nhận %v", ev.Data["lead_count"])
	}
}

func TestGiảiMãSựKiệnCảnhBáoSLA(t *testing.T) {
	raw := []byte(`{"event_type":"crm.sla.notify_owner","payload":{"lead_id":"l1","recipient_user_id":"u3"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeSLAComplianceAlert {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeSLAComplianceAlert, ev.EventCode)
	}
	if ev.RecipientUserID != "u3" {
		t.Fatalf("mong đợi u3, nhận %s", ev.RecipientUserID)
	}
}

func TestGiảiMãSựKiệnCảnhBáoSLAQuảnLý(t *testing.T) {
	raw := []byte(`{"event_type":"crm.sla.notify_manager","payload":{"lead_id":"l1","recipient_user_id":"u3"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeSLAComplianceAlert {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeSLAComplianceAlert, ev.EventCode)
	}
}

func TestGiảiMãSựKiệnThuHồiKho(t *testing.T) {
	raw := []byte(`{"event_type":"crm.sla.lead_reclaimed","payload":{"lead_id":"l1","previous_owner_user_id":"u4"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeLeadReclaimedToPool {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeLeadReclaimedToPool, ev.EventCode)
	}
	if ev.RecipientUserID != "u4" {
		t.Fatalf("mong đợi u4, nhận %s", ev.RecipientUserID)
	}
}

func TestBỏQuaSựKiệnKhác(t *testing.T) {
	raw := []byte(`{"event_type":"crm.pool.lead_claimed","payload":{"lead_id":"l1"}}`)
	_, err := Decode(raw)
	if !errors.Is(err, ErrNoEvent) {
		t.Fatalf("mong đợi ErrNoEvent, nhận %v", err)
	}
}

func TestBỏQuaSựKiệnKhôngCóNgườiNhận(t *testing.T) {
	// Sự kiện không có người nhận thì không có ai để gửi, nên bỏ qua chứ không
	// phải lỗi.
	raw := []byte(`{"event_type":"crm.leads.distributed","payload":{"lead_id":"l1"}}`)
	_, err := Decode(raw)
	if !errors.Is(err, ErrNoEvent) {
		t.Fatalf("mong đợi ErrNoEvent, nhận %v", err)
	}
}

func TestSựKiệnCóNgườiNhậnRỗngĐượcBỏQua(t *testing.T) {
	raw := []byte(`{"event_type":"crm.leads.distributed","payload":{"lead_id":"l1","owner_user_id":"  "}}`)
	_, err := Decode(raw)
	if !errors.Is(err, ErrNoEvent) {
		t.Fatalf("mong đợi ErrNoEvent, nhận %v", err)
	}
}

func TestJSONHỏngBịTừChối(t *testing.T) {
	if _, err := Decode([]byte("không phải json")); err == nil {
		t.Fatal("JSON hỏng phải bị từ chối")
	}
}

func TestTáchBrokerĐúng(t *testing.T) {
	got := splitBrokers("127.0.0.1:59092, 127.0.0.1:59093")
	if len(got) != 2 {
		t.Fatalf("mong đợi 2 broker, nhận %d", len(got))
	}
	if got[0] != "127.0.0.1:59092" {
		t.Fatalf("mong đợi 127.0.0.1:59092, nhận %s", got[0])
	}
}

func TestTáchBrokerBỏKhoảngTrắng(t *testing.T) {
	got := splitBrokers("  127.0.0.1:59092  ,,")
	if len(got) != 1 {
		t.Fatalf("mong đợi 1 broker, nhận %d", len(got))
	}
}
