// Package repository hiện thực các cổng của service IAM trên PostgreSQL bằng pgx.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/relay"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pgUniqueViolation = "23505"

// Store là kho dữ liệu IAM trên PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore tạo kho dữ liệu từ connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// WithTx chạy fn trong một transaction. Lỗi từ fn sẽ rollback toàn bộ.
func (s *Store) WithTx(ctx context.Context, fn func(tx service.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("mở transaction: %w", err)
	}
	// Sau khi Commit thành công, Rollback trả lỗi ErrTxClosed và được bỏ qua có chủ đích.
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(&txStore{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

type txStore struct {
	tx pgx.Tx
}

// mapErr chuyển lỗi PostgreSQL thành lỗi nghiệp vụ.
func mapErr(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", op, domain.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		// Giữ tên ràng buộc trong thông báo lỗi để khi xảy ra xung đột thật,
		// người vận hành biết chính xác cột nào bị trùng thay vì phải tự tra
		// lại lược đồ.
		if pgErr.ConstraintName != "" {
			return fmt.Errorf("%s: xung đột ràng buộc %s: %w", op, pgErr.ConstraintName, domain.ErrConflict)
		}
		return fmt.Errorf("%s: %w", op, domain.ErrConflict)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func (t *txStore) InsertTree(ctx context.Context, code, name string, bootstrap bool) (domain.Tree, error) {
	var tr domain.Tree
	err := t.tx.QueryRow(ctx,
		`INSERT INTO org_trees (code, name, is_bootstrap_mode) VALUES ($1, $2, $3)
		 RETURNING id, code, name, is_bootstrap_mode`,
		code, name, bootstrap,
	).Scan(&tr.ID, &tr.Code, &tr.Name, &tr.IsBootstrapMode)
	return tr, mapErr("thêm cây", err)
}

func (t *txStore) GetTree(ctx context.Context, id int64) (domain.Tree, error) {
	var tr domain.Tree
	err := t.tx.QueryRow(ctx,
		`SELECT id, code, name, is_bootstrap_mode FROM org_trees WHERE id = $1`, id,
	).Scan(&tr.ID, &tr.Code, &tr.Name, &tr.IsBootstrapMode)
	return tr, mapErr("đọc cây", err)
}

// GetTreeByCode đọc cây theo mã cây. Không có thì trả ErrNotFound.
func (t *txStore) GetTreeByCode(ctx context.Context, code string) (domain.Tree, error) {
	var tr domain.Tree
	err := t.tx.QueryRow(ctx,
		`SELECT id, code, name, is_bootstrap_mode FROM org_trees WHERE code = $1`, code,
	).Scan(&tr.ID, &tr.Code, &tr.Name, &tr.IsBootstrapMode)
	return tr, mapErr("đọc cây theo mã", err)
}

// GetNodeByPath đọc nút tổ chức theo đường dẫn ltree trong một cây.
func (t *txStore) GetNodeByPath(ctx context.Context, treeID int64, path string) (domain.Node, error) {
	var n domain.Node
	err := t.tx.QueryRow(ctx,
		`SELECT id, tree_id, org_path::text, node_name, department_function
		 FROM org_nodes WHERE tree_id = $1 AND org_path = $2::text::ltree`, treeID, path,
	).Scan(&n.ID, &n.TreeID, &n.OrgPath, &n.NodeName, &n.DepartmentFunction)
	return n, mapErr("đọc nút tổ chức theo đường dẫn", err)
}

func (t *txStore) SetTreeBootstrap(ctx context.Context, id int64, on bool) error {
	_, err := t.tx.Exec(ctx, `UPDATE org_trees SET is_bootstrap_mode = $2 WHERE id = $1`, id, on)
	return mapErr("cập nhật chế độ khởi tạo", err)
}

func (t *txStore) InsertNode(ctx context.Context, treeID int64, path, name, dept string) (domain.Node, error) {
	var n domain.Node
	err := t.tx.QueryRow(ctx,
		`INSERT INTO org_nodes (tree_id, org_path, node_name, department_function)
		 VALUES ($1, $2::text::ltree, $3, $4)
		 RETURNING id, tree_id, org_path::text, node_name, department_function`,
		treeID, path, name, dept,
	).Scan(&n.ID, &n.TreeID, &n.OrgPath, &n.NodeName, &n.DepartmentFunction)
	return n, mapErr("thêm nút tổ chức", err)
}

func (t *txStore) GetNode(ctx context.Context, id int64) (domain.Node, error) {
	var n domain.Node
	err := t.tx.QueryRow(ctx,
		`SELECT id, tree_id, org_path::text, node_name, department_function FROM org_nodes WHERE id = $1`, id,
	).Scan(&n.ID, &n.TreeID, &n.OrgPath, &n.NodeName, &n.DepartmentFunction)
	return n, mapErr("đọc nút tổ chức", err)
}

func (t *txStore) NodeExistsByPath(ctx context.Context, treeID int64, path string) (bool, error) {
	var exists bool
	err := t.tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM org_nodes WHERE tree_id = $1 AND org_path = $2::text::ltree)`,
		treeID, path,
	).Scan(&exists)
	return exists, mapErr("kiểm tra nút cha", err)
}

func (t *txStore) InsertUser(ctx context.Context, u domain.User) (string, error) {
	var id string
	// Hồ sơ tạo thủ công chưa có `google_sub`: để NULL thay vì chuỗi rỗng.
	//
	// Cột này có ràng buộc UNIQUE. Nếu ghi chuỗi rỗng thì chỉ một hồ sơ mới
	// được tạo, các hồ sơ sau sẽ đụng ràng buộc. NULL thì PostgreSQL cho
	// phép nhiều hồ sơ cùng NULL, và lần đăng nhập Google đầu tiên sẽ gắn
	// `google_sub` vào hồ sơ (`yeucau.md` §2.1 Cách 2).
	var googleSub *string
	if u.GoogleSub != "" {
		googleSub = &u.GoogleSub
	}
	err := t.tx.QueryRow(ctx,
		`INSERT INTO users (email, google_sub, full_name, tree_id, org_node_id, org_path,
		                    level, level_code, department_function, status, is_active)
		 VALUES ($1, $2, $3, $4, $5, $6::text::ltree, $7, $8, $9, $10, $11)
		 RETURNING id::text`,
		u.Email, googleSub, u.FullName, u.TreeID, u.OrgNodeID, u.OrgPath,
		u.Level, u.LevelCode, u.DepartmentFunction, string(u.Status), u.Status == domain.StatusActive,
	).Scan(&id)
	return id, mapErr("thêm người dùng", err)
}

const userColumns = `id::text, email, COALESCE(google_sub, ''), COALESCE(full_name, ''),
	COALESCE(employee_code, ''), COALESCE(tree_id, 0), COALESCE(org_node_id, 0),
	COALESCE(org_path::text, ''), COALESCE(level, 0), COALESCE(level_code, ''),
	COALESCE(department_function, ''), status, activated_at, deactivated_at, reactivated_at,
	token_version, COALESCE(password_hash, ''), password_set_at, google_sub IS NOT NULL`

func (t *txStore) GetUser(ctx context.Context, id string, lock bool) (domain.User, error) {
	query := `SELECT ` + userColumns + ` FROM users WHERE id = $1::uuid`
	if lock {
		query += ` FOR UPDATE`
	}
	return t.queryUser(ctx, query, id)
}

func (t *txStore) GetUserByGoogleSub(ctx context.Context, sub string) (domain.User, error) {
	return t.queryUser(ctx, `SELECT `+userColumns+` FROM users WHERE google_sub = $1`, sub)
}

// GetUserByEmail đọc hồ sơ theo email. Không có thì trả ErrNotFound.
func (t *txStore) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	return t.queryUser(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email)
}

// BindGoogleSub gắn Google ID vào hồ sơ đã tạo trước.
//
// Chỉ gắn được khi hồ sơ chưa có Google ID. Điều kiện nằm trong câu lệnh
// SQL để tránh tranh chấp khi hai phiên đăng nhập cùng lúc.
func (t *txStore) BindGoogleSub(ctx context.Context, id, sub string) error {
	tag, err := t.tx.Exec(ctx,
		`UPDATE users SET google_sub = $2, updated_at = NOW()
		 WHERE id = $1::uuid AND google_sub IS NULL`, id, sub,
	)
	if err != nil {
		return mapErr("gắn Google ID vào hồ sơ", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("gắn Google ID vào hồ sơ: %w", domain.ErrConflict)
	}
	return nil
}

// queryUser đọc một người dùng theo tham số duy nhất (id hoặc google_sub).
func (t *txStore) queryUser(ctx context.Context, query, arg string) (domain.User, error) {
	var u domain.User
	var status string
	var activated, deactivated, reactivated *time.Time
	var passwordSetAt *time.Time
	err := t.tx.QueryRow(ctx, query, arg).Scan(
		&u.ID, &u.Email, &u.GoogleSub, &u.FullName, &u.EmployeeCode,
		&u.TreeID, &u.OrgNodeID, &u.OrgPath, &u.Level, &u.LevelCode,
		&u.DepartmentFunction, &status, &activated, &deactivated, &reactivated,
		&u.TokenVersion, &u.PasswordHash, &passwordSetAt, &u.GoogleBound,
	)
	if err != nil {
		return u, mapErr("đọc người dùng", err)
	}
	u.Status = domain.Status(status)
	if activated != nil {
		u.ActivatedAt = *activated
	}
	if deactivated != nil {
		u.DeactivatedAt = *deactivated
	}
	if reactivated != nil {
		u.ReactivatedAt = *reactivated
	}
	if passwordSetAt != nil {
		u.PasswordSetAt = *passwordSetAt
	}
	return u, nil
}

// SaveUser lưu hồ sơ: vị trí, cấp bậc, bộ phận, trạng thái và mốc thời gian.
//
// Hàm này **không** ghi `token_version`. Số thứ tự phiên chỉ được đổi bởi
// `BumpTokenVersion`, dùng phép tăng nguyên tử trên chính cột đó. Nếu
// `SaveUser` ghi đè giá trị đọc từ DB thì có thể ghi đè mất kết quả của một
// lần tăng đã diễn ra trong cùng transaction.
func (t *txStore) SaveUser(ctx context.Context, u domain.User) error {
	var employeeCode *string
	if u.EmployeeCode != "" {
		employeeCode = &u.EmployeeCode
	}
	var activatedAt, deactivatedAt, reactivatedAt *time.Time
	if !u.ActivatedAt.IsZero() {
		activatedAt = &u.ActivatedAt
	}
	if !u.DeactivatedAt.IsZero() {
		deactivatedAt = &u.DeactivatedAt
	}
	if !u.ReactivatedAt.IsZero() {
		reactivatedAt = &u.ReactivatedAt
	}
	var orgPath *string
	if u.OrgPath != "" {
		orgPath = &u.OrgPath
	}
	_, err := t.tx.Exec(ctx,
		`UPDATE users
		 SET level = $2, level_code = $3, department_function = $4, status = $5,
		     is_active = $6, employee_code = $7, activated_at = $8,
		     deactivated_at = $9, reactivated_at = $10,
		     org_node_id = $11, org_path = $12::text::ltree,
		     updated_at = NOW()
		 WHERE id = $1::uuid`,
		u.ID, u.Level, u.LevelCode, u.DepartmentFunction, string(u.Status),
		u.Status == domain.StatusActive, employeeCode, activatedAt,
		deactivatedAt, reactivatedAt, u.OrgNodeID, orgPath,
	)
	return mapErr("lưu người dùng", err)
}

// BumpTokenVersion tăng số thứ tự phiên của người dùng thêm 1 và trả giá trị mới.
//
// Việc tăng nằm trong cùng transaction với thay đổi trạng thái hồ sơ, nên
// không có trường hợp hồ sơ đã đổi trạng thái mà `token_version` chưa tăng.
// Hàm này khác `SaveUser`: nó dùng `UPDATE ... SET token_version = token_version + 1`
// nên không phụ thuộc vào giá trị đã đọc, tránh ghi đè nhầm khi hai luồng cập
// nhật cùng lúc.
func (t *txStore) BumpTokenVersion(ctx context.Context, id string) (int64, error) {
	var version int64
	err := t.tx.QueryRow(ctx,
		`UPDATE users SET token_version = token_version + 1, updated_at = NOW()
		 WHERE id = $1::uuid
		 RETURNING token_version`, id,
	).Scan(&version)
	return version, mapErr("tăng số thứ tự phiên", err)
}

func (t *txStore) NextEmployeeCode(ctx context.Context) (string, error) {
	var code string
	err := t.tx.QueryRow(ctx,
		`SELECT 'APX-' || LPAD(nextval('employee_code_seq')::text, 6, '0')`,
	).Scan(&code)
	return code, mapErr("lấy mã nhân viên", err)
}

// ListRevokedUsers trả danh sách người dùng đã từng bị thu hồi phiên.
//
// Chỉ trả những người có `token_version > 0`, tức là đã rời khỏi ACTIVE ít nhất
// một lần. Dùng để đồng bộ lại bản sao trên Valkey lúc khởi động và để đối
// soát danh sách nhân sự đã nghỉ việc.
func (t *txStore) ListRevokedUsers(ctx context.Context, limit int) ([]domain.User, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := t.tx.Query(ctx,
		`SELECT `+userColumns+` FROM users
		 WHERE token_version > 0
		 ORDER BY token_version DESC, id
		 LIMIT $1`, limit,
	)
	if err != nil {
		return nil, mapErr("đọc danh sách phiên đã thu hồi", err)
	}
	defer rows.Close()

	var result []domain.User
	for rows.Next() {
		var u domain.User
		var status string
		var activated, deactivated, reactivated, passwordSetAt *time.Time
		if err := rows.Scan(
			&u.ID, &u.Email, &u.GoogleSub, &u.FullName, &u.EmployeeCode,
			&u.TreeID, &u.OrgNodeID, &u.OrgPath, &u.Level, &u.LevelCode,
			&u.DepartmentFunction, &status, &activated, &deactivated, &reactivated,
			&u.TokenVersion, &u.PasswordHash, &passwordSetAt, &u.GoogleBound,
		); err != nil {
			return nil, mapErr("quét dòng danh sách phiên đã thu hồi", err)
		}
		u.Status = domain.Status(status)
		if activated != nil {
			u.ActivatedAt = *activated
		}
		if deactivated != nil {
			u.DeactivatedAt = *deactivated
		}
		if reactivated != nil {
			u.ReactivatedAt = *reactivated
		}
		if passwordSetAt != nil {
			u.PasswordSetAt = *passwordSetAt
		}
		result = append(result, u)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách phiên đã thu hồi", err)
	}
	return result, nil
}

func (t *txStore) InsertInvite(ctx context.Context, link domain.InviteLink, createdBy string, createdLevel int) error {
	var maxUses *int32
	if link.MaxUses != nil {
		v := int32(*link.MaxUses)
		maxUses = &v
	}
	_, err := t.tx.Exec(ctx,
		`INSERT INTO invite_links (token, created_by_user_id, created_by_level, target_org_node_id,
		                           target_department_function, default_level, max_uses, expires_at)
		 VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8)`,
		link.Token, createdBy, createdLevel, link.TargetNodeID,
		link.DepartmentFunction, link.DefaultLevel, maxUses, link.ExpiresAt,
	)
	return mapErr("lưu link mời", err)
}

func (t *txStore) ConsumeInvite(ctx context.Context, token string, now time.Time) (domain.InviteLink, error) {
	var link domain.InviteLink
	var maxUses *int32
	err := t.tx.QueryRow(ctx,
		`UPDATE invite_links
		 SET current_uses = current_uses + 1
		 WHERE token = $1 AND is_active AND expires_at > $2
		   AND (max_uses IS NULL OR current_uses < max_uses)
		 RETURNING token, created_by_user_id::text, target_org_node_id,
		           target_department_function, default_level, max_uses, expires_at`,
		token, now,
	).Scan(&link.Token, &link.CreatedByUserID, &link.TargetNodeID,
		&link.DepartmentFunction, &link.DefaultLevel, &maxUses, &link.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return link, domain.ErrInviteUnusable
	}
	if err != nil {
		return link, mapErr("dùng link mời", err)
	}
	if maxUses != nil {
		v := int(*maxUses)
		link.MaxUses = &v
	}
	return link, nil
}

// InsertOutbox ghi một sự kiện vào outbox_events trong cùng transaction với nghiệp vụ.
func (t *txStore) InsertOutbox(ctx context.Context, ev service.OutboxEvent) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO outbox_events (event_id, event_type, topic, partition_key, payload)
		 VALUES ($1::uuid, $2, $2, $3, $4::jsonb)`,
		ev.EventID, ev.Topic, ev.PartitionKey, string(ev.Payload),
	)
	return mapErr("ghi outbox", err)
}

// ProcessBatch lấy tối đa limit sự kiện chưa gửi, gửi qua publish rồi cập nhật trạng thái.
// Toàn bộ thao tác nằm trong một transaction: FOR UPDATE SKIP LOCKED cho phép nhiều relay chạy song song
// mà không gửi trùng. Sự kiện thất bại tăng attempts và ghi last_error, sẽ được thử lại ở lô sau.
func (s *Store) ProcessBatch(ctx context.Context, limit int, publish relay.PublishFunc) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("mở transaction outbox: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		`SELECT id, topic, partition_key, payload FROM outbox_events
		 WHERE published_at IS NULL
		 ORDER BY id
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, fmt.Errorf("đọc outbox: %w", err)
	}
	var batch []relay.Record
	for rows.Next() {
		var r relay.Record
		if err := rows.Scan(&r.ID, &r.Topic, &r.PartitionKey, &r.Payload); err != nil {
			rows.Close()
			return 0, fmt.Errorf("quét dòng outbox: %w", err)
		}
		batch = append(batch, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("duyệt outbox: %w", err)
	}
	rows.Close()
	if len(batch) == 0 {
		return 0, nil
	}

	failed, err := publish(ctx, batch)
	if err != nil {
		return 0, fmt.Errorf("gửi lô outbox: %w", err)
	}

	for _, r := range batch {
		if perr, bad := failed[r.ID]; bad {
			_, err = tx.Exec(ctx,
				`UPDATE outbox_events SET attempts = attempts + 1, last_error = $2 WHERE id = $1`,
				r.ID, perr.Error())
		} else {
			_, err = tx.Exec(ctx,
				`UPDATE outbox_events SET published_at = NOW(), attempts = attempts + 1, last_error = '' WHERE id = $1`,
				r.ID)
		}
		if err != nil {
			return 0, fmt.Errorf("cập nhật trạng thái outbox %d: %w", r.ID, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit lô outbox: %w", err)
	}
	return len(batch), nil
}

func (t *txStore) InsertAudit(ctx context.Context, actorID, action, targetID string, detail map[string]any) error {
	payload, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("mã hóa chi tiết nhật ký: %w", err)
	}
	var actor *string
	if actorID != "" {
		actor = &actorID
	}
	_, err = t.tx.Exec(ctx,
		`INSERT INTO audit_events (actor_id, action, target_id, detail) VALUES ($1::uuid, $2, $3, $4::jsonb)`,
		actor, action, targetID, string(payload),
	)
	return mapErr("ghi nhật ký kiểm toán", err)
}
