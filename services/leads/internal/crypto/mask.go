package crypto

import (
	"errors"
	"fmt"
	"strings"
)

// DefaultMask là chuỗi che mặc định: ẩn hết số (PO chốt Q4.2, phương án D).
const DefaultMask = "*****"

// Masker che SĐT theo cấu hình Admin: giữ tối đa Prefix ký tự đầu, Suffix ký tự cuối, phần giữa thay bằng Mask.
// Cấu hình mặc định Prefix=0, Suffix=0 nên toàn bộ SĐT bị thay bằng Mask.
type Masker struct {
	Prefix int
	Suffix int
	Mask   string
}

// NewMasker kiểm tra cấu hình và trả về Masker. Prefix và Suffix không được âm, Mask không được rỗng.
func NewMasker(prefix, suffix int, mask string) (Masker, error) {
	if prefix < 0 || suffix < 0 {
		return Masker{}, errors.New("số ký tự giữ lại không được âm")
	}
	if mask == "" {
		return Masker{}, errors.New("chuỗi che không được rỗng")
	}
	if strings.ContainsAny(mask, "0123456789+") {
		return Masker{}, errors.New("chuỗi che không được chứa chữ số hoặc dấu +")
	}
	return Masker{Prefix: prefix, Suffix: suffix, Mask: mask}, nil
}

// Apply che SĐT E.164. Nếu phần giữ lại chiếm hết SĐT thì không lộ thêm gì: chỉ trả Mask.
func (m Masker) Apply(phoneE164 string) string {
	n := len(phoneE164)
	if m.Prefix+m.Suffix >= n {
		return m.Mask
	}
	return fmt.Sprintf("%s%s%s", phoneE164[:m.Prefix], m.Mask, phoneE164[n-m.Suffix:])
}
