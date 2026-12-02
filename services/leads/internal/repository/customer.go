package repository

import (
	"context"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/jackc/pgx/v5"
)

// customerColumns là danh sách cột đọc khách hàng. Thứ tự phải khớp với scanCustomer.
//
// Cột `id` và các cột UUID được đọc dạng text để tránh phụ thuộc vào driver khi
// so sánh chuỗi. Ba cột tiền tệ giữ dạng NUMERIC và được đọc thành chuỗi để
// không đi qua float.
const customerColumns = `id::text, tree_id, COALESCE(origin_lead_id::text, ''), customer_code,
	full_name, phone_encrypted, phone_hash, phone_masked,
	COALESCE(mxv_account_code, ''), COALESCE(cqg_account_code, ''),
	COALESCE(primary_sales_user_id::text, ''), COALESCE(marketing_owner_id::text, ''),
	total_course_revenue::text, total_margin_deposited::text, total_lots_traded::text,
	customer_tier, converted_at, created_at, updated_at`

// scanCustomer đọc một dòng theo customerColumns.
func scanCustomer(row pgx.Row) (domain.Customer, error) {
	var c domain.Customer
	err := row.Scan(&c.ID, &c.TreeID, &c.OriginLeadID, &c.CustomerCode, &c.FullName,
		&c.PhoneEncrypted, &c.PhoneHash, &c.PhoneMasked,
		&c.MXVAccountCode, &c.CQGAccountCode,
		&c.PrimarySalesUserID, &c.MarketingOwnerID,
		&c.TotalCourseRevenue, &c.TotalMarginDeposited, &c.TotalLotsTraded,
		&c.CustomerTier, &c.ConvertedAt, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return domain.Customer{}, err
	}
	return c, nil
}

// InsertCustomer ghi khách hàng mới.
//
// Mã khách hàng do hàm `customer_code_next` trong DB sinh, nên repository gọi hàm
// đó thay vì nhận mã từ tầng nghiệp vụ. Cách này đảm bảo mã không trùng kể cả khi
// nhiều tiến trình cùng tạo khách hàng.
//
// `owner_org_path` lưu nhánh của chủ sở hữu tại thời điểm chuyển đổi, dùng để
// áp dụng BOLA guard khi đọc danh sách khách hàng.
func (t *txStore) InsertCustomer(ctx context.Context, c domain.Customer) (domain.Customer, error) {
	query := `
		INSERT INTO customers (id, tree_id, origin_lead_id, customer_code, full_name,
		                       phone_encrypted, phone_hash, phone_masked,
		                       mxv_account_code, cqg_account_code,
		                       primary_sales_user_id, marketing_owner_id,
		                       total_course_revenue, total_margin_deposited, total_lots_traded,
		                       customer_tier, converted_at, created_at, updated_at,
		                       owner_org_path)
		VALUES ($1::uuid, $2, NULLIF($3, '')::uuid, customer_code_next($16::timestamptz), $4, $5,
		        $6, $7, NULLIF($8, ''), NULLIF($9, ''),
		        NULLIF($10, '')::uuid, NULLIF($11, '')::uuid,
		        $12::numeric, $13::numeric, $14::numeric,
		        $15, $16, $17, $18,
		        NULLIF($19, '')::text::ltree)
		RETURNING ` + customerColumns
	row := t.tx.QueryRow(ctx, query,
		c.ID, c.TreeID, c.OriginLeadID, c.FullName,
		c.PhoneEncrypted, c.PhoneHash, c.PhoneMasked,
		c.MXVAccountCode, c.CQGAccountCode,
		c.PrimarySalesUserID, c.MarketingOwnerID,
		c.TotalCourseRevenue, c.TotalMarginDeposited, c.TotalLotsTraded,
		c.CustomerTier, c.ConvertedAt, c.CreatedAt, c.UpdatedAt,
		c.OwnerOrgPath,
	)
	saved, err := scanCustomer(row)
	if err != nil {
		return domain.Customer{}, mapErr("thêm khách hàng", err)
	}
	return saved, nil
}

// GetCustomerByPhoneHash đọc khách hàng theo chỉ mục HMAC SĐT trong cây.
//
// Dùng để liên kết khách hàng đã có sẵn khi chuyển đổi, tránh tạo trùng.
func (t *txStore) GetCustomerByPhoneHash(ctx context.Context, treeID int64, phoneHash []byte) (domain.Customer, error) {
	query := `SELECT ` + customerColumns + ` FROM customers WHERE tree_id = $1 AND phone_hash = $2`
	c, err := scanCustomer(t.tx.QueryRow(ctx, query, treeID, phoneHash))
	if err != nil {
		return domain.Customer{}, mapErr("đọc khách hàng", err)
	}
	return c, nil
}

// GetCustomer đọc khách hàng theo id trong cây.
func (t *txStore) GetCustomer(ctx context.Context, treeID int64, id string) (domain.Customer, error) {
	query := `SELECT ` + customerColumns + ` FROM customers WHERE id = $1::uuid AND tree_id = $2`
	c, err := scanCustomer(t.tx.QueryRow(ctx, query, id, treeID))
	if err != nil {
		return domain.Customer{}, mapErr("đọc khách hàng", err)
	}
	return c, nil
}

// InsertCustomerTransaction ghi một giao dịch tài chính của khách hàng.
//
// `verify_status` mặc định là PENDING: kế toán đối soát sau, đúng như
// `yeucau.md` §3.4.D yêu cầu.
func (t *txStore) InsertCustomerTransaction(ctx context.Context, tx domain.CustomerTransaction) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO customer_transactions (id, customer_id, lead_id, tx_type, amount, currency,
		    lot_volume, evidence_s3_key, recorded_by_user_id, verified_by_user_id,
		    verify_status, occurred_at, created_at, updated_at)
		 VALUES ($1::uuid, $2::uuid, NULLIF($3, '')::uuid, $4, $5::numeric, $6,
		         NULLIF($7, '')::numeric, NULLIF($8, ''), $9::uuid, NULLIF($10, '')::uuid,
		         $11, $12, $13, $13)`,
		tx.ID, tx.CustomerID, tx.LeadID, tx.TxType, tx.Amount, tx.Currency,
		tx.LotVolume, tx.EvidenceS3Key, tx.RecordedByUserID, tx.VerifiedByUserID,
		tx.VerifyStatus, tx.OccurredAt, tx.CreatedAt,
	)
	return mapErr("ghi giao dịch khách hàng", err)
}

// MarkLeadConverted đánh dấu lead đã chuyển đổi thành khách hàng.
//
// Ba trạng thái được ghi đồng thời: `is_converted_customer = TRUE` để lead rời
// khỏi kho số và danh sách data thô, `customer_id` để liên kết ngược, và
// `status` chuyển sang mã trạng thái cuối cùng của luồng chuyển đổi.
//
// Bộ đếm "Không nghe máy" được đặt lại vì chu kỳ sở hữu kết thúc.
func (t *txStore) MarkLeadConverted(ctx context.Context, leadID string, customerID string, statusCode string) error {
	tag, err := t.tx.Exec(ctx,
		`UPDATE leads
		 SET is_converted_customer = TRUE,
		     customer_id = $2::uuid,
		     status = $3,
		     is_in_pool = FALSE,
		     pool_org_path = NULL,
		     pool_priority_rank = NULL,
		     entered_pool_at = NULL,
		     no_answer_count = 0,
		     last_counter_at = NULL,
		     status_version = status_version + 1,
		     version = version + 1,
		     updated_at = NOW()
		 WHERE id = $1::uuid`,
		leadID, customerID, statusCode,
	)
	if err != nil {
		return mapErr("đánh dấu lead đã chuyển đổi", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// AddCustomerTotals cộng dồn doanh thu, ký quỹ và khối lượng lô của khách hàng.
//
// Cột tổng là NUMERIC nên phép cộng diễn ra trong chính PostgreSQL, không qua
// float của Go. Số tiền truyền vào đã là chuỗi thập phân chuẩn hoá.
//
// `lot_volume` chỉ cộng khi có giá trị: giao dịch khóa học không có khối lượng lô.
func (t *txStore) AddCustomerTotals(ctx context.Context, customerID string, revenue, margin, lotVolume string) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE customers
		 SET total_course_revenue = total_course_revenue + $2::numeric,
		     total_margin_deposited = total_margin_deposited + $3::numeric,
		     total_lots_traded = total_lots_traded + COALESCE(NULLIF($4, '')::numeric, 0),
		     updated_at = NOW()
		 WHERE id = $1::uuid`,
		customerID, revenue, margin, lotVolume,
	)
	return mapErr("cộng tổng khách hàng", err)
}
