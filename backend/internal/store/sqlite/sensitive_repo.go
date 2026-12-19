package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// SensitiveRepo 基于 SQLite 的敏感词仓储。
type SensitiveRepo struct {
	db *sql.DB
}

var _ port.SensitiveRuleRepository = (*SensitiveRepo)(nil)

// NewSensitiveRepo 创建敏感词仓储。
func NewSensitiveRepo(store *Store) *SensitiveRepo { return &SensitiveRepo{db: store.db} }

// List 返回当前租户的全部敏感词。
func (r *SensitiveRepo) List(ctx context.Context) ([]domain.SensitiveRule, error) {
	return r.query(ctx, `SELECT id, word, category, enabled, created_at FROM sensitive_rules
		WHERE tenant_id = ? ORDER BY created_at ASC`, tenantID(ctx))
}

// ListEnabled 返回当前租户启用的敏感词。
func (r *SensitiveRepo) ListEnabled(ctx context.Context) ([]domain.SensitiveRule, error) {
	return r.query(ctx, `SELECT id, word, category, enabled, created_at FROM sensitive_rules
		WHERE tenant_id = ? AND enabled = 1 ORDER BY created_at ASC`, tenantID(ctx))
}

func (r *SensitiveRepo) query(ctx context.Context, query string, args ...any) ([]domain.SensitiveRule, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询敏感词失败: %w", err)
	}
	defer rows.Close()
	var out []domain.SensitiveRule
	for rows.Next() {
		var (
			rule      domain.SensitiveRule
			enabled   int
			createdAt int64
		)
		if err := rows.Scan(&rule.ID, &rule.Word, &rule.Category, &enabled, &createdAt); err != nil {
			return nil, err
		}
		rule.Enabled = enabled == 1
		rule.CreatedAt = fromMillis(createdAt)
		out = append(out, rule)
	}
	return out, rows.Err()
}

// Create 新增敏感词，同租户下重复词忽略。
func (r *SensitiveRepo) Create(ctx context.Context, rule *domain.SensitiveRule) error {
	_, err := r.db.ExecContext(ctx, `INSERT OR IGNORE INTO sensitive_rules(tenant_id, id, word, category, enabled, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		tenantID(ctx), rule.ID, rule.Word, rule.Category, boolToInt(rule.Enabled), rule.CreatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建敏感词失败: %w", err)
		logWrite(ctx, "sensitive", err)
		return err
	}
	logWrite(ctx, "sensitive", nil)
	return nil
}

// Delete 删除敏感词。
func (r *SensitiveRepo) Delete(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM sensitive_rules WHERE id = ? AND tenant_id = ?`,
		id, tenantID(ctx)); err != nil {
		err = fmt.Errorf("删除敏感词失败: %w", err)
		logWrite(ctx, "sensitive", err)
		return err
	}
	logWrite(ctx, "sensitive", nil)
	return nil
}
