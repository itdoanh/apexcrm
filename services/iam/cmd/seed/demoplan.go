package main

// demoPlan là bộ dữ liệu mẫu để thử hệ thống.
//
// Cấu trúc cây bám theo 6 cấp của `yeucau.md` §2.2:
//
//	t1  CEO                          L1  EXECUTIVE
//	├── d2  Ban Kinh doanh            L2  SALES
//	│   ├── d3  Phòng Kinh doanh 1     L3  SALES
//	│   │   └── d4  Nhóm Kinh doanh 1  L4  SALES
//	│   │       └── d5  Nhóm Kinh doanh 2  L5 SALES
//	├── n4  Phòng Nhân sự            L3  HR
//	├── m4  Phòng Marketing           L3  MARKETING
//	└── v4  Khối Vận hành             L3  OPERATIONS
func demoPlan() seedPlan {
	return seedPlan{
		{
			Code: "APEX",
			Name: "Apex Fintech",
			CEO: accountSeed{
				Email:      "ceo@apex.test",
				FullName:   "Nguyen Van CEO",
				Level:      1,
				Department: "EXECUTIVE",
			},
			Nodes: []nodeSeed{
				{Path: "t1.d2", Name: "Ban Kinh doanh", Department: "SALES"},
				{Path: "t1.d2.d3", Name: "Phong Kinh doanh 1", Department: "SALES"},
				{Path: "t1.d2.d3.d4", Name: "Nhom Kinh doanh 1", Department: "SALES"},
				{Path: "t1.d2.d3.d4.d5", Name: "Nhom Kinh doanh 2", Department: "SALES"},
				{Path: "t1.n4", Name: "Phong Nhan su", Department: "HR"},
				{Path: "t1.m4", Name: "Phong Marketing", Department: "MARKETING"},
				{Path: "t1.v4", Name: "Khoi Van hanh", Department: "OPERATIONS"},
			},
			Accounts: []accountSeed{
				{
					Email:      "gd.kd@apex.test",
					FullName:   "Tran Thi Giam Doc KD",
					Level:      2,
					Department: "SALES",
					OrgPath:    "t1.d2",
				},
				{
					Email:      "truong.phong@apex.test",
					FullName:   "Le Van Truong Phong",
					Level:      3,
					Department: "SALES",
					OrgPath:    "t1.d2.d3",
				},
				{
					Email:      "truong.nhom@apex.test",
					FullName:   "Pham Thi Truong Nhom",
					Level:      4,
					Department: "SALES",
					OrgPath:    "t1.d2.d3.d4",
				},
				{
					Email:      "marketing@apex.test",
					FullName:   "Vuong Thi Marketing",
					Level:      3,
					Department: "MARKETING",
					OrgPath:    "t1.m4",
				},
				{
					Email:      "vanhanh@apex.test",
					FullName:   "Dang Van Van Hanh",
					Level:      3,
					Department: "OPERATIONS",
					OrgPath:    "t1.v4",
				},
				{
					Email:      "sale1@apex.test",
					FullName:   "Ngo Van Sale Mot",
					Level:      5,
					Department: "SALES",
					OrgPath:    "t1.d2.d3.d4.d5",
				},
				{
					Email:      "sale2@apex.test",
					FullName:   "Bui Thi Sale Hai",
					Level:      6,
					Department: "SALES",
					OrgPath:    "t1.d2.d3.d4",
				},
				// HR phai duoc tao CUOI CUNG.
				//
				// `yeucau.md` §2.3.3: ngay khi tai khoan dau tien co
				// `department_function = 'HR'` va cap <= 4 duoc kich hoat, cay
				// chuyen sang che do van hanh chuan. Tu luc do, moi tai khoan
				// moi phai qua buoc duyet cua HR, khong tao truc tiep duoc nua.
				{
					Email:      "hr@apex.test",
					FullName:   "Ho Thi Ha Nhan Su",
					Level:      3,
					Department: "HR",
					OrgPath:    "t1.n4",
				},
			},
		},
	}
}
