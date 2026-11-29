package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/apexfintech/crm/services/leads/internal/crypto"
	"github.com/xuri/excelize/v2"
)

// doRaw gửi body thô (đã ký) và header tùy ý, dùng cho webhook và multipart.
func (f *fixture) doRaw(method, path, token, contentType string, body []byte, headers map[string]string) (int, []byte) {
	f.t.Helper()
	req, err := http.NewRequest(method, f.srv.URL+path, bytes.NewReader(body))
	if err != nil {
		f.t.Fatalf("tạo request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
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

// uploadFile gửi file qua multipart tới POST /api/v1/leads/import.
func (f *fixture) uploadFile(token, fileName string, content []byte, mergeMode string) (int, []byte) {
	f.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", fileName)
	if err != nil {
		f.t.Fatalf("tạo trường file: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		f.t.Fatalf("ghi file: %v", err)
	}
	if mergeMode != "" {
		if err := mw.WriteField("merge_mode", mergeMode); err != nil {
			f.t.Fatalf("ghi merge_mode: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		f.t.Fatalf("đóng multipart: %v", err)
	}
	return f.doRaw(http.MethodPost, "/api/v1/leads/import", token, mw.FormDataContentType(), buf.Bytes(), nil)
}

type sourceCreds struct {
	ID     int64  `json:"id"`
	Token  string `json:"webhook_token"`
	Secret string `json:"webhook_secret"`
}

// createSource tạo nguồn webhook bằng tài khoản quản lý cấp 3 trong nhánh org_1.org_2.
func (f *fixture) createSource(name string) sourceCreds {
	f.t.Helper()
	mgr := f.token(uidMgrL3, 1, "org_1.org_2", 3, "SALES")
	status, data := f.do(http.MethodPost, "/api/v1/leads/sources", mgr, map[string]any{"name": name})
	if status != http.StatusCreated {
		f.t.Fatalf("tạo nguồn: %d %s", status, data)
	}
	var s sourceCreds
	if err := json.Unmarshal(data, &s); err != nil {
		f.t.Fatalf("giải mã nguồn: %v", err)
	}
	return s
}

// postWebhook ký body bằng secret của nguồn rồi gửi. Khóa HMAC là chính chuỗi secret trả về cho client.
func (f *fixture) postWebhook(src sourceCreds, idemKey string, body any, sig string) (int, []byte) {
	f.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		f.t.Fatalf("mã hóa body: %v", err)
	}
	if sig == "" {
		sig = crypto.HMACSHA256Hex([]byte(src.Secret), raw)
	}
	headers := map[string]string{"X-Apex-Signature": sig}
	if idemKey != "" {
		headers["Idempotency-Key"] = idemKey
	}
	return f.doRaw(http.MethodPost, "/api/v1/webhooks/leads/"+src.Token, "", "application/json", raw, headers)
}

type reportDTO struct {
	BatchID  int64 `json:"batch_id"`
	Replayed bool  `json:"replayed"`
	Total    int   `json:"total"`
	Created  int   `json:"created"`
	Merged   int   `json:"merged"`
	Skipped  int   `json:"skipped"`
	Errors   int   `json:"errors"`
}

func decodeReport(t *testing.T, data []byte) reportDTO {
	t.Helper()
	var r reportDTO
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatalf("giải mã báo cáo: %v (%s)", err, data)
	}
	return r
}

func TestCSVImportWithBOMSemicolonAndVietnameseHeaders(t *testing.T) {
	f := newFixture(t)
	tok := f.staffA()
	csv := "\xEF\xBB\xBFSĐT;Họ tên;Nguồn;Ghi chú\n" +
		"0912345678;Nguyễn Văn A;Facebook;quan tâm\n" +
		"912345679;Trần Thị B;Zalo;gọi lại\n" +
		"123;Lỗi SĐT;Web;\n"

	status, data := f.uploadFile(tok, "khach.csv", []byte(csv), "")
	if status != http.StatusOK {
		t.Fatalf("nhập CSV: %d %s", status, data)
	}
	r := decodeReport(t, data)
	if r.Total != 3 || r.Created != 2 || r.Errors != 1 {
		t.Fatalf("mong đợi total=3 created=2 errors=1, nhận %+v", r)
	}

	// SĐT 9 số bị mất số 0 vẫn được khôi phục và tạo đúng lead.
	status, data = f.do(http.MethodGet, "/api/v1/leads?limit=10", tok, nil)
	if status != http.StatusOK {
		t.Fatalf("danh sách: %d %s", status, data)
	}
	// Cột "Nguồn" không phải alias hay SĐT nên phải đi vào info với khóa đã chuẩn hóa "nguon".
	if !bytes.Contains(data, []byte(`"nguon":"Facebook"`)) {
		t.Fatalf("thiếu cột info nguon từ file: %s", data)
	}
	if !bytes.Contains(data, []byte("*****")) {
		t.Fatalf("SĐT phải được che trong danh sách: %s", data)
	}
	if bytes.Contains(data, []byte("912345679")) {
		t.Fatalf("danh sách rò rỉ SĐT thô: %s", data)
	}
}

func TestXLSXImportRestoresLeadingZero(t *testing.T) {
	f := newFixture(t)
	x := excelize.NewFile()
	sheet := x.GetSheetName(0)
	_ = x.SetSheetRow(sheet, "A1", &[]any{"Số điện thoại", "Tên", "Dự án"})
	_ = x.SetSheetRow(sheet, "A2", &[]any{912345678, "Lê Văn C", "Vinhomes"})
	var buf bytes.Buffer
	if _, err := x.WriteTo(&buf); err != nil {
		t.Fatalf("tạo xlsx: %v", err)
	}

	tok := f.staffA()
	status, data := f.uploadFile(tok, "lead.xlsx", buf.Bytes(), "")
	if status != http.StatusOK {
		t.Fatalf("nhập XLSX: %d %s", status, data)
	}
	if r := decodeReport(t, data); r.Created != 1 {
		t.Fatalf("mong đợi 1 lead từ XLSX: %+v", r)
	}
	// Lead vừa tạo phải trùng với SĐT 0912345678 khi nhập tay.
	status, _, data = f.createLead(tok, "0912345678")
	if status != http.StatusConflict {
		t.Fatalf("SĐT từ Excel phải khôi phục số 0 để trùng, nhận %d %s", status, data)
	}
}

func TestSkipAndMergeModes(t *testing.T) {
	f := newFixture(t)
	tok := f.staffA()
	f.mustCreate(tok, rawPhoneV)

	csv := "sdt,ten\n0912345678,Đổi tên\n"
	status, data := f.uploadFile(tok, "a.csv", []byte(csv), "SKIP_EXISTING")
	if status != http.StatusOK {
		t.Fatalf("SKIP_EXISTING: %d %s", status, data)
	}
	if r := decodeReport(t, data); r.Skipped != 1 || r.Merged != 0 {
		t.Fatalf("SKIP_EXISTING phải bỏ qua: %+v", r)
	}

	status, data = f.uploadFile(tok, "b.csv", []byte(csv), "MERGE_EXISTING")
	if status != http.StatusOK {
		t.Fatalf("MERGE_EXISTING: %d %s", status, data)
	}
	if r := decodeReport(t, data); r.Merged != 1 {
		t.Fatalf("MERGE_EXISTING phải gộp: %+v", r)
	}
	var version int
	var alias string
	if err := f.pool.QueryRow(context.Background(),
		`SELECT version, alias_name FROM leads WHERE phone_hash IS NOT NULL ORDER BY created_at LIMIT 1`,
	).Scan(&version, &alias); err != nil {
		t.Fatal(err)
	}
	if version != 2 || alias != "Đổi tên" {
		t.Fatalf("gộp phải tăng version và cập nhật tên: version=%d alias=%q", version, alias)
	}
}

func TestMergeBlockedOutsideScopeBOLA(t *testing.T) {
	f := newFixture(t)
	f.mustCreate(f.staffA(), rawPhoneV)

	// Nhân viên B cùng nhánh nhưng không sở hữu lead: không được gộp qua import.
	tokB := f.token(uidStaffB, 1, "org_1.org_2.org_5", 6, "SALES")
	status, data := f.uploadFile(tokB, "x.csv", []byte("sdt,ten\n0912345678,Bị sửa\n"), "MERGE_EXISTING")
	if status != http.StatusOK {
		t.Fatalf("import: %d %s", status, data)
	}
	if r := decodeReport(t, data); r.Merged != 0 || r.Skipped != 1 {
		t.Fatalf("BOLA: dòng ngoài phạm vi phải bị bỏ qua: %+v", r)
	}
	var alias string
	if err := f.pool.QueryRow(context.Background(), `SELECT alias_name FROM leads LIMIT 1`).Scan(&alias); err != nil {
		t.Fatal(err)
	}
	if alias == "Bị sửa" {
		t.Fatal("BOLA: lead của người khác bị sửa qua import")
	}
}

func TestStaffCannotCreateSource(t *testing.T) {
	f := newFixture(t)
	status, data := f.do(http.MethodPost, "/api/v1/leads/sources", f.staffA(), map[string]any{"name": "Nguồn"})
	if status != http.StatusForbidden {
		t.Fatalf("nhân viên cấp 6 không được tạo nguồn: %d %s", status, data)
	}
}

func TestWebhookSignatureRequired(t *testing.T) {
	f := newFixture(t)
	src := f.createSource("Facebook Ads")
	body := map[string]any{"records": []map[string]any{{"phone": rawPhoneV, "alias_name": "A"}}}

	status, data := f.postWebhook(src, "k-1", body, "00ff")
	if status != http.StatusUnauthorized || f.code(data) != "CHU_KY_KHONG_HOP_LE" {
		t.Fatalf("chữ ký sai phải bị 401: %d %s", status, data)
	}
	status, data = f.postWebhook(src, "k-1", body, "")
	if status != http.StatusOK {
		t.Fatalf("chữ ký đúng phải thành công: %d %s", status, data)
	}
	if r := decodeReport(t, data); r.Created != 1 {
		t.Fatalf("webhook phải tạo 1 lead: %+v", r)
	}
}

func TestWebhookUnknownTokenRejected(t *testing.T) {
	f := newFixture(t)
	fake := sourceCreds{Token: strings.Repeat("a", 64), Secret: "x"}
	status, data := f.postWebhook(fake, "k", map[string]any{"records": []any{}}, "")
	if status != http.StatusNotFound {
		t.Fatalf("token lạ phải bị 404: %d %s", status, data)
	}
}

func TestWebhookIdempotencyReplay(t *testing.T) {
	f := newFixture(t)
	src := f.createSource("Zalo OA")
	body := map[string]any{"records": []map[string]any{{"phone": rawPhoneV, "alias_name": "B"}}}

	status, data := f.postWebhook(src, "req-42", body, "")
	if status != http.StatusOK {
		t.Fatalf("lần đầu: %d %s", status, data)
	}
	first := decodeReport(t, data)

	status, data = f.postWebhook(src, "req-42", body, "")
	if status != http.StatusOK {
		t.Fatalf("replay: %d %s", status, data)
	}
	second := decodeReport(t, data)
	if !second.Replayed || second.BatchID != first.BatchID || second.Created != first.Created {
		t.Fatalf("replay phải trả lại đúng lô cũ: first=%+v second=%+v", first, second)
	}

	var batches, leads int
	ctx := context.Background()
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM import_batches`).Scan(&batches); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM leads`).Scan(&leads); err != nil {
		t.Fatal(err)
	}
	if batches != 1 || leads != 1 {
		t.Fatalf("replay không được xử lý lại: batches=%d leads=%d", batches, leads)
	}
}

func TestWebhookRequiresIdempotencyKey(t *testing.T) {
	f := newFixture(t)
	src := f.createSource("Form")
	status, data := f.postWebhook(src, "", map[string]any{"records": []map[string]any{{"phone": rawPhoneV}}}, "")
	if status != http.StatusBadRequest {
		t.Fatalf("thiếu Idempotency-Key phải bị 400: %d %s", status, data)
	}
}

func TestWebhookPartialFailureCounted(t *testing.T) {
	f := newFixture(t)
	src := f.createSource("Web form")
	records := []map[string]any{
		{"phone": rawPhoneV, "alias_name": "Ok"},
		{"phone": "sai", "alias_name": "Lỗi"},
	}
	status, data := f.postWebhook(src, fmt.Sprintf("batch-%d", 1), map[string]any{"records": records}, "")
	if status != http.StatusOK {
		t.Fatalf("webhook: %d %s", status, data)
	}
	if r := decodeReport(t, data); r.Created != 1 || r.Errors != 1 || r.Total != 2 {
		t.Fatalf("mong đợi created=1 errors=1: %+v", r)
	}
}

// randomBytes dùng để kiểm tra body rác không làm sập handler.
func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestImportRejectsGarbageFile(t *testing.T) {
	f := newFixture(t)
	status, data := f.uploadFile(f.staffA(), "rac.xlsx", randomBytes(t, 256), "")
	if status != http.StatusBadRequest {
		t.Fatalf("file rác phải bị 400: %d %s", status, data)
	}
}
