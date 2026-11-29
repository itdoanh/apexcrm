package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

// dungHR tạo trưởng phòng HR đang ACTIVE. Phải gọi trước khi cây tắt chế độ khởi tạo,
// vì ApproveDeptStep chỉ kích hoạt trực tiếp khi cây còn ở bootstrap.
func dungHR(t *testing.T, svc *service.Service, ceo domain.User, nodeHR domain.Node) domain.User {
	t.Helper()
	return dungTruongPhong(t, svc, ceo, nodeHR, "hr@apex.test", 4)
}

// dungNhanVienDangActive đưa một nhân viên qua đủ bước: đăng ký, HR duyệt bước 1, HR kích hoạt và cấp mã.
func dungNhanVienDangActive(t *testing.T, svc *service.Service, hr domain.User, ceo domain.User, node domain.Node, email string) domain.User {
	t.Helper()
	ctx := context.Background()
	nv := dungNhanVienChoCho(t, svc, ceo, node, email)
	// Bước 1 do CEO (gốc của mọi nhánh) duyệt; bước 2 do HR kích hoạt và cấp mã.
	if _, err := svc.ApproveDeptStep(ctx, service.DeptApprovalInput{ActorID: ceo.ID, TargetID: nv.ID, Level: 6}); err != nil {
		t.Fatalf("duyệt bước 1 cho %s: %v", email, err)
	}
	active, err := svc.ActivateByHR(ctx, hr.ID, nv.ID)
	if err != nil {
		t.Fatalf("HR kích hoạt %s: %v", email, err)
	}
	if active.EmployeeCode == "" {
		t.Fatalf("%s phải có mã nhân viên sau khi kích hoạt", email)
	}
	return active
}

// docHoSoThoiGian đọc trực tiếp các cột thời gian vòng đời để kiểm tra việc ghi dữ liệu.
func docHoSoThoiGian(t *testing.T, pool *pgxpool.Pool, id string) (status string, deactivatedAt, reactivatedAt *time.Time) {
	t.Helper()
	err := pool.QueryRow(context.Background(),
		`SELECT status, deactivated_at, reactivated_at FROM users WHERE id = $1::uuid`, id,
	).Scan(&status, &deactivatedAt, &reactivatedAt)
	if err != nil {
		t.Fatalf("đọc hồ sơ %s: %v", id, err)
	}
	return status, deactivatedAt, reactivatedAt
}

func TestNghiViec_HRChoPhepGiuNguyenMaNhanVien(t *testing.T) {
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
	_ = dungTruongPhong(t, svc, ceo, nodeKD, "tp-kd@apex.test", 4)
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	ban, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID})
	if err != nil {
		t.Fatalf("HR cho nghỉ việc: %v", err)
	}
	if ban.Status != domain.StatusInactive || ban.DeactivatedAt.IsZero() {
		t.Fatalf("sau khi nghỉ việc phải INACTIVE và có deactivated_at, nhận %s / %v", ban.Status, ban.DeactivatedAt)
	}
	if ban.EmployeeCode != nv.EmployeeCode || ban.ID != nv.ID {
		t.Fatalf("nghỉ việc phải giữ user_id và mã nhân viên: có %s/%s, nhận %s/%s",
			nv.ID, nv.EmployeeCode, ban.ID, ban.EmployeeCode)
	}

	status, deactivatedAt, reactivatedAt := docHoSoThoiGian(t, pool, nv.ID)
	if status != string(domain.StatusInactive) {
		t.Errorf("trạng thái trong DB phải INACTIVE, nhận %s", status)
	}
	if deactivatedAt == nil {
		t.Errorf("deactivated_at trong DB phải được ghi")
	}
	if reactivatedAt != nil {
		t.Errorf("reactivated_at phải còn trống khi chưa tái tuyển dụng")
	}

	var soNhatKy int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM audit_events WHERE action = 'USER_DEACTIVATED' AND target_id = $1`, nv.ID,
	).Scan(&soNhatKy); err != nil {
		t.Fatalf("đếm nhật ký: %v", err)
	}
	if soNhatKy != 1 {
		t.Errorf("phải có đúng 1 nhật ký USER_DEACTIVATED, nhận %d", soNhatKy)
	}
}

func TestNghiViec_NguoiKhongPhaiHRBiTuChoi(t *testing.T) {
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
	tpKD := dungTruongPhong(t, svc, ceo, nodeKD, "tp-kd@apex.test", 4)
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	_, err = svc.Deactivate(ctx, service.DeactivateInput{ActorID: tpKD.ID, TargetID: nv.ID})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("trưởng phòng KD không được cho nghỉ việc, nhận: %v", err)
	}
}

func TestNghiViec_HoSoChuaActiveBiTuChoi(t *testing.T) {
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
	cho := dungNhanVienChoCho(t, svc, ceo, nodeKD, "cho@apex.test")

	_, err = svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: cho.ID})
	if !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("hồ sơ đang chờ duyệt không được chuyển sang INACTIVE, nhận: %v", err)
	}
}

func TestNghiViec_HRKhongTuNghiViec(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	hr := dungHR(t, svc, ceo, nodeHR)

	_, err = svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: hr.ID})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("HR không được tự cho nghỉ việc, nhận: %v", err)
	}
}

func TestTaiTuyenDung_GiuUserIDVaMaNhanVien(t *testing.T) {
	svc, pool, clock := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút KD: %v", err)
	}
	nodeBan, err := svc.CreateNode(ctx, tree.ID, "t1.d5", "Khối Vận hành", domain.DepartmentOperations)
	if err != nil {
		t.Fatalf("tạo nút vận hành: %v", err)
	}
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	_ = dungTruongPhong(t, svc, ceo, nodeKD, "tp-kd@apex.test", 4)
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	clock.now = clock.now.Add(48 * time.Hour)
	if _, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID}); err != nil {
		t.Fatalf("cho nghỉ việc: %v", err)
	}

	clock.now = clock.now.Add(72 * time.Hour)
	moLai, err := svc.Reactivate(ctx, service.ReactivateInput{
		ActorID: hr.ID, TargetID: nv.ID, Level: 5,
		DepartmentFunction: domain.DepartmentOperations, NodeID: nodeBan.ID,
	})
	if err != nil {
		t.Fatalf("tái tuyển dụng: %v", err)
	}
	if moLai.ID != nv.ID {
		t.Errorf("user_id phải giữ nguyên: có %s, nhận %s", nv.ID, moLai.ID)
	}
	if moLai.EmployeeCode != nv.EmployeeCode {
		t.Errorf("mã nhân viên phải giữ nguyên: có %s, nhận %s", nv.EmployeeCode, moLai.EmployeeCode)
	}
	if moLai.Status != domain.StatusActive {
		t.Errorf("sau tái tuyển dụng phải ACTIVE, nhận %s", moLai.Status)
	}
	if moLai.Level != 5 || moLai.LevelCode != "L5" || moLai.DepartmentFunction != domain.DepartmentOperations {
		t.Errorf("cấp và bộ phận phải theo vị trí mới, nhận cấp %d (%s) bộ phận %s",
			moLai.Level, moLai.LevelCode, moLai.DepartmentFunction)
	}
	if moLai.OrgPath != nodeBan.OrgPath {
		t.Errorf("nút tổ chức phải chuyển sang %s, nhận %s", nodeBan.OrgPath, moLai.OrgPath)
	}

	status, deactivatedAt, reactivatedAt := docHoSoThoiGian(t, pool, nv.ID)
	if status != string(domain.StatusActive) {
		t.Errorf("trạng thái trong DB phải ACTIVE, nhận %s", status)
	}
	if deactivatedAt == nil {
		t.Errorf("deactivated_at phải được giữ lại sau khi tái tuyển dụng")
	}
	if reactivatedAt == nil {
		t.Fatalf("reactivated_at phải được ghi")
	}
	if !reactivatedAt.After(*deactivatedAt) {
		t.Errorf("reactivated_at (%v) phải sau deactivated_at (%v)", *reactivatedAt, *deactivatedAt)
	}

	var orgPath string
	if err := pool.QueryRow(ctx, `SELECT org_path::text FROM users WHERE id = $1::uuid`, nv.ID).Scan(&orgPath); err != nil {
		t.Fatalf("đọc org_path: %v", err)
	}
	if orgPath != nodeBan.OrgPath {
		t.Errorf("org_path trong DB phải là %s, nhận %s", nodeBan.OrgPath, orgPath)
	}
}

func TestTaiTuyenDung_QuanLyNgoaiNhanhBiTuChoi(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút KD: %v", err)
	}
	nodeMKT, err := svc.CreateNode(ctx, tree.ID, "t1.h3", "Khối MKT", domain.DepartmentMarketing)
	if err != nil {
		t.Fatalf("tạo nút MKT: %v", err)
	}
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	tpKD := dungTruongPhong(t, svc, ceo, nodeKD, "tp-kd@apex.test", 4)
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")
	if _, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID}); err != nil {
		t.Fatalf("cho nghỉ việc: %v", err)
	}

	// Trưởng phòng KD không quản lý nhánh MKT, nên không được tái tuyển dụng sang đó.
	_, err = svc.Reactivate(ctx, service.ReactivateInput{
		ActorID: tpKD.ID, TargetID: nv.ID, Level: 6,
		DepartmentFunction: domain.DepartmentMarketing, NodeID: nodeMKT.ID,
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("tái tuyển dụng sang nhánh khác phải bị từ chối, nhận: %v", err)
	}
}

func TestTaiTuyenDung_CapCaoHonNguoiThucHienBiTuChoi(t *testing.T) {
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
	tpKD := dungTruongPhong(t, svc, ceo, nodeKD, "tp-kd@apex.test", 4)
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")
	if _, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID}); err != nil {
		t.Fatalf("cho nghỉ việc: %v", err)
	}

	_, err = svc.Reactivate(ctx, service.ReactivateInput{
		ActorID: tpKD.ID, TargetID: nv.ID, Level: 3, DepartmentFunction: domain.DepartmentSales,
	})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("không được gán cấp cao hơn người thực hiện, nhận: %v", err)
	}
}

func TestTaiTuyenDung_TruongPhongTrongNhanhDuocPhep(t *testing.T) {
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
	tpKD := dungTruongPhong(t, svc, ceo, nodeKD, "tp-kd@apex.test", 4)
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")
	if _, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID}); err != nil {
		t.Fatalf("cho nghỉ việc: %v", err)
	}

	// Cùng nhánh KD, cấp thấp hơn người thực hiện: được phép.
	moLai, err := svc.Reactivate(ctx, service.ReactivateInput{
		ActorID: tpKD.ID, TargetID: nv.ID, Level: 5, DepartmentFunction: domain.DepartmentSales,
	})
	if err != nil {
		t.Fatalf("trưởng phòng trong nhánh phải tái tuyển dụng được: %v", err)
	}
	if moLai.EmployeeCode != nv.EmployeeCode || moLai.Status != domain.StatusActive {
		t.Fatalf("kết quả không đúng: mã %q, trạng thái %s", moLai.EmployeeCode, moLai.Status)
	}
}

func TestTaiTuyenDung_HoSoDangActiveBiTuChoi(t *testing.T) {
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
	_ = dungTruongPhong(t, svc, ceo, nodeKD, "tp-kd@apex.test", 4)
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	_, err = svc.Reactivate(ctx, service.ReactivateInput{
		ActorID: hr.ID, TargetID: nv.ID, Level: 6, DepartmentFunction: domain.DepartmentSales,
	})
	if !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("hồ sơ đang ACTIVE không được tái tuyển dụng, nhận: %v", err)
	}
}

func TestTaiTuyenDung_HRNgoaiCayBiTuChoi(t *testing.T) {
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

	// Tạo cây thứ hai và HR của cây đó; HR này không được tái tuyển dụng nhân viên cây đầu.
	_, ceo2, err := svc.ProvisionTree(ctx, service.ProvisionTreeInput{
		Code: "APEX_MIEN_NAM",
		Name: "Apex Fintech Miền Nam",
		Root: service.RootUser{Email: "ceo2@apex.test", GoogleSub: "sub-ceo2", FullName: "CEO miền Nam"},
	})
	if err != nil {
		t.Fatalf("tạo cây thứ hai: %v", err)
	}
	_, err = svc.Reactivate(ctx, service.ReactivateInput{
		ActorID: ceo2.ID, TargetID: nv.ID, Level: 6, DepartmentFunction: domain.DepartmentSales,
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("người của cây khác không được tái tuyển dụng, nhận: %v", err)
	}
}
