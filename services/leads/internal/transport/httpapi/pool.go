package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	poolv1 "github.com/apexfintech/crm/gen/apex/pool/v1"
	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/pool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// poolMuSoTrang là số mục mỗi trang của danh sách kho số.
const poolMuSoTrang = 20

// MucKhoDTO là một mục trong kho số trả về cho frontend.
//
// Số điện thoại luôn ở dạng đã che. SĐT thật chỉ được trả trong phản hồi của
// thao tác nhận, sau khi việc nhận đã thành công (nguyên tắc zero-leakage của
// `yeucau.md` §3.3).
type MucKhoDTO struct {
	PoolItemID    string `json:"pool_item_id"`
	PhoneMasked   string `json:"phone_masked"`
	AliasName     string `json:"alias_name"`
	SourceCode    string `json:"source_code"`
	Status        string `json:"status"`
	ReturnedCount int32  `json:"returned_count"`
	EnteredPoolAt string `json:"entered_pool_at"`
}

// TrangKhoDTO là một trang kho số cùng con trỏ trang tiếp theo.
type TrangKhoDTO struct {
	Items      []MucKhoDTO `json:"items"`
	NextCursor string      `json:"next_cursor"`
}

// HanMucKhoDTO là trạng thái hạn mức nhận số, dùng cho banner ở đầu màn hình kho.
type HanMucKhoDTO struct {
	Used                    int32 `json:"used"`
	Limit                   int32 `json:"limit"`
	CooldownRemainingSecond int32 `json:"cooldown_remaining_seconds"`
	MaxActiveLeadsCap       int32 `json:"max_active_leads_cap"`
	ActiveLeads             int32 `json:"active_leads"`
}

// LeadDaNhanDTO là lead vừa nhận được, kèm SĐT thật.
type LeadDaNhanDTO struct {
	LeadID     string `json:"lead_id"`
	Phone      string `json:"phone"`
	AliasName  string `json:"alias_name"`
	SourceCode string `json:"source_code"`
	Status     string `json:"status"`
}

// callerPool dựng thông tin người gọi cho động cơ kho số.
//
// Metadata gRPC do service Lead chèn, và động cơ kho số tự tra phạm vi kho
// trong `pool_access_scopes`. Cầu nối này không tự quyết định quyền.
func callerPool(actor domain.Actor) pool.Caller {
	return pool.Caller{
		UserID:    actor.UserID,
		TreeID:    actor.TreeID,
		OrgNodeID: actor.OrgNodeID,
		OrgPath:   actor.OrgPath,
		Level:     int32(actor.Level),
	}
}

// poolClient trả về cầu nối kho số của handler, hoặc lỗi nếu chưa cấu hình.
func (h *Handler) poolClient() (*pool.Client, error) {
	if h.pool == nil {
		return nil, errors.New("chưa cấu hình động cơ kho số")
	}
	return h.pool, nil
}

// requirePoolCapability kiểm tra quyền kho số của người gọi.
//
// Token không mang claim `caps` thì không chặn thêm (xem `service/capability.go`).
// Khi có claim, quyền phải nằm trong claim và module kho số phải đang mở.
func requirePoolCapability(actor domain.Actor, capability string) error {
	if actor.Capabilities == nil {
		return nil
	}
	if actor.Can(capability) {
		return nil
	}
	return fmt.Errorf("không đủ quyền %s: %w", capability, domain.ErrForbidden)
}

// ListPool xử lý GET /api/v1/pool. Trả một trang kho số theo phạm vi của người gọi.
func (h *Handler) ListPool(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := requirePoolCapability(actor, domain.CapabilityPoolClaim); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	client, err := h.poolClient()
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	conTro, err := docConTroKho(r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	trang, err := client.ListKho(r.Context(), callerPool(actor), conTro, poolMuSoTrang)
	if err != nil {
		writeError(w, h.logger, r, loiPool(err))
		return
	}

	items := make([]MucKhoDTO, 0, len(trang.Muc))
	for _, muc := range trang.Muc {
		items = append(items, MucKhoDTO{
			PoolItemID:    muc.GetPoolItemId(),
			PhoneMasked:   muc.GetPhoneMasked(),
			AliasName:     muc.GetAliasName(),
			SourceCode:    muc.GetSourceCode(),
			Status:        muc.GetStatus(),
			ReturnedCount: muc.GetReturnedCount(),
			EnteredPoolAt: muc.GetEnteredPoolAt(),
		})
	}

	writeJSON(w, http.StatusOK, TrangKhoDTO{
		Items:      items,
		NextCursor: maHoaConTroKho(trang.ConTroTiep),
	})
}

// GetPoolQuota xử lý GET /api/v1/pool/quota. Trả trạng thái hạn mức nhận số.
func (h *Handler) GetPoolQuota(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := requirePoolCapability(actor, domain.CapabilityPoolClaim); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	client, err := h.poolClient()
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	trang_thai, err := client.HanMuc(r.Context(), callerPool(actor))
	if err != nil {
		writeError(w, h.logger, r, loiPool(err))
		return
	}

	writeJSON(w, http.StatusOK, HanMucKhoDTO{
		Used:                    trang_thai.GetUsed(),
		Limit:                   trang_thai.GetLimit(),
		CooldownRemainingSecond: trang_thai.GetCooldownRemainingSeconds(),
		MaxActiveLeadsCap:       trang_thai.GetMaxActiveLeadsCap(),
		ActiveLeads:             trang_thai.GetActiveLeads(),
	})
}

// ClaimPool xử lý POST /api/v1/pool/claim.
//
// Chỉ khi việc nhận thành công thì phản hồi mới có SĐT thật.
func (h *Handler) ClaimPool(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := requirePoolCapability(actor, domain.CapabilityPoolClaim); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	client, err := h.poolClient()
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	var body struct {
		PoolItemID string `json:"pool_item_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	body.PoolItemID = strings.TrimSpace(body.PoolItemID)
	if body.PoolItemID == "" {
		writeError(w, h.logger, r, invalidInput("thiếu pool_item_id"))
		return
	}

	lead, err := client.NhanKho(r.Context(), callerPool(actor), body.PoolItemID)
	if err != nil {
		writeError(w, h.logger, r, loiPool(err))
		return
	}

	writeJSON(w, http.StatusOK, LeadDaNhanDTO{
		LeadID:    lead.GetLeadId(),
		Phone:     lead.GetPhone(),
		AliasName: lead.GetAliasName(),
		Status:    lead.GetStatus(),
	})
}

// ReturnPool xử lý POST /api/v1/pool/return. Trả lead đã nhận về kho số.
func (h *Handler) ReturnPool(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := requirePoolCapability(actor, domain.CapabilityPoolReturn); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	client, err := h.poolClient()
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	var body struct {
		LeadID string `json:"lead_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	body.LeadID = strings.TrimSpace(body.LeadID)
	if err := domain.ValidateID(body.LeadID); err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	thanhCong, lyDo, err := client.TraKho(r.Context(), callerPool(actor), body.LeadID, "", 0)
	if err != nil {
		writeError(w, h.logger, r, loiPool(err))
		return
	}
	if !thanhCong {
		writeJSON(w, http.StatusConflict, map[string]any{
			"success": false,
			"reason":  lyDo,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// docConTroKho đọc con trỏ phân trang của kho số từ tham số truy vấn.
//
// Con trỏ được mã hoá thành chuỗi để frontend không phải hiểu cấu trúc
// / của keyset pagination (ba trường: điểm ưu tiên, thời điểm vào kho, mã).
func docConTroKho(raw string) (*poolv1.ConTroKho, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	conTro, err := giaiMaConTroKho(raw)
	if err != nil {
		return nil, err
	}
	return conTro, nil
}

// loiPool đổi lỗi gRPC của động cơ kho số sang lỗi nghiệp vụ để HTTP trả đúng mã.
//
// Động cơ kho số trả `PERMISSION_DENIED` khi người gọi chưa được cấp phạm vi
// kho, `RESOURCE_EXHAUSTED` khi hết hạn mức, `ABORTED` khi có người khác giữ
// lead, `NOT_FOUND` khi lead không còn trong kho.
func loiPool(err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	switch st.Code() {
	case codes.PermissionDenied:
		return domain.ErrForbidden
	case codes.ResourceExhausted:
		return domain.ErrConflict
	case codes.Aborted:
		return domain.ErrConflict
	case codes.NotFound:
		return domain.ErrNotFound
	case codes.InvalidArgument:
		return domain.ErrInvalidInput
	case codes.Unauthenticated:
		return ErrSessionInvalid
	default:
		return err
	}
}

// maHoaConTroKho mã hoá con trỏ phân trang thành chuỗi để đưa vào URL.
func maHoaConTroKho(conTro *poolv1.ConTroKho) string {
	if conTro == nil {
		return ""
	}
	return strconv.FormatInt(int64(conTro.GetPoolPriorityRank()), 10) + "|" +
		conTro.GetEnteredPoolAt() + "|" + conTro.GetId()
}

// giaiMaConTroKho giải mã chuỗi con trỏ phân trang.
func giaiMaConTroKho(raw string) (*poolv1.ConTroKho, error) {
	parts := strings.SplitN(raw, "|", 3)
	if len(parts) != 3 {
		return nil, invalidInput("con trỏ phân trang không hợp lệ")
	}
	uuTien, err := strconv.ParseInt(parts[0], 10, 32)
	if err != nil {
		return nil, invalidInput("con trỏ phân trang không hợp lệ")
	}
	return &poolv1.ConTroKho{
		PoolPriorityRank: int32(uuTien),
		EnteredPoolAt:    parts[1],
		Id:               parts[2],
	}, nil
}
