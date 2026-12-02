// Package kafka cung cấp consumer Kafka cho Trung tâm Thông báo.
//
// Trước đây phần gom tin (digest aggregator) chạy bằng crate Rust
// `apex-notify-rs`. Theo quyết định kiến trúc mới, Phân hệ 7 gộp về 100% Go:
// một service nhỏ chỉ chạy cronjob gom tin mỗi 60 giây thì không đáng để duy
// trì hai hệ sinh thái song song (nhân đôi chi phí CI/CD và độ phức tạp build).
//
// Consumer nghe các topic sự kiện nguồn, phân giải chính sách 3 tầng rồi
// giao tức thời hoặc ghi vào bảng đệm cho bộ gom tin xử lý sau.
package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

// retryDelay là thời gian chờ trước khi thử lại khi Kafka báo lỗi tạm thời.
//
// Đủ ngắn để consumer hồi phục nhanh sau khi broker ổn định lại, đủ dài để
// không quay vòng dày đặc khi broker vẫn đang lỗi.
const retryDelay = 3 * time.Second

// Topic của các sự kiện nguồn mà Trung tâm Thông báo lắng nghe.
const (
	// TopicLeadLifecycle chứa sự kiện lead được tạo và lead được chia.
	TopicLeadLifecycle = "crm.leads.lifecycle"
	// TopicSLATriggers chứa sự kiện cảnh báo SLA.
	TopicSLATriggers = "crm.sla.triggers"
	// TopicPoolEvents chứa sự kiện kho số.
	TopicPoolEvents = "crm.pool.events"
	// TopicIAMEvents chứa sự kiện nhân sự từ IAM.
	//
	// Hiện dùng cho yêu cầu đặt mật khẩu: sau khi hồ sơ được phê duyệt,
	// nhân sự nhận thông báo có nút bấm dẫn tới trang đặt mật khẩu.
	TopicIAMEvents = "crm.iam.password_setup_required"
)

// ConsumerGroup là nhóm consumer của Trung tâm Thông báo.
const ConsumerGroup = "apex-notify"

// Loại sự kiện nguồn mà Trung tâm Thông báo quan tâm.
const (
	// EventDistributed là sự kiện data đã được giao cho người nhận cuối cùng.
	//
	// Thông báo đi kèm là "bạn vừa được giao data mới" (`LEAD_ASSIGNED_TO_ME`),
	// người nhận là quản lý trực tiếp của nút đích.
	EventDistributed = "crm.leads.distributed"
	// EventLeadCreated là sự kiện data mới tới hàng đợi.
	EventLeadCreated = "crm.leads.lead_created"
	// EventHoldEnqueued là sự kiện data được giữ trong hộp thư chờ chia tay.
	//
	// Sự kiện này phát ra khi một cấp trong cây KHÔNG bật tự động chia, nên
	// data dừng lại ở cấp đó. Người nhận thông báo là quản lý của cấp đang
	// giữ data, để họ vào hộp thư chia tay tiếp (`yeucau.md` §8.3 loại 4A).
	EventHoldEnqueued = "crm.leads.hold_enqueued"
	// EventCascadeStep là sự kiện hệ thống tự động đẩy data xuống một cấp.
	//
	// Người nhận là quản lý của nhánh vừa được đẩy data xuống, để họ biết
	// data trong nhánh mình đã tăng (`yeucau.md` §8.3 loại 4B).
	EventCascadeStep = "crm.leads.cascade_step"
	// EventNotifyOwner là cảnh báo SLA tới chủ sở hữu.
	EventNotifyOwner = "crm.sla.notify_owner"
	// EventNotifyManager là cảnh báo SLA tới quản lý.
	EventNotifyManager = "crm.sla.notify_manager"
	// EventLeadReclaimed là sự kiện data bị thu hồi về kho.
	EventLeadReclaimed = "crm.sla.lead_reclaimed"
	// EventPasswordSetupRequired là sự kiện nhân sự cần đặt mật khẩu.
	//
	// Yêu cầu người dùng: "sau khi đăng ký được phê duyệt thành công thì tự
	// động có thông báo đặt mật khẩu mới bấm vào ra trang đặt mật khẩu".
	EventPasswordSetupRequired = "crm.iam.password_setup_required"
)

// Mã sự kiện thông báo tương ứng với sự kiện nguồn.
const (
	// EventCodeManualDataArrived là mã cho data mới chờ chia thủ công.
	EventCodeManualDataArrived = "MANUAL_DATA_ARRIVED"
	// EventCodeAutoDataDistributed là mã cho data được chia tự động.
	EventCodeAutoDataDistributed = "AUTO_DATA_DISTRIBUTED"
	// EventCodeLeadAssignedToMe là mã cho data vừa được giao cho người nhận.
	EventCodeLeadAssignedToMe = "LEAD_ASSIGNED_TO_ME"
	// EventCodeSLAComplianceAlert là mã cho cảnh báo SLA.
	EventCodeSLAComplianceAlert = "SLA_COMPLIANCE_ALERT"
	// EventCodeLeadReclaimedToPool là mã cho data bị thu hồi về kho.
	EventCodeLeadReclaimedToPool = "LEAD_RECLAIMED_TO_POOL"
	// EventCodePasswordSetupRequired là mã cho yêu cầu đặt mật khẩu.
	EventCodePasswordSetupRequired = "PASSWORD_SETUP_REQUIRED"
)

// ErrNoEvent là lỗi khi sự kiện không thuộc loại Trung tâm Thông báo quan tâm.
//
// Đây KHÔNG phải lỗi: sự kiện của service khác trên cùng topic chỉ được bỏ qua.
var ErrNoEvent = errors.New("sự kiện không thuộc Trung tâm Thông báo")

// envelope là phong bì sự kiện chuẩn của hệ thống.
type envelope struct {
	EventType string          `json:"event_type"`
	Payload   payloadEnvelope `json:"payload"`
}

// payloadEnvelope là phần payload của phong bì sự kiện.
type payloadEnvelope struct {
	LeadID              string `json:"lead_id"`
	TreeID              int64  `json:"tree_id"`
	OwnerUserID         string `json:"owner_user_id"`
	OwnerOrgPath        string `json:"owner_org_path"`
	RecipientUserID     string `json:"recipient_user_id"`
	RecipientOrgPath    string `json:"recipient_org_path"`
	HolderOrgPath       string `json:"holder_org_path"`
	HolderOrgNodeID     int64  `json:"holder_org_node_id"`
	TargetOrgPath       string `json:"target_org_path"`
	TargetOrgNodeID     int64  `json:"target_org_node_id"`
	SourceCode          string `json:"source_code"`
	Status              string `json:"status"`
	LeadCount           int64  `json:"lead_count"`
	StatusVersion       int32  `json:"status_version"`
	PoolOrgPath         string `json:"pool_org_path"`
	PreviousOwnerUserID string `json:"previous_owner_user_id"`
	// UserID là mã hồ sơ nhân sự (sự kiện IAM).
	UserID string `json:"user_id"`
	// FullName là họ tên nhân sự (sự kiện IAM).
	FullName string `json:"full_name"`
	// Email là email nhân sự (sự kiện IAM).
	Email string `json:"email"`
	// ActionURL là đường dẫn hành động do nguồn sự kiện chỉ định.
	//
	// Trường này cho phép sự kiện IAM trỏ thẳng tới trang đặt mật khẩu kèm
	// token, thay vì phải suy luận đường dẫn từ mã sự kiện.
	ActionURL string `json:"action_url"`
	// OrgPath là đường dẫn tổ chức của người nhận.
	//
	// Sự kiện của IAM dùng tên trường `org_path`, còn sự kiện của Lead dùng
	// `owner_org_path`. Cả hai được đọc ở đây và dùng làm nhánh tổ chức khi
	// phân giải chính sách tầng 2.
	OrgPath string `json:"org_path"`
}

// SourceEvent là một sự kiện nguồn đã quy được thành thông báo.
type SourceEvent struct {
	// EventType là loại sự kiện gốc.
	EventType string
	// EventCode là mã sự kiện thông báo tương ứng.
	EventCode string
	// RecipientUserID là người nhận thông báo.
	RecipientUserID string
	// OrgPath là đường dẫn tổ chức của người nhận, dùng để phân giải chính sách tầng 2.
	OrgPath string
	// TreeID là cây tổ chức của người nhận, dùng để phân giải chính sách tầng cây.
	//
	// Giá trị 0 nghĩa là không xác định được cây: tầng cấu hình theo cây không
	// áp dụng, và chính sách phân giải y hệt trước khi có tầng cây.
	TreeID int64
	// Data là dữ liệu chi tiết để dựng nội dung thông báo.
	Data map[string]any
	// ActionURL là đường dẫn hành động do nguồn sự kiện chỉ định.
	//
	// Rỗng thì dùng đường dẫn mặc định theo mã sự kiện
	// (`domain.ActionURLForEvent`).
	ActionURL string
}

// Decode chuyển byte thô từ Kafka thành sự kiện nguồn.
//
// Trả `ErrNoEvent` khi sự kiện không thuộc loại Trung tâm Thông báo quan tâm.
// Trả lỗi khác khi JSON hỏng.
func Decode(raw []byte) (*SourceEvent, error) {
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("giải mã phong bì sự kiện: %w", err)
	}
	p := env.Payload

	var eventCode, recipient, orgPath string
	switch env.EventType {
	case EventDistributed:
		// Data đã tới người nhận cuối cùng. Người nhận thông báo là chính người
		// đó, và mã sự kiện là "bạn vừa được giao data" để họ gọi ngay trong
		// "5 phút vàng" (`yeucau.md` §8.3 loại 4C).
		recipient = p.RecipientUserID
		if recipient == "" {
			recipient = p.OwnerUserID
		}
		eventCode = EventCodeLeadAssignedToMe
		orgPath = p.RecipientOrgPath
		if orgPath == "" {
			orgPath = p.OwnerOrgPath
		}
	case EventHoldEnqueued:
		// Data dừng ở cấp không bật tự động chia. Người nhận là quản lý của
		// cấp đang giữ data, để họ vào hộp thư chia tay (`yeucau.md` §8.3 loại 4A).
		recipient = p.RecipientUserID
		eventCode = EventCodeManualDataArrived
		orgPath = p.HolderOrgPath
		if orgPath == "" {
			orgPath = p.RecipientOrgPath
		}
	case EventCascadeStep:
		// Hệ thống vừa tự động đẩy data xuống cấp dưới. Người nhận là quản lý
		// của nhánh vừa được đẩy data xuống (`yeucau.md` §8.3 loại 4B).
		recipient = p.RecipientUserID
		eventCode = EventCodeAutoDataDistributed
		orgPath = p.RecipientOrgPath
		if orgPath == "" {
			orgPath = p.OwnerOrgPath
		}
	case EventLeadCreated:
		// Sự kiện data mới không có người nhận cụ thể: người nhận là quản lý của
		// nút chứa data. Chế độ giao cho sự kiện này thuộc về cấp quản lý và
		// được phân giải theo chính sách 3 tầng của chính người đó.
		recipient = p.OwnerUserID
		eventCode = EventCodeManualDataArrived
		orgPath = p.OwnerOrgPath
	case EventNotifyOwner, EventNotifyManager:
		recipient = p.RecipientUserID
		eventCode = EventCodeSLAComplianceAlert
		orgPath = p.OwnerOrgPath
	case EventLeadReclaimed:
		// Người nhận là chủ sở hữu cũ, vì doanh nghiệp thu hồi data của người đó.
		recipient = p.PreviousOwnerUserID
		eventCode = EventCodeLeadReclaimedToPool
		orgPath = p.OwnerOrgPath
	case EventPasswordSetupRequired:
		// Người nhận là chính nhân sự vừa được phê duyệt: họ cần đặt mật
		// khẩu để đăng nhập được bằng email + mật khẩu.
		recipient = p.UserID
		eventCode = EventCodePasswordSetupRequired
		orgPath = p.OrgPath
	default:
		return nil, ErrNoEvent
	}

	if strings.TrimSpace(recipient) == "" {
		// Sự kiện không có người nhận thì không có ai để gửi. Bỏ qua, không phải lỗi.
		return nil, ErrNoEvent
	}
	if strings.TrimSpace(orgPath) == "" {
		// Không có nhánh tổ chức thì tầng cấp trên không áp dụng. Tầng cây vẫn
		// áp dụng vì cây đến từ `tree_id` của sự kiện.
		orgPath = p.OwnerOrgPath
	}

	data := map[string]any{"lead_id": p.LeadID, "tree_id": p.TreeID}
	if p.SourceCode != "" {
		data["source_name"] = p.SourceCode
	}
	if p.Status != "" {
		data["status"] = p.Status
	}
	if p.LeadCount != 0 {
		data["lead_count"] = p.LeadCount
	}
	if p.StatusVersion != 0 {
		data["status_version"] = p.StatusVersion
	}
	if p.PoolOrgPath != "" {
		data["pool_org_path"] = p.PoolOrgPath
	}
	if p.FullName != "" {
		data["full_name"] = p.FullName
	}
	// Nhánh tổ chức mà data vừa được đẩy xuống. Dùng cho thông báo kiểu
	// "đã tự động chia data xuống N nhánh".
	if p.TargetOrgPath != "" {
		data["target_org_path"] = p.TargetOrgPath
	}
	if p.HolderOrgPath != "" {
		data["holder_org_path"] = p.HolderOrgPath
	}

	return &SourceEvent{
		EventType:       env.EventType,
		EventCode:       eventCode,
		RecipientUserID: recipient,
		OrgPath:         orgPath,
		TreeID:          p.TreeID,
		Data:            data,
		ActionURL:       p.ActionURL,
	}, nil
}

// Consumer đọc sự kiện từ Kafka và chuyển cho hàm xử lý.
type Consumer struct {
	client *kgo.Client
	// Handler xử lý một sự kiện nguồn. Trả lỗi thì sự kiện được ghi log và bỏ qua.
	Handler func(ctx context.Context, ev *SourceEvent) error
	// Logger ghi lại sự kiện lỗi.
	Logger Logger
}

// Logger là giao diện ghi log tối giản, để package này không phụ thuộc slog.
type Logger interface {
	ErrorContext(ctx context.Context, msg string, args ...any)
	InfoContext(ctx context.Context, msg string, args ...any)
}

// NewConsumer tạo consumer tham gia nhóm `apex-notify` trên ba topic nguồn.
func NewConsumer(brokers string, handler func(ctx context.Context, ev *SourceEvent) error, logger Logger) (*Consumer, error) {
	seeds := splitBrokers(brokers)
	if len(seeds) == 0 {
		return nil, errors.New("thiếu danh sách broker Kafka")
	}
	if handler == nil {
		return nil, errors.New("thiếu hàm xử lý sự kiện")
	}
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(seeds...),
		kgo.ConsumerGroup(ConsumerGroup),
		kgo.ConsumeTopics(TopicLeadLifecycle, TopicSLATriggers, TopicPoolEvents, TopicIAMEvents),
		kgo.DisableAutoCommit(),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		return nil, fmt.Errorf("tạo client Kafka: %w", err)
	}
	return &Consumer{client: cl, Handler: handler, Logger: logger}, nil
}

// Close đóng consumer.
func (c *Consumer) Close() {
	c.client.Close()
}

// Ping kiểm tra kết nối tới broker.
func (c *Consumer) Ping(ctx context.Context) error {
	if err := c.client.Ping(ctx); err != nil {
		return fmt.Errorf("ping Kafka: %w", err)
	}
	return nil
}

// Run đọc và xử lý sự kiện liên tục cho tới khi ctx bị hủy.
//
// Offset được commit sau khi xử lý xong, nên sự kiện không bị mất khi tiến
// trình khởi động lại. Sự kiện không đọc được chỉ được ghi log rồi bỏ qua: nhật ký
// thông báo không được phép làm hỏng cả nhóm consumer.
//
// Lỗi tạm thời KHÔNG được làm chết consumer.
//
// Ví dụ điển hình: broker Kafka khởi động lại thì trả về `NOT_COORDINATOR`
// (mã 16, `Retriable: true`) khi consumer đang tham gia nhóm. Nếu coi lỗi đó
// là chết được thì consumer nằm im cho tới khi tiến trình được khởi động lại,
// và mọi sự kiện phát sinh trong lúc đó nằm im trong topic chờ được đọc.
// Hệ quả: thông báo không được tạo, badge không tăng, người dùng không thấy
// gì cả mà không có lỗi nào hiện ra ngoài.
//
// Vì vậy: lỗi retriable thì ghi log rồi chờ một chút rồi thử lại; lỗi không
// retriable thì mới trả về để tiến trình khởi động lại toàn bộ.
func (c *Consumer) Run(ctx context.Context) error {
	for {
		fetches := c.client.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err := fetches.Err(); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if laiLoiTamThoi(err) {
				// Lỗi tạm thời: chờ broker ổn định rồi thử lại. Consumer
				// phải sống sót qua lúc broker restart.
				c.logError(ctx, "lỗi Kafka tạm thời, thử lại",
					"error", err, "cho_ms", retryDelay.Milliseconds())
				if !sleepCtx(ctx, retryDelay) {
					return nil
				}
				continue
			}
			return fmt.Errorf("đọc sự kiện Kafka: %w", err)
		}
		fetches.EachRecord(func(r *kgo.Record) {
			ev, err := Decode(r.Value)
			if err != nil {
				if !errors.Is(err, ErrNoEvent) {
					// Bản ghi hỏng: bỏ qua, không dừng consumer.
					c.logError(ctx, "bỏ qua sự kiện không đọc được", "topic", r.Topic, "error", err)
				}
				return
			}
			if err := c.Handler(ctx, ev); err != nil {
				// Lỗi xử lý không được chặn consumer.
				c.logError(ctx, "xử lý sự kiện thông báo lỗi",
					"event_code", ev.EventCode, "recipient", ev.RecipientUserID, "error", err)
			}
		})
		if err := c.client.CommitUncommittedOffsets(ctx); err != nil && ctx.Err() == nil {
			if laiLoiTamThoi(err) {
				// Commit lỗi tạm thời cũng không được chết consumer. Offset
				// chưa commit sẽ được đọc lại, mà đọc lại thì an toàn hơn là
				// mất sự kiện.
				c.logError(ctx, "commit offset Kafka lỗi tạm thời, thử lại",
					"error", err, "cho_ms", retryDelay.Milliseconds())
				if !sleepCtx(ctx, retryDelay) {
					return nil
				}
				continue
			}
			return fmt.Errorf("commit offset Kafka: %w", err)
		}
	}
}

// sleepCtx chờ trong khoảng thời gian đã cho, hoặc tới khi ctx bị hủy.
//
// Trả về false nếu ctx bị hủy trong lúc chờ.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// laiLoiTamThoi cho biết lỗi Kafka có phải lỗi tạm thời hay không.
//
// Lỗi tạm thời là lỗi mà client chỉ cần thử lại, không phải lỗi cấu hình sai.
// Ranh giới này quan trọng: nếu coi mọi lỗi là tạm thời thì consumer quay vòng
// vô hạn với một lỗi không tự hết được. Nếu coi mọi lỗi là chết được thì
// consumer dừng hẳn mỗi lần broker khởi động lại.
//
// `kerr.IsRetriable` chỉ đánh dấu các lỗi mà broker yêu cầu client thử lại
// ngay. Ba mã `ILLEGAL_GENERATION` (22), `UNKNOWN_MEMBER_ID` (25) và
// `REBALANCE_IN_PROGRESS` (27) không nằm trong danh sách đó, nhưng chúng đều
// có nghĩa là "thành viên không còn thuộc thế hệ hiện tại của nhóm" — cần vào
// lại nhóm. Ở đây client đã trả lỗi ra ngoài, nên phải tự xử lý.
func laiLoiTamThoi(err error) bool {
	if kerr.IsRetriable(err) {
		return true
	}
	// Lỗi khiến client không vào được nhóm consumer (`ErrGroupSession`).
	//
	// Lỗi này xảy ra khi broker chậm phản hồi JoinGroup, kết nối bị đóng giữa
	// lúc thương lượng, hoặc thành viên bị đuổi khỏi nhóm. Tất cả đều là tình
	// trạng tạm thời: client phải vào lại nhóm chứ không được chết.
	//
	// Quan trọng: `ErrGroupSession` bọc lỗi gốc bên trong, mà lỗi gốc có thể là
	// `i/o timeout` — mạng timeout KHÔNG được `kerr.IsRetriable` đánh dấu.
	// Nếu không xử lý riêng ở đây thì một lần broker chậm là consumer của
	// Trung tâm Thông báo chết vĩnh viễn: không còn ai đọc sự kiện, không có
	// thông báo nào được tạo, mà trên giao diện không hiện bất kỳ lỗi nào.
	var groupSession *kgo.ErrGroupSession
	if errors.As(err, &groupSession) {
		return true
	}
	// Lỗi khiến client không vào được nhóm consumer cũng xuất hiện ở dạng
	// thuộc nhóm "rebalance" khi broker trả lỗi cấp nhóm.
	var kerrErr *kerr.Error
	if errors.As(err, &kerrErr) {
		switch kerrErr.Code {
		case 22, 25, 27:
			// ILLEGAL_GENERATION, UNKNOWN_MEMBER_ID, REBALANCE_IN_PROGRESS.
			return true
		}
	}
	// Timeout mạng: broker không phản hồi trong thời hạn.
	//
	// `kerr.IsRetriable` chỉ xét mã lỗi của protocol Kafka, không xét lỗi
	// socket. Timeout socket là tình trạng tạm thời điển hình khi broker
	// đang bận (đọc lại nhiều `__consumer_offsets` shard cùng lúc).
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	// Broker đóng kết nối ngay khi vừa mở, trước cả bước thương lượng API
	// version. Đây là tình huống điển hình khi broker Kafka vừa khởi động lại.
	//
	// `franz-go` mặc định KHÔNG thử lại lỗi này (vì nó thường do cấu hình
	// TLS/SASL sai, mà thử lại cũng vô ích). Nhưng trong hệ thống này broker
	// dùng PLAINTEXT và không có SASL, nên nguyên nhân duy nhất là broker
	// vừa restart. Vì vậy phải tự thử lại.
	var firstRead *kgo.ErrFirstReadEOF
	if errors.As(err, &firstRead) {
		return true
	}
	// Kết nối bị đóng giữa chừng: `net.ErrClosed`, `io.EOF`,
	// `io.ErrUnexpectedEOF`. Cũng là hệ quả của broker restart.
	if errors.Is(err, net.ErrClosed) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	return false
}

// logError ghi log lỗi nếu logger có sẵn.
func (c *Consumer) logError(ctx context.Context, msg string, args ...any) {
	if c.Logger != nil {
		c.Logger.ErrorContext(ctx, msg, args...)
	}
}
