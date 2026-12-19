package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/aics/ai-customer-service/internal/service/auth"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// 演示租户 ID 集中定义在此，生产注册的企业使用动态生成的租户 ID。
const (
	DemoYunshanTenantID = "tenant_demo_yunshan"
	DemoHorizonTenantID = "tenant_demo_horizon"
)

// demoTenants 内置演示企业。仅在 SEED_DEMO=true 时创建，便于直接体验多租户隔离。
var demoTenants = []struct {
	ID     string
	Name   string
	Code   string
	Remark string
}{
	{ID: DemoYunshanTenantID, Name: "云杉商城", Code: "YUNSHAN", Remark: "默认演示企业，包含完整帮助文档"},
	{ID: DemoHorizonTenantID, Name: "星河科技", Code: "HORIZON", Remark: "第二家演示企业，用于验证租户数据隔离"},
}

// demoAccounts 内置演示账号。账号归属决定租户，登录后无需再传租户标识。
var demoAccounts = []struct {
	ID          string
	TenantID    string
	Username    string
	Password    string
	DisplayName string
	Role        string
}{
	{ID: "web-user", TenantID: DemoYunshanTenantID, Username: "admin", Password: "admin123", DisplayName: "云杉管理员", Role: domain.RoleOwner},
	{ID: "user_horizon_admin", TenantID: DemoHorizonTenantID, Username: "horizon", Password: "horizon123", DisplayName: "星河管理员", Role: domain.RoleOwner},
}

// EnsureTenants 幂等创建演示租户，返回当前全部租户。
func EnsureTenants(ctx context.Context, repo port.TenantRepository, logger *slog.Logger) ([]domain.Tenant, error) {
	for _, item := range demoTenants {
		if _, err := repo.Get(ctx, item.ID); err == nil {
			continue
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
		now := time.Now()
		tenant := &domain.Tenant{
			ID:        item.ID,
			Name:      item.Name,
			Code:      item.Code,
			Status:    domain.TenantActive,
			Remark:    item.Remark,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := repo.Create(ctx, tenant); err != nil {
			return nil, fmt.Errorf("创建演示租户失败: %w", err)
		}
		logger.Info("已创建演示租户", "tenantId", tenant.ID, "name", tenant.Name)
	}
	return repo.List(ctx)
}

// EnsureUsers 幂等创建演示账号；已存在时只校正角色，不覆盖密码与显示名。
func EnsureUsers(ctx context.Context, users port.UserRepository, logger *slog.Logger) error {
	for _, item := range demoAccounts {
		existing, err := users.GetByUsername(ctx, item.Username)
		if err == nil {
			if existing.Role != item.Role {
				existing.Role = item.Role
				existing.UpdatedAt = time.Now()
				if err := users.Update(ctx, existing); err != nil {
					return err
				}
			}
			continue
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		hash, err := auth.HashPassword(item.Password)
		if err != nil {
			return err
		}
		now := time.Now()
		user := &domain.User{
			ID:           item.ID,
			TenantID:     item.TenantID,
			Username:     item.Username,
			PasswordHash: hash,
			DisplayName:  item.DisplayName,
			Role:         item.Role,
			Status:       domain.UserActive,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := users.Create(ctx, user); err != nil {
			return fmt.Errorf("创建演示账号失败: %w", err)
		}
		logger.Info("已创建演示账号", "username", item.Username, "tenantId", item.TenantID)
	}
	return nil
}
