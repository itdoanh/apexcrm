package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/crypto"
	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
	"github.com/apexfintech/crm/services/leads/internal/tabular"
)

const (
	// maxUploadBytes giới hạn file tải lên (multipart). 50.000 dòng CSV/Excel thường dưới 20 MB.
	maxUploadBytes = 20 << 20
	// signatureHeader là header chứa HMAC-SHA256 (hex) của body webhook, khóa là secret của nguồn.
	signatureHeader   = "X-Apex-Signature"
	idempotencyHeader = "Idempotency-Key"
)

// createSourceRequest là body của POST /api/v1/leads/sources.
type createSourceRequest struct {
	Name string `json:"name"`
}

// createSourceResponse trả token và secret. Secret chỉ hiển thị đúng một lần.
type createSourceResponse struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	WebhookToken  string `json:"webhook_token"`
	WebhookSecret string `json:"webhook_secret"`
}

// importReportDTO là tóm tắt một lô nhập. Replayed = true khi trả lại kết quả của lần gửi trước.
type importReportDTO struct {
	BatchID  int64 `json:"batch_id"`
	Replayed bool  `json:"replayed"`
	Total    int   `json:"total"`
	Created  int   `json:"created"`
	Merged   int   `json:"merged"`
	Skipped  int   `json:"skipped"`
	Errors   int   `json:"errors"`
}

func toImportReportDTO(r service.ImportReport) importReportDTO {
	return importReportDTO{
		BatchID: r.BatchID, Replayed: r.Replayed, Total: r.Total,
		Created: r.Created, Merged: r.Merged, Skipped: r.Skipped, Errors: r.Errors,
	}
}

// webhookRecord là một bản ghi trong body webhook.
type webhookRecord struct {
	Phone     string         `json:"phone"`
	AliasName string         `json:"alias_name"`
	Info      map[string]any `json:"info"`
}

// webhookRequest là body của POST /api/v1/webhooks/leads/{token}.
type webhookRequest struct {
	MergeMode string          `json:"merge_mode"`
	Records   []webhookRecord `json:"records"`
}

// CreateSource xử lý POST /api/v1/leads/sources. Chỉ cấp 1 đến 5 được tạo nguồn riêng.
func (h *Handler) CreateSource(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req createSourceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	src, err := h.svc.CreateWebhookSource(r.Context(), actor, service.WebhookSourceInput{Name: req.Name})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, createSourceResponse{
		ID: src.ID, Name: src.Name, WebhookToken: src.WebhookToken, WebhookSecret: src.WebhookSecret,
	})
}

// ImportFile xử lý POST /api/v1/leads/import (multipart: file, merge_mode).
func (h *Handler) ImportFile(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeError(w, h.logger, r, invalidInput("file tải lên quá lớn hoặc không đúng định dạng multipart"))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	upload, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, h.logger, r, invalidInput("thiếu trường file"))
		return
	}
	defer func() { _ = upload.Close() }()
	data, err := io.ReadAll(upload)
	if err != nil {
		writeError(w, h.logger, r, invalidInput("không đọc được file tải lên"))
		return
	}
	rows, err := tabular.Parse(header.Filename, data)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	report, err := h.svc.ImportFile(r.Context(), actor, service.ImportInput{
		FileName:  header.Filename,
		MergeMode: r.FormValue("merge_mode"),
		Rows:      rows,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toImportReportDTO(report))
}

// ReceiveWebhook xử lý POST /api/v1/webhooks/leads/{token}. Không dùng Bearer token:
// xác thực bằng token đường dẫn và chữ ký HMAC-SHA256 trên body thô.
func (h *Handler) ReceiveWebhook(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	src, secret, err := h.svc.LoadWebhookSecret(r.Context(), token)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, h.logger, r, invalidInput("body webhook quá lớn hoặc không đọc được"))
		return
	}
	if !crypto.VerifyHMACSHA256Hex(secret, body, r.Header.Get(signatureHeader)) {
		writeError(w, h.logger, r, fmt.Errorf("sai chữ ký: %w", domain.ErrSignature))
		return
	}

	key := r.Header.Get(idempotencyHeader)
	var req webhookRequest
	if err := decodeWebhookBody(body, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	rows := make([]domain.ImportRow, 0, len(req.Records))
	for i, rec := range req.Records {
		rows = append(rows, domain.ImportRow{
			Number: i + 1, Phone: rec.Phone, AliasName: rec.AliasName, Info: rec.Info,
		})
	}
	report, err := h.svc.ImportWebhook(r.Context(), service.WebhookInput{
		Source:         src,
		IdempotencyKey: key,
		MergeMode:      req.MergeMode,
		Rows:           rows,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toImportReportDTO(report))
}

// decodeWebhookBody giải mã body đã đọc, từ chối trường lạ và dữ liệu thừa.
func decodeWebhookBody(body []byte, dst *webhookRequest) error {
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return invalidInput("nội dung JSON webhook không hợp lệ")
	}
	if dec.More() {
		return invalidInput("nội dung JSON webhook có dữ liệu thừa")
	}
	return nil
}
