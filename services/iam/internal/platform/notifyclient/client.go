// Package notifyclient là cầu nối HTTP từ IAM tới service Thông báo.
//
// Vì sao cần cầu nối này:
//
//   - System Admin nằm **ngoài cây tổ chức** (`yeucau.md` §2.1): token quản
//     trị không mang `tree_id`, và không có bản sao quyền nghiệp vụ trên Valkey.
//   - Gateway định tuyến `/api/v1/admin/*` về IAM, nên token quản trị **không
//     bao giờ** đi vào route nghiệp vụ của Thông báo. Đây là ranh giới cổng đã
//     chốt ở phiên 37 và được giữ nguyên.
//
// Vì vậy IAM gọi thẳng vào service Thông báo qua mạng nội bộ, xác thực bằng
// credential dùng chung (`X-Internal-Token`). Endpoint đích **không** được
// expose qua Gateway hay Nginx.
//
// Ranh giới sở hữu dữ liệu: IAM không đọc bảng của service Thông báo. Mọi
// thao tác đi qua endpoint nội bộ do chính service Thông báo kiểm soát.
package notifyclient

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

const (
	// internalTokenHeader là header mang credential nội bộ.
	internalTokenHeader = "X-Internal-Token"
	// maxResponseBytes giới hạn kích thước phản hồi đọc vào bộ nhớ.
	maxResponseBytes = 4 << 20
	// defaultTimeout là thời gian chờ mặc định cho một lời gọi.
	defaultTimeout = 10 * time.Second
)

// Client là cầu nối HTTP tới service Thông báo.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// New tạo cầu nối tới service Thông báo.
//
// `timeout` bằng 0 nghĩa là dùng giá trị mặc định.
func New(baseURL, token string, timeout time.Duration) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("thiếu địa chỉ service Thông báo")
	}
	if _, err := url.Parse(base); err != nil {
		return nil, fmt.Errorf("địa chỉ service Thông báo không hợp lệ: %w", err)
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return &Client{
		baseURL: base,
		token:   strings.TrimSpace(token),
		http:    &http.Client{Timeout: timeout},
	}, nil
}

// TreePolicy là một dòng chính sách thông báo cấp cây trả về từ service Thông báo.
type TreePolicy struct {
	ID         int64  `json:"id"`
	TreeID     int64  `json:"tree_id"`
	EventCode  string `json:"event_code"`
	DefinedBy  string `json:"defined_by_admin_id"`
	IsEnabled  bool   `json:"is_enabled"`
	Delivery   string `json:"delivery_mode"`
	LockSub    bool   `json:"lock_subordinate_override"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// TreePolicyInput là dữ liệu đặt chính sách thông báo cấp cây.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị". Khi sửa, chỉ
// trường khác nil mới được áp dụng.
type TreePolicyInput struct {
	EventCode       *string
	IsEnabled       *bool
	DeliveryMode    *string
	Channels        map[string]any
	LockSubordinate *bool
}

// ListTreePolicies đọc chính sách thông báo của một cây.
//
// `eventCode` rỗng nghĩa là đọc mọi mã sự kiện.
func (c *Client) ListTreePolicies(ctx context.Context, treeID int64, eventCode string) ([]TreePolicy, error) {
	if treeID <= 0 {
		return nil, fmt.Errorf("mã cây không hợp lệ")
	}
	q := url.Values{}
	if eventCode != "" {
		q.Set("event_code", eventCode)
	}
	var out struct {
		Policies []TreePolicy `json:"policies"`
	}
	path := fmt.Sprintf("/internal/v1/admin/trees/%d/notification-policies?%s", treeID, q.Encode())
	if err := c.send(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Policies, nil
}

// SetTreePolicy đặt chính sách thông báo cho một cây.
//
// `adminID` là tài khoản System Admin đang thao tác: service Thông báo ghi lại
// giá trị này để biết ai đã cấu hình.
func (c *Client) SetTreePolicy(ctx context.Context, treeID int64, adminID string, in TreePolicyInput) (TreePolicy, error) {
	if treeID <= 0 {
		return TreePolicy{}, fmt.Errorf("mã cây không hợp lệ")
	}
	body := map[string]any{}
	if in.EventCode != nil {
		body["event_code"] = *in.EventCode
	}
	if in.IsEnabled != nil {
		body["is_enabled"] = *in.IsEnabled
	}
	if in.DeliveryMode != nil {
		body["delivery_mode"] = *in.DeliveryMode
	}
	if in.Channels != nil {
		body["channels"] = in.Channels
	}
	if in.LockSubordinate != nil {
		body["lock_subordinate_override"] = *in.LockSubordinate
	}
	var out TreePolicy
	path := fmt.Sprintf("/internal/v1/admin/trees/%d/notification-policies/%s", treeID, adminID)
	if err := c.send(ctx, http.MethodPut, path, body, &out); err != nil {
		return TreePolicy{}, err
	}
	return out, nil
}

// DeleteTreePolicy xoá một chính sách thông báo cấp cây.
func (c *Client) DeleteTreePolicy(ctx context.Context, treeID int64, id int64) error {
	if treeID <= 0 {
		return fmt.Errorf("mã cây không hợp lệ")
	}
	if id <= 0 {
		return fmt.Errorf("mã chính sách không hợp lệ")
	}
	path := fmt.Sprintf("/internal/v1/admin/trees/%d/notification-policies/%d", treeID, id)
	return c.send(ctx, http.MethodDelete, path, nil, nil)
}

// send gửi một yêu cầu kèm credential nội bộ và giải mã phản hồi JSON.
//
// `body` nil nghĩa là không có body. Mã trạng thái lỗi được chuyển thành lỗi
// với nội dung phản hồi để tầng trên hiển thị được lý do cụ thể.
func (c *Client) send(ctx context.Context, method, path string, body any, dst any) error {
	if c.token == "" {
		return fmt.Errorf("chưa cấu hình credential nội bộ cho service Thông báo")
	}
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("mã hoá body gửi service Thông báo: %w", err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("tạo yêu cầu tới service Thông báo: %w", err)
	}
	req.Header.Set(internalTokenHeader, c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("gọi service Thông báo: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("đọc phản hồi từ service Thông báo: %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated &&
		resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("service Thông báo trả mã %d: %s",
			resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if dst == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("giải mã phản hồi từ service Thông báo: %w", err)
	}
	return nil
}

// TreeIDOf là tiện ích đọc mã cây từ chuỗi, dùng khi ghép đường dẫn.
//
// Hàm này giữ cho lời gọi ghép đường dẫn không phải tự kiểm tra thủ công.
func TreeIDOf(treeID int64) string {
	return strconv.FormatInt(treeID, 10)
}
