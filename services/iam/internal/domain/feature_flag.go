// Package domain chứa quy tắc nghiệp vụ IAM. Package này không import hạ tầng.
package domain

// FeatureKey là khoá cờ tính năng. Danh mục khoá được khai báo ở đây để mọi
// nơi dùng đều tham chiếu cùng một hằng số.
const (
	// FeatureInternalMessaging bật kênh nhắn tin nội bộ theo nhánh tổ chức (Giai đoạn 3).
	FeatureInternalMessaging = "INTERNAL_MESSAGING"
	// FeatureDirectChatByCode bật nhắn tin 1-1 theo mã nhân viên (Giai đoạn 3).
	FeatureDirectChatByCode = "DIRECT_CHAT_BY_CODE"
	// FeatureCreateCustomGroup bật tạo nhóm chat đa nhân sự (Giai đoạn 3).
	FeatureCreateCustomGroup = "CREATE_CUSTOM_GROUP"
	// FeatureOCRBienLai bật nhận số tiền bằng OCR biên lai.
	FeatureOCRBienLai = "OCR_BIEND_LAI"
	// FeatureWebGPUCharts bật biểu đồ tăng tốc bằng WebGPU.
	FeatureWebGPUCharts = "WEBGPU_CHARTS"
)

// FeatureKeys là danh mục khoá cờ tính năng hợp lệ.
var FeatureKeys = []string{
	FeatureInternalMessaging,
	FeatureDirectChatByCode,
	FeatureCreateCustomGroup,
	FeatureOCRBienLai,
	FeatureWebGPUCharts,
}

// IsValidFeatureKey kiểm tra khoá cờ tính năng có nằm trong danh mục hay không.
func IsValidFeatureKey(key string) bool {
	for _, k := range FeatureKeys {
		if k == key {
			return true
		}
	}
	return false
}

// NodeFeatureFlag là cờ tính năng theo một nút tổ chức.
type NodeFeatureFlag struct {
	FeatureKey       string
	EnabledByAdmin   bool
	EnabledByManager bool
	Config           map[string]any
}

// IsEnabled cho biết cờ có mở hay không. Cơ chế bật tắt kép: cả quản trị hệ
// thống và cấp quản lý tương ứng đều phải bật thì cờ mới mở.
func (f NodeFeatureFlag) IsEnabled() bool {
	return f.EnabledByAdmin && f.EnabledByManager
}
