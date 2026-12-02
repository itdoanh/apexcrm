package service

import (
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// Kiểm tra quyền ở tầng service Lead.
//
// Gateway/BFF đã chặn ở tầng edge theo bản sao quyền trên Valkey hoặc claim
// `caps` trong token. Tuy nhiên service phải tự kiểm tra lại: nếu ai đó gọi
// thẳng service (không qua Gateway) thì chỉ service mới là ranh giới tin
// cậy cuối cùng.
//
// Quy tắc: khi token KHÔNG mang claim `caps` thì không chặn thêm. Lý do:
// token cũ đã phát hành trước khi có cơ chế quyền chi tiết vẫn phải dùng
// được, và người dùng sẽ tự nhận token mới khi làm mới phiên.
//
// Khi token CÓ claim `caps`, quyền phải nằm trong claim và module của nó
// phải đang mở. Nhờ vậy lệnh "tắt phần kinh doanh" của Admin có hiệu lực
// trọn vẹn ở mọi tầng.

// requireCapability kiểm tra người gọi có quyền hành động này hay không.
//
// Quyền không nằm trong claim `caps` thì trả lỗi 403.
func requireCapability(actor domain.Actor, capability string) error {
	if actor.Capabilities == nil {
		return nil
	}
	if actor.Can(capability) {
		return nil
	}
	return fmt.Errorf("không đủ quyền %s: %w", capability, domain.ErrForbidden)
}

// requireAnyCapability kiểm tra người gọi có ít nhất một quyền trong danh sách.
//
// Dùng cho các quyền thay thế nhau: người có `lead.read.all` thì xem được
// lead, không cần `lead.read.branch`.
func requireAnyCapability(actor domain.Actor, capabilities ...string) error {
	if actor.Capabilities == nil {
		return nil
	}
	if actor.CanAny(capabilities...) {
		return nil
	}
	return fmt.Errorf("không đủ quyền %v: %w", capabilities, domain.ErrForbidden)
}

// requireModule kiểm tra module có đang mở hay không.
//
// Dùng cho các thao tác gắn với cả module, ví dụ xem danh sách trạng thái:
// module trạng thái tắt thì không ai xem được, kể cả người có quyền hành
// động riêng.
func requireModule(actor domain.Actor, module string) error {
	if actor.Capabilities == nil {
		return nil
	}
	if actor.Capabilities[module] {
		return nil
	}
	return fmt.Errorf("module %s đang tắt: %w", module, domain.ErrForbidden)
}
