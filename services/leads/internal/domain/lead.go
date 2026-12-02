package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// StatusDefault là trạng thái ban đầu khi chưa gửi trạng thái.
	//
	// Mã này phải khớp với danh mục trạng thái mặc định trong `defaultStatuses`
	// (migration 0006). Nếu lệch, công cụ SLA không JOIN được `statuses` và lead
	// mới sẽ không được hẹn giờ.
	StatusDefault = "MOI_TIEP_NHAN"
	// MaxAliasLength là số ký tự tối đa của tên gợi nhớ, khớp với VARCHAR(255).
	MaxAliasLength = 255
	// MaxInfoBytes là kích thước tối đa của trường info (JSON), tránh payload quá lớn.
	MaxInfoBytes = 16 * 1024
	// MaxNoteLength là số ký tự tối đa của một ghi chú chăm sóc.
	MaxNoteLength = 2000
)

var codePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// Lead là một đầu mối khách hàng. Phone chỉ tồn tại dưới dạng mã hóa và chỉ mục HMAC.
type Lead struct {
	ID             string
	TreeID         int64
	PhoneEncrypted []byte
	PhoneHash      []byte
	PhoneMasked    string
	AliasName      string
	Info           map[string]any
	SourceCode     string
	// SourceID là nguồn cụ thể trong danh mục lead_sources. Nil nghĩa là lead không thuộc nguồn nào
	// (tạo tay qua API). Động cơ phân bổ dùng trường này để chọn chính sách theo nguồn.
	SourceID *int64
	Status   string
	// StatusVersion tăng mỗi lần đổi trạng thái. Nhờ đó worker SLA không bắn
	// nhầm cảnh báo cho trạng thái cũ (`yeucau.md` §3.4.A).
	StatusVersion int
	// NoAnswerCount là bậc đếm "Không nghe máy" trong chu kỳ sở hữu hiện tại.
	// Bộ đếm bắt đầu lại khi lead đổi chủ sở hữu (`yeucau.md` §3.4.B).
	NoAnswerCount int
	// LastCounterAt là mốc thời gian bấm trạng thái đếm gần nhất trong chu kỳ sở
	// hữu hiện tại. Dùng để chặn spam theo khoảng cách tối thiểu Admin cấu hình.
	LastCounterAt   *time.Time
	OwnerUserID     string
	OwnerOrgNodeID  int64
	OwnerOrgPath    string
	CreatedByUserID string
	// IsInPool cho biết lead đang nằm trong kho số hay không.
	//
	// Lead nằm kho thì không có chủ sở hữu: nó chưa ai nhận. Vì vậy ba cột
	// `owner_*` có thể rỗng (migration 0008 nới NOT NULL).
	IsInPool bool
	// PoolOrgPath là đường dẫn ltree của kho đang chứa lead. Rỗng khi lead không
	// nằm kho.
	PoolOrgPath string
	// PoolPriorityRank là thứ tự ưu tiên trong kho. Nil nghĩa là chưa xếp hạng.
	PoolPriorityRank *int
	// EnteredPoolAt là thời điểm vào kho, dùng tính thời gian chờ. Nil khi lead
	// không nằm kho.
	EnteredPoolAt *time.Time
	// IsConvertedCustomer cho biết lead đã chuyển đổi thành khách hàng. Lead
	// đã chuyển đổi không quay lại kho số.
	IsConvertedCustomer bool
	// CustomerID là khách hàng sau khi chuyển đổi. Rỗng khi lead chưa chuyển đổi.
	CustomerID string
	// IsOrphanHold cho biết lead đang ở trạng thái treo ORPHAN_HOLD: chủ sở hữu
	// cũ đã nghỉ việc, và cấp trên chưa bàn giao data cho ai.
	//
	// Lead treo vẫn giữ nguyên `OwnerUserID` (nhân sự nghỉ việc) để không mất
	// dấu vết lịch sử. Lead treo KHÔNG nằm kho số, nên `IsInPool` vẫn FALSE.
	IsOrphanHold bool
	// OrphanHoldUserID là nhân sự đã nghỉ việc đang giữ data treo.
	// Rỗng khi lead không ở trạng thái treo.
	OrphanHoldUserID string
	// OrphanHoldAt là thời điểm lead được đánh dấu treo. Nil khi lead không treo.
	OrphanHoldAt *time.Time
	Version      int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Activity là một dòng lịch sử thao tác trên lead. Detail không được chứa SĐT thô.
type Activity struct {
	LeadID      string
	ActorUserID string
	Action      string
	Detail      map[string]any
	CreatedAt   time.Time
}

// ValidateID kiểm tra mã lead có đúng định dạng UUID.
func ValidateID(id string) error {
	if !IsUUID(id) {
		return fmt.Errorf("mã lead phải là UUID: %w", ErrInvalidInput)
	}
	return nil
}

// ValidateCode kiểm tra mã in hoa dạng SNAKE_CASE, ví dụ mã trạng thái hoặc mã nguồn.
func ValidateCode(field, value string) error {
	if !codePattern.MatchString(value) {
		return fmt.Errorf("%s phải gồm chữ in hoa, chữ số hoặc dấu gạch dưới, tối đa 64 ký tự: %w", field, ErrInvalidInput)
	}
	return nil
}

// NormalizeAlias bỏ khoảng trắng đầu cuối và kiểm tra độ dài.
func NormalizeAlias(alias string) (string, error) {
	alias = strings.TrimSpace(alias)
	if utf8.RuneCountInString(alias) > MaxAliasLength {
		return "", fmt.Errorf("tên gợi nhớ tối đa %d ký tự: %w", MaxAliasLength, ErrInvalidInput)
	}
	return alias, nil
}

// NormalizeNote chuẩn hoá ghi chú chăm sóc của nhân viên.
//
// Ghi chú là nội dung tự do nên không áp CHECK gắt như mã trạng thái, nhưng vẫn
// bị giới hạn độ dài để một ghi chú không phình to vô hạn và làm phình bảng
// `lead_activities`.
func NormalizeNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return "", fmt.Errorf("ghi chú không được để trống: %w", ErrInvalidInput)
	}
	if utf8.RuneCountInString(note) > MaxNoteLength {
		return "", fmt.Errorf("ghi chú tối đa %d ký tự: %w", MaxNoteLength, ErrInvalidInput)
	}
	return note, nil
}

// ValidateInfo kiểm tra trường info có mã hóa được và không vượt giới hạn kích thước.
func ValidateInfo(info map[string]any) error {
	body, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("thông tin bổ sung không hợp lệ: %w", ErrInvalidInput)
	}
	if len(body) > MaxInfoBytes {
		return fmt.Errorf("thông tin bổ sung vượt quá %d byte: %w", MaxInfoBytes, ErrInvalidInput)
	}
	return nil
}
