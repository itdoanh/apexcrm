package domain

import "testing"

// TestResolveCategoryFilter_ChapNhanMaDanhMucChuan kiểm tra tham số lọc theo
// mã danh mục chuẩn vẫn chạy đúng như trước.
func TestResolveCategoryFilter_ChapNhanMaDanhMucChuan(t *testing.T) {
	for _, c := range []string{
		CategorySystemGlobal,
		CategorySystemMaintenance,
		CategoryCompanyAnnouncement,
		CategoryDataDistribution,
		CategoryPayrollCommission,
		CategoryHRApproval,
		CategorySLACompliance,
	} {
		got, err := ResolveCategoryFilter(c)
		if err != nil {
			t.Fatalf("danh mục %q phải hợp lệ: %v", c, err)
		}
		if len(got) != 1 || got[0] != c {
			t.Fatalf("danh mục %q: mong đợi [%q], nhận %v", c, c, got)
		}
	}
}

// TestResolveCategoryFilter_ChapNhanTenNhom kiểm tra tên nhóm rút gọn mà bộ
// đếm chưa đọc trả về cũng lọc được.
//
// Đây là lỗi đã gặp thật: giao diện gửi khoá nhóm (`data`, `hr_sla`…) làm
// tham số `category`, backend chỉ nhận mã danh mục chuẩn nên trả 400.
func TestResolveCategoryFilter_ChapNhanTenNhom(t *testing.T) {
	cases := map[string][]string{
		CategoryGroupData:    {CategoryDataDistribution},
		CategoryGroupPayroll: {CategoryPayrollCommission},
		CategoryGroupCompany: {CategoryCompanyAnnouncement},
		CategoryGroupSystem:  {CategorySystemGlobal, CategorySystemMaintenance},
		CategoryGroupHRSLA:   {CategoryHRApproval, CategorySLACompliance},
		"DATA":               {CategoryDataDistribution},
		"  data  ":           {CategoryDataDistribution},
		"HR_SLA":             {CategoryHRApproval, CategorySLACompliance},
	}
	for raw, want := range cases {
		got, err := ResolveCategoryFilter(raw)
		if err != nil {
			t.Fatalf("tham số %q phải hợp lệ: %v", raw, err)
		}
		if len(got) != len(want) {
			t.Fatalf("tham số %q: mong đợi %v, nhận %v", raw, want, got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("tham số %q: mong đợi %v, nhận %v", raw, want, got)
			}
		}
	}
}

// TestResolveCategoryFilter_ThamSoRongKhongLoc kiểm tra tham số rỗng nghĩa là
// không lọc, trả về danh sách rỗng chứ không phải lỗi.
func TestResolveCategoryFilter_ThamSoRongKhongLoc(t *testing.T) {
	got, err := ResolveCategoryFilter("")
	if err != nil {
		t.Fatalf("tham số rỗng không được lỗi: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("tham số rỗng phải không lọc, nhận %v", got)
	}
}

// TestResolveCategoryFilter_TuChoiDanhMucLai kiểm tra tham số vô nghĩa bị từ
// chối thay vì âm thầm bỏ qua (bỏ qua sẽ khiến người dùng tưởng đang lọc).
func TestResolveCategoryFilter_TuChoiDanhMucLai(t *testing.T) {
	for _, raw := range []string{"khong_ton_tai", "SLA", "DATA_DISTRIB"} {
		if _, err := ResolveCategoryFilter(raw); err == nil {
			t.Fatalf("tham số %q phải bị từ chối", raw)
		}
	}
}

// TestCategoriesForGroup_PhuTongMoiDanhMuc kiem tra moi danh muc chuan deu
// thuoc mot nhom, va khong danh muc nao thuoc hai nhom.
//
// Day la tinh chat khop don vi: moi danh muc chi duoc dem vao mot cot bo dem.
func TestCategoriesForGroup_PhuTongMoiDanhMuc(t *testing.T) {
	seen := map[string]string{}
	for _, g := range CategoryGroups {
		for _, c := range CategoriesForGroup(g) {
			if prev, ok := seen[c]; ok {
				t.Fatalf("danh mục %q thuoc ca %q va %q", c, prev, g)
			}
			seen[c] = g
		}
	}
	want := []string{
		CategorySystemGlobal,
		CategorySystemMaintenance,
		CategoryCompanyAnnouncement,
		CategoryDataDistribution,
		CategoryPayrollCommission,
		CategoryHRApproval,
		CategorySLACompliance,
	}
	if len(seen) != len(want) {
		t.Fatalf("phu %d danh muc, mong doi %d", len(seen), len(want))
	}
	for _, c := range want {
		if _, ok := seen[c]; !ok {
			t.Fatalf("danh muc %q khong thuoc nhom nao", c)
		}
	}
}

// TestGroupForCategory_ChieuNguocCuaCategoriesForGroup kiem tra hai ham
// chieu nguoc nhau: danh muc thuoc nhom nao thi CountForGroup va
// CategoriesForGroup cung phai tro ve nhom do.
func TestGroupForCategory_ChieuNguocCuaCategoriesForGroup(t *testing.T) {
	for _, g := range CategoryGroups {
		for _, c := range CategoriesForGroup(g) {
			if got := GroupForCategory(c); got != g {
				t.Fatalf("danh muc %q: GroupForCategory tra ve %q, mong doi %q", c, got, g)
			}
		}
	}
}
