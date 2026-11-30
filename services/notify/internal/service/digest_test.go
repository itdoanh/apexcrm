package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/apexfintech/crm/services/notify/internal/platform/clock"
	"github.com/apexfintech/crm/services/notify/internal/platform/testdb"
	"github.com/apexfintech/crm/services/notify/internal/repository"
	"github.com/apexfintech/crm/services/notify/internal/service"
)

// ngườiDùng là mã người dùng dùng trong test.
const ngườiDùng = "11111111-1111-4111-8111-111111111111"

// dựngService tạo use case trên database test đã migrate.
func dựngService(t *testing.T) (*service.Service, *repository.Store) {
	t.Helper()
	pool := testdb.New(t)
	store := repository.NewStore(pool)
	svc, err := service.New(store, clock.System{}, nil)
	if err != nil {
		t.Fatalf("khởi tạo use case: %v", err)
	}
	return svc, store
}

// đặtChínhSách ghi một chính sách cá nhân cho người dùng.
func đặtChínhSách(t *testing.T, store *repository.Store, eventCode string, delivery domain.DeliveryMode) {
	đặtChínhSáchCho(t, store, eventCode, ngườiDùng, delivery)
}

// đặtChínhSáchCho ghi một chính sách cá nhân cho một người dùng bất kỳ.
//
// Ràng buộc UNIQUE của bảng chính sách là NULLS NOT DISTINCT, nên một người chỉ
// có một dòng chính sách cho một mã sự kiện. Hàm này dùng ON CONFLICT DO
// UPDATE để đặt lại chính sách trong lúc kiểm thử.
func đặtChínhSáchCho(t *testing.T, store *repository.Store, eventCode, userID string, delivery domain.DeliveryMode) {
	t.Helper()
	ctx := context.Background()
	_, err := store.Pool().Exec(ctx,
		`INSERT INTO notification_policies
		    (scope_type, event_code, defined_by_actor_id, defined_by_level,
		     target_org_path, target_user_id, is_enabled, delivery_mode, channels,
		     lock_subordinate_override, created_at, updated_at)
		 VALUES ('USER_PERSONAL', $1, $3::uuid, 6, NULL, $3::uuid, TRUE, $2,
		         '{"in_app":true,"sound":true,"vibration":true,"web_push":false,"mobile_push":false}'::jsonb,
		         FALSE, NOW(), NOW())
		 ON CONFLICT (scope_type, event_code, defined_by_actor_id, target_org_path, target_user_id)
		 DO UPDATE SET delivery_mode = EXCLUDED.delivery_mode, updated_at = NOW()`,
		eventCode, string(delivery), userID)
	if err != nil {
		t.Fatalf("đặt chính sách: %v", err)
	}
}

// đếmThôngBáo đếm số thông báo của người dùng.
func đếmThôngBáo(t *testing.T, store *repository.Store) int {
	t.Helper()
	var n int
	err := store.Pool().QueryRow(context.Background(),
		`SELECT count(*) FROM user_notifications WHERE recipient_user_id = $1::uuid`,
		ngườiDùng).Scan(&n)
	if err != nil {
		t.Fatalf("đếm thông báo: %v", err)
	}
	return n
}

// đếmSựKiệnChờGom đếm số sự kiện nằm trong bảng đệm.
func đếmSựKiệnChờGom(t *testing.T, store *repository.Store) int {
	t.Helper()
	var n int
	err := store.Pool().QueryRow(context.Background(),
		`SELECT count(*) FROM notification_events
		  WHERE user_id = $1::uuid AND aggregated_into_notification_id IS NULL AND discarded_at IS NULL`,
		ngườiDùng).Scan(&n)
	if err != nil {
		t.Fatalf("đếm sự kiện chờ gom: %v", err)
	}
	return n
}

func TestSựKiệnChếĐộTứcThờiGiaoNgayKhôngVàoBảngĐệm(t *testing.T) {
	svc, store := dựngService(t)
	ctx := context.Background()

	// Mặc định của MANUAL_DATA_ARRIVED là REALTIME, nên không cần đặt chính sách.
	giao, err := svc.HandleSourceEvent(ctx, service.SourceEvent{
		EventType:       "crm.leads.lead_created",
		EventCode:       domain.EventManualDataArrived,
		RecipientUserID: ngườiDùng,
		OrgPath:         "t1.d2",
		Data:            map[string]any{"lead_id": "l1", "source_name": "Facebook"},
	})
	if err != nil {
		t.Fatalf("xử lý sự kiện: %v", err)
	}
	if !giao {
		t.Fatal("sự kiện chế độ tức thời phải được giao ngay")
	}
	if n := đếmThôngBáo(t, store); n != 1 {
		t.Fatalf("mong đợi 1 thông báo, nhận %d", n)
	}
	if n := đếmSựKiệnChờGom(t, store); n != 0 {
		t.Fatalf("sự kiện tức thời không được ghi vào bảng đệm, nhận %d dòng", n)
	}
}

func TestSựKiệnChếĐộGomTinVàoBảngĐệmKhôngTạoThôngBáo(t *testing.T) {
	svc, store := dựngService(t)
	ctx := context.Background()
	đặtChínhSách(t, store, domain.EventManualDataArrived, domain.DeliveryDigest5M)

	giao, err := svc.HandleSourceEvent(ctx, service.SourceEvent{
		EventType:       "crm.leads.lead_created",
		EventCode:       domain.EventManualDataArrived,
		RecipientUserID: ngườiDùng,
		OrgPath:         "t1.d2",
		Data:            map[string]any{"lead_id": "l1", "source_name": "Facebook"},
	})
	if err != nil {
		t.Fatalf("xử lý sự kiện: %v", err)
	}
	if giao {
		t.Fatal("sự kiện chế độ gom tin không được giao tức thời")
	}
	if n := đếmThôngBáo(t, store); n != 0 {
		t.Fatalf("chưa gom thì chưa được có thông báo, nhận %d", n)
	}
	if n := đếmSựKiệnChờGom(t, store); n != 1 {
		t.Fatalf("mong đợi 1 sự kiện chờ gom, nhận %d", n)
	}
}

func TestSựKiệnChếĐộTắtBịBỏQuaHoànToàn(t *testing.T) {
	svc, store := dựngService(t)
	ctx := context.Background()
	đặtChínhSách(t, store, domain.EventManualDataArrived, domain.DeliveryOff)

	giao, err := svc.HandleSourceEvent(ctx, service.SourceEvent{
		EventType:       "crm.leads.lead_created",
		EventCode:       domain.EventManualDataArrived,
		RecipientUserID: ngườiDùng,
		OrgPath:         "t1.d2",
		Data:            map[string]any{"lead_id": "l1"},
	})
	if err != nil {
		t.Fatalf("xử lý sự kiện: %v", err)
	}
	if giao {
		t.Fatal("sự kiện chế độ tắt không được giao")
	}
	if n := đếmThôngBáo(t, store); n != 0 {
		t.Fatalf("chế độ tắt không được tạo thông báo, nhận %d", n)
	}
	if n := đếmSựKiệnChờGom(t, store); n != 0 {
		t.Fatalf("chế độ tắt không được ghi vào bảng đệm, nhận %d dòng", n)
	}
}

func TestGomTinGomNhiềuSựKiệnThànhMộtThôngBáo(t *testing.T) {
	svc, store := dựngService(t)
	ctx := context.Background()
	đặtChínhSách(t, store, domain.EventManualDataArrived, domain.DeliveryDigest5M)

	for i := range 3 {
		if _, err := svc.HandleSourceEvent(ctx, service.SourceEvent{
			EventType:       "crm.leads.lead_created",
			EventCode:       domain.EventManualDataArrived,
			RecipientUserID: ngườiDùng,
			OrgPath:         "t1.d2",
			Data:            map[string]any{"lead_id": "l" + string(rune('a'+i)), "source_name": "Facebook"},
		}); err != nil {
			t.Fatalf("xử lý sự kiện %d: %v", i, err)
		}
	}
	if n := đếmSựKiệnChờGom(t, store); n != 3 {
		t.Fatalf("mong đợi 3 sự kiện chờ gom, nhận %d", n)
	}

	summary, err := svc.RunDigestOnce(ctx)
	if err != nil {
		t.Fatalf("chạy vòng gom: %v", err)
	}
	if summary.Groups != 1 {
		t.Fatalf("mong đợi 1 nhóm, nhận %d", summary.Groups)
	}
	if summary.Notifications != 1 {
		t.Fatalf("mong đợi 1 thông báo, nhận %d", summary.Notifications)
	}
	if n := đếmThôngBáo(t, store); n != 1 {
		t.Fatalf("3 sự kiện phải gom thành đúng 1 thông báo, nhận %d", n)
	}
	if n := đếmSựKiệnChờGom(t, store); n != 0 {
		t.Fatalf("sự kiện đã gom thì không được còn chờ gom, nhận %d", n)
	}

	// Nội dung thông báo phải nói rõ có bao nhiêu data.
	var title, summaryText string
	err = store.Pool().QueryRow(ctx,
		`SELECT title, summary FROM user_notifications WHERE recipient_user_id = $1::uuid`,
		ngườiDùng).Scan(&title, &summaryText)
	if err != nil {
		t.Fatalf("đọc thông báo: %v", err)
	}
	if title == "" || summaryText == "" {
		t.Fatalf("thông báo phải có tiêu đề và tóm tắt, nhận %q / %q", title, summaryText)
	}
}

func TestGomTinBỏQuaNhómCóChếĐộTắt(t *testing.T) {
	svc, store := dựngService(t)
	ctx := context.Background()
	đặtChínhSách(t, store, domain.EventManualDataArrived, domain.DeliveryDigest5M)

	if _, err := svc.HandleSourceEvent(ctx, service.SourceEvent{
		EventType:       "crm.leads.lead_created",
		EventCode:       domain.EventManualDataArrived,
		RecipientUserID: ngườiDùng,
		OrgPath:         "t1.d2",
		Data:            map[string]any{"lead_id": "l1"},
	}); err != nil {
		t.Fatalf("xử lý sự kiện: %v", err)
	}

	// Đổi chính sách sang OFF sau khi sự kiện đã nằm trong bảng đệm.
	đặtChínhSách(t, store, domain.EventManualDataArrived, domain.DeliveryOff)

	summary, err := svc.RunDigestOnce(ctx)
	if err != nil {
		t.Fatalf("chạy vòng gom: %v", err)
	}
	if summary.Notifications != 0 {
		t.Fatalf("chế độ tắt không được tạo thông báo, nhận %d", summary.Notifications)
	}
	if summary.Discarded != 1 {
		t.Fatalf("mong đợi 1 nhóm bị bỏ qua, nhận %d", summary.Discarded)
	}
	if n := đếmThôngBáo(t, store); n != 0 {
		t.Fatalf("chế độ tắt không được tạo thông báo, nhận %d", n)
	}

	// Sự kiện phải được đánh dấu bỏ qua để bộ quét không quét lại vô hạn.
	var conChờGom int
	err = store.Pool().QueryRow(ctx,
		`SELECT count(*) FROM notification_events
		  WHERE user_id = $1::uuid AND aggregated_into_notification_id IS NULL AND discarded_at IS NULL`,
		ngườiDùng).Scan(&conChờGom)
	if err != nil {
		t.Fatalf("đếm sự kiện chờ gom: %v", err)
	}
	if conChờGom != 0 {
		t.Fatalf("sự kiện bị bỏ qua phải được đánh dấu, nhận %d dòng còn chờ", conChờGom)
	}
}

func TestGomTinSựKiệnMồCôiVẫnĐượcGom(t *testing.T) {
	svc, store := dựngService(t)
	ctx := context.Background()
	đặtChínhSách(t, store, domain.EventManualDataArrived, domain.DeliveryDigestHourly)

	// Sự kiện nằm ngoài cửa sổ gom 1 giờ nhưng vẫn trong cửa sổ quét 2 giờ.
	_, err := store.Pool().Exec(ctx,
		`INSERT INTO notification_events
		    (event_code, user_id, org_path, event_data, event_timestamp)
		 VALUES ($1, $2::uuid, 't1.d2'::text::ltree, '{"lead_id":"l1"}'::jsonb, NOW() - INTERVAL '90 minutes')`,
		domain.EventManualDataArrived, ngườiDùng)
	if err != nil {
		t.Fatalf("chèn sự kiện mồ côi: %v", err)
	}

	summary, err := svc.RunDigestOnce(ctx)
	if err != nil {
		t.Fatalf("chạy vòng gom: %v", err)
	}
	if summary.Notifications != 1 {
		t.Fatalf("sự kiện mồ côi phải được gom, nhận %d thông báo", summary.Notifications)
	}
	if n := đếmThôngBáo(t, store); n != 1 {
		t.Fatalf("mong đợi 1 thông báo, nhận %d", n)
	}
}

func TestGomTinLỗiMộtNhómKhôngChặnNhómKhác(t *testing.T) {
	svc, store := dựngService(t)
	ctx := context.Background()
	đặtChínhSách(t, store, domain.EventManualDataArrived, domain.DeliveryDigest5M)

	// Hai người nhận khác nhau, cùng mã sự kiện: mỗi người một nhóm.
	ngườiKhác := "22222222-2222-4222-8222-222222222222"
	đặtChínhSáchCho(t, store, domain.EventManualDataArrived, ngườiDùng, domain.DeliveryDigest5M)
	đặtChínhSáchCho(t, store, domain.EventManualDataArrived, ngườiKhác, domain.DeliveryDigest5M)
	for _, u := range []string{ngườiDùng, ngườiKhác} {
		_, err := store.Pool().Exec(ctx,
			`INSERT INTO notification_events
			    (event_code, user_id, org_path, event_data, event_timestamp)
			 VALUES ($1, $2::uuid, 't1.d2'::text::ltree, '{"lead_id":"l1"}'::jsonb, NOW())`,
			domain.EventManualDataArrived, u)
		if err != nil {
			t.Fatalf("chèn sự kiện: %v", err)
		}
	}

	summary, err := svc.RunDigestOnce(ctx)
	if err != nil {
		t.Fatalf("chạy vòng gom: %v", err)
	}
	if summary.Groups != 2 {
		t.Fatalf("mong đợi 2 nhóm, nhận %d", summary.Groups)
	}
	if summary.Notifications != 2 {
		t.Fatalf("mong đợi 2 thông báo, nhận %d", summary.Notifications)
	}
}

func TestBộĐếmChưaĐọcTăngTheoDanhMụcKhiGomTin(t *testing.T) {
	svc, store := dựngService(t)
	ctx := context.Background()
	đặtChínhSách(t, store, domain.EventManualDataArrived, domain.DeliveryDigest5M)

	if _, err := svc.HandleSourceEvent(ctx, service.SourceEvent{
		EventType:       "crm.leads.lead_created",
		EventCode:       domain.EventManualDataArrived,
		RecipientUserID: ngườiDùng,
		OrgPath:         "t1.d2",
		Data:            map[string]any{"lead_id": "l1"},
	}); err != nil {
		t.Fatalf("xử lý sự kiện: %v", err)
	}
	if _, err := svc.RunDigestOnce(ctx); err != nil {
		t.Fatalf("chạy vòng gom: %v", err)
	}

	var total, data int
	err := store.Pool().QueryRow(ctx,
		`SELECT total_unread, data_unread FROM user_notification_unread_counts WHERE user_id = $1::uuid`,
		ngườiDùng).Scan(&total, &data)
	if err != nil {
		t.Fatalf("đọc bộ đếm chưa đọc: %v", err)
	}
	if total != 1 || data != 1 {
		t.Fatalf("bộ đếm phải tăng 1 ở cả tổng và danh mục data, nhận %d / %d", total, data)
	}
}

func TestSựKiệnKhôngCóNgườiNhậnBịTừChối(t *testing.T) {
	svc, _ := dựngService(t)
	ctx := context.Background()

	if _, err := svc.HandleSourceEvent(ctx, service.SourceEvent{
		EventCode:       domain.EventManualDataArrived,
		RecipientUserID: "",
	}); err == nil {
		t.Fatal("sự kiện không có người nhận phải bị từ chối")
	}
}

func TestSựKiệnKhôngCóMãSựKiệnBịTừChối(t *testing.T) {
	svc, _ := dựngService(t)
	ctx := context.Background()

	if _, err := svc.HandleSourceEvent(ctx, service.SourceEvent{
		RecipientUserID: ngườiDùng,
	}); err == nil {
		t.Fatal("sự kiện không có mã sự kiện phải bị từ chối")
	}
}

// Bảo đảm compile với biến thời gian dùng trong test.
var _ = time.Second
