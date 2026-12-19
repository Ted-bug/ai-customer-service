// Package workspace 负责工作区配置的默认值、校验与持久化。
package workspace

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/port"
)

// ErrInvalid 表示工作区配置未通过校验，接口层据此返回 400。
var ErrInvalid = errors.New("工作区配置无效")

// CapabilityCatalog 是当前进程可用的工具、Skill 与 MCP 名称集合。
type CapabilityCatalog struct {
	Tools  []string
	Skills []string
	MCP    []string
}

// Service 工作区读写服务。
type Service struct {
	repo      port.WorkspaceRepository
	models    port.ModelRepository
	knowledge port.KnowledgeRepository
	sessions  port.SessionRepository
	cap       capsSnapshot
}

type capsSnapshot struct {
	configured bool
	tools      map[string]struct{}
	skills     map[string]struct{}
	mcp        map[string]struct{}
}

// SetReferences 启用模型、知识库与能力名称的引用校验。
// 未调用时只做字段范围校验，供不感知其他模块的单元测试使用。
func (s *Service) SetReferences(models port.ModelRepository, knowledge port.KnowledgeRepository, catalog *CapabilityCatalog) {
	s.models = models
	s.knowledge = knowledge
	if catalog == nil {
		return
	}
	s.cap = capsSnapshot{
		configured: true,
		tools:      nameSet(catalog.Tools),
		skills:     nameSet(catalog.Skills),
		mcp:        nameSet(catalog.MCP),
	}
}

// SetSessions 注入会话仓储，用于删除工作区前检查引用。
func (s *Service) SetSessions(repo port.SessionRepository) {
	s.sessions = repo
}

func nameSet(names []string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	return set
}

func (s *Service) validateReferences(ctx context.Context, ws *domain.Workspace) error {
	if s.models != nil && ws.ModelConfigID != "" {
		if _, err := s.models.GetModel(ctx, ws.ModelConfigID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("%w: 模型配置不存在", ErrInvalid)
			}
			return err
		}
	}
	if s.knowledge != nil {
		for _, id := range ws.KnowledgeBaseIDs {
			if _, err := s.knowledge.GetBase(ctx, id); err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return fmt.Errorf("%w: 知识库不存在: %s", ErrInvalid, id)
				}
				return err
			}
		}
	}
	if !s.cap.configured {
		return nil
	}
	checks := []struct {
		label string
		names []string
		valid map[string]struct{}
	}{
		{"工具", ws.EnabledTools, s.cap.tools},
		{"Skill", ws.EnabledSkills, s.cap.skills},
		{"MCP", ws.EnabledMCP, s.cap.mcp},
	}
	for _, check := range checks {
		for _, name := range check.names {
			if _, ok := check.valid[name]; !ok {
				return fmt.Errorf("%w: 未知的%s: %s", ErrInvalid, check.label, name)
			}
		}
	}
	return nil
}

// NewService 创建工作区服务。
func NewService(repo port.WorkspaceRepository) *Service {
	return &Service{repo: repo}
}

// List 返回当前租户的工作区。
func (s *Service) List(ctx context.Context) ([]domain.Workspace, error) {
	return s.repo.List(ctx)
}

// Get 返回指定工作区，不存在时返回 domain.ErrNotFound。
func (s *Service) Get(ctx context.Context, id string) (*domain.Workspace, error) {
	return s.repo.Get(ctx, id)
}

// Create 用默认值加显式传入的字段创建工作区。
func (s *Service) Create(ctx context.Context, patch domain.WorkspacePatch) (*domain.Workspace, error) {
	ws := domain.NewWorkspace()
	patch.ApplyTo(&ws)
	ws.Normalize()
	if err := ws.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := s.validateReferences(ctx, &ws); err != nil {
		return nil, err
	}
	now := time.Now()
	ws.ID = idgen.New("ws")
	ws.CreatedAt = now
	ws.UpdatedAt = now
	if err := s.repo.Create(ctx, &ws); err != nil {
		return nil, err
	}
	return &ws, nil
}

// Update 把显式传入的字段合并到已有工作区上，未传字段保持原值。
func (s *Service) Update(ctx context.Context, id string, patch domain.WorkspacePatch) (*domain.Workspace, error) {
	existing, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	patch.ApplyTo(existing)
	existing.Normalize()
	if err := existing.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := s.validateReferences(ctx, existing); err != nil {
		return nil, err
	}
	existing.UpdatedAt = time.Now()
	if err := s.repo.Update(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

// Delete 删除指定工作区；仍被会话引用时拒绝删除。
func (s *Service) Delete(ctx context.Context, id string) error {
	if s.sessions != nil {
		count, err := s.sessions.CountByWorkspace(ctx, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return apperr.Conflictf("工作区仍被 %d 个会话使用，无法删除", count)
		}
	}
	return s.repo.Delete(ctx, id)
}
