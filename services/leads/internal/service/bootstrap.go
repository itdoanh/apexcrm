package service

import (
	"context"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// SystemActor là người dùng hệ thống dùng cho các thao tác tự động lúc khởi
// động dịch vụ.
//
// `yeucau.md` §3.4.B yêu cầu danh mục trạng thái mặc định và §3.4.C yêu cầu luật
// SLA mặc định phải có sẵn. Các thao tác này không do một người dùng thật thực
// hiện, nên dùng một mã người dùng hệ thống cố định.
//
// Mã này là UUID hợp lệ để vượt qua kiểm tra `Authorize`, và cấp bậc 1 để được
// phép cấu hình danh mục toàn hệ thống.
const SystemUserID = "00000000-0000-4000-8000-000000000001"

// SystemActor trả về người dùng hệ thống cho thao tác tự động.
//
// Đường dẫn tổ chức là `he_thong` vì danh mục trạng thái và luật SLA có hiệu lực
// toàn hệ thống, không thuộc cây tổ chức nào.
func SystemActor() domain.Actor {
	return domain.Actor{
		UserID:             SystemUserID,
		TreeID:             1,
		OrgNodeID:          1,
		OrgPath:            "he_thong",
		Level:              1,
		DepartmentFunction: "ADMIN_OFFICE",
	}
}

// Bootstrap chèn dữ liệu danh mục mặc định vào lúc khởi động dịch vụ.
//
// Hàm này là idempotent: chạy lại nhiều lần cũng không ghi đè cấu hình của Admin.
// Trả về số trạng thái và số luật SLA đã chèn để lớp trên ghi log.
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
