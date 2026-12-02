package repository_test

import (
	"context"
	"testing"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// TestTokenVersion_HoSoMoiCoGiaTriBanDau kiểm tra hồ sơ mới có
// `token_version` bằng 0, tức là chưa từng bị thu hồi phiên.
func TestTokenVersion_HoSoMoiCoGiaTriBanDau(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)

	if ceo.TokenVersion != 0 {
		t.Errorf("CEO mới phải có token_version = 0, nhận %d", ceo.TokenVersion)
	}

	nodeKD, err := svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút KD: %v", err)
	}
	nv := dungNhanVienChoCho(t, svc, ceo, nodeKD, "nv@apex.test")
	if nv.TokenVersion != 0 {
		t.Errorf("hồ sơ mới đăng ký phải có token_version = 0, nhận %d", nv.TokenVersion)
	}
}

// TestTokenVersion_NghiViecTangMotLan kiểm tra `token_version` tăng đúng 1
// khi HR cho nhân viên nghỉ việc.
//
// Đây là yêu cầu của `yeucau.md` §5.4: tăng `token_version` để đá văng phiên
// làm việc trong vòng dưới 1 giây.
func TestTokenVersion_NghiViecTangMotLan(t *testing.T) {
	svc, pool, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút KD: %v", err)
	}
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	if nv.TokenVersion != 0 {
		t.Fatalf("nhân viên đang hoạt động phải có token_version = 0, nhận %d", nv.TokenVersion)
	}

	ban, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID})
	if err != nil {
		t.Fatalf("HR cho nghỉ việc: %v", err)
	}
	if ban.TokenVersion != 1 {
		t.Errorf("sau khi nghỉ việc token_version phải bằng 1, nhận %d", ban.TokenVersion)
	}

	// Giá trị phải được ghi trong PostgreSQL, không chỉ trong kết quả trả về.
	var trongDB int64
	if err := pool.QueryRow(ctx,
		`SELECT token_version FROM users WHERE id = $1::uuid`, nv.ID,
	).Scan(&trongDB); err != nil {
		t.Fatalf("đọc token_version trong DB: %v", err)
	}
	if trongDB != 1 {
		t.Errorf("token_version trong DB phải bằng 1, nhận %d", trongDB)
	}
}

// TestTokenVersion_TaiTuyenDungTangThemMotLan kiểm tra tái tuyển dụng cũng
// tăng `token_version`.
//
// Điểm dễ sót: nếu không tăng, token đã phát trước khi nghỉ việc sẽ sống
// lại, vì Gateway chỉ từ chối token có claim nhỏ hơn giá trị đang hiệu lực.
func TestTokenVersion_TaiTuyenDungTangThemMotLan(t *testing.T) {
	svc, pool, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút KD: %v", err)
	}
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	if _, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID}); err != nil {
		t.Fatalf("cho nghỉ việc: %v", err)
	}

	moLai, err := svc.Reactivate(ctx, service.ReactivateInput{
		ActorID: hr.ID, TargetID: nv.ID, Level: 6, DepartmentFunction: domain.DepartmentSales,
	})
	if err != nil {
		t.Fatalf("tái tuyển dụng: %v", err)
	}
	if moLai.TokenVersion != 2 {
		t.Errorf("sau tái tuyển dụng token_version phải bằng 2, nhận %d", moLai.TokenVersion)
	}

	var trongDB int64
	if err := pool.QueryRow(ctx,
		`SELECT token_version FROM users WHERE id = $1::uuid`, nv.ID,
	).Scan(&trongDB); err != nil {
		t.Fatalf("đọc token_version trong DB: %v", err)
	}
	if trongDB != 2 {
		t.Errorf("token_version trong DB phải bằng 2, nhận %d", trongDB)
	}
}

// TestTokenVersion_DieuChuyenKhongTangKiemChuyenNguoiDung kiểm tra điều
// chuyển nội bộ không làm thay đổi `token_version`.
//
// Nhân sự vẫn đang hoạt động, nên không có lý do thu hồi phiên đang làm việc.
func TestTokenVersion_DieuChuyenKhongTangKiemChuyenNguoiDung(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút KD: %v", err)
	}
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	chuyen, err := svc.TransferUser(ctx, service.TransferInput{
		ActorID: hr.ID, TargetID: nv.ID, NodeID: nodeKD.ID, Level: 5,
		DepartmentFunction: domain.DepartmentSales,
	})
	if err != nil {
		t.Fatalf("điều chuyển nhân sự: %v", err)
	}
	if chuyen.TokenVersion != 0 {
		t.Errorf("điều chuyển không được thay đổi token_version, nhận %d", chuyen.TokenVersion)
	}
}

// TestTokenVersion_SaveUserKhongGhiDeKetQuaTang kiểm tra `SaveUser` không ghi
// đè `token_version`.
//
// Nếu `SaveUser` ghi giá trị đọc từ DB thì có thể ghi đè mất kết quả của một
// lần tăng đã diễn ra trong cùng transaction.
func TestTokenVersion_SaveUserKhongGhiDeKetQuaTang(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút KD: %v", err)
	}
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	if _, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID}); err != nil {
		t.Fatalf("cho nghỉ việc: %v", err)
	}
	// Tái tuyển dụng chạy sau Deactivate: `SaveUser` ghi hồ sơ với giá trị
	// `token_version` cũ đọc từ DB. Nếu `SaveUser` ghi cột này, kết quả tăng
	// sẽ bị mất.
	moLai, err := svc.Reactivate(ctx, service.ReactivateInput{
		ActorID: hr.ID, TargetID: nv.ID, Level: 6, DepartmentFunction: domain.DepartmentSales,
	})
	if err != nil {
		t.Fatalf("tái tuyển dụng: %v", err)
	}
	if moLai.TokenVersion != 2 {
		t.Fatalf("token_version phải là 2 sau nghỉ việc rồi tái tuyển dụng, nhận %d", moLai.TokenVersion)
	}
}

// TestTokenVersion_ListRevokedUsers kiểm tra danh sách người đã bị thu hồi
// phiên chỉ chứa những người có `token_version > 0`.
func TestTokenVersion_ListRevokedUsers(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút KD: %v", err)
	}
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	if _, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID}); err != nil {
		t.Fatalf("cho nghỉ việc: %v", err)
	}

	ds, err := svc.ListRevokedUsers(ctx, 100)
	if err != nil {
		t.Fatalf("đọc danh sách phiên đã thu hồi: %v", err)
	}
	var coNV bool
	for _, u := range ds {
		if u.ID == nv.ID {
			coNV = true
			if u.TokenVersion != 1 {
				t.Errorf("nhân viên nghỉ việc phải có token_version = 1, nhận %d", u.TokenVersion)
			}
		}
		if u.ID == ceo.ID {
			t.Error("CEO chưa bị thu hồi phiên không được có trong danh sách")
		}
	}
	if !coNV {
		t.Error("danh sách phải chứa nhân viên đã nghỉ việc")
	}
}
