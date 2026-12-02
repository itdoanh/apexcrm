package totp

import (
	"strings"
	"testing"
	"time"
)

// TestRFC6238Vector kiem tra Code() voi cac vector chuan cua RFC 6238 Appendix B.
//
// RFC 6228 đưa ra các mã OTP mẫu cho bí mật 20 byte "12345678901234567890" với
// các mốc thời gian cố định. Vector này đảm bảo cài đặt đúng thuật toán,
// không phải tự tính ra rồi tự so sánh.
func TestRFC6238Vector(t *testing.T) {
	const secretB32 = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	cases := []struct {
		secs int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	}
	for _, tc := range cases {
		got, err := Code(secretB32, time.Unix(tc.secs, 0).UTC())
		if err != nil {
			t.Fatalf("Code(%d) loi: %v", tc.secs, err)
		}
		if got != tc.want {
			t.Errorf("Code(%d) = %s, mong doi %s", tc.secs, got, tc.want)
		}
	}
}

// TestVerifyChapNhanMaDung kiem tra ma TOTP dung thi xac nhan thanh cong.
func TestVerifyChapNhanMaDung(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code, err := Code(secret, now)
	if err != nil {
		t.Fatalf("Code loi: %v", err)
	}

	ok, err := Verify(secret, code, now)
	if err != nil {
		t.Fatalf("Verify loi: %v", err)
	}
	if !ok {
		t.Error("ma TOTP dung phai duoc chap nhan")
	}
}

// TestVerifyChapNhanMaCacBuocLanCan kiem tra cua so 1 buoc truoc va 1 buoc sau.
//
// Day la tien ich can thiet de chong lech dong ho giua server va dien thoai
// nguoi dung, nhung khong mo rong qua 1 buoc vi moi buoc them la co hoi do
// ma tang them.
func TestVerifyChapNhanMaCacBuocLanCan(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, offset := range []int{-30, 30} {
		code, err := Code(secret, now.Add(time.Duration(offset)*time.Second))
		if err != nil {
			t.Fatalf("Code loi: %v", err)
		}
		ok, err := Verify(secret, code, now)
		if err != nil {
			t.Fatalf("Verify loi: %v", err)
		}
		if !ok {
			t.Errorf("ma cach %d giay phai duoc chap nhan", offset)
		}
	}
}

// TestVerifyTuChoiMaQuaCu kiem tra ma ngoai cua so bi tu choi.
func TestVerifyTuChoiMaQuaCu(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	oldCode, err := Code(secret, now.Add(-3*time.Minute))
	if err != nil {
		t.Fatalf("Code loi: %v", err)
	}

	ok, err := Verify(secret, oldCode, now)
	if err != nil {
		t.Fatalf("Verify loi: %v", err)
	}
	if ok {
		t.Error("ma cach qua 2 chu ky phai bi tu choi")
	}
}

// TestVerifyTuChoiMaSai kiem tra ma ngau nhien bi tu choi.
func TestVerifyTuChoiMaSai(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code, err := Code(secret, now)
	if err != nil {
		t.Fatalf("Code loi: %v", err)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "999999"
	}
	ok, err := Verify(secret, wrong, now)
	if err != nil {
		t.Fatalf("Verify loi: %v", err)
	}
	if ok {
		t.Error("ma sai phai bi tu choi")
	}
}

// TestVerifyTuChoiMaKhongCo6ChuSo kiem tra ma khong dung do dai bi tu choi.
func TestVerifyTuChoiMaKhongCo6ChuSo(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	for _, code := range []string{"", "12345", "1234567", "abcdef"} {
		ok, err := Verify(secret, code, time.Now())
		if err != nil {
			t.Fatalf("Verify loi: %v", err)
		}
		if ok {
			t.Errorf("ma %q khong dung 6 chu so phai bi tu choi", code)
		}
	}
}

// TestGenerateSecret kiem tra bí mat duoc sinh ngau nhien, ma hoa base32 va
// co do dai hop le.
func TestGenerateSecret(t *testing.T) {
	first, err := GenerateSecret()
	if err != nil {
		t.Fatalf("GenerateSecret loi: %v", err)
	}
	second, err := GenerateSecret()
	if err != nil {
		t.Fatalf("GenerateSecret loi: %v", err)
	}
	if first == second {
		t.Error("hai lan sinh bi mat phai khac nhau")
	}
	if len(first) < 32 {
		t.Errorf("bi mat qua ngan: %q", first)
	}
	if _, err := decodeSecret(first); err != nil {
		t.Errorf("bi mat sinh ra khong decode duoc: %v", err)
	}
}

// TestProvisioningURI kiem tra URI otpauth chua day du tham so de ung dung
// Authenticator quet ma QR.
func TestProvisioningURI(t *testing.T) {
	uri := ProvisioningURI("Apex Fintech", "admin@apex.test", "JBSWY3DPEHPK3PXP")
	for _, want := range []string{
		"otpauth://totp/",
		"secret=JBSWY3DPEHPK3PXP",
		"issuer=Apex+Fintech",
		"algorithm=SHA1",
		"digits=6",
		"period=30",
	} {
		if !strings.Contains(uri, want) {
			t.Errorf("URI thieu %q: %s", want, uri)
		}
	}
}
