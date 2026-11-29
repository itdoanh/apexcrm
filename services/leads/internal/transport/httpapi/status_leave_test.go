package httpapi

import (
	"net/http"
	"testing"
)

// TestRoiTrangThaiDongKhoiDem kiem chuoi dem ket thuc khi ra khoi trang thai dem.
//
// Bộ đếm theo chu kỳ sở hữu, nên khi lead chuyển sang trạng thái khác thì chu kỳ đếm
// hiện tại kết thúc và bộ đếm về 0.
func TestRoiTrangThaiDongKhoiDem(t *testing.T) {
	f := newFixture(t)
	f.seedCounterStatus("KHONG_NGHE_MAY", "Khong nghe may", 3, 0)
	f.seedPlainStatus("DANG_CHAM_SOC", "Dang cham soc")
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	status, _, data := f.changeStatus(f.staffA(), lead.ID, "KHONG_NGHE_MAY")
	if status != http.StatusOK {
		t.Fatalf("doi trang thai that bai: %d %s", status, data)
	}
	count, _ := f.counterOf(lead.ID)
	if count != 1 {
		t.Fatalf("bo dem phai la 1, nhan %d", count)
	}

	status, dto, data := f.changeStatus(f.staffA(), lead.ID, "DANG_CHAM_SOC")
	if status != http.StatusOK {
		t.Fatalf("doi sang trang thai thuong that bai: %d %s", status, data)
	}
	if dto.CounterStep != 0 {
		t.Fatalf("trang thai khong dem phai co counter_step = 0, nhan %d", dto.CounterStep)
	}
	count, last := f.counterOf(lead.ID)
	if count != 0 {
		t.Fatalf("bo dem phai ve 0, nhan %d", count)
	}
	if last != nil {
		t.Fatalf("moc thoi gian phai duoc xoa, nhan %v", last)
	}
}
