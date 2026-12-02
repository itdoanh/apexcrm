package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/crypto"
	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/ids"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
	actionCreate    = "TAO_MOI"
	actionUpdate    = "CAP_NHAT"

	// maxBatchOrphanTransfer là số data treo tối đa được chuyển hàng loạt về
	// kho trong một lần bàn giao.
	//
	// Giới hạn này bảo vệ transaction khỏi trở nên quá dài: mỗi data bàn giao
	// ghi thêm một dòng lịch sử sở hữu, một dòng lịch sử thao tác, một dòng
	// nhật ký bàn giao và một sự kiện outbox.
	maxBatchOrphanTransfer = 500

	// maxBatchHoldAssign là số data tối đa được chia từ hộp thư trong một lần.
	//
	// Mỗi data chia đi kèm một lần cập nhật lead, một dòng lịch sử sở hữu, một
	// dòng lịch sử thao tác và hai sự kiện outbox (sự kiện nghiệp vụ và sự
	// kiện kiểm toán). Giới hạn này giữ transaction đủ ngắn.
	maxBatchHoldAssign = 200
)

// Service chứa các use case Lead. Mọi quyết định quyền nằm tại đây, không nằm ở transport.
type Service struct {
	repo    Repository
	clock   Clock
	cipher  PhoneCipher
	indexer PhoneIndexer
	masker  crypto.Masker
	// audit là reader nhật ký kiểm toán trên ClickHouse. Rỗng khi chưa cấu hình
	// ClickHouse, thì endpoint tra cứu nhật ký trả lỗi rõ ràng thay vì im lặng.
	audit AuditReader
}

// WithAuditReader gắn reader nhật ký kiểm toán vào service.
//
// Hàm này tách riêng khỏi `New` vì động cơ nhật ký là phụ thuộc tuỳ chọn:
// service Lead vẫn chạy và phục vụ đầy đủ nghiệp vụ lead khi chưa có ClickHouse.
func (s *Service) WithAuditReader(r AuditReader) *Service {
	s.audit = r
	return s
}

// QueryAuditLogs tra cứu nhật ký kiểm toán.
//
// Chỉ CEO, HR và bộ phận Vận hành được tra cứu (`docs/07` §7.7 mục 2).
// Nhật ký là dữ liệu hệ thống nên không giới hạn theo nhánh cây.
func (s *Service) QueryAuditLogs(ctx context.Context, actor domain.Actor, q AuditQuery) (AuditPage, error) {
	if err := actor.Authorize(); err != nil {
		return AuditPage{}, err
	}
	if !actor.CanInspectAudit() {
		return AuditPage{}, fmt.Errorf("không đủ quyền tra cứu nhật ký kiểm toán: %w", domain.ErrForbidden)
	}
	if s.audit == nil {
		return AuditPage{}, fmt.Errorf("động cơ nhật ký kiểm toán chưa được cấu hình: %w", domain.ErrForbidden)
	}
	items, err := s.audit.QueryAudit(ctx, q)
	if err != nil {
		return AuditPage{}, err
	}
	total, err := s.audit.CountAudit(ctx, q)
	if err != nil {
		return AuditPage{}, err
	}
	return AuditPage{Items: items, Total: total}, nil
}

// New tạo use case Lead. Thiếu bất kỳ phụ thuộc nào thì trả lỗi để không chạy với cấu hình thiếu.
func New(repo Repository, clock Clock, cipher PhoneCipher, indexer PhoneIndexer, masker crypto.Masker) (*Service, error) {
	switch {
	case repo == nil:
		return nil, errors.New("thiếu kho dữ liệu Lead")
	case clock == nil:
		return nil, errors.New("thiếu đồng hồ")
	case cipher == nil:
		return nil, errors.New("thiếu bộ mã hóa SĐT")
	case indexer == nil:
		return nil, errors.New("thiếu bộ tính chỉ mục SĐT")
	}
	return &Service{repo: repo, clock: clock, cipher: cipher, indexer: indexer, masker: masker}, nil
}

// CreateInput là dữ liệu tạo lead. Phone là SĐT nhập tay, chưa chuẩn hóa.
type CreateInput struct {
	Phone      string
	AliasName  string
	SourceCode string
	// SourceID là mã nguồn data. 0 nghĩa là lead thuộc nguồn chung.
	SourceID int64
	Status   string
	Info     map[string]any
}

// UpdateInput là dữ liệu sửa lead. Trường nil nghĩa là giữ nguyên. Info thay thế toàn bộ khi khác nil.
// Version là phiên bản client đã đọc, bắt buộc để chống ghi đè khi sửa đồng thời.
type UpdateInput struct {
	Version    int
	AliasName  *string
	SourceCode *string
	Status     *string
	Info       map[string]any
}

// LeadView là lead trả cho người gọi. Phone chỉ có giá trị khi người gọi là chủ lead (zero-trust PII).
type LeadView struct {
	Lead  domain.Lead
	Phone string
}

// ListPage là một trang danh sách lead. NextCursor rỗng nghĩa là đã hết dữ liệu.
type ListPage struct {
	Items      []domain.Lead
	NextCursor string
}

// CreateLead tạo lead mới do người gọi sở hữu. Trùng SĐT trong cây trả ErrDuplicatePhone.
func (s *Service) CreateLead(ctx context.Context, actor domain.Actor, in CreateInput) (LeadView, error) {
	if err := actor.Authorize(); err != nil {
		return LeadView{}, err
	}
	if err := requireCapability(actor, domain.CapabilityLeadCreate); err != nil {
		return LeadView{}, err
	}
	phone, err := crypto.NormalizePhone(in.Phone)
	if err != nil {
		return LeadView{}, fmt.Errorf("%v: %w", err, domain.ErrInvalidInput)
	}
	alias, err := domain.NormalizeAlias(in.AliasName)
	if err != nil {
		return LeadView{}, err
	}
	source := strings.TrimSpace(in.SourceCode)
	if err := domain.ValidateCode("mã nguồn", source); err != nil {
		return LeadView{}, err
	}
	// Nguồn data chỉ dùng khi lớn hơn 0. Lead không gắn nguồn thì để NULL,
	// động cơ phân bổ áp dụng chính sách chung của cây.
	var sourceID *int64
	if in.SourceID > 0 {
		id := in.SourceID
		sourceID = &id
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = domain.StatusDefault
	}
	if err := domain.ValidateCode("mã trạng thái", status); err != nil {
		return LeadView{}, err
	}
	info := in.Info
	if info == nil {
		info = map[string]any{}
	}
	if err := domain.ValidateInfo(info); err != nil {
		return LeadView{}, err
	}

	encrypted, err := s.cipher.Encrypt([]byte(phone))
	if err != nil {
		return LeadView{}, fmt.Errorf("mã hóa SĐT: %w", err)
	}
	now := s.now()
	id, err := ids.NewV7(now)
	if err != nil {
		return LeadView{}, fmt.Errorf("sinh mã lead: %w", err)
	}
	lead := domain.Lead{
		ID:              id,
		TreeID:          actor.TreeID,
		PhoneEncrypted:  encrypted,
		PhoneHash:       s.indexer.Index(phone),
		PhoneMasked:     s.masker.Apply(phone),
		AliasName:       alias,
		Info:            info,
		SourceCode:      source,
		SourceID:        sourceID,
		Status:          status,
		OwnerUserID:     actor.UserID,
		OwnerOrgNodeID:  actor.OrgNodeID,
		OwnerOrgPath:    actor.OrgPath,
		CreatedByUserID: actor.UserID,
		Version:         1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	err = s.repo.WithTx(ctx, func(tx Tx) error {
		if err := tx.InsertLead(ctx, lead); err != nil {
			return err
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      lead.ID,
			ActorUserID: actor.UserID,
			Action:      actionCreate,
			Detail:      map[string]any{"status": lead.Status, "source_code": lead.SourceCode},
			CreatedAt:   now,
		}); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, EventLeadCreated, lead, nil); err != nil {
			return err
		}
		return s.emitAudit(ctx, tx, EventAuditLeadCreated, actor, lead.TreeID,
			actionCreate, domain.ResourceTypeLead, lead.ID, nil, leadAuditState(lead))
	})
	if err != nil {
		return LeadView{}, err
	}
	return LeadView{Lead: lead, Phone: phone}, nil
}

// GetLead đọc một lead trong phạm vi của người gọi. Lead ngoài phạm vi trả ErrNotFound để không lộ sự tồn tại.
func (s *Service) GetLead(ctx context.Context, actor domain.Actor, id string) (LeadView, error) {
	if err := actor.Authorize(); err != nil {
		return LeadView{}, err
	}
	if err := requireAnyCapability(actor,
		domain.CapabilityLeadReadOwn,
		domain.CapabilityLeadReadBranch,
		domain.CapabilityLeadReadAll,
	); err != nil {
		return LeadView{}, err
	}
	if err := domain.ValidateID(id); err != nil {
		return LeadView{}, err
	}
	var lead domain.Lead
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		l, err := tx.GetLead(ctx, actor.TreeID, id, false)
		if err != nil {
			return err
		}
		lead = l
		return nil
	})
	if err != nil {
		return LeadView{}, err
	}
	if !actor.CanAccess(lead) {
		return LeadView{}, fmt.Errorf("lead không thuộc phạm vi: %w", domain.ErrNotFound)
	}
	view := LeadView{Lead: lead}
	if lead.OwnerUserID == actor.UserID {
		phone, err := s.decryptPhone(lead)
		if err != nil {
			return LeadView{}, err
		}
		view.Phone = phone
	}
	return view, nil
}

// ListLeads trả một trang lead trong phạm vi người gọi, sắp theo (created_at DESC, id DESC).
// Danh sách chỉ trả SĐT đã che, kể cả với chủ lead.
func (s *Service) ListLeads(ctx context.Context, actor domain.Actor, limit int, rawCursor string) (ListPage, error) {
	if err := actor.Authorize(); err != nil {
		return ListPage{}, err
	}
	if err := requireAnyCapability(actor,
		domain.CapabilityLeadReadOwn,
		domain.CapabilityLeadReadBranch,
		domain.CapabilityLeadReadAll,
	); err != nil {
		return ListPage{}, err
	}
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	q := LeadQuery{
		TreeID:    actor.TreeID,
		StaffOnly: actor.IsStaff(),
		UserID:    actor.UserID,
		OrgPath:   actor.OrgPath,
		Limit:     limit + 1,
	}
	if rawCursor != "" {
		c, err := DecodeCursor(rawCursor)
		if err != nil {
			return ListPage{}, err
		}
		q.After = &c
	}

	var rows []domain.Lead
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		r, err := tx.ListLeads(ctx, q)
		if err != nil {
			return err
		}
		rows = r
		return nil
	})
	if err != nil {
		return ListPage{}, err
	}

	page := ListPage{Items: rows}
	if len(rows) > limit {
		page.Items = rows[:limit]
		last := page.Items[limit-1]
		page.NextCursor = EncodeCursor(Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return page, nil
}

// UpdateLead sửa alias, nguồn, trạng thái hoặc info của lead. Sai version thì trả ErrStaleVersion.
// Chỉ người trong phạm vi BOLA mới sửa được. Sự kiện lead_updated được ghi cùng transaction.
func (s *Service) UpdateLead(ctx context.Context, actor domain.Actor, id string, in UpdateInput) (LeadView, error) {
	if err := actor.Authorize(); err != nil {
		return LeadView{}, err
	}
	if err := requireAnyCapability(actor,
		domain.CapabilityLeadReadOwn,
		domain.CapabilityLeadReadBranch,
		domain.CapabilityLeadReadAll,
	); err != nil {
		return LeadView{}, err
	}
	if err := domain.ValidateID(id); err != nil {
		return LeadView{}, err
	}
	if in.Version < 1 {
		return LeadView{}, fmt.Errorf("thiếu version hợp lệ: %w", domain.ErrInvalidInput)
	}

	var changed []string
	var updated domain.Lead
	now := s.now()
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		lead, err := tx.GetLead(ctx, actor.TreeID, id, true)
		if err != nil {
			return err
		}
		if !actor.CanAccess(lead) {
			return fmt.Errorf("lead không thuộc phạm vi: %w", domain.ErrNotFound)
		}
		if lead.Version != in.Version {
			return domain.ErrStaleVersion
		}
		changed, err = applyUpdate(&lead, in)
		if err != nil {
			return err
		}
		if len(changed) == 0 {
			updated = lead
			return nil
		}
		before := leadAuditState(lead)
		expected := lead.Version
		lead.Version++
		lead.UpdatedAt = now
		if err := tx.UpdateLead(ctx, lead, expected); err != nil {
			return err
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      lead.ID,
			ActorUserID: actor.UserID,
			Action:      actionUpdate,
			Detail:      map[string]any{"changed_fields": changed},
			CreatedAt:   now,
		}); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, EventLeadUpdated, lead, changed); err != nil {
			return err
		}
		if err := s.emitAudit(ctx, tx, EventAuditLeadUpdated, actor, lead.TreeID,
			actionUpdate, domain.ResourceTypeLead, lead.ID, before, leadAuditState(lead)); err != nil {
			return err
		}
		updated = lead
		return nil
	})
	if err != nil {
		return LeadView{}, err
	}
	view := LeadView{Lead: updated}
	if updated.OwnerUserID == actor.UserID {
		phone, err := s.decryptPhone(updated)
		if err != nil {
			return LeadView{}, err
		}
		view.Phone = phone
	}
	return view, nil
}

// applyUpdate kiểm tra và áp dụng từng trường đã gửi lên. Trả danh sách trường thực sự thay đổi.
func applyUpdate(lead *domain.Lead, in UpdateInput) ([]string, error) {
	var changed []string
	if in.AliasName != nil {
		alias, err := domain.NormalizeAlias(*in.AliasName)
		if err != nil {
			return nil, err
		}
		if alias != lead.AliasName {
			lead.AliasName = alias
			changed = append(changed, "alias_name")
		}
	}
	if in.SourceCode != nil {
		source := strings.TrimSpace(*in.SourceCode)
		if err := domain.ValidateCode("mã nguồn", source); err != nil {
			return nil, err
		}
		if source != lead.SourceCode {
			lead.SourceCode = source
			changed = append(changed, "source_code")
		}
	}
	if in.Status != nil {
		status := strings.TrimSpace(*in.Status)
		if err := domain.ValidateCode("mã trạng thái", status); err != nil {
			return nil, err
		}
		if status != lead.Status {
			lead.Status = status
			changed = append(changed, "status")
		}
	}
	if in.Info != nil {
		if err := domain.ValidateInfo(in.Info); err != nil {
			return nil, err
		}
		lead.Info = in.Info
		changed = append(changed, "info")
	}
	return changed, nil
}

// decryptPhone giải mã SĐT của lead. Chỉ gọi khi người gọi là chủ lead.
func (s *Service) decryptPhone(lead domain.Lead) (string, error) {
	plain, err := s.cipher.Decrypt(lead.PhoneEncrypted)
	if err != nil {
		return "", fmt.Errorf("giải mã SĐT lead %s: %w", lead.ID, err)
	}
	return string(plain), nil
}

// now trả thời điểm hiện tại, cắt về micro giây để khớp độ chính xác của PostgreSQL và cursor.
func (s *Service) now() time.Time {
	return s.clock.Now().UTC().Truncate(time.Microsecond)
}
