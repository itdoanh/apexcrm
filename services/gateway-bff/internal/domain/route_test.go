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
		want    string
		wantErr bool
	}{
		{path: "/api/v1/leads", want: "leads"},
		{path: "/api/v1/leads/01a22b72-1111-2222-3333-444455556666", want: "leads"},
		{path: "/api/v1/leads/sources", want: "leads"},
		{path: "/api/v1/users", want: "iam"},
		{path: "/api/v1/users/abc", want: "iam"},
		// Ranh giới segment: `/api/v1/leads-abc` KHÔNG được khớp `/api/v1/leads`.
		{path: "/api/v1/leads-abc", wantErr: true},
		{path: "/api/v1/khong-ton-tai", wantErr: true},
		{path: "/", wantErr: true},
	}

	for _, tc := range cases {
		route, err := router.Match(tc.path)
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
