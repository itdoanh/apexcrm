package password

import (
	"errors"
	"strings"
	"testing"
)

// TestHashDungDinhDangPHC kiem tra chuoi hash sinh ra dung chuan PHC cua argon2id.
//
// Dinh dang nay quan trong vi no luu ca tham so bam vao trong chuoi hash: khi
// tang tham so argon2id sau nay, mat khau cu van kiem tra duoc bang dung tham
// so da dung khi bam.
func TestHashDungDinhDangPHC(t *testing.T) {
	hash, err := Hash("mat-khau-deu-tien-12")
	if err != nil {
		t.Fatalf("Hash loi: %v", err)
	}

	parts := strings.Split(hash, "$")
	if len(parts) != 6 {
		t.Fatalf("chuoi hash phai co 6 phan, nhan %d: %q", len(parts), hash)
	}
	if parts[0] != "" {
		t.Errorf("phan dau phai rong, nhan %q", parts[0])
	}
	if parts[1] != "argon2id" {
		t.Errorf("thuat toan phai la argon2id, nhan %q", parts[1])
	}
	if parts[2] != "v=19" {
		t.Errorf("phien ban phai la v=19, nhan %q", parts[2])
	}
	if !strings.HasPrefix(parts[3], "m=") || !strings.Contains(parts[3], ",t=") || !strings.Contains(parts[3], ",p=") {
		t.Errorf("chuoi tham so khong dung chuan: %q", parts[3])
	}
}

// TestHashKhongDungBcrypt la bat bien bao ve quy tac cua he thong.
//
// Quy tac: mat khau luon luon duoc bam bang argon2id, khong dung bcrypt,
// scrypt, PBKDF2 hay MD5/SHA thuong (`.ai/skills/08-soat-loi-va-bao-mat.md`
// muc E). Test nay bat loi hoi quy khi nguoi khac sua doi ma.
func TestHashKhongDungBcrypt(t *testing.T) {
	hash, err := Hash("mat-khau-deu-tien-12")
	if err != nil {
		t.Fatalf("Hash loi: %v", err)
	}
	lower := strings.ToLower(hash)
	for _, cam := range []string{"bcrypt", "$2a$", "$2b$", "$2y$", "scrypt", "pbkdf2", "sha256", "sha1", "md5"} {
		if strings.Contains(lower, cam) {
			t.Errorf("chuoi hash khong duoc chua %q: %q", cam, hash)
		}
	}
}

// TestHashSinhSaltMoiMoiLan kiem tra hai lan bam cung mot mat khau cho hai
// chuoi khac nhau.
//
// Neu salt bi dung lai, hai tai khoan cung mat khau se co cung hash, va khi
// bi lo database thi ket qua so sanh cheo mat khau se lo ra het tai khoan
// cung mat khau.
func TestHashSinhSaltMoiMoiLan(t *testing.T) {
	const matKhau = "mat-khau-deu-tien-12"
	first, err := Hash(matKhau)
	if err != nil {
		t.Fatalf("Hash loi: %v", err)
	}
	second, err := Hash(matKhau)
	if err != nil {
		t.Fatalf("Hash loi: %v", err)
	}
	if first == second {
		t.Error("hai lan bam cung mat khau phai cho hai chuoi khac nhau")
	}
}

// TestVerifyChinhXac kiem tra mat khau dung thi xac nhan thanh cong.
func TestVerifyChinhXac(t *testing.T) {
	const matKhau = "mat-khau-deu-tien-12"
	hash, err := Hash(matKhau)
	if err != nil {
		t.Fatalf("Hash loi: %v", err)
	}

	ok, err := Verify(matKhau, hash)
	if err != nil {
		t.Fatalf("Verify loi: %v", err)
	}
	if !ok {
		t.Error("mat khau dung phai xac nhan thanh cong")
	}
}

// TestVerifySaiMatKhau kiem tra mat khau sai thi xac nhan that bai.
func TestVerifySaiMatKhau(t *testing.T) {
	hash, err := Hash("mat-khau-deu-tien-12")
	if err != nil {
		t.Fatalf("Hash loi: %v", err)
	}

	ok, err := Verify("mat-khau-sai-khong-12", hash)
	if err != nil {
		t.Fatalf("Verify loi: %v", err)
	}
	if ok {
		t.Error("mat khau sai phai bi tu choi")
	}
}

// TestVerifyChuoiHashHong kiem tra chuoi hash khong hop le bi tu choi.
//
// Trong do quan trong nhat: hash cu dung bcrypt phai bi tu choi, khong duoc
// am tham coi la hop le.
func TestVerifyChuoiHashHong(t *testing.T) {
	truongHop := []struct {
		ten  string
		hash string
	}{
		{"chuoi rong", ""},
		{"khong phai PHC", "khong-phai-chuoi-hash"},
		{"thuat toan la bcrypt", "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"},
		{"phien ban sai", "$argon2id$v=16$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$hash"},
		{"thieu phan", "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA"},
		{"salt khong phai base32", "$argon2id$v=19$m=65536,t=3,p=4$!!!$hash"},
	}
	for _, tc := range truongHop {
		_, err := Verify("mat-khau-deu-tien-12", tc.hash)
		if err == nil {
			t.Errorf("%s phai bao loi", tc.ten)
		}
	}
}

// TestVerifyHashBCryptBiTuChoi kiem tra rieng truong hop hash bcrypt.
//
// Day la truong hop phai bao ve: neu mot tai khoan duoc tao tu he thong cu
// (dung bcrypt), thi he thong moi phai tu choi no, chu khong duoc coi la
// mat khau hop le.
func TestVerifyHashBCryptBiTuChoi(t *testing.T) {
	const bcryptHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	_, err := Verify("mat-khau-deu-tien-12", bcryptHash)
	if err == nil {
		t.Fatal("hash bcrypt phai bi tu choi")
	}
	if !errors.Is(err, ErrAlgorithmMismatch) {
		t.Errorf("loi phai la ErrAlgorithmMismatch, nhan %v", err)
	}
}

// TestHashTuChoiMatKhauNgan kiem tra mat khau ngan bi tu choi truoc khi bam.
//
// argon2id chi lam cham viec do mat khau, khong lam mat khau yeu manh len.
// Nen do dai phai duoc kiem tra o bien.
func TestHashTuChoiMatKhauNgan(t *testing.T) {
	_, err := Hash("ngan")
	if !errors.Is(err, ErrPasswordTooShort) {
		t.Errorf("mat khau ngan phai bao loi ErrPasswordTooShort, nhan %v", err)
	}
}

// TestHashTuChoiMatKhauDai kiem tra mat khau qua dai bi tu choi.
//
// Mot mat khau 1 MiB se toi 64 MiB bo nho moi lan bam, nen can gioi han tren.
func TestHashTuChoiMatKhauDai(t *testing.T) {
	_, err := Hash(strings.Repeat("a", MaxPasswordLength+1))
	if !errors.Is(err, ErrPasswordTooLong) {
		t.Errorf("mat khau qua dai phai bao loi ErrPasswordTooLong, nhan %v", err)
	}
}

// TestNeedsRehash kiem tra chuoi hash theo tham so cu duoc bao la can bam lai.
func TestNeedsRehash(t *testing.T) {
	hash, err := Hash("mat-khau-deu-tien-12")
	if err != nil {
		t.Fatalf("Hash loi: %v", err)
	}

	can, err := NeedsRehash(hash)
	if err != nil {
		t.Fatalf("NeedsRehash loi: %v", err)
	}
	if can {
		t.Error("chuoi hash moi sinh ra khong can bam lai")
	}

	// Chuoi hash theo tham so yeu hon phai duoc bao la can bam lai.
	const cu = "$argon2id$v=19$m=8192,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$hash"
	can, err = NeedsRehash(cu)
	if err != nil {
		t.Fatalf("NeedsRehash loi: %v", err)
	}
	if !can {
		t.Error("chuoi hash theo tham so yeu hon phai can bam lai")
	}
}

// TestHashDungThamSoHienTai kiem tra tham so ghi trong chuoi hash dung bang
// tham so hang so trong ma.
func TestHashDungThamSoHienTai(t *testing.T) {
	hash, err := Hash("mat-khau-deu-tien-12")
	if err != nil {
		t.Fatalf("Hash loi: %v", err)
	}
	want := "m=65536,t=3,p=4"
	if !strings.Contains(hash, want) {
		t.Errorf("chuoi hash phai chua %q, nhan %q", want, hash)
	}
}
