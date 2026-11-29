package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestChuyenDoiLeadThanhKhachHang kiểm tra luồng chuyển đổi Data → Khách hàng.
//
// `yeucau.md` §3.4.D: trong 1 transaction ACID duy nhất phải tạo bản ghi
// `customers`, chuyển trạng thái lead, khởi tạo bản ghi giao dịch trong
// `customer_transactions` và bắn sự kiện `CustomerRevenueRecorded`.
func TestChuyenDoiLeadThanhKhachHang(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	status, data := f.do(http.MethodPost, "/api/v1/leads/"+lead.ID+"/convert", f.staffA(), map[string]any{
		"full_name":          "Nguyen Van A",
		"tx_type":            "COURSE_DEPOSIT",
		"amount":             "12500000.50",
		"currency":           "VND",
		"marketing_owner_id": uidMgrL3,
		"evidence_s3_key":    "bien-lai/2026/11/abc.pdf",
	})
	if status != http.StatusCreated {
		t.Fatalf("chuyển đổi khách hàng thất bại: %d %s", status, data)
	}

	var dto convertLeadDTO
	if err := json.Unmarshal(data, &dto); err != nil {
		t.Fatalf("giải mã kết quả: %v", err)
	}
	if dto.Customer.CustomerCode == "" {
		t.Fatalf("khách hàng phải có mã: %+v", dto)
	}
	if dto.TransactionID == "" {
		t.Fatal("phải có mã giao dịch")
	}
	if dto.Linked {
		t.Fatal("khách hàng mới tạo ra thì linked phải false")
	}
	// Mã khách hàng theo định dạng KH-YYYYMM-XXXXX.
	if len(dto.Customer.CustomerCode) != 15 || dto.Customer.CustomerCode[:3] != "KH-" {
		t.Fatalf("mã khách hàng sai định dạng KH-YYYYMM-XXXXX: %q", dto.Customer.CustomerCode)
	}
	// Số tiền phải giữ nguyên đến đồng, không qua float.
	if dto.Customer.TotalCourseRevenue != "12500000.50" {
		t.Fatalf("tổng doanh thu sai: %q", dto.Customer.TotalCourseRevenue)
	}

	// Trong DB: lead đã chuyển đổi, khách hàng đã tạo, giao dịch đã ghi.
	var isConverted bool
	var customerID, leadStatus string
	if err := f.pool.QueryRow(f.t.Context(),
		`SELECT is_converted_customer, COALESCE(customer_id::text, ''), status
		 FROM leads WHERE id = $1::uuid`, lead.ID,
	).Scan(&isConverted, &customerID, &leadStatus); err != nil {
		t.Fatalf("đọc lead: %v", err)
	}
	if !isConverted {
		t.Fatal("lead phải được đánh dấu đã chuyển đổi")
	}
	if customerID != dto.Customer.ID {
		t.Fatalf("lead trỏ sai khách hàng: %q", customerID)
	}
	if leadStatus != "DA_CHUYEN_DOI_KHACH_HANG" {
		t.Fatalf("trạng thái lead sai: %q", leadStatus)
	}

	var txCount int
	var amount, currency, verifyStatus string
	if err := f.pool.QueryRow(f.t.Context(),
		`SELECT count(*), min(amount::text), min(currency), min(verify_status)
		 FROM customer_transactions WHERE customer_id = $1::uuid`, dto.Customer.ID,
	).Scan(&txCount, &amount, &currency, &verifyStatus); err != nil {
		t.Fatalf("đọc giao dịch: %v", err)
	}
	if txCount != 1 {
		t.Fatalf("phải có 1 giao dịch, nhận %d", txCount)
	}
	if amount != "12500000.50" {
		t.Fatalf("số tiền giao dịch sai: %q", amount)
	}
	if currency != "VND" {
		t.Fatalf("đơn vị tiền tệ sai: %q", currency)
	}
	if verifyStatus != "PENDING" {
		t.Fatalf("giao dịch mới phải chờ đối soát: %q", verifyStatus)
	}

	// Sự kiện doanh thu phải nằm trong outbox.
	var events int
	if err := f.pool.QueryRow(f.t.Context(),
		`SELECT count(*) FROM outbox_events WHERE event_type = $1`, "crm.customers.revenue_recorded",
	).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 1 {
		t.Fatalf("phải có 1 sự kiện doanh thu, nhận %d", events)
	}
}
