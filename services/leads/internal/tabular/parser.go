// Package tabular đọc file CSV và Excel (.xlsx) thành các dòng nhập Lead.
// Tự nhận diện cột SĐT, tên gợi nhớ (tiếng Việt có dấu hoặc không dấu, tiếng Anh) và đưa các cột còn lại vào info.
package tabular

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// utf8BOM là dấu byte order mark đầu file do Excel xuất ra.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// digitsOnly khớp chuỗi toàn chữ số, dùng để nhận ra SĐT bị Excel làm mất số 0 đầu.
var digitsOnly = regexp.MustCompile(`^[0-9]{9}$`)

var phoneHeaders = map[string]bool{
	"sdt": true, "so dien thoai": true, "dien thoai": true, "phone": true,
	"mobile": true, "tel": true, "telephone": true, "so dt": true, "phone number": true,
}

var aliasHeaders = map[string]bool{
	"ho ten": true, "ten": true, "name": true, "full name": true, "alias": true,
	"ten goi nho": true, "ho va ten": true, "khach hang": true, "ten khach hang": true,
}

// Parse đọc file theo đuôi tên: .xlsx dùng excelize, còn lại coi là CSV.
func Parse(fileName string, data []byte) ([]domain.ImportRow, error) {
	var (
		grid [][]string
		err  error
	)
	if strings.HasSuffix(strings.ToLower(fileName), ".xlsx") {
		grid, err = readXLSX(data)
	} else {
		grid, err = readCSV(data)
	}
	if err != nil {
		return nil, err
	}
	return toRows(grid)
}

// readCSV đọc CSV, bỏ BOM và tự chọn dấu phân cách trong ba loại phổ biến: phẩy, chấm phẩy, tab.
func readCSV(data []byte) ([][]string, error) {
	data = bytes.TrimPrefix(data, utf8BOM)
	if len(data) == 0 {
		return nil, fmt.Errorf("file rỗng: %w", domain.ErrInvalidInput)
	}
	delim := detectDelimiter(data)
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("đọc CSV không hợp lệ: %w", domain.ErrInvalidInput)
	}
	return rows, nil
}

// detectDelimiter chọn dấu phân cách xuất hiện nhiều nhất ở dòng đầu tiên.
func detectDelimiter(data []byte) rune {
	line := data
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		line = data[:i]
	}
	best, bestCount := ',', -1
	for _, d := range []rune{',', ';', '\t'} {
		if c := bytes.Count(line, []byte(string(d))); c > bestCount {
			best, bestCount = d, c
		}
	}
	return best
}

// readXLSX đọc sheet đầu tiên của workbook. Mọi ô đều đọc dưới dạng chuỗi hiển thị.
func readXLSX(data []byte) ([][]string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("mở file Excel không hợp lệ: %w", domain.ErrInvalidInput)
	}
	defer func() { _ = f.Close() }()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("file Excel không có sheet nào: %w", domain.ErrInvalidInput)
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("đọc sheet Excel: %w", domain.ErrInvalidInput)
	}
	return rows, nil
}

// toRows dò hàng tiêu đề rồi biến từng dòng dữ liệu thành domain.ImportRow.
func toRows(grid [][]string) ([]domain.ImportRow, error) {
	headerIdx := -1
	for i, row := range grid {
		if hasPhoneColumn(row) {
			headerIdx = i
			break
		}
	}
	if headerIdx < 0 {
		return nil, fmt.Errorf("không tìm thấy cột SĐT (sdt, số điện thoại, phone...): %w", domain.ErrInvalidInput)
	}
	header := grid[headerIdx]
	phoneCol, aliasCol := -1, -1
	for i, h := range header {
		key := normalizeHeader(h)
		switch {
		case phoneCol < 0 && phoneHeaders[key]:
			phoneCol = i
		case aliasCol < 0 && aliasHeaders[key]:
			aliasCol = i
		}
	}

	var out []domain.ImportRow
	for i, row := range grid[headerIdx+1:] {
		if isBlank(row) {
			continue
		}
		if len(out) >= domain.MaxImportRows {
			return nil, fmt.Errorf("file vượt quá %d dòng dữ liệu: %w", domain.MaxImportRows, domain.ErrInvalidInput)
		}
		r := domain.ImportRow{Number: headerIdx + 2 + i, Info: map[string]any{}}
		r.Phone = restoreLeadingZero(cell(row, phoneCol))
		if aliasCol >= 0 {
			r.AliasName = cell(row, aliasCol)
		}
		for c, h := range header {
			if c == phoneCol || c == aliasCol {
				continue
			}
			key := infoKey(h)
			val := cell(row, c)
			if key == "" || val == "" {
				continue
			}
			r.Info[key] = val
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("file không có dòng dữ liệu: %w", domain.ErrInvalidInput)
	}
	return out, nil
}

func hasPhoneColumn(row []string) bool {
	for _, h := range row {
		if phoneHeaders[normalizeHeader(h)] {
			return true
		}
	}
	return false
}

// restoreLeadingZero khôi phục số 0 đầu khi Excel lưu SĐT dạng số làm mất số 0, ví dụ 912345678 thành 0912345678.
func restoreLeadingZero(phone string) string {
	p := strings.TrimSpace(phone)
	if digitsOnly.MatchString(p) {
		return "0" + p
	}
	return p
}

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

func isBlank(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// normalizeHeader bỏ dấu tiếng Việt, đổi chữ thường và thay ký tự không phải chữ số bằng khoảng trắng.
func normalizeHeader(h string) string {
	s := removeDiacritics(strings.TrimSpace(h))
	s = strings.ToLower(s)
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
			continue
		}
		if !space {
			b.WriteRune(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// infoKey đổi tiêu đề cột thành khóa info: không dấu, chữ thường, khoảng trắng thành gạch dưới.
func infoKey(h string) string {
	return strings.ReplaceAll(normalizeHeader(h), " ", "_")
}

// removeDiacritics bỏ dấu tổ hợp và chuyển đ/Đ thành d.
func removeDiacritics(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	out = strings.ReplaceAll(out, "đ", "d")
	return strings.ReplaceAll(out, "Đ", "D")
}
