package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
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
	// defaultTokenVersionSyncLimit là số bản ghi tối đa đồng bộ lên Valkey
	// lúc khởi động. Số này đủ lớn cho môi trường phát triển; môi trường
	// thật có thể cấu hình qua biến môi trường.
	defaultTokenVersionSyncLimit = 10000
)

// Service là use case IAM.
type Service struct {
	repo  Repository
	clock Clock
	// tokenVersions lưu bản sao số thứ tự phiên trên Valkey để Gateway/BFF
	// thu hồi phiên tức thì. Có thể nil: khi không cấu hình Valkey thì IAM
	// vẫn chạy, chỉ không có bản sao để Gateway đọc.
	tokenVersions TokenVersionStore
	// refreshTokens phát hành và xoay vòng refresh token.
	//
	// `yeucau.md` §5.4 yêu cầu refresh token xoay vòng gắn `device_id`.
	refreshTokens *RefreshTokenIssuer
	// adminAuth xử lý băm mật khẩu và mã hóa bí mật TOTP của System Admin.
	//
	// Có thể nil: khi luồng quản trị không được bật, IAM chỉ phục vụ tài
	// khoản nghiệp vụ.
	adminAuth *AdminAuthenticator
	// logger ghi cảnh báo khi không đồng bộ được bản sao số thứ tự phiên.
	logger *slog.Logger
	// capabilityCache lưu bản sao quyền hiệu lực trên Valkey.
	//
	// Gateway/BFF đọc bản sao này để chặn API theo quyền mà không phải gọi
	// IAM ở mỗi request. Khi quyền thay đổi, IAM ghi lại bản sao mới để
	// việc thu quyền có hiệu lực tức thì.
	//
	// Có thể nil: khi không cấu hình Valkey thì IAM vẫn chạy, chỉ là Gateway
	// phải dựa vào claim `caps` trong token.
	capabilityCache CapabilityStore
	// leadData đọc dữ liệu lead của một cây từ service Lead, phục vụ tầng
	// quản trị xuyên cây (phiên 38).
	//
	// Có thể nil: khi chưa cấu hình cầu nối thì các endpoint đọc dữ liệu
	// lead trả lỗi rõ ràng, còn phần còn lại của IAM vẫn chạy bình thường.
	leadData LeadDataReader
	// notifyPolicy đọc và ghi chính sách thông báo cấp cây của service Thông
	// báo, phục vụ tầng quản trị xuyên cây (phiên 38).
	//
	// Có thể nil: khi chưa cấu hình cầu nối thì các endpoint cấu hình thông
	// báo theo cây trả lỗi rõ ràng, còn phần còn lại của IAM vẫn chạy bình
	// thường.
	notifyPolicy NotifyPolicyReader
}

// New tạo Service. Trả lỗi nếu thiếu phụ thuộc.
func New(repo Repository, clock Clock) (*Service, error) {
	return NewWithTokenVersions(repo, clock, nil, nil)
}

// NewWithTokenVersions tạo Service có kèm nơi lưu bản sao số thứ tự phiên.
//
// tokenVersions có thể nil, nghĩa là IAM không ghi bản sao lên Valkey. Việc này
// không làm hỏng nghiệp vụ: số thứ tự phiên vẫn được tăng và lưu trong
// PostgreSQL, chỉ là Gateway chưa biết để thu hồi phiên ngay lập tức.
//
// logger có thể nil, khi đó dùng slog mặc định.
func NewWithTokenVersions(repo Repository, clock Clock, tokenVersions TokenVersionStore, logger *slog.Logger) (*Service, error) {
	if repo == nil || clock == nil {
		return nil, errors.New("thiếu kho dữ liệu hoặc đồng hồ")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		repo:          repo,
		clock:         clock,
		tokenVersions: tokenVersions,
		refreshTokens: NewRefreshTokenIssuer(0),
		logger:        logger,
	}, nil
}

// SetAdminAuthenticator gắn bộ xác thực System Admin vào service.
//
// Gọi lúc khởi động khi bật luồng quản trị. Không có authenticator thì mọi
// thao tác quản trị trả lỗi rõ ràng.
func (s *Service) SetAdminAuthenticator(a *AdminAuthenticator) {
	s.adminAuth = a
}

// SetLeadDataReader gắn cầu nối đọc dữ liệu lead của service Lead.
//
// Gọi lúc khởi động khi cấu hình cầu nối nội bộ. Không có cầu nối thì các
// endpoint đọc dữ liệu lead xuyên cây trả lỗi rõ ràng.
func (s *Service) SetLeadDataReader(r LeadDataReader) {
	s.leadData = r
}

// SetNotifyPolicyReader gắn cầu nối chính sách thông báo của service Thông báo.
//
// Gọi lúc khởi động khi cấu hình cầu nối nội bộ. Không có cầu nối thì các
// endpoint cấu hình thông báo theo cây trả lỗi rõ ràng.
func (s *Service) SetNotifyPolicyReader(r NotifyPolicyReader) {
	s.notifyPolicy = r
}

// SetCapabilityStore gắn nơi lưu bản sao quyền trên Valkey.
//
// Gọi lúc khởi động khi có cấu hình Valkey. Không có store thì việc thay đổi
// quyền vẫn thành công, nhưng Gateway/BFF chỉ biết quyền qua claim `caps`
// trong token cho tới khi token được làm mới.
func (s *Service) SetCapabilityStore(c CapabilityStore) {
	s.capabilityCache = c
}

// RootUser là CEO được System Admin tạo khi khởi tạo cây.
//
// GoogleSub có thể rỗng: hồ sơ CEO do Admin tạo trước, lần đầu CEO đăng
// nhập bằng Google thì hệ thống tự liên kết (`yeucau.md` §2.1 Cách 2).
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
	if !validEmail(email) {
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

// GetTreeByCode đọc cây theo mã cây. Không có thì trả ErrNotFound.
func (s *Service) GetTreeByCode(ctx context.Context, code string) (domain.Tree, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return domain.Tree{}, fmt.Errorf("đọc cây theo mã: %w", domain.ErrInvalidInput)
	}
	var tree domain.Tree
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		t, err := tx.GetTreeByCode(ctx, code)
		if err != nil {
			return err
		}
		tree = t
		return nil
	})
	if err != nil {
		return domain.Tree{}, fmt.Errorf("đọc cây theo mã %s: %w", code, err)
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

// CreateAccountInput là dữ liệu để tạo tài khoản thủ công cho một nút tổ chức.
//
// Đây là "Cách 2" trong `yeucau.md` §2.1: Admin (hoặc Giám đốc ở chế độ
// Bootstrap) tạo hồ sơ trước cho nhân sự. Lần đầu nhân sự đăng nhập bằng
// Google, hệ thống tự liên kết `google_sub` vào hồ sơ đó.
type CreateAccountInput struct {
	ActorID    string
	Email      string
	FullName   string
	Level      int
	Department string
	OrgPath    string
	// ActivateDirectly kích hoạt hồ sơ ngay, bỏ qua bước duyệt.
	//
	// Chỉ dùng được khi cây đang ở chế độ khởi tạo (bootstrap).
	ActivateDirectly bool
}

// CreateAccount tạo hồ sơ người dùng mới cho một nút tổ chức.
//
// Người thực hiện phải là cấp quản lý đang hoạt động, và nút đích phải nằm
// trong nhánh quản lý của họ. Cấp được gán phải thấp hơn cấp của người thực
// hiện.
//
// Hồ sơ mới luôn bắt đầu ở trạng thái chờ duyệt, trừ khi
// `ActivateDirectly = true` và cây đang ở chế độ khởi tạo.
func (s *Service) CreateAccount(ctx context.Context, in CreateAccountInput) (domain.User, error) {
	email := normalizeEmail(in.Email)
	if !validEmail(email) || !domain.IsValidLevel(in.Level) || !domain.IsValidDepartment(in.Department) {
		return domain.User{}, fmt.Errorf("tạo tài khoản: %w", domain.ErrInvalidInput)
	}
	if !domain.IsValidOrgPath(in.OrgPath) {
		return domain.User{}, fmt.Errorf("tạo tài khoản: %w", domain.ErrInvalidInput)
	}

	var result domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, in.ActorID)
		if err != nil {
			return err
		}
		if in.Level <= actor.Level {
			return fmt.Errorf("chỉ được gán cấp thấp hơn cấp của mình: %w", domain.ErrInvalidInput)
		}
		node, err := tx.GetNodeByPath(ctx, actor.TreeID, in.OrgPath)
		if err != nil {
			return fmt.Errorf("nút tổ chức %s: %w", in.OrgPath, err)
		}
		if !domain.IsAncestorPath(actor.OrgPath, node.OrgPath) {
			return fmt.Errorf("nút nằm ngoài nhánh quản lý: %w", domain.ErrForbidden)
		}

		tree, err := tx.GetTree(ctx, actor.TreeID)
		if err != nil {
			return err
		}
		if in.ActivateDirectly && !tree.IsBootstrapMode {
			return fmt.Errorf("cây đã kết thúc chế độ khởi tạo, phải qua HR: %w", domain.ErrForbidden)
		}

		u := domain.User{
			Email:              email,
			FullName:           strings.TrimSpace(in.FullName),
			TreeID:             actor.TreeID,
			OrgNodeID:          node.ID,
			OrgPath:            node.OrgPath,
			Level:              in.Level,
			LevelCode:          domain.LevelCode(in.Level),
			DepartmentFunction: in.Department,
			Status:             domain.StatusPendingDeptApproval,
		}
		id, err := tx.InsertUser(ctx, u)
		if err != nil {
			return fmt.Errorf("tạo tài khoản: %w", err)
		}
		u.ID = id

		if in.ActivateDirectly {
			if err := s.activate(ctx, tx, &u); err != nil {
				return err
			}
			if u.DepartmentFunction == domain.DepartmentHR && u.Level <= domain.MaxManagerLevel {
				if err := tx.SetTreeBootstrap(ctx, tree.ID, false); err != nil {
					return err
				}
			}
		} else if err := tx.SaveUser(ctx, u); err != nil {
			return fmt.Errorf("lưu hồ sơ: %w", err)
		}

		if err := tx.InsertAudit(ctx, actor.ID, "USER_CREATED_BY_MANAGER", u.ID, map[string]any{
			"email":           u.Email,
			"level":           u.Level,
			"department":      u.DepartmentFunction,
			"org_path":        u.OrgPath,
			"activate_direct": in.ActivateDirectly,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		result = u
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("tạo tài khoản: %w", err)
	}
	return result, nil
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
		// Bước 2 là việc của bộ phận Nhân sự. CEO cũng được can thiệp khi bộ
		// phận Nhân sự vắng mặt (`yeucau.md` §2.4.B.1 "Quyền can thiệp").
		// Cùng quy tắc với quyền `hr.manage` mà Gateway kiểm ở tầng edge.
		if !domain.ActorFromUser(actor).CanManageHRLifecycle() {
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
//
// Khi chuyển sang INACTIVE, số thứ tự phiên `token_version` được tăng 1 trong
// cùng transaction. Đây là yêu cầu của `yeucau.md` §5.4: đá văng phiên làm việc
// trong vòng dưới 1 giây. Sau khi transaction commit, bản sao giá trị mới được
// ghi lên Valkey để Gateway/BFF từ chối các token đã phát.
func (s *Service) Deactivate(ctx context.Context, in DeactivateInput) (domain.User, error) {
	var result domain.User
	var newVersion int64
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, in.ActorID)
		if err != nil {
			return err
		}
		// HR quản lý vòng đời nhân sự; CEO được can thiệp khi HR vắng mặt
		// (`yeucau.md` §2.4.B.1 "Quyền can thiệp").
		if !domain.ActorFromUser(actor).CanManageHRLifecycle() {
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
		// Tăng số thứ tự phiên trong cùng transaction với đổi trạng thái, nên
		// không có trường hợp hồ sơ đã nghỉ việc mà phiên chưa bị thu hồi.
		version, err := tx.BumpTokenVersion(ctx, target.ID)
		if err != nil {
			return fmt.Errorf("tăng số thứ tự phiên: %w", err)
		}
		newVersion = version
		target.TokenVersion = version
		if err := s.emit(ctx, tx, TopicUserDeactivated, target.TreeID, map[string]any{
			"user_id":       target.ID,
			"tree_id":       target.TreeID,
			"employee_code": target.EmployeeCode,
			"org_node_id":   target.OrgNodeID,
			"org_path":      target.OrgPath,
			"token_version": version,
		}); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, actor.ID, "USER_DEACTIVATED", target.ID, map[string]any{
			"employee_code": target.EmployeeCode,
			"token_version": version,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		result = target
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("cho nghỉ việc: %w", err)
	}
	// Ghi bản sao lên Valkey sau khi transaction đã commit. Lỗi ghi không làm
	// hỏng nghiệp vụ: số thứ tự phiên đã được lưu trong PostgreSQL, và
	// Gateway sẽ fail-open nếu không đọc được Valkey.
	s.syncTokenVersion(ctx, result.ID, newVersion)
	// Thu hồi refresh token của nhân sự vừa nghỉ việc.
	//
	// Refresh token đã bị vô hiệu hoá ngầm vì `token_version` tăng, nhưng thu
	// hồi tường minh giúp dữ liệu sạch và chặn luôn trường hợp client đang
	// giữ cookie cũ.
	if err := s.ThuHoiRefreshTokenTheoUser(ctx, result.ID); err != nil {
		s.logger.Warn("không thu hồi được refresh token khi cho nghỉ việc",
			"user_id", result.ID, "error", err)
	}
	return result, nil
}

// syncTokenVersion ghi bản sao số thứ tự phiên lên Valkey.
//
// Lỗi ghi chỉ được ghi nhận, không trả về: số thứ tự phiên trong PostgreSQL là
// nguồn sự thật, Valkey chỉ là bản sao phục vụ Gateway. Chặn nhầm người dùng
// hợp lệ tệ hơn là không chặn.
func (s *Service) syncTokenVersion(ctx context.Context, userID string, version int64) {
	if s.tokenVersions == nil || userID == "" || version <= 0 {
		return
	}
	if err := s.tokenVersions.SetTokenVersion(ctx, userID, version); err != nil {
		s.logger.Warn("không ghi được bản sao token_version lên Valkey",
			"user_id", userID, "token_version", version, "error", err)
	}
}

// Reactivate chuyển hồ sơ INACTIVE về ACTIVE khi tái tuyển dụng. Giữ nguyên user_id và mã nhân viên.
// HR cùng cây hoặc cấp quản lý là tổ tiên của hồ sơ được thực hiện.
// Cấp quản lý (không phải HR) chỉ được gán cấp thấp hơn cấp của mình và nút trong nhánh của mình.
//
// Số thứ tự phiên `token_version` được tăng 1. Lý do: token đã phát trước khi
// nhân sự nghỉ việc vẫn mang giá trị cũ. Nếu không tăng, token cũ sẽ sống lại
// khi nhân sự được tuyển lại, vì Gateway chỉ từ chối token có claim nhỏ hơn
// giá trị đang hiệu lực.
func (s *Service) Reactivate(ctx context.Context, in ReactivateInput) (domain.User, error) {
	if !domain.IsValidLevel(in.Level) || !domain.IsValidDepartment(in.DepartmentFunction) {
		return domain.User{}, fmt.Errorf("tái tuyển dụng: %w", domain.ErrInvalidInput)
	}

	var result domain.User
	var newVersion int64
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
		// HR và CEO xem toàn cây; cấp quản lý khác chỉ thao tác trong nhánh
		// của mình (`yeucau.md` §2.2 "Nguyên tắc bất biến của Cây").
		isWholeTree := domain.ActorFromUser(actor).CanSeeWholeTree()
		if !isWholeTree && !domain.IsAncestorPath(actor.OrgPath, target.OrgPath) {
			return fmt.Errorf("hồ sơ nằm ngoài nhánh quản lý: %w", domain.ErrForbidden)
		}
		if !isWholeTree && in.Level <= actor.Level {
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
			if node.TreeID != actor.TreeID || (!isWholeTree && !domain.IsAncestorPath(actor.OrgPath, node.OrgPath)) {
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
		// Tăng số thứ tự phiên để token phát trước khi nghỉ việc không sống lại.
		version, err := tx.BumpTokenVersion(ctx, target.ID)
		if err != nil {
			return fmt.Errorf("tăng số thứ tự phiên: %w", err)
		}
		newVersion = version
		target.TokenVersion = version
		if err := s.emitUserActivated(ctx, tx, target); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, actor.ID, "USER_REACTIVATED", target.ID, map[string]any{
			"employee_code": target.EmployeeCode,
			"level":         in.Level,
			"department":    in.DepartmentFunction,
			"node_path":     target.OrgPath,
			"token_version": version,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		result = target
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("tái tuyển dụng: %w", err)
	}
	// Ghi bản sao lên Valkey sau khi transaction đã commit.
	s.syncTokenVersion(ctx, result.ID, newVersion)
	// Thu hồi refresh token của nhân sự vừa nghỉ việc.
	//
	// Refresh token đã bị vô hiệu hoá ngầm vì `token_version` tăng, nhưng thu
	// hồi tường minh giúp dữ liệu sạch và chặn luôn trường hợp client đang
	// giữ cookie cũ.
	if err := s.ThuHoiRefreshTokenTheoUser(ctx, result.ID); err != nil {
		s.logger.Warn("không thu hồi được refresh token khi tái tuyển dụng",
			"user_id", result.ID, "error", err)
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
		// HR quản lý vòng đời nhân sự; CEO được can thiệp khi HR vắng mặt
		// (`yeucau.md` §2.4.B.1 "Quyền can thiệp").
		if !domain.ActorFromUser(actor).CanManageHRLifecycle() {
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

// bindGoogleAccount gắn Google ID vào hồ sơ đã tạo trước, cùng email.
//
// Đây là "Cách 2" trong `yeucau.md` §2.1: Admin tạo hồ sơ trước cho nhân sự,
// lần đầu nhân sự đăng nhập bằng Google thì hệ thống tự liên kết.
//
// Chỉ liên kết được khi hồ sơ ACTIVE và chưa gắn Google ID nào. Nếu email
// trùng với hồ sơ đã gắn Google ID khác thì không liên kết, vì lúc đó hai
// người đang tranh một tài khoản.
func (s *Service) bindGoogleAccount(ctx context.Context, tx Tx, profile domain.GoogleProfile) (domain.User, error) {
	u, err := tx.GetUserByEmail(ctx, profile.Email)
	if err != nil {
		return domain.User{}, err
	}
	if u.Status != domain.StatusActive {
		return domain.User{}, domain.ErrForbidden
	}
	if u.GoogleSub != "" {
		return domain.User{}, domain.ErrConflict
	}
	if err := tx.BindGoogleSub(ctx, u.ID, profile.Sub); err != nil {
		return domain.User{}, err
	}
	u.GoogleSub = profile.Sub
	return u, nil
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
			// Chưa có hồ sơ nào gắn với Google ID này.
			//
			// `yeucau.md` §2.1 Cách 2: nhân sự do Admin tạo hồ sơ trước, lần
			// đầu đăng nhập bằng Google sẽ tự liên kết. Nếu có hồ sơ ACTIVE
			// cùng email và chưa gắn Google ID thì gắn `google_sub` vào đó.
			bound, bindErr := s.bindGoogleAccount(ctx, tx, profile)
			if bindErr != nil {
				// Không phân biệt "chưa có hồ sơ" với "chưa kích hoạt" để không lộ thông tin tài khoản.
				return fmt.Errorf("tài khoản Google chưa gắn với hồ sơ đang hoạt động: %w", domain.ErrForbidden)
			}
			u = bound
		} else if err != nil {
			return err
		} else if u.Status != domain.StatusActive {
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

// ListRevokedUsers trả danh sách người dùng đã từng bị thu hồi phiên.
//
// Dùng để đối soát và đồng bộ lại bản sao trên Valkey. Chỉ những người có
// `token_version > 0` mới nằm trong danh sách.
func (s *Service) ListRevokedUsers(ctx context.Context, limit int) ([]domain.User, error) {
	var result []domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListRevokedUsers(ctx, limit)
		if err != nil {
			return err
		}
		result = list
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách phiên đã thu hồi: %w", err)
	}
	return result, nil
}

// SyncTokenVersions đồng bộ bản sao số thứ tự phiên lên Valkey từ PostgreSQL.
//
// Được gọi lúc khởi động. Bản ghi Valkey có thời gian sống giới hạn, nên sau
// một khoảng thời gian không ai đăng nhập thì bản ghi biến mất và Gateway không
// còn biết phiên đó đã bị thu hồi. Hàm này đọc lại những người dùng đã từng
// bị thu hồi và ghi lại bản sao.
//
// Chỉ ghi những người có `token_version > 0`. Người dùng chưa từng bị thu hồi
// không cần bản ghi: Gateway coi là "chưa có bản ghi" nghĩa là "chưa bị thu hồi".
//
// Hàm trả về số bản ghi đã ghi thành công và số lỗi. Lỗi không làm hỏng quá
// trình khởi động: PostgreSQL vẫn là nguồn sự thật.
func (s *Service) SyncTokenVersions(ctx context.Context, limit int) (written int, failed int, err error) {
	if s.tokenVersions == nil {
		return 0, 0, nil
	}
	if limit <= 0 {
		limit = defaultTokenVersionSyncLimit
	}

	var users []domain.User
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListRevokedUsers(ctx, limit)
		if err != nil {
			return err
		}
		users = list
		return nil
	})
	if err != nil {
		return 0, 0, fmt.Errorf("đọc danh sách phiên đã thu hồi: %w", err)
	}

	for _, u := range users {
		if u.TokenVersion <= 0 {
			continue
		}
		if err := s.tokenVersions.SetTokenVersion(ctx, u.ID, u.TokenVersion); err != nil {
			failed++
			s.logger.Warn("không đồng bộ được token_version lên Valkey",
				"user_id", u.ID, "token_version", u.TokenVersion, "error", err)
			continue
		}
		written++
	}
	return written, failed, nil
}

// activate cấp mã nhân viên, chuyển hồ sơ sang ACTIVE và lưu lại. Gọi trong transaction.
//
// Khi kích hoạt, hàm này sinh token đặt mật khẩu và phát sự kiện
// `crm.iam.password_setup_required` để người dùng nhận được thông báo đặt
// mật khẩu. Nhờ vậy sau khi hồ sơ được phê duyệt, nhân sự có thể đăng nhập
// bằng Google hoặc bằng email + mật khẩu.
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
	if err := s.emitUserActivated(ctx, tx, *u); err != nil {
		return err
	}
	return s.emitPasswordSetupRequired(ctx, tx, *u)
}

// emitPasswordSetupRequired sinh token đặt mật khẩu và phát sự kiện
// `crm.iam.password_setup_required`.
//
// Token chỉ tồn tại trong payload sự kiện. Relay đẩy sự kiện lên Kafka,
// Trung tâm Thông báo đọc nó và tạo thông báo có nút bấm dẫn tới trang đặt
// mật khẩu.
//
// Hồ sơ đã có mật khẩu thì không phát sự kiện: nhân sự đã có cách đăng
// nhập bằng mật khẩu rồi, gửi thông báo lặp lại chỉ gây nhiễu.
func (s *Service) emitPasswordSetupRequired(ctx context.Context, tx Tx, u domain.User) error {
	if u.PasswordHash != "" {
		return nil
	}
	secret, err := s.capTokenDatMatKhau(ctx, tx, u.ID)
	if err != nil {
		return err
	}
	return s.emit(ctx, tx, TopicPasswordSetupRequired, u.TreeID, map[string]any{
		"user_id":       u.ID,
		"employee_code": u.EmployeeCode,
		"email":         u.Email,
		"full_name":     u.FullName,
		"tree_id":       u.TreeID,
		"org_node_id":   u.OrgNodeID,
		"org_path":      u.OrgPath,
		"level":         u.Level,
		"department":    u.DepartmentFunction,
		// action_url là đường dẫn tới trang đặt mật khẩu kèm token.
		//
		// Đường dẫn có tiền tố cổng (`/crm/...` hoặc `/admin/...`) vì mỗi
		// cổng là một bundle riêng với `basepath` riêng: trang đặt mật khẩu
		// nằm trong bundle của cổng mà người dùng thuộc về.
		//
		// Token là secret: đường dẫn này chỉ nằm trong payload sự kiện và
		// trong thông báo của chính người nhận.
		"action_url": "/" + domain.PortalFor(u.Level, u.DepartmentFunction) +
			"/setup-password?token=" + secret,
	})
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
