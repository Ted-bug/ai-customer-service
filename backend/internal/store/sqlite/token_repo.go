package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// AuthTokenRepo 基于 SQLite 的登录令牌仓储，只存哈希。
type AuthTokenRepo struct {
	db *sql.DB
}

var _ port.AuthTokenRepository = (*AuthTokenRepo)(nil)

// NewAuthTokenRepo 创建令牌仓储。
func NewAuthTokenRepo(store *Store) *AuthTokenRepo { return &AuthTokenRepo{db: store.db} }

// Create 保存令牌哈希。
func (r *AuthTokenRepo) Create(ctx context.Context, t *domain.AuthToken) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO auth_tokens(token_hash, user_id, expires_at, created_at)
		VALUES (?, ?, ?, ?)`,
		t.TokenHash, t.UserID, t.ExpiresAt.UnixMilli(), t.CreatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("写入登录令牌失败: %w", err)
		logWrite(ctx, "auth_token", err)
		return err
	}
	logWrite(ctx, "auth_token", nil)
	return nil
}

// Get 查询令牌。
func (r *AuthTokenRepo) Get(ctx context.Context, tokenHash string) (*domain.AuthToken, error) {
	var (
		t                    domain.AuthToken
		expiresAt, createdAt int64
	)
	err := r.db.QueryRowContext(ctx, `SELECT token_hash, user_id, expires_at, created_at
		FROM auth_tokens WHERE token_hash = ?`, tokenHash).
		Scan(&t.TokenHash, &t.UserID, &expiresAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询登录令牌失败: %w", err)
	}
	t.ExpiresAt = fromMillis(expiresAt)
	t.CreatedAt = fromMillis(createdAt)
	return &t, nil
}

// Delete 撤销单个令牌。
func (r *AuthTokenRepo) Delete(ctx context.Context, tokenHash string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM auth_tokens WHERE token_hash = ?`, tokenHash); err != nil {
		err = fmt.Errorf("撤销登录令牌失败: %w", err)
		logWrite(ctx, "auth_token", err)
		return err
	}
	logWrite(ctx, "auth_token", nil)
	return nil
}

// DeleteByUser 撤销某个账号的全部令牌。
func (r *AuthTokenRepo) DeleteByUser(ctx context.Context, userID string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM auth_tokens WHERE user_id = ?`, userID); err != nil {
		err = fmt.Errorf("撤销账号登录令牌失败: %w", err)
		logWrite(ctx, "auth_token", err)
		return err
	}
	logWrite(ctx, "auth_token", nil)
	return nil
}

// DeleteExpired 清理已过期令牌。
func (r *AuthTokenRepo) DeleteExpired(ctx context.Context, before time.Time) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM auth_tokens WHERE expires_at <= ?`, before.UnixMilli()); err != nil {
		err = fmt.Errorf("清理过期令牌失败: %w", err)
		logWrite(ctx, "auth_token", err)
		return err
	}
	return nil
}
