package repository

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// InsertAdminRefreshToken lưu một refresh token của System Admin.
//
// Lưu hash chứ không lưu secret: bị lộ database cũng không dùng lại được
// refresh token.
func (t *txStore) InsertAdminRefreshToken(ctx context.Context, tok domain.AdminRefreshToken) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO admin_refresh_tokens (admin_id, family_id, device_id, token_hash, token_version,
		                                   expires_at, user_agent, ip_address, created_at)
		 VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9)`,
		tok.AdminID, tok.FamilyID, tok.DeviceID, tok.TokenHash, tok.TokenVersion,
		tok.ExpiresAt, tok.UserAgent, tok.IPAddress, tok.CreatedAt,
	)
	return mapErr("lưu refresh token quản trị", err)
}

const adminRefreshTokenColumns = `id::text, admin_id::text, family_id::text, device_id, token_hash,
	token_version, expires_at, used_at, revoked_at, COALESCE(user_agent, ''),
	COALESCE(ip_address, ''), created_at`

// GetAdminRefreshTokenByHash đọc refresh token quản trị theo hash.
//
// Khi lock = true, dòng bị khóa đến hết transaction. Khoá là bắt buộc cho
// thao tác xoay vòng: hai request làm mới đồng thời không được cùng thay
// thế cùng một token.
func (t *txStore) GetAdminRefreshTokenByHash(ctx context.Context, hash string, lock bool) (domain.AdminRefreshToken, error) {
	query := `SELECT ` + adminRefreshTokenColumns + ` FROM admin_refresh_tokens WHERE token_hash = $1`
	if lock {
		query += ` FOR UPDATE`
	}
	var tok domain.AdminRefreshToken
	var usedAt, revokedAt *time.Time
	err := t.tx.QueryRow(ctx, query, hash).Scan(
		&tok.ID, &tok.AdminID, &tok.FamilyID, &tok.DeviceID, &tok.TokenHash,
		&tok.TokenVersion, &tok.ExpiresAt, &usedAt, &revokedAt, &tok.UserAgent,
		&tok.IPAddress, &tok.CreatedAt,
	)
	if err != nil {
		return tok, mapErr("đọc refresh token quản trị", err)
	}
	if usedAt != nil {
		tok.UsedAt = *usedAt
	}
	if revokedAt != nil {
		tok.RevokedAt = *revokedAt
	}
	return tok, nil
}

// MarkAdminRefreshTokenUsed đánh dấu token quản trị đã dùng và trỏ tới
// dòng thay thế.
func (t *txStore) MarkAdminRefreshTokenUsed(ctx context.Context, id, replacedByHash string, now time.Time) error {
	tag, err := t.tx.Exec(ctx,
		`UPDATE admin_refresh_tokens SET used_at = $2
		  WHERE id = $1::uuid AND used_at IS NULL`,
		id, now,
	)
	if err != nil {
		return mapErr("đánh dấu refresh token quản trị đã dùng", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrConflict
	}
	_, err = t.tx.Exec(ctx,
		`UPDATE admin_refresh_tokens SET replaced_by = replacement.id
		 FROM admin_refresh_tokens replacement
		 WHERE replacement.token_hash = $2 AND admin_refresh_tokens.id = $1::uuid`,
		id, replacedByHash,
	)
	return mapErr("trỏ tới refresh token quản trị thay thế", err)
}

// RevokeAdminRefreshTokenFamily thu hồi cả họ phiên của một family.
//
// Dùng khi phát hiện dùng lại: refresh token bị copy thì cả chuỗi phải chết.
func (t *txStore) RevokeAdminRefreshTokenFamily(ctx context.Context, familyID string, now time.Time) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE admin_refresh_tokens SET revoked_at = $2
		  WHERE family_id = $1::uuid AND revoked_at IS NULL`,
		familyID, now,
	)
	return mapErr("thu hồi họ phiên refresh token quản trị", err)
}

// RevokeAdminRefreshTokensByAdmin thu hồi mọi refresh token của một tài
// khoản quản trị.
func (t *txStore) RevokeAdminRefreshTokensByAdmin(ctx context.Context, adminID string, now time.Time) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE admin_refresh_tokens SET revoked_at = $2
		  WHERE admin_id = $1::uuid AND revoked_at IS NULL`,
		adminID, now,
	)
	return mapErr("thu hồi refresh token quản trị", err)
}
