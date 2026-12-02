// Package pool là cầu nối HTTP → gRPC tới động cơ kho số Rust (`apex-pool-rs`).
//
// Vì sao cần cầu nối này:
//   - Động cơ kho số là Rust, nói gRPC theo hợp đồng `proto/apex/pool/v1/pool.proto`.
//     Nó là nơi duy nhất giữ luật zero-leakage (danh sách kho không bao giờ có SĐT thô)
//     và luật nhận nguyên tử (hạn mức + khoá phân tán trong một lệnh Lua).
//   - Service Lead là Go, nói HTTP. Không có service nào nói HTTP cho kho số.
//
// Vì vậy service Lead làm cầu nối: nhận HTTP của Gateway, dựng metadata người gọi,
// gọi xuống Rust bằng gRPC, rồi trả kết quả về. Việc kiểm tra quyền vẫn nằm ở Rust
// (đọc `pool_access_scopes` và điều kiện phạm vi nằm trong câu SQL), nên cầu nối này
// không mở thêm bề mặt tấn công: không có metadata người gọi thì Rust từ chối.
package pool

import (
	"context"
	"errors"
	"fmt"
	"time"

	poolv1 "github.com/apexfintech/crm/gen/apex/pool/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

// Caller là người gọi đã được xác thực, dùng để dựng metadata gRPC.
type Caller struct {
	UserID    string
	TreeID    int64
	OrgNodeID int64
	OrgPath   string
	Level     int32
}

// Client là cầu nối tới động cơ kho số.
type Client struct {
	conn *grpc.ClientConn
	cli  poolv1.PoolServiceClient
}

// New mở kết nối gRPC tới động cơ kho số.
//
// Địa chỉ rỗng thì trả lỗi, vì để cầu nối im lặng thì màn hình kho số sẽ báo
// "chưa có API" trong khi thực ra là cấu hình sai.
func New(addr string, timeout time.Duration) (*Client, error) {
	if addr == "" {
		return nil, errors.New("thiếu địa chỉ động cơ kho số")
	}
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("mở kết nối động cơ kho số: %w", err)
	}
	return &Client{conn: conn, cli: poolv1.NewPoolServiceClient(conn)}, nil
}

// Close đóng kết nối gRPC.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// metadataNguoiGoi dựng metadata gRPC mà Rust đọc để biết ai đang gọi.
//
// Tên metadata phải khớp với `nguoi_goi` trong `crates/apex-pool-rs/src/grpc.rs`.
// Rust từ chối request khi thiếu bất kỳ metadata nào, nên không có giá trị mặc định
// "an toàn": thiếu thì phải là lỗi.
func metadataNguoiGoi(ctx context.Context, c Caller) context.Context {
	md := metadata.New(map[string]string{
		"x-apex-user-id":     c.UserID,
		"x-apex-tree-id":     fmt.Sprintf("%d", c.TreeID),
		"x-apex-org-node-id": fmt.Sprintf("%d", c.OrgNodeID),
		"x-apex-org-path":    c.OrgPath,
		"x-apex-level":       fmt.Sprintf("%d", c.Level),
	})
	return metadata.NewOutgoingContext(ctx, md)
}

// MucKho là một mục trong kho số, đúng như DTO của hợp đồng.
type MucKho = poolv1.TongQuanKhoSo

// TrangKho là một trang kho số cùng con trỏ trang tiếp theo.
type TrangKho struct {
	Muc        []*MucKho
	ConTroTiep *poolv1.ConTroKho
}

// LeadDaNhan là lead đã nhận thành công, kèm SĐT đã giải mã.
type LeadDaNhan = poolv1.ClaimPoolLeadResponse

// ListKho đọc một trang kho số.
func (c *Client) ListKho(ctx context.Context, caller Caller, conTro *poolv1.ConTroKho, soMuc int32) (*TrangKho, error) {
	resp, err := c.cli.ListPoolLeads(
		metadataNguoiGoi(ctx, caller),
		&poolv1.ListPoolLeadsRequest{ConTro: conTro, SoMuc: soMuc},
	)
	if err != nil {
		return nil, fmt.Errorf("đọc kho số: %w", err)
	}
	trang := resp.GetTrang()
	if trang == nil {
		return &TrangKho{Muc: []*MucKho{}}, nil
	}
	return &TrangKho{Muc: trang.GetMuc(), ConTroTiep: trang.GetConTroTiep()}, nil
}

// NhanKho nhận một lead khỏi kho số.
func (c *Client) NhanKho(ctx context.Context, caller Caller, poolItemID string) (*LeadDaNhan, error) {
	resp, err := c.cli.ClaimPoolLead(
		metadataNguoiGoi(ctx, caller),
		&poolv1.ClaimPoolLeadRequest{PoolItemId: poolItemID},
	)
	if err != nil {
		return nil, fmt.Errorf("nhận số: %w", err)
	}
	return resp, nil
}

// TraKho trả một lead đã nhận về kho số.
func (c *Client) TraKho(ctx context.Context, caller Caller, leadID, poolOrgPath string, uuTien int32) (bool, string, error) {
	resp, err := c.cli.ReturnPoolLead(
		metadataNguoiGoi(ctx, caller),
		&poolv1.ReturnPoolLeadRequest{
			LeadId:           leadID,
			PoolOrgPath:      poolOrgPath,
			PoolPriorityRank: uuTien,
		},
	)
	if err != nil {
		return false, "", fmt.Errorf("trả số về kho: %w", err)
	}
	return resp.GetThanhCong(), resp.GetLyDo(), nil
}

// HanMuc là trạng thái hạn mức nhận số của người gọi.
type HanMuc = poolv1.GetPoolQuotaResponse

// HanMuc đọc trạng thái hạn mức nhận số hiện tại.
//
// Lời gọi này chỉ đọc, không tăng bộ đếm lượt nhận, nên frontend gọi được mỗi
// lần mở màn hình kho số mà không ảnh hưởng lượt nhận của người dùng.
func (c *Client) HanMuc(ctx context.Context, caller Caller) (*HanMuc, error) {
	resp, err := c.cli.GetPoolQuota(
		metadataNguoiGoi(ctx, caller),
		&poolv1.GetPoolQuotaRequest{},
	)
	if err != nil {
		return nil, fmt.Errorf("đọc hạn mức kho số: %w", err)
	}
	return resp, nil
}
