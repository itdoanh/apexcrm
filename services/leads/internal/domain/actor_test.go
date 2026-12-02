package domain

import "testing"

// TestSystemActorDuocPhepTrotiCayMau kiem tra ngoai le cua nguoi dung he thong.
//
// Cay 0 la cay mau chua danh muc trang thai va luat SLA mac dinh. Cac thao tac
// tu dong luc khoi dong dich vu nham vao cay mau nay, nen nguoi dung he thong
// phai duoc phep tro toi cay 0.
//
// Khach quan: moi tai khoan that deu phai thuoc mot cay to chuc co TreeID > 0.
func TestSystemActorDuocPhepTrotiCayMau(t *testing.T) {
	actor := Actor{
		UserID:             SystemUserID,
		TreeID:             TreeCatalogTemplateID,
		OrgPath:            "he_thong",
		Level:              1,
		DepartmentFunction: "ADMIN_OFFICE",
	}
	if err := actor.Authorize(); err != nil {
		t.Fatalf("nguoi dung he thong phai duoc phep troi toi cay mau: %v", err)
	}
}

// TestTaiKhoanThatKhongDuocTrotiCayMau kiem tra rang buoc cua nguoi dung that.
//
// Mot tai khoan that trong mot cay to chuc that (khong phai nguoi dung he thong)
// khong duoc phep troi toi cay mau. Neu bo qua rang buoc nay, mot tai khoan
// nghiep vu co the doc va ghi danh muc cua cay mau.
func TestTaiKhoanThatKhongDuocTrotiCayMau(t *testing.T) {
	actor := Actor{
		UserID:             "11111111-1111-4111-8111-111111111111",
		TreeID:             TreeCatalogTemplateID,
		OrgPath:            "he_thong",
		Level:              1,
		DepartmentFunction: "ADMIN_OFFICE",
	}
	if err := actor.Authorize(); err == nil {
		t.Fatal("tai khoan that khong duoc phep troi toi cay mau")
	}
}

// TestTreeIDAmPhaiBiTuChoi kiem tra rang buoc cua cay khong hop le.
//
// TreeID am la gia tri khong hop le: khong phai cay mau (0) va cung khong phai
// cay that (> 0).
func TestTreeIDAmPhaiBiTuChoi(t *testing.T) {
	actor := Actor{
		UserID:             SystemUserID,
		TreeID:             -1,
		OrgPath:            "he_thong",
		Level:              1,
		DepartmentFunction: "ADMIN_OFFICE",
	}
	if err := actor.Authorize(); err == nil {
		t.Fatal("cay am phai bi tu choi")
	}
}

// TestIsSystemActor phan biet nguoi dung he thong voi tai khoan that.
func TestIsSystemActor(t *testing.T) {
	if !IsSystemActor(Actor{UserID: SystemUserID}) {
		t.Fatal("nguoi dung he thong phai duoc nhan dien")
	}
	if IsSystemActor(Actor{UserID: "11111111-1111-4111-8111-111111111111"}) {
		t.Fatal("tai khoan that khong duoc coi la nguoi dung he thong")
	}
}
