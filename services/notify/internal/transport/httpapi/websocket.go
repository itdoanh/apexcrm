package httpapi

import (
	"net/http"
	"strings"

	"github.com/apexfintech/crm/services/notify/internal/platform/wshub"
)

// WebSocket trả về handler nâng cấp kết nối thành WebSocket cho hub.
//
// Client truyền access token qua header `Sec-WebSocket-Protocol`.
//
// Vì sao không dùng query string `?token=`:
//
// Trình duyệt không cho gửi header `Authorization` trong yêu cầu WebSocket
// (RFC 6455 chỉ cho phép một số header định sẵn), nên token phải đi qua một
// header được phép. `Sec-WebSocket-Protocol` là lựa chọn đúng: nó nằm ngoài
// dòng yêu cầu, nên không bị ghi vào access log hay error log của reverse
// proxy. Query string thì bị ghi vào cả hai, và `access_log off` không chặn
// được `error_log`.
func (h *Handler) WebSocket(hub *wshub.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := subprotocolToken(r)
		if !ok {
			writeError(w, h.logger, r, ErrSessionInvalid)
			return
		}
		actor, err := h.tokens.ParseActor(raw)
		if err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		if err := actor.Authorize(); err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		// Trả lại subprotocol đã nhận, để trình duyệt chấp nhận kết nối.
		hub.ServeHTTP(w, r, actor.UserID, raw)
	}
}

// subprotocolToken lấy token từ header `Sec-WebSocket-Protocol`.
//
// Header này là danh sách subprotocol phân tách bằng dấu phẩy (RFC 6455
// §4.1). Hệ thống dùng đúng một giá trị: chính là access token.
//
// Xem `services/gateway-bff/internal/domain/route.go` (`TokenInSubprotocol`)
// để hiểu vì sao không dùng query string.
func subprotocolToken(r *http.Request) (string, bool) {
	token := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Protocol"))
	return token, token != ""
}
