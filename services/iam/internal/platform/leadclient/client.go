// Package leadclient là cầu nối HTTP giữa IAM và service Lead.
//
// Yêu cầu của PO (phiên 38): System Admin phải "xem được cả lead/data khách
// hàng và báo cáo hoa hồng" của mọi cây.
//
// Vì sao cần cầu nối này:
//   - System Admin nằm **ngoài cây tổ chức** (`yeucau.md` §2.1): token quản
//     trị không mang `tree_id`, và không có bản sao quyền nghiệp vụ trên Valkey.
//   - Gateway định tuyến `/api/v1/admin/*` về IAM, nên token quản trị **không
//     bao giờ** đi vào route nghiệp vụ của Lead. Đây là ranh giới cổng đã
//     chốt ở phiên 37 và được giữ nguyên.
//   - Vì vậy: IAM đóng vai trò bộ điều phối, gọi thẳng vào service Lead qua
//     mạng nội bộ, xác thực bằng credential dùng chung.
//
// Ranh giới sở hữu dữ liệu: IAM **không** đọc bảng của Lead. Mọi truy vấn
// dữ liệu lead đều do service Lead thực hiện trên cơ sở dữ liệu của nó, và
// IAM chỉ chuyển tiếp kết quả.
package leadclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// internalTokenHeader là header mang credential nội bộ giữa IAM và service Lead.
const internalTokenHeader = "X-Internal-Token"

// maxResponseBytes giới hạn dung lượng phản hồi đọc được.
//
// Danh sách lead là dữ liệu lớn nhất mà tầng quản trị đọc. Giới hạn 8 MB đủ
// cho một trang và chặn trường hợp service trả về nội dung bất thường.
const maxResponseBytes = 8 << 20

// Client là cầu nối HTTP tới service Lead.
type Client struct {
	baseURL string
	// token là credential nội bộ dùng chung với service Lead.
	token string
	http  *http.Client
}

// New tạo cầu nối tới service Lead.
//
// baseURL là gốc địa chỉ của service Lead, ví dụ `http://127.0.0.1:8082`.
// Token rỗng nghĩa là cầu nối không dùng được: mọi lời gọi sẽ trả lỗi.
func New(baseURL, token string, timeout time.Duration) (*Client, error) {
	baseURL = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if baseURL == "" {
		return nil, fmt.Errorf("thiếu địa chỉ service Lead")
	}
	if _, err := url.Parse(baseURL); err != nil {
		return nil, fmt.Errorf("địa chỉ service Lead không hợp lệ: %w", err)
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{
		baseURL: baseURL,
		token:   strings.TrimSpace(token),
		http:    &http.Client{Timeout: timeout},
	}, nil
}

// Lead là một dòng lead trả về từ service Lead.
//
// Cột SĐT thô không có trong cấu trúc này: service Lead chỉ trả SĐT đã che.
type Lead struct {
	ID                  string `json:"id"`
	TreeID              int64  `json:"tree_id"`
	PhoneMasked         string `json:"phone_masked"`
	AliasName           string `json:"alias_name"`
	SourceCode          string `json:"source_code"`
	SourceID            *int64 `json:"source_id"`
	Status              string `json:"status"`
	OwnerUserID         string `json:"owner_user_id"`
	OwnerOrgPath        string `json:"owner_org_path"`
	IsInPool            bool   `json:"is_in_pool"`
	PoolOrgPath         string `json:"pool_org_path"`
	IsConvertedCustomer bool   `json:"is_converted_customer"`
	IsOrphanHold        bool   `json:"is_orphan_hold"`
	OrphanHoldUserID    string `json:"orphan_hold_user_id"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
}

// Commission là một dòng sổ cái hoa hồng trả về từ service Lead.
type Commission struct {
	ID          string `json:"id"`
	TreeID      int64  `json:"tree_id"`
	UserID      string `json:"user_id"`
	Stream      string `json:"stream"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
	Formula     string `json:"formula"`
	Status      string `json:"status"`
	Period      string `json:"period"`
	OccurredAt  string `json:"occurred_at"`
	CreatedAt   string `json:"created_at"`
}

// Funnel là số liệu phễu chuyển đổi của một cây.
type Funnel struct {
	TreeID        int64  `json:"tree_id"`
	TotalLeads    int    `json:"total_leads"`
	ReachedOut    int    `json:"reached_out"`
	Learned       int    `json:"learned"`
	Deposited     int    `json:"deposited"`
	Converted     int    `json:"converted"`
	OpenedAccount int    `json:"opened_account"`
	Traded        int    `json:"traded"`
	TotalSpend    string `json:"total_spend"`
	TotalRevenue  string `json:"total_revenue"`
}

// LeadPage là một trang lead kèm con trỏ trang sau.
type LeadPage struct {
	Leads      []Lead `json:"leads"`
	NextCursor string `json:"next_cursor"`
}

// ListLeads đọc một trang lead của một cây.
//
// `status` rỗng nghĩa là tất cả trạng thái. `sourceID` bằng 0 nghĩa là tất cả
// nguồn. `cursor` rỗng nghĩa là trang đầu.
func (c *Client) ListLeads(ctx context.Context, treeID int64, status string, sourceID int64, cursor string, limit int) (LeadPage, error) {
	if treeID <= 0 {
		return LeadPage{}, fmt.Errorf("mã cây không hợp lệ")
	}
	q := url.Values{}
	if status != "" {
		q.Set("status", status)
	}
	if sourceID > 0 {
		q.Set("source_id", strconv.FormatInt(sourceID, 10))
	}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	var out LeadPage
	if err := c.get(ctx, fmt.Sprintf("/internal/v1/admin/trees/%d/leads?%s", treeID, q.Encode()), &out); err != nil {
		return LeadPage{}, err
	}
	return out, nil
}

// CountLeads đếm số lead của một cây theo bộ lọc trạng thái và nguồn.
func (c *Client) CountLeads(ctx context.Context, treeID int64, status string, sourceID int64) (int, error) {
	if treeID <= 0 {
		return 0, fmt.Errorf("mã cây không hợp lệ")
	}
	q := url.Values{}
	if status != "" {
		q.Set("status", status)
	}
	if sourceID > 0 {
		q.Set("source_id", strconv.FormatInt(sourceID, 10))
	}
	var out struct {
		Count int `json:"count"`
	}
	if err := c.get(ctx, fmt.Sprintf("/internal/v1/admin/trees/%d/leads/count?%s", treeID, q.Encode()), &out); err != nil {
		return 0, err
	}
	return out.Count, nil
}

// ListCommissions đọc sổ cái hoa hồng của một cây.
func (c *Client) ListCommissions(ctx context.Context, treeID int64, userID, stream, period string) ([]Commission, error) {
	if treeID <= 0 {
		return nil, fmt.Errorf("mã cây không hợp lệ")
	}
	q := url.Values{}
	if userID != "" {
		q.Set("user_id", userID)
	}
	if stream != "" {
		q.Set("stream", stream)
	}
	if period != "" {
		q.Set("period", period)
	}
	var out struct {
		Commissions []Commission `json:"commissions"`
	}
	if err := c.get(ctx, fmt.Sprintf("/internal/v1/admin/trees/%d/commissions?%s", treeID, q.Encode()), &out); err != nil {
		return nil, err
	}
	return out.Commissions, nil
}

// Funnel tính số liệu phễu chuyển đổi của một cây.
func (c *Client) Funnel(ctx context.Context, treeID int64, sourceID int64, from, to string) (Funnel, error) {
	if treeID <= 0 {
		return Funnel{}, fmt.Errorf("mã cây không hợp lệ")
	}
	q := url.Values{}
	if sourceID > 0 {
		q.Set("source_id", strconv.FormatInt(sourceID, 10))
	}
	if from != "" {
		q.Set("from", from)
	}
	if to != "" {
		q.Set("to", to)
	}
	var out Funnel
	if err := c.get(ctx, fmt.Sprintf("/internal/v1/admin/trees/%d/funnel?%s", treeID, q.Encode()), &out); err != nil {
		return Funnel{}, err
	}
	return out, nil
}

// Status là một trạng thái trả về từ service Lead.
type Status struct {
	ID                 int64  `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	Group              string `json:"group"`
	DisplayOrder       int    `json:"display_order"`
	DisplayColor       string `json:"display_color"`
	IsConversionStatus bool   `json:"is_conversion_status"`
	IsCounterStatus    bool   `json:"is_counter_status"`
	MaxCounter         *int   `json:"max_counter"`
	MinIntervalMinutes int    `json:"min_interval_minutes"`
	IsActive           bool   `json:"is_active"`
	CounterStep        int    `json:"counter_step"`
	CounterLabel       string `json:"counter_label"`
}

// SlaRule là một luật SLA trả về từ service Lead.
type SlaRule struct {
	ID                int64  `json:"id"`
	StatusCode        string `json:"status_code"`
	CounterStep       *int   `json:"counter_step"`
	DurationMinutes   int    `json:"duration_minutes"`
	BusinessHoursOnly bool   `json:"business_hours_only"`
	Timezone          string `json:"timezone"`
	ActionType        string `json:"action_type"`
	ReturnPoolScope   string `json:"return_pool_scope"`
	HiddenScoreDelta  *int   `json:"hidden_score_delta"`
	Priority          int    `json:"priority"`
	IsActive          bool   `json:"is_active"`
}

// ListStatuses đọc danh mục trạng thái của một cây.
func (c *Client) ListStatuses(ctx context.Context, treeID int64, includeInactive bool) ([]Status, error) {
	if treeID <= 0 {
		return nil, fmt.Errorf("mã cây không hợp lệ")
	}
	q := url.Values{}
	if includeInactive {
		q.Set("include_inactive", "1")
	}
	var out struct {
		Statuses []Status `json:"statuses"`
	}
	if err := c.get(ctx, fmt.Sprintf("/internal/v1/admin/trees/%d/statuses?%s", treeID, q.Encode()), &out); err != nil {
		return nil, err
	}
	return out.Statuses, nil
}

// CreateStatus tạo trạng thái mới trong danh mục của một cây.
func (c *Client) CreateStatus(ctx context.Context, treeID int64, ceoUserID string, body any) (Status, error) {
	if treeID <= 0 {
		return Status{}, fmt.Errorf("mã cây không hợp lệ")
	}
	var out Status
	if err := c.post(ctx, fmt.Sprintf("/internal/v1/admin/trees/%d/statuses/%s", treeID, ceoUserID), body, &out); err != nil {
		return Status{}, err
	}
	return out, nil
}

// UpdateStatus sửa một trạng thái trong danh mục của một cây.
func (c *Client) UpdateStatus(ctx context.Context, treeID int64, ceoUserID, code string, body any) (Status, error) {
	if treeID <= 0 {
		return Status{}, fmt.Errorf("mã cây không hợp lệ")
	}
	var out Status
	path := fmt.Sprintf("/internal/v1/admin/trees/%d/statuses/%s/%s", treeID, code, ceoUserID)
	if err := c.send(ctx, http.MethodPatch, path, body, &out); err != nil {
		return Status{}, err
	}
	return out, nil
}

// ListSlaRules đọc danh sách luật SLA của một cây.
func (c *Client) ListSlaRules(ctx context.Context, treeID int64, statusCode string, includeInactive bool) ([]SlaRule, error) {
	if treeID <= 0 {
		return nil, fmt.Errorf("mã cây không hợp lệ")
	}
	q := url.Values{}
	if statusCode != "" {
		q.Set("status_code", statusCode)
	}
	if includeInactive {
		q.Set("include_inactive", "1")
	}
	var out struct {
		SlaRules []SlaRule `json:"sla_rules"`
	}
	if err := c.get(ctx, fmt.Sprintf("/internal/v1/admin/trees/%d/sla-rules?%s", treeID, q.Encode()), &out); err != nil {
		return nil, err
	}
	return out.SlaRules, nil
}

// CreateSlaRule tạo luật SLA mới trong một cây.
func (c *Client) CreateSlaRule(ctx context.Context, treeID int64, ceoUserID string, body any) (SlaRule, error) {
	if treeID <= 0 {
		return SlaRule{}, fmt.Errorf("mã cây không hợp lệ")
	}
	var out SlaRule
	path := fmt.Sprintf("/internal/v1/admin/trees/%d/sla-rules/%s", treeID, ceoUserID)
	if err := c.post(ctx, path, body, &out); err != nil {
		return SlaRule{}, err
	}
	return out, nil
}

// UpdateSlaRule sửa một luật SLA trong một cây.
func (c *Client) UpdateSlaRule(ctx context.Context, treeID int64, ceoUserID string, id int64, body any) (SlaRule, error) {
	if treeID <= 0 {
		return SlaRule{}, fmt.Errorf("mã cây không hợp lệ")
	}
	var out SlaRule
	path := fmt.Sprintf("/internal/v1/admin/trees/%d/sla-rules/%d/%s", treeID, id, ceoUserID)
	if err := c.send(ctx, http.MethodPatch, path, body, &out); err != nil {
		return SlaRule{}, err
	}
	return out, nil
}

// get gửi một yêu cầu GET kèm credential nội bộ và giải mã phản hồi JSON.
func (c *Client) get(ctx context.Context, path string, dst any) error {
	return c.send(ctx, http.MethodGet, path, nil, dst)
}

// post gửi một yêu cầu POST kèm credential nội bộ và giải mã phản hồi JSON.
func (c *Client) post(ctx context.Context, path string, body any, dst any) error {
	return c.send(ctx, http.MethodPost, path, body, dst)
}

// send gửi một yêu cầu kèm credential nội bộ và giải mã phản hồi JSON.
//
// `body` nil nghĩa là không có body. Mã trạng thái lỗi được chuyển thành lỗi
// với nội dung phản hồi để tầng trên hiển thị được lý do cụ thể.
func (c *Client) send(ctx context.Context, method, path string, body any, dst any) error {
	if c.token == "" {
		return fmt.Errorf("chưa cấu hình credential nội bộ cho service Lead")
	}
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("mã hoá body gửi service Lead: %w", err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("tạo yêu cầu tới service Lead: %w", err)
	}
	req.Header.Set(internalTokenHeader, c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("gọi service Lead: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("đọc phản hồi từ service Lead: %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("service Lead trả mã %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if dst == nil {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("giải mã phản hồi từ service Lead: %w", err)
	}
	return nil
}
