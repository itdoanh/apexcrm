package domain

import (
	"math/big"
	"strings"
)

// Tính toán số thập phân chính xác cho các chỉ số phân tích.
//
// Các chỉ số như CPL, CAC và ROI là số phân tích dùng để hiển thị, nhưng vẫn
// phải chính xác: làm tròn bằng float64 sẽ cho kết quả khác nhau giữa các lần
// tính và khó đối soát. Vì vậy dùng `math/big.Rat`, giữ chính xác tuyệt đối
// cho đến bước làm tròn cuối cùng.
//
// Quy ước làm tròn: làm tròn nửa lên (half-up) ở 2 chữ số thập phân, giống
// cách hiển thị tiền tệ trong toàn hệ thống.

// ratFromDecimal chuyển một chuỗi số thập phân thành `big.Rat`.
//
// Chuỗi rỗng hoặc không phải số thì trả nil, để caller xử lý.
func ratFromDecimal(raw string) *big.Rat {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	r, ok := new(big.Rat).SetString(raw)
	if !ok {
		return nil
	}
	return r
}

// formatRat làm tròn một `big.Rat` thành chuỗi với `places` chữ số thập phân.
//
// Làm tròn nửa lên: nếu phần còn lại lớn hơn hoặc bằng một nửa đơn vị nhỏ
// nhất thì làm tròn lên.
func formatRat(r *big.Rat, places int) string {
	if r == nil {
		return "0"
	}
	// Nhân với 10^places để đưa về số nguyên.
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(scale))

	// Tách phần nguyên và phần dư để làm tròn nửa lên.
	num := scaled.Num()
	den := scaled.Denom()
	quo, rem := new(big.Int).QuoRem(num, den, new(big.Int))

	// rem/den >= 1/2  <=>  2*|rem| >= den
	twiceRem := new(big.Int).Abs(rem)
	twiceRem.Lsh(twiceRem, 1)
	if twiceRem.Cmp(den) >= 0 {
		quo.Add(quo, big.NewInt(1))
	}

	// Định dạng lại thành chuỗi thập phân với đúng số chữ số.
	neg := quo.Sign() < 0
	abs := new(big.Int).Abs(quo)
	digits := abs.String()
	if len(digits) <= places {
		digits = strings.Repeat("0", places-len(digits)+1) + digits
	}
	out := digits[:len(digits)-places]
	if places > 0 {
		out += "." + digits[len(digits)-places:]
	}
	if neg {
		out = "-" + out
	}
	return out
}

// divideDecimal chia một chuỗi số thập phân cho một số nguyên.
//
// Trả về "0" khi mẫu số bằng 0 hoặc chuỗi không phải số hợp lệ.
func divideDecimal(numer string, denom int64) string {
	if denom == 0 {
		return "0"
	}
	r := ratFromDecimal(numer)
	if r == nil {
		return "0"
	}
	return formatRat(r.Quo(r, new(big.Rat).SetInt64(denom)), 2)
}

// ratioPercent tính tỷ lệ phần trăm `numer / denom * 100`.
func ratioPercent(numer, denom string) string {
	n := ratFromDecimal(numer)
	d := ratFromDecimal(denom)
	if n == nil || d == nil || d.Sign() == 0 {
		return "0"
	}
	percent := new(big.Rat).Mul(n.Quo(n, d), new(big.Rat).SetInt64(100))
	return formatRat(percent, 2)
}

// isZeroDecimal cho biết một chuỗi số thập phân có bằng 0 hay không.
func isZeroDecimal(raw string) bool {
	r := ratFromDecimal(raw)
	if r == nil {
		return true
	}
	return r.Sign() == 0
}

// sumDecimals cộng nhiều chuỗi số thập phân.
//
// Giá trị không phải số được bỏ qua, coi như 0, để một dòng dữ liệu hỏng
// không làm hỏng cả tổng.
func sumDecimals(values ...string) string {
	total := new(big.Rat)
	for _, v := range values {
		if r := ratFromDecimal(v); r != nil {
			total.Add(total, r)
		}
	}
	return formatRat(total, 2)
}
