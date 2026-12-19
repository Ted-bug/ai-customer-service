package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// TenantRepo 基于 SQLite 的租户仓储。租户本身是全局资源，不受当前租户上下文过滤。
type TenantRepo struct {
	db *sql.DB
}

var _ port.TenantRepository = (*TenantRepo)(nil)

// NewTenantRepo 创建租户仓储。
func NewTenantRepo(store *Store) *TenantRepo { return &TenantRepo{db: store.db} }

const tenantColumns = `id, name, code, status, remark, created_at, updated_at`

// List 查询全部租户。
func (r *TenantRepo) List(ctx context.Context) ([]domain.Tenant, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+tenantColumns+` FROM tenants ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("查询租户列表失败: %w", err)
	}
	defer rows.Close()
	var out []domain.Tenant
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// Get 查询单个租户。
func (r *TenantRepo) Get(ctx context.Context, id string) (*domain.Tenant, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+tenantColumns+` FROM tenants WHERE id = ?`, id)
	t, err := scanTenant(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询租户失败: %w", err)
	}
	return t, nil
}

// GetByCode 按企业编码查询租户。
func (r *TenantRepo) GetByCode(ctx context.Context, code string) (*domain.Tenant, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+tenantColumns+` FROM tenants WHERE code = ?`, code)
	t, err := scanTenant(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询租户失败: %w", err)
	}
	return t, nil
}

// Create 新增租户。
func (r *TenantRepo) Create(ctx context.Context, t *domain.Tenant) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO tenants(`+tenantColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.Name, t.Code, t.Status, t.Remark, t.CreatedAt.UnixMilli(), t.UpdatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建租户失败: %w", err)
		logWrite(ctx, "tenant", err)
		return err
	}
	logWrite(ctx, "tenant", nil)
	return nil
}

// CreateWithOwner 在同一事务内创建企业与管理员账号，任一步失败都整体回滚。
func (r *TenantRepo) CreateWithOwner(ctx context.Context, t *domain.Tenant, owner *domain.User) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开始注册事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO tenants(`+tenantColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.Name, t.Code, t.Status, t.Remark, t.CreatedAt.UnixMilli(), t.UpdatedAt.UnixMilli()); err != nil {
		err = fmt.Errorf("创建租户失败: %w", err)
		logWrite(ctx, "tenant", err)
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO users(`+userColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		owner.ID, owner.TenantID, owner.Username, owner.PasswordHash, owner.DisplayName, owner.Role,
		owner.Status, owner.CreatedAt.UnixMilli(), owner.UpdatedAt.UnixMilli()); err != nil {
		err = fmt.Errorf("创建账号失败: %w", err)
		logWrite(ctx, "user", err)
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交注册事务失败: %w", err)
	}
	return nil
}

// Update 更新租户基础信息。
func (r *TenantRepo) Update(ctx context.Context, t *domain.Tenant) error {
	_, err := r.db.ExecContext(ctx, `UPDATE tenants SET name = ?, code = ?, status = ?, remark = ?, updated_at = ?
		WHERE id = ?`,
		t.Name, t.Code, t.Status, t.Remark, t.UpdatedAt.UnixMilli(), t.ID)
	if err != nil {
		err = fmt.Errorf("更新租户失败: %w", err)
		logWrite(ctx, "tenant", err)
		return err
	}
	logWrite(ctx, "tenant", nil)
	return nil
}

// Delete 删除租户及其全部业务数据，避免残留脏数据。
func (r *TenantRepo) Delete(ctx context.Context, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	businessTables := []string{
		"events", "reports", "sessions", "qa_pairs", "sensitive_rules",
		"knowledge_chunks", "knowledge_documents", "knowledge_bases",
		"model_configs", "model_providers", "workspaces",
	}
	for _, table := range businessTables {
		stmt := fmt.Sprintf(`DELETE FROM %s WHERE tenant_id = ?`, table)
		if _, err := tx.ExecContext(ctx, stmt, id); err != nil {
			return fmt.Errorf("清理租户数据失败(%s): %w", table, err)
		}
	}
	// 账号与令牌随企业一起清理，避免残留可登录账号。
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM auth_tokens WHERE user_id IN (SELECT id FROM users WHERE tenant_id = ?)`, id); err != nil {
		return fmt.Errorf("清理租户登录令牌失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE tenant_id = ?`, id); err != nil {
		return fmt.Errorf("清理租户账号失败: %w", err)
	}
	agentTables := []string{"agent_sessions", "agent_session_events", "agent_app_states", "agent_user_states"}
	for _, table := range agentTables {
		stmt := fmt.Sprintf(`DELETE FROM %s WHERE app_name LIKE '%%@' || ?`, table)
		if _, err := tx.ExecContext(ctx, stmt, id); err != nil {
			return fmt.Errorf("清理租户智能体数据失败(%s): %w", table, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM tenants WHERE id = ?`, id); err != nil {
		return fmt.Errorf("删除租户失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		logWrite(ctx, "tenant", err)
		return err
	}
	logWrite(ctx, "tenant", nil)
	return nil
}

// Stats 统计租户下的资源数量。
func (r *TenantRepo) Stats(ctx context.Context, id string) (domain.TenantStats, error) {
	var stats domain.TenantStats
	queries := []struct {
		table string
		dest  *int
	}{
		{"sessions", &stats.Sessions},
		{"workspaces", &stats.Workspaces},
		{"knowledge_bases", &stats.KnowledgeBases},
		{"model_configs", &stats.Models},
	}
	for _, item := range queries {
		stmt := fmt.Sprintf(`SELECT COUNT(1) FROM %s WHERE tenant_id = ?`, item.table)
		if err := r.db.QueryRowContext(ctx, stmt, id).Scan(item.dest); err != nil {
			return stats, fmt.Errorf("统计租户资源失败(%s): %w", item.table, err)
		}
	}
	return stats, nil
}

func scanTenant(row rowScanner) (*domain.Tenant, error) {
	var (
		t                    domain.Tenant
		createdAt, updatedAt int64
	)
	err := row.Scan(&t.ID, &t.Name, &t.Code, &t.Status, &t.Remark, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	t.CreatedAt = fromMillis(createdAt)
	t.UpdatedAt = fromMillis(updatedAt)
	return &t, nil
}
