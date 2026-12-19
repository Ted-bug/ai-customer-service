package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// QARepo 基于 SQLite 的 QA 仓储。
type QARepo struct {
	db *sql.DB
}

var _ port.QARepository = (*QARepo)(nil)

// NewQARepo 创建 QA 仓储。
func NewQARepo(store *Store) *QARepo { return &QARepo{db: store.db} }

// List 返回当前租户的全部 QA。
func (r *QARepo) List(ctx context.Context) ([]domain.QA, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, question, answer, category, tags, priority, enabled, hit_count, created_at, updated_at
		FROM qa_pairs WHERE tenant_id = ? ORDER BY priority DESC, created_at ASC`, tenantID(ctx))
	if err != nil {
		return nil, fmt.Errorf("查询 QA 失败: %w", err)
	}
	defer rows.Close()
	var out []domain.QA
	for rows.Next() {
		var (
			qa               domain.QA
			tags             string
			enabled          int
			created, updated int64
		)
		if err := rows.Scan(&qa.ID, &qa.Question, &qa.Answer, &qa.Category, &tags, &qa.Priority,
			&enabled, &qa.HitCount, &created, &updated); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tags), &qa.Tags)
		qa.Enabled = enabled == 1
		qa.CreatedAt = fromMillis(created)
		qa.UpdatedAt = fromMillis(updated)
		out = append(out, qa)
	}
	return out, rows.Err()
}

// Create 新增 QA。
func (r *QARepo) Create(ctx context.Context, qa *domain.QA) error {
	tags, _ := json.Marshal(qa.Tags)
	_, err := r.db.ExecContext(ctx, `INSERT INTO qa_pairs(tenant_id, id, question, answer, category, tags, priority, enabled, hit_count, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tenantID(ctx), qa.ID, qa.Question, qa.Answer, qa.Category, string(tags), qa.Priority,
		boolToInt(qa.Enabled), qa.HitCount, qa.CreatedAt.UnixMilli(), qa.UpdatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建 QA 失败: %w", err)
		logWrite(ctx, "qa", err)
		return err
	}
	logWrite(ctx, "qa", nil)
	return nil
}

// Delete 删除 QA。
func (r *QARepo) Delete(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM qa_pairs WHERE id = ? AND tenant_id = ?`,
		id, tenantID(ctx)); err != nil {
		err = fmt.Errorf("删除 QA 失败: %w", err)
		logWrite(ctx, "qa", err)
		return err
	}
	logWrite(ctx, "qa", nil)
	return nil
}

// IncrementHit 增加命中次数。
func (r *QARepo) IncrementHit(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE qa_pairs SET hit_count = hit_count + 1 WHERE id = ? AND tenant_id = ?`,
		id, tenantID(ctx))
	return err
}
