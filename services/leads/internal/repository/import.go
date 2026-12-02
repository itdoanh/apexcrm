// Package repository hiện thực các cổng của service Lead trên PostgreSQL bằng pgx.
package repository

import (
	"context"
	"fmt"
	"hash/fnv"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// InsertLeadSource ghi một nguồn webhook mới và trả ID.
func (t *txStore) InsertLeadSource(ctx context.Context, src domain.LeadSource) (int64, error) {
	var id int64
	err := t.tx.QueryRow(ctx,
		`INSERT INTO lead_sources (tree_id, name, source_type, owner_user_id, owner_level,
		     owner_org_node_id, owner_org_path, webhook_token, webhook_secret_enc, is_active)
		 VALUES ($1, $2, $3, $4::uuid, $5, $6, $7::text::ltree, $8, $9, $10)
		 RETURNING id`,
		src.TreeID, src.Name, src.SourceType, src.OwnerUserID, src.OwnerLevel,
		src.OwnerOrgNodeID, src.OwnerOrgPath, src.WebhookToken, src.WebhookSecretEnc, src.IsActive,
	).Scan(&id)
	return id, mapErr("thêm nguồn webhook", err)
}

// ListLeadSources đọc danh sách nguồn data đang hoạt động của một cây.
//
// `ownerOrgPath` rỗng nghĩa là không lọc theo nhánh (chỉ dùng cho cấp 1).
func (t *txStore) ListLeadSources(ctx context.Context, treeID int64, ownerOrgPath string) ([]domain.LeadSource, error) {
	query := `
		SELECT id, tree_id, name, source_type, owner_user_id::text, owner_level,
		       owner_org_node_id, owner_org_path::text, webhook_token, webhook_secret_enc,
		       is_active, created_at
		FROM lead_sources
		WHERE tree_id = $1 AND is_active`
	args := []any{treeID}
	if ownerOrgPath != "" {
		args = append(args, ownerOrgPath)
		query += fmt.Sprintf(` AND owner_org_path <@ $%d::ltree`, len(args))
	}
	query += ` ORDER BY created_at DESC`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách nguồn data", err)
	}
	defer rows.Close()

	var out []domain.LeadSource
	for rows.Next() {
		var src domain.LeadSource
		if err := rows.Scan(&src.ID, &src.TreeID, &src.Name, &src.SourceType, &src.OwnerUserID,
			&src.OwnerLevel, &src.OwnerOrgNodeID, &src.OwnerOrgPath, &src.WebhookToken,
			&src.WebhookSecretEnc, &src.IsActive, &src.CreatedAt); err != nil {
			return nil, mapErr("quét danh sách nguồn data", err)
		}
		out = append(out, src)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách nguồn data", err)
	}
	return out, nil
}

// GetLeadSourceByToken đọc nguồn đang hoạt động theo webhook token.
func (t *txStore) GetLeadSourceByToken(ctx context.Context, token string) (domain.LeadSource, error) {
	var src domain.LeadSource
	err := t.tx.QueryRow(ctx,
		`SELECT id, tree_id, name, source_type, owner_user_id::text, owner_level,
		        owner_org_node_id, owner_org_path::text, webhook_token, webhook_secret_enc,
		        is_active, created_at
		 FROM lead_sources WHERE webhook_token = $1 AND is_active`,
		token,
	).Scan(&src.ID, &src.TreeID, &src.Name, &src.SourceType, &src.OwnerUserID, &src.OwnerLevel,
		&src.OwnerOrgNodeID, &src.OwnerOrgPath, &src.WebhookToken, &src.WebhookSecretEnc,
		&src.IsActive, &src.CreatedAt)
	return src, mapErr("đọc nguồn webhook", err)
}

// InsertImportBatch ghi metadata lô nhập và trả ID. Trùng idempotency key trong cùng nguồn trả ErrConflict.
func (t *txStore) InsertImportBatch(ctx context.Context, b domain.ImportBatch) (int64, error) {
	var idem any
	if b.IdempotencyKey != "" {
		idem = b.IdempotencyKey
	}
	var id int64
	err := t.tx.QueryRow(ctx,
		`INSERT INTO import_batches (tree_id, source_id, channel, idempotency_key, created_by_user_id,
		     file_name, merge_mode, total_rows)
		 VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, $8)
		 RETURNING id`,
		b.TreeID, b.SourceID, b.Channel, idem, b.CreatedByUserID, b.FileName, b.MergeMode, b.TotalRows,
	).Scan(&id)
	return id, mapErr("thêm lô nhập", err)
}

// GetImportBatchByKey đọc lô đã nhập theo idempotency key của một nguồn.
func (t *txStore) GetImportBatchByKey(ctx context.Context, sourceID int64, key string) (domain.ImportBatch, error) {
	var b domain.ImportBatch
	var src *int64
	err := t.tx.QueryRow(ctx,
		`SELECT id, tree_id, source_id, channel, idempotency_key, created_by_user_id::text, file_name,
		        merge_mode, total_rows, created_count, merged_count, skipped_count, error_count, created_at
		 FROM import_batches WHERE source_id = $1 AND idempotency_key = $2`,
		sourceID, key,
	).Scan(&b.ID, &b.TreeID, &src, &b.Channel, &b.IdempotencyKey, &b.CreatedByUserID, &b.FileName,
		&b.MergeMode, &b.TotalRows, &b.CreatedCount, &b.MergedCount, &b.SkippedCount, &b.ErrorCount, &b.CreatedAt)
	b.SourceID = src
	return b, mapErr("đọc lô nhập", err)
}

// UpdateImportBatchCounts ghi số dòng theo từng kết quả khi lô đã xử lý xong.
func (t *txStore) UpdateImportBatchCounts(ctx context.Context, batchID int64, created, merged, skipped, failed int) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE import_batches
		 SET created_count = $2, merged_count = $3, skipped_count = $4, error_count = $5
		 WHERE id = $1`,
		batchID, created, merged, skipped, failed,
	)
	return mapErr("cập nhật số dòng lô nhập", err)
}

// InsertImportLog ghi kết quả một dòng. Thông điệp không chứa SĐT thô.
func (t *txStore) InsertImportLog(ctx context.Context, l domain.ImportLog) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO import_logs (batch_id, row_number, outcome, message) VALUES ($1, $2, $3, $4)`,
		l.BatchID, l.RowNumber, l.Outcome, l.Message,
	)
	return mapErr("ghi nhật ký dòng nhập", err)
}

// GetLeadByPhoneHash đọc lead theo phone_hash trong cây.
func (t *txStore) GetLeadByPhoneHash(ctx context.Context, treeID int64, phoneHash []byte) (domain.Lead, error) {
	l, err := scanLead(t.tx.QueryRow(ctx,
		`SELECT `+leadColumns+` FROM leads WHERE tree_id = $1 AND phone_hash = $2`,
		treeID, phoneHash,
	))
	return l, mapErr("đọc lead theo chỉ mục SĐT", err)
}

// LockTreeForImport lấy khóa tư vấn theo cây đến hết transaction. Hai lô nhập cùng cây chạy tuần tự,
// nên kiểm tra trùng rồi ghi không bị va chạm unique constraint giữa chừng.
func (t *txStore) LockTreeForImport(ctx context.Context, treeID int64) error {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "leads-import-tree-%d", treeID)
	_, err := t.tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(h.Sum64()))
	return mapErr("khóa cây khi nhập", err)
}
