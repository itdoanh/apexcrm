package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// PersonnelDetail là thông tin đầy đủ về một tài khoản nhân sự.
//
// Yêu cầu người dùng: "Admin có thể xem mọi thông tin về mọi nhân sự". Vì vậy
// DTO này đầy đủ hơn `UserDTO` của `/api/v1/me`: có mã nhân viên, cấp bậc,
// khối chức năng, nút tổ chức, trạng thái, thời điểm kích hoạt và cờ
// "đã đặt mật khẩu".
//
// KHÔNG chứa `password_hash`, `google_sub` hay chuỗi hash TOTP: những thứ đó
// không bao giờ rời khỏi tầng service.
type PersonnelDetail struct {
	ID                 string `json:"id"`
	Email              string `json:"email"`
	FullName           string `json:"full_name"`
	EmployeeCode       string `json:"employee_code,omitempty"`
	TreeID             int64  `json:"tree_id"`
	OrgNodeID          int64  `json:"org_node_id"`
	OrgPath            string `json:"org_path"`
	Level              int    `json:"level"`
	LevelCode          string `json:"level_code"`
	DepartmentFunction string `json:"department_function"`
	Status             string `json:"status"`
	ActivatedAt        string `json:"activated_at,omitempty"`
	DeactivatedAt      string `json:"deactivated_at,omitempty"`
	ReactivatedAt      string `json:"reactivated_at,omitempty"`
	// HasPassword cho biết tài khoản đã đặt mật khẩu hay chưa.
	//
	// Chỉ trả cờ boolean, không trả chuỗi hash: cờ này đủ để giao diện
	// hiển thị nút "Đặt lại mật khẩu" và nhắc nhân sự rằng tài khoản chưa
	// có mật khẩu.
	HasPassword bool `json:"has_password"`
	// PasswordSetAt là thời điểm mật khẩu được đặt lần cuối.
	PasswordSetAt string `json:"password_set_at,omitempty"`
	// GoogleBound cho biết hồ sơ đã gắn Google ID.
	GoogleBound bool `json:"google_bound"`
}

// PersonnelProfileInput là dữ liệu cập nhật hồ sơ nhân sự.
//
// Các trường để trống nghĩa là "giữ nguyên". Nhờ vậy giao diện chỉ cần gửi
// những trường người quản lý thực sự sửa.
type PersonnelProfileInput struct {
	// FullName là họ tên hiển thị.
	FullName string
	// Level là cấp bậc 1..6.
	Level int
	// LevelCode là mã cấp bậc.
	LevelCode string
	// DepartmentFunction là khối chức năng.
	DepartmentFunction string
	// OrgNodeID là nút tổ chức mới. 0 nghĩa là giữ nguyên.
	OrgNodeID int64
}

// PersonnelDetail đọc thông tin đầy đủ của một tài khoản nhân sự.
//
// Quyền đọc: người gọi phải là cấp quản lý (HR hoặc cấp trên) trong cùng
// cây, và hồ sơ phải nằm trong nhánh mà người gọi quản lý. CEO và HR xem
// được toàn cây.
//
// Hệ thống có đúng một cây tổ chức, nhưng kiểm tra `tree_id` vẫn được giữ
// để đúng nguyên tắc đa cây của mô hình dữ liệu.
func (s *Service) PersonnelDetail(ctx context.Context, actorID, targetID string) (PersonnelDetail, error) {
	var detail PersonnelDetail
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, actorID)
		if err != nil {
			return err
		}
		target, err := tx.GetUser(ctx, targetID, false)
		if err != nil {
			return err
		}
		if err := canManagePersonnel(actor, target); err != nil {
			return err
		}
		detail = toPersonnelDetail(target)
		return nil
	})
	if err != nil {
		return PersonnelDetail{}, fmt.Errorf("đọc hồ sơ nhân sự: %w", err)
	}
	return detail, nil
}

// CapNhatHoSoNhanSu cập nhật thông tin hồ sơ của một tài khoản nhân sự.
//
// Yêu cầu người dùng: "Admin có thể ... đổi thông tin ... của mọi tài khoản
// nhân sự".
//
// Quyền: giống `PersonnelDetail` — người gọi phải là cấp quản lý có quyền
// với hồ sơ đó.
//
// Ràng buộc nghiệp vụ:
//   - Cấp bậc mới phải thấp hơn cấp của người gọi: quản lý không thể đặt
//     cấp bậc ngang hoặc cao hơn mình.
//   - Không thể đổi nút tổ chức sang nút ở cây khác.
//   - Không thể đổi cấp bậc của chính mình: việc này đi qua quy trình điều
//     chuyển, nơi quản lý cấp trên quyết định.
func (s *Service) CapNhatHoSoNhanSu(
	ctx context.Context, actorID, targetID string, in PersonnelProfileInput,
) (PersonnelDetail, error) {
	var detail PersonnelDetail
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, actorID)
		if err != nil {
			return err
		}
		target, err := tx.GetUser(ctx, targetID, true)
		if err != nil {
			return err
		}
		if err := canManagePersonnel(actor, target); err != nil {
			return err
		}

		updated := target
		if name := strings.TrimSpace(in.FullName); name != "" {
			updated.FullName = name
		}
		if in.Level > 0 {
			if in.Level >= actor.Level {
				return fmt.Errorf("chỉ được gán cấp thấp hơn cấp của mình: %w", domain.ErrInvalidInput)
			}
			if !domain.IsValidLevel(in.Level) {
				return fmt.Errorf("cấp bậc không hợp lệ: %w", domain.ErrInvalidInput)
			}
			updated.Level = in.Level
			if code := strings.TrimSpace(in.LevelCode); code != "" {
				updated.LevelCode = code
			}
		}
		if dept := strings.TrimSpace(in.DepartmentFunction); dept != "" {
			updated.DepartmentFunction = dept
		}
		if in.OrgNodeID > 0 && in.OrgNodeID != target.OrgNodeID {
			node, err := tx.GetNode(ctx, in.OrgNodeID)
			if err != nil {
				return err
			}
			if node.TreeID != target.TreeID {
				return fmt.Errorf("nút tổ chức thuộc cây khác: %w", domain.ErrInvalidInput)
			}
			updated.OrgNodeID = node.ID
			updated.OrgPath = node.OrgPath
		}

		if err := tx.UpdateUserProfile(ctx, updated); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, actor.ID, "USER_PROFILE_UPDATED", target.ID, map[string]any{
			"email":      target.Email,
			"full_name":  updated.FullName,
			"level":      updated.Level,
			"department": updated.DepartmentFunction,
			"org_path":   updated.OrgPath,
		}); err != nil {
			return err
		}
		detail = toPersonnelDetail(updated)
		return nil
	})
	if err != nil {
		return PersonnelDetail{}, fmt.Errorf("cập nhật hồ sơ nhân sự: %w", err)
	}
	return detail, nil
}

// canManagePersonnel kiểm tra người quản lý có quyền với hồ sơ đích không.
//
// Quy tắc:
//   - Hồ sơ phải thuộc cùng cây tổ chức.
//   - CEO và HR quản lý toàn cây.
//   - Cấp quản lý khác chỉ quản lý trong nhánh của mình: nút tổ chức của hồ
//     sơ phải nằm trong (hoặc bằng) nút tổ chức của người quản lý.
//
// Cấp 6 (nhân viên) không quản lý ai: `CanManage` trả false cho cấp 6.
func canManagePersonnel(actor, target domain.User) error {
	if target.TreeID != actor.TreeID {
		return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
	}
	scope := domain.ActorFromUser(actor)
	if !scope.CanManageOrgTree() {
		return fmt.Errorf("cấp của bạn không có quyền quản lý nhân sự: %w", domain.ErrForbidden)
	}
	if scope.CanSeeWholeTree() {
		return nil
	}
	if !domain.IsAncestorPath(actor.OrgPath, target.OrgPath) {
		return fmt.Errorf("hồ sơ nằm ngoài nhánh quản lý: %w", domain.ErrForbidden)
	}
	return nil
}

// toPersonnelDetail dựng DTO chi tiết từ hồ sơ.
func toPersonnelDetail(u domain.User) PersonnelDetail {
	d := PersonnelDetail{
		ID:                 u.ID,
		Email:              u.Email,
		FullName:           u.FullName,
		EmployeeCode:       u.EmployeeCode,
		TreeID:             u.TreeID,
		OrgNodeID:          u.OrgNodeID,
		OrgPath:            u.OrgPath,
		Level:              u.Level,
		LevelCode:          u.LevelCode,
		DepartmentFunction: u.DepartmentFunction,
		Status:             string(u.Status),
		HasPassword:        u.PasswordHash != "",
		GoogleBound:        u.GoogleBound,
	}
	if !u.ActivatedAt.IsZero() {
		d.ActivatedAt = u.ActivatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if !u.DeactivatedAt.IsZero() {
		d.DeactivatedAt = u.DeactivatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if !u.ReactivatedAt.IsZero() {
		d.ReactivatedAt = u.ReactivatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if !u.PasswordSetAt.IsZero() {
		d.PasswordSetAt = u.PasswordSetAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return d
}

// PersonnelList là danh sách nhân sự kèm cờ "đã đặt mật khẩu".
//
// Dùng cho màn hình Quản lý Tài khoản: quản lý cần thấy ai đã sẵn sàng
// đăng nhập bằng mật khẩu và ai chưa.
func (s *Service) PersonnelList(
	ctx context.Context, actorID string, status string,
) ([]PersonnelDetail, error) {
	var out []PersonnelDetail
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, actorID)
		if err != nil {
			return err
		}
		scope := domain.ActorFromUser(actor)
		if !scope.CanManageOrgTree() {
			return fmt.Errorf("cấp của bạn không có quyền quản lý nhân sự: %w", domain.ErrForbidden)
		}
		scopePath := actor.OrgPath
		if scope.CanSeeWholeTree() {
			scopePath = ""
		}
		list, err := tx.ListUsers(ctx, actor.TreeID, scopePath, status)
		if err != nil {
			return err
		}
		out = make([]PersonnelDetail, 0, len(list))
		for _, u := range list {
			out = append(out, toPersonnelDetail(u))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách nhân sự: %w", err)
	}
	return out, nil
}
