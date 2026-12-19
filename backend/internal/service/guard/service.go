package guard

import (
	"context"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// Service 是敏感词库的读写入口。写操作成功后立即使拦截缓存失效，
// 下一次检测按需重建，调用方不再需要手动刷新词库。
type Service struct {
	repo  port.SensitiveRuleRepository
	guard *SensitiveGuard
}

// NewService 创建敏感词服务。
func NewService(repo port.SensitiveRuleRepository, guard *SensitiveGuard) *Service {
	return &Service{repo: repo, guard: guard}
}

// List 返回当前租户的全部敏感词规则。
func (s *Service) List(ctx context.Context) ([]domain.SensitiveRule, error) {
	return s.repo.List(ctx)
}

// Create 新增规则并失效缓存。
func (s *Service) Create(ctx context.Context, rule *domain.SensitiveRule) error {
	if err := s.repo.Create(ctx, rule); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

// Delete 删除规则并失效缓存。
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func (s *Service) invalidate(ctx context.Context) {
	if s.guard != nil {
		s.guard.Invalidate(ctx)
	}
}
