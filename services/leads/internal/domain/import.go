package domain

import (
	"fmt"
	"strings"
	"time"
)

const (
	// MergeSkipExisting bỏ qua dòng có SĐT đã tồn tại trong cùng cây tổ chức.
	MergeSkipExisting = "SKIP_EXISTING"
	// MergeExisting gộp thông tin mới vào lead đã tồn tại mà người nhập được quyền truy cập.
	MergeExisting = "MERGE_EXISTING"

	// ChannelFile là lô nhập từ file CSV/Excel.
	ChannelFile = "FILE"
	// ChannelWebhook là lô nhập từ một request webhook.
	ChannelWebhook = "WEBHOOK"

	// SourceTypeWebhook là nguồn nhận lead qua webhook.
	SourceTypeWebhook = "WEBHOOK"

	OutcomeCreated = "CREATED"
	OutcomeMerged  = "MERGED"
	OutcomeSkipped = "SKIPPED"
	OutcomeError   = "ERROR"

	// MaxImportRows là số dòng dữ liệu tối đa của một file.
	MaxImportRows = 50000
	// MaxWebhookRecords là số bản ghi tối đa trong một request webhook.
	MaxWebhookRecords = 500
	// MaxSourceNameLength là độ dài tối đa của tên nguồn, khớp với VARCHAR(255).
	MaxSourceNameLength = 255
	// MaxIdempotencyKeyLength là độ dài tối đa của header Idempotency-Key.
	MaxIdempotencyKeyLength = 128
)

// ParseMergeMode chuẩn hóa chế độ xử lý trùng. Rỗng nghĩa là SKIP_EXISTING.
func ParseMergeMode(raw string) (string, error) {
	mode := strings.TrimSpace(raw)
	switch mode {
	case "":
		return MergeSkipExisting, nil
	case MergeSkipExisting, MergeExisting:
		return mode, nil
	}
	return "", fmt.Errorf("chế độ xử lý trùng không hợp lệ, chỉ nhận SKIP_EXISTING hoặc MERGE_EXISTING: %w", ErrInvalidInput)
}

// ImportRow là một dòng cần nhập, đã tách khỏi file hoặc body webhook nhưng chưa kiểm tra.
type ImportRow struct {
	Number    int
	Phone     string
	AliasName string
	Info      map[string]any
}

// LeadSource là nguồn nhận lead qua webhook. Chủ nguồn được chụp lúc tạo nguồn.
type LeadSource struct {
	ID               int64
	TreeID           int64
	Name             string
	SourceType       string
	OwnerUserID      string
	OwnerLevel       int
	OwnerOrgNodeID   int64
	OwnerOrgPath     string
	WebhookToken     string
	WebhookSecretEnc []byte
	IsActive         bool
	CreatedAt        time.Time
}

// ImportBatch là tóm tắt một lần nhập.
type ImportBatch struct {
	ID              int64
	TreeID          int64
	SourceID        *int64
	Channel         string
	IdempotencyKey  string
	CreatedByUserID string
	FileName        string
	MergeMode       string
	TotalRows       int
	CreatedCount    int
	MergedCount     int
	SkippedCount    int
	ErrorCount      int
	CreatedAt       time.Time
}

// ImportLog là kết quả của một dòng trong lô nhập.
type ImportLog struct {
	BatchID   int64
	RowNumber int
	Outcome   string
	Message   string
}
