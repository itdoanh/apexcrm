package repository_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/db"
	"github.com/apexfintech/crm/services/iam/internal/repository"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/apexfintech/crm/services/iam/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fakeClock là đồng hồ được inject để kiểm soát hạn link mời.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

// newTestEnv tạo một database PostgreSQL riêng cho từng test, migrate và dọn sau khi xong.
// Cần biến IAM_TEST_ADMIN_URL trỏ tới PostgreSQL có quyền CREATE DATABASE.
func newTestEnv(t *testing.T) (*service.Service, *pgxpool.Pool, *fakeClock) {
	t.Helper()
	adminURL := os.Getenv("IAM_TEST_ADMIN_URL")
	if adminURL == "" {
		t.Skip("bỏ qua test tích hợp: chưa đặt IAM_TEST_ADMIN_URL")
	}
	ctx := context.Background()

	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("sinh tên database: %v", err)
	}
	dbName := "iam_test_" + hex.EncodeToString(buf)

	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatalf("kết nối admin: %v", err)
	}
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", dbName)); err != nil {
		admin.Close()
		t.Fatalf("tạo database test: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName))
		admin.Close()
	})

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("đọc URL admin: %v", err)
	}
	u.Path = "/" + dbName

	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatalf("kết nối database test: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migration: %v", err)
	}

	clock := &fakeClock{now: time.Date(2026, 11, 29, 3, 0, 0, 0, time.UTC)}
	svc, err := service.New(repository.NewStore(pool), clock)
	if err != nil {
		t.Fatalf("khởi tạo service: %v", err)
	}
	return svc, pool, clock
}

// taoCayVaCEO tạo cây với CEO đang hoạt động, dùng làm gốc cho các test.
func taoCayVaCEO(t *testing.T, svc *service.Service) (domain.Tree, domain.User) {
	t.Helper()
	tree, ceo, err := svc.ProvisionTree(context.Background(), service.ProvisionTreeInput{
		Code: "APEX_MIEN_BAC",
		Name: "Apex Fintech Miền Bắc",
		Root: service.RootUser{Email: "ceo@apex.test", GoogleSub: "sub-ceo", FullName: "Tổng Giám đốc"},
	})
	if err != nil {
		t.Fatalf("tạo cây và CEO: %v", err)
	}
	if ceo.Status != domain.StatusActive || ceo.EmployeeCode == "" {
		t.Fatalf("CEO phải ACTIVE và có mã nhân viên, nhận %s / %q", ceo.Status, ceo.EmployeeCode)
	}
	return tree, ceo
}

func TestTaoCay_CEODuocKichHoatVaCoMaNhanVien(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	tree, ceo := taoCayVaCEO(t, svc)

	if !tree.IsBootstrapMode {
		t.Errorf("cây mới phải ở chế độ khởi tạo")
	}
	if ceo.OrgPath != "t1" || ceo.Level != 1 {
		t.Errorf("CEO phải ở nút gốc t1 cấp 1, nhận %q cấp %d", ceo.OrgPath, ceo.Level)
	}
	if !strings.HasPrefix(ceo.EmployeeCode, "APX-") {
		t.Errorf("mã nhân viên sai định dạng: %q", ceo.EmployeeCode)
	}
}

func TestTaoCay_TrungMaCayBiTuChoi(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	taoCayVaCEO(t, svc)
	_, _, err := svc.ProvisionTree(context.Background(), service.ProvisionTreeInput{
		Code: "APEX_MIEN_BAC",
		Name: "Trùng",
		Root: service.RootUser{Email: "ceo2@apex.test", GoogleSub: "sub-ceo-2"},
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("mã cây trùng phải trả ErrConflict, nhận: %v", err)
	}
}

func TestLinkMoi_TruongPhongTaoVaDangKyTheoLink(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)

	nodeKD, err := svc.CreateNode(ctx, ceoTreeID(t, svc, ceo), "t1.d2", "Khối Kinh doanh", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút khối KD: %v", err)
	}

	link, err := svc.CreateInviteLink(ctx, service.InviteInput{
		ActorID:            ceo.ID,
		NodeID:             nodeKD.ID,
		DepartmentFunction: domain.DepartmentSales,
		Level:              4,
	})
	if err != nil {
		t.Fatalf("tạo link mời: %v", err)
	}
	if len(link.Token) < 16 {
		t.Fatalf("token quá ngắn: %q", link.Token)
	}

	nguoiMoi, err := svc.SignupWithInvite(ctx, domain.GoogleProfile{
		Sub: "sub-nguoi-moi", Email: "  Nguoi.Moi@Apex.test ", FullName: "Người Mới", EmailVerified: true,
	}, link.Token)
	if err != nil {
		t.Fatalf("đăng ký qua link: %v", err)
	}
	if nguoiMoi.Status != domain.StatusPendingDeptApproval {
		t.Errorf("người mới phải chờ duyệt bộ phận, nhận %s", nguoiMoi.Status)
	}
	if nguoiMoi.Email != "nguoi.moi@apex.test" {
		t.Errorf("email chưa được chuẩn hóa: %q", nguoiMoi.Email)
	}
	if nguoiMoi.OrgPath != "t1.d2" {
		t.Errorf("người mới phải nằm đúng nút mời, nhận %q", nguoiMoi.OrgPath)
	}
}

func TestLinkMoi_DungLaiKhiVuotSoLanDung(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)
	node, err := svc.CreateNode(ctx, ceoTreeID(t, svc, ceo), "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút: %v", err)
	}
	maxUses := 1
	link, err := svc.CreateInviteLink(ctx, service.InviteInput{
		ActorID: ceo.ID, NodeID: node.ID, DepartmentFunction: domain.DepartmentSales, Level: 4, MaxUses: &maxUses,
	})
	if err != nil {
		t.Fatalf("tạo link: %v", err)
	}
	profile := func(i int) domain.GoogleProfile {
		return domain.GoogleProfile{Sub: fmt.Sprintf("sub-%d", i), Email: fmt.Sprintf("user%d@apex.test", i), EmailVerified: true}
	}
	if _, err := svc.SignupWithInvite(ctx, profile(1), link.Token); err != nil {
		t.Fatalf("lần dùng đầu phải thành công: %v", err)
	}
	_, err = svc.SignupWithInvite(ctx, profile(2), link.Token)
	if !errors.Is(err, domain.ErrInviteUnusable) {
		t.Fatalf("lần dùng thứ hai phải bị từ chối, nhận: %v", err)
	}
}

func TestLinkMoi_HetHanBiTuChoi(t *testing.T) {
	svc, _, clock := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)
	node, err := svc.CreateNode(ctx, ceoTreeID(t, svc, ceo), "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút: %v", err)
	}
	link, err := svc.CreateInviteLink(ctx, service.InviteInput{
		ActorID: ceo.ID, NodeID: node.ID, DepartmentFunction: domain.DepartmentSales, Level: 4,
		TTL: time.Hour,
	})
	if err != nil {
		t.Fatalf("tạo link: %v", err)
	}
	clock.now = clock.now.Add(2 * time.Hour)
	_, err = svc.SignupWithInvite(ctx, domain.GoogleProfile{Sub: "s", Email: "a@apex.test", EmailVerified: true}, link.Token)
	if !errors.Is(err, domain.ErrInviteUnusable) {
		t.Fatalf("link hết hạn phải bị từ chối, nhận: %v", err)
	}
}

func TestLinkMoi_NguoiKhongPhaiQuanLyBiTuChoi(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)
	node, err := svc.CreateNode(ctx, ceoTreeID(t, svc, ceo), "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút: %v", err)
	}
	link, err := svc.CreateInviteLink(ctx, service.InviteInput{
		ActorID: ceo.ID, NodeID: node.ID, DepartmentFunction: domain.DepartmentSales, Level: 5,
	})
	if err != nil {
		t.Fatalf("tạo link: %v", err)
	}
	// Đăng ký một nhân viên cấp 5 qua link và kích hoạt (bootstrap) để họ ở trạng thái ACTIVE.
	nv, err := svc.SignupWithInvite(ctx, domain.GoogleProfile{Sub: "sub-nv", Email: "nv@apex.test", EmailVerified: true}, link.Token)
	if err != nil {
		t.Fatalf("đăng ký: %v", err)
	}
	if _, err := svc.ApproveDeptStep(ctx, service.DeptApprovalInput{
		ActorID: ceo.ID, TargetID: nv.ID, Level: 5, ActivateDirectly: true,
	}); err != nil {
		t.Fatalf("kích hoạt nhân viên cấp 5: %v", err)
	}

	// Cấp 5 không được tạo link mời.
	_, err = svc.CreateInviteLink(ctx, service.InviteInput{
		ActorID: nv.ID, NodeID: node.ID, DepartmentFunction: domain.DepartmentSales, Level: 6,
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("nhân viên cấp 5 không được tạo link mời, nhận: %v", err)
	}
}

func TestDuyetBuocMot_KhongDuyetNgoaiNhanh(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	_ = tree
	nodeKD, err := svc.CreateNode(ctx, ceoTreeID(t, svc, ceo), "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút KD: %v", err)
	}
	nodeMKT, err := svc.CreateNode(ctx, ceoTreeID(t, svc, ceo), "t1.h3", "Khối MKT", domain.DepartmentMarketing)
	if err != nil {
		t.Fatalf("tạo nút MKT: %v", err)
	}
	// Trưởng phòng KD duyệt hồ sơ nằm trong nhánh MKT: phải bị từ chối.
	trucPhongKD := dungTruongPhong(t, svc, ceo, nodeKD, "tp-kd@apex.test", 4)
	nhanVienMKT := dungNhanVienChoCho(t, svc, ceo, nodeMKT, "nv-mkt@apex.test")

	_, err = svc.ApproveDeptStep(ctx, service.DeptApprovalInput{
		ActorID: trucPhongKD.ID, TargetID: nhanVienMKT.ID, Level: 6,
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("duyệt ngoài nhánh phải bị từ chối, nhận: %v", err)
	}
}

func TestDuyetBuocMot_GanCapKhongHopLeBiTuChoi(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, ceoTreeID(t, svc, ceo), "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút: %v", err)
	}
	trucPhong := dungTruongPhong(t, svc, ceo, nodeKD, "tp@apex.test", 4)
	nv := dungNhanVienChoCho(t, svc, ceo, nodeKD, "nv@apex.test")

	// Cấp 3 cao hơn cấp 4 của người duyệt, không được phép.
	_, err = svc.ApproveDeptStep(ctx, service.DeptApprovalInput{ActorID: trucPhong.ID, TargetID: nv.ID, Level: 3})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("không được gán cấp cao hơn người duyệt, nhận: %v", err)
	}
}

func TestKichHoat_BootstrapChiChoPhepKhiChuaCoHR(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	// Trưởng phòng HR đăng ký qua link nhưng chưa kích hoạt.
	truongPhongHR := dungNhanVienChoCho(t, svc, ceo, nodeHR, "tp-hr@apex.test")
	nv := dungNhanVienChoCho(t, svc, ceo, nodeHR, "nv-hr@apex.test")

	// Bootstrap: CEO kích hoạt thẳng trưởng phòng HR, và cây tắt chế độ khởi tạo.
	got, err := svc.ApproveDeptStep(ctx, service.DeptApprovalInput{
		ActorID: ceo.ID, TargetID: truongPhongHR.ID, Level: 4, ActivateDirectly: true,
	})
	if err != nil {
		t.Fatalf("kích hoạt thẳng trưởng phòng HR khi bootstrap: %v", err)
	}
	if got.Status != domain.StatusActive || got.EmployeeCode == "" {
		t.Fatalf("hồ sơ phải ACTIVE có mã nhân viên, nhận %s / %q", got.Status, got.EmployeeCode)
	}
	cay, err := svc.GetTree(ctx, tree.ID)
	if err != nil {
		t.Fatalf("đọc cây: %v", err)
	}
	if cay.IsBootstrapMode {
		t.Errorf("sau khi HR được kích hoạt, cây phải tắt chế độ khởi tạo")
	}

	// Sau bootstrap, kích hoạt thẳng bị từ chối: phải qua HR.
	_, err = svc.ApproveDeptStep(ctx, service.DeptApprovalInput{
		ActorID: ceo.ID, TargetID: nv.ID, Level: 6, ActivateDirectly: true,
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("sau bootstrap không được kích hoạt thẳng, nhận: %v", err)
	}

	// Hồ sơ qua bước 1 rồi HR kích hoạt, cấp mã nhân viên.
	if _, err := svc.ApproveDeptStep(ctx, service.DeptApprovalInput{ActorID: ceo.ID, TargetID: nv.ID, Level: 6}); err != nil {
		t.Fatalf("duyệt bước 1: %v", err)
	}
	daKichHoat, err := svc.ActivateByHR(ctx, got.ID, nv.ID)
	if err != nil {
		t.Fatalf("HR kích hoạt: %v", err)
	}
	if daKichHoat.Status != domain.StatusActive || daKichHoat.EmployeeCode == "" {
		t.Fatalf("sau khi HR kích hoạt phải ACTIVE và có mã nhân viên")
	}
}

func TestKichHoat_NguoiKhongPhaiHRBiTuChoi(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, ceoTreeID(t, svc, ceo), "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút: %v", err)
	}
	trucPhong := dungTruongPhong(t, svc, ceo, nodeKD, "tp@apex.test", 4)
	nv := dungNhanVienChoCho(t, svc, ceo, nodeKD, "nv@apex.test")
	if _, err := svc.ApproveDeptStep(ctx, service.DeptApprovalInput{ActorID: trucPhong.ID, TargetID: nv.ID, Level: 6}); err != nil {
		t.Fatalf("duyệt bước 1: %v", err)
	}
	_, err = svc.ActivateByHR(ctx, trucPhong.ID, nv.ID)
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("trưởng phòng KD không được tự kích hoạt như HR, nhận: %v", err)
	}
}

func TestTaoNut_ChaPhaiTonTai(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, _ := taoCayVaCEO(t, svc)
	_, err := svc.CreateNode(ctx, tree.ID, "t1.d2.b3", "Ban KD", domain.DepartmentSales)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("nút cha t1.d2 chưa có, phải trả ErrNotFound, nhận: %v", err)
	}
}

// ceoTreeID lấy ID cây của CEO.
func ceoTreeID(t *testing.T, svc *service.Service, ceo domain.User) int64 {
	t.Helper()
	return ceo.TreeID
}

// dungTruongPhong đăng ký qua link, duyệt bước 1 với cấp đã cho, trả về hồ sơ đang ACTIVE.
// Hàm tạo link và duyệt đều đi qua service thật, không ghi trực tiếp vào DB.
func dungTruongPhong(t *testing.T, svc *service.Service, ceo domain.User, node domain.Node, email string, level int) domain.User {
	t.Helper()
	ctx := context.Background()
	link, err := svc.CreateInviteLink(ctx, service.InviteInput{
		ActorID: ceo.ID, NodeID: node.ID, DepartmentFunction: node.DepartmentFunction, Level: level,
	})
	if err != nil {
		t.Fatalf("tạo link cho %s: %v", email, err)
	}
	u, err := svc.SignupWithInvite(ctx, domain.GoogleProfile{Sub: "sub-" + email, Email: email, EmailVerified: true}, link.Token)
	if err != nil {
		t.Fatalf("đăng ký %s: %v", email, err)
	}
	active, err := svc.ApproveDeptStep(ctx, service.DeptApprovalInput{
		ActorID: ceo.ID, TargetID: u.ID, Level: level, ActivateDirectly: true,
	})
	if err != nil {
		// Cây đã qua bootstrap thì phải duyệt qua HR; trường hợp này không dùng trong test.
		t.Fatalf("kích hoạt %s: %v", email, err)
	}
	return active
}

// dungNhanVienChoCho đăng ký qua link cấp 6, trả về hồ sơ ở trạng thái PENDING_DEPT_APPROVAL.
func dungNhanVienChoCho(t *testing.T, svc *service.Service, ceo domain.User, node domain.Node, email string) domain.User {
	t.Helper()
	ctx := context.Background()
	link, err := svc.CreateInviteLink(ctx, service.InviteInput{
		ActorID: ceo.ID, NodeID: node.ID, DepartmentFunction: node.DepartmentFunction, Level: 6,
	})
	if err != nil {
		t.Fatalf("tạo link cho %s: %v", email, err)
	}
	u, err := svc.SignupWithInvite(ctx, domain.GoogleProfile{Sub: "sub-" + email, Email: email, EmailVerified: true}, link.Token)
	if err != nil {
		t.Fatalf("đăng ký %s: %v", email, err)
	}
	return u
}
