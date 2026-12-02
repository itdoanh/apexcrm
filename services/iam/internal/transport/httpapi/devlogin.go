package httpapi

import (
	"net/http"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/devauth"
)

type devLoginRequest struct {
	Email string `json:"email"`
}

type devAcceptInviteRequest struct {
	Email       string `json:"email"`
	InviteToken string `json:"invite_token"`
}

// DevLogin dang nhup phat trien bang email, khong can Google ID token.
//
// Endpoint nay chi co hieu luc khi `IAM_DEV_LOGIN_ENABLED=true`. Khi that,
// moi trang 404 nhu endpoint khong ton tai.
//
// Luong xu ly van di qua day use case that: ho so phai ton tai, phai o
// trang thai ACTIVE, va access token phat ra cung loai HS256 voi issuer
// `apex-iam` nhu moi duong dang nhup Google. Gateway khong phan biet duoc.
func (h *Handler) DevLogin(w http.ResponseWriter, r *http.Request) {
	if !h.devLoginEnabled() {
		writeError(w, h.logger, r, domain.ErrNotFound)
		return
	}
	var req devLoginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	profile, err := devauth.ProfileFor(req.Email)
	if err != nil {
		writeError(w, h.logger, r, invalidInput("%s", err.Error()))
		return
	}
	user, err := h.svc.LoginWithGoogle(r.Context(), profile)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	h.respondLogin(w, r, user)
}

// devLoginEnabled cho biet endpoint dang nhup phat trien co duoc mo hay khong.
func (h *Handler) devLoginEnabled() bool {
	return h.devLogin
}

// DevAcceptInvite dang ky nhan su moi bang link moi, khong can Google ID token.
//
// Endpoint nay chi co hieu luc khi `IAM_DEV_LOGIN_ENABLED=true`. Khi that,
// moi trang 404 nhu endpoint khong ton tai.
//
// Ly do co endpoint nay: luong dang ky that bat buoc Google ID token, ma moi
// truong phat trien khong co Google OAuth client that. Khong co duong nay thì
// khong kiem chung duoc vong doi "duyet ho so -> thong bao dat mat khau" tren
// may dev.
//
// Luong xu ly van di qua day use case that: `SignupWithInvite` kiem tra link
// moi, trang thai cay to chuc, va tao ho so o trang thai cho duyet. Hieu luc cua
// link moi khong thay doi gi so voi luong Google.
func (h *Handler) DevAcceptInvite(w http.ResponseWriter, r *http.Request) {
	if !h.devLoginEnabled() {
		writeError(w, h.logger, r, domain.ErrNotFound)
		return
	}
	var req devAcceptInviteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, invalidInput("%s", err.Error()))
		return
	}
	if req.InviteToken == "" {
		writeError(w, h.logger, r, invalidInput("thieu ma link moi"))
		return
	}
	profile, err := devauth.ProfileFor(req.Email)
	if err != nil {
		writeError(w, h.logger, r, invalidInput("%s", err.Error()))
		return
	}
	user, err := h.svc.SignupWithInvite(r.Context(), profile, req.InviteToken)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":    toUserDTO(user),
		"message": "Da ghi nhan dang ky, ho so dang cho duyet bo phan.",
	})
}
