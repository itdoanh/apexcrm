package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/pool"
	"github.com/apexfintech/crm/services/leads/internal/service"
)

// maxBodyBytes giới hạn body của mỗi request. Kích thước info được kiểm tra riêng ở domain.
const maxBodyBytes = 1 << 20

// Handler gom các endpoint HTTP của Lead. Mọi quyết định quyền nằm trong service.
type Handler struct {
	svc    *service.Service
	tokens *TokenVerifier
	logger *slog.Logger
	// pool là cầu nối tới động cơ kho số Rust. Rỗng khi chưa cấu hình, thì các
	// endpoint kho số trả lỗi rõ ràng thay vì im lặng.
	pool *pool.Client
	// internalToken là credential dùng chung giữa IAM và service Lead, dùng để
	// xác thực các endpoint quản trị nội bộ (đọc dữ liệu cây cho System Admin).
	//
	// Rỗng nghĩa là các endpoint nội bộ trả 401 cho mọi request: không cấu hình
	// credential thì không có đường nào vào được tầng quản trị.
	internalToken string
}

// NewHandler tạo Handler. Trả lỗi nếu thiếu phụ thuộc.
func NewHandler(svc *service.Service, tokens *TokenVerifier, logger *slog.Logger) (*Handler, error) {
	if svc == nil || tokens == nil || logger == nil {
		return nil, errors.New("thiếu phụ thuộc cho lớp HTTP Lead")
	}
	return &Handler{svc: svc, tokens: tokens, logger: logger}, nil
}

// WithInternalToken gắn credential nội bộ dùng để xác thực endpoint quản trị.
//
// Hàm này tách riêng khỏi `NewHandler` vì credential là phụ thuộc tuỳ chọn:
// service Lead vẫn phục vụ đầy đủ nghiệp vụ lead khi chưa cấu hình, còn các
// endpoint quản trị nội bộ trả 401.
func (h *Handler) WithInternalToken(token string) *Handler {
	h.internalToken = strings.TrimSpace(token)
	return h
}

// WithPool gắn cầu nối động cơ kho số vào handler.
//
// Hàm này tách riêng khỏi `NewHandler` vì động cơ kho số là phụ thuộc tuỳ
// chọn: service Lead vẫn chạy được (và vẫn phục vụ CRUD lead, trạng thái, SLA)
// khi chưa bật động cơ kho số.
func (h *Handler) WithPool(c *pool.Client) *Handler {
	h.pool = c
	return h
}

// decodeJSON đọc đúng một đối tượng JSON, từ chối trường lạ và body quá lớn.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return invalidInput("nội dung JSON không hợp lệ")
	}
	if dec.More() {
		return invalidInput("nội dung JSON có dữ liệu thừa")
	}
	return nil
}

// pathLeadID đọc tham số {id} và kiểm tra định dạng UUID trước khi xuống tầng dữ liệu.
func pathLeadID(r *http.Request) (string, error) {
	id := r.PathValue("id")
	if err := domain.ValidateID(id); err != nil {
		return "", err
	}
	return id, nil
}

// actorOrFail lấy người gọi từ context. Thiếu thì coi là phiên không hợp lệ.
func actorOrFail(r *http.Request) (domain.Actor, error) {
	a, ok := actorFrom(r.Context())
	if !ok {
		return domain.Actor{}, ErrSessionInvalid
	}
	return a, nil
}

// CreateLead xử lý POST /api/v1/leads. Trả 201 kèm SĐT đầy đủ cho chủ lead.
func (h *Handler) CreateLead(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req createLeadRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.CreateLead(r.Context(), actor, service.CreateInput{
		Phone:      req.Phone,
		AliasName:  req.AliasName,
		SourceCode: req.SourceCode,
		SourceID:   req.SourceID,
		Status:     req.Status,
		Info:       req.Info,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toLeadDTO(view))
}

// GetLead xử lý GET /api/v1/leads/{id}. Chỉ chủ lead nhận SĐT đã giải mã.
func (h *Handler) GetLead(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := pathLeadID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.GetLead(r.Context(), actor, id)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toLeadDTO(view))
}

// ListLeads xử lý GET /api/v1/leads?limit=&cursor=. Danh sách chỉ trả SĐT đã che.
func (h *Handler) ListLeads(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, h.logger, r, invalidInput("limit phải là số nguyên dương"))
			return
		}
		limit = n
	}
	page, err := h.svc.ListLeads(r.Context(), actor, limit, r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items := make([]leadListDTO, 0, len(page.Items))
	for _, l := range page.Items {
		items = append(items, toLeadListDTO(l))
	}
	writeJSON(w, http.StatusOK, leadPageDTO{Items: items, NextCursor: page.NextCursor})
}

// UpdateLead xử lý PATCH /api/v1/leads/{id}. Sai version trả 409.
func (h *Handler) UpdateLead(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := pathLeadID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req updateLeadRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.UpdateLead(r.Context(), actor, id, service.UpdateInput{
		Version:    req.Version,
		AliasName:  req.AliasName,
		SourceCode: req.SourceCode,
		Status:     req.Status,
		Info:       req.Info,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toLeadDTO(view))
}
