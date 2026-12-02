package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/crypto"
	"github.com/apexfintech/crm/services/leads/internal/platform/clock"
	"github.com/apexfintech/crm/services/leads/internal/platform/kafka"
	"github.com/apexfintech/crm/services/leads/internal/platform/metrics"
	"github.com/apexfintech/crm/services/leads/internal/platform/testdb"
	"github.com/apexfintech/crm/services/leads/internal/repository"
	"github.com/apexfintech/crm/services/leads/internal/service"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Người dùng giả lập trong test tích hợp. Mỗi người có một claim IAM khác nhau để kiểm tra BOLA.
const (
	uidStaffA = "11111111-1111-4111-8111-111111111111" // nhân viên cấp 6, nhánh org_1.org_2.org_5
	uidStaffB = "22222222-2222-4222-8222-222222222222" // nhân viên cấp 6, cùng nhánh với A
	uidMgrL3  = "33333333-3333-4333-8333-333333333333" // quản lý cấp 3, nhánh org_1.org_2
	uidMgrL1  = "44444444-4444-4444-8444-444444444444" // giám đốc cấp 1, nhánh org_1
	uidHR     = "55555555-5555-4555-8555-555555555555" // phòng Nhân sự, cấp 3
	uidOther  = "66666666-6666-4666-8666-666666666666" // người dùng ở cây tổ chức khác
	uidMgrSib = "77777777-7777-4777-8777-777777777777" // quản lý nhánh anh em org_1.org_3

	rawPhone  = "+84912345678"
	rawPhoneV = "0912345678"

	// testTreeID là cây tổ chức mà mọi người dùng giả lập trong test đều thuộc.
	//
	// Danh mục trạng thái và luật SLA là **theo cây** (migration 0015), nên dữ
	// liệu chèn trực tiếp trong test cũng phải nằm ở cây này, nếu không mọi use
	// case đọc theo cây sẽ trả về "không tìm thấy".
	testTreeID = 1
)

type fixture struct {
	t    *testing.T
	pool *pgxpool.Pool
	repo *repository.Store
	svc  *service.Service
	srv  *httptest.Server
}

// newFixture dựng toàn bộ stack thật: PostgreSQL riêng cho test, store, service, handler và router.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := testdb.New(t)
	// Ghi log ra stdout khi có biến môi trường bật, để tìm lỗi trong test.
	logOut := io.Discard
	if os.Getenv("LEADS_TEST_VERBOSE") != "" {
		logOut = os.Stdout
	}
	logger := slog.New(slog.NewTextHandler(logOut, nil))
	clk := clock.System{}

	cipher, err := crypto.NewCipher(bytesOf(0x11, 32))
	if err != nil {
		t.Fatalf("khóa mã hóa: %v", err)
	}
	indexer, err := crypto.NewBlindIndexer(bytesOf(0x22, 32))
	if err != nil {
		t.Fatalf("khóa chỉ mục: %v", err)
	}
	masker, err := crypto.NewMasker(3, 2, crypto.DefaultMask)
	if err != nil {
		t.Fatalf("cấu hình che SĐT: %v", err)
	}
	repo := repository.NewStore(pool)
	svc, err := service.New(repo, clk, cipher, indexer, masker)
	if err != nil {
		t.Fatalf("dựng service: %v", err)
	}
	tv, err := NewTokenVerifier(testSecret, clk)
	if err != nil {
		t.Fatalf("dựng bộ xác minh token: %v", err)
	}
	h, err := NewHandler(svc, tv, logger)
	if err != nil {
		t.Fatalf("dựng handler: %v", err)
	}
	ready := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	// Truyền kho dữ liệu thật làm nơi ghi nhật ký tầng 1, để test kiểm chứng
	// được cả hai tầng nhật ký trên cùng một PostgreSQL.
	srv := httptest.NewServer(NewRouter(h, ready, logger, repo, metrics.New()))
	t.Cleanup(srv.Close)
	return &fixture{t: t, pool: pool, repo: repo, svc: svc, srv: srv}
}

func bytesOf(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}

// token ký access token giống IAM: HS256, issuer và audience đúng, hạn 1 giờ.
func (f *fixture) token(userID string, tree int64, orgPath string, level int, dept string) string {
	f.t.Helper()
	now := time.Now()
	return signToken(f.t, TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    tokenIssuer,
			Audience:  jwt.ClaimStrings{tokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
		TreeID:             tree,
		OrgNodeID:          1,
		OrgPath:            orgPath,
		Level:              level,
		DepartmentFunction: dept,
	}, testSecret)
}

func (f *fixture) do(method, path, token string, body any) (int, []byte) {
	f.t.Helper()
	status, data := f.doWithHeaders(method, path, token, body, nil)
	return status, data
}

// doRaw gọi API với header tuỳ chọn. Dùng cho test kiểm tra header thiết bị.
func (f *fixture) doWithHeaders(method, path, token string, body any, headers map[string]string) (int, []byte) {
	f.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			f.t.Fatalf("mã hóa body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, f.srv.URL+path, rdr)
	if err != nil {
		f.t.Fatalf("tạo request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatalf("gọi %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		f.t.Fatalf("đọc phản hồi: %v", err)
	}
	return resp.StatusCode, data
}

func (f *fixture) code(data []byte) string {
	f.t.Helper()
	var p problem
	if err := json.Unmarshal(data, &p); err != nil {
		f.t.Fatalf("phản hồi không phải problem JSON: %v (%s)", err, data)
	}
	return p.Code
}

func (f *fixture) createLead(token, phone string) (int, LeadDTO, []byte) {
	f.t.Helper()
	status, data := f.do(http.MethodPost, "/api/v1/leads", token, map[string]any{
		"phone":       phone,
		"alias_name":  "Khách hàng A",
		"source_code": "WEBSITE",
		"status":      "MOI",
		"info":        map[string]any{"ghi_chu": "quan tâm gói vay"},
	})
	var dto LeadDTO
	if status == http.StatusCreated {
		if err := json.Unmarshal(data, &dto); err != nil {
			f.t.Fatalf("giải mã lead: %v", err)
		}
	}
	return status, dto, data
}

func (f *fixture) mustCreate(token, phone string) LeadDTO {
	f.t.Helper()
	status, dto, data := f.createLead(token, phone)
	if status != http.StatusCreated {
		f.t.Fatalf("tạo lead thất bại: %d %s", status, data)
	}
	return dto
}

func (f *fixture) staffA() string {
	return f.token(uidStaffA, 1, "org_1.org_2.org_5", 6, "SALES")
}

func TestCreateLeadReturnsPhoneOnlyToOwner(t *testing.T) {
	f := newFixture(t)
	status, dto, data := f.createLead(f.staffA(), rawPhoneV)
	if status != http.StatusCreated {
		t.Fatalf("mong đợi 201, nhận %d: %s", status, data)
	}
	if dto.Phone != rawPhone {
		t.Fatalf("chủ lead phải nhận SĐT đầy đủ, nhận %q", dto.Phone)
	}
	if dto.PhoneMasked == rawPhone || dto.PhoneMasked == "" {
		t.Fatalf("phone_masked không được che đúng: %q", dto.PhoneMasked)
	}
	if dto.OwnerUserID != uidStaffA || dto.Version != 1 {
		t.Fatalf("chủ và version sai: %+v", dto)
	}
}

func TestGetLeadHidesPhoneFromNonOwner(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	status, data := f.do(http.MethodGet, "/api/v1/leads/"+lead.ID, f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), nil)
	if status != http.StatusOK {
		t.Fatalf("quản lý trong nhánh phải đọc được lead: %d %s", status, data)
	}
	if bytes.Contains(data, []byte(`"phone"`)) || bytes.Contains(data, []byte("912345678")) {
		t.Fatalf("người không phải chủ lead nhận được SĐT: %s", data)
	}
}

func TestListNeverContainsRawPhone(t *testing.T) {
	f := newFixture(t)
	f.mustCreate(f.staffA(), rawPhoneV)

	status, data := f.do(http.MethodGet, "/api/v1/leads", f.staffA(), nil)
	if status != http.StatusOK {
		t.Fatalf("danh sách: %d %s", status, data)
	}
	for _, leak := range []string{"912345678", "0912345678", "+84912345678", `"phone":`} {
		if bytes.Contains(data, []byte(leak)) {
			t.Fatalf("danh sách rò rỉ %q: %s", leak, data)
		}
	}
	var page struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("giải mã danh sách: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("mong đợi 1 lead, nhận %d", len(page.Items))
	}
	if _, ok := page.Items[0]["phone"]; ok {
		t.Fatal("DTO danh sách có trường phone")
	}
}

func TestPhoneStoredOnlyEncrypted(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)

	var enc, hash []byte
	var masked, payload string
	ctx := context.Background()
	if err := f.pool.QueryRow(ctx,
		`SELECT phone_encrypted, phone_hash, phone_masked FROM leads WHERE id = $1::uuid`, lead.ID,
	).Scan(&enc, &hash, &masked); err != nil {
		t.Fatalf("đọc lead từ DB: %v", err)
	}
	if bytes.Contains(enc, []byte("912345678")) || len(hash) != 32 {
		t.Fatalf("SĐT lưu không được mã hóa hoặc hash sai độ dài: enc=%x hash=%d byte", enc, len(hash))
	}
	if strings.Contains(masked, "912345678") {
		t.Fatalf("phone_masked lộ số: %q", masked)
	}
	if err := f.pool.QueryRow(ctx, `SELECT payload::text FROM outbox_events LIMIT 1`).Scan(&payload); err != nil {
		t.Fatalf("đọc outbox: %v", err)
	}
	if strings.Contains(payload, "912345678") {
		t.Fatalf("outbox chứa SĐT thô: %s", payload)
	}
}

func TestBOLAMatrix(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)
	path := "/api/v1/leads/" + lead.ID

	cases := []struct {
		name   string
		path   string
		token  string
		status int
		code   string
	}{
		{"chủ lead đọc được", path, f.staffA(), http.StatusOK, ""},
		{"nhân viên cùng nhánh không thấy lead người khác", path, f.token(uidStaffB, 1, "org_1.org_2.org_5", 6, "SALES"), http.StatusNotFound, "KHONG_TIM_THAY"},
		{"quản lý cấp 3 trong nhánh thấy lead", path, f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES"), http.StatusOK, ""},
		{"giám đốc cấp 1 thấy lead", path, f.token(uidMgrL1, 1, "org_1", 1, "BOARD"), http.StatusOK, ""},
		{"quản lý nhánh anh em bị chặn", path, f.token(uidMgrSib, 1, "org_1.org_3", 3, "SALES"), http.StatusNotFound, "KHONG_TIM_THAY"},
		{"người khác cây bị chặn", path, f.token(uidOther, 2, "org_9", 1, "BOARD"), http.StatusNotFound, "KHONG_TIM_THAY"},
		{"phòng HR bị từ chối", path, f.token(uidHR, 1, "org_1.org_2", 3, "HR"), http.StatusForbidden, "KHONG_DU_QUYEN"},
		{"không có token", path, "", http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE"},
		{"token sai khóa", path, signToken(t, TokenClaims{RegisteredClaims: jwt.RegisteredClaims{
			Subject: uidStaffA, Issuer: tokenIssuer, Audience: jwt.ClaimStrings{tokenAudience},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}, TreeID: 1, OrgPath: "org_1", Level: 1},
			"khoa-sai-hoan-toan-khong-khop-voi-iam-000000"), http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE"},
		{"id không phải UUID", "/api/v1/leads/khong-phai-uuid", f.staffA(), http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, data := f.do(http.MethodGet, c.path, c.token, nil)
			if status != c.status {
				t.Fatalf("mong đợi %d, nhận %d: %s", c.status, status, data)
			}
			if c.code != "" && f.code(data) != c.code {
				t.Fatalf("mong đợi mã %s, nhận %s", c.code, f.code(data))
			}
		})
	}
}

func TestBOLAAppliesToPatch(t *testing.T) {
	f := newFixture(t)
	lead := f.mustCreate(f.staffA(), rawPhoneV)
	path := "/api/v1/leads/" + lead.ID
	body := map[string]any{"version": 1, "alias_name": "Đã sửa"}

	status, data := f.do(http.MethodPatch, path, f.token(uidStaffB, 1, "org_1.org_2.org_5", 6, "SALES"), body)
	if status != http.StatusNotFound {
		t.Fatalf("nhân viên khác không được sửa lead: %d %s", status, data)
	}
	status, data = f.do(http.MethodPatch, path, f.token(uidHR, 1, "org_1.org_2", 3, "HR"), body)
	if status != http.StatusForbidden {
		t.Fatalf("HR không được sửa lead: %d %s", status, data)
	}
}

func TestDuplicatePhoneInTree(t *testing.T) {
	f := newFixture(t)
	f.mustCreate(f.staffA(), rawPhoneV)

	// Cùng SĐT viết theo dạng khác vẫn phải bị coi là trùng sau chuẩn hóa E.164.
	status, _, data := f.createLead(f.token(uidStaffB, 1, "org_1.org_2.org_5", 6, "SALES"), "+84 912 345 678")
	if status != http.StatusConflict || f.code(data) != "SDT_DA_TON_TAI" {
		t.Fatalf("trùng SĐT trong cây phải trả 409 SDT_DA_TON_TAI: %d %s", status, data)
	}

	// Cây khác được phép có cùng SĐT.
	status, _, data = f.createLead(f.token(uidOther, 2, "org_9", 6, "SALES"), rawPhoneV)
	if status != http.StatusCreated {
		t.Fatalf("cây khác phải tạo được cùng SĐT: %d %s", status, data)
	}
}

func TestCreateRejectsBadInput(t *testing.T) {
	f := newFixture(t)
	tok := f.staffA()

	status, data := f.do(http.MethodPost, "/api/v1/leads", tok, map[string]any{
		"phone": "123", "source_code": "WEBSITE",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("SĐT sai phải trả 400: %d %s", status, data)
	}
	status, data = f.do(http.MethodPost, "/api/v1/leads", tok, map[string]any{
		"phone": rawPhoneV, "source_code": "WEBSITE", "truong_la": 1,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("trường lạ phải bị từ chối: %d %s", status, data)
	}
}

func TestKeysetPaginationWalksAllLeads(t *testing.T) {
	f := newFixture(t)
	tok := f.staffA()
	created := make([]string, 0, 5)
	phones := []string{"0901000001", "0901000002", "0901000003", "0901000004", "0901000005"}
	for _, p := range phones {
		created = append(created, f.mustCreate(tok, p).ID)
	}

	seen := map[string]bool{}
	var order []string
	cursor := ""
	pages := 0
	for {
		path := "/api/v1/leads?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		status, data := f.do(http.MethodGet, path, tok, nil)
		if status != http.StatusOK {
			t.Fatalf("trang %d: %d %s", pages, status, data)
		}
		var page struct {
			Items      []leadListDTO `json:"items"`
			NextCursor string        `json:"next_cursor"`
		}
		if err := json.Unmarshal(data, &page); err != nil {
			t.Fatalf("giải mã trang: %v", err)
		}
		for _, it := range page.Items {
			if seen[it.ID] {
				t.Fatalf("lead %s xuất hiện hai lần", it.ID)
			}
			seen[it.ID] = true
			order = append(order, it.ID)
		}
		pages++
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
		if pages > 10 {
			t.Fatal("phân trang không kết thúc")
		}
	}
	if len(order) != 5 || pages != 3 {
		t.Fatalf("mong đợi 5 lead trong 3 trang, nhận %d lead trong %d trang", len(order), pages)
	}
	// Sắp theo created_at DESC: lead tạo sau cùng đứng đầu.
	if order[0] != created[4] || order[4] != created[0] {
		t.Fatalf("thứ tự keyset sai: %v", order)
	}
}

func TestInvalidCursorIsRejected(t *testing.T) {
	f := newFixture(t)
	status, data := f.do(http.MethodGet, "/api/v1/leads?cursor=khong-hop-le!!", f.staffA(), nil)
	if status != http.StatusBadRequest {
		t.Fatalf("cursor sai phải trả 400: %d %s", status, data)
	}
}

func TestOptimisticLockConflict(t *testing.T) {
	f := newFixture(t)
	tok := f.staffA()
	lead := f.mustCreate(tok, rawPhoneV)
	path := "/api/v1/leads/" + lead.ID

	status, data := f.do(http.MethodPatch, path, tok, map[string]any{"version": 1, "alias_name": "Lần 1"})
	if status != http.StatusOK {
		t.Fatalf("sửa đúng version phải thành công: %d %s", status, data)
	}
	var updated LeadDTO
	if err := json.Unmarshal(data, &updated); err != nil {
		t.Fatalf("giải mã lead: %v", err)
	}
	if updated.Version != 2 || updated.AliasName != "Lần 1" || updated.Phone != rawPhone {
		t.Fatalf("kết quả sửa sai: %+v", updated)
	}

	status, data = f.do(http.MethodPatch, path, tok, map[string]any{"version": 1, "alias_name": "Ghi đè"})
	if status != http.StatusConflict || f.code(data) != "PHIEN_BAN_CU" {
		t.Fatalf("version cũ phải bị 409 PHIEN_BAN_CU: %d %s", status, data)
	}
}

func TestUpdateWritesOutboxAndActivity(t *testing.T) {
	f := newFixture(t)
	tok := f.staffA()
	lead := f.mustCreate(tok, rawPhoneV)
	status, data := f.do(http.MethodPatch, "/api/v1/leads/"+lead.ID, tok,
		map[string]any{"version": 1, "status": "DANG_GOI"})
	if status != http.StatusOK {
		t.Fatalf("sửa trạng thái: %d %s", status, data)
	}

	ctx := context.Background()
	var events, activities int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM lead_activities WHERE lead_id = $1::uuid`, lead.ID).Scan(&activities); err != nil {
		t.Fatal(err)
	}
	if events != 2 || activities != 2 {
		t.Fatalf("mong đợi 2 sự kiện outbox và 2 lịch sử, nhận %d và %d", events, activities)
	}
}

// TestOutboxDeliveredToKafka đẩy sự kiện thật lên Kafka và đọc lại từ topic.
// Chỉ chạy khi đặt LEADS_TEST_KAFKA_BROKERS, ví dụ 127.0.0.1:59092.
func TestOutboxDeliveredToKafka(t *testing.T) {
	brokers := os.Getenv("LEADS_TEST_KAFKA_BROKERS")
	if brokers == "" {
		t.Skip("bỏ qua test Kafka: chưa đặt LEADS_TEST_KAFKA_BROKERS")
	}
	f := newFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	kpub, err := kafka.NewPublisher(brokers)
	if err != nil {
		t.Fatalf("tạo producer: %v", err)
	}
	defer kpub.Close()
	if err := kpub.EnsureTopics(ctx, service.EventTopics(), 3, 1); err != nil {
		t.Fatalf("tạo topic: %v", err)
	}

	lead := f.mustCreate(f.staffA(), rawPhoneV)
	n, err := f.repo.ProcessBatch(ctx, 100, kpub.Publish)
	if err != nil {
		t.Fatalf("relay outbox: %v", err)
	}
	if n < 1 {
		t.Fatalf("relay không gửi sự kiện nào")
	}
	var pending int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE published_at IS NULL`).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("còn %d sự kiện chưa đánh dấu đã gửi", pending)
	}

	cl, err := kgo.NewClient(
		kgo.SeedBrokers(strings.Split(brokers, ",")...),
		kgo.ConsumeTopics(service.TopicLifecycle),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		t.Fatalf("tạo consumer: %v", err)
	}
	defer cl.Close()

	for {
		if ctx.Err() != nil {
			t.Fatalf("không đọc được sự kiện của lead %s từ topic: %v", lead.ID, ctx.Err())
		}
		fetches := cl.PollFetches(ctx)
		if errs := fetches.Errors(); len(errs) > 0 && ctx.Err() == nil {
			for _, e := range errs {
				if e.Err != context.Canceled && e.Err != context.DeadlineExceeded {
					t.Fatalf("lỗi đọc Kafka: %v", e.Err)
				}
			}
		}
		found := false
		fetches.EachRecord(func(r *kgo.Record) {
			if string(r.Key) != lead.ID {
				return
			}
			found = true
			if strings.Contains(string(r.Value), "912345678") {
				t.Errorf("sự kiện Kafka chứa SĐT thô: %s", r.Value)
			}
		})
		if found {
			return
		}
	}
}
