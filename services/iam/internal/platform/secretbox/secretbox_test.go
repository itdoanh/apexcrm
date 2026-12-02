package secretbox

import (
	"bytes"
	"errors"
	"testing"
)

// TestEncryptDecryptRoundTrip kiem tra ma hoa roi giai ma duoc nguyen ban.
func TestEncryptDecryptRoundTrip(t *testing.T) {
	box, err := New(make([]byte, KeySize))
	if err != nil {
		t.Fatalf("New loi: %v", err)
	}
	plain := []byte("bi-mat-totp-can-ma-hoa")
	sealed, err := box.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt loi: %v", err)
	}
	got, err := box.Decrypt(sealed)
	if err != nil {
		t.Fatalf("Decrypt loi: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Errorf("giai ma khong khop: %q, mong doi %q", got, plain)
	}
}

// TestEncryptDungNonceMoi kiem tra hai lan ma hoa cung mot noi dung cho hai
// ket qua khac nhau.
//
// GCM voi cung nonce va cung khoa se lo khoa, nen nonce phai luon ngau nhien.
func TestEncryptDungNonceMoi(t *testing.T) {
	box, err := New(make([]byte, KeySize))
	if err != nil {
		t.Fatalf("New loi: %v", err)
	}
	first, err := box.Encrypt([]byte("noi dung giong nhau"))
	if err != nil {
		t.Fatalf("Encrypt loi: %v", err)
	}
	second, err := box.Encrypt([]byte("noi dung giong nhau"))
	if err != nil {
		t.Fatalf("Encrypt loi: %v", err)
	}
	if bytes.Equal(first, second) {
		t.Error("hai lan ma hoa cung noi dung phai cho ket qua khac nhau")
	}
}

// TestDecryptSaiKhoa kiem tra sai khoa thi giai ma that bai.
func TestDecryptSaiKhoa(t *testing.T) {
	first, err := New(make([]byte, KeySize))
	if err != nil {
		t.Fatalf("New loi: %v", err)
	}
	second, err := New(bytes.Repeat([]byte{1}, KeySize))
	if err != nil {
		t.Fatalf("New loi: %v", err)
	}
	sealed, err := first.Encrypt([]byte("bi mat"))
	if err != nil {
		t.Fatalf("Encrypt loi: %v", err)
	}
	_, err = second.Decrypt(sealed)
	if !errors.Is(err, ErrInvalidCiphertext) {
		t.Errorf("sai khoa phai bao loi ErrInvalidCiphertext, nhan %v", err)
	}
}

// TestDecryptDuLieuHong kiem tra du lieu bi sua doi thi giai ma that bai.
func TestDecryptDuLieuHong(t *testing.T) {
	box, err := New(make([]byte, KeySize))
	if err != nil {
		t.Fatalf("New loi: %v", err)
	}
	sealed, err := box.Encrypt([]byte("bi mat can bao ve"))
	if err != nil {
		t.Fatalf("Encrypt loi: %v", err)
	}
	sealed[len(sealed)-1] ^= 0xff
	_, err = box.Decrypt(sealed)
	if !errors.Is(err, ErrInvalidCiphertext) {
		t.Errorf("du lieu hong phai bao loi ErrInvalidCiphertext, nhan %v", err)
	}
}

// TestDecryptDuLieuQuaNgan kiem tra du lieu ngan hon nonce + tag bi tu choi.
func TestDecryptDuLieuQuaNgan(t *testing.T) {
	box, err := New(make([]byte, KeySize))
	if err != nil {
		t.Fatalf("New loi: %v", err)
	}
	_, err = box.Decrypt([]byte{1, 2, 3})
	if !errors.Is(err, ErrInvalidCiphertext) {
		t.Errorf("du lieu qua ngan phai bao loi, nhan %v", err)
	}
}

// TestNewTuChoiSaiDoDaiKhoa kiem tra khoa khong dung 32 byte bi tu choi.
func TestNewTuChoiSaiDoDaiKhoa(t *testing.T) {
	for _, size := range []int{0, 16, 31, 33, 64} {
		if _, err := New(make([]byte, size)); err == nil {
			t.Errorf("khoa %d byte phai bi tu choi", size)
		}
	}
}
