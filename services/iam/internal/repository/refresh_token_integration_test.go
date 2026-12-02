package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// deviceID la dinh danh thiet bi trong test.
const deviceID = "thiet-bi-test-01"

// TestRefreshToken_CapVaXoayVongThanhCong kiem tra luong xoay vong chuan:
// cap token, xoay vong duoc, token moi khong trung token cu.
func TestRefreshToken_CapVaXoayVongThanhCong(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)

	secret, err := svc.CapRefreshToken(ctx, ceo, deviceID, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("cap refresh token: %v", err)
	}
	if len(secret) < 32 {
		t.Errorf("refresh token phai du manh, nhan do dai %d", len(secret))
	}

	newSecret, user, err := svc.XoayVongRefreshToken(ctx, secret, deviceID, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("xoay vong refresh token: %v", err)
	}
	if newSecret == secret {
		t.Error("refresh token moi phai khac token cu")
	}
	if user.ID != ceo.ID {
		t.Errorf("ho so tra ve phai la cua nguoi dang nhap, nhan %s", user.ID)
	}
}

// TestRefreshToken_DungLaiBiTuChoi kiem tra phat hien dung lai: refresh token
// da dung bi trinh lai thi ca ho phien bi thu hoi.
func TestRefreshToken_DungLaiBiTuChoi(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)

	secret, err := svc.CapRefreshToken(ctx, ceo, deviceID, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("cap refresh token: %v", err)
	}
	if _, _, err := svc.XoayVongRefreshToken(ctx, secret, deviceID, "test-agent", "127.0.0.1"); err != nil {
		t.Fatalf("xoay vong lan 1: %v", err)
	}

	// Dung lai token cu: dau hieu token bi copy.
	_, _, err = svc.XoayVongRefreshToken(ctx, secret, deviceID, "test-agent", "127.0.0.1")
	if !errors.Is(err, service.ErrRefreshTokenInvalid) {
		t.Fatalf("dung lai refresh token phai bi tu choi, nhan: %v", err)
	}
}

// TestRefreshToken_DungLaiThuHoiCaHoPhien kiem tra khi phat hien dung lai,
// ca ho phien bi thu hoi — ke ca token moi da cap.
func TestRefreshToken_DungLaiThuHoiCaHoPhien(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)

	secret, err := svc.CapRefreshToken(ctx, ceo, deviceID, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("cap refresh token: %v", err)
	}
	newSecret, _, err := svc.XoayVongRefreshToken(ctx, secret, deviceID, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("xoay vong lan 1: %v", err)
	}

	// Trinh lai token cu de phat hien dung lai.
	_, _, err = svc.XoayVongRefreshToken(ctx, secret, deviceID, "test-agent", "127.0.0.1")
	if !errors.Is(err, service.ErrRefreshTokenInvalid) {
		t.Fatalf("dung lai refresh token phai bi tu choi, nhan: %v", err)
	}

	// Token moi (lay tu chinh client bi copy) cung khong con dung duoc.
	_, _, err = svc.XoayVongRefreshToken(ctx, newSecret, deviceID, "test-agent", "127.0.0.1")
	if !errors.Is(err, service.ErrRefreshTokenInvalid) {
		t.Fatalf("sau khi phat hien dung lai, ca ho phien phai bi thu hoi, nhan: %v", err)
	}
}

// TestRefreshToken_ThietBiKhacKhongDungDuoc kiem tra refresh token gan
// device_id: thiet bi khac khong lay duoc token cua thiet bi nay.
func TestRefreshToken_ThietBiKhacKhongDungDuoc(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)

	secret, err := svc.CapRefreshToken(ctx, ceo, deviceID, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("cap refresh token: %v", err)
	}

	_, _, err = svc.XoayVongRefreshToken(ctx, secret, "thiet-bi-khac-02", "test-agent", "127.0.0.1")
	if !errors.Is(err, service.ErrRefreshTokenInvalid) {
		t.Fatalf("refresh token cua thiet bi khac phai bi tu choi, nhan: %v", err)
	}
}

// TestRefreshToken_NhanSuNghiViecThiTokenCuMatHieuLuc kiem tra token da cap
// truoc khi nghỉ viec khong con dung duoc — ca khi so thu tu phien tang.
func TestRefreshToken_NhanSuNghiViecThiTokenCuMatHieuLuc(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	tree, ceo := taoCayVaCEO(t, svc)
	nodeKD, err := svc.CreateNode(ctx, tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tao nut KD: %v", err)
	}
	nodeHR, err := svc.CreateNode(ctx, tree.ID, "t1.n4", "Phòng Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tao nut HR: %v", err)
	}
	hr := dungHR(t, svc, ceo, nodeHR)
	nv := dungNhanVienDangActive(t, svc, hr, ceo, nodeKD, "nv@apex.test")

	secret, err := svc.CapRefreshToken(ctx, nv, deviceID, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("cap refresh token: %v", err)
	}

	if _, err := svc.Deactivate(ctx, service.DeactivateInput{ActorID: hr.ID, TargetID: nv.ID}); err != nil {
		t.Fatalf("cho nghi viec: %v", err)
	}

	_, _, err = svc.XoayVongRefreshToken(ctx, secret, deviceID, "test-agent", "127.0.0.1")
	if err == nil {
		t.Fatal("refresh token cua nhan su nghi viec khong duoc dung duoc")
	}
}

// TestRefreshToken_HetHanBiTuChoi kiem tra refresh token het han bi tu choi.
//
// Hạn của refresh token lấy từ cấu hình phiên (`session_settings`), nên
// test phải dịch thời gian theo hạn đang cấu hình chứ không hard-code.
// Nếu hard-code, test sẽ hỏng mỗi khi mặc định đổi — ví dụ khi hạn mặc
// định tăng từ 7 lên 30 ngày.
func TestRefreshToken_HetHanBiTuChoi(t *testing.T) {
	svc, _, clock := newTestEnv(t)
	ctx := context.Background()
	_, ceo := taoCayVaCEO(t, svc)

	settings, err := svc.SessionSettings(ctx)
	if err != nil {
		t.Fatalf("doc cau hinh phien: %v", err)
	}

	secret, err := svc.CapRefreshToken(ctx, ceo, deviceID, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("cap refresh token: %v", err)
	}

	// Dịch thời gian quá hạn: thêm một ngày so với hạn đang cấu hình.
	clock.now = clock.now.Add(settings.StaffTTL() + 24*time.Hour)
	_, _, err = svc.XoayVongRefreshToken(ctx, secret, deviceID, "test-agent", "127.0.0.1")
	if !errors.Is(err, service.ErrRefreshTokenInvalid) {
		t.Fatalf("refresh token het han phai bi tu choi, nhan: %v", err)
	}
}

// TestRefreshToken_KhongTonTaiBiTuChoi kiem tra secret khong ton tai trong DB.
func TestRefreshToken_KhongTonTaiBiTuChoi(t *testing.T) {
	svc, _, _ := newTestEnv(t)
	ctx := context.Background()
	taoCayVaCEO(t, svc)

	_, _, err := svc.XoayVongRefreshToken(ctx, "secret-khong-ton-tai-1234567890", deviceID, "a", "1")
	if err == nil {
		t.Fatal("refresh token khong ton tai phai bi tu choi")
	}
}
