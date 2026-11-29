package crypto

import (
	"bytes"
	"strings"
	"testing"
)

func TestVerifyHMACSHA256Hex(t *testing.T) {
	key := bytes.Repeat([]byte("k"), 32)
	msg := []byte(`{"records":[]}`)
	sig := HMACSHA256Hex(key, msg)

	if !VerifyHMACSHA256Hex(key, msg, sig) {
		t.Fatal("chữ ký đúng phải được chấp nhận")
	}
	if !VerifyHMACSHA256Hex(key, msg, strings.ToUpper(sig)) {
		t.Fatal("hex viết hoa cùng giá trị phải được chấp nhận")
	}
	if VerifyHMACSHA256Hex(key, []byte(`{"records":[1]}`), sig) {
		t.Fatal("body bị sửa đổi phải bị từ chối")
	}
	if VerifyHMACSHA256Hex(bytes.Repeat([]byte("x"), 32), msg, sig) {
		t.Fatal("khóa sai phải bị từ chối")
	}
	if VerifyHMACSHA256Hex(key, msg, "không-phải-hex") {
		t.Fatal("chuỗi không phải hex phải bị từ chối")
	}
	if VerifyHMACSHA256Hex(key, msg, "") {
		t.Fatal("chữ ký rỗng phải bị từ chối")
	}
}

func TestRandomHexIsUniqueAndSized(t *testing.T) {
	a, err := RandomHex(32)
	if err != nil {
		t.Fatalf("sinh hex: %v", err)
	}
	b, err := RandomHex(32)
	if err != nil {
		t.Fatalf("sinh hex: %v", err)
	}
	if len(a) != 64 || a == b {
		t.Fatalf("hex phải dài 64 ký tự và khác nhau, nhận %q và %q", a, b)
	}
}
