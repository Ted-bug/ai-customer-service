package sqlite

import (
	"context"

	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

// tenantID 统一从上下文读取租户 ID。未设置时返回空串，查询不会命中任何租户数据；
// 写入会被数据库的租户约束触发器拒绝。
func tenantID(ctx context.Context) string {
	return tenantctx.ID(ctx)
}
