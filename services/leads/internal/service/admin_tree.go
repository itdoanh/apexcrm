package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// Quản trị cây tổ chức từ phía System Admin.
//
// Yêu cầu của PO (phiên 38): System Admin phải "xem được cả lead/data khách
// hàng và báo cáo hoa hồng" của mọi cây (quyết định #4 ở phiên 37).
//
// Nguyên tắc thiết kế:
//   - System Admin nằm **ngoài cây tổ chức** (`yeucau.md` §2.1), nên không có
//     `tree_id` trong token. Vì vậy mọi endpoint quản trị đều nhận `tree_id`
//     trong đường dẫn, và tầng này nhận `tree_id` tường minh.
//   - Admin **chỉ đọc**, không ghi dữ liệu khách hàng. Ranh giới "Admin quản
//     trị cấu hình và tổ chức" được giữ nguyên; ghi lead là thao tác nghiệp vụ
//     của nhân sự.
//   - SĐT **luôn ở dạng đã che** kể cả khi Admin xem. Quyết định #4 của PO mở
//     rộng phạm vi *xem*, nhưng luật Zero-Leakage PII của `yeucau.md` §1.2
//     không đổi: không có đường nào trả SĐT thô cho Admin.
//   - Thao tác của Admin được xác thực bằng **credential nội bộ** giữa IAM và
//     service Lead, không phải token nghiệp vụ.

// AdminTreeQuery là phạm vi đọc dữ liệu của Admin trong một cây.
type AdminTreeQuery struct {
	// TreeID là cây tổ chức cần đọc.
	TreeID int64
	// Status lọc theo mã trạng thái của lead. Rỗng nghĩa là tất cả.
	Status string
	// SourceID lọc theo nguồn data. 0 nghĩa là tất cả.
	SourceID int64
	// After là vị trí con trỏ của trang trước. Nil nghĩa là trang đầu.
	After *Cursor
	// Limit là số dòng tối đa cần lấy.
	Limit int
}

// AdminLeadView là một dòng lead mà Admin xem được.
//
// SĐT chỉ ở dạng đã che (`PhoneMasked`), không có bản giải mã.
type AdminLeadView struct {
	ID           string `json:"id"`
	TreeID       int64  `json:"tree_id"`
	PhoneMasked  string `json:"phone_masked"`
	AliasName    string `json:"alias_name"`
	SourceCode   string `json:"source_code"`
	SourceID     *int64 `json:"source_id"`
	Status       string `json:"status"`
	OwnerUserID  string `json:"owner_user_id"`
	OwnerOrgPath string `json:"owner_org_path"`
	// IsInPool cho biết lead đang nằm trong kho số hay không.
	IsInPool bool `json:"is_in_pool"`
	// PoolOrgPath là nhánh chứa kho đang giữ lead. Rỗng nếu lead không nằm kho.
	PoolOrgPath string `json:"pool_org_path"`
	// IsConvertedCustomer cho biết lead đã chuyển đổi thành khách hàng.
	IsConvertedCustomer bool `json:"is_converted_customer"`
	// IsOrphanHold cho biết lead đang ở trạng thái treo chờ bàn giao.
	IsOrphanHold bool `json:"is_orphan_hold"`
	// OrphanHoldUserID là nhân sự đã nghỉ việc đang giữ data treo.
	OrphanHoldUserID string `json:"orphan_hold_user_id"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// AdminListTreeLeads đọc danh sách lead của một cây cho System Admin.
//
// Khác với `ListLeads` của cấp quản lý: không lọc theo nhánh cây, không giới
// hạn theo chủ sở hữu, và SĐT luôn ở dạng đã che.
func (s *Service) AdminListTreeLeads(ctx context.Context, q AdminTreeQuery) (ListPage, error) {
	if q.TreeID <= 0 {
		return ListPage{}, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if q.Limit <= 0 {
		q.Limit = defaultPageSize
	}
	if q.Limit > maxPageSize {
		q.Limit = maxPageSize
	}
	status := strings.TrimSpace(q.Status)
	if status != "" {
		if err := domain.ValidateStatusCode(status); err != nil {
			return ListPage{}, err
		}
	}

	limit := q.Limit + 1
	var raw []domain.Lead
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListAdminTreeLeads(ctx, q.TreeID, status, q.SourceID, q.After, limit)
		if err != nil {
			return err
		}
		raw = list
		return nil
	})
	if err != nil {
		return ListPage{}, fmt.Errorf("đọc danh sách lead của cây: %w", err)
	}

	page := ListPage{Items: raw}
	if len(raw) > q.Limit {
		page.Items = raw[:q.Limit]
		last := raw[q.Limit-1]
		page.NextCursor = EncodeCursor(Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return page, nil
}

// AdminTreeLeadCount đếm số lead của một cây theo bộ lọc.
//
// Tách riêng khỏi `AdminListTreeLeads` vì lọc theo trạng thái và nguồn là hai
// truy vấn khác nhau: danh sách dùng keyset để phân trang, còn đếm dùng COUNT.
func (s *Service) AdminTreeLeadCount(ctx context.Context, treeID int64, status string, sourceID int64) (int, error) {
	if treeID <= 0 {
		return 0, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	status = strings.TrimSpace(status)
	var count int
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		count, e = tx.CountAdminTreeLeads(ctx, treeID, status, sourceID)
		return e
	})
	if err != nil {
		return 0, fmt.Errorf("đếm lead của cây: %w", err)
	}
	return count, nil
}

// AdminTreeCommissionView là một dòng sổ cái hoa hồng mà Admin xem được.
type AdminTreeCommissionView struct {
	ID          string `json:"id"`
	TreeID      int64  `json:"tree_id"`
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
	CreatedAt   string `json:"created_at"`
}

// AdminListTreeCommissions đọc sổ cái hoa hồng của một cây cho System Admin.
//
// Khác với `ListCommissionEntries` của cấp quản lý: không ép về bút toán của
// chính người gọi, và lọc theo cây một cách tường minh.
func (s *Service) AdminListTreeCommissions(ctx context.Context, treeID int64, userID, stream, period string) ([]AdminTreeCommissionView, error) {
	if treeID <= 0 {
		return nil, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	userID = strings.TrimSpace(userID)
	if userID != "" && !domain.IsUUID(userID) {
		return nil, fmt.Errorf("mã người dùng không hợp lệ: %w", domain.ErrInvalidInput)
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

	var raw []domain.CommissionEntry
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListCommissionEntries(ctx, treeID, userID, stream, period)
		if err != nil {
			return err
		}
		raw = list
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc sổ cái hoa hồng của cây: %w", err)
	}

	out := make([]AdminTreeCommissionView, 0, len(raw))
	for _, e := range raw {
		out = append(out, AdminTreeCommissionView{
			ID:          e.ID,
			TreeID:      e.TreeID,
			UserID:      e.UserID,
			Stream:      e.Stream,
			Reference:   e.Reference,
			Description: e.Description,
			Amount:      e.Amount,
			Currency:    e.Currency,
			Formula:     e.Formula,
			Status:      e.Status,
			Period:      e.Period,
			OccurredAt:  e.OccurredAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
			CreatedAt:   e.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return out, nil
}

// AdminTreeFunnelView là số liệu phễu chuyển đổi của một cây.
type AdminTreeFunnelView struct {
	TreeID int64 `json:"tree_id"`
	// TotalLeads là tổng số lead trong khoảng thời gian.
	TotalLeads int `json:"total_leads"`
	// ReachedOut là số lead đã chạm tới khách hàng.
	ReachedOut int `json:"reached_out"`
	// Learned là số lead đã học xong khóa BMDTHH.
	Learned int `json:"learned"`
	// Deposited là số lead đã cọc hoặc mua khóa.
	Deposited int `json:"deposited"`
	// Converted là số lead đã chuyển thành khách hàng.
	Converted int `json:"converted"`
	// OpenedAccount là số khách đã mở tài khoản MXV.
	OpenedAccount int `json:"opened_account"`
	// Traded là số khách đã phát sinh giao dịch lot.
	Traded int `json:"traded"`
	// TotalSpend là tổng chi phí quảng cáo trong khoảng.
	TotalSpend string `json:"total_spend"`
	// TotalRevenue là tổng doanh thu của các khách từ nguồn.
	TotalRevenue string `json:"total_revenue"`
	// From và To là khoảng thời gian đã lọc. Rỗng nghĩa là không lọc.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// AdminTreeFunnel tính số liệu phễu chuyển đổi của một cây cho System Admin.
func (s *Service) AdminTreeFunnel(ctx context.Context, treeID int64, sourceID int64, from, to *time.Time) (AdminTreeFunnelView, error) {
	if treeID <= 0 {
		return AdminTreeFunnelView{}, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	var funnel domain.MarketingFunnel
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		funnel, e = tx.Funnel(ctx, FunnelQuery{TreeID: treeID, SourceID: sourceID, From: from, To: to})
		return e
	})
	if err != nil {
		return AdminTreeFunnelView{}, fmt.Errorf("tính phễu chuyển đổi của cây: %w", err)
	}
	view := AdminTreeFunnelView{
		TreeID:         treeID,
		TotalLeads:     funnel.TotalLeads,
		ReachedOut:     funnel.ReachedOut,
		Learned:        funnel.Learned,
		Deposited:      funnel.Deposited,
		Converted:      funnel.Converted,
		OpenedAccount:  funnel.OpenedAccount,
		Traded:         funnel.Traded,
		TotalSpend:     funnel.TotalSpend,
		TotalRevenue:   funnel.TotalRevenue,
	}
	if from != nil {
		view.From = from.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if to != nil {
		view.To = to.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return view, nil
}
