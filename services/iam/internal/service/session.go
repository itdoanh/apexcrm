package service

import (
	"context"
	"fmt"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Quản lý phiên đăng nhập.
//
// `yeucau.md` §5.4 yêu cầu thu hồi token tức thì khi nhân sự nghỉ việc. Cơ
// chế đó dùng số thứ tự phiên (`token_version`): mỗi token mang giá trị
// `token_version` lúc phát, và Gateway từ chối token có giá trị nhỏ hơn giá
// trị đang hiệu lực.
//
// Đăng xuất dùng chính cơ chế đó: tăng `token_version` thêm 1 thì mọi token
// đang cầm trở nên không hợp lệ. Cách này không cần danh sách token đen, nên
// hoạt động cả với nhiều thiết bị đang đăng nhập.

// Logout thu hồi phiên hiện tại của người gọi.
//
// Hàm này tăng `token_version` trong PostgreSQL rồi đồng bộ bản sao lên
// Valkey. Nếu không đồng bộ được Valkey, nghiệp vụ vẫn thành công: nguồn sự
// thật nằm ở PostgreSQL và Gateway sẽ fail-open nếu không đọc được Valkey.
func (s *Service) Logout(ctx context.Context, actor domain.Actor) error {
	if err := actor.Authorize(); err != nil {
		return err
	}

	var newVersion int64
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		user, err := tx.GetUser(ctx, actor.UserID, true)
		if err != nil {
			return err
		}
		// Chỉ thu hồi được phiên của hồ sơ đang hoạt động. Hồ sơ đã nghỉ
		// việc thì token đã bị vô hiệu hoá từ trước, thao tác này vô nghĩa.
		if user.Status != domain.StatusActive {
			return fmt.Errorf("hồ sơ không ở trạng thái đang hoạt động: %w", domain.ErrConflict)
		}
		version, err := tx.BumpTokenVersion(ctx, actor.UserID)
		if err != nil {
			return err
		}
		newVersion = version
		return tx.InsertAudit(ctx, actor.UserID, "SESSION_LOGOUT", actor.UserID, map[string]any{
			"token_version": version,
		})
	})
	if err != nil {
		return fmt.Errorf("đăng xuất: %w", err)
	}
	s.syncTokenVersion(ctx, actor.UserID, newVersion)
	// Thu hồi refresh token của chính người đang đăng xuất.
	if err := s.ThuHoiRefreshTokenTheoUser(ctx, actor.UserID); err != nil {
		s.logger.Warn("không thu hồi được refresh token khi đăng xuất",
			"user_id", actor.UserID, "error", err)
	}
	return nil
}

// Refresh phát hành lại access token cho người đang đăng nhập.
//
// Hồ sơ phải còn ở trạng thái ACTIVE và số thứ tự phiên phải khớp với token
// đang cầm. Nếu không khớp thì token cũ đã bị thu hồi (đăng xuất, nghỉ việc)
// và người gọi phải đăng nhập lại.
func (s *Service) Refresh(ctx context.Context, actor domain.Actor, expectedTokenVersion int64) (domain.User, error) {
	if err := actor.Authorize(); err != nil {
		return domain.User{}, err
	}

	var user domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		found, err := tx.GetUser(ctx, actor.UserID, false)
		if err != nil {
			return err
		}
		if found.Status != domain.StatusActive {
			return fmt.Errorf("hồ sơ không ở trạng thái đang hoạt động: %w", domain.ErrForbidden)
		}
		// Token đang cầu đã bị thu hồi nếu số thứ tự phiên không khớp.
		if expectedTokenVersion > 0 && found.TokenVersion != expectedTokenVersion {
			return fmt.Errorf("phiên đã bị thu hồi, hãy đăng nhập lại: %w", domain.ErrForbidden)
		}
		user = found
		return nil
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("làm mới phiên: %w", err)
	}
	return user, nil
}
