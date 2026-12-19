package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// EventRepo 基于 SQLite 的事件仓储。
type EventRepo struct {
	db *sql.DB
}

var _ port.EventRepository = (*EventRepo)(nil)

// NewEventRepo 创建事件仓储。
func NewEventRepo(store *Store) *EventRepo { return &EventRepo{db: store.db} }

// Append 追加一条事件。
func (r *EventRepo) Append(ctx context.Context, e *domain.Event) error {
	payload := "{}"
	if len(e.Payload) > 0 {
		raw, err := json.Marshal(e.Payload)
		if err != nil {
			return fmt.Errorf("序列化事件负载失败: %w", err)
		}
		payload = string(raw)
	}
	res, err := r.db.ExecContext(ctx, `INSERT INTO events(tenant_id, id, session_id, channel, type, role, content, payload, request_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tenantID(ctx), e.ID, e.SessionID, e.Channel, e.Type, e.Role, e.Content, payload, e.RequestID, e.CreatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("写入事件失败: %w", err)
		logWrite(ctx, "event", err)
		return err
	}
	logWrite(ctx, "event", nil)
	seq, err := res.LastInsertId()
	if err == nil {
		e.Seq = seq
	}
	return nil
}

// List 按会话查询事件，channel 为空时返回全部通道。
func (r *EventRepo) List(ctx context.Context, sessionID, channel string, limit int) ([]domain.Event, error) {
	query := `SELECT seq, id, session_id, channel, type, role, content, payload, request_id, created_at
		FROM events WHERE session_id = ? AND tenant_id = ?`
	args := []any{sessionID, tenantID(ctx)}
	if channel != "" {
		query += ` AND channel = ?`
		args = append(args, channel)
	}
	query += ` ORDER BY seq ASC`
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询事件失败: %w", err)
	}
	defer rows.Close()
	var out []domain.Event
	for rows.Next() {
		var (
			e         domain.Event
			payload   string
			createdAt int64
		)
		if err := rows.Scan(&e.Seq, &e.ID, &e.SessionID, &e.Channel, &e.Type, &e.Role,
			&e.Content, &payload, &e.RequestID, &createdAt); err != nil {
			return nil, err
		}
		e.CreatedAt = fromMillis(createdAt)
		if payload != "" {
			_ = json.Unmarshal([]byte(payload), &e.Payload)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// DeleteBySession 删除会话下的全部事件。
func (r *EventRepo) DeleteBySession(ctx context.Context, sessionID string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM events WHERE session_id = ? AND tenant_id = ?`,
		sessionID, tenantID(ctx)); err != nil {
		err = fmt.Errorf("删除会话事件失败: %w", err)
		logWrite(ctx, "event", err)
		return err
	}
	logWrite(ctx, "event", nil)
	return nil
}

// Count 统计事件数量。
func (r *EventRepo) Count(ctx context.Context, sessionID, channel string) (int, error) {
	query := `SELECT COUNT(1) FROM events WHERE session_id = ? AND tenant_id = ?`
	args := []any{sessionID, tenantID(ctx)}
	if channel != "" {
		query += ` AND channel = ?`
		args = append(args, channel)
	}
	var n int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
