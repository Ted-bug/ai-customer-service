package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// ModelRepo 基于 SQLite 的模型配置仓储。
type ModelRepo struct {
	db     *sql.DB
	secret *secretBox
}

var _ port.ModelRepository = (*ModelRepo)(nil)

// NewModelRepo 创建模型配置仓储。
func NewModelRepo(store *Store) *ModelRepo { return &ModelRepo{db: store.db, secret: store.secret} }

func (r *ModelRepo) enc(plain string) (string, error) {
	if r.secret == nil {
		return plain, nil
	}
	return r.secret.encrypt(plain)
}

func (r *ModelRepo) dec(stored string) (string, error) {
	if stored == "" || r.secret == nil {
		return stored, nil
	}
	return r.secret.decrypt(stored)
}

// ListProviders 查询当前租户的模型平台。
func (r *ModelRepo) ListProviders(ctx context.Context) ([]domain.ModelProvider, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, kind, base_url, api_key, remark, created_at
		FROM model_providers WHERE tenant_id = ? ORDER BY created_at ASC`, tenantID(ctx))
	if err != nil {
		return nil, fmt.Errorf("查询模型平台失败: %w", err)
	}
	defer rows.Close()
	var out []domain.ModelProvider
	for rows.Next() {
		var (
			p         domain.ModelProvider
			createdAt int64
		)
		if err := rows.Scan(&p.ID, &p.Name, &p.Kind, &p.BaseURL, &p.APIKey, &p.Remark, &createdAt); err != nil {
			return nil, err
		}
		if p.APIKey, err = r.dec(p.APIKey); err != nil {
			return nil, err
		}
		p.CreatedAt = fromMillis(createdAt)
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreateProvider 新增模型平台。
func (r *ModelRepo) CreateProvider(ctx context.Context, p *domain.ModelProvider) error {
	apiKey, err := r.enc(p.APIKey)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO model_providers(tenant_id, id, name, kind, base_url, api_key, remark, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		tenantID(ctx), p.ID, p.Name, p.Kind, p.BaseURL, apiKey, p.Remark, p.CreatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建模型平台失败: %w", err)
		logWrite(ctx, "model_provider", err)
		return err
	}
	logWrite(ctx, "model_provider", nil)
	return nil
}

// DeleteProvider 删除模型平台及其模型。
func (r *ModelRepo) DeleteProvider(ctx context.Context, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tid := tenantID(ctx)
	if _, err := tx.ExecContext(ctx, `DELETE FROM model_configs WHERE provider_id = ? AND tenant_id = ?`, id, tid); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM model_providers WHERE id = ? AND tenant_id = ?`, id, tid); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		logWrite(ctx, "model_provider", err)
		return err
	}
	logWrite(ctx, "model_provider", nil)
	return nil
}

const modelColumns = `id, provider_id, provider, name, model, kind, base_url, api_key, temperature, max_tokens, is_default, source, created_at`

// ListModels 查询当前租户的全部模型配置。
func (r *ModelRepo) ListModels(ctx context.Context) ([]domain.ModelConfig, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+modelColumns+` FROM model_configs
		WHERE tenant_id = ? ORDER BY is_default DESC, created_at ASC`, tenantID(ctx))
	if err != nil {
		return nil, fmt.Errorf("查询模型配置失败: %w", err)
	}
	defer rows.Close()
	var out []domain.ModelConfig
	for rows.Next() {
		m, err := r.scanModel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// GetModel 查询单个模型配置。
func (r *ModelRepo) GetModel(ctx context.Context, id string) (*domain.ModelConfig, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+modelColumns+` FROM model_configs WHERE id = ? AND tenant_id = ?`,
		id, tenantID(ctx))
	m, err := r.scanModel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

// GetDefaultModel 查询当前租户的默认模型。
func (r *ModelRepo) GetDefaultModel(ctx context.Context) (*domain.ModelConfig, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+modelColumns+` FROM model_configs
		WHERE tenant_id = ? ORDER BY is_default DESC, created_at ASC LIMIT 1`, tenantID(ctx))
	m, err := r.scanModel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

// CreateModel 新增模型配置。
func (r *ModelRepo) CreateModel(ctx context.Context, m *domain.ModelConfig) error {
	apiKey, err := r.enc(m.APIKey)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO model_configs(tenant_id, `+modelColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tenantID(ctx), m.ID, m.ProviderID, m.Provider, m.Name, m.Model, m.Kind, m.BaseURL, apiKey,
		m.Temperature, m.MaxTokens, boolToInt(m.IsDefault), m.Source, m.CreatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建模型配置失败: %w", err)
		logWrite(ctx, "model", err)
		return err
	}
	logWrite(ctx, "model", nil)
	return nil
}

// UpdateModel 更新模型配置。
func (r *ModelRepo) UpdateModel(ctx context.Context, m *domain.ModelConfig) error {
	apiKey, err := r.enc(m.APIKey)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `UPDATE model_configs SET name = ?, model = ?, kind = ?, base_url = ?,
		api_key = ?, temperature = ?, max_tokens = ? WHERE id = ? AND tenant_id = ?`,
		m.Name, m.Model, m.Kind, m.BaseURL, apiKey, m.Temperature, m.MaxTokens, m.ID, tenantID(ctx))
	if err != nil {
		err = fmt.Errorf("更新模型配置失败: %w", err)
		logWrite(ctx, "model", err)
		return err
	}
	logWrite(ctx, "model", nil)
	return nil
}

// DeleteModel 删除模型配置。
func (r *ModelRepo) DeleteModel(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM model_configs WHERE id = ? AND tenant_id = ?`,
		id, tenantID(ctx)); err != nil {
		err = fmt.Errorf("删除模型配置失败: %w", err)
		logWrite(ctx, "model", err)
		return err
	}
	logWrite(ctx, "model", nil)
	return nil
}

// SetDefaultModel 设置当前租户的默认模型。
func (r *ModelRepo) SetDefaultModel(ctx context.Context, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tid := tenantID(ctx)
	if _, err := tx.ExecContext(ctx, `UPDATE model_configs SET is_default = 0 WHERE tenant_id = ?`, tid); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE model_configs SET is_default = 1 WHERE id = ? AND tenant_id = ?`, id, tid); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		logWrite(ctx, "model", err)
		return err
	}
	logWrite(ctx, "model", nil)
	return nil
}

func (r *ModelRepo) scanModel(row rowScanner) (*domain.ModelConfig, error) {
	var (
		m         domain.ModelConfig
		isDefault int
		createdAt int64
	)
	err := row.Scan(&m.ID, &m.ProviderID, &m.Provider, &m.Name, &m.Model, &m.Kind, &m.BaseURL, &m.APIKey,
		&m.Temperature, &m.MaxTokens, &isDefault, &m.Source, &createdAt)
	if err != nil {
		return nil, err
	}
	if m.APIKey, err = r.dec(m.APIKey); err != nil {
		return nil, err
	}
	m.IsDefault = isDefault == 1
	m.CreatedAt = fromMillis(createdAt)
	return &m, nil
}
