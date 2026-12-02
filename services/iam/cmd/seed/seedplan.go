package main

import "fmt"

// accountSeed describes one account to create inside an org tree.
type accountSeed struct {
	Email      string
	FullName   string
	Level      int
	Department string
	// OrgPath is the ltree path of the node holding this account.
	OrgPath string
}

// nodeSeed describes one org node to create.
type nodeSeed struct {
	// Path is the ltree path of the node. Defaults to the root "t1".
	Path       string
	Name       string
	Department string
}

// treeSeed describes one org tree to create.
type treeSeed struct {
	Code string
	Name string
	CEO  accountSeed
	// Nodes are created in order, parents before children.
	Nodes []nodeSeed
	// Accounts are created after all nodes exist.
	Accounts []accountSeed
}

// seedPlan is the full set of demo data.
//
// The tree mirrors the 6-level structure of `yeucau.md` §2.2:
// CEO (L1) > Ban (L2) > Phong (L3) > Nhom (L4) > Nhan vien (L5, L6).
type seedPlan []treeSeed

// printAccounts renders the created accounts so the operator can log in with them.
func (p seedPlan) printAccounts() {
	for _, tree := range p {
		fmt.Printf("\nCay %s (%s)\n", tree.Name, tree.Code)
		fmt.Printf("  %-28s %-24s %-4s %-14s %s\n", "EMAIL", "HO TEN", "CAP", "BO PHAN", "DUONG DAN")
		fmt.Printf("  %-28s %-24s %-4s %-14s %s\n", tree.CEO.Email, tree.CEO.FullName,
			fmt.Sprintf("L%d", tree.CEO.Level), tree.CEO.Department, "t1")
		for _, acc := range tree.Accounts {
			fmt.Printf("  %-28s %-24s %-4s %-14s %s\n", acc.Email, acc.FullName,
				fmt.Sprintf("L%d", acc.Level), acc.Department, acc.OrgPath)
		}
	}
}
