package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestTaoLuatSLATChoQuanLy kiểm tra vòng cấu hình luật SLA.
//
// `yeucau.md` §3.4.C: mỗi trạng thái trong màn hình cấu hình Admin có thể gắn một
// hoặc nhiều luật SLA. Không có API này thì động cơ SLA không bao giờ chạy action.
func TestTaoLuatSLATChoQuanLy(t *testing.T) {
	f := newFixture(t)
	f.seedPlainStatus("DANG_CHAM_SOC", "Dang cham soc")
	mgr := f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES")

	status, data := f.do(http.MethodPost, "/api/v1/sla-rules", mgr, map[string]any{
		"status_code":         "DANG_CHAM_SOC",
		"duration_minutes":    10080,
		"business_hours_only": true,
		"timezone":            "Asia/Ho_Chi_Minh",
		"action_type":         "NOTIFY_MANAGER",
		"priority":            100,
	})
	if status != http.StatusCreated {
		t.Fatalf("tạo luật SLA phải thành công, nhận %d: %s", status, data)
	}

	var dto slaRuleDTO
	if err := json.Unmarshal(data, &dto); err != nil {
		t.Fatalf("giải mã luật SLA: %v", err)
	}
	if dto.StatusCode != "DANG_CHAM_SOC" || dto.ActionType != "NOTIFY_MANAGER" {
		t.Fatalf("luật SLA trả về sai: %+v", dto)
	}
	if dto.DurationMinutes != 10080 || !dto.BusinessHoursOnly {
		t.Fatalf("trường thời lượng sai: %+v", dto)
	}
	if dto.Timezone != "Asia/Ho_Chi_Minh" {
		t.Fatalf("múi giờ sai: %q", dto.Timezone)
	}
}

// TestLuatSLAChoNhanVienCap6BiTuChoi kiểm tra phân quyền.
//
// Luật SLA có hiệu lực toàn hệ thống nên chỉ quản lý cấp 1 đến 5 được cấu hình.
func TestLuatSLAChoNhanVienCap6BiTuChoi(t *testing.T) {
	f := newFixture(t)
	f.seedPlainStatus("DANG_CHAM_SOC", "Dang cham soc")

	status, data := f.do(http.MethodPost, "/api/v1/sla-rules", f.staffA(), map[string]any{
		"status_code":      "DANG_CHAM_SOC",
		"duration_minutes": 60,
		"action_type":      "NOTIFY_OWNER",
	})
	if status != http.StatusForbidden || f.code(data) != "KHONG_DU_QUYEN" {
		t.Fatalf("nhân viên cấp 6 không được cấu hình luật SLA: %d %s", status, data)
	}
}

// TestLuatSLAThamSoKhongHopLeBiTuChoi kiểm tra ràng buộc tham số theo loại hành động.
//
// Hành động thu hồi về kho cần phạm vi kho, hành động điều chỉnh điểm ẩn cần điểm ẩn.
// Ràng buộc này giống với `chk_sla_action_params` trong migration 0007.
func TestLuatSLAThamSoKhongHopLeBiTuChoi(t *testing.T) {
	f := newFixture(t)
	f.seedPlainStatus("DANG_CHAM_SOC", "Dang cham soc")
	mgr := f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES")

	// Thu hồi về kho mà không chỉ phạm vi kho.
	status, data := f.do(http.MethodPost, "/api/v1/sla-rules", mgr, map[string]any{
		"status_code":      "DANG_CHAM_SOC",
		"duration_minutes": 60,
		"action_type":      "AUTO_RETURN_TO_POOL",
	})
	if status != http.StatusBadRequest || f.code(data) != "DU_LIEU_KHONG_HOP_LE" {
		t.Fatalf("thiếu phạm vi kho phải bị từ chối: %d %s", status, data)
	}

	// Điều chỉnh điểm ẩn mà không có điểm ẩn.
	status, data = f.do(http.MethodPost, "/api/v1/sla-rules", mgr, map[string]any{
		"status_code":      "DANG_CHAM_SOC",
		"duration_minutes": 60,
		"action_type":      "ADJUST_HIDDEN_SCORE",
	})
	if status != http.StatusBadRequest || f.code(data) != "DU_LIEU_KHONG_HOP_LE" {
		t.Fatalf("thiếu điểm ẩn phải bị từ chối: %d %s", status, data)
	}
}

// TestLuatSLATraThamSoKhongHopLeBiTuChoi kiểm tra ràng buộc tham số khi sửa.
func TestLuatSLATraThamSoKhongHopLeBiTuChoi(t *testing.T) {
	f := newFixture(t)
	f.seedPlainStatus("DANG_CHAM_SOC", "Dang cham soc")
	mgr := f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES")

	status, data := f.do(http.MethodPost, "/api/v1/sla-rules", mgr, map[string]any{
		"status_code":      "DANG_CHAM_SOC",
		"duration_minutes": 60,
		"action_type":      "NOTIFY_OWNER",
	})
	if status != http.StatusCreated {
		t.Fatalf("tạo luật SLA thất bại: %d %s", status, data)
	}
	var created slaRuleDTO
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatalf("giải mã luật SLA: %v", err)
	}

	// Sửa thành hành động thu hồi về kho nhưng vẫn không có phạm vi kho.
	status, data = f.do(http.MethodPatch, "/api/v1/sla-rules/"+itoa(created.ID), mgr, map[string]any{
		"action_type": "AUTO_RETURN_TO_POOL",
	})
	if status != http.StatusBadRequest || f.code(data) != "DU_LIEU_KHONG_HOP_LE" {
		t.Fatalf("sửa thành hành động thu hồi về kho phải cần phạm vi kho: %d %s", status, data)
	}
}

// itoa chuyển số sang chuỗi, tránh phải import strconv trong file test.
func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
