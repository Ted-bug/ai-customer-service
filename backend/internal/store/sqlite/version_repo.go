package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// VersionRepo 读取租户数据版本，供检索缓存判断是否需要重建。
type VersionRepo struct {
	db *sql.DB
}

// NewVersionRepo 创建数据版本读取器。
func NewVersionRepo(store *Store) *VersionRepo { return &VersionRepo{db: store.db} }

// Versions 返回指定资源的当前版本；从未写入过的资源版本为 0。
func (r *VersionRepo) Versions(ctx context.Context, resources ...string) (map[string]int64, error) {
	out := make(map[string]int64, len(resources))
	if len(resources) == 0 {
		return out, nil
	}
	for _, name := range resources {
		out[name] = 0
	}
	tid := tenantID(ctx)
	if tid == "" {
		// 缺少租户上下文时没有可命中的数据，保持版本 0，读取路径不会加载任何数据。
		return out, nil
	}
	args := make([]any, 0, len(resources)+1)
	args = append(args, tid)
	for _, name := range resources {
		args = append(args, name)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(resources)), ",")
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(
		`SELECT resource, version FROM tenant_data_versions
		 WHERE tenant_id = ? AND resource IN (%s)`, placeholders), args...)
	if err != nil {
		return nil, fmt.Errorf("读取数据版本失败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var resource string
		var version int64
		if err := rows.Scan(&resource, &version); err != nil {
			return nil, fmt.Errorf("读取数据版本失败: %w", err)
		}
		out[resource] = version
	}
	return out, rows.Err()
}
