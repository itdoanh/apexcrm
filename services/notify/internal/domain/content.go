package domain

import (
	"fmt"
	"sort"
	"strings"
)

// ActionURLForEvent trả đường dẫn hành động khi người dùng bấm vào thông báo.
//
// Đường dẫn phụ thuộc mã sự kiện: mỗi loại sự kiện dẫn người dùng tới đúng
// màn hình cần xử lý, thay vì tất cả về một trang chung.
func ActionURLForEvent(eventCode string) string {
	switch strings.ToUpper(strings.TrimSpace(eventCode)) {
	case EventManualDataArrived, EventAutoDataDistributed:
		return "/distribution/queue"
	case EventLeadAssignedToMe:
		return "/leads"
	case EventSLAComplianceAlert, EventLeadReclaimedToPool:
		return "/leads"
	case EventPoolCooldownEnded:
		return "/pool"
	case EventUserPendingApproval:
		return "/hr/approvals"
	case EventPasswordSetupRequired:
		// Đường dẫn mặc định. Thực tế đường dẫn có kèm token do IAM cung cấp
		// trong sự kiện, nên `ActionURLForEvent` chỉ là phương án dự phòng
		// khi sự kiện không mang `action_url`.
		return "/setup-password"
	default:
		return "/notifications"
	}
}

// ResolveActionURL chọn đường dẫn hành động cho một sự kiện.
//
// Đường dẫn do nguồn sự kiện chỉ định (`action_url`) được ưu tiên, vì nó có
// thể chứa tham số riêng của sự kiện — ví dụ token đặt mật khẩu. Nếu không
// có thì dùng đường dẫn mặc định theo mã sự kiện.
//
// Đường dẫn rỗng hoặc không phải đường dẫn nội bộ đều bị bỏ qua: chỉ chấp
// nhận đường dẫn bắt đầu bằng `/` và không phải `//` (khi đó trình duyệt
// hiểu là URL tuyệt đối, tức đường dẫn ra ngoài hệ thống).
func ResolveActionURL(eventCode, override string) string {
	trimmed := strings.TrimSpace(override)
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		return trimmed
	}
	return ActionURLForEvent(eventCode)
}

// DigestContent dựng tiêu đề và tóm tắt cho một nhóm sự kiện được gom tin.
//
// Mỗi loại mã sự kiện có cách diễn đạt riêng, vì người dùng đọc bằng mắt chứ
// không phải bằng số liệu.
func DigestContent(eventCode string, events []map[string]any) (string, string) {
	switch strings.ToUpper(strings.TrimSpace(eventCode)) {
	case EventManualDataArrived:
		count := len(events)
		title := fmt.Sprintf("%d data mới cho bạn chia thủ công", count)
		source := distinctStrings(events, "source_name")
		switch len(source) {
		case 0:
			return title, fmt.Sprintf("Có %d data mới đang chờ bạn chia thủ công", count)
		case 1:
			return title, fmt.Sprintf("Nguồn: %s", source[0])
		default:
			return title, fmt.Sprintf("Nguồn: %s", strings.Join(source, ", "))
		}
	case EventAutoDataDistributed:
		total := int64(0)
		for _, e := range events {
			if v, ok := e["lead_count"].(int64); ok {
				total += v
			}
		}
		if total == 0 {
			total = int64(len(events))
		}
		branches := distinctStrings(events, "target_org_path")
		if len(branches) == 0 {
			branches = []string{""}
		}
		return fmt.Sprintf("Hệ thống vừa tự động chia %d data", total),
			fmt.Sprintf("Đã phân bố %d data xuống %d nhánh", total, len(branches))
	case EventLeadAssignedToMe:
		count := len(events)
		if count == 1 {
			return "Bạn vừa được nhận 1 data mới", "Gọi ngay trong 5 phút vàng"
		}
		return fmt.Sprintf("Bạn vừa được nhận %d data mới", count),
			"Gọi ngay trong 5 phút vàng"
	case EventSLAComplianceAlert:
		return fmt.Sprintf("%d data cảnh báo vượt hạn SLA", len(events)),
			"Kiểm tra và xử lý ngay để không bị thu hồi"
	case EventLeadReclaimedToPool:
		return fmt.Sprintf("%d data bị hệ thống thu hồi về kho", len(events)),
			"Data đã trở về kho số"
	default:
		title := fmt.Sprintf("%d sự kiện mới", len(events))
		return title, title
	}
}

// RealtimeContent dựng tiêu đề và tóm tắt cho một sự kiện giao tức thời.
//
// Cách diễn đạt giống hệt bản gom tin, nhưng với số liệu của một sự kiện.
func RealtimeContent(eventCode string, data map[string]any) (string, string) {
	switch strings.ToUpper(strings.TrimSpace(eventCode)) {
	case EventManualDataArrived:
		source, _ := data["source_name"].(string)
		if strings.TrimSpace(source) == "" {
			source = "chưa rõ nguồn"
		}
		return "Có data mới cho bạn chia thủ công", fmt.Sprintf("Nguồn: %s", source)
	case EventAutoDataDistributed:
		total := int64(1)
		switch v := data["lead_count"].(type) {
		case int64:
			total = v
		case int:
			total = int64(v)
		case float64:
			total = int64(v)
		}
		return fmt.Sprintf("Hệ thống vừa tự động chia %d data", total),
			fmt.Sprintf("Đã phân bố %d data xuống nhánh dưới", total)
	case EventLeadAssignedToMe:
		return "Bạn vừa được nhận 1 data mới", "Gọi ngay trong 5 phút vàng"
	case EventSLAComplianceAlert:
		return "Data cảnh báo vượt hạn SLA", "Kiểm tra và xử lý ngay để không bị thu hồi"
	case EventLeadReclaimedToPool:
		return "Data bị hệ thống thu hồi về kho", "Data đã trở về kho số"
	case EventPoolCooldownEnded:
		return "Hết thời gian chờ ở kho số", "Bạn có thể nhận data từ kho số"
	case EventUserPendingApproval:
		return "Có hồ sơ nhân sự chờ duyệt", "Vào màn hình duyệt hồ sơ để xử lý"
	case EventPasswordSetupRequired:
		name, _ := data["full_name"].(string)
		if strings.TrimSpace(name) == "" {
			name = "bạn"
		}
		return "Hồ sơ của bạn đã được phê duyệt",
			fmt.Sprintf("%s, hãy đặt mật khẩu để đăng nhập bằng email hoặc bằng Google", name)
	default:
		title := "Có sự kiện mới"
		return title, title
	}
}

// distinctStrings lấy các giá trị khác nhau của một trường trong danh sách sự kiện.
//
// Kết quả được sắp xếp để nội dung thông báo ổn định giữa các vòng gom, tránh
// việc cùng một tập sự kiện sinh ra hai thông báo khác nhau.
func distinctStrings(events []map[string]any, field string) []string {
	seen := make(map[string]struct{}, len(events))
	out := make([]string, 0, len(events))
	for _, e := range events {
		v, ok := e[field].(string)
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
