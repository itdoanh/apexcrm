package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

const (
	maxBodyBytes      = 1 << 20
	maxInviteTTLHours = 90 * 24
	accessTokenSecs   = int(15 * 60)
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isUUID cho biết chuỗi có đúng định dạng UUID. Chặn trước khi truyền xuống PostgreSQL để tránh lỗi ép kiểu.
func isUUID(s string) bool {
	return uuidPattern.MatchString(s)
}

// Handler gom các endpoint HTTP của IAM.
type Handler struct {
	svc      *service.Service
	verifier GoogleVerifier
	tokens   *TokenIssuer
	logger   *slog.Logger
}

// NewHandler tạo Handler. Trả lỗi nếu thiếu phụ thuộc.
func NewHandler(svc *service.Service, verifier GoogleVerifier, tokens *TokenIssuer, logger *slog.Logger) (*Handler, error) {
	if svc == nil || verifier == nil || tokens == nil || logger == nil {
		return nil, errors.New("thiếu phụ thuộc cho lớp HTTP IAM")
	}
	return &Handler{svc: svc, verifier: verifier, tokens: tokens, logger: logger}, nil
}

// UserDTO là hồ sơ trả về cho client. Không chứa google_sub hay thông tin nội bộ khác.
type UserDTO struct {
	ID                 string `json:"id"`
	Email              string `json:"email"`
	FullName           string `json:"full_name"`
	EmployeeCode       string `json:"employee_code,omitempty"`
	TreeID             int64  `json:"tree_id"`
	OrgNodeID          int64  `json:"org_node_id"`
	OrgPath            string `json:"org_path"`
	Level              int    `json:"level"`
	LevelCode          string `json:"level_code"`
	DepartmentFunction string `json:"department_function"`
	Status             string `json:"status"`
}

func toUserDTO(u domain.User) UserDTO {
	return UserDTO{
		ID:                 u.ID,
		Email:              u.Email,
		FullName:           u.FullName,
		EmployeeCode:       u.EmployeeCode,
		TreeID:             u.TreeID,
		OrgNodeID:          u.OrgNodeID,
		OrgPath:            u.OrgPath,
		Level:              u.Level,
		LevelCode:          u.LevelCode,
		DepartmentFunction: u.DepartmentFunction,
		Status:             string(u.Status),
	}
}

// decodeJSON đọc đúng một đối tượng JSON, từ chối trường lạ và body quá lớn.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return invalidInput("thiếu nội dung yêu cầu")
		}
		return invalidInput("nội dung JSON không hợp lệ")
	}
	if dec.More() {
		return invalidInput("nội dung JSON có dữ liệu thừa")
	}
	return nil
}

// pathUUID đọc tham số {id} và kiểm tra định dạng UUID.
func pathUUID(r *http.Request) (string, error) {
	id := r.PathValue("id")
	if !isUUID(id) {
		return "", invalidInput("mã hồ sơ phải là UUID")
	}
	return id, nil
}

type googleLoginRequest struct {
	IDToken string `json:"id_token"`
}

type loginResponse struct {
	AccessToken string  `json:"access_token"`
	TokenType   string  `json:"token_type"`
	ExpiresIn   int     `json:"expires_in"`
	User        UserDTO `json:"user"`
}

// LoginGoogle đăng nhập bằng Google ID token. Chỉ hồ sơ ACTIVE mới nhận access token.
func (h *Handler) LoginGoogle(w http.ResponseWriter, r *http.Request) {
	var req googleLoginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	profile, err := h.verifier.Verify(r.Context(), req.IDToken)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.LoginWithGoogle(r.Context(), profile)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	token, err := h.tokens.Issue(user.ID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   accessTokenSecs,
		User:        toUserDTO(user),
	})
}

type createInviteRequest struct {
	NodeID             int64  `json:"node_id"`
	DepartmentFunction string `json:"department_function"`
	Level              int    `json:"level"`
	TTLHours           int    `json:"ttl_hours"`
	MaxUses            *int   `json:"max_uses"`
}

type inviteResponse struct {
	Token              string    `json:"token"`
	NodeID             int64     `json:"node_id"`
	DepartmentFunction string    `json:"department_function"`
	Level              int       `json:"level"`
	MaxUses            *int      `json:"max_uses"`
	ExpiresAt          time.Time `json:"expires_at"`
}

// CreateInvite tạo link mời cho nút trong nhánh của người gọi. Token chỉ trả một lần.
func (h *Handler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	var req createInviteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if req.TTLHours < 0 || req.TTLHours > maxInviteTTLHours {
		writeError(w, h.logger, r, invalidInput("ttl_hours phải trong khoảng 0 đến %d", maxInviteTTLHours))
		return
	}
	link, err := h.svc.CreateInviteLink(r.Context(), service.InviteInput{
		ActorID:            actor.ID,
		NodeID:             req.NodeID,
		DepartmentFunction: req.DepartmentFunction,
		Level:              req.Level,
		TTL:                time.Duration(req.TTLHours) * time.Hour,
		MaxUses:            req.MaxUses,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, inviteResponse{
		Token:              link.Token,
		NodeID:             link.TargetNodeID,
		DepartmentFunction: link.DepartmentFunction,
		Level:              link.DefaultLevel,
		MaxUses:            link.MaxUses,
		ExpiresAt:          link.ExpiresAt,
	})
}

type acceptInviteRequest struct {
	IDToken     string `json:"id_token"`
	InviteToken string `json:"invite_token"`
}

// AcceptInvite đăng ký bằng Google và link mời. Tài khoản tạo ra ở trạng thái chờ duyệt, chưa có quyền đăng nhập.
func (h *Handler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	var req acceptInviteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if req.InviteToken == "" {
		writeError(w, h.logger, r, invalidInput("thiếu mã link mời"))
		return
	}
	profile, err := h.verifier.Verify(r.Context(), req.IDToken)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.SignupWithInvite(r.Context(), profile, req.InviteToken)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":    toUserDTO(user),
		"message": "Đã ghi nhận đăng ký, hồ sơ đang chờ duyệt bộ phận.",
	})
}

type approveStepRequest struct {
	Level            int  `json:"level"`
	ActivateDirectly bool `json:"activate_directly"`
}

// ApproveStep1 là bước 1: cấp quản lý trong nhánh duyệt hồ sơ và gán cấp bậc.
func (h *Handler) ApproveStep1(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	target, err := pathUUID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req approveStepRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.ApproveDeptStep(r.Context(), service.DeptApprovalInput{
		ActorID:          actor.ID,
		TargetID:         target,
		Level:            req.Level,
		ActivateDirectly: req.ActivateDirectly,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

// Activate là bước 2: HR kích hoạt hồ sơ và cấp mã nhân viên.
func (h *Handler) Activate(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	target, err := pathUUID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.ActivateByHR(r.Context(), actor.ID, target)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

// Deactivate chuyển hồ sơ sang INACTIVE khi nhân viên nghỉ việc.
func (h *Handler) Deactivate(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	target, err := pathUUID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.Deactivate(r.Context(), service.DeactivateInput{ActorID: actor.ID, TargetID: target})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

type reactivateRequest struct {
	Level              int    `json:"level"`
	DepartmentFunction string `json:"department_function"`
	NodeID             int64  `json:"node_id"`
}

// Reactivate tái tuyển dụng hồ sơ INACTIVE, giữ nguyên user_id và mã nhân viên.
func (h *Handler) Reactivate(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	target, err := pathUUID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req reactivateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.Reactivate(r.Context(), service.ReactivateInput{
		ActorID:            actor.ID,
		TargetID:           target,
		Level:              req.Level,
		DepartmentFunction: req.DepartmentFunction,
		NodeID:             req.NodeID,
	})
	if err != nil {
		writeError(w, h.logger, r, fmt.Errorf("tái kích hoạt: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

// Me trả hồ sơ của người đang đăng nhập.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(actor))
}
