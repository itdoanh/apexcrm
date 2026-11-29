package httpapi

import (
	"net/http"
	"testing"
)

// TestCounterStatusTuTangDanMotHaiBa kiem chuoi dem tang dan "Khong nghe may - Lan 1/2/3".
//
// `yeucau.md` §3.4.B: khi Sales bam chon "Khong nghe may", he thong tu dong danh dau
// "Khong nghe may - Lan 1", lan tiep theo tu nhay "Lan 2", "Lan 3".
func TestCounterStatusTuTangDanMotHaiBa(t *testing.T) {
	f := newFixture(t)
	f.seedCounterStatus("KHONG_NGHE_MAY", "Khong nghe may", 3, 0)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	for lan := 1; lan <= 3; lan++ {
		status, dto, data := f.changeStatus(f.staffA(), lead.ID, "KHONG_NGHE_MAY")
		if status != http.StatusOK {
			t.Fatalf("lan %d phai doi trang thai thanh cong, nhan %d: %s", lan, status, data)
		}
		if dto.CounterStep != lan {
			t.Fatalf("lan %d phai co counter_step = %d, nhan %d", lan, lan, dto.CounterStep)
		}
		if dto.CounterLabel == "" {
			t.Fatalf("lan %d phai co nhan dong", lan)
		}
	}

	// Lan 4 phai bi tu choi vi da dat tran.
	status, _, data := f.changeStatus(f.staffA(), lead.ID, "KHONG_NGHE_MAY")
	if status != http.StatusConflict {
		t.Fatalf("lan 4 phai bi tu choi, nhan %d: %s", status, data)
	}
	if f.code(data) != "DEM_DAT_TRAN" {
		t.Fatalf("ma loi phai la DEM_DAT_TRAN, nhan %s", f.code(data))
	}
}
