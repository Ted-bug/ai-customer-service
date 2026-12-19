// Package tenancy 负责企业信息的查询与修改规则。
package tenancy

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/port"
)

// Service 企业信息服务。
type Service struct {
	repo port.TenantRepository
}

// NewService 创建企业信息服务。
func NewService(repo port.TenantRepository) *Service {
	return &Service{repo: repo}
}

// Get 返回当前企业及资源统计。统计失败不影响企业信息本身。
func (s *Service) Get(ctx context.Context, tenantID string) (*domain.Tenant, error) {
	tenant, err := s.repo.Get(ctx, tenantID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, apperr.NotFoundf("企业不存在")
		}
		return nil, err
	}
	if stats, err := s.repo.Stats(ctx, tenant.ID); err == nil {
		tenant.Stats = &stats
	}
	return tenant, nil
}

// UpdateInput 企业信息的局部更新输入。
type UpdateInput struct {
	Name   *string `json:"name"`
	Code   *string `json:"code"`
	Remark *string `json:"remark"`
	Status *string `json:"status"`
}

// Update 校验并保存企业信息。
func (s *Service) Update(ctx context.Context, tenantID string, in UpdateInput) (*domain.Tenant, error) {
	tenant, err := s.repo.Get(ctx, tenantID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, apperr.NotFoundf("企业不存在")
		}
		return nil, err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		tenant.Name = strings.TrimSpace(*in.Name)
	}
	if in.Code != nil {
		code := strings.ToUpper(strings.TrimSpace(*in.Code))
		if code == "" {
			return nil, apperr.Invalidf("企业编码不能为空")
		}
		if existing, err := s.repo.GetByCode(ctx, code); err == nil && existing.ID != tenant.ID {
			return nil, apperr.Conflictf("企业编码已存在")
		} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
		tenant.Code = code
	}
	if in.Remark != nil {
		tenant.Remark = strings.TrimSpace(*in.Remark)
	}
	if in.Status != nil && strings.TrimSpace(*in.Status) != tenant.Status {
		return nil, apperr.Invalidf("演示环境不支持自助停用企业")
	}
	tenant.UpdatedAt = time.Now()
	if err := s.repo.Update(ctx, tenant); err != nil {
		return nil, err
	}
	if stats, err := s.repo.Stats(ctx, tenant.ID); err == nil {
		tenant.Stats = &stats
	}
	return tenant, nil
}
