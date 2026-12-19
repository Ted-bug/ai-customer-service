package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// SessionRepo 基于 SQLite 的会话仓储。
type SessionRepo struct {
	db *sql.DB
}

var _ port.SessionRepository = (*SessionRepo)(nil)

// NewSessionRepo 创建会话仓储。
func NewSessionRepo(store *Store) *SessionRepo { return &SessionRepo{db: store.db} }

const sessionColumns = `id, user_id, title, status, workspace_id, model_config_id, pending_question,
	last_message, message_count, created_at, updated_at`

// Create 插入会话。
func (r *SessionRepo) Create(ctx context.Context, s *domain.Session) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO sessions(tenant_id, `+sessionColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tenantID(ctx), s.ID, s.UserID, s.Title, string(s.Status), s.WorkspaceID, s.ModelConfigID, s.PendingQuestion,
		s.LastMessage, s.MessageCount, s.CreatedAt.UnixMilli(), s.UpdatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建会话失败: %w", err)
		logWrite(ctx, "session", err)
		return err
	}
	logWrite(ctx, "session", nil)
	return nil
}

// Get 查询会话。
func (r *SessionRepo) Get(ctx context.Context, id string) (*domain.Session, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE id = ? AND tenant_id = ?`,
		id, tenantID(ctx))
	s, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询会话失败: %w", err)
	}
	return s, nil
}

// List 按用户查询会话列表。
func (r *SessionRepo) List(ctx context.Context, userID string) ([]domain.Session, error) {
	query := `SELECT ` + sessionColumns + ` FROM sessions WHERE tenant_id = ?`
	args := []any{tenantID(ctx)}
	if userID != "" {
		query += ` AND user_id = ?`
		args = append(args, userID)
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询会话列表失败: %w", err)
	}
	defer rows.Close()
	var out []domain.Session
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

// Update 更新会话。
func (r *SessionRepo) Update(ctx context.Context, s *domain.Session) error {
	_, err := r.db.ExecContext(ctx, `UPDATE sessions SET title = ?, status = ?, workspace_id = ?,
		model_config_id = ?, pending_question = ?, last_message = ?, message_count = ?, updated_at = ?
		WHERE id = ? AND tenant_id = ?`,
		s.Title, string(s.Status), s.WorkspaceID, s.ModelConfigID, s.PendingQuestion,
		s.LastMessage, s.MessageCount, s.UpdatedAt.UnixMilli(), s.ID, tenantID(ctx))
	if err != nil {
		err = fmt.Errorf("更新会话失败: %w", err)
		logWrite(ctx, "session", err)
		return err
	}
	logWrite(ctx, "session", nil)
	return nil
}

// Delete 删除会话。
func (r *SessionRepo) Delete(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND tenant_id = ?`,
		id, tenantID(ctx)); err != nil {
		err = fmt.Errorf("删除会话失败: %w", err)
		logWrite(ctx, "session", err)
		return err
	}
	logWrite(ctx, "session", nil)
	return nil
}

// DeleteWithEvents 在同一事务内删除会话及其事件，避免留下孤儿事件。
func (r *SessionRepo) DeleteWithEvents(ctx context.Context, id string) error {
	tid := tenantID(ctx)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开始删除会话事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE session_id = ? AND tenant_id = ?`, id, tid); err != nil {
		return fmt.Errorf("删除会话事件失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND tenant_id = ?`, id, tid); err != nil {
		return fmt.Errorf("删除会话失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交删除会话事务失败: %w", err)
	}
	return nil
}

// CountByWorkspace 统计当前租户内引用指定工作区的会话数量。
func (r *SessionRepo) CountByWorkspace(ctx context.Context, workspaceID string) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE tenant_id = ? AND workspace_id = ?`,
		tenantID(ctx), workspaceID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("统计工作区会话失败: %w", err)
	}
	return count, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSession(row rowScanner) (*domain.Session, error) {
	var (
		s                    domain.Session
		status               string
		createdAt, updatedAt int64
	)
	err := row.Scan(&s.ID, &s.UserID, &s.Title, &status, &s.WorkspaceID, &s.ModelConfigID,
		&s.PendingQuestion, &s.LastMessage, &s.MessageCount, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	s.Status = domain.SessionStatus(status)
	s.CreatedAt = fromMillis(createdAt)
	s.UpdatedAt = fromMillis(updatedAt)
	return &s, nil
}
