package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/aics/ai-customer-service/internal/port"
)

// ProvisioningRepo 记录企业初始化是否完成，用于失败后的重试。
type ProvisioningRepo struct {
	db *sql.DB
}

var _ port.TenantProvisioningRepository = (*ProvisioningRepo)(nil)

// NewProvisioningRepo 创建企业初始化状态仓储。
func NewProvisioningRepo(store *Store) *ProvisioningRepo {
	return &ProvisioningRepo{db: store.db}
}

// IsCompleted 查询企业初始化是否已完成。
func (r *ProvisioningRepo) IsCompleted(ctx context.Context, tenantID string) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx, `SELECT 1 FROM tenant_provisioning WHERE tenant_id = ?`, tenantID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("查询企业初始化状态失败: %w", err)
	}
	return true, nil
}

// MarkCompleted 标记企业初始化已完成，重复调用幂等。
func (r *ProvisioningRepo) MarkCompleted(ctx context.Context, tenantID string) error {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO tenant_provisioning(tenant_id, completed_at)
		VALUES (?, ?) ON CONFLICT(tenant_id) DO NOTHING`, tenantID, time.Now().UnixMilli()); err != nil {
		return fmt.Errorf("记录企业初始化完成失败: %w", err)
	}
	return nil
}

// ListPending 返回尚未完成初始化的企业 ID。
func (r *ProvisioningRepo) ListPending(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT t.id FROM tenants t
		LEFT JOIN tenant_provisioning p ON p.tenant_id = t.id
		WHERE p.tenant_id IS NULL ORDER BY t.created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("查询待初始化企业失败: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("读取待初始化企业失败: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
