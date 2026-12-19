package agentrt

import (
	"context"
	"os"

	"github.com/aics/ai-customer-service/internal/domain"
	"trpc.group/trpc-go/trpc-agent-go/skill"
)

// SkillCatalog 负责发现本地 Skill 目录并按工作区过滤。
type SkillCatalog struct {
	repo skill.Repository
	dir  string
}

// NewSkillCatalog 从目录加载 Skill 仓库；目录不存在时返回空目录。
func NewSkillCatalog(dir string) (*SkillCatalog, error) {
	catalog := &SkillCatalog{dir: dir}
	if dir == "" {
		return catalog, nil
	}
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return catalog, nil
		}
		return nil, err
	}
	repo, err := skill.NewFSRepository(dir)
	if err != nil {
		return nil, err
	}
	catalog.repo = repo
	return catalog, nil
}

// List 返回技能清单。
func (c *SkillCatalog) List() []domain.CapabilityItem {
	if c.repo == nil {
		return nil
	}
	summaries := c.repo.Summaries()
	out := make([]domain.CapabilityItem, 0, len(summaries))
	for _, summary := range summaries {
		out = append(out, domain.CapabilityItem{
			Name:        summary.Name,
			DisplayName: summary.Name,
			Description: summary.Description,
			Category:    "skill",
			Source:      "filesystem",
		})
	}
	return out
}

// Repository 返回按启用列表过滤后的技能仓库；未启用任何技能时返回 nil。
func (c *SkillCatalog) Repository(enabled []string) skill.Repository {
	if c.repo == nil || len(enabled) == 0 {
		return nil
	}
	allowed := make(map[string]struct{}, len(enabled))
	for _, name := range enabled {
		allowed[name] = struct{}{}
	}
	return skill.NewFilteredRepository(c.repo, func(_ context.Context, summary skill.Summary) bool {
		_, ok := allowed[summary.Name]
		return ok
	})
}

// Dir 返回技能目录。
func (c *SkillCatalog) Dir() string { return c.dir }
