package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// UserRepo 基于 SQLite 的账号仓储。用户名全局唯一，账号本身按所属租户归属。
type UserRepo struct {
	db *sql.DB
}

var _ port.UserRepository = (*UserRepo)(nil)

// NewUserRepo 创建账号仓储。
func NewUserRepo(store *Store) *UserRepo { return &UserRepo{db: store.db} }

const userColumns = `id, tenant_id, username, password_hash, display_name, role, status, created_at, updated_at`

// Create 新增账号。
func (r *UserRepo) Create(ctx context.Context, u *domain.User) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO users(`+userColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.TenantID, u.Username, u.PasswordHash, u.DisplayName, u.Role, u.Status,
		u.CreatedAt.UnixMilli(), u.UpdatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建账号失败: %w", err)
		logWrite(ctx, "user", err)
		return err
	}
	logWrite(ctx, "user", nil)
	return nil
}

// Get 按 ID 查询账号。
func (r *UserRepo) Get(ctx context.Context, id string) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// GetByUsername 按用户名查询账号（全局唯一，登录入口使用）。
func (r *UserRepo) GetByUsername(ctx context.Context, username string) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE username = ?`, username)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// ListByTenant 查询指定租户下的账号。
func (r *UserRepo) ListByTenant(ctx context.Context, tenantID string) ([]domain.User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+userColumns+` FROM users WHERE tenant_id = ? ORDER BY created_at ASC`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("查询账号列表失败: %w", err)
	}
	defer rows.Close()
	var out []domain.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

// Update 更新账号资料、角色、状态与密码。
func (r *UserRepo) Update(ctx context.Context, u *domain.User) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET tenant_id = ?, username = ?, password_hash = ?, display_name = ?,
		role = ?, status = ?, updated_at = ? WHERE id = ?`,
		u.TenantID, u.Username, u.PasswordHash, u.DisplayName, u.Role, u.Status, u.UpdatedAt.UnixMilli(), u.ID)
	if err != nil {
		err = fmt.Errorf("更新账号失败: %w", err)
		logWrite(ctx, "user", err)
		return err
	}
	logWrite(ctx, "user", nil)
	return nil
}

func scanUser(row rowScanner) (*domain.User, error) {
	var (
		u                    domain.User
		createdAt, updatedAt int64
	)
	if err := row.Scan(&u.ID, &u.TenantID, &u.Username, &u.PasswordHash, &u.DisplayName,
		&u.Role, &u.Status, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	u.CreatedAt = fromMillis(createdAt)
	u.UpdatedAt = fromMillis(updatedAt)
	return &u, nil
}
