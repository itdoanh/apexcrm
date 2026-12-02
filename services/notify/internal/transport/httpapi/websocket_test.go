package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/platform/wshub"
	"github.com/gorilla/websocket"
)

// dựngRouterWebSocket dựng router thật của Trung tâm Thông báo.
//
// Dùng `NewRouter` (không phải `newRouter` trong helper_test.go) để test
// đúng cấu hình route như lúc chạy thật.
func dựngRouterWebSocket(t *testing.T) (*httptest.Server, *wshub.Hub) {
	t.Helper()
	h, _ := thiếtLập(t)
	hub := wshub.New(testLogger())

	router := NewRouter(h, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}, testLogger(), hub, nil)

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, hub
}

// TestRouteWebSocketKhongYeuCauHeaderAuthorization bao ve kenh thong bao
// thoi gian thuc.
//
// Trinh duyet khong cho gui header `Authorization` trong yeu cau WebSocket
// (RFC 6455), nen token phai di qua header duoc phep la
// `Sec-WebSocket-Protocol`. Neu route WebSocket bi boc `auth()` (middleware
// yeu cau header Bearer) thi moi ket noi deu tra 401 va kenh thong bao khong
// bao gio chay duoc.
//
// Test nay goi route that cua router qua server that, khong phai handler
// rieng. Dung server that vi WebSocket upgrade can `http.Hijacker`, ma
// `httptest.ResponseRecorder` khong ho tro.
func TestRouteWebSocketKhongYeuCauHeaderAuthorization(t *testing.T) {
	srv, hub := dựngRouterWebSocket(t)

	const userID = "01a22b72-1111-2222-3333-444455556666"
	token := sinhToken(t, userID, 3, "t1.d2.d3", "SALES")

	// Ket noi WebSocket giong nhu trinh duyet gui: khong co header
	// `Authorization`, token nam trong header `Sec-WebSocket-Protocol`.
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws/notify"
	dialer := websocket.Dialer{Subprotocols: []string{token}}
	conn, resp, err := dialer.Dial(url, nil)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("bắt tay WebSocket lỗi (HTTP %d): %v", status, err)
	}
	defer conn.Close()

	// Server phai tra lai dung subprotocol da gui, neu khong trinh duyet se
	// huy ket noi (RFC 6455 §4.1).
	if got := conn.Subprotocol(); got != token {
		t.Errorf("subprotocol tra ve = %q, mong doi %q", got, token)
	}

	// Ket noi thanh cong thi hub phai giu phien cua nguoi dung nay.
	//
	// Khong the cho client doi khung hinh duoc ngay: server chi gui ping sau
	// 25 giay, va ping la control frame nen `ReadMessage` khong tra ve.
	// `OnlineCount` la bang chung truc tiep rang hub da nhan phien.
	deadline := time.Now().Add(5 * time.Second)
	for hub.OnlineCount(userID) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("bắt tay thành công nhưng hub không giữ phiên của người dùng")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestRouteWebSocketKhongNhanTokenTrongQueryString bao ve kenh WebSocket khong
// chap nhan access token trong query string.
//
// Ly do: dong yeu cau — ca query string — bi ghi vao log cua moi tang
// trung gian, ke ca `error_log` cua Nginx khi upstream loi. `access_log off`
// khong chan duoc `error_log`. Access token nam trong query string se bi luu
// tren dia.
//
// Query string van duoc chap nhan de tuong thich nguoc cho client khong phai
// trinh duyet (script kiem chung), nhung duong chinh la header.
func TestRouteWebSocketKhongNhanTokenTrongQueryString(t *testing.T) {
	srv, _ := dựngRouterWebSocket(t)

	const userID = "01a22b72-1111-2222-3333-444455556666"
	token := sinhToken(t, userID, 3, "t1.d2.d3", "SALES")

	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws/notify?token=" + token
	conn, resp, err := websocket.DefaultDialer.Dial(url, nil)
	if err == nil {
		conn.Close()
		t.Fatal("token trong query string không được nâng cấp kết nối")
	}
	if resp == nil {
		t.Fatalf("không nhận được phản hồi HTTP: %v", err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("trả %d, mong đợi 401", resp.StatusCode)
	}
}

// TestRouteWebSocketTuChoiTokenKhongHopLe bao ve xac thuc tren kenh WebSocket.
//
// Kenh WebSocket khong co header Bearer nen phai xac thuc token trong query
// string. Token hong hoac thieu deu phai bi tu choi, khong phai nang cap
// ket noi.
func TestRouteWebSocketTuChoiTokenKhongHopLe(t *testing.T) {
	srv, _ := dựngRouterWebSocket(t)

	cases := []struct {
		name string
		url  string
	}{
		{name: "khong co token", url: "/api/v1/ws/notify"},
		{name: "token khong hop le", url: "/api/v1/ws/notify?token=khong-phai-token-hop-le"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			url := "ws" + strings.TrimPrefix(srv.URL, "http") + tc.url
			conn, resp, err := websocket.DefaultDialer.Dial(url, nil)
			if err == nil {
				conn.Close()
				t.Fatalf("%q lại được nâng cấp kết nối", tc.name)
			}
			if resp == nil {
				t.Fatalf("%q: không nhận được phản hồi HTTP: %v", tc.name, err)
			}
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("trả %d, mong đợi 401", resp.StatusCode)
			}
		})
	}
}
