package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// ReportRepo 基于 SQLite 的报告仓储。
type ReportRepo struct {
	db *sql.DB
}

var _ port.ReportRepository = (*ReportRepo)(nil)

// NewReportRepo 创建报告仓储。
func NewReportRepo(store *Store) *ReportRepo { return &ReportRepo{db: store.db} }

// Create 新增报告记录。
func (r *ReportRepo) Create(ctx context.Context, rep *domain.Report) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO reports(tenant_id, id, session_id, title, filename, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		tenantID(ctx), rep.ID, rep.SessionID, rep.Title, rep.Filename, rep.CreatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建报告记录失败: %w", err)
		logWrite(ctx, "report", err)
		return err
	}
	logWrite(ctx, "report", nil)
	return nil
}

// ListBySession 查询会话下的报告。
func (r *ReportRepo) ListBySession(ctx context.Context, sessionID string) ([]domain.Report, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, session_id, title, filename, created_at
		FROM reports WHERE session_id = ? AND tenant_id = ? ORDER BY created_at DESC`, sessionID, tenantID(ctx))
	if err != nil {
		return nil, fmt.Errorf("查询报告失败: %w", err)
	}
	defer rows.Close()
	var out []domain.Report
	for rows.Next() {
		var (
			rep       domain.Report
			createdAt int64
		)
		if err := rows.Scan(&rep.ID, &rep.SessionID, &rep.Title, &rep.Filename, &createdAt); err != nil {
			return nil, err
		}
		rep.CreatedAt = fromMillis(createdAt)
		out = append(out, rep)
	}
	return out, rows.Err()
}

// Get 查询单个报告。
func (r *ReportRepo) Get(ctx context.Context, id string) (*domain.Report, error) {
	var (
		rep       domain.Report
		createdAt int64
	)
	err := r.db.QueryRowContext(ctx, `SELECT id, session_id, title, filename, created_at FROM reports
		WHERE id = ? AND tenant_id = ?`, id, tenantID(ctx)).
		Scan(&rep.ID, &rep.SessionID, &rep.Title, &rep.Filename, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rep.CreatedAt = fromMillis(createdAt)
	return &rep, nil
}

// GetByFilename 按文件名查询当前租户的报告，供下载前校验会话归属。
func (r *ReportRepo) GetByFilename(ctx context.Context, filename string) (*domain.Report, error) {
	var (
		rep       domain.Report
		createdAt int64
	)
	err := r.db.QueryRowContext(ctx, `SELECT id, session_id, title, filename, created_at FROM reports
		WHERE filename = ? AND tenant_id = ? ORDER BY created_at DESC LIMIT 1`, filename, tenantID(ctx)).
		Scan(&rep.ID, &rep.SessionID, &rep.Title, &rep.Filename, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询报告失败: %w", err)
	}
	rep.CreatedAt = fromMillis(createdAt)
	return &rep, nil
}
