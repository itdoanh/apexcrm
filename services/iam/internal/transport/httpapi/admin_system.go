package httpapi

import (
	"net/http"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// Tổng quan hệ thống cho System Admin.
//
// Đây là phần "quản lý mọi thứ" của System Admin, tách hoàn toàn khỏi cổng
// quản trị nghiệp vụ (`/admin/*` với tài khoản CEO/HR):
//
//   - `GET /api/v1/admin/overview` — số đo toàn hệ thống.
//   - `GET /api/v1/admin/trees` — danh sách công ty (cây tổ chức) và CEO gốc.
//   - `POST /api/v1/admin/trees` — tạo công ty mới kèm tài khoản Tổng Giám
//     Đốc (`yeucau.md` §2.1: "Tạo nhiều tài khoản Tổng Giám đốc (CEO) tương
//     ứng với các chi nhánh độc lập, khối kinh doanh tự chủ hoặc công ty
//     thành viên").
//   - `POST /api/v1/admin/admins` — tạo tài khoản System Admin mới.
//
// Mọi route ở đây đều đi qua `requireAdminAuth`, nên chỉ token có issuer
// `apex-admin-system` gọi được.

// TreeOverviewDTO là tổng quan một công ty trả về cho client.
type TreeOverviewDTO struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	// IsBootstrapMode cho biết cây còn ở chế độ khởi tạo.
	//
	// Chế độ khởi tạo cho phép CEO tự tạo và tự duyệt tài khoản cấp dưới khi
	// nhánh còn trống (`yeucau.md` §2.4.B "Quy tắc Giai đoạn Khởi tạo Cây").
	IsBootstrapMode bool `json:"is_bootstrap_mode"`
	// Headcount là số nhân sự đang hoạt động.
	Headcount int `json:"headcount"`
	// NodeCount là số nút tổ chức.
	NodeCount int `json:"node_count"`
	// RootUser là hồ sơ Tổng Giám Đốc của công ty.
	RootUser TreeRootUserDTO `json:"root_user"`
}

// TreeRootUserDTO là hồ sơ tài khoản Tổng Giám Đốc trả về cho client.
type TreeRootUserDTO struct {
	ID           string `json:"id"`
	FullName     string `json:"full_name"`
	Email        string `json:"email"`
	EmployeeCode string `json:"employee_code,omitempty"`
	Status       string `json:"status"`
	Department   string `json:"department,omitempty"`
	Level        int    `json:"level"`
	LevelCode    string `json:"level_code,omitempty"`
	// ActivatedAt là thời điểm hồ sơ được kích hoạt.
	ActivatedAt string `json:"activated_at,omitempty"`
}

func toTreeOverviewDTO(o domain.TreeOverview) TreeOverviewDTO {
	dto := TreeOverviewDTO{
		ID:              o.ID,
		Code:            o.Code,
		Name:            o.Name,
		IsBootstrapMode: o.IsBootstrapMode,
		Headcount:       o.Headcount,
		NodeCount:       o.NodeCount,
		RootUser: TreeRootUserDTO{
			ID:           o.RootUser.ID,
			FullName:     o.RootUser.FullName,
			Email:        o.RootUser.Email,
			EmployeeCode: o.RootUser.EmployeeCode,
			Status:       string(o.RootUser.Status),
			Department:   o.RootUser.Department,
			Level:        o.RootUser.Level,
			LevelCode:    o.RootUser.LevelCode,
		},
	}
	if !o.RootUser.ActivatedAt.IsZero() {
		dto.RootUser.ActivatedAt = o.RootUser.ActivatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return dto
}

// AdminOverviewDTO là số đo toàn hệ thống trả về cho client.
type AdminOverviewDTO struct {
	// TreeCount là số công ty (cây tổ chức) đang vận hành.
	TreeCount int `json:"tree_count"`
	// CEOActiveCount là số Tổng Giám Đốc đang hoạt động.
	CEOActiveCount int `json:"ceo_active_count"`
	// PersonnelCount là số nhân sự đang hoạt động.
	PersonnelCount int `json:"personnel_count"`
	// PersonnelInactiveCount là số nhân sự đã nghỉ việc.
	PersonnelInactiveCount int `json:"personnel_inactive_count"`
	// AdminCount là số tài khoản System Admin.
	AdminCount int `json:"admin_count"`
	// AdminActiveCount là số tài khoản System Admin còn hoạt động.
	AdminActiveCount int `json:"admin_active_count"`
	// AdminPendingTOTP là số tài khoản System Admin chưa xác nhận 2FA.
	AdminPendingTOTP int `json:"admin_pending_totp"`
}

// AdminOverview xử lý GET /api/v1/admin/overview.
//
// Trả về số đo toàn hệ thống cho bảng điều khiển System Admin.
func (h *Handler) AdminOverview(w http.ResponseWriter, r *http.Request) {
	counts, err := h.svc.SystemOverviewCounts(r.Context())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, AdminOverviewDTO{
		TreeCount:              counts.TreeCount,
		CEOActiveCount:         counts.CEOActiveCount,
		PersonnelCount:         counts.PersonnelCount,
		PersonnelInactiveCount: counts.PersonnelInactiveCount,
		AdminCount:             counts.AdminCount,
		AdminActiveCount:       counts.AdminActiveCount,
		AdminPendingTOTP:       counts.AdminPendingTOTP,
	})
}

// AdminListTrees xử lý GET /api/v1/admin/trees.
//
// Danh sách công ty (cây tổ chức) kèm Tổng Giám Đốc gốc và số nhân sự.
func (h *Handler) AdminListTrees(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListTreeOverviews(r.Context())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]TreeOverviewDTO, 0, len(list))
	for _, o := range list {
		out = append(out, toTreeOverviewDTO(o))
	}
	writeJSON(w, http.StatusOK, map[string]any{"trees": out})
}

// adminCreateTreeRequest là dữ liệu tạo công ty mới kèm Tổng Giám Đốc.
type adminCreateTreeRequest struct {
	// Code là mã cây, duy nhất trong toàn hệ thống.
	Code string `json:"code"`
	// Name là tên công ty / khối kinh doanh.
	Name string `json:"name"`
	// CEO là hồ sơ tài khoản Tổng Giám Đốc.
	CEO adminCreateRootRequest `json:"ceo"`
}

// adminCreateRootRequest là hồ sơ tài khoản gốc của cây.
type adminCreateRootRequest struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	// Password là mật khẩu khởi tạo (tối thiểu 12 ký tự).
	//
	// Rỗng nghĩa là CEO sẽ đặt mật khẩu qua link trong thông báo được hệ
	// thống gửi khi hồ sơ được kích hoạt.
	Password string `json:"password"`
}

// AdminCreateTree xử lý POST /api/v1/admin/trees.
//
// Tạo công ty mới: một cây tổ chức, một nút gốc `t1` và tài khoản Tổng
// Giám Đốc ở cấp 1 (`L1`), bộ phận `EXECUTIVE`.
//
// Tài khoản CEO được kích hoạt ngay và cây bắt đầu ở chế độ khởi tạo, đúng
// quy tắc "Giai đoạn Khởi tạo Cây" (`yeucau.md` §2.4.B).
func (h *Handler) AdminCreateTree(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	var req adminCreateTreeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if code == "" || strings.TrimSpace(req.Name) == "" {
		writeError(w, h.logger, r, invalidInput("thiếu mã hoặc tên công ty"))
		return
	}
	if strings.TrimSpace(req.CEO.Email) == "" || strings.TrimSpace(req.CEO.FullName) == "" {
		writeError(w, h.logger, r, invalidInput("thiếu email hoặc họ tên của Tổng Giám Đốc"))
		return
	}

	tree, root, err := h.svc.ProvisionTree(r.Context(), service.ProvisionTreeInput{
		Code: code,
		Name: strings.TrimSpace(req.Name),
		Root: service.RootUser{
			Email:    strings.TrimSpace(req.CEO.Email),
			FullName: strings.TrimSpace(req.CEO.FullName),
		},
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	// Đặt mật khẩu khởi tạo cho CEO nếu người quản trị có nhập.
	//
	// Không có mật khẩu thì CEO đăng nhập bằng Google, hoặc đặt mật khẩu qua
	// link trong thông báo mà hệ thống gửi lúc kích hoạt hồ sơ.
	canLoginWithPassword := false
	if pwd := req.CEO.Password; pwd != "" {
		if err := h.svc.SetRootUserPassword(r.Context(), root.ID, pwd); err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		canLoginWithPassword = true
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"tree": map[string]any{
			"id":                tree.ID,
			"code":              tree.Code,
			"name":              tree.Name,
			"is_bootstrap_mode": tree.IsBootstrapMode,
		},
		"root_user": map[string]any{
			"id":            root.ID,
			"full_name":     root.FullName,
			"email":         root.Email,
			"employee_code": root.EmployeeCode,
			"level":         root.Level,
			"level_code":    root.LevelCode,
			"department":    root.DepartmentFunction,
			"status":        string(root.Status),
		},
		// Cờ này cho client biết CEO có thể đăng nhập bằng mật khẩu ngay
		// hay phải đặt mật khẩu qua link trong thông báo.
		"password_set": canLoginWithPassword,
	})
}

// adminCreateAdminRequest là dữ liệu tạo tài khoản System Admin mới.
type adminCreateAdminRequest struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	// Password là mật khẩu khởi tạo (tối thiểu 12 ký tự).
	//
	// Tài khoản quản trị bắt buộc dùng 2FA: lần đăng nhập đầu tiên sẽ sinh
	// bí mật TOTP và trả về để người dùng quét mã QR.
	Password string `json:"password"`
}

// AdminCreateAdmin xử lý POST /api/v1/admin/admins.
//
// Tạo tài khoản System Admin mới. Tài khoản nằm ngoài cây tổ chức, không có
// `tree_id`, không ôm dữ liệu khách hàng, không nhận hoa hồng
// (`yeucau.md` §2.1).
func (h *Handler) AdminCreateAdmin(w http.ResponseWriter, r *http.Request) {
	actor, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	var req adminCreateAdminRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.FullName) == "" {
		writeError(w, h.logger, r, invalidInput("thiếu email hoặc họ tên"))
		return
	}
	if req.Password == "" {
		writeError(w, h.logger, r, invalidInput("thiếu mật khẩu khởi tạo"))
		return
	}

	created, err := h.svc.AdminCreate(r.Context(), service.AdminCreateInput{
		Email:    strings.TrimSpace(req.Email),
		FullName: strings.TrimSpace(req.FullName),
		Password: req.Password,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	// Ghi nhật ký: ai đã tạo tài khoản quản trị này.
	//
	// `yeucau.md` §2.4: "Mọi hoạt động, sự kiện của mọi tài khoản phải được log
	// hết lại không bỏ sót phần nào".
	if err := h.svc.RecordAdminAction(r.Context(), actor.ID, "ADMIN_ACCOUNT_CREATED", created.ID, map[string]any{
		"email":     created.Email,
		"full_name": created.FullName,
		"actor":     actor.Email,
	}); err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"admin": toAdminDTO(created)})
}
