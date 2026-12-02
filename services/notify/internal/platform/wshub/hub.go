// Package wshub hiện thực hub WebSocket của Trung tâm Thông báo.
//
// Theo `docs/07` §5, kênh thông báo dùng namespace `notify`. Hub giữ danh sách
// phiên đang mở theo từng người dùng và đẩy thông báo tới các phiên đó.
//
// Quyết định Q5.1 chọn WebTransport (HTTP/3) kèm WebSocket fallback. Giai đoạn 1
// hiện thực WebSocket, vì đây là lớp nền mà WebTransport sẽ dùng lại.
package wshub

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/gorilla/websocket"
)

const (
	// Namespace là tên kênh của giao thức thông báo.
	Namespace = "notify"
	// writeWait là thời gian chờ ghi một khung hình ra socket.
	writeWait = 10 * time.Second
	// pongWait là thời gian chờ khung pong từ client.
	pongWait = 60 * time.Second
	// pingPeriod là chu kỳ gửi ping. Phải ngắn hơn pongWait.
	pingPeriod = 25 * time.Second
	// maxMessageSize giới hạn kích thước khung hình client gửi lên.
	maxMessageSize = 4096
)

// EventKind là loại sự kiện gửi tới client.
type EventKind string

// Các loại sự kiện của kênh thông báo.
const (
	// EventNotificationCreated là thông báo mới tới.
	EventNotificationCreated EventKind = "notif:created"
	// EventUnreadCount là bộ đếm chưa đọc mới.
	EventUnreadCount EventKind = "notif:unread_count"
	// EventPong là phản hồi heartbeat.
	EventPong EventKind = "notif:pong"
)

// Envelope là gói tin gửi tới client.
type Envelope struct {
	// Namespace là kênh của giao thức.
	Namespace string `json:"namespace"`
	// Kind là loại sự kiện.
	Kind EventKind `json:"kind"`
	// Data là nội dung sự kiện.
	Data any `json:"data"`
}

// Session là một kết nối WebSocket của một người dùng.
type Session struct {
	// UserID là người sở hữu phiên.
	UserID string
	conn   *websocket.Conn
	send   chan []byte
	hub    *Hub
	once   sync.Once
}

// Hub giữ các phiên WebSocket theo người dùng.
type Hub struct {
	mu       sync.RWMutex
	sessions map[string]map[*Session]struct{}
	logger   *slog.Logger
	// upgrader nâng cấp HTTP request thành WebSocket.
	upgrader websocket.Upgrader
}

// New tạo hub rỗng.
func New(logger *slog.Logger) *Hub {
	return &Hub{
		sessions: make(map[string]map[*Session]struct{}),
		logger:   logger,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			// Kiểm tra Origin ở tầng trên: xác thực Bearer token đã làm chặn
			// truy cập trái phép, và các client web của cùng hệ thống dùng
			// nhiều origin khác nhau khi chạy trên nhiều môi trường.
			CheckOrigin: func(*http.Request) bool { return true },
		},
	}
}

// ServeHTTP nâng cấp kết nối thành WebSocket và đăng ký phiên.
//
// Người dùng đã được xác thực bằng access token ở handler trước khi tới đây.
//
// `subprotocol` là giá trị header `Sec-WebSocket-Protocol` mà client đã gửi.
// Hub trả lại đúng giá trị này trong phản hồi 101, vì RFC 6455 §4.1 yêu cầu
// server phải chọn một subprotocol từ danh sách client gửi; nếu không trả,
// trình duyệt đóng kết nối ngay.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request, userID string, subprotocol string) {
	// Header phản hồi riêng cho `Upgrade`, vì thư viện WebSocket tự ghi dòng
	// phản hồi 101 ra socket đã chiếm quyền, không dùng `w.Header()`.
	responseHeader := http.Header{}
	if subprotocol != "" {
		responseHeader.Set("Sec-WebSocket-Protocol", subprotocol)
	}
	conn, err := h.upgrader.Upgrade(w, r, responseHeader)
	if err != nil {
		// Đã ghi phản hồi lỗi bởi thư viện WebSocket.
		h.logger.WarnContext(r.Context(), "nâng cấp WebSocket thất bại", "error", err)
		return
	}
	s := &Session{
		UserID: userID,
		conn:   conn,
		send:   make(chan []byte, 64),
		hub:    h,
	}
	h.register(s)
	go s.writePump()
	s.readPump()
}

// register thêm một phiên vào danh sách.
func (h *Hub) register(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sessions[s.UserID] == nil {
		h.sessions[s.UserID] = make(map[*Session]struct{})
	}
	h.sessions[s.UserID][s] = struct{}{}
}

// unregister gỡ một phiên khỏi danh sách.
func (h *Hub) unregister(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.sessions[s.UserID]
	if set == nil {
		return
	}
	delete(set, s)
	if len(set) == 0 {
		delete(h.sessions, s.UserID)
	}
}

// PushToUser gửi một thông báo tới tất cả phiên đang mở của người nhận.
//
// Hàm này hiện thực cổng `service.PushSender`.
func (h *Hub) PushToUser(userID string, n domain.Notification) error {
	payload, err := json.Marshal(Envelope{
		Namespace: Namespace,
		Kind:      EventNotificationCreated,
		Data:      n,
	})
	if err != nil {
		return err
	}
	h.mu.RLock()
	sessions := make([]*Session, 0, len(h.sessions[userID]))
	for s := range h.sessions[userID] {
		sessions = append(sessions, s)
	}
	h.mu.RUnlock()

	for _, s := range sessions {
		s.enqueue(payload)
	}
	return nil
}

// PushUnreadCount gửi bộ đếm chưa đọc mới tới các phiên của người dùng.
func (h *Hub) PushUnreadCount(userID string, counts domain.UnreadCounts) {
	payload, err := json.Marshal(Envelope{
		Namespace: Namespace,
		Kind:      EventUnreadCount,
		Data:      counts,
	})
	if err != nil {
		return
	}
	h.mu.RLock()
	sessions := make([]*Session, 0, len(h.sessions[userID]))
	for s := range h.sessions[userID] {
		sessions = append(sessions, s)
	}
	h.mu.RUnlock()
	for _, s := range sessions {
		s.enqueue(payload)
	}
}

// OnlineCount trả số phiên đang mở của một người dùng.
func (h *Hub) OnlineCount(userID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.sessions[userID])
}

// enqueue đưa khung hình vào hàng đợi gửi. Hàng đợi đầy nghĩa là client chậm,
// phiên đó bị đóng vì không thể nhận kịp.
func (s *Session) enqueue(payload []byte) {
	select {
	case s.send <- payload:
	default:
		s.close()
	}
}

// close đóng phiên đúng một lần.
func (s *Session) close() {
	s.once.Do(func() {
		close(s.send)
	})
}

// readPump đọc khung hình từ client và giữ kết nối sống.
//
// Client gửi lệnh ping để giữ kết nối; mọi khung hình khác bị bỏ qua.
func (s *Session) readPump() {
	defer func() {
		s.hub.unregister(s)
		s.close()
		_ = s.conn.Close()
	}()

	s.conn.SetReadLimit(maxMessageSize)
	_ = s.conn.SetReadDeadline(time.Now().Add(pongWait))
	s.conn.SetPongHandler(func(string) error {
		return s.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		_, msg, err := s.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				s.hub.logger.WarnContext(context.Background(), "đóng WebSocket không mong muốn",
					"user_id", s.UserID, "error", err)
			}
			return
		}
		_ = s.conn.SetReadDeadline(time.Now().Add(pongWait))
		if isPing(msg) {
			if err := s.writeControl(websocket.PongMessage, nil); err != nil {
				return
			}
		}
	}
}

// writePump gửi khung hình trong hàng đợi tới client và giữ kết nối sống bằng ping.
func (s *Session) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = s.conn.Close()
	}()
	for {
		select {
		case payload, ok := <-s.send:
			if !ok {
				_ = s.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := s.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		case <-ticker.C:
			if err := s.writeControl(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// writeControl gửi một khung hình điều khiển.
func (s *Session) writeControl(kind int, data []byte) error {
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return s.conn.WriteMessage(kind, data)
}

// isPing cho biết khung hình client gửi lên có phải lệnh ping không.
func isPing(msg []byte) bool {
	var env Envelope
	if err := json.Unmarshal(msg, &env); err != nil {
		return false
	}
	return env.Namespace == Namespace && env.Kind == "notif:ping"
}

// ErrHubClosed báo hub đã đóng, không còn nhận phiên mới.
var ErrHubClosed = errors.New("hub thông báo đã đóng")
