// Package kafka gửi sự kiện lên Apache Kafka bằng franz-go, với idempotent producer và acks=all.
package kafka

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/platform/relay"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Publisher gửi bản ghi outbox lên một cụm Kafka.
type Publisher struct {
	cl *kgo.Client
}

// NewPublisher tạo producer. brokers là danh sách host:port, cách nhau bằng dấu phẩy.
func NewPublisher(brokers string) (*Publisher, error) {
	seeds := splitBrokers(brokers)
	if len(seeds) == 0 {
		return nil, errors.New("thiếu danh sách broker Kafka")
	}
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(seeds...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.RecordPartitioner(kgo.StickyKeyPartitioner(nil)),
		kgo.ProducerBatchCompression(kgo.ZstdCompression(), kgo.SnappyCompression(), kgo.NoCompression()),
		kgo.RequestTimeoutOverhead(10*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("tạo client Kafka: %w", err)
	}
	return &Publisher{cl: cl}, nil
}

// Close đóng producer.
func (p *Publisher) Close() {
	p.cl.Close()
}

// Ping kiểm tra kết nối tới broker.
func (p *Publisher) Ping(ctx context.Context) error {
	if err := p.cl.Ping(ctx); err != nil {
		return fmt.Errorf("ping Kafka: %w", err)
	}
	return nil
}

// Publish gửi cả lô và chờ broker xác nhận từng bản ghi. Trả về lỗi theo ID cho bản ghi thất bại.
func (p *Publisher) Publish(ctx context.Context, batch []relay.Record) (map[int64]error, error) {
	if len(batch) == 0 {
		return nil, nil
	}
	records := make([]*kgo.Record, 0, len(batch))
	for _, r := range batch {
		records = append(records, &kgo.Record{
			Topic: r.Topic,
			Key:   []byte(r.PartitionKey),
			Value: r.Payload,
		})
	}
	failed := make(map[int64]error)
	// ProduceSync trả về kết quả theo thứ tự đầu vào, nên đối chiếu được theo chỉ số.
	results := p.cl.ProduceSync(ctx, records...)
	for i, res := range results {
		if res.Err != nil {
			failed[batch[i].ID] = res.Err
		}
	}
	if ctx.Err() != nil {
		return failed, ctx.Err()
	}
	return failed, nil
}

// EnsureTopics tạo các topic nếu chưa có. Cần thiết vì broker tắt tự tạo topic
// (KAFKA_AUTO_CREATE_TOPICS_ENABLE=false). Topic đã tồn tại không coi là lỗi.
func (p *Publisher) EnsureTopics(ctx context.Context, topics []string, partitions int32, replication int16) error {
	adm := kadm.NewClient(p.cl)
	resps, err := adm.CreateTopics(ctx, partitions, replication, nil, topics...)
	if err != nil {
		return fmt.Errorf("gửi yêu cầu tạo topic: %w", err)
	}
	for _, r := range resps {
		if r.Err != nil && !errors.Is(r.Err, kerr.TopicAlreadyExists) {
			return fmt.Errorf("tạo topic %s: %w", r.Topic, r.Err)
		}
	}
	return nil
}

func splitBrokers(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	return out
}
