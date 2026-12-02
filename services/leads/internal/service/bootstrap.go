package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// SystemUserID là mã người dùng hệ thống dùng cho các thao tác tự động lúc khởi
// động dịch vụ.
//
// `yeucau.md` §3.4.B yêu cầu danh mục trạng thái mặc định và §3.4.C yêu cầu luật
// SLA mặc định phải có sẵn. Các thao tác này không do một người dùng thật thực
// hiện, nên dùng một mã người dùng hệ thống cố định.
//
// Mã này là UUID hợp lệ để vượt qua kiểm tra `Authorize`, và cấp bậc 1 để được
// phép cấu hình danh mục toàn hệ thống.
//
// Hằng số nằm ở tầng `domain` vì `Authorize` cần biết ngoại lệ này: người dùng
// hệ thống là ngoại lệ DUY NHẤT được phép trỏ tới cây mẫu (cây 0).
const SystemUserID = domain.SystemUserID

// TreeCatalogTemplateID là cây mẫu chứa bộ trạng thái và luật SLA mặc định.
//
// Từ migration 0015, mỗi cây tổ chức có bộ trạng thái và luật SLA riêng. Cây 0 là
// **bộ mẫu** của hệ thống: nơi lưu danh mục mặc định, và nơi sinh bản sao cho mỗi
// cây mới. Nó không phải một công ty thật.
const TreeCatalogTemplateID = domain.TreeCatalogTemplateID

// SystemActor trả về người dùng hệ thống cho thao tác tự động.
//
// Cây của người dùng hệ thống là cây mẫu (0), vì các thao tác tự động lúc khởi
// động nhắm vào bộ mẫu chứ không nhắm vào một công ty cụ thể. Đường dẫn tổ chức
// là `he_thong` vì người dùng này không thuộc cây nào.
func SystemActor() domain.Actor {
	return domain.Actor{
		UserID:             SystemUserID,
		TreeID:             TreeCatalogTemplateID,
		OrgNodeID:          1,
		OrgPath:            "he_thong",
		Level:              1,
		DepartmentFunction: "ADMIN_OFFICE",
	}
}

// Bootstrap chèn dữ liệu danh mục mặc định vào lúc khởi động dịch vụ.
//
// Hàm này là idempotent: chạy lại nhiều lần cūng không ghi đè cấu hình của Admin.
// Trả về số trạng thái và số luật SLA đã chèn để lớp trên ghi log.
//
// Chèn vào **cây mẫu** (tree 0). Mỗi cây thật nhận bản sao của bộ mẫu này qua
// `SyncTreeCatalog`, được gọi khi Admin tạo công ty mới.
func (s *Service) Bootstrap(ctx context.Context) (statusCount int, ruleCount int, err error) {
	actor := SystemActor()
	statusCount, err = s.SeedDefaultStatuses(ctx, actor)
	if err != nil {
		return 0, 0, fmt.Errorf("chèn danh mục trạng thái mặc định: %w", err)
	}
	ruleCount, err = s.SeedDefaultSlaRules(ctx, actor)
	if err != nil {
		return statusCount, 0, fmt.Errorf("chèn luật SLA mặc định: %w", err)
	}
	return statusCount, ruleCount, nil
}

// SyncTreeCatalog sinh bản sao danh mục trạng thái và luật SLA cho một cây mới.
//
// Mỗi cây tổ chức có bộ trạng thái và luật SLA riêng (migration 0015). Khi Admin
// tạo công ty mới, cây đó phải có ngay bộ danh mục riêng, nếu không nhân sự mới
// vào sẽ không có trạng thái nào dùng được.
//
// Hàm lấy bản sao từ **bộ mẫu** (cây 0) và chỉ chèn những mã trạng thái mà cây
// đích chưa có. Nhờ vậy:
//   - Cấu hình của Admin trên cây đích không bị ghi đè.
//   - Chạy lại nhiều lần vẫn cho kết quả như nhau.
//
// Trả về số trạng thái và số luật SLA đã sinh bản sao.
func (s *Service) SyncTreeCatalog(ctx context.Context, treeID int64) (statusCount int, ruleCount int, err error) {
	if treeID <= 0 {
		return 0, 0, fmt.Errorf("cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	now := s.now()
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		// Đọc bộ mẫu.
		templateStatuses, err := tx.ListStatuses(ctx, TreeCatalogTemplateID, true)
		if err != nil {
			return fmt.Errorf("đọc bộ mẫu trạng thái: %w", err)
		}
		templateRules, err := tx.ListSlaRules(ctx, TreeCatalogTemplateID, "", true)
		if err != nil {
			return fmt.Errorf("đọc bộ mẫu luật SLA: %w", err)
		}

		// Đọc danh mục hiện có của cây đích để biết mã nào đã có.
		existingStatuses, err := tx.ListStatuses(ctx, treeID, true)
		if err != nil {
			return fmt.Errorf("đọc danh mục trạng thái của cây: %w", err)
		}
		existingRules, err := tx.ListSlaRules(ctx, treeID, "", true)
		if err != nil {
			return fmt.Errorf("đọc danh mục luật SLA của cây: %w", err)
		}

		hasStatus := make(map[string]bool, len(existingStatuses))
		for _, st := range existingStatuses {
			hasStatus[st.Code] = true
		}
		hasRule := make(map[string]bool, len(existingRules))
		for _, r := range existingRules {
			// Khoá luật theo cặp (mã trạng thái, hành động) vì một trạng thái có
			// thể có nhiều luật, mỗi luật là một hành động khác nhau.
			hasRule[ruleKey(r)] = true
		}

		// Sinh bản sao trạng thái.
		for _, st := range templateStatuses {
			if hasStatus[st.Code] {
				continue
			}
			copied := st
			copied.ID = 0
			copied.TreeID = treeID
			copied.CreatedAt = now
			copied.UpdatedAt = now
			if _, err := tx.InsertStatus(ctx, copied); err != nil {
				// Trùng mã thì bỏ qua, không báo lỗi cả lô.
				if errors.Is(err, domain.ErrConflict) {
					continue
				}
				return fmt.Errorf("sinh bản sao trạng thái %s cho cây %d: %w", st.Code, treeID, err)
			}
			statusCount++
		}

		// Sinh bản sao luật SLA.
		for _, r := range templateRules {
			if hasRule[ruleKey(r)] {
				continue
			}
			copied := r
			copied.ID = 0
			copied.TreeID = treeID
			copied.CreatedAt = now
			copied.UpdatedAt = now
			if _, err := tx.InsertSlaRule(ctx, copied); err != nil {
				return fmt.Errorf("sinh bản sao luật SLA %s cho cây %d: %w", r.StatusCode, treeID, err)
			}
			ruleCount++
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return statusCount, ruleCount, nil
}

// ruleKey tạo khoá so sánh cho một luật SLA.
//
// Một trạng thái có thể có nhiều luật (mỗi luật là một hành động), nên khoá phải
// gồm cả hành động chứ không chỉ mã trạng thái.
func ruleKey(r domain.SlaRule) string {
	step := ""
	if r.CounterStep != nil {
		step = fmt.Sprintf("%d", *r.CounterStep)
	}
	return fmt.Sprintf("%s|%s|%s|%d", r.StatusCode, step, r.ActionType, r.DurationMinutes)
}
