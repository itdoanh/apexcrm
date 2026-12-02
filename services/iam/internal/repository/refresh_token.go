package repository

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// InsertRefreshToken luu mot refresh token moi.
//
// Luu hash chu khong luu secret: bi lo database cung khong dung lai duoc
// refresh token.
func (t *txStore) InsertRefreshToken(ctx context.Context, tok domain.RefreshToken) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, family_id, device_id, token_hash, token_version,
		                            expires_at, user_agent, ip_address, created_at)
		 VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9)`,
		tok.UserID, tok.FamilyID, tok.DeviceID, tok.TokenHash, tok.TokenVersion,
		tok.ExpiresAt, tok.UserAgent, tok.IPAddress, tok.CreatedAt,
	)
	return mapErr("luu refresh token", err)
}

const refreshTokenColumns = `id::text, user_id::text, family_id::text, device_id, token_hash,
	token_version, expires_at, used_at, revoked_at, COALESCE(user_agent, ''),
	COALESCE(ip_address, ''), created_at`

// GetRefreshTokenByHash doc refresh token theo hash cua secret.
func (t *txStore) GetRefreshTokenByHash(ctx context.Context, hash string, lock bool) (domain.RefreshToken, error) {
	query := `SELECT ` + refreshTokenColumns + ` FROM refresh_tokens WHERE token_hash = $1`
	if lock {
		query += ` FOR UPDATE`
	}
	var tok domain.RefreshToken
	var usedAt, revokedAt *time.Time
	err := t.tx.QueryRow(ctx, query, hash).Scan(
		&tok.ID, &tok.UserID, &tok.FamilyID, &tok.DeviceID, &tok.TokenHash,
		&tok.TokenVersion, &tok.ExpiresAt, &usedAt, &revokedAt, &tok.UserAgent,
		&tok.IPAddress, &tok.CreatedAt,
	)
	if err != nil {
		return tok, mapErr("doc refresh token", err)
	}
	if usedAt != nil {
		tok.UsedAt = *usedAt
	}
	if revokedAt != nil {
		tok.RevokedAt = *revokedAt
	}
	return tok, nil
}

// MarkRefreshTokenUsed danh dau token da dung va tro toi dong thay the.
//
// `replacedByHash` duoc dung de tim dong thay the, roi gan `replaced_by` khi
// dong thay the da duoc insert trong cung transaction.
func (t *txStore) MarkRefreshTokenUsed(ctx context.Context, id, replacedByHash string, now time.Time) error {
	tag, err := t.tx.Exec(ctx,
		`UPDATE refresh_tokens SET used_at = $2
		 WHERE id = $1::uuid AND used_at IS NULL`,
		id, now,
	)
	if err != nil {
		return mapErr("danh dau refresh token da dung", err)
	}
	if tag.RowsAffected() == 0 {
		// Token da duoc dung truoc do trong mot transaction khac.
		return domain.ErrConflict
	}
	// Tro toi dong thay the. Loi o day khong lam that bai thao tac xoay vong:
	// token da duoc danh dau la da dung, nghien thu hoi phien la dung.
	_, err = t.tx.Exec(ctx,
		`UPDATE refresh_tokens SET replaced_by = replacement.id
		 FROM refresh_tokens replacement
		 WHERE replacement.token_hash = $2 AND refresh_tokens.id = $1::uuid`,
		id, replacedByHash,
	)
	return mapErr("tro toi refresh token thay the", err)
}

// RevokeRefreshTokenFamily thu hoi tat ca token trong mot family.
//
// Token da dung truoc do cung bi thu hoi: neu refresh token bi copy, ke ca
// token moi ban ra cung khong nen duoc dung.
func (t *txStore) RevokeRefreshTokenFamily(ctx context.Context, familyID string, now time.Time) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = $2
		 WHERE family_id = $1::uuid AND revoked_at IS NULL`,
		familyID, now,
	)
	return mapErr("thu hoi ho phien refresh token", err)
}

// RevokeRefreshTokensByUser thu hoi moi refresh token cua mot nguoi dung.
func (t *txStore) RevokeRefreshTokensByUser(ctx context.Context, userID string, now time.Time) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = $2
		 WHERE user_id = $1::uuid AND revoked_at IS NULL`,
		userID, now,
	)
	return mapErr("thu hoi refresh token cua nguoi dung", err)
}
