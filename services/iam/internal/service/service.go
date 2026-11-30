package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

const (
	// RootPath là nhãn ltree của nút gốc (CEO) trong mỗi cây.
	RootPath = "t1"

	defaultInviteTTL = 30 * 24 * time.Hour
	maxInviteTTL     = 90 * 24 * time.Hour
	tokenBytes       = 12
)

// Service là use case IAM.
type Service struct {
	repo  Repository
	clock Clock
}

// New tạo Service. Trả lỗi nếu thiếu phụ thuộc.
func New(repo Repository, clock Clock) (*Service, error) {
	if repo == nil || clock == nil {
		return nil, errors.New("thiếu kho dữ liệu hoặc đồng hồ")
	}
	return &Service{repo: repo, clock: clock}, nil
}

// RootUser là CEO được System Admin tạo khi khởi tạo cây.
type RootUser struct {
	Email     string
	GoogleSub string
	FullName  string
}

// ProvisionTreeInput là dữ liệu để System Admin tạo một cây tổ chức mới.
type ProvisionTreeInput struct {
	Code string
	Name string
	Root RootUser
}

// InviteInput là dữ liệu để tạo link mời.
type InviteInput struct {
	ActorID            string
	NodeID             int64
	DepartmentFunction string
	Level              int
	TTL                time.Duration
	MaxUses            *int
}

// DeptApprovalInput là dữ liệu của bước 1: cấp quản lý duyệt hồ sơ.
type DeptApprovalInput struct {
	ActorID          string
	TargetID         string
	Level            int
	ActivateDirectly bool
}

// ProvisionTree tạo cây, nút gốc và tài khoản CEO ở trạng thái ACTIVE. Cây bắt đầu ở chế độ khởi tạo.
func (s *Service) ProvisionTree(ctx context.Context, in ProvisionTreeInput) (domain.Tree, domain.User, error) {
	code := strings.TrimSpace(in.Code)
	name := strings.TrimSpace(in.Name)
	email := normalizeEmail(in.Root.Email)
	if code == "" || len(code) > 50 || name == "" {
		return domain.Tree{}, domain.User{}, fmt.Errorf("tạo cây: %w", domain.ErrInvalidInput)
	}
	if !validEmail(email) || in.Root.GoogleSub == "" {
		return domain.Tree{}, domain.User{}, fmt.Errorf("tạo CEO: %w", domain.ErrInvalidInput)
	}

	var tree domain.Tree
	var root domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		t, err := tx.InsertTree(ctx, code, name, true)
		if err != nil {
			return fmt.Errorf("tạo cây tổ chức: %w", err)
		}
		node, err := tx.InsertNode(ctx, t.ID, RootPath, "Tổng Giám đốc", domain.DepartmentExecutive)
		if err != nil {
			return fmt.Errorf("tạo nút gốc: %w", err)
		}
		u := domain.User{
			Email:              email,
			GoogleSub:          in.Root.GoogleSub,
			FullName:           strings.TrimSpace(in.Root.FullName),
			TreeID:             t.ID,
			OrgNodeID:          node.ID,
			OrgPath:            node.OrgPath,
			Level:              domain.MinLevel,
			LevelCode:          domain.LevelCode(domain.MinLevel),
			DepartmentFunction: domain.DepartmentExecutive,
			Status:             domain.StatusPendingDeptApproval,
		}
		id, err := tx.InsertUser(ctx, u)
		if err != nil {
			return fmt.Errorf("tạo CEO: %w", err)
		}
		u.ID = id
		if err := s.activate(ctx, tx, &u); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, TopicOrgNodeCreated, t.ID, map[string]any{
			"tree_id":     t.ID,
			"org_node_id": node.ID,
			"org_path":    node.OrgPath,
			"node_name":   node.NodeName,
			"department":  node.DepartmentFunction,
		}); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, "", "TREE_PROVISIONED", code, map[string]any{"root_user_id": id}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		tree, root = t, u
		return nil
	})
	if err != nil {
		return domain.Tree{}, domain.User{}, fmt.Errorf("tạo cây %s: %w", code, err)
	}
	return tree, root, nil
}

// GetTree đọc thông tin cây.
func (s *Service) GetTree(ctx context.Context, id int64) (domain.Tree, error) {
	var tree domain.Tree
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		t, err := tx.GetTree(ctx, id)
		if err != nil {
			return err
		}
		tree = t
		return nil
	})
	if err != nil {
		return domain.Tree{}, fmt.Errorf("đọc cây %d: %w", id, err)
	}
	return tree, nil
}

// CreateNode thêm nút con vào cây. Nút cha phải đã tồn tại trong cùng cây.
func (s *Service) CreateNode(ctx context.Context, treeID int64, path, name, dept string) (domain.Node, error) {
	path = strings.TrimSpace(path)
	name = strings.TrimSpace(name)
	if !domain.IsValidOrgPath(path) || name == "" || !domain.IsValidDepartment(dept) {
		return domain.Node{}, fmt.Errorf("tạo nút tổ chức: %w", domain.ErrInvalidInput)
	}
	idx := strings.LastIndex(path, ".")
	if idx < 0 {
		return domain.Node{}, fmt.Errorf("tạo nút tổ chức: nút không phải gốc phải có nút cha: %w", domain.ErrInvalidInput)
	}
	parent := path[:idx]

	var node domain.Node
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		exists, err := tx.NodeExistsByPath(ctx, treeID, parent)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("nút cha %s: %w", parent, domain.ErrNotFound)
		}
		n, err := tx.InsertNode(ctx, treeID, path, name, dept)
		if err != nil {
			return err
		}
		if err := s.emit(ctx, tx, TopicOrgNodeCreated, treeID, map[string]any{
			"tree_id":     treeID,
			"org_node_id": n.ID,
			"org_path":    n.OrgPath,
			"node_name":   n.NodeName,
			"department":  n.DepartmentFunction,
		}); err != nil {
			return err
		}
		node = n
		return nil
	})
	if err != nil {
		return domain.Node{}, fmt.Errorf("tạo nút %s: %w", path, err)
	}
	return node, nil
}

// CreateInviteLink tạo link mời cho một nút trong nhánh của người tạo. Người tạo phải là cấp quản lý đang hoạt động.
func (s *Service) CreateInviteLink(ctx context.Context, in InviteInput) (domain.InviteLink, error) {
	ttl := in.TTL
	if ttl == 0 {
		ttl = defaultInviteTTL
	}
	if ttl < 0 || ttl > maxInviteTTL || (in.MaxUses != nil && *in.MaxUses <= 0) {
		return domain.InviteLink{}, fmt.Errorf("tạo link mời: %w", domain.ErrInvalidInput)
	}
	if !domain.IsValidDepartment(in.DepartmentFunction) {
		return domain.InviteLink{}, fmt.Errorf("tạo link mời: bộ phận không hợp lệ: %w", domain.ErrInvalidInput)
	}

	token, err := newToken()
	if err != nil {
		return domain.InviteLink{}, fmt.Errorf("sinh token link mời: %w", err)
	}

	var link domain.InviteLink
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, in.ActorID)
		if err != nil {
			return err
		}
		node, err := tx.GetNode(ctx, in.NodeID)
		if err != nil {
			return err
		}
		if node.TreeID != actor.TreeID || !domain.IsAncestorPath(actor.OrgPath, node.OrgPath) {
			return fmt.Errorf("nút nằm ngoài nhánh quản lý: %w", domain.ErrForbidden)
		}
		if !domain.IsValidLevel(in.Level) || in.Level <= actor.Level {
			return fmt.Errorf("cấp mời phải thấp hơn cấp của người tạo link: %w", domain.ErrInvalidInput)
		}

		l := domain.InviteLink{
			Token:              token,
			CreatedByUserID:    actor.ID,
			TargetNodeID:       node.ID,
			DepartmentFunction: in.DepartmentFunction,
			DefaultLevel:       in.Level,
			MaxUses:            in.MaxUses,
			ExpiresAt:          s.clock.Now().UTC().Add(ttl),
		}
		if err := tx.InsertInvite(ctx, l, actor.ID, actor.Level); err != nil {
			return fmt.Errorf("lưu link mời: %w", err)
		}
		if err := tx.InsertAudit(ctx, actor.ID, "INVITE_CREATED", node.OrgPath, map[string]any{
			"level":      in.Level,
			"department": in.DepartmentFunction,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		link = l
		return nil
	})
	if err != nil {
		return domain.InviteLink{}, fmt.Errorf("tạo link mời: %w", err)
	}
	return link, nil
}

// SignupWithInvite tạo tài khoản ở trạng thái chờ duyệt bộ phận khi người dùng đăng ký bằng link mời.
// Token Google phải được xác minh trước khi gọi hàm này.
func (s *Service) SignupWithInvite(ctx context.Context, profile domain.GoogleProfile, token string) (domain.User, error) {
	email := normalizeEmail(profile.Email)
	if profile.Sub == "" || !validEmail(email) || !profile.EmailVerified || token == "" {
		return domain.User{}, fmt.Errorf("đăng ký qua link mời: %w", domain.ErrInvalidInput)
	}

	var user domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		link, err := tx.ConsumeInvite(ctx, token, s.clock.Now().UTC())
		if err != nil {
			return err
		}
		creator, err := tx.GetUser(ctx, link.CreatedByUserID, false)
		if err != nil {
			return err
		}
		if creator.Status != domain.StatusActive || !domain.CanManage(creator.Level) {
			return fmt.Errorf("người tạo link không còn quyền quản lý: %w", domain.ErrInviteUnusable)
		}
		node, err := tx.GetNode(ctx, link.TargetNodeID)
		if err != nil {
			return err
		}

		u := domain.User{
			Email:              email,
			GoogleSub:          profile.Sub,
			FullName:           strings.TrimSpace(profile.FullName),
			TreeID:             node.TreeID,
			OrgNodeID:          node.ID,
			OrgPath:            node.OrgPath,
			Level:              link.DefaultLevel,
			LevelCode:          domain.LevelCode(link.DefaultLevel),
			DepartmentFunction: link.DepartmentFunction,
			Status:             domain.StatusPendingDeptApproval,
		}
		id, err := tx.InsertUser(ctx, u)
		if err != nil {
			return fmt.Errorf("tạo tài khoản: %w", err)
		}
		u.ID = id
		if err := tx.InsertAudit(ctx, id, "USER_SIGNUP_VIA_INVITE", id, map[string]any{
			"invite_creator_id": creator.ID,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		user = u
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("đăng ký qua link mời: %w", err)
	}
	return user, nil
}

// ApproveDeptStep là bước 1: cấp quản lý trong nhánh duyệt hồ sơ và gán cấp bậc.
// Khi ActivateDirectly = true, chỉ được dùng khi cây đang ở chế độ khởi tạo (bootstrap).
func (s *Service) ApproveDeptStep(ctx context.Context, in DeptApprovalInput) (domain.User, error) {
	if !domain.IsValidLevel(in.Level) {
		return domain.User{}, fmt.Errorf("duyệt bước 1: cấp bậc không hợp lệ: %w", domain.ErrInvalidInput)
	}

	var result domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, in.ActorID)
		if err != nil {
			return err
		}
		target, err := tx.GetUser(ctx, in.TargetID, true)
		if err != nil {
			return err
		}
		if target.ID == actor.ID || target.TreeID != actor.TreeID ||
			!domain.IsAncestorPath(actor.OrgPath, target.OrgPath) {
			return fmt.Errorf("hồ sơ nằm ngoài nhánh quản lý: %w", domain.ErrForbidden)
		}
		if in.Level <= actor.Level {
			return fmt.Errorf("chỉ được gán cấp thấp hơn cấp của mình: %w", domain.ErrInvalidInput)
		}

		next := domain.StatusPendingHRApproval
		if in.ActivateDirectly {
			next = domain.StatusActive
		}
		if err := domain.ValidateTransition(target.Status, next); err != nil {
			return err
		}

		tree, err := tx.GetTree(ctx, actor.TreeID)
		if err != nil {
			return err
		}
		if in.ActivateDirectly && !tree.IsBootstrapMode {
			return fmt.Errorf("cây đã kết thúc chế độ khởi tạo, phải qua HR: %w", domain.ErrForbidden)
		}

		target.Level = in.Level
		target.LevelCode = domain.LevelCode(in.Level)
		if in.ActivateDirectly {
			if err := s.activate(ctx, tx, &target); err != nil {
				return err
			}
			if target.DepartmentFunction == domain.DepartmentHR && in.Level <= domain.MaxManagerLevel {
				if err := tx.SetTreeBootstrap(ctx, tree.ID, false); err != nil {
					return err
				}
			}
		} else {
			target.Status = next
			if err := tx.SaveUser(ctx, target); err != nil {
				return fmt.Errorf("lưu hồ sơ: %w", err)
			}
		}

		if err := tx.InsertAudit(ctx, actor.ID, "USER_STEP1_APPROVED", target.ID, map[string]any{
			"level":             in.Level,
			"activate_directly": in.ActivateDirectly,
			"status":            string(target.Status),
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		result = target
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("duyệt bước 1: %w", err)
	}
	return result, nil
}

// ActivateByHR là bước 2: HR cùng cây kích hoạt hồ sơ đã qua bước 1 và cấp mã nhân viên.
func (s *Service) ActivateByHR(ctx context.Context, actorID, targetID string) (domain.User, error) {
	var result domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, actorID)
		if err != nil {
			return err
		}
		if actor.DepartmentFunction != domain.DepartmentHR {
			return fmt.Errorf("chỉ HR được kích hoạt hồ sơ: %w", domain.ErrForbidden)
		}
		target, err := tx.GetUser(ctx, targetID, true)
		if err != nil {
			return err
		}
		if target.TreeID != actor.TreeID {
			return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
		}
		if err := domain.ValidateTransition(target.Status, domain.StatusActive); err != nil {
			return err
		}
		if err := s.activate(ctx, tx, &target); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, actor.ID, "USER_ACTIVATED_BY_HR", target.ID, map[string]any{
			"employee_code": target.EmployeeCode,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		result = target
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("kích hoạt hồ sơ: %w", err)
	}
	return result, nil
}

// DeactivateInput là dữ liệu để HR cho nghỉ việc một nhân viên trong cùng cây.
type DeactivateInput struct {
	ActorID  string
	TargetID string
}

// ReactivateInput là dữ liệu để tái tuyển dụng (kích hoạt lại) một hồ sơ đã INACTIVE.
// Mã nhân viên cũ được giữ nguyên. Level, DepartmentFunction và NodeID là vị trí mới;
// NodeID = 0 nghĩa là giữ nút cũ.
type ReactivateInput struct {
	ActorID            string
	TargetID           string
	Level              int
	DepartmentFunction string
	NodeID             int64
}

// Deactivate chuyển hồ sơ ACTIVE sang INACTIVE khi nhân viên nghỉ việc. Chỉ HR cùng cây được thực hiện.
// Mã nhân viên và user_id được giữ nguyên để tái tuyển dụng sau này.
func (s *Service) Deactivate(ctx context.Context, in DeactivateInput) (domain.User, error) {
	var result domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, in.ActorID)
		if err != nil {
			return err
		}
		if actor.DepartmentFunction != domain.DepartmentHR {
			return fmt.Errorf("chỉ HR được cho nghỉ việc: %w", domain.ErrForbidden)
		}
		target, err := tx.GetUser(ctx, in.TargetID, true)
		if err != nil {
			return err
		}
		if target.ID == actor.ID {
			return fmt.Errorf("HR không được tự cho nghỉ việc: %w", domain.ErrForbidden)
		}
		if target.TreeID != actor.TreeID {
			return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
		}
		if err := domain.ValidateTransition(target.Status, domain.StatusInactive); err != nil {
			return err
		}

		target.Status = domain.StatusInactive
		target.DeactivatedAt = s.clock.Now().UTC()
		if err := tx.SaveUser(ctx, target); err != nil {
			return fmt.Errorf("lưu hồ sơ: %w", err)
		}
		if err := s.emit(ctx, tx, TopicUserDeactivated, target.TreeID, map[string]any{
			"user_id":       target.ID,
			"employee_code": target.EmployeeCode,
			"org_node_id":   target.OrgNodeID,
			"org_path":      target.OrgPath,
		}); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, actor.ID, "USER_DEACTIVATED", target.ID, map[string]any{
			"employee_code": target.EmployeeCode,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		result = target
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("cho nghỉ việc: %w", err)
	}
	return result, nil
}

// Reactivate chuyển hồ sơ INACTIVE về ACTIVE khi tái tuyển dụng. Giữ nguyên user_id và mã nhân viên.
// HR cùng cây hoặc cấp quản lý là tổ tiên của hồ sơ được thực hiện.
// Cấp quản lý (không phải HR) chỉ được gán cấp thấp hơn cấp của mình và nút trong nhánh của mình.
func (s *Service) Reactivate(ctx context.Context, in ReactivateInput) (domain.User, error) {
	if !domain.IsValidLevel(in.Level) || !domain.IsValidDepartment(in.DepartmentFunction) {
		return domain.User{}, fmt.Errorf("tái tuyển dụng: %w", domain.ErrInvalidInput)
	}

	var result domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, in.ActorID)
		if err != nil {
			return err
		}
		target, err := tx.GetUser(ctx, in.TargetID, true)
		if err != nil {
			return err
		}
		if target.TreeID != actor.TreeID {
			return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
		}
		isHR := actor.DepartmentFunction == domain.DepartmentHR
		if !isHR && !domain.IsAncestorPath(actor.OrgPath, target.OrgPath) {
			return fmt.Errorf("hồ sơ nằm ngoài nhánh quản lý: %w", domain.ErrForbidden)
		}
		if !isHR && in.Level <= actor.Level {
			return fmt.Errorf("chỉ được gán cấp thấp hơn cấp của mình: %w", domain.ErrInvalidInput)
		}
		if err := domain.ValidateTransition(target.Status, domain.StatusActive); err != nil {
			return err
		}

		if in.NodeID != 0 && in.NodeID != target.OrgNodeID {
			node, err := tx.GetNode(ctx, in.NodeID)
			if err != nil {
				return err
			}
			if node.TreeID != actor.TreeID || (!isHR && !domain.IsAncestorPath(actor.OrgPath, node.OrgPath)) {
				return fmt.Errorf("nút nằm ngoài nhánh quản lý: %w", domain.ErrForbidden)
			}
			target.OrgNodeID = node.ID
			target.OrgPath = node.OrgPath
		}

		target.Level = in.Level
		target.LevelCode = domain.LevelCode(in.Level)
		target.DepartmentFunction = in.DepartmentFunction
		target.Status = domain.StatusActive
		target.ReactivatedAt = s.clock.Now().UTC()
		if err := tx.SaveUser(ctx, target); err != nil {
			return fmt.Errorf("lưu hồ sơ: %w", err)
		}
		if err := s.emitUserActivated(ctx, tx, target); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, actor.ID, "USER_REACTIVATED", target.ID, map[string]any{
			"employee_code": target.EmployeeCode,
			"level":         in.Level,
			"department":    in.DepartmentFunction,
			"node_path":     target.OrgPath,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		result = target
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("tái tuyển dụng: %w", err)
	}
	return result, nil
}

// TransferInput là dữ liệu để điều chuyển nhân sự sang nút tổ chức khác.
type TransferInput struct {
	ActorID            string
	TargetID           string
	NodeID             int64
	Level              int
	DepartmentFunction string
}

// TransferUser điều chuyển nhân sự đang hoạt động sang nút tổ chức khác.
//
// Chỉ HR cùng cây được thực hiện việc điều chuyển. Sự kiện phát ra là
// crm.iam.user_transferred, cần thiết để Giai đoạn 3 dựng lại kênh chat theo
// nhánh mà không phải sửa cấu trúc dữ liệu lúc đó.
func (s *Service) TransferUser(ctx context.Context, in TransferInput) (domain.User, error) {
	if !domain.IsValidLevel(in.Level) || !domain.IsValidDepartment(in.DepartmentFunction) {
		return domain.User{}, fmt.Errorf("điều chuyển nhân sự: %w", domain.ErrInvalidInput)
	}
	if in.NodeID <= 0 {
		return domain.User{}, fmt.Errorf("điều chuyển nhân sự: %w", domain.ErrInvalidInput)
	}

	var result domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, in.ActorID)
		if err != nil {
			return err
		}
		if actor.DepartmentFunction != domain.DepartmentHR {
			return fmt.Errorf("chỉ HR được điều chuyển nhân sự: %w", domain.ErrForbidden)
		}
		target, err := tx.GetUser(ctx, in.TargetID, true)
		if err != nil {
			return err
		}
		if target.TreeID != actor.TreeID {
			return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
		}
		if target.Status != domain.StatusActive {
			return fmt.Errorf("chỉ điều chuyển được hồ sơ đang hoạt động: %w", domain.ErrInvalidInput)
		}
		node, err := tx.GetNode(ctx, in.NodeID)
		if err != nil {
			return err
		}
		if node.TreeID != actor.TreeID {
			return fmt.Errorf("nút thuộc cây khác: %w", domain.ErrForbidden)
		}

		oldNodeID := target.OrgNodeID
		oldPath := target.OrgPath

		target.OrgNodeID = node.ID
		target.OrgPath = node.OrgPath
		target.Level = in.Level
		target.LevelCode = domain.LevelCode(in.Level)
		target.DepartmentFunction = in.DepartmentFunction
		if err := tx.SaveUser(ctx, target); err != nil {
			return fmt.Errorf("lưu hồ sơ: %w", err)
		}
		if err := tx.InsertAudit(ctx, actor.ID, "USER_TRANSFERRED", target.ID, map[string]any{
			"employee_code":   target.EmployeeCode,
			"old_org_node_id": oldNodeID,
			"new_org_node_id": node.ID,
			"old_org_path":    oldPath,
			"new_org_path":    node.OrgPath,
			"level":           in.Level,
			"department":      in.DepartmentFunction,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		if err := s.emit(ctx, tx, TopicUserTransferred, actor.TreeID, map[string]any{
			"user_id":         target.ID,
			"employee_code":   target.EmployeeCode,
			"old_org_node_id": oldNodeID,
			"new_org_node_id": node.ID,
			"old_org_path":    oldPath,
			"new_org_path":    node.OrgPath,
			"level":           in.Level,
			"department":      in.DepartmentFunction,
		}); err != nil {
			return err
		}
		result = target
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("điều chuyển nhân sự: %w", err)
	}
	return result, nil
}

// LoginWithGoogle tìm hồ sơ theo google_sub đã xác minh. Chỉ hồ sơ ACTIVE mới được đăng nhập.
// Nếu Google chưa gắn với hồ sơ nào, trả ErrNotFound để tầng HTTP trả lời đúng.
func (s *Service) LoginWithGoogle(ctx context.Context, profile domain.GoogleProfile) (domain.User, error) {
	if profile.Sub == "" || !profile.EmailVerified {
		return domain.User{}, fmt.Errorf("đăng nhập Google: %w", domain.ErrInvalidInput)
	}
	var user domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		u, err := tx.GetUserByGoogleSub(ctx, profile.Sub)
		if errors.Is(err, domain.ErrNotFound) {
			// Không phân biệt "chưa có hồ sơ" với "chưa kích hoạt" để không lộ thông tin tài khoản.
			return fmt.Errorf("tài khoản Google chưa gắn với hồ sơ đang hoạt động: %w", domain.ErrForbidden)
		}
		if err != nil {
			return err
		}
		if u.Status != domain.StatusActive {
			return fmt.Errorf("tài khoản Google chưa gắn với hồ sơ đang hoạt động: %w", domain.ErrForbidden)
		}
		user = u
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("đăng nhập Google: %w", err)
	}
	return user, nil
}

// AuthenticateUser đọc người dùng theo ID có trong token và xác nhận hồ sơ vẫn ACTIVE.
// Được gọi ở mỗi request có xác thực, nên phiên bị thu hồi ngay khi hồ sơ rời trạng thái ACTIVE.
func (s *Service) AuthenticateUser(ctx context.Context, userID string) (domain.User, error) {
	var user domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		u, err := tx.GetUser(ctx, userID, false)
		if err != nil {
			return err
		}
		if u.Status != domain.StatusActive {
			return fmt.Errorf("tài khoản không còn hoạt động: %w", domain.ErrForbidden)
		}
		user = u
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("xác thực người dùng: %w", err)
	}
	return user, nil
}

// activate cấp mã nhân viên, chuyển hồ sơ sang ACTIVE và lưu lại. Gọi trong transaction.
func (s *Service) activate(ctx context.Context, tx Tx, u *domain.User) error {
	code, err := tx.NextEmployeeCode(ctx)
	if err != nil {
		return fmt.Errorf("cấp mã nhân viên: %w", err)
	}
	u.EmployeeCode = code
	u.Status = domain.StatusActive
	u.ActivatedAt = s.clock.Now().UTC()
	if err := tx.SaveUser(ctx, *u); err != nil {
		return fmt.Errorf("kích hoạt hồ sơ: %w", err)
	}
	return s.emitUserActivated(ctx, tx, *u)
}

// emitUserActivated ghi sự kiện crm.iam.user_activated vào outbox.
func (s *Service) emitUserActivated(ctx context.Context, tx Tx, u domain.User) error {
	return s.emit(ctx, tx, TopicUserActivated, u.TreeID, map[string]any{
		"user_id":       u.ID,
		"employee_code": u.EmployeeCode,
		"org_node_id":   u.OrgNodeID,
		"org_path":      u.OrgPath,
		"level":         u.Level,
		"department":    u.DepartmentFunction,
	})
}

// requireManager tải người thực hiện và kiểm tra họ là cấp quản lý đang hoạt động.
func requireManager(ctx context.Context, tx Tx, actorID string) (domain.User, error) {
	actor, err := tx.GetUser(ctx, actorID, false)
	if err != nil {
		return domain.User{}, err
	}
	if actor.Status != domain.StatusActive || !domain.CanManage(actor.Level) {
		return domain.User{}, fmt.Errorf("người thực hiện không phải cấp quản lý đang hoạt động: %w", domain.ErrForbidden)
	}
	return actor, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validEmail(email string) bool {
	at := strings.LastIndex(email, "@")
	return at > 0 && at < len(email)-1
}

func newToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
