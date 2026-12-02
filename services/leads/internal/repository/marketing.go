package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
)

// InsertCampaign ghi chiến dịch marketing mới.
func (t *txStore) InsertCampaign(ctx context.Context, c domain.MarketingCampaign) (domain.MarketingCampaign, error) {
	err := t.tx.QueryRow(ctx,
		`INSERT INTO marketing_campaigns
		   (id, tree_id, source_id, name, channel, tracking_code, status, budget, started_at, ended_at)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING id::text, tree_id, source_id, name, channel, tracking_code, status,
		           budget::text, started_at, ended_at, created_at, updated_at`,
		c.ID, c.TreeID, c.SourceID, c.Name, c.Channel, c.TrackingCode, c.Status,
		c.Budget, c.StartedAt, c.EndedAt,
	).Scan(&c.ID, &c.TreeID, &c.SourceID, &c.Name, &c.Channel, &c.TrackingCode, &c.Status,
		&c.Budget, &c.StartedAt, &c.EndedAt, &c.CreatedAt, &c.UpdatedAt)
	return c, mapErr("ghi chiến dịch marketing", err)
}

// ListCampaigns đọc danh sách chiến dịch của một cây.
//
// `sourceID` khác 0 thì chỉ đọc chiến dịch của nguồn đó.
func (t *txStore) ListCampaigns(ctx context.Context, treeID int64, sourceID int64) ([]domain.MarketingCampaign, error) {
	query := `
		SELECT id::text, tree_id, source_id, name, channel, tracking_code, status,
		       budget::text, started_at, ended_at, created_at, updated_at
		FROM marketing_campaigns
		WHERE tree_id = $1`
	args := []any{treeID}
	if sourceID > 0 {
		args = append(args, sourceID)
		query += fmt.Sprintf(` AND source_id = $%d`, len(args))
	}
	query += ` ORDER BY created_at DESC`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc chiến dịch marketing", err)
	}
	defer rows.Close()

	var out []domain.MarketingCampaign
	for rows.Next() {
		var c domain.MarketingCampaign
		if err := rows.Scan(&c.ID, &c.TreeID, &c.SourceID, &c.Name, &c.Channel, &c.TrackingCode,
			&c.Status, &c.Budget, &c.StartedAt, &c.EndedAt, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, mapErr("quét chiến dịch marketing", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách chiến dịch marketing", err)
	}
	return out, nil
}

// InsertAdSpend ghi chi phí quảng cáo của một nguồn trong một ngày.
//
// Trùng (source_id, spend_date, channel) thì ghi đè, vì nhập lại cùng một ngày
// là chỉnh số liệu chứ không phải thêm mới.
func (t *txStore) InsertAdSpend(ctx context.Context, s domain.AdSpend) (domain.AdSpend, error) {
	err := t.tx.QueryRow(ctx,
		`INSERT INTO marketing_ad_spend (id, tree_id, source_id, spend_date, amount, currency, channel)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (source_id, spend_date, channel) DO UPDATE SET
		     amount = EXCLUDED.amount, currency = EXCLUDED.currency
		 RETURNING id::text, tree_id, source_id, spend_date, amount::text, currency, channel, created_at`,
		s.ID, s.TreeID, s.SourceID, s.SpendDate, s.Amount, s.Currency, s.Channel,
	).Scan(&s.ID, &s.TreeID, &s.SourceID, &s.SpendDate, &s.Amount, &s.Currency, &s.Channel, &s.CreatedAt)
	return s, mapErr("ghi chi phí quảng cáo", err)
}

// ListAdSpend đọc chi phí quảng cáo của một cây trong khoảng thời gian.
//
// `from` và `to` là mốc ngày. Nil nghĩa là không lọc theo ngày.
func (t *txStore) ListAdSpend(ctx context.Context, treeID int64, sourceID int64, from, to *time.Time) ([]domain.AdSpend, error) {
	query := `
		SELECT id::text, tree_id, source_id, spend_date, amount::text, currency, channel, created_at
		FROM marketing_ad_spend
		WHERE tree_id = $1`
	args := []any{treeID}
	if sourceID > 0 {
		args = append(args, sourceID)
		query += fmt.Sprintf(` AND source_id = $%d`, len(args))
	}
	if from != nil {
		args = append(args, *from)
		query += fmt.Sprintf(` AND spend_date >= $%d`, len(args))
	}
	if to != nil {
		args = append(args, *to)
		query += fmt.Sprintf(` AND spend_date <= $%d`, len(args))
	}
	query += ` ORDER BY spend_date DESC`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc chi phí quảng cáo", err)
	}
	defer rows.Close()

	var out []domain.AdSpend
	for rows.Next() {
		var s domain.AdSpend
		if err := rows.Scan(&s.ID, &s.TreeID, &s.SourceID, &s.SpendDate, &s.Amount,
			&s.Currency, &s.Channel, &s.CreatedAt); err != nil {
			return nil, mapErr("quét chi phí quảng cáo", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách chi phí quảng cáo", err)
	}
	return out, nil
}

// InsertCommissionEntry ghi một bút toán hoa hồng mới.
func (t *txStore) InsertCommissionEntry(ctx context.Context, e domain.CommissionEntry) (domain.CommissionEntry, error) {
	err := t.tx.QueryRow(ctx,
		`INSERT INTO marketing_commission_entries
		   (id, tree_id, user_id, stream, reference, description, amount, currency,
		    formula, status, period, occurred_at, approved_by_user_id, approved_at)
		 VALUES ($1::uuid, $2, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::uuid, $14)
		 RETURNING id::text, tree_id, user_id::text, stream, reference, description,
		           amount::text, currency, formula, status, period, occurred_at,
		           approved_by_user_id::text, approved_at, created_at, updated_at`,
		e.ID, e.TreeID, e.UserID, e.Stream, e.Reference, e.Description, e.Amount, e.Currency,
		e.Formula, e.Status, e.Period, e.OccurredAt, e.ApprovedByUserID, e.ApprovedAt,
	).Scan(&e.ID, &e.TreeID, &e.UserID, &e.Stream, &e.Reference, &e.Description,
		&e.Amount, &e.Currency, &e.Formula, &e.Status, &e.Period, &e.OccurredAt,
		&e.ApprovedByUserID, &e.ApprovedAt, &e.CreatedAt, &e.UpdatedAt)
	return e, mapErr("ghi bút toán hoa hồng", err)
}

// ListCommissionEntries đọc sổ cái hoa hồng.
//
// Lọc theo `userID` (rỗng là tất cả), `stream` (rỗng là tất cả) và `period`
// (rỗng là tất cả).
func (t *txStore) ListCommissionEntries(ctx context.Context, treeID int64, userID, stream, period string) ([]domain.CommissionEntry, error) {
	query := `
		SELECT id::text, tree_id, user_id::text, stream, reference, description,
		       amount::text, currency, formula, status, period, occurred_at,
		       approved_by_user_id::text, approved_at, created_at, updated_at
		FROM marketing_commission_entries
		WHERE tree_id = $1`
	args := []any{treeID}
	if userID != "" {
		args = append(args, userID)
		query += fmt.Sprintf(` AND user_id = $%d::uuid`, len(args))
	}
	if stream != "" {
		args = append(args, stream)
		query += fmt.Sprintf(` AND stream = $%d`, len(args))
	}
	if period != "" {
		args = append(args, period)
		query += fmt.Sprintf(` AND period = $%d`, len(args))
	}
	query += ` ORDER BY occurred_at DESC, id DESC`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc sổ cái hoa hồng", err)
	}
	defer rows.Close()

	var out []domain.CommissionEntry
	for rows.Next() {
		var e domain.CommissionEntry
		if err := rows.Scan(&e.ID, &e.TreeID, &e.UserID, &e.Stream, &e.Reference, &e.Description,
			&e.Amount, &e.Currency, &e.Formula, &e.Status, &e.Period, &e.OccurredAt,
			&e.ApprovedByUserID, &e.ApprovedAt, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, mapErr("quét sổ cái hoa hồng", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt sổ cái hoa hồng", err)
	}
	return out, nil
}

// GetCommissionEntry đọc một bút toán hoa hồng theo id.
//
// Khi `lock` là true, dòng bị khóa đến hết transaction để chuyển trạng thái
// đối soát không bị chạy đua.
func (t *txStore) GetCommissionEntry(ctx context.Context, id string, lock bool) (domain.CommissionEntry, error) {
	query := `
		SELECT id::text, tree_id, user_id::text, stream, reference, description,
		       amount::text, currency, formula, status, period, occurred_at,
		       approved_by_user_id::text, approved_at, created_at, updated_at
		FROM marketing_commission_entries
		WHERE id = $1::uuid`
	if lock {
		query += ` FOR UPDATE`
	}

	var e domain.CommissionEntry
	err := t.tx.QueryRow(ctx, query, id).Scan(
		&e.ID, &e.TreeID, &e.UserID, &e.Stream, &e.Reference, &e.Description,
		&e.Amount, &e.Currency, &e.Formula, &e.Status, &e.Period, &e.OccurredAt,
		&e.ApprovedByUserID, &e.ApprovedAt, &e.CreatedAt, &e.UpdatedAt)
	return e, mapErr("đọc bút toán hoa hồng", err)
}

// UpdateCommissionStatus ghi trạng thái đối soát mới của một bút toán.
//
// Chỉ đi được một chiều PENDING → APPROVED → PAID. Việc giữ quy tắc này ở
// tầng SQL bảo đảm mọi đường ghi đều tuân thủ, không chỉ đường qua API.
func (t *txStore) UpdateCommissionStatus(ctx context.Context, id, status, approvedBy string) (domain.CommissionEntry, error) {
	var e domain.CommissionEntry
	err := t.tx.QueryRow(ctx,
		`UPDATE marketing_commission_entries
		 SET status = $2,
		     approved_by_user_id = $3::uuid,
		     approved_at = NOW(),
		     updated_at = NOW()
		 WHERE id = $1::uuid
		   AND (($2 = 'APPROVED' AND status = 'PENDING')
		     OR ($2 = 'PAID' AND status = 'APPROVED'))
		 RETURNING id::text, tree_id, user_id::text, stream, reference, description,
		           amount::text, currency, formula, status, period, occurred_at,
		           approved_by_user_id::text, approved_at, created_at, updated_at`,
		id, status, approvedBy,
	).Scan(&e.ID, &e.TreeID, &e.UserID, &e.Stream, &e.Reference, &e.Description,
		&e.Amount, &e.Currency, &e.Formula, &e.Status, &e.Period, &e.OccurredAt,
		&e.ApprovedByUserID, &e.ApprovedAt, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return e, mapErr("cập nhật trạng thái đối soát", err)
	}
	return e, nil
}

// FunnelQuery là phạm vi đọc số liệu phễu chuyển đổi.
type FunnelQuery = service.FunnelQuery

// Funnel đếm số liệu phễu chuyển đổi của một nguồn trong khoảng thời gian.
//
// Số liệu được đếm trực tiếp từ `leads` và `customers` nên không lệch với dữ
// liệu vận hành.
//
// Điều kiện trạng thái lấy từ danh mục `statuses` theo `status_group`, không
// hard-code mã trạng thái trong mã nguồn: Admin có thể thêm trạng thái mới
// thuộc cùng nhóm và phễu vẫn đếm đúng.
func (t *txStore) Funnel(ctx context.Context, q FunnelQuery) (domain.MarketingFunnel, error) {
	args := []any{q.TreeID}
	where := `WHERE l.tree_id = $1`
	if q.SourceID > 0 {
		args = append(args, q.SourceID)
		where += fmt.Sprintf(` AND l.source_id = $%d`, len(args))
	}
	if q.From != nil {
		args = append(args, *q.From)
		where += fmt.Sprintf(` AND l.created_at >= $%d`, len(args))
	}
	if q.To != nil {
		args = append(args, *q.To)
		where += fmt.Sprintf(` AND l.created_at < $%d`, len(args))
	}

	// Mỗi bước của phễu là một nhóm trạng thái trong danh mục, theo thứ tự:
	//   1. CONTACT_ATTEMPT: đã chạm tới khách hàng.
	//   2. QUALIFICATION: đã đạt điều kiện học.
	//   3. CONVERSION: đã nộp tiền khóa.
	//
	// Bước cao nhất mà một lead từng đạt được là bước tính cho lead đó, và các
	// bước thấp hơn được tính theo (phễu là dạng lũy tiến). Không lấy trạng
	// thái hiện tại vì lead đã chuyển đổi mang mã trạng thái riêng, không thuộc
	// nhóm nào, nên sẽ rơi khỏi phễu dù đã đi qua đủ các bước.
	//
	// Lịch sử thao tác là nguồn đúng: `lead_activities` là bảng append-only,
	// ghi lại mọi lần đổi trạng thái nên không bị mất dấu vết.
	query := `
		WITH lead_stage AS (
		    SELECT l.id,
		           l.is_converted_customer,
		           GREATEST(
		               COALESCE((
		                   SELECT MAX(CASE s.status_group
		                       WHEN 'CONTACT_ATTEMPT' THEN 1
		                       WHEN 'QUALIFICATION'   THEN 2
		                       WHEN 'CONVERSION'      THEN 3
		                       ELSE 0 END)
		                   FROM lead_activities a
		                   JOIN statuses s ON s.tree_id = l.tree_id AND s.status_code = a.detail->>'to_status'
		                   WHERE a.lead_id = l.id AND a.action = 'DOI_TRANG_THAI'
		               ), 0),
		               COALESCE((
		                   SELECT MAX(CASE s.status_group
		                       WHEN 'CONTACT_ATTEMPT' THEN 1
		                       WHEN 'QUALIFICATION'   THEN 2
		                       WHEN 'CONVERSION'      THEN 3
		                       ELSE 0 END)
		                   FROM statuses s WHERE s.tree_id = l.tree_id AND s.status_code = l.status
		               ), 0),
		               CASE WHEN l.is_converted_customer THEN 3 ELSE 0 END
		           ) AS stage
		    FROM leads l ` + where + `
		)
		SELECT
		    count(*)::int,
		    count(*) FILTER (WHERE stage >= 1)::int,
		    count(*) FILTER (WHERE stage >= 2)::int,
		    count(*) FILTER (WHERE stage >= 3)::int,
		    count(*) FILTER (WHERE is_converted_customer)::int
		FROM lead_stage`

	var f domain.MarketingFunnel
	f.SourceID = q.SourceID
	if err := t.tx.QueryRow(ctx, query, args...).Scan(
		&f.TotalLeads, &f.ReachedOut, &f.Learned, &f.Deposited, &f.Converted); err != nil {
		return f, mapErr("đếm phễu chuyển đổi", err)
	}

	// Số khách đã mở tài khoản và đã giao dịch lot: đếm trên bảng khách hàng.
	//
	// `customers.origin_lead_id` có thể NULL (khách đến từ nguồn khác), nên
	// điều kiện lọc theo nguồn và thời gian phải xử lý được cả trường NULL:
	// dùng COALESCE cho nguồn, và điều kiện thời gian chỉ áp dụng khi có lead gốc.
	custArgs := []any{q.TreeID}
	custWhere := `WHERE c.tree_id = $1`
	if q.SourceID > 0 {
		custArgs = append(custArgs, q.SourceID)
		custWhere += fmt.Sprintf(` AND COALESCE(l.source_id, 0) = $%d`, len(custArgs))
	}
	if q.From != nil {
		custArgs = append(custArgs, *q.From)
		custWhere += fmt.Sprintf(` AND l.created_at >= $%d`, len(custArgs))
	}
	if q.To != nil {
		custArgs = append(custArgs, *q.To)
		custWhere += fmt.Sprintf(` AND l.created_at < $%d`, len(custArgs))
	}

	custQuery := `
		SELECT
		    count(*) FILTER (WHERE c.mxv_account_code <> '' OR c.cqg_account_code <> '')::int,
		    count(*) FILTER (WHERE c.total_lots_traded > 0)::int,
		    COALESCE(sum(c.total_course_revenue), 0)::text
		FROM customers c
		LEFT JOIN leads l ON l.id = c.origin_lead_id ` + custWhere

	var opened, traded int
	var revenue string
	if err := t.tx.QueryRow(ctx, custQuery, custArgs...).Scan(&opened, &traded, &revenue); err != nil {
		return f, mapErr("đếm khách hàng theo phễu", err)
	}
	f.OpenedAccount = opened
	f.Traded = traded
	f.TotalRevenue = revenue

	// Tổng chi phí quảng cáo trong cùng khoảng.
	spendArgs := []any{q.TreeID}
	spendWhere := `WHERE tree_id = $1`
	if q.SourceID > 0 {
		spendArgs = append(spendArgs, q.SourceID)
		spendWhere += fmt.Sprintf(` AND source_id = $%d`, len(spendArgs))
	}
	if q.From != nil {
		spendArgs = append(spendArgs, *q.From)
		spendWhere += fmt.Sprintf(` AND spend_date >= ($%d)::date`, len(spendArgs))
	}
	if q.To != nil {
		spendArgs = append(spendArgs, *q.To)
		spendWhere += fmt.Sprintf(` AND spend_date <= ($%d)::date`, len(spendArgs))
	}

	var spend string
	if err := t.tx.QueryRow(ctx,
		`SELECT COALESCE(sum(amount), 0)::text FROM marketing_ad_spend `+spendWhere,
		spendArgs...,
	).Scan(&spend); err != nil {
		return f, mapErr("tính tổng chi phí quảng cáo", err)
	}
	f.TotalSpend = spend

	return f, nil
}
