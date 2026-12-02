// Package clickhouse cung cấp client truy vấn ClickHouse qua giao diện HTTP.
//
// Dùng cho Trình khám phá Nhật ký kiểm toán (`docs/07` §7.7 mục 2): Admin
// tra cứu nhật ký đã ghi trong ClickHouse.
//
// Vì sao dùng HTTP thay vì giao thức native: ClickHouse HTTP interface trả
// kết quả dạng JSON, không cần driver native, và tài khoản chỉ-đọc vẫn truy
// vấn được bằng `SELECT`. Giao thức native sẽ cần thư viện riêng và không
// cho truy vấn bằng tham số.
package clickhouse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxResponseBytes giới hạn kích thước phản hồi để một truy vấn rộng không
// làm cạn bộ nhớ của dịch vụ.
const maxResponseBytes = 32 << 20 // 32 MiB

// ErrQueryFailed báo truy vấn ClickHouse thất bại.
var ErrQueryFailed = errors.New("truy vấn ClickHouse thất bại")

// Client là client truy vấn ClickHouse.
type Client struct {
	baseURL  string
	user     string
	password string
	database string
	http     *http.Client
}

// New tạo client. Trả lỗi nếu thiếu cấu hình bắt buộc.
func New(baseURL, user, password, database string) (*Client, error) {
	baseURL = strings.TrimSpace(baseURL)
	user = strings.TrimSpace(user)
	database = strings.TrimSpace(database)
	if baseURL == "" {
		return nil, errors.New("thiếu địa chỉ ClickHouse")
	}
	if user == "" {
		return nil, errors.New("thiếu tài khoản ClickHouse")
	}
	if database == "" {
		return nil, errors.New("thiếu tên database ClickHouse")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("địa chỉ ClickHouse không hợp lệ: %w", err)
	}
	return &Client{
		baseURL:  strings.TrimRight(parsed.String(), "/"),
		user:     user,
		password: password,
		database: database,
		http:     &http.Client{Timeout: 30 * time.Second},
	}, nil
}

// Query chạy một câu lệnh SELECT và trả về từng dòng dạng map.
//
// `params` là các tham số của truy vấn. ClickHouse nhận tham số qua query
// string với tiền tố `param_`, và trong câu lệnh tham chiếu bằng `{ten:Type}`.
// Cách này giữ được tính bất biến "không nội suy giá trị vào SQL".
func (c *Client) Query(ctx context.Context, query string, params map[string]string) ([]map[string]any, error) {
	endpoint, err := url.Parse(c.baseURL + "/")
	if err != nil {
		return nil, fmt.Errorf("dựng URL truy vấn ClickHouse: %w", err)
	}
	form := endpoint.Query()
	form.Set("database", c.database)
	form.Set("query", query)
	for name, value := range params {
		form.Set("param_"+name, value)
	}
	endpoint.RawQuery = form.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("tạo yêu cầu ClickHouse: %w", err)
	}
	req.SetBasicAuth(c.user, c.password)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gọi ClickHouse: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("đọc phản hồi ClickHouse: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: mã %d: %s", ErrQueryFailed, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return parseJSONEachRow(body)
}

// parseJSONEachRow giải mã phản hồi `FORMAT JSONEachRow`.
//
// Mỗi dòng là một JSON object. Dòng rỗng bị bỏ qua vì ClickHouse có thể thêm
// dòng trống cuối phản hồi.
func parseJSONEachRow(body []byte) ([]map[string]any, error) {
	var out []map[string]any
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("giải mã dòng kết quả ClickHouse: %w", err)
		}
		out = append(out, row)
	}
	return out, nil
}
