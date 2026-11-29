package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"0912345678":        "+84912345678",
		"0912 345 678":      "+84912345678",
		"0912.345.678":      "+84912345678",
		"84912345678":       "+84912345678",
		"+84912345678":      "+84912345678",
		" +84 912-345-678 ": "+84912345678",
	}
	for in, want := range cases {
		got, err := NormalizePhone(in)
		if err != nil {
			t.Fatalf("NormalizePhone(%q) lỗi: %v", in, err)
		}
		if got != want {
			t.Fatalf("NormalizePhone(%q) = %q, muốn %q", in, got, want)
		}
	}
}

func TestNormalizePhoneRejects(t *testing.T) {
	bad := []string{"", "abc", "091234", "0012345678", "+1912345678", "+840912345678", "09123456789", "+84012345678"}
	for _, in := range bad {
		if _, err := NormalizePhone(in); !errors.Is(err, ErrPhoneInvalid) {
			t.Fatalf("NormalizePhone(%q) phải trả ErrPhoneInvalid, nhận %v", in, err)
		}
	}
}

func TestCipherRoundTrip(t *testing.T) {
	c, err := NewCipher(bytes.Repeat([]byte{7}, KeySize))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := c.Encrypt([]byte("+84912345678"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("912345678")) {
		t.Fatal("ciphertext không được chứa SĐT thô")
	}
	plain, err := c.Decrypt(sealed)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != "+84912345678" {
		t.Fatalf("giải mã sai: %q", plain)
	}
}

func TestCipherNonceIsRandom(t *testing.T) {
	c, _ := NewCipher(bytes.Repeat([]byte{1}, KeySize))
	a, _ := c.Encrypt([]byte("+84912345678"))
	b, _ := c.Encrypt([]byte("+84912345678"))
	if bytes.Equal(a, b) {
		t.Fatal("hai lần mã hóa cùng plaintext phải cho ciphertext khác nhau")
	}
}

func TestCipherRejectsTamperAndWrongKey(t *testing.T) {
	c1, _ := NewCipher(bytes.Repeat([]byte{1}, KeySize))
	c2, _ := NewCipher(bytes.Repeat([]byte{2}, KeySize))
	sealed, _ := c1.Encrypt([]byte("+84912345678"))

	if _, err := c2.Decrypt(sealed); !errors.Is(err, ErrCiphertextInvalid) {
		t.Fatalf("sai khóa phải báo ErrCiphertextInvalid, nhận %v", err)
	}
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := c1.Decrypt(tampered); !errors.Is(err, ErrCiphertextInvalid) {
		t.Fatalf("ciphertext bị sửa phải báo lỗi, nhận %v", err)
	}
	if _, err := c1.Decrypt([]byte{1, 2, 3}); !errors.Is(err, ErrCiphertextInvalid) {
		t.Fatalf("dữ liệu quá ngắn phải báo lỗi, nhận %v", err)
	}
}

func TestNewCipherKeyLength(t *testing.T) {
	if _, err := NewCipher(make([]byte, 16)); err == nil {
		t.Fatal("khóa 16 byte phải bị từ chối")
	}
}

func TestBlindIndexDeterministicAndKeyed(t *testing.T) {
	b1, err := NewBlindIndexer(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := NewBlindIndexer(bytes.Repeat([]byte{8}, 32))

	i1 := b1.Index("+84912345678")
	if len(i1) != 32 {
		t.Fatalf("chỉ mục phải dài 32 byte, nhận %d", len(i1))
	}
	if !bytes.Equal(i1, b1.Index("+84912345678")) {
		t.Fatal("cùng SĐT và cùng khóa phải cho cùng chỉ mục")
	}
	if bytes.Equal(i1, b1.Index("+84912345679")) {
		t.Fatal("SĐT khác phải cho chỉ mục khác")
	}
	if bytes.Equal(i1, b2.Index("+84912345678")) {
		t.Fatal("khóa khác phải cho chỉ mục khác")
	}
}

func TestBlindIndexRejectsShortKey(t *testing.T) {
	if _, err := NewBlindIndexer(make([]byte, 16)); err == nil {
		t.Fatal("khóa HMAC ngắn phải bị từ chối")
	}
}

func TestMasker(t *testing.T) {
	def, err := NewMasker(0, 0, DefaultMask)
	if err != nil {
		t.Fatal(err)
	}
	if got := def.Apply("+84912345678"); got != "*****" {
		t.Fatalf("mặc định phải ẩn hết, nhận %q", got)
	}

	partial, err := NewMasker(3, 3, "*****")
	if err != nil {
		t.Fatal(err)
	}
	if got := partial.Apply("+84912345678"); got != "+84*****678" {
		t.Fatalf("che một phần sai: %q", got)
	}

	tooLong, _ := NewMasker(20, 20, "*")
	if got := tooLong.Apply("+84912345678"); got != "*" {
		t.Fatalf("khi phần giữ lại chiếm hết số phải chỉ trả Mask, nhận %q", got)
	}
}

func TestNewMaskerValidation(t *testing.T) {
	if _, err := NewMasker(-1, 0, "*"); err == nil {
		t.Fatal("số âm phải bị từ chối")
	}
	if _, err := NewMasker(0, 0, ""); err == nil {
		t.Fatal("chuỗi che rỗng phải bị từ chối")
	}
	if _, err := NewMasker(0, 0, "+84"); err == nil {
		t.Fatal("chuỗi che chứa chữ số hoặc + phải bị từ chối, tránh lộ SĐT")
	}
}
