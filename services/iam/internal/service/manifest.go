package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// BuildManifest dựng tài liệu quyền hiển thị cho người dùng.
//
// Theo docs/07 §4, manifest là nguồn sự thật cho menu và quyền ở tầng giao
// diện. Toàn bộ quy tắc nằm trong domain, không phân tán ở tầng transport.
func (s *Service) BuildManifest(ctx context.Context, userID string) (domain.Manifest, error) {
	var m domain.Manifest
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		user, err := tx.GetUser(ctx, userID, false)
		if err != nil {
			return err
		}
		if user.Status != domain.StatusActive {
			return fmt.Errorf("tài khoản không còn hoạt động: %w", domain.ErrForbidden)
		}

		// Phân quyền ba tầng: toàn cây, nút tổ chức, tài khoản.
		//
		// Quyền mặc định theo cấp bậc là tầng thấp nhất. Tầng nút ghi đè
		// theo đường đi từ gốc xuống (nút gần nhất thắng), và tầng tài
		// khoản thắng tất cả.
		effective, err := s.resolveCapabilities(ctx, tx, user)
		if err != nil {
			return err
		}
		caps := effective.Capabilities
		portal := domain.PortalFor(user.Level, user.DepartmentFunction)

		// Cờ tính năng cấp hệ thống là nguồn sự thật chung cho mọi người.
		systemFlags, err := tx.SystemFeatureFlags(ctx)
		if err != nil {
			return err
		}
		flags := make(map[string]bool, len(domain.FeatureKeys))
		for _, key := range domain.FeatureKeys {
			flags[key] = systemFlags[key]
		}

		// Cờ theo nút tổ chức dùng cơ chế bật tắt kép: quản trị hệ thống bật
		// và cấp quản lý tương ứng bật thì mới mở.
		if user.OrgNodeID != 0 {
			nodeFlags, err := tx.NodeFeatureFlags(ctx, user.OrgNodeID)
			if err != nil {
				return err
			}
			for key, f := range nodeFlags {
				if f.IsEnabled() {
					flags[key] = true
				}
			}
		}

		m = domain.Manifest{
			Portal: portal,
			User: domain.ManifestUser{
				ID:                 user.ID,
				Level:              user.Level,
				LevelCode:          user.LevelCode,
				DepartmentFunction: user.DepartmentFunction,
				OrgPath:            user.OrgPath,
				EmployeeCode:       user.EmployeeCode,
				FullName:           user.FullName,
			},
			Navigation:   domain.NavigationFor(caps, portal),
			Permissions:  caps,
			FeatureFlags: flags,
			Density:      domain.DensityCompact,
		}
		return nil
	})
	if err != nil {
		return domain.Manifest{}, fmt.Errorf("dựng manifest phiên: %w", err)
	}
	return m, nil
}

// LookupDirectory tra cứu nhân sự theo mã nhân viên.
//
// Chỉ trả thông tin công khai trong tổ chức. Không trả SĐT, email hay
// google_sub, kể cả khi người gọi là quản lý cấp cao.
func (s *Service) LookupDirectory(ctx context.Context, employeeCode string) (domain.DirectoryEntry, error) {
	code := strings.ToUpper(strings.TrimSpace(employeeCode))
	if code == "" {
		return domain.DirectoryEntry{}, fmt.Errorf("mã nhân viên không được rỗng: %w", domain.ErrInvalidInput)
	}
	if len(code) > 32 {
		return domain.DirectoryEntry{}, fmt.Errorf("mã nhân viên tối đa 32 ký tự: %w", domain.ErrInvalidInput)
	}

	var entry domain.DirectoryEntry
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		e, err := tx.LookupDirectoryEntry(ctx, code)
		if err != nil {
			return err
		}
		entry = e
		return nil
	})
	if err != nil {
		return domain.DirectoryEntry{}, fmt.Errorf("tra cứu danh bạ: %w", err)
	}
	return entry, nil
}

// SetSystemFeatureFlag bật hoặc tắt một cờ tính năng cấp hệ thống.
//
// Chỉ CEO hoặc HR của cây được thay đổi. Mọi thay đổi đều ghi nhật ký.
func (s *Service) SetSystemFeatureFlag(ctx context.Context, actorID, key string, enabled bool) error {
	if !domain.IsValidFeatureKey(key) {
		return fmt.Errorf("khoá cờ tính năng không hợp lệ: %w", domain.ErrInvalidInput)
	}

	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, actorID)
		if err != nil {
			return err
		}
		if actor.Level != domain.MinLevel && actor.DepartmentFunction != domain.DepartmentHR {
			return fmt.Errorf("chỉ CEO hoặc HR được đổi cờ tính năng hệ thống: %w", domain.ErrForbidden)
		}
		if err := tx.SetSystemFeatureFlag(ctx, key, enabled, actor.ID); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, actor.ID, "SYSTEM_FEATURE_FLAG_UPDATED", key, map[string]any{
			"enabled": enabled,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		return s.emit(ctx, tx, TopicFeatureFlagUpdated, actor.TreeID, map[string]any{
			"feature_key": key,
			"scope":       "system",
			"enabled":     enabled,
		})
	})
	if err != nil {
		return fmt.Errorf("đổi cờ tính năng hệ thống: %w", err)
	}
	return nil
}

// SetNodeFeatureFlag bật hoặc tắt một cờ tính năng của nút tổ chức.
//
// byAdmin phân biệt thao tác của System Admin với thao tác của cấp quản lý:
// System Admin bật quyền cho cấp/nhánh, cấp quản lý tương ứng mới kích hoạt.
// Cấp quản lý chỉ được thao tác trên nút nằm trong nhánh của mình.
func (s *Service) SetNodeFeatureFlag(ctx context.Context, actorID string, nodeID int64, key string, byAdmin, enabled bool) error {
	if !domain.IsValidFeatureKey(key) {
		return fmt.Errorf("khoá cờ tính năng không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if nodeID <= 0 {
		return fmt.Errorf("mã nút tổ chức không hợp lệ: %w", domain.ErrInvalidInput)
	}

	err := s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, actorID)
		if err != nil {
			return err
		}
		node, err := tx.GetNode(ctx, nodeID)
		if err != nil {
			return err
		}
		if node.TreeID != actor.TreeID {
			return fmt.Errorf("nút thuộc cây khác: %w", domain.ErrForbidden)
		}

		if byAdmin {
			// System Admin: CEO hoặc HR.
			if actor.Level != domain.MinLevel && actor.DepartmentFunction != domain.DepartmentHR {
				return fmt.Errorf("chỉ CEO hoặc HR được bật cờ tính năng cho nhánh: %w", domain.ErrForbidden)
			}
		} else {
			// Cấp quản lý: phải là cấp quản lý của chính nút hoặc tổ tiên của nó.
			if !domain.IsAncestorPath(actor.OrgPath, node.OrgPath) {
				return fmt.Errorf("nút nằm ngoài nhánh quản lý: %w", domain.ErrForbidden)
			}
		}

		if err := tx.SetNodeFeatureFlag(ctx, nodeID, key, byAdmin, enabled); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, actor.ID, "NODE_FEATURE_FLAG_UPDATED", key, map[string]any{
			"org_node_id": nodeID,
			"org_path":    node.OrgPath,
			"enabled":     enabled,
			"by_admin":    byAdmin,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		return s.emit(ctx, tx, TopicFeatureFlagUpdated, actor.TreeID, map[string]any{
			"feature_key": key,
			"scope":       "org_node",
			"org_node_id": nodeID,
			"org_path":    node.OrgPath,
			"enabled":     enabled,
			"by_admin":    byAdmin,
		})
	})
	if err != nil {
		return fmt.Errorf("đổi cờ tính năng của nút: %w", err)
	}
	return nil
}
