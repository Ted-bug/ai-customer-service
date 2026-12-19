// Package sqlite 提供基于 SQLite 的存储实现。
// 通过接口注入，后续可平滑替换为 MySQL / PostgreSQL 等实现。
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store 聚合所有 SQLite 仓储。
type Store struct {
	db     *sql.DB
	secret *secretBox
}

// Option 是打开存储时的可选配置。
type Option func(*openConfig) error

type openConfig struct {
	encryptionKey string
}

// WithEncryptionKey 指定敏感字段加密密钥；未指定时按明文存储，仅供测试使用。
func WithEncryptionKey(key string) Option {
	return func(cfg *openConfig) error {
		cfg.encryptionKey = key
		return nil
	}
}

// Open 打开数据库并执行建表语句。
func Open(ctx context.Context, path string, opts ...Option) (*Store, error) {
	var cfg openConfig
	for _, opt := range opts {
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}
	var box *secretBox
	if strings.TrimSpace(cfg.encryptionKey) != "" {
		var err error
		box, err = newSecretBox(cfg.encryptionKey)
		if err != nil {
			return nil, fmt.Errorf("初始化敏感字段加密失败: %w", err)
		}
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建数据目录失败: %w", err)
		}
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 失败: %w", err)
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接 SQLite 失败: %w", err)
	}
	s := &Store{db: db, secret: box}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Ready 检查数据库连通性与迁移状态，供就绪探针使用。
func (s *Store) Ready(ctx context.Context) error {
	if err := s.db.PingContext(ctx); err != nil {
		return fmt.Errorf("数据库不可用: %w", err)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		return fmt.Errorf("迁移状态不可用: %w", err)
	}
	if count == 0 {
		return errors.New("数据库尚未完成迁移")
	}
	return nil
}

// Close 关闭数据库连接。
func (s *Store) Close() error { return s.db.Close() }

// DB 暴露底层连接，供 tRPC-Agent-Go 会话服务复用。
func (s *Store) DB() *sql.DB { return s.db }

// migration 是一次按版本号记录的数据库结构变更。
type migration struct {
	version string
	name    string
	run     func(context.Context) error
}

// migrations 按版本顺序声明全部结构变更。新变更只能追加在末尾。
func (s *Store) migrations() []migration {
	return []migration{
		{version: "202612180001", name: "baseline schema", run: s.migrateBaseline},
	}
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("创建迁移版本表失败: %w", err)
	}
	for _, m := range s.migrations() {
		var exists int
		err := s.db.QueryRowContext(ctx, `SELECT 1 FROM schema_migrations WHERE version = ?`, m.version).Scan(&exists)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("查询迁移版本失败: %w", err)
		}
		if err := m.run(ctx); err != nil {
			return fmt.Errorf("执行迁移 %s(%s) 失败: %w", m.version, m.name, err)
		}
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO schema_migrations(version, name, applied_at)
			VALUES (?, ?, ?)`, m.version, m.name, time.Now().UnixMilli()); err != nil {
			return fmt.Errorf("记录迁移 %s 失败: %w", m.version, err)
		}
	}
	return nil
}

// migrateBaseline 创建全部表、索引、约束触发器和初始化状态表。
func (s *Store) migrateBaseline(ctx context.Context) error {
	for _, stmt := range schemaStatements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("初始化数据库结构失败: %w", err)
		}
	}
	for _, stmt := range tenantIndexStatements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("创建租户索引失败: %w", err)
		}
	}
	if err := s.ensureProvisioningTable(ctx); err != nil {
		return err
	}
	if err := s.ensureTenantGuards(ctx); err != nil {
		return err
	}
	return s.ensureTenantVersionTriggers(ctx)
}

// ensureProvisioningTable 创建企业初始化状态表。
func (s *Store) ensureProvisioningTable(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS tenant_provisioning (
		tenant_id TEXT PRIMARY KEY,
		completed_at INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("创建企业初始化状态表失败: %w", err)
	}
	return nil
}

// ensureTenantVersionTriggers 在租户数据写入的同一事务内递增数据版本。
// 版本落库，因此其他实例的缓存即使无法收到进程内失效通知，也能在下次读取时发现变化。
func (s *Store) ensureTenantVersionTriggers(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS tenant_data_versions (
		tenant_id TEXT NOT NULL,
		resource TEXT NOT NULL,
		version INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (tenant_id, resource)
	)`); err != nil {
		return fmt.Errorf("创建数据版本表失败: %w", err)
	}
	for _, table := range tenantScopedTables {
		for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
			tenantExpr := "NEW.tenant_id"
			if op == "DELETE" {
				tenantExpr = "OLD.tenant_id"
			}
			stmt := fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS trg_%s_version_%s
				AFTER %s ON %s
				BEGIN
					INSERT INTO tenant_data_versions(tenant_id, resource, version)
					VALUES (%s, '%s', 1)
					ON CONFLICT(tenant_id, resource) DO UPDATE SET version = version + 1;
				END`, table, strings.ToLower(op), op, table, tenantExpr, table)
			if _, err := s.db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("创建数据版本触发器 %s 失败: %w", table, err)
			}
		}
	}
	return nil
}

// ensureTenantGuards 为受租户隔离的表安装写入约束：tenant_id 为空时直接报错，
// 防止遗漏租户上下文的代码把数据写进不可见的“空租户”。
func (s *Store) ensureTenantGuards(ctx context.Context) error {
	for _, table := range tenantScopedTables {
		for _, action := range []string{"INSERT", "UPDATE"} {
			stmt := fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS trg_%s_tenant_%s
				BEFORE %s ON %s
				WHEN NEW.tenant_id IS NULL OR NEW.tenant_id = ''
				BEGIN SELECT RAISE(ABORT, 'tenant context required'); END`,
				table, strings.ToLower(action), action, table)
			if _, err := s.db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("创建租户约束触发器 %s 失败: %w", table, err)
			}
		}
	}
	return nil
}

// tenantScopedTables 所有需要按租户隔离的业务表。
var tenantScopedTables = []string{
	"sessions",
	"events",
	"qa_pairs",
	"sensitive_rules",
	"knowledge_bases",
	"knowledge_documents",
	"knowledge_chunks",
	"model_providers",
	"model_configs",
	"workspaces",
	"reports",
}

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS tenants (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		code TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'active',
		remark TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS uq_tenants_code ON tenants(code) WHERE code <> ''`,
	`CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'active',
		workspace_id TEXT NOT NULL DEFAULT '',
		model_config_id TEXT NOT NULL DEFAULT '',
		pending_question TEXT NOT NULL DEFAULT '',
		last_message TEXT NOT NULL DEFAULT '',
		message_count INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id, updated_at DESC)`,
	`CREATE TABLE IF NOT EXISTS events (
		seq INTEGER PRIMARY KEY AUTOINCREMENT,
		tenant_id TEXT NOT NULL,
		id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		channel TEXT NOT NULL,
		type TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT '',
		content TEXT NOT NULL DEFAULT '',
		payload TEXT NOT NULL DEFAULT '{}',
		request_id TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_events_session ON events(session_id, channel, seq)`,
	`CREATE TABLE IF NOT EXISTS qa_pairs (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		question TEXT NOT NULL,
		answer TEXT NOT NULL,
		category TEXT NOT NULL DEFAULT '',
		tags TEXT NOT NULL DEFAULT '[]',
		priority INTEGER NOT NULL DEFAULT 0,
		enabled INTEGER NOT NULL DEFAULT 1,
		hit_count INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS sensitive_rules (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		word TEXT NOT NULL,
		category TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS knowledge_bases (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		name TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'local',
		description TEXT NOT NULL DEFAULT '',
		endpoint TEXT NOT NULL DEFAULT '',
		api_key TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS knowledge_documents (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		kb_id TEXT NOT NULL,
		title TEXT NOT NULL,
		source TEXT NOT NULL DEFAULT '',
		content TEXT NOT NULL,
		chunk_num INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_docs_kb ON knowledge_documents(kb_id, created_at DESC)`,
	`CREATE TABLE IF NOT EXISTS knowledge_chunks (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		kb_id TEXT NOT NULL,
		doc_id TEXT NOT NULL,
		title TEXT NOT NULL,
		seq INTEGER NOT NULL,
		content TEXT NOT NULL,
		embedding TEXT NOT NULL DEFAULT '[]',
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_chunks_kb ON knowledge_chunks(kb_id)`,
	`CREATE INDEX IF NOT EXISTS idx_chunks_doc ON knowledge_chunks(doc_id)`,
	`CREATE TABLE IF NOT EXISTS model_providers (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		base_url TEXT NOT NULL DEFAULT '',
		api_key TEXT NOT NULL DEFAULT '',
		remark TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS model_configs (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		provider_id TEXT NOT NULL DEFAULT '',
		provider TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL,
		model TEXT NOT NULL,
		kind TEXT NOT NULL,
		base_url TEXT NOT NULL DEFAULT '',
		api_key TEXT NOT NULL DEFAULT '',
		temperature REAL NOT NULL DEFAULT 0.3,
		max_tokens INTEGER NOT NULL DEFAULT 2048,
		is_default INTEGER NOT NULL DEFAULT 0,
		source TEXT NOT NULL DEFAULT 'manual',
		created_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS workspaces (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		system_prompt TEXT NOT NULL DEFAULT '',
		model_config_id TEXT NOT NULL DEFAULT '',
		temperature REAL NOT NULL DEFAULT 0.3,
		top_p REAL NOT NULL DEFAULT 0.9,
		max_tokens INTEGER NOT NULL DEFAULT 2048,
		top_k INTEGER NOT NULL DEFAULT 4,
		rag_threshold REAL NOT NULL DEFAULT 0.22,
		enable_rewrite INTEGER NOT NULL DEFAULT 1,
		rewrite_mode TEXT NOT NULL DEFAULT 'heuristic',
		enable_rerank INTEGER NOT NULL DEFAULT 1,
		rerank_mode TEXT NOT NULL DEFAULT 'keyword',
		knowledge_base_ids TEXT NOT NULL DEFAULT '[]',
		enabled_tools TEXT NOT NULL DEFAULT '[]',
		enabled_skills TEXT NOT NULL DEFAULT '[]',
		enabled_mcp TEXT NOT NULL DEFAULT '[]',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS reports (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		title TEXT NOT NULL,
		filename TEXT NOT NULL,
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_reports_session ON reports(session_id, created_at DESC)`,
	// 账号与登录态。账号归属决定租户，请求不再信任客户端传入的租户标识。
	`CREATE TABLE IF NOT EXISTS users (
		id TEXT PRIMARY KEY,
		tenant_id TEXT NOT NULL,
		username TEXT NOT NULL,
		password_hash TEXT NOT NULL,
		display_name TEXT NOT NULL DEFAULT '',
		role TEXT NOT NULL DEFAULT 'member',
		status TEXT NOT NULL DEFAULT 'active',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS uq_users_username ON users(username)`,
	`CREATE INDEX IF NOT EXISTS idx_users_tenant ON users(tenant_id, created_at)`,
	`CREATE TABLE IF NOT EXISTS auth_tokens (
		token_hash TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		expires_at INTEGER NOT NULL,
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_auth_tokens_user ON auth_tokens(user_id)`,
	// 以下表服务于 tRPC-Agent-Go 的 session.Service 实现。
	// 租户隔离通过「应用名@租户ID」实现，因此无需额外租户列。
	`CREATE TABLE IF NOT EXISTS agent_sessions (
		app_name TEXT NOT NULL,
		user_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		state TEXT NOT NULL DEFAULT '{}',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		PRIMARY KEY (app_name, user_id, session_id)
	)`,
	`CREATE TABLE IF NOT EXISTS agent_session_events (
		seq INTEGER PRIMARY KEY AUTOINCREMENT,
		app_name TEXT NOT NULL,
		user_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		payload TEXT NOT NULL,
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_agent_events_session ON agent_session_events(app_name, user_id, session_id, seq)`,
	`CREATE TABLE IF NOT EXISTS agent_app_states (
		app_name TEXT PRIMARY KEY,
		state TEXT NOT NULL DEFAULT '{}'
	)`,
	`CREATE TABLE IF NOT EXISTS agent_user_states (
		app_name TEXT NOT NULL,
		user_id TEXT NOT NULL,
		state TEXT NOT NULL DEFAULT '{}',
		PRIMARY KEY (app_name, user_id)
	)`,
}

// tenantIndexStatements 租户维度索引。
var tenantIndexStatements = []string{
	`CREATE INDEX IF NOT EXISTS idx_sessions_tenant ON sessions(tenant_id, user_id, updated_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_events_tenant ON events(tenant_id, session_id, channel, seq)`,
	`CREATE INDEX IF NOT EXISTS idx_qa_tenant ON qa_pairs(tenant_id, priority DESC)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS uq_sensitive_tenant_word ON sensitive_rules(tenant_id, word)`,
	`CREATE INDEX IF NOT EXISTS idx_kb_tenant ON knowledge_bases(tenant_id, created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_docs_tenant ON knowledge_documents(tenant_id, kb_id, created_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_chunks_tenant ON knowledge_chunks(tenant_id, kb_id)`,
	`CREATE INDEX IF NOT EXISTS idx_providers_tenant ON model_providers(tenant_id, created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_models_tenant ON model_configs(tenant_id, is_default DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_workspaces_tenant ON workspaces(tenant_id, created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_reports_tenant ON reports(tenant_id, session_id, created_at DESC)`,
}

func nowMillis() int64 { return time.Now().UnixMilli() }

func fromMillis(ms int64) time.Time { return time.UnixMilli(ms) }

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
