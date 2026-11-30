package httpapi

import (
	"net/http"
	"strings"

	"github.com/apexfintech/crm/services/notify/internal/platform/wshub"
)

// WebSocket trả về handler nâng cấp kết nối thành WebSocket cho hub.
//
// Client truyền access token qua query string `token`, vì trình duyệt không cho
// gửi header `Authorization` trong yêu cầu WebSocket. Token vẫn được xác minh
// bằng cùng bộ xác minh JWT như các endpoint khác.
func (h *Handler) WebSocket(hub *wshub.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(r.URL.Query().Get("token"))
		if raw == "" {
			// Một số client gửi token qua header Sec-WebSocket-Protocol.
			raw = strings.TrimSpace(r.Header.Get("Sec-WebSocket-Protocol"))
		}
		if raw == "" {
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
		hub.ServeHTTP(w, r, actor.UserID)
	}
}
