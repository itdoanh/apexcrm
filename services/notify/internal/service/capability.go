package service

import (
	"fmt"

	"github.com/apexfintech/crm/services/notify/internal/domain"
)

// Kiểm tra quyền ở tầng service Thông báo.
//
// Gateway/BFF đã chặn ở tầng edge theo bản sao quyền trên Valkey hoặc claim
// `caps` trong token. Tuy nhiên service phải tự kiểm tra lại: nếu ai đó gọi
// thẳng service (không qua Gateway) thì chỉ service mới là ranh giới tin
// cậy cuối cùng.
//
// Quy tắc: khi token KHÔNG mang claim `caps` thì không chặn thêm. Lý do:
// token cũ đã phát hành trước khi có cơ chế quyền chi tiết vẫn phải dùng
// được, và người dùng sẽ tự nhận token mới khi làm mới phiên.

// requireCapability kiểm tra người gọi có quyền hành động này hay không.
//
// Quyền không nằm trong claim `caps` thì trả lỗi 403.
func requireCapability(a domain.Actor, capability string) error {
	if a.Capabilities == nil {
		return nil
	}
	if a.Can(capability) {
		return nil
	}
	return fmt.Errorf("không đủ quyền %s: %w", capability, domain.ErrForbidden)
}
