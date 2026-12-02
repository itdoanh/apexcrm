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
	actionImport      = "TAI_NHAP"
	sourceWebhookCode = "WEBHOOK"
)

// ImportInput là một lô nhập đã đọc xong từ file, chưa kiểm tra từng dòng.
type ImportInput struct {
	FileName  string
	MergeMode string
	Rows      []domain.ImportRow
}

// ImportReport là kết quả tóm tắt của một lô nhập.
type ImportReport struct {
	BatchID  int64
	Replayed bool
	Total    int
	Created  int
	Merged   int
	Skipped  int
	Errors   int
}

// WebhookSourceInput là dữ liệu tạo nguồn webhook.
type WebhookSourceInput struct {
	Name string
}

// WebhookSourceView trả về nguồn mới kèm token và secret thô. Secret chỉ hiển thị đúng một lần.
type WebhookSourceView struct {
	ID            int64
	Name          string
	WebhookToken  string
	WebhookSecret string
}

// CreateWebhookSource tạo nguồn webhook do người gọi sở hữu. Cấp 1 đến 5 mới được tạo nguồn riêng.
// Secret được mã hóa trước khi lưu. Secret thô chỉ trả một lần trong kết quả.
func (s *Service) CreateWebhookSource(ctx context.Context, actor domain.Actor, in WebhookSourceInput) (WebhookSourceView, error) {
	if err := actor.Authorize(); err != nil {
		return WebhookSourceView{}, err
	}
	if actor.IsStaff() {
		return WebhookSourceView{}, fmt.Errorf("nhân viên cấp 6 không được tạo nguồn webhook: %w", domain.ErrForbidden)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > domain.MaxSourceNameLength {
		return WebhookSourceView{}, fmt.Errorf("tên nguồn phải từ 1 đến %d ký tự: %w", domain.MaxSourceNameLength, domain.ErrInvalidInput)
	}
	token, err := crypto.RandomHex(32)
	if err != nil {
		return WebhookSourceView{}, err
	}
	secret, err := crypto.RandomHex(32)
	if err != nil {
		return WebhookSourceView{}, err
	}
	sealed, err := s.cipher.Encrypt([]byte(secret))
	if err != nil {
		return WebhookSourceView{}, fmt.Errorf("mã hóa secret: %w", err)
	}
	src := domain.LeadSource{
		TreeID:           actor.TreeID,
		Name:             name,
		SourceType:       domain.SourceTypeWebhook,
		OwnerUserID:      actor.UserID,
		OwnerLevel:       actor.Level,
		OwnerOrgNodeID:   actor.OrgNodeID,
		OwnerOrgPath:     actor.OrgPath,
		WebhookToken:     token,
		WebhookSecretEnc: sealed,
		IsActive:         true,
	}
	var id int64
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		id, e = tx.InsertLeadSource(ctx, src)
		return e
	})
	if err != nil {
		return WebhookSourceView{}, err
	}
	return WebhookSourceView{ID: id, Name: name, WebhookToken: token, WebhookSecret: secret}, nil
}

// LeadSourceView là nguồn data trả về cho người gọi.
//
// Không trả `webhook_token` và `webhook_secret`: token/secret là thông tin bí
// mật của đường nạp liệu, chỉ chủ nguồn mới cần, và secret thô chỉ hiển thị
// đúng một lần lúc tạo.
type LeadSourceView struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	SourceType   string `json:"source_type"`
	OwnerUserID  string `json:"owner_user_id"`
	OwnerOrgPath string `json:"owner_org_path"`
	IsActive     bool   `json:"is_active"`
}

// ListLeadSources đọc danh sách nguồn data mà người gọi được thấy.
//
// Cấp 1 thấy toàn bộ cây. Cấp 2 đến 5 chỉ thấy nguồn trong nhánh của mình.
func (s *Service) ListLeadSources(ctx context.Context, actor domain.Actor) ([]LeadSourceView, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	// Nhân viên cấp 6 không quản lý nguồn, không cần xem danh sách.
	if actor.IsStaff() {
		return nil, fmt.Errorf("nhân viên cấp 6 không được xem danh sách nguồn data: %w", domain.ErrForbidden)
	}

	ownerOrgPath := ""
	if actor.Level > 1 {
		ownerOrgPath = actor.OrgPath
	}

	var raw []domain.LeadSource
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListLeadSources(ctx, actor.TreeID, ownerOrgPath)
		if err != nil {
			return err
		}
		raw = list
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách nguồn data: %w", err)
	}

	out := make([]LeadSourceView, 0, len(raw))
	for _, src := range raw {
		out = append(out, LeadSourceView{
			ID:           src.ID,
			Name:         src.Name,
			SourceType:   src.SourceType,
			OwnerUserID:  src.OwnerUserID,
			OwnerOrgPath: src.OwnerOrgPath,
			IsActive:     src.IsActive,
		})
	}
	return out, nil
}

// ImportFile nhập một lô từ file đã parse. Mọi dòng được xử lý trong cùng transaction với lô.
func (s *Service) ImportFile(ctx context.Context, actor domain.Actor, in ImportInput) (ImportReport, error) {
	if err := actor.Authorize(); err != nil {
		return ImportReport{}, err
	}
	mode, err := domain.ParseMergeMode(in.MergeMode)
	if err != nil {
		return ImportReport{}, err
	}
	if len(in.Rows) == 0 {
		return ImportReport{}, fmt.Errorf("file không có dòng dữ liệu: %w", domain.ErrInvalidInput)
	}
	if len(in.Rows) > domain.MaxImportRows {
		return ImportReport{}, fmt.Errorf("file vượt quá %d dòng: %w", domain.MaxImportRows, domain.ErrInvalidInput)
	}
	batch := domain.ImportBatch{
		TreeID:          actor.TreeID,
		Channel:         domain.ChannelFile,
		CreatedByUserID: actor.UserID,
		FileName:        truncateName(in.FileName),
		MergeMode:       mode,
		TotalRows:       len(in.Rows),
	}
	return s.runBatch(ctx, actor, batch, in.Rows, nil)
}

// WebhookInput là một lô webhook đã xác minh chữ ký. Source là nguồn đã tra theo token.
type WebhookInput struct {
	Source         domain.LeadSource
	IdempotencyKey string
	MergeMode      string
	Rows           []domain.ImportRow
}

// ImportWebhook xử lý một request webhook đã xác minh. Idempotency key trùng trong cùng nguồn
// trả lại tóm tắt của lô cũ (Replayed = true) và không xử lý lại.
func (s *Service) ImportWebhook(ctx context.Context, in WebhookInput) (ImportReport, error) {
	mode, err := domain.ParseMergeMode(in.MergeMode)
	if err != nil {
		return ImportReport{}, err
	}
	if len(in.Rows) == 0 || len(in.Rows) > domain.MaxWebhookRecords {
		return ImportReport{}, fmt.Errorf("số bản ghi webhook phải từ 1 đến %d: %w", domain.MaxWebhookRecords, domain.ErrInvalidInput)
	}
	key := strings.TrimSpace(in.IdempotencyKey)
	if key == "" || len(key) > domain.MaxIdempotencyKeyLength {
		return ImportReport{}, fmt.Errorf("Idempotency-Key phải từ 1 đến %d ký tự: %w", domain.MaxIdempotencyKeyLength, domain.ErrInvalidInput)
	}
	src := in.Source
	srcID := src.ID
	actor := domain.Actor{
		UserID:    src.OwnerUserID,
		TreeID:    src.TreeID,
		OrgNodeID: src.OwnerOrgNodeID,
		OrgPath:   src.OwnerOrgPath,
		Level:     src.OwnerLevel,
	}
	batch := domain.ImportBatch{
		TreeID:          src.TreeID,
		SourceID:        &srcID,
		Channel:         domain.ChannelWebhook,
		IdempotencyKey:  key,
		CreatedByUserID: src.OwnerUserID,
		FileName:        sourceWebhookCode,
		MergeMode:       mode,
		TotalRows:       len(in.Rows),
	}
	return s.runBatch(ctx, actor, batch, in.Rows, &key)
}

// LoadWebhookSecret tra nguồn đang hoạt động theo token và giải mã secret để handler kiểm chữ ký.
// Token sai hoặc nguồn đã tắt đều trả ErrNotFound.
func (s *Service) LoadWebhookSecret(ctx context.Context, token string) (domain.LeadSource, []byte, error) {
	if len(token) != 64 {
		return domain.LeadSource{}, nil, domain.ErrNotFound
	}
	var src domain.LeadSource
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		src, e = tx.GetLeadSourceByToken(ctx, token)
		return e
	})
	if err != nil {
		return domain.LeadSource{}, nil, err
	}
	secret, err := s.cipher.Decrypt(src.WebhookSecretEnc)
	if err != nil {
		return domain.LeadSource{}, nil, fmt.Errorf("giải mã secret nguồn %d: %w", src.ID, err)
	}
	return src, secret, nil
}

// runBatch tạo lô, xử lý từng dòng và ghi số liệu. Mọi thứ nằm trong một transaction có khóa theo cây.
// Nếu idempotencyKey khác nil và đã có lô cùng khóa trong nguồn, trả về báo cáo cũ.
func (s *Service) runBatch(ctx context.Context, actor domain.Actor, batch domain.ImportBatch, rows []domain.ImportRow, idemKey *string) (ImportReport, error) {
	var report ImportReport
	now := s.now()
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		if err := tx.LockTreeForImport(ctx, actor.TreeID); err != nil {
			return err
		}
		if idemKey != nil && batch.SourceID != nil {
			old, err := tx.GetImportBatchByKey(ctx, *batch.SourceID, *idemKey)
			switch {
			case err == nil:
				report = reportFrom(old)
				report.Replayed = true
				return nil
			case !errors.Is(err, domain.ErrNotFound):
				return err
			}
		}

		id, err := tx.InsertImportBatch(ctx, batch)
		if err != nil {
			return err
		}
		batch.ID = id

		var created, merged, skipped, failed int
		for _, row := range rows {
			outcome, msg, err := s.processRow(ctx, tx, actor, batch, row, now)
			if err != nil {
				return err
			}
			switch outcome {
			case domain.OutcomeCreated:
				created++
			case domain.OutcomeMerged:
				merged++
			case domain.OutcomeSkipped:
				skipped++
			default:
				failed++
			}
			if err := tx.InsertImportLog(ctx, domain.ImportLog{
				BatchID: id, RowNumber: row.Number, Outcome: outcome, Message: msg,
			}); err != nil {
				return err
			}
		}
		if err := tx.UpdateImportBatchCounts(ctx, id, created, merged, skipped, failed); err != nil {
			return err
		}
		report = ImportReport{
			BatchID: id, Total: len(rows), Created: created, Merged: merged, Skipped: skipped, Errors: failed,
		}
		return nil
	})
	if err != nil {
		return ImportReport{}, err
	}
	return report, nil
}

// processRow xử lý một dòng. Lỗi kiểm tra dữ liệu trả OutcomeError, không làm hỏng cả lô.
// Lỗi hạ tầng (DB, mã hóa) trả error để rollback cả lô.
func (s *Service) processRow(ctx context.Context, tx Tx, actor domain.Actor, batch domain.ImportBatch, row domain.ImportRow, now time.Time) (string, string, error) {
	phone, err := crypto.NormalizePhone(row.Phone)
	if err != nil {
		return domain.OutcomeError, "SĐT không hợp lệ", nil
	}
	alias, err := domain.NormalizeAlias(row.AliasName)
	if err != nil {
		return domain.OutcomeError, "tên gợi nhớ quá dài", nil
	}
	info := row.Info
	if info == nil {
		info = map[string]any{}
	}
	if err := domain.ValidateInfo(info); err != nil {
		return domain.OutcomeError, "thông tin bổ sung không hợp lệ hoặc quá lớn", nil
	}

	hash := s.indexer.Index(phone)
	existing, err := tx.GetLeadByPhoneHash(ctx, actor.TreeID, hash)
	switch {
	case err == nil:
		if batch.MergeMode == domain.MergeSkipExisting {
			return domain.OutcomeSkipped, "SĐT đã tồn tại trong cây, bỏ qua", nil
		}
		// MERGE_EXISTING: chỉ gộp khi người nhập có quyền trên lead, tránh BOLA qua import.
		if !actor.CanAccess(existing) {
			return domain.OutcomeSkipped, "SĐT đã tồn tại ngoài phạm vi quyền, bỏ qua", nil
		}
		return s.mergeRow(ctx, tx, actor, batch, existing, alias, info, now)
	case !errors.Is(err, domain.ErrNotFound):
		return "", "", err
	}

	encrypted, err := s.cipher.Encrypt([]byte(phone))
	if err != nil {
		return "", "", fmt.Errorf("mã hóa SĐT: %w", err)
	}
	id, err := ids.NewV7(now)
	if err != nil {
		return "", "", fmt.Errorf("sinh mã lead: %w", err)
	}
	lead := domain.Lead{
		ID:              id,
		TreeID:          actor.TreeID,
		PhoneEncrypted:  encrypted,
		PhoneHash:       hash,
		PhoneMasked:     s.masker.Apply(phone),
		AliasName:       alias,
		Info:            info,
		SourceCode:      sourceCode(batch),
		SourceID:        batch.SourceID,
		Status:          domain.StatusDefault,
		OwnerUserID:     actor.UserID,
		OwnerOrgNodeID:  actor.OrgNodeID,
		OwnerOrgPath:    actor.OrgPath,
		CreatedByUserID: actor.UserID,
		Version:         1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := tx.InsertLead(ctx, lead); err != nil {
		return "", "", err
	}
	if err := tx.InsertActivity(ctx, domain.Activity{
		LeadID: lead.ID, ActorUserID: actor.UserID, Action: actionCreate,
		Detail:    map[string]any{"channel": batch.Channel, "batch_id": batch.ID},
		CreatedAt: now,
	}); err != nil {
		return "", "", err
	}
	if err := s.emit(ctx, tx, EventLeadCreated, lead, nil); err != nil {
		return "", "", err
	}
	return domain.OutcomeCreated, "tạo mới", nil
}

// mergeRow gộp alias và info của lead đã có, tăng version, ghi lịch sử TAI_NHAP và phát lead_updated.
func (s *Service) mergeRow(ctx context.Context, tx Tx, actor domain.Actor, batch domain.ImportBatch,
	lead domain.Lead, alias string, info map[string]any, now time.Time) (string, string, error) {
	changed := []string{}
	if alias != "" && alias != lead.AliasName {
		lead.AliasName = alias
		changed = append(changed, "alias_name")
	}
	merged := make(map[string]any, len(lead.Info)+len(info))
	for k, v := range lead.Info {
		merged[k] = v
	}
	infoChanged := false
	for k, v := range info {
		if old, ok := merged[k]; !ok || fmt.Sprint(old) != fmt.Sprint(v) {
			infoChanged = true
		}
		merged[k] = v
	}
	if infoChanged {
		if err := domain.ValidateInfo(merged); err != nil {
			return domain.OutcomeError, "thông tin gộp vượt quá giới hạn", nil
		}
		lead.Info = merged
		changed = append(changed, "info")
	}
	if len(changed) == 0 {
		return domain.OutcomeSkipped, "không có thay đổi sau khi gộp", nil
	}
	expected := lead.Version
	lead.Version++
	lead.UpdatedAt = now
	if err := tx.UpdateLead(ctx, lead, expected); err != nil {
		return "", "", err
	}
	if err := tx.InsertActivity(ctx, domain.Activity{
		LeadID: lead.ID, ActorUserID: actor.UserID, Action: actionImport,
		Detail:    map[string]any{"changed_fields": changed, "batch_id": batch.ID},
		CreatedAt: now,
	}); err != nil {
		return "", "", err
	}
	if err := s.emit(ctx, tx, EventLeadUpdated, lead, changed); err != nil {
		return "", "", err
	}
	return domain.OutcomeMerged, "gộp vào lead đã có", nil
}

func sourceCode(batch domain.ImportBatch) string {
	if batch.Channel == domain.ChannelWebhook {
		return sourceWebhookCode
	}
	return "FILE_IMPORT"
}

func truncateName(name string) string {
	r := []rune(strings.TrimSpace(name))
	if len(r) > domain.MaxSourceNameLength {
		r = r[:domain.MaxSourceNameLength]
	}
	return string(r)
}

func reportFrom(b domain.ImportBatch) ImportReport {
	return ImportReport{
		BatchID: b.ID,
		Total:   b.TotalRows,
		Created: b.CreatedCount,
		Merged:  b.MergedCount,
		Skipped: b.SkippedCount,
		Errors:  b.ErrorCount,
	}
}
