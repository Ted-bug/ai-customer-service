package qa

import (
	"context"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// Service 是问答库的读写入口。写操作成功后立即使匹配缓存失效，
// 下一次匹配按需重建，调用方不再需要手动刷新索引。
type Service struct {
	repo    port.QARepository
	matcher *Matcher
}

// NewService 创建问答库服务。
func NewService(repo port.QARepository, matcher *Matcher) *Service {
	return &Service{repo: repo, matcher: matcher}
}

// List 返回当前租户的全部问答。
func (s *Service) List(ctx context.Context) ([]domain.QA, error) {
	return s.repo.List(ctx)
}

// Create 新增问答并失效缓存。
func (s *Service) Create(ctx context.Context, item *domain.QA) error {
	if err := s.repo.Create(ctx, item); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

// Delete 删除问答并失效缓存。
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func (s *Service) invalidate(ctx context.Context) {
	if s.matcher != nil {
		s.matcher.Invalidate(ctx)
	}
}
