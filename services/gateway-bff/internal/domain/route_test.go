package domain

import (
	"errors"
	"testing"
)

func TestRouterMatchChonDungService(t *testing.T) {
	router, err := NewRouter([]Route{
		{Prefix: "/api/v1/leads", Upstream: Upstream{Name: "leads", Address: "leads:8082"}},
		{Prefix: "/api/v1/users", Upstream: Upstream{Name: "iam", Address: "iam:8081"}, Portal: PortalAdmin},
	})
	if err != nil {
		t.Fatalf("tạo router: %v", err)
	}

	cases := []struct {
		path    string
		method  string
		want    string
		wantErr bool
	}{
		{path: "/api/v1/leads", method: "GET", want: "leads"},
		{path: "/api/v1/leads/01a22b72-1111-2222-3333-444455556666", method: "GET", want: "leads"},
		{path: "/api/v1/leads/sources", method: "GET", want: "leads"},
		{path: "/api/v1/users", method: "GET", want: "iam"},
		{path: "/api/v1/users/abc", method: "GET", want: "iam"},
		// Ranh giới segment: `/api/v1/leads-abc` KHÔNG được khớp `/api/v1/leads`.
		{path: "/api/v1/leads-abc", method: "GET", wantErr: true},
		{path: "/api/v1/khong-ton-tai", method: "GET", wantErr: true},
		{path: "/", method: "GET", wantErr: true},
	}

	for _, tc := range cases {
		route, err := router.Match(tc.path, tc.method)
		if tc.wantErr {
			if !errors.Is(err, ErrNoUpstream) {
				t.Errorf("Match(%q) = %v, mong đợi lỗi ErrNoUpstream", tc.path, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("Match(%q) lỗi: %v", tc.path, err)
			continue
		}
		if route.Upstream.Name != tc.want {
			t.Errorf("Match(%q) chọn service %q, mong đợi %q", tc.path, route.Upstream.Name, tc.want)
		}
	}
}

// TestMatchPhanBietTheoMethod bao ve phan tach doc/ghi cung mot tien to.
//
// `/api/v1/distribution` co hai route: GET cho moi cong (nhan vien CRM xem
// chinh sach dang ap dung), POST/DELETE chi cho cong Admin. Neu router khong
// kiem tra method, route Admin se "an" route doc va nhan vien CRM bi chan.
func TestMatchPhanBietTheoMethod(t *testing.T) {
	router, err := NewRouter([]Route{
		{Prefix: "/api/v1/distribution", Upstream: Upstream{Name: "iam"}, Methods: []string{"GET"}},
		{Prefix: "/api/v1/distribution", Upstream: Upstream{Name: "iam"}, Portal: PortalAdmin},
	})
	if err != nil {
		t.Fatalf("tạo router: %v", err)
	}

	read, err := router.Match("/api/v1/distribution/policies", "GET")
	if err != nil {
		t.Fatalf("Match GET lỗi: %v", err)
	}
	if read.Portal != "" {
		t.Errorf("GET phải dùng chung cho mọi cổng, nhận portal %q", read.Portal)
	}

	write, err := router.Match("/api/v1/distribution/policies", "POST")
	if err != nil {
		t.Fatalf("Match POST lỗi: %v", err)
	}
	if write.Portal != PortalAdmin {
		t.Errorf("POST phải chỉ dành cho cổng Admin, nhận portal %q", write.Portal)
	}

	if _, err := router.Match("/api/v1/distribution/policies", "DELETE"); err != nil {
		t.Errorf("DELETE phải khớp route Admin: %v", err)
	}
}

func TestCheckPortal(t *testing.T) {
	routeAdmin := Route{Prefix: "/api/v1/users", Portal: PortalAdmin}
	routeShared := Route{Prefix: "/api/v1/leads"}

	if err := routeAdmin.CheckPortal(PortalAdmin); err != nil {
		t.Errorf("cổng Admin gọi route Admin phải được phép, nhận %v", err)
	}
	if err := routeAdmin.CheckPortal(PortalCRM); !errors.Is(err, ErrPortalForbidden) {
		t.Errorf("cổng Business gọi route Admin phải bị chặn, nhận %v", err)
	}
	if err := routeShared.CheckPortal(PortalCRM); err != nil {
		t.Errorf("route dùng chung phải cho phép mọi cổng, nhận %v", err)
	}
	if err := routeShared.CheckPortal(PortalAdmin); err != nil {
		t.Errorf("route dùng chung phải cho phép mọi cổng, nhận %v", err)
	}
}

func TestNewRouterTuChoiDanhSachRong(t *testing.T) {
	if _, err := NewRouter(nil); err == nil {
		t.Fatal("NewRouter(nil) phải trả lỗi")
	}
}

func TestBuildRoutesGanDungDiaChiVaXacThuc(t *testing.T) {
	addresses := map[string]string{
		"iam":   "iam:8081",
		"leads": "leads:8082",
	}
	routes := BuildRoutes([]RouteSpec{
		{Prefix: "/api/v1/auth/google", Service: "iam", Public: true},
		{Prefix: "/api/v1/leads", Service: "leads"},
		{Prefix: "/api/v1/users", Service: "iam", Portal: PortalAdmin},
		{Prefix: "/api/v1/chua-cau-hinh", Service: "khong-co"},
	}, addresses)

	if len(routes) != 4 {
		t.Fatalf("dựng %d route, mong đợi 4", len(routes))
	}

	if routes[0].RequireAuth {
		t.Error("route công khai không được bắt buộc xác thực")
	}
	if !routes[1].RequireAuth {
		t.Error("route thường phải bắt buộc xác thực")
	}
	if routes[1].Upstream.Address != "leads:8082" {
		t.Errorf("địa chỉ route = %q, mong đợi %q", routes[1].Upstream.Address, "leads:8082")
	}
	if routes[2].Portal != PortalAdmin {
		t.Errorf("portal route = %q, mong đợi %q", routes[2].Portal, PortalAdmin)
	}
	if routes[3].Upstream.Address != "" {
		t.Errorf("service không cấu hình phải có địa chỉ rỗng, nhận %q", routes[3].Upstream.Address)
	}
}

// TestRouteSpecsPhuDongTatCaaDichVu là bảo vệ chống hồi quy: mỗi service có
// mặt trong bảng định tuyến phải có mặt trong danh sách địa chỉ mà Gateway
// đọc từ biến môi trường.
//
// Nếu ai đó thêm một service mới vào bảng định tuyến mà quên thêm biến môi
// trường, Gateway sẽ trả 503 cho mọi route tới service đó. Test này bắt được
// lỗi đó lúc chạy `go test`, không phải lúc chạy thật.
func TestRouteSpecsPhuDongTatCaaDichVu(t *testing.T) {
	dichVuDuocHoTro := map[string]bool{
		"iam":    true,
		"leads":  true,
		"notify": true,
	}

	for _, spec := range RouteSpecs {
		if !dichVuDuocHoTro[spec.Service] {
			t.Errorf("route %q dùng service %q chưa được hỗ trợ cấu hình địa chỉ",
				spec.Prefix, spec.Service)
		}
	}
}

// TestRouteWebSocketNhanTokenTrongSubprotocol bao ve kenh thong bao thoi gian thuc.
//
// Trinh duyet khong cho gui header `Authorization` trong yeu cau WebSocket
// (RFC 6455), nen token phai di qua header duoc phep la
// `Sec-WebSocket-Protocol`. Neu route nay khong bat co `TokenInSubprotocol`,
// Gateway se tra 401 cho moi ket noi WebSocket va kenh thong bao thoi gian
// thuc khong bao gio chay duoc.
//
// Token KHONG duoc truyen trong query string `?token=`: dong yeu cau bi ghi vao
// log cua reverse proxy (ke ca `error_log` cua Nginx), nen access token se bi
// luu tren dia.
func TestRouteWebSocketNhanTokenTrongSubprotocol(t *testing.T) {
	var wsSpec *RouteSpec
	for i := range RouteSpecs {
		if RouteSpecs[i].Prefix == "/api/v1/ws" {
			wsSpec = &RouteSpecs[i]
			break
		}
	}

	if wsSpec == nil {
		t.Fatal("bảng định tuyến thiếu route /api/v1/ws")
	}
	if !wsSpec.TokenInSubprotocol {
		t.Error("route WebSocket phải bật TokenInSubprotocol để đọc token từ header Sec-WebSocket-Protocol")
	}

	routes := BuildRoutes([]RouteSpec{*wsSpec}, map[string]string{"notify": "notify:8083"})
	if len(routes) != 1 {
		t.Fatalf("dựng %d route, mong đợi 1", len(routes))
	}
	if !routes[0].TokenInSubprotocol {
		t.Error("route WebSocket dựng ra phải giữ cờ TokenInSubprotocol")
	}
	if !routes[0].RequireAuth {
		t.Error("route WebSocket vẫn phải yêu cầu xác thực")
	}
}

// TestRouteLamMoiPhienLaCongKhai bao ve luong xoay vong refresh token.
//
// Client goi `/api/v1/session/refresh` khi access token da het han. Client
// khong gui access token (da het han roi), chi gui refresh token trong cookie
// HttpOnly. Neu route nay bat buoc xac thuc Bearer token, moi luong lam moi
// phi se that bai va nguoi dung phai dang nhap lai.
func TestRouteLamMoiPhienLaCongKhai(t *testing.T) {
	var spec *RouteSpec
	for i := range RouteSpecs {
		if RouteSpecs[i].Prefix == "/api/v1/session/refresh" {
			spec = &RouteSpecs[i]
			break
		}
	}
	if spec == nil {
		t.Fatal("bang dinh tuyen thieu route /api/v1/session/refresh")
	}
	if !spec.Public {
		t.Error("route lam moi phien phai cong khai: client gui refresh token, khong gui access token")
	}

	routes := BuildRoutes([]RouteSpec{*spec}, map[string]string{"iam": "iam:8081"})
	if len(routes) != 1 {
		t.Fatalf("dung %d route, mong doi 1", len(routes))
	}
	if routes[0].RequireAuth {
		t.Error("route lam moi phien dung ra khong duoc bat buoc xac thuc")
	}
	if routes[0].Upstream.Address != "iam:8081" {
		t.Errorf("dia chi route = %q, mong doi iam:8081", routes[0].Upstream.Address)
	}
}
