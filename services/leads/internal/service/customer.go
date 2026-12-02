package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/ids"
)

const (
	// actionConvertLead là hành động nhật ký khi chuyển đổi lead thành khách hàng.
	actionConvertLead = "CHUYEN_DOI_KHACH_HANG"
	// StatusConverted là mã trạng thái cuối cùng của một lead đã chuyển đổi.
	//
	// Theo `yeucau.md` §3.4.D, lead chuyển đổi phải tự rời khỏi Danh sách Data
	// thô và xuất hiện trong Danh sách Khách hàng.
	StatusConverted = "DA_CHUYEN_DOI_KHACH_HANG"
)

// ConvertLeadInput là dữ liệu Modal Xác nhận Giao dịch.
//
// Theo `yeucau.md` §3.4.D, giao diện bắt buộc phải có các trường này khi
// nhân viên chọn một trạng thái thuộc nhóm tài chính.
type ConvertLeadInput struct {
	// FullName là tên khách hàng.
	FullName string
	// TxType là loại giao dịch.
	TxType string
	// Amount là số tiền dạng chuỗi thập phân. Dùng chuỗi để không đi qua float.
	Amount string
	// Currency là đơn vị tiền tệ: VND hoặc USD.
	Currency string
	// MXVAccountCode và CQGAccountCode là mã tài khoản, nếu khách đã cung cấp.
	MXVAccountCode string
	CQGAccountCode string
	// MarketingOwnerID là người marketing giới thiệu, dùng cho hoa hồng nguồn 2
	// và nguồn 3.
	MarketingOwnerID string
	// EvidenceS3Key là khoá ảnh biên lai chuyển khoản trên S3/MinIO.
	EvidenceS3Key string
	// Note là ghi chú về giao dịch.
	Note string
	// OccurredAt là thời điểm phát sinh giao dịch. Rỗng nghĩa là lúc chuyển đổi.
	OccurredAt *string
	// LotVolume là khối lượng lô, chỉ dùng với giao dịch lô.
	LotVolume string
}

// CustomerView là khách hàng trả về cho người gọi.
type CustomerView struct {
	ID             string `json:"id"`
	CustomerCode   string `json:"customer_code"`
	FullName       string `json:"full_name"`
	PhoneMasked    string `json:"phone_masked"`
	MXVAccountCode string `json:"mxv_account_code"`
	CQGAccountCode string `json:"cqg_account_code"`
	// Phone là SĐT đầy đủ, chỉ trả về cho người có quyền xem khách hàng.
	Phone                string `json:"phone,omitempty"`
	PrimarySalesUserID   string `json:"primary_sales_user_id"`
	MarketingOwnerID     string `json:"marketing_owner_id"`
	TotalCourseRevenue   string `json:"total_course_revenue"`
	TotalMarginDeposited string `json:"total_margin_deposited"`
	TotalLotsTraded      string `json:"total_lots_traded"`
	CustomerTier         string `json:"customer_tier"`
	ConvertedAt          string `json:"converted_at"`
}

// ConvertLeadView là kết quả chuyển đổi lead thành khách hàng.
type ConvertLeadView struct {
	Customer      CustomerView `json:"customer"`
	LeadID        string       `json:"lead_id"`
	TransactionID string       `json:"transaction_id"`
	// Linked là true khi khách hàng đã tồn tại trước đó và chỉ được liên kết.
	Linked bool `json:"linked"`
}

// ConvertLead chuyển đổi một lead thành khách hàng.
//
// Toàn bộ nghiệp vụ nằm trong MỘT transaction ACID duy nhất trên PostgreSQL,
// đúng như `yeucau.md` §3.4.D yêu cầu:
//  1. Tạo (hoặc liên kết nếu khách đã mua trước đó) bản ghi trong `customers`.
//  2. Chuyển trạng thái bản ghi trong danh sách Liên hệ thành đã chuyển đổi.
//  3. Khởi tạo bản ghi giao dịch trong `customer_transactions`.
//  4. Bắn sự kiện `CustomerRevenueRecorded` qua Kafka.
//
// Nếu một bước lỗi thì toàn bộ rollback, không để lại trạng thái nửa vời.
func (s *Service) ConvertLead(ctx context.Context, actor domain.Actor, id string, in ConvertLeadInput) (ConvertLeadView, error) {
	if err := actor.Authorize(); err != nil {
		return ConvertLeadView{}, err
	}
	if err := requireCapability(actor, domain.CapabilityCustomerConvert); err != nil {
		return ConvertLeadView{}, err
	}
	if err := domain.ValidateID(id); err != nil {
		return ConvertLeadView{}, err
	}
	txType := strings.TrimSpace(in.TxType)
	if err := domain.ValidateTxType(txType); err != nil {
		return ConvertLeadView{}, err
	}
	amount := strings.TrimSpace(in.Amount)
	if err := domain.ValidateAmount(amount); err != nil {
		return ConvertLeadView{}, err
	}
	currency := strings.TrimSpace(in.Currency)
	if currency == "" {
		currency = "VND"
	}
	if err := domain.ValidateCurrency(currency); err != nil {
		return ConvertLeadView{}, err
	}
	fullName := strings.TrimSpace(in.FullName)
	if len([]rune(fullName)) > 200 {
		return ConvertLeadView{}, fmt.Errorf("tên khách hàng tối đa 200 ký tự: %w", domain.ErrInvalidInput)
	}
	marketingOwner := strings.TrimSpace(in.MarketingOwnerID)
	if marketingOwner != "" && !domain.IsUUID(marketingOwner) {
		return ConvertLeadView{}, fmt.Errorf("mã người marketing không hợp lệ: %w", domain.ErrInvalidInput)
	}
	now := s.now()
	var view ConvertLeadView
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		lead, err := tx.GetLead(ctx, actor.TreeID, id, true)
		if err != nil {
			return err
		}
		if !actor.CanAccess(lead) {
			return fmt.Errorf("lead không thuộc phạm vi: %w", domain.ErrNotFound)
		}
		if lead.Status == StatusConverted {
			return fmt.Errorf("lead đã được chuyển đổi thành khách hàng: %w", domain.ErrConflict)
		}
		// Khách hàng đã có sẵn với cùng SĐT trong cây thì liên kết vào bản ghi
		// đó, không tạo trùng.
		customer, err := tx.GetCustomerByPhoneHash(ctx, actor.TreeID, lead.PhoneHash)
		linked := false
		if err == nil {
			linked = true
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if !linked {
			newID, err := ids.NewV7(now)
			if err != nil {
				return fmt.Errorf("sinh mã khách hàng: %w", err)
			}
			customer = domain.Customer{
				ID:                   newID,
				TreeID:               actor.TreeID,
				OriginLeadID:         lead.ID,
				FullName:             fullName,
				PhoneEncrypted:       lead.PhoneEncrypted,
				PhoneHash:            lead.PhoneHash,
				PhoneMasked:          lead.PhoneMasked,
				MXVAccountCode:       strings.TrimSpace(in.MXVAccountCode),
				CQGAccountCode:       strings.TrimSpace(in.CQGAccountCode),
				PrimarySalesUserID:   lead.OwnerUserID,
				OwnerOrgPath:         lead.OwnerOrgPath,
				MarketingOwnerID:     marketingOwner,
				TotalCourseRevenue:   "0",
				TotalMarginDeposited: "0",
				TotalLotsTraded:      "0",
				CustomerTier:         "MOI",
				ConvertedAt:          now,
				CreatedAt:            now,
				UpdatedAt:            now,
			}
			customer, err = tx.InsertCustomer(ctx, customer)
			if err != nil {
				return err
			}
		}
		// Ghi giao dịch tài chính. Số tiền là chuỗi thập phân, cột NUMERIC nên
		// phép cộng diễn ra trong PostgreSQL, chính xác tuyệt đối.
		txID, err := ids.NewV7(now)
		if err != nil {
			return fmt.Errorf("sinh mã giao dịch: %w", err)
		}
		occurredAt := now
		if in.OccurredAt != nil && strings.TrimSpace(*in.OccurredAt) != "" {
			occurredAt, err = parseOccurredAt(*in.OccurredAt, now)
			if err != nil {
				return err
			}
		}
		if err := tx.InsertCustomerTransaction(ctx, domain.CustomerTransaction{
			ID:               txID,
			CustomerID:       customer.ID,
			LeadID:           lead.ID,
			TxType:           txType,
			Amount:           amount,
			Currency:         currency,
			LotVolume:        strings.TrimSpace(in.LotVolume),
			EvidenceS3Key:    strings.TrimSpace(in.EvidenceS3Key),
			RecordedByUserID: actor.UserID,
			VerifyStatus:     domain.VerifyStatusPending,
			OccurredAt:       occurredAt,
			CreatedAt:        now,
		}); err != nil {
			return err
		}
		// Cộng dồn tổng doanh thu, ký quỹ và khối lượng lô theo loại giao dịch.
		revenue, margin, lot := "0", "0", ""
		switch txType {
		case domain.TxTypeCourseDeposit, domain.TxTypeCourseFull:
			revenue = amount
		case domain.TxTypeMarginDeposit:
			margin = amount
		case domain.TxTypeMarginWithdraw:
			margin = "-" + amount
		case domain.TxTypeTradingLotFee:
			margin = amount
			lot = strings.TrimSpace(in.LotVolume)
		}
		if err := tx.AddCustomerTotals(ctx, customer.ID, revenue, margin, lot); err != nil {
			return err
		}
		// Đọc lại khách hàng để lấy tổng đã cộng dồn, vì bản ghi trong bộ nhớ
		// chưa có tổng mới.
		customer, err = tx.GetCustomer(ctx, actor.TreeID, customer.ID)
		if err != nil {
			return err
		}
		// Lead rời khỏi danh sách data thô: đánh dấu đã chuyển đổi và trừ khỏi
		// kho số nếu đang nằm kho.
		if err := tx.MarkLeadConverted(ctx, lead.ID, customer.ID, StatusConverted); err != nil {
			return err
		}
		// Lịch sử sở hữu ghi lại việc chuyển đổi, để không mất dấu vết.
		if err := tx.InsertOwnershipHistory(ctx, domain.OwnershipHistory{
			LeadID:      lead.ID,
			FromUserID:  lead.OwnerUserID,
			ToUserID:    lead.OwnerUserID,
			ToOrgNodeID: lead.OwnerOrgNodeID,
			ToOrgPath:   lead.OwnerOrgPath,
			ChangeType:  domain.OwnershipConvertedToCustomer,
			ActorUserID: actor.UserID,
			Detail: map[string]any{
				"customer_id":    customer.ID,
				"customer_code":  customer.CustomerCode,
				"transaction_id": txID,
				"tx_type":        txType,
				"amount":         amount,
				"currency":       currency,
			},
			OccurredAt: now,
		}); err != nil {
			return err
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      lead.ID,
			ActorUserID: actor.UserID,
			Action:      actionConvertLead,
			Detail: map[string]any{
				"customer_id":    customer.ID,
				"customer_code":  customer.CustomerCode,
				"transaction_id": txID,
				"tx_type":        txType,
				"amount":         amount,
				"currency":       currency,
			},
			CreatedAt: now,
		}); err != nil {
			return err
		}
		// Sự kiện doanh thu: động cơ hoa hồng 3 nguồn nghe topic này.
		if err := s.emitCustomerRevenue(ctx, tx, customer, lead, txID, txType, amount, currency, actor); err != nil {
			return err
		}
		// Nhật ký kiểm toán tầng 2, ghi trong cùng transaction với nghiệp vụ.
		//
		// Trạng thái trước là trạng thái lead trước khi chuyển đổi; trạng thái sau
		// là thông tin khách hàng vừa tạo hoặc liên kết. SĐT chỉ ở dạng đã che.
		beforeState := leadAuditState(lead)
		afterState := map[string]any{
			"lead_id":         lead.ID,
			"customer_id":     customer.ID,
			"customer_code":   customer.CustomerCode,
			"full_name":       customer.FullName,
			"phone_masked":    customer.PhoneMasked,
			"tx_type":         txType,
			"amount":          amount,
			"currency":        currency,
			"linked":          linked,
			"transaction_id":  txID,
			"marketing_owner": customer.MarketingOwnerID,
			"total_revenue":   customer.TotalCourseRevenue,
			"total_margin":    customer.TotalMarginDeposited,
		}
		if err := s.emitAudit(ctx, tx, EventAuditLeadConverted, actor, lead.TreeID,
			actionConvertLead, domain.ResourceTypeCustomer, customer.ID, beforeState, afterState); err != nil {
			return err
		}
		view = ConvertLeadView{
			Customer:      customerView(customer, ""),
			LeadID:        lead.ID,
			TransactionID: txID,
			Linked:        linked,
		}
		return nil
	})
	if err != nil {
		return ConvertLeadView{}, err
	}
	return view, nil
}

// emitCustomerRevenue ghi sự kiện `CustomerRevenueRecorded` vào outbox.
//
// Theo `yeucau.md` §3.4.D, sự kiện này là đầu vào để tự động tính Hoa hồng Nguồn 2
// (Khách đạt chuẩn - CPA) và chuẩn bị dữ liệu cho Hoa hồng Nguồn 3 (Doanh số)
// cho Marketing (`marketing_owner_id`) và Sales.
//
// Sự kiện được ghi trong cùng transaction với nghiệp vụ, nên không thể xảy ra
// trường hợp đã ghi nhận doanh thu nhưng không phát tín hiệu.
func (s *Service) emitCustomerRevenue(
	ctx context.Context,
	tx Tx,
	customer domain.Customer,
	lead domain.Lead,
	txID string,
	txType string,
	amount string,
	currency string,
	actor domain.Actor,
) error {
	now := s.clock.Now().UTC()
	eventID, err := ids.NewV7(now)
	if err != nil {
		return fmt.Errorf("sinh mã sự kiện: %w", err)
	}
	payload := map[string]any{
		"customer_id":           customer.ID,
		"customer_code":         customer.CustomerCode,
		"lead_id":               lead.ID,
		"tree_id":               customer.TreeID,
		"transaction_id":        txID,
		"tx_type":               txType,
		"amount":                amount,
		"currency":              currency,
		"primary_sales_user_id": customer.PrimarySalesUserID,
		"marketing_owner_id":    customer.MarketingOwnerID,
		"recorded_by_user_id":   actor.UserID,
		"occurred_at":           now,
	}
	body, err := json.Marshal(envelope{
		EventID:    eventID,
		EventType:  EventCustomerRevenueRecorded,
		OccurredAt: now,
		Payload:    payload,
	})
	if err != nil {
		return fmt.Errorf("mã hóa sự kiện doanh thu: %w", err)
	}
	return tx.InsertOutbox(ctx, OutboxEvent{
		EventID:      eventID,
		EventType:    EventCustomerRevenueRecorded,
		Topic:        TopicRevenue,
		PartitionKey: customer.ID,
		Payload:      body,
	})
}

// customerView chuyển khách hàng thành DTO trả về.
//
// `phone` là SĐT đầy đủ, chỉ truyền vào khi người gọi có quyền xem.
func customerView(c domain.Customer, phone string) CustomerView {
	return CustomerView{
		ID:                   c.ID,
		CustomerCode:         c.CustomerCode,
		FullName:             c.FullName,
		PhoneMasked:          c.PhoneMasked,
		Phone:                phone,
		MXVAccountCode:       c.MXVAccountCode,
		CQGAccountCode:       c.CQGAccountCode,
		PrimarySalesUserID:   c.PrimarySalesUserID,
		MarketingOwnerID:     c.MarketingOwnerID,
		TotalCourseRevenue:   c.TotalCourseRevenue,
		TotalMarginDeposited: c.TotalMarginDeposited,
		TotalLotsTraded:      c.TotalLotsTraded,
		CustomerTier:         c.CustomerTier,
		ConvertedAt:          c.ConvertedAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
	}
}

// parseOccurredAt đọc thời điểm phát sinh giao dịch do người dùng nhập.
//
// Chấp nhận cả dạng RFC3339 (có múi giờ) và dạng ngày giờ không múi giờ, hiểu là
// giờ giờ phân bố. Khi không nhập được thì dùng thời điểm chuyển đổi.
func parseOccurredAt(raw string, fallback time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04:05", raw, time.FixedZone("ICT", 7*3600)); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", raw, time.FixedZone("ICT", 7*3600)); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.ParseInLocation("2006-01-02", raw, time.FixedZone("ICT", 7*3600)); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("thời điểm giao dịch không hợp lệ: %w", domain.ErrInvalidInput)
}
