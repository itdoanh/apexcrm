package repository_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/platform/kafka"
	"github.com/apexfintech/crm/services/iam/internal/platform/testdb"
	"github.com/apexfintech/crm/services/iam/internal/repository"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/twmb/franz-go/pkg/kgo"
)

// tenTopicNgauNhien tạo tên topic ngẫu nhiên để các lần chạy test không đụng nhau.
func tenTopicNgauNhien(t *testing.T) string {
	t.Helper()
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("sinh tên topic: %v", err)
	}
	return "crm.iam.test_" + hex.EncodeToString(buf)
}

// TestOutbox_GhiVaGuiLenKafkaThat ghi sự kiện vào outbox, relay gửi lên Kafka thật,
// rồi đọc lại từ Kafka để chắc chắn bản ghi đến đúng topic, khóa và nội dung.
func TestOutbox_GhiVaGuiLenKafkaThat(t *testing.T) {
	brokers := os.Getenv("IAM_TEST_KAFKA_BROKERS")
	if brokers == "" {
		t.Skip("bỏ qua test tích hợp: chưa đặt IAM_TEST_KAFKA_BROKERS")
	}
	pool := testdb.New(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	kpub, err := kafka.NewPublisher(brokers)
	if err != nil {
		t.Fatalf("khởi tạo publisher: %v", err)
	}
	defer kpub.Close()

	topic := tenTopicNgauNhien(t)
	if err := kpub.EnsureTopics(ctx, []string{topic}, 1, 1); err != nil {
		t.Fatalf("tạo topic test: %v", err)
	}

	const eventID = "7d4b8f0e-2c1a-4e6b-9a3d-5f1e2c3b4a59"
	store := repository.NewStore(pool)
	err = store.WithTx(ctx, func(tx service.Tx) error {
		return tx.InsertOutbox(ctx, service.OutboxEvent{
			EventID:      eventID,
			Topic:        topic,
			PartitionKey: "42",
			Payload:      []byte(`{"event_id":"` + eventID + `","so":1}`),
		})
	})
	if err != nil {
		t.Fatalf("ghi outbox: %v", err)
	}

	n, err := store.ProcessBatch(ctx, 10, kpub.Publish)
	if err != nil {
		t.Fatalf("relay xử lý lô: %v", err)
	}
	if n != 1 {
		t.Fatalf("phải xử lý 1 sự kiện, nhận %d", n)
	}

	var published bool
	var attempts int
	var lastErr string
	err = pool.QueryRow(ctx,
		`SELECT published_at IS NOT NULL, attempts, last_error FROM outbox_events WHERE event_id = $1::uuid`,
		eventID).Scan(&published, &attempts, &lastErr)
	if err != nil {
		t.Fatalf("đọc trạng thái outbox: %v", err)
	}
	if !published || attempts != 1 || lastErr != "" {
		t.Fatalf("sau khi gửi thành công phải có published_at, attempts=1, last_error rỗng; nhận published=%v attempts=%d last_error=%q",
			published, attempts, lastErr)
	}

	consumer, err := kgo.NewClient(
		kgo.SeedBrokers(brokers),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		t.Fatalf("tạo consumer test: %v", err)
	}
	defer consumer.Close()

	var got *kgo.Record
	for got == nil {
		if ctx.Err() != nil {
			t.Fatalf("không nhận được bản ghi từ Kafka: %v", ctx.Err())
		}
		fetches := consumer.PollFetches(ctx)
		if errs := fetches.Errors(); len(errs) > 0 && ctx.Err() == nil {
			t.Fatalf("lỗi khi đọc Kafka: %v", errs[0].Err)
		}
		fetches.EachRecord(func(r *kgo.Record) {
			if got == nil {
				got = r
			}
		})
	}

	if string(got.Key) != "42" {
		t.Fatalf("khóa phân vùng phải là 42, nhận %q", got.Key)
	}
	var body struct {
		EventID string `json:"event_id"`
		So      int    `json:"so"`
	}
	if err := json.Unmarshal(got.Value, &body); err != nil {
		t.Fatalf("giải mã nội dung Kafka: %v", err)
	}
	if body.EventID != eventID || body.So != 1 {
		t.Fatalf("nội dung Kafka không khớp: %+v", body)
	}

	n, err = store.ProcessBatch(ctx, 10, kpub.Publish)
	if err != nil || n != 0 {
		t.Fatalf("lô thứ hai phải rỗng, nhận n=%d err=%v", n, err)
	}
}

// TestOutbox_LoiGuiGhiNhanVaThuLaiSau kiểm tra sự kiện gửi thất bại không bị đánh dấu đã gửi,
// được ghi attempts và last_error để thử lại. Topic tên không hợp lệ khiến Kafka thật từ chối.
func TestOutbox_LoiGuiGhiNhanVaThuLaiSau(t *testing.T) {
	brokers := os.Getenv("IAM_TEST_KAFKA_BROKERS")
	if brokers == "" {
		t.Skip("bỏ qua test tích hợp: chưa đặt IAM_TEST_KAFKA_BROKERS")
	}
	pool := testdb.New(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	kpub, err := kafka.NewPublisher(brokers)
	if err != nil {
		t.Fatalf("khởi tạo publisher: %v", err)
	}
	defer kpub.Close()

	const eventID = "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed"
	store := repository.NewStore(pool)
	err = store.WithTx(ctx, func(tx service.Tx) error {
		return tx.InsertOutbox(ctx, service.OutboxEvent{
			EventID:      eventID,
			Topic:        "topic khong hop le!",
			PartitionKey: "1",
			Payload:      []byte(`{"event_id":"` + eventID + `"}`),
		})
	})
	if err != nil {
		t.Fatalf("ghi outbox: %v", err)
	}

	n, err := store.ProcessBatch(ctx, 10, kpub.Publish)
	if err != nil {
		t.Fatalf("relay không được coi lỗi gửi từng bản ghi là lỗi lô: %v", err)
	}
	if n != 1 {
		t.Fatalf("phải thử 1 sự kiện, nhận %d", n)
	}

	var published bool
	var attempts int
	var lastErr string
	err = pool.QueryRow(ctx,
		`SELECT published_at IS NOT NULL, attempts, last_error FROM outbox_events WHERE event_id = $1::uuid`,
		eventID).Scan(&published, &attempts, &lastErr)
	if err != nil {
		t.Fatalf("đọc trạng thái outbox: %v", err)
	}
	if published {
		t.Fatalf("sự kiện gửi lỗi không được đánh dấu đã gửi")
	}
	if attempts != 1 || lastErr == "" {
		t.Fatalf("phải ghi attempts=1 và last_error khác rỗng, nhận attempts=%d last_error=%q", attempts, lastErr)
	}
}
