package domain

import (
	"errors"
	"testing"
)

// TestCheckAdminToken kiem tra loai token phu hop voi route.
//
// Tai khoan System Admin nam ngoai cay to chuc (`yeucau.md` §2.1), nen token
// cua no khong duoc goi route nghiep vu va token nghiep vu khong duoc goi
// route quan tri. Test nay kiem tra ca hai chieu.
func TestCheckAdminToken(t *testing.T) {
	routeAdmin := Route{Prefix: "/api/v1/admin/me", RequireAdmin: true}
	routeShared := Route{Prefix: "/api/v1/leads"}

	if err := routeAdmin.CheckAdminToken(true); err != nil {
		t.Errorf("token quan tri goi route quan tri phai duoc phep, nhan %v", err)
	}
	if err := routeAdmin.CheckAdminToken(false); !errors.Is(err, ErrAdminForbidden) {
		t.Errorf("token nghiep vu goi route quan tri phai bi chan, nhan %v", err)
	}
	// Token quan tri khong co quyen nghiep vu nao ca.
	if err := routeShared.CheckAdminToken(true); !errors.Is(err, ErrAdminForbidden) {
		t.Errorf("token quan tri goi route nghiep vu phai bi chan, nhan %v", err)
	}
	if err := routeShared.CheckAdminToken(false); err != nil {
		t.Errorf("token nghiep vu goi route nghiep vu phai duoc phep, nhan %v", err)
	}
}

// TestRouteAdminChiChapNhanTokenQuanTri bao ve bang dinh tuyen thieu.
//
// Neu route quan tri khong danh dau RequireAdmin, token cua nhan vien nghiep vu
// (vi du CEO) se goi duoc endpoint quan tri he thong — trai yeu cau tach
// ban danh tinh.
func TestRouteAdminChiChapNhanTokenQuanTri(t *testing.T) {
	var spec *RouteSpec
	for i := range RouteSpecs {
		if RouteSpecs[i].Prefix == "/api/v1/admin" {
			spec = &RouteSpecs[i]
			break
		}
	}
	if spec == nil {
		t.Fatal("bang dinh tuyen thieu route /api/v1/admin")
	}
	if !spec.RequireAdmin {
		t.Error("route quan tri phai danh dau RequireAdmin")
	}
	if spec.Public {
		t.Error("route quan tri khong duoc cong khai")
	}
}

// TestRouteDangNhapQuanTriLaCongKhai bao ve buoc dang nhap.
//
// Nguoi dung chua co token khi dang nhap, nen route dang nhap quan tri phai
// cong khai. Neu khong, moi luong dang nhap quan tri deu that bai.
func TestRouteDangNhapQuanTriLaCongKhai(t *testing.T) {
	var spec *RouteSpec
	for i := range RouteSpecs {
		if RouteSpecs[i].Prefix == "/api/v1/admin/auth/login" {
			spec = &RouteSpecs[i]
			break
		}
	}
	if spec == nil {
		t.Fatal("bang dinh tuyen thieu route /api/v1/admin/auth/login")
	}
	if !spec.Public {
		t.Error("route dang nhap quan tri phai cong khai")
	}
}

// TestBuildRoutesTruyenCungRequireAdmin kiem tra co gian bang dinh tuyen thieu.
func TestBuildRoutesTruyenCungRequireAdmin(t *testing.T) {
	routes := BuildRoutes([]RouteSpec{
		{Prefix: "/api/v1/admin", Service: "iam", RequireAdmin: true},
		{Prefix: "/api/v1/leads", Service: "leads"},
	}, map[string]string{"iam": "iam:8081", "leads": "leads:8082"})

	if len(routes) != 2 {
		t.Fatalf("dung %d route, mong doi 2", len(routes))
	}
	if !routes[0].RequireAdmin {
		t.Error("route quan tri phai giu co RequireAdmin khi dung ra")
	}
	if routes[1].RequireAdmin {
		t.Error("route nghiep vu khong duoc yeu cau token quan tri")
	}
}

// TestRouteAdminKhongChongTokenNghiepVu kiem tra route nghiep vu van dung
// cho ca hai cong, ke ca khi token la token quan tri.
//
// Token quan tri khong thuoc cay to chuc, nen no khong duoc goi route cua
// nhan vien nghiep vu. Route nghiep vu o bang dinh tuyen thieu khong gioi han
// cong, nhung gateway van phai chan token quan tri o tang xac thuc.
func TestRouteAdminKhongChongTokenNghiepVu(t *testing.T) {
	router, err := NewRouter(BuildRoutes(RouteSpecs, map[string]string{
		"iam": "iam:8081", "leads": "leads:8082", "notify": "notify:8083",
	}))
	if err != nil {
		t.Fatalf("tao router: %v", err)
	}

	route, err := router.Match("/api/v1/leads", "GET")
	if err != nil {
		t.Fatalf("Match loi: %v", err)
	}
	if route.RequireAdmin {
		t.Error("route nghiep vu khong duoc yeu cau token quan tri")
	}
}
