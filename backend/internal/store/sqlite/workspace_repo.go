package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// WorkspaceRepo 基于 SQLite 的工作区仓储。
type WorkspaceRepo struct {
	db *sql.DB
}

var _ port.WorkspaceRepository = (*WorkspaceRepo)(nil)

// NewWorkspaceRepo 创建工作区仓储。
func NewWorkspaceRepo(store *Store) *WorkspaceRepo { return &WorkspaceRepo{db: store.db} }

const workspaceColumns = `id, name, description, system_prompt, model_config_id, temperature, top_p,
	max_tokens, top_k, rag_threshold, enable_rewrite, rewrite_mode, enable_rerank, rerank_mode,
	knowledge_base_ids, enabled_tools, enabled_skills, enabled_mcp, created_at, updated_at`

// List 查询当前租户的工作区。
func (r *WorkspaceRepo) List(ctx context.Context) ([]domain.Workspace, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+workspaceColumns+` FROM workspaces
		WHERE tenant_id = ? ORDER BY created_at ASC`, tenantID(ctx))
	if err != nil {
		return nil, fmt.Errorf("查询工作区失败: %w", err)
	}
	defer rows.Close()
	var out []domain.Workspace
	for rows.Next() {
		w, err := scanWorkspace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	return out, rows.Err()
}

// Get 查询单个工作区。
func (r *WorkspaceRepo) Get(ctx context.Context, id string) (*domain.Workspace, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+workspaceColumns+` FROM workspaces WHERE id = ? AND tenant_id = ?`,
		id, tenantID(ctx))
	w, err := scanWorkspace(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

// GetDefault 返回当前租户最早创建的工作区，作为默认工作区。
func (r *WorkspaceRepo) GetDefault(ctx context.Context) (*domain.Workspace, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+workspaceColumns+` FROM workspaces
		WHERE tenant_id = ? ORDER BY created_at ASC LIMIT 1`, tenantID(ctx))
	w, err := scanWorkspace(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

// Create 新增工作区。
func (r *WorkspaceRepo) Create(ctx context.Context, w *domain.Workspace) error {
	kb, _ := json.Marshal(w.KnowledgeBaseIDs)
	tools, _ := json.Marshal(w.EnabledTools)
	skills, _ := json.Marshal(w.EnabledSkills)
	mcp, _ := json.Marshal(w.EnabledMCP)
	_, err := r.db.ExecContext(ctx, `INSERT INTO workspaces(tenant_id, `+workspaceColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tenantID(ctx), w.ID, w.Name, w.Description, w.SystemPrompt, w.ModelConfigID, w.Temperature, w.TopP,
		w.MaxTokens, w.TopK, w.RAGThreshold, boolToInt(w.EnableRewrite), w.RewriteMode,
		boolToInt(w.EnableRerank), w.RerankMode, string(kb), string(tools), string(skills), string(mcp),
		w.CreatedAt.UnixMilli(), w.UpdatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建工作区失败: %w", err)
		logWrite(ctx, "workspace", err)
		return err
	}
	logWrite(ctx, "workspace", nil)
	return nil
}

// Update 更新工作区。
func (r *WorkspaceRepo) Update(ctx context.Context, w *domain.Workspace) error {
	kb, _ := json.Marshal(w.KnowledgeBaseIDs)
	tools, _ := json.Marshal(w.EnabledTools)
	skills, _ := json.Marshal(w.EnabledSkills)
	mcp, _ := json.Marshal(w.EnabledMCP)
	_, err := r.db.ExecContext(ctx, `UPDATE workspaces SET name = ?, description = ?, system_prompt = ?,
		model_config_id = ?, temperature = ?, top_p = ?, max_tokens = ?, top_k = ?, rag_threshold = ?,
		enable_rewrite = ?, rewrite_mode = ?, enable_rerank = ?, rerank_mode = ?, knowledge_base_ids = ?,
		enabled_tools = ?, enabled_skills = ?, enabled_mcp = ?, updated_at = ? WHERE id = ? AND tenant_id = ?`,
		w.Name, w.Description, w.SystemPrompt, w.ModelConfigID, w.Temperature, w.TopP, w.MaxTokens,
		w.TopK, w.RAGThreshold, boolToInt(w.EnableRewrite), w.RewriteMode, boolToInt(w.EnableRerank),
		w.RerankMode, string(kb), string(tools), string(skills), string(mcp), w.UpdatedAt.UnixMilli(), w.ID, tenantID(ctx))
	if err != nil {
		err = fmt.Errorf("更新工作区失败: %w", err)
		logWrite(ctx, "workspace", err)
		return err
	}
	logWrite(ctx, "workspace", nil)
	return nil
}

// Delete 删除工作区。
func (r *WorkspaceRepo) Delete(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM workspaces WHERE id = ? AND tenant_id = ?`,
		id, tenantID(ctx)); err != nil {
		err = fmt.Errorf("删除工作区失败: %w", err)
		logWrite(ctx, "workspace", err)
		return err
	}
	logWrite(ctx, "workspace", nil)
	return nil
}

func scanWorkspace(row rowScanner) (*domain.Workspace, error) {
	var (
		w                           domain.Workspace
		enableRewrite, enableRerank int
		kbIDs, tools, skills, mcp   string
		createdAt, updatedAt        int64
	)
	err := row.Scan(&w.ID, &w.Name, &w.Description, &w.SystemPrompt, &w.ModelConfigID, &w.Temperature,
		&w.TopP, &w.MaxTokens, &w.TopK, &w.RAGThreshold, &enableRewrite, &w.RewriteMode,
		&enableRerank, &w.RerankMode, &kbIDs, &tools, &skills, &mcp, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	w.EnableRewrite = enableRewrite == 1
	w.EnableRerank = enableRerank == 1
	_ = json.Unmarshal([]byte(kbIDs), &w.KnowledgeBaseIDs)
	_ = json.Unmarshal([]byte(tools), &w.EnabledTools)
	_ = json.Unmarshal([]byte(skills), &w.EnabledSkills)
	_ = json.Unmarshal([]byte(mcp), &w.EnabledMCP)
	w.CreatedAt = fromMillis(createdAt)
	w.UpdatedAt = fromMillis(updatedAt)
	return &w, nil
}
