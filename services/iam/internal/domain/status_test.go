package domain

import (
	"errors"
	"testing"
)

func TestValidateTransition_ChiChoPhepCacChuyenDoiHopLe(t *testing.T) {
	hopLe := [][2]Status{
		{StatusNew, StatusPendingDeptApproval},
		{StatusNew, StatusActive},
		{StatusPendingDeptApproval, StatusPendingHRApproval},
		{StatusPendingDeptApproval, StatusActive},
		{StatusPendingHRApproval, StatusActive},
		{StatusActive, StatusInactive},
		{StatusInactive, StatusActive},
	}
	for _, c := range hopLe {
		if err := ValidateTransition(c[0], c[1]); err != nil {
			t.Errorf("%s -> %s phải hợp lệ, nhận lỗi: %v", c[0], c[1], err)
		}
	}
}

func TestValidateTransition_TuChoiChuyenDoiBiCam(t *testing.T) {
	biCam := [][2]Status{
		{StatusPendingDeptApproval, StatusInactive},
		{StatusPendingHRApproval, StatusPendingDeptApproval},
		{StatusActive, StatusNew},
		{StatusActive, StatusActive},
		{StatusNew, StatusInactive},
	}
	for _, c := range biCam {
		err := ValidateTransition(c[0], c[1])
		if !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s -> %s phải bị từ chối với ErrInvalidTransition, nhận: %v", c[0], c[1], err)
		}
	}
}

func TestIsValidLevel(t *testing.T) {
	cases := map[int]bool{0: false, 1: true, 4: true, 6: true, 7: false}
	for level, want := range cases {
		if got := IsValidLevel(level); got != want {
			t.Errorf("IsValidLevel(%d) = %v, muốn %v", level, got, want)
		}
	}
}

func TestCanManage_ChiCapMotToBon(t *testing.T) {
	cases := map[int]bool{1: true, 4: true, 5: false, 6: false}
	for level, want := range cases {
		if got := CanManage(level); got != want {
			t.Errorf("CanManage(%d) = %v, muốn %v", level, got, want)
		}
	}
}

func TestIsAncestorPath_KhongNhamNhanhGanGiong(t *testing.T) {
	cases := []struct {
		ancestor, path string
		want           bool
	}{
		{"t1.d2", "t1.d2", true},
		{"t1.d2", "t1.d2.b3", true},
		{"t1.d2", "t1.d20", false},
		{"t1.d2", "t1.h3", false},
		{"t1.d2.b3", "t1.d2", false},
		{"", "t1", false},
	}
	for _, c := range cases {
		if got := IsAncestorPath(c.ancestor, c.path); got != c.want {
			t.Errorf("IsAncestorPath(%q, %q) = %v, muốn %v", c.ancestor, c.path, got, c.want)
		}
	}
}

func TestIsValidOrgPath(t *testing.T) {
	cases := map[string]bool{
		"t1":        true,
		"t1.d2.b_3": true,
		"":          false,
		"t1..d2":    false,
		"T1":        false,
		"t1-d2":     false,
	}
	for path, want := range cases {
		if got := IsValidOrgPath(path); got != want {
			t.Errorf("IsValidOrgPath(%q) = %v, muốn %v", path, got, want)
		}
	}
}
