package httpapi

import (
	"net/http"
	"testing"
)

// TestCounterStatusChoBangBamQuaNhanh kiem chuoi chong gian lan.
//
// `yeucau.md` §3.4.B: Admin cau hinh khoang cach toi thieu giua hai lan bam de tranh
// viec sale bam lien tiep nhieu lan trong vai giay nham day data xau ve kho lai.
func TestCounterStatusChoBangBamQuaNhanh(t *testing.T) {
	f := newFixture(t)
	// Khoang cach toi thieu 30 phut.
	f.seedCounterStatus("KHONG_NGHE_MAY", "Khong nghe may", 3, 30)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	status, dto, data := f.changeStatus(f.staffA(), lead.ID, "KHONG_NGHE_MAY")
	if status != http.StatusOK {
		t.Fatalf("lan 1 phai thanh cong, nhan %d: %s", status, data)
	}
	if dto.CounterStep != 1 {
		t.Fatalf("lan 1 phai co counter_step = 1, nhan %d", dto.CounterStep)
	}

	// Lan 2 ngay sau lan 1 phai bi tu choi vi qua khoang cach toi thieu.
	status, _, data = f.changeStatus(f.staffA(), lead.ID, "KHONG_NGHE_MAY")
	if status != http.StatusConflict {
		t.Fatalf("lan 2 qua nhanh phai bi tu choi, nhan %d: %s", status, data)
	}
	if f.code(data) != "DEM_QUA_NHANH" {
		t.Fatalf("ma loi phai la DEM_QUA_NHANH, nhan %s", f.code(data))
	}
}
