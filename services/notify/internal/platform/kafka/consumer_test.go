package kafka

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestGiảiMãSựKiệnDataMới(t *testing.T) {
	raw := []byte(`{"event_type":"crm.leads.lead_created","payload":{"lead_id":"l1","tree_id":7,"owner_user_id":"u1","owner_org_path":"t1.d2","source_code":"FB"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeManualDataArrived {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeManualDataArrived, ev.EventCode)
	}
	if ev.RecipientUserID != "u1" {
		t.Fatalf("mong đợi u1, nhận %s", ev.RecipientUserID)
	}
	if ev.OrgPath != "t1.d2" {
		t.Fatalf("mong đợi t1.d2, nhận %s", ev.OrgPath)
	}
	if ev.Data["source_name"] != "FB" {
		t.Fatalf("mong đợi source_name là FB, nhận %v", ev.Data["source_name"])
	}
}

// TestGiảiMãSựKiệnĐãPhânBố kiểm tra sự kiện giao data cho người nhận cuối.
//
// Sự kiện này sinh ra thông báo "bạn vừa được giao data mới"
// (`LEAD_ASSIGNED_TO_ME` theo `yeucau.md` §8.3 loại 4C), dành cho người nhận
// để họ gọi ngay trong "5 phút vàng".
func TestGiảiMãSựKiệnĐãPhânBố(t *testing.T) {
	raw := []byte(`{"event_type":"crm.leads.distributed","payload":{"lead_id":"l1","tree_id":7,"owner_user_id":"u2","recipient_user_id":"u2","owner_org_path":"t1.d2.b3","recipient_org_path":"t1.d2.b3","lead_count":12}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeLeadAssignedToMe {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeLeadAssignedToMe, ev.EventCode)
	}
	if ev.RecipientUserID != "u2" {
		t.Fatalf("mong đợi u2, nhận %s", ev.RecipientUserID)
	}
	if ev.Data["lead_count"] != int64(12) {
		t.Fatalf("mong đợi lead_count là 12, nhận %v", ev.Data["lead_count"])
	}
}

// TestGiảiMãSựKiệnChờChiaThủCông kiểm tra sự kiện data bị giữ trong hộp thư.
//
// Khi một cấp trong cây KHÔNG bật tự động chia, data dừng lại ở cấp đó và
// người nhận thông báo là quản lý của cấp đang giữ data — không phải người
// tạo lead (`yeucau.md` §8.3 loại 4A).
func TestGiảiMãSựKiệnChờChiaThủCông(t *testing.T) {
	raw := []byte(`{"event_type":"crm.leads.hold_enqueued","payload":{"lead_id":"l1","tree_id":7,"owner_user_id":"u1","holder_org_node_id":42,"holder_org_path":"t1.d2","recipient_user_id":"u5","recipient_org_path":"t1.d2","source_code":"FB"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeManualDataArrived {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeManualDataArrived, ev.EventCode)
	}
	// Người nhận là quản lý của nút giữ hộp thư, không phải người tạo lead.
	if ev.RecipientUserID != "u5" {
		t.Fatalf("mong đợi u5 (quản lý nút giữ hộp thư), nhận %s", ev.RecipientUserID)
	}
	if ev.OrgPath != "t1.d2" {
		t.Fatalf("mong đợi t1.d2, nhận %s", ev.OrgPath)
	}
	if ev.Data["holder_org_path"] != "t1.d2" {
		t.Fatalf("mong đợi holder_org_path là t1.d2, nhận %v", ev.Data["holder_org_path"])
	}
}

// TestGiảiMãSựKiệnChờChiaKhôngCóNgườiNhận bảo vệ việc sự kiện giữ hộp thư
// mà nút giữ chưa có quản lý đang hoạt động được bỏ qua, chứ không phải lỗi.
//
// Không có ai để gửi thì không tạo thông báo. Sự kiện vẫn nằm trong log của
// hộp thư nên cấp quản lý cao hơn vẫn thấy được data đang chờ.
func TestGiảiMãSựKiệnChờChiaKhôngCóNgườiNhận(t *testing.T) {
	raw := []byte(`{"event_type":"crm.leads.hold_enqueued","payload":{"lead_id":"l1","tree_id":7,"owner_user_id":"u1","holder_org_path":"t1.d2"}}`)
	_, err := Decode(raw)
	if !errors.Is(err, ErrNoEvent) {
		t.Fatalf("mong đợi ErrNoEvent, nhận %v", err)
	}
}

// TestGiảiMãSựKiệnĐẩyXuốngCấpDưới kiểm tra sự kiện mỗi bước tự động trong
// dòng chảy nhiều tầng.
//
// Người nhận là quản lý của nhánh vừa được đẩy data xuống, để họ biết data
// trong nhánh mình đã tăng (`yeucau.md` §8.3 loại 4B).
func TestGiảiMãSựKiệnĐẩyXuốngCấpDưới(t *testing.T) {
	raw := []byte(`{"event_type":"crm.leads.cascade_step","payload":{"lead_id":"l1","tree_id":7,"recipient_user_id":"u6","recipient_org_path":"t1.d2","target_org_node_id":42,"target_org_path":"t1.d2.b3","source_code":"FB"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeAutoDataDistributed {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeAutoDataDistributed, ev.EventCode)
	}
	if ev.RecipientUserID != "u6" {
		t.Fatalf("mong đợi u6, nhận %s", ev.RecipientUserID)
	}
	if ev.Data["target_org_path"] != "t1.d2.b3" {
		t.Fatalf("mong đợi target_org_path là t1.d2.b3, nhận %v", ev.Data["target_org_path"])
	}
}

func TestGiảiMãSựKiệnCảnhBáoSLA(t *testing.T) {
	raw := []byte(`{"event_type":"crm.sla.notify_owner","payload":{"lead_id":"l1","recipient_user_id":"u3"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeSLAComplianceAlert {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeSLAComplianceAlert, ev.EventCode)
	}
	if ev.RecipientUserID != "u3" {
		t.Fatalf("mong đợi u3, nhận %s", ev.RecipientUserID)
	}
}

func TestGiảiMãSựKiệnCảnhBáoSLAQuảnLý(t *testing.T) {
	raw := []byte(`{"event_type":"crm.sla.notify_manager","payload":{"lead_id":"l1","recipient_user_id":"u3"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeSLAComplianceAlert {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeSLAComplianceAlert, ev.EventCode)
	}
}

func TestGiảiMãSựKiệnThuHồiKho(t *testing.T) {
	raw := []byte(`{"event_type":"crm.sla.lead_reclaimed","payload":{"lead_id":"l1","previous_owner_user_id":"u4"}}`)
	ev, err := Decode(raw)
	if err != nil {
		t.Fatalf("giải mã được: %v", err)
	}
	if ev.EventCode != EventCodeLeadReclaimedToPool {
		t.Fatalf("mong đợi %s, nhận %s", EventCodeLeadReclaimedToPool, ev.EventCode)
	}
	if ev.RecipientUserID != "u4" {
		t.Fatalf("mong đợi u4, nhận %s", ev.RecipientUserID)
	}
}

func TestBỏQuaSựKiệnKhác(t *testing.T) {
	raw := []byte(`{"event_type":"crm.pool.lead_claimed","payload":{"lead_id":"l1"}}`)
	_, err := Decode(raw)
	if !errors.Is(err, ErrNoEvent) {
		t.Fatalf("mong đợi ErrNoEvent, nhận %v", err)
	}
}

func TestBỏQuaSựKiệnKhôngCóNgườiNhận(t *testing.T) {
	// Sự kiện không có người nhận thì không có ai để gửi, nên bỏ qua chứ không
	// phải lỗi.
	raw := []byte(`{"event_type":"crm.leads.distributed","payload":{"lead_id":"l1"}}`)
	_, err := Decode(raw)
	if !errors.Is(err, ErrNoEvent) {
		t.Fatalf("mong đợi ErrNoEvent, nhận %v", err)
	}
}

func TestSựKiệnCóNgườiNhậnRỗngĐượcBỏQua(t *testing.T) {
	raw := []byte(`{"event_type":"crm.leads.distributed","payload":{"lead_id":"l1","owner_user_id":"  "}}`)
	_, err := Decode(raw)
	if !errors.Is(err, ErrNoEvent) {
		t.Fatalf("mong đợi ErrNoEvent, nhận %v", err)
	}
}

func TestJSONHỏngBịTừChối(t *testing.T) {
	if _, err := Decode([]byte("không phải json")); err == nil {
		t.Fatal("JSON hỏng phải bị từ chối")
	}
}

func TestTáchBrokerĐúng(t *testing.T) {
	got := splitBrokers("127.0.0.1:59092, 127.0.0.1:59093")
	if len(got) != 2 {
		t.Fatalf("mong đợi 2 broker, nhận %d", len(got))
	}
	if got[0] != "127.0.0.1:59092" {
		t.Fatalf("mong đợi 127.0.0.1:59092, nhận %s", got[0])
	}
}

func TestTáchBrokerBỏKhoảngTrắng(t *testing.T) {
	got := splitBrokers("  127.0.0.1:59092  ,,")
	if len(got) != 1 {
		t.Fatalf("mong đợi 1 broker, nhận %d", len(got))
	}
}

// TestLỗiKafkaTạmThờiKhôngChếtConsumer bảo vệ hành vi quan trọng nhất của
// consumer: lỗi tạm thời của broker không được làm consumer dừng hẳn.
//
// Trước khi sửa, `Run` trả về lỗi ngay khi gặp `NOT_COORDINATOR` (mã 16).
// Broker Kafka khởi động lại là chuyện thường xuyên, nên consumer chết và mọi
// sự kiện phát sinh sau đó nằm im trong topic chờ được đọc — không ai biết
// vì không có lỗi nào hiện ra ngoài ngoài log.
func TestLỗiKafkaTạmThờiKhôngChếtConsumer(t *testing.T) {
	// Mã lỗi mà broker trả về khi nó vừa khởi động lại và coordinator đang
	// được bầu hoặc chuyển sang broker khác.
	cacMa := []int16{
		16, // NOT_COORDINATOR
		15, // COORDINATOR_NOT_AVAILABLE
		14, // COORDINATOR_LOAD_IN_PROGRESS
		22, // ILLEGAL_GENERATION
		25, // UNKNOWN_MEMBER_ID
		27, // REBALANCE_IN_PROGRESS
	}
	for _, ma := range cacMa {
		err := kerr.ErrorForCode(ma)
		if err == nil {
			t.Fatalf("mã lỗi %d không được broker nào dùng", ma)
		}
		if !laiLoiTamThoi(err) {
			t.Fatalf("mã lỗi %d phải được coi là lỗi tạm thời", ma)
		}
	}
}

// TestLỗiKhôngPhảiTạmThờiĐượcPhânBiệt bảo vệ ranh giới: không phải lỗi nào
// cũng được coi là tạm thời, nếu không consumer sẽ quay vòng vô hạn với một
// lỗi cấu hình sai mà không bao giờ tự hết.
func TestLỗiKhôngPhảiTạmThờiĐượcPhânBiệt(t *testing.T) {
	// OFFSET_OUT_OF_RANGE (mã 1) là lỗi dữ liệu, không phải lỗi tạm thời:
	// chờ thêm cũng không giải quyết được.
	err := kerr.ErrorForCode(1)
	if err == nil {
		t.Fatal("mã lỗi 1 phải tồn tại")
	}
	if laiLoiTamThoi(err) {
		t.Fatal("OFFSET_OUT_OF_RANGE không được coi là lỗi tạm thời")
	}
}

// TestChờĐượcHủyKhiCtxBịHủy bảo vệ việc consumer thoát gọn khi tiến trình
// được dừng: hàm chờ phải trả về ngay thay vì giữ tiến trình lại thêm vài
// giây.
func TestChờĐượcHủyKhiCtxBịHủy(t *testing.T) {
	ctx, hủy := context.WithCancel(context.Background())
	hủy()
	if sleepCtx(ctx, 30*time.Second) {
		t.Fatal("hàm chờ phải trả về false khi ctx đã bị hủy")
	}
}

// TestLỗiBrokerĐóngKếtNốiĐượcCoiLàTạmThời bảo vệ trường hợp broker Kafka
// vừa khởi động lại: broker đóng kết nối trước cả bước thương lượng API
// version, và `franz-go` mặc định KHÔNG thử lại lỗi đó (vì thường do cấu hình
// TLS/SASL sai). Trong hệ thống này broker dùng PLAINTEXT nên nguyên nhân duy
// nhất là broker restart — phải tự phục hồi.
func TestLỗiBrokerĐóngKếtNốiĐượcCoiLàTạmThời(t *testing.T) {
	// Lỗi mà `franz-go` dựng ra khi broker đóng kết nối ngay sau khi mở.
	loiFirstRead := &kgo.ErrFirstReadEOF{}
	if !laiLoiTamThoi(loiFirstRead) {
		t.Fatal("lỗi broker đóng kết nối phải được coi là lỗi tạm thời")
	}

	// Kết nối bị đóng giữa chừng.
	if !laiLoiTamThoi(io.EOF) {
		t.Fatal("io.EOF phải được coi là lỗi tạm thời")
	}
	if !laiLoiTamThoi(io.ErrUnexpectedEOF) {
		t.Fatal("io.ErrUnexpectedEOF phải được coi là lỗi tạm thời")
	}
	if !laiLoiTamThoi(net.ErrClosed) {
		t.Fatal("net.ErrClosed phải được coi là lỗi tạm thời")
	}
}

// TestKhôngVàoĐượcNhómConsumerĐượcCoiLàTạmThời bảo vệ trường hợp thực tế
// đã xảy ra trong môi trường dev.
//
// Khi broker Kafka đang bận (đọc lại nhiều shard `__consumer_offsets` cùng
// lúc), `JoinGroup` có thể hết thời gian chờ. `franz-go` báo lỗi này qua
// `ErrGroupSession`, bọc lỗi socket timeout bên trong.
//
// Nếu không xử lý riêng, consumer của Trung tâm Thông báo chết vĩnh viễn:
// không còn ai đọc sự kiện, không có thông báo nào được tạo, mà trên giao
// diện không hiện bất kỳ lỗi nào cho người dùng.
func TestKhôngVàoĐượcNhómConsumerĐượcCoiLàTạmThời(t *testing.T) {
	// Lỗi timeout mạng thực sự xảy ra khi JoinGroup hết thời gian chờ.
	loiTimeout := &kgo.ErrGroupSession{Err: os.ErrDeadlineExceeded}
	if !laiLoiTamThoi(loiTimeout) {
		t.Fatal("lỗi không vào được nhóm consumer phải được coi là lỗi tạm thời")
	}

	// Lỗi timeout mạng có kiểu `net.Error` cũng phải được coi là tạm thời.
	if !laiLoiTamThoi(&loiTimeoutMang{}) {
		t.Fatal("lỗi timeout mạng phải được coi là lỗi tạm thời")
	}
}

// loiTimeoutMang là lỗi mô phỏng timeout của tầng mạng.
//
// `net.Error` yêu cầu hai phương thức: `Timeout()` cho biết đây có phải
// timeout không, và `Temporary()` cho biết có thể thử lại được không.
type loiTimeoutMang struct{}

func (e *loiTimeoutMang) Error() string   { return "i/o timeout" }
func (e *loiTimeoutMang) Timeout() bool   { return true }
func (e *loiTimeoutMang) Temporary() bool { return true }
