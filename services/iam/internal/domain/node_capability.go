package domain

// Cap quyen theo nut to chuc, co ke thua xuong cay.
//
// Yeu cau nguoi dung: quyen khong duoc suy luan tu cap bac mot cach cung,
// ma phai duoc cap tai tung nut to chuc. Cap tren bat quyen thi nut con ke
// thua; cap tren cung co the quyet dinh (tat) quyen cua cap duoi.
//
// Nguon su that: bang `org_node_capabilities` (migration 0011).

// Tac dong cua mot ban ghi cap quyen.
const (
	// CapabilityEffectGrant cap quyen cho nhanh cua nut.
	CapabilityEffectGrant = "GRANT"
	// CapabilityEffectDeny chan quyen cho nhanh cua nut, ke ca khi nut cha
	// da cap quyen do.
	CapabilityEffectDeny = "DENY"
)

// NodeCapability la mot ban ghi cap quyen gan voi mot nut to chuc.
type NodeCapability struct {
	// OrgNodeID la nut duoc cap quyen.
	OrgNodeID int64
	// Capability la ma quyen.
	Capability string
	// Effect la GRANT hay DENY.
	Effect string
	// GrantedByUserID la nguoi thao tac. Rong khi System Admin thao tac.
	GrantedByUserID string
}

// NodeCapabilityGrant la ket qua giai quyen cho mot nut: quyen nao dang
// hieu luc, quyen nao bi chan, va quyen nao duoc thua ke tu nut cha.
//
// Day la thu ma giao dien hien thi: quyen chua duoc cap thi an di, quyen
// duoc cap moi hien ra.
type NodeCapabilityGrant struct {
	// Capability la ma quyen.
	Capability string
	// Effect la tac dong cuoi cung tai nut nay.
	Effect string
	// Inherited la true khi tac dong den tu nut cha, false khi duoc gan
	// truc tiep tai nut nay.
	Inherited bool
	// SourceNodeID la nut da quyet dinh tac dong cuoi cung.
	SourceNodeID int64
}

// EffectiveCapabilities la tap quyen hieu luc cua mot nut.
type EffectiveCapabilities struct {
	// Grants la quyen hieu luc tai nut, da giai quyet ke thua.
	Grants []NodeCapabilityGrant
}

// IsGranted cho biet quyen co dang hieu luc tai nut hay khong.
//
// Quyen bi chan (DENY) tra ve false. Quyen chua tung duoc cap o dau cung tra
// ve false — dung theo yeu cau "an di, chi khi cap tren bat quyen thi moi co".
func (e EffectiveCapabilities) IsGranted(capability string) bool {
	for _, g := range e.Grants {
		if g.Capability == capability {
			return g.Effect == CapabilityEffectGrant
		}
	}
	return false
}

// GrantedCapabilities tra ve danh sach ma quyen dang hieu luc.
func (e EffectiveCapabilities) GrantedCapabilities() []string {
	ketQua := make([]string, 0, len(e.Grants))
	for _, g := range e.Grants {
		if g.Effect == CapabilityEffectGrant {
			ketQua = append(ketQua, g.Capability)
		}
	}
	return ketQua
}

// ResolveNodeCapabilities giai quyet quyen hieu luc cua mot nut tu chuoi
// cap quyen cua cac nut tren duong di tu goc toi nut dang xet.
//
// `pathGrants` la cac ban ghi cap quyen cua tung nut tren duong di, sap xep
// theo thu tu tu goc xuong (nut cha truoc, nut dang xet sau).
//
// Quy tac giai quyet:
//   - Duyet tu goc xuong. Moi ban ghi ghi de tac dong cua ban ghi truoc do cho
//     cung mot capability.
//   - Ban ghi gan nut dang xet nhat thang: do la cach cap tren quyet dinh
//     quyen cua cap duoi.
//   - Neu khong co ban ghi nao cho mot capability, quyen do khong hieu luc.
//
// Tham so `pathGrants` phai chua cac ban ghi cua NUT DANG XET va moi nut
// to tien cua no; neu thieu nut cha thi ke thua se dung o do.
func ResolveNodeCapabilities(pathGrants []NodeCapability) EffectiveCapabilities {
	// Ghi de theo capability: ban ghi sau ghi de ban ghi truoc.
	buoc := make(map[string]NodeCapabilityGrant, len(pathGrants))
	// Thu tu xuat hien dau tien de giu ket qua on dinh.
	thuTu := make([]string, 0, len(pathGrants))

	for _, r := range pathGrants {
		if _, daCo := buoc[r.Capability]; !daCo {
			thuTu = append(thuTu, r.Capability)
		}
		buoc[r.Capability] = NodeCapabilityGrant{
			Capability:   r.Capability,
			Effect:       r.Effect,
			Inherited:    true,
			SourceNodeID: r.OrgNodeID,
		}
	}

	grants := make([]NodeCapabilityGrant, 0, len(thuTu))
	for _, capability := range thuTu {
		grants = append(grants, buoc[capability])
	}

	return EffectiveCapabilities{Grants: grants}
}

// AllCapabilityCodes tra ve danh muc capability day du.
//
// Dung de giao dien hien thi du danh muc quyen, ke ca nhung quyen chua duoc
// cap o dau (de nguoi quan ly biet co quyen nao de bat).
func AllCapabilityCodes() []string {
	codes := make([]string, len(allCapabilities))
	copy(codes, allCapabilities)
	return codes
}

// IsValidCapabilityEffect kiem tra tac dong co hop le hay khong.
func IsValidCapabilityEffect(effect string) bool {
	return effect == CapabilityEffectGrant || effect == CapabilityEffectDeny
}
