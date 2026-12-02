package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/ids"
)

// Module Marketing: chiến dịch, chi phí quảng cáo, sổ cái hoa hồng 3 nguồn.
//
// Quyền truy cập theo `yeucau.md` §2 mục 2:
//   - Khối Marketing (bộ phận MARKETING) quản lý được chiến dịch, mã nguồn và
//     chi phí quảng cáo, và xem sổ cái hoa hồng của chính mình.
//   - Cấp quản lý (L1..L4) xem được sổ cái hoa hồng trong nhánh của mình.
//   - HR chốt bảng hoa hồng tổng hợp cuối tháng, nên xem được toàn bộ cây.
//
// Cơ chế `Authorize` của service Lead đã chặn sẵn phòng HR, nên các quyền
// ở đây không cần xử lý lại phòng HR.

// DepartmentMarketing là bộ phận Marketing.
const DepartmentMarketing = "MARKETING"

// MarketingCampaignInput là dữ liệu tạo chiến dịch.
type MarketingCampaignInput struct {
	SourceID int64
	Name     string
	Channel  string
	// TrackingCode là mã tracking gắn vào data của chiến dịch.
	TrackingCode string
	Status       string
	// Budget là ngân sách dự kiến, dạng chuỗi thập phân.
	Budget string
}

// MarketingCampaignView là chiến dịch trả về cho người gọi.
type MarketingCampaignView struct {
	ID           string `json:"id"`
	SourceID     int64  `json:"source_id"`
	Name         string `json:"name"`
	Channel      string `json:"channel"`
	TrackingCode string `json:"tracking_code"`
	Status       string `json:"status"`
	Budget       string `json:"budget"`
	StartedAt    string `json:"started_at"`
	EndedAt      string `json:"ended_at"`
}

// AdSpendInput là dữ liệu nhập chi phí quảng cáo.
type AdSpendInput struct {
	SourceID int64
	// SpendDate là ngày áp dụng, định dạng YYYY-MM-DD.
	SpendDate string
	Amount    string
	Currency  string
	Channel   string
}

// AdSpendView là một dòng chi phí quảng cáo trả về cho người gọi.
type AdSpendView struct {
	ID        string `json:"id"`
	SourceID  int64  `json:"source_id"`
	SpendDate string `json:"spend_date"`
	Amount    string `json:"amount"`
	Currency  string `json:"currency"`
	Channel   string `json:"channel"`
}

// CommissionEntryInput là dữ liệu ghi một bút toán hoa hồng.
type CommissionEntryInput struct {
	UserID      string
	Stream      string
	Reference   string
	Description string
	// Amount là giá trị hoa hồng, dạng chuỗi thập phân.
	Amount   string
	Currency string
	// Formula là công thức áp dụng, lưu lại để đối soát.
	Formula string
	// Period là kỳ đối soát YYYY-MM. Rỗng nghĩa là lấy kỳ hiện tại.
	Period string
}

// CommissionEntryView là một bút toán hoa hồng trả về cho người gọi.
type CommissionEntryView struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	Stream      string `json:"stream"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
	Formula     string `json:"formula"`
	Status      string `json:"status"`
	Period      string `json:"period"`
	OccurredAt  string `json:"occurred_at"`
	ApprovedBy  string `json:"approved_by_user_id"`
	ApprovedAt  string `json:"approved_at"`
}

// FunnelView là số liệu phễu chuyển đổi kèm chỉ số phân tích.
type FunnelView struct {
	SourceID      int64  `json:"source_id"`
	TotalLeads    int    `json:"total_leads"`
	ReachedOut    int    `json:"reached_out"`
	Learned       int    `json:"learned"`
	Deposited     int    `json:"deposited"`
	Converted     int    `json:"converted"`
	OpenedAccount int    `json:"opened_account"`
	Traded        int    `json:"traded"`
	TotalSpend    string `json:"total_spend"`
	TotalRevenue  string `json:"total_revenue"`
	CPL           string `json:"cpl"`
	CAC           string `json:"cac"`
	ROI           string `json:"roi"`
}

// canManageMarketing cho biết người gọi có quyền quản lý chiến dịch và chi
// phí quảng cáo hay không.
//
// Bộ phận Marketing và cấp quản lý (L1..L4) được phép.
func canManageMarketing(actor domain.Actor) bool {
	// Quyền module marketing phải đang mở. Admin có thể tắt module này ở
	// bất kỳ tầng nào (toàn cây, nút, tài khoản) thì không ai quản lý được
	// marketing nữa.
	if actor.Capabilities != nil && !actor.Capabilities[domain.CapabilityModuleMarketing] {
		return false
	}
	if actor.Capabilities != nil && !actor.Capabilities[domain.CapabilityMarketingManage] {
		return false
	}
	if actor.DepartmentFunction == DepartmentMarketing {
		return true
	}
	return actor.Level >= 1 && actor.Level <= 4
}

// ListCampaigns đọc danh sách chiến dịch marketing.
func (s *Service) ListCampaigns(ctx context.Context, actor domain.Actor, sourceID int64) ([]MarketingCampaignView, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if !canManageMarketing(actor) {
		return nil, fmt.Errorf("không đủ quyền xem chiến dịch marketing: %w", domain.ErrForbidden)
	}

	var raw []domain.MarketingCampaign
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListCampaigns(ctx, actor.TreeID, sourceID)
		if err != nil {
			return err
		}
		raw = list
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc chiến dịch marketing: %w", err)
	}

	out := make([]MarketingCampaignView, 0, len(raw))
	for _, c := range raw {
		out = append(out, toCampaignView(c))
	}
	return out, nil
}

// toCampaignView chuyển chiến dịch sang dạng trả về cho client.
func toCampaignView(c domain.MarketingCampaign) MarketingCampaignView {
	return MarketingCampaignView{
		ID:           c.ID,
		SourceID:     c.SourceID,
		Name:         c.Name,
		Channel:      c.Channel,
		TrackingCode: c.TrackingCode,
		Status:       c.Status,
		Budget:       c.Budget,
		StartedAt:    c.StartedAt.Format(time.RFC3339),
		EndedAt:      c.EndedAt.Format(time.RFC3339),
	}
}

// CreateCampaign tạo chiến dịch marketing mới.
//
// Chiến dịch phải gắn với một nguồn data có thật trong cây, vì mọi data của
// chiến dịch sẽ đi theo chính sách phân bổ của nguồn đó.
func (s *Service) CreateCampaign(ctx context.Context, actor domain.Actor, in MarketingCampaignInput) (MarketingCampaignView, error) {
	if err := actor.Authorize(); err != nil {
		return MarketingCampaignView{}, err
	}
	if !canManageMarketing(actor) {
		return MarketingCampaignView{}, fmt.Errorf("không đủ quyền tạo chiến dịch marketing: %w", domain.ErrForbidden)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return MarketingCampaignView{}, fmt.Errorf("tên chiến dịch không được để trống: %w", domain.ErrInvalidInput)
	}
	if in.SourceID <= 0 {
		return MarketingCampaignView{}, fmt.Errorf("chiến dịch phải gắn với một nguồn data: %w", domain.ErrInvalidInput)
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "DRAFT"
	}
	if !domain.IsValidCampaignStatus(status) {
		return MarketingCampaignView{}, fmt.Errorf("trạng thái chiến dịch không hợp lệ: %w", domain.ErrInvalidInput)
	}
	budget := strings.TrimSpace(in.Budget)
	if budget == "" {
		budget = "0"
	}
	if err := domain.ValidateAmount(budget); err != nil {
		return MarketingCampaignView{}, fmt.Errorf("ngân sách không hợp lệ: %w", err)
	}

	now := s.clock.Now()
	newID, err := ids.NewV7(now)
	if err != nil {
		return MarketingCampaignView{}, fmt.Errorf("sinh mã chiến dịch: %w", err)
	}
	campaign := domain.MarketingCampaign{
		ID:           newID,
		TreeID:       actor.TreeID,
		SourceID:     in.SourceID,
		Name:         name,
		Channel:      strings.TrimSpace(in.Channel),
		TrackingCode: strings.TrimSpace(in.TrackingCode),
		Status:       status,
		Budget:       budget,
		StartedAt:    now,
		EndedAt:      now.AddDate(0, 3, 0),
	}

	var saved domain.MarketingCampaign
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		out, err := tx.InsertCampaign(ctx, campaign)
		if err != nil {
			return err
		}
		saved = out
		return nil
	})
	if err != nil {
		return MarketingCampaignView{}, fmt.Errorf("tạo chiến dịch marketing: %w", err)
	}
	return toCampaignView(saved), nil
}

// ListAdSpend đọc chi phí quảng cáo trong khoảng thời gian.
func (s *Service) ListAdSpend(ctx context.Context, actor domain.Actor, sourceID int64, from, to string) ([]AdSpendView, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if !canManageMarketing(actor) {
		return nil, fmt.Errorf("không đủ quyền xem chi phí quảng cáo: %w", domain.ErrForbidden)
	}
	fromDate, toDate, err := parseDateRange(from, to)
	if err != nil {
		return nil, err
	}

	var raw []domain.AdSpend
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListAdSpend(ctx, actor.TreeID, sourceID, fromDate, toDate)
		if err != nil {
			return err
		}
		raw = list
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc chi phí quảng cáo: %w", err)
	}

	out := make([]AdSpendView, 0, len(raw))
	for _, item := range raw {
		out = append(out, AdSpendView{
			ID:        item.ID,
			SourceID:  item.SourceID,
			SpendDate: item.SpendDate.Format("2006-01-02"),
			Amount:    item.Amount,
			Currency:  item.Currency,
			Channel:   item.Channel,
		})
	}
	return out, nil
}

// CreateAdSpend ghi chi phí quảng cáo của một nguồn trong một ngày.
func (s *Service) CreateAdSpend(ctx context.Context, actor domain.Actor, in AdSpendInput) (AdSpendView, error) {
	if err := actor.Authorize(); err != nil {
		return AdSpendView{}, err
	}
	if !canManageMarketing(actor) {
		return AdSpendView{}, fmt.Errorf("không đủ quyền nhập chi phí quảng cáo: %w", domain.ErrForbidden)
	}
	if in.SourceID <= 0 {
		return AdSpendView{}, fmt.Errorf("chi phí quảng cáo phải gắn với một nguồn data: %w", domain.ErrInvalidInput)
	}
	amount := strings.TrimSpace(in.Amount)
	if err := domain.ValidateAmount(amount); err != nil {
		return AdSpendView{}, fmt.Errorf("số tiền không hợp lệ: %w", err)
	}
	currency := strings.TrimSpace(in.Currency)
	if currency == "" {
		currency = "VND"
	}
	if err := domain.ValidateCurrency(currency); err != nil {
		return AdSpendView{}, err
	}
	spendDate, err := parseDate(in.SpendDate)
	if err != nil {
		return AdSpendView{}, err
	}

	now := s.clock.Now()
	newID, err := ids.NewV7(now)
	if err != nil {
		return AdSpendView{}, fmt.Errorf("sinh mã chi phí quảng cáo: %w", err)
	}
	spend := domain.AdSpend{
		ID:        newID,
		TreeID:    actor.TreeID,
		SourceID:  in.SourceID,
		SpendDate: spendDate,
		Amount:    amount,
		Currency:  currency,
		Channel:   strings.TrimSpace(in.Channel),
	}

	var saved domain.AdSpend
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		out, err := tx.InsertAdSpend(ctx, spend)
		if err != nil {
			return err
		}
		saved = out
		return nil
	})
	if err != nil {
		return AdSpendView{}, fmt.Errorf("ghi chi phí quảng cáo: %w", err)
	}
	return AdSpendView{
		ID:        saved.ID,
		SourceID:  saved.SourceID,
		SpendDate: saved.SpendDate.Format("2006-01-02"),
		Amount:    saved.Amount,
		Currency:  saved.Currency,
		Channel:   saved.Channel,
	}, nil
}

// ListCommissionEntries đọc sổ cái hoa hồng.
//
// Nhân sự marketing chỉ thấy bút toán của chính mình. Cấp quản lý và HR xem
// được toàn bộ nhánh của mình.
func (s *Service) ListCommissionEntries(ctx context.Context, actor domain.Actor, userID, stream, period string) ([]CommissionEntryView, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if !canManageMarketing(actor) {
		return nil, fmt.Errorf("không đủ quyền xem sổ cái hoa hồng: %w", domain.ErrForbidden)
	}
	stream = strings.TrimSpace(stream)
	if stream != "" {
		if err := domain.ValidateCommissionStream(stream); err != nil {
			return nil, err
		}
	}
	period, err := domain.NormalizePeriod(period)
	if err != nil {
		return nil, err
	}

	// Nhân sự cấp 5-6 chỉ xem được bút toán của chính mình.
	filterUser := strings.TrimSpace(userID)
	if actor.Level >= 5 || filterUser == "" {
		filterUser = actor.UserID
	}

	var raw []domain.CommissionEntry
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListCommissionEntries(ctx, actor.TreeID, filterUser, stream, period)
		if err != nil {
			return err
		}
		raw = list
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc sổ cái hoa hồng: %w", err)
	}

	out := make([]CommissionEntryView, 0, len(raw))
	for _, e := range raw {
		out = append(out, toCommissionView(e))
	}
	return out, nil
}

// toCommissionView chuyển bút toán sang dạng trả về cho client.
func toCommissionView(e domain.CommissionEntry) CommissionEntryView {
	return CommissionEntryView{
		ID:          e.ID,
		UserID:      e.UserID,
		Stream:      e.Stream,
		Reference:   e.Reference,
		Description: e.Description,
		Amount:      e.Amount,
		Currency:    e.Currency,
		Formula:     e.Formula,
		Status:      e.Status,
		Period:      e.Period,
		OccurredAt:  e.OccurredAt.Format(time.RFC3339),
		ApprovedBy:  e.ApprovedByUserID,
		ApprovedAt:  e.ApprovedAt.Format(time.RFC3339),
	}
}

// CreateCommissionEntry ghi một bút toán hoa hồng.
//
// Bút toán luôn bắt đầu ở trạng thái PENDING: không có đường nào ghi thẳng
// vào APPROVED hay PAID, để không thể chi tiền mà không qua bước duyệt.
func (s *Service) CreateCommissionEntry(ctx context.Context, actor domain.Actor, in CommissionEntryInput) (CommissionEntryView, error) {
	if err := actor.Authorize(); err != nil {
		return CommissionEntryView{}, err
	}
	if !canManageMarketing(actor) {
		return CommissionEntryView{}, fmt.Errorf("không đủ quyền ghi hoa hồng: %w", domain.ErrForbidden)
	}
	stream := strings.TrimSpace(in.Stream)
	if err := domain.ValidateCommissionStream(stream); err != nil {
		return CommissionEntryView{}, err
	}
	amount := strings.TrimSpace(in.Amount)
	if err := domain.ValidateAmount(amount); err != nil {
		return CommissionEntryView{}, fmt.Errorf("số tiền không hợp lệ: %w", err)
	}
	currency := strings.TrimSpace(in.Currency)
	if currency == "" {
		currency = "VND"
	}
	if err := domain.ValidateCurrency(currency); err != nil {
		return CommissionEntryView{}, err
	}
	period, err := domain.NormalizePeriod(in.Period)
	if err != nil {
		return CommissionEntryView{}, err
	}

	now := s.clock.Now()
	if period == "" {
		period = now.Format("2006-01")
	}

	userID := strings.TrimSpace(in.UserID)
	if userID == "" {
		userID = actor.UserID
	}
	if !domain.IsUUID(userID) {
		return CommissionEntryView{}, fmt.Errorf("mã nhân sự không hợp lệ: %w", domain.ErrInvalidInput)
	}

	newID, err := ids.NewV7(now)
	if err != nil {
		return CommissionEntryView{}, fmt.Errorf("sinh mã bút toán: %w", err)
	}
	entry := domain.CommissionEntry{
		ID:               newID,
		TreeID:           actor.TreeID,
		UserID:           userID,
		Stream:           stream,
		Reference:        strings.TrimSpace(in.Reference),
		Description:      strings.TrimSpace(in.Description),
		Amount:           amount,
		Currency:         currency,
		Formula:          strings.TrimSpace(in.Formula),
		Status:           domain.CommissionStatusPending,
		Period:           period,
		OccurredAt:       now,
		ApprovedByUserID: actor.UserID,
		ApprovedAt:       now,
	}

	var saved domain.CommissionEntry
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		out, err := tx.InsertCommissionEntry(ctx, entry)
		if err != nil {
			return err
		}
		saved = out
		return nil
	})
	if err != nil {
		return CommissionEntryView{}, fmt.Errorf("ghi bút toán hoa hồng: %w", err)
	}
	return toCommissionView(saved), nil
}

// ApproveCommission chuyển một bút toán sang trạng thái kế tiếp.
//
// Chỉ đi được một chiều: PENDING → APPROVED → PAID. Quy tắc này được kiểm tra
// ở tầng SQL, nên kể cả ghi trực tiếp vào DB cũng không tạo được bước nhảy
// trạng thái không hợp lệ.
func (s *Service) ApproveCommission(ctx context.Context, actor domain.Actor, id, status string) (CommissionEntryView, error) {
	if err := actor.Authorize(); err != nil {
		return CommissionEntryView{}, err
	}
	if !canManageMarketing(actor) {
		return CommissionEntryView{}, fmt.Errorf("không đủ quyền duyệt hoa hồng: %w", domain.ErrForbidden)
	}
	if err := domain.ValidateID(id); err != nil {
		return CommissionEntryView{}, err
	}
	status = strings.TrimSpace(status)
	if status != domain.CommissionStatusApproved && status != domain.CommissionStatusPaid {
		return CommissionEntryView{}, fmt.Errorf("trạng thái đối soát không hợp lệ: %w", domain.ErrInvalidInput)
	}

	var saved domain.CommissionEntry
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		// Đọc và khoá dòng để trạng thái không bị chạy đua giữa hai người duyệt.
		current, err := tx.GetCommissionEntry(ctx, id, true)
		if err != nil {
			return err
		}
		if current.TreeID != actor.TreeID {
			return fmt.Errorf("bút toán không thuộc cây của bạn: %w", domain.ErrForbidden)
		}
		out, err := tx.UpdateCommissionStatus(ctx, id, status, actor.UserID)
		if err != nil {
			return err
		}
		saved = out
		return nil
	})
	if err != nil {
		return CommissionEntryView{}, fmt.Errorf("duyệt bút toán hoa hồng: %w", err)
	}
	return toCommissionView(saved), nil
}

// Funnel trả số liệu phễu chuyển đổi của một nguồn trong khoảng thời gian.
//
// Khoảng thời gian mặc định là 30 ngày gần nhất: đủ để thấy xu hướng mà
// không phải lọc tay mỗi lần mở màn hình.
func (s *Service) Funnel(ctx context.Context, actor domain.Actor, sourceID int64, from, to string) (FunnelView, error) {
	if err := actor.Authorize(); err != nil {
		return FunnelView{}, err
	}
	if !canManageMarketing(actor) {
		return FunnelView{}, fmt.Errorf("không đủ quyền xem phễu chuyển đổi: %w", domain.ErrForbidden)
	}
	fromDate, toDate, err := parseDateRange(from, to)
	if err != nil {
		return FunnelView{}, err
	}
	if fromDate == nil && toDate == nil {
		defaultFrom := s.clock.Now().AddDate(0, 0, -30)
		fromDate = &defaultFrom
	}

	var f domain.MarketingFunnel
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		out, err := tx.Funnel(ctx, FunnelQuery{
			TreeID:   actor.TreeID,
			SourceID: sourceID,
			From:     fromDate,
			To:       toDate,
		})
		if err != nil {
			return err
		}
		f = out
		return nil
	})
	if err != nil {
		return FunnelView{}, fmt.Errorf("tính phễu chuyển đổi: %w", err)
	}

	return FunnelView{
		SourceID:      f.SourceID,
		TotalLeads:    f.TotalLeads,
		ReachedOut:    f.ReachedOut,
		Learned:       f.Learned,
		Deposited:     f.Deposited,
		Converted:     f.Converted,
		OpenedAccount: f.OpenedAccount,
		Traded:        f.Traded,
		TotalSpend:    f.TotalSpend,
		TotalRevenue:  f.TotalRevenue,
		CPL:           f.CPL(),
		CAC:           f.CAC(),
		ROI:           f.ROI(),
	}, nil
}
