// Package config 负责集中读取环境变量配置。
// 所有可配置项都集中在此文件，便于部署时调整。
package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultEncryptionKey 仅用于本地开发；生产环境必须通过 DATA_ENCRYPTION_KEY 覆盖。
const DefaultEncryptionKey = "dev-insecure-key-change-me"

// Config 服务配置，全部可通过环境变量覆盖。
type Config struct {
	// Addr HTTP 服务监听地址。
	Addr string
	// AppName 注册到 tRPC-Agent-Go Runner 的应用名。
	AppName string
	// DataDir 数据目录（SQLite、报告文件）。
	DataDir string
	// DBPath SQLite 数据库文件路径。
	DBPath string
	// ReportsDir 报告输出目录。
	ReportsDir string
	// StaticDir 前端构建产物目录，存在时由后端直接托管。
	StaticDir string
	// ConfigDir 种子数据目录（敏感词、QA、知识库、Skill、MCP 配置）。
	ConfigDir string

	// 默认模型配置（用于首次启动播种）。
	DefaultModelKind    string
	DefaultModelName    string
	DefaultModelBaseURL string
	DefaultModelAPIKey  string

	// Embedding 维度（哈希词向量），便于后续替换为远程向量服务。
	EmbeddingDim int
	// StreamChunkDelayMS Mock 模型的流式输出节奏，便于前端观察打字效果。
	StreamChunkDelayMS int
	// MaxHistoryTurns 注入改写/检索的历史轮数。
	MaxHistoryTurns int
	// EncryptionKey 加密落库的模型 API Key。更换密钥会导致已存密钥无法解密。
	EncryptionKey string
	// CORSAllowOrigins 允许跨域访问的来源列表，支持精确来源或 *。
	CORSAllowOrigins []string
	// SeedDemo 是否在启动时创建演示企业与演示账号并播种演示数据。
	// 生产环境应设为 false，新注册企业仍会获得自己的初始化数据。
	SeedDemo bool
}

// Load 从环境变量加载配置，未设置的项使用默认值。
// 设置了但格式非法的整数/布尔值会直接报错，不再静默回退默认值。
func Load() (*Config, error) {
	var problems []string
	intValue := func(key string, def int) int {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s 需为整数，当前值 %q", key, v))
			return def
		}
		return n
	}
	boolValue := func(key string, def bool) bool {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			return def
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s 需为布尔值（true/false），当前值 %q", key, v))
			return def
		}
		return b
	}
	dataDir := env("DATA_DIR", "./data")
	cfg := &Config{
		Addr:                env("SERVER_ADDR", ":8080"),
		AppName:             env("APP_NAME", "ai-customer-service"),
		DataDir:             dataDir,
		DBPath:              env("DB_PATH", filepath.Join(dataDir, "app.db")),
		ReportsDir:          env("REPORTS_DIR", filepath.Join(dataDir, "reports")),
		StaticDir:           env("STATIC_DIR", "../frontend/dist"),
		ConfigDir:           env("CONFIG_DIR", "./configs"),
		DefaultModelKind:    env("MODEL_KIND", "mock"),
		DefaultModelName:    env("MODEL_NAME", "mock-chat"),
		DefaultModelBaseURL: env("MODEL_BASE_URL", ""),
		DefaultModelAPIKey:  env("MODEL_API_KEY", ""),
		EmbeddingDim:        intValue("EMBEDDING_DIM", 384),
		StreamChunkDelayMS:  intValue("STREAM_CHUNK_DELAY_MS", 18),
		MaxHistoryTurns:     intValue("MAX_HISTORY_TURNS", 6),
		SeedDemo:            boolValue("SEED_DEMO", true),
		EncryptionKey:       env("DATA_ENCRYPTION_KEY", DefaultEncryptionKey),
		CORSAllowOrigins:    envList("CORS_ALLOW_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173"),
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("环境变量格式错误: %s", strings.Join(problems, "; "))
	}
	return cfg, nil
}

func envList(key, def string) []string {
	raw := env(key, def)
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if item := strings.TrimSpace(part); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// Validate 检查启动配置是否可用，把配错的环境变量尽早暴露出来，
// 而不是静默回退后在运行期出现难以定位的问题。
func (c *Config) Validate() error {
	var problems []string
	if strings.TrimSpace(c.Addr) == "" {
		problems = append(problems, "SERVER_ADDR 不能为空")
	} else if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		problems = append(problems, "SERVER_ADDR 需为 host:port 格式")
	}
	if strings.TrimSpace(c.AppName) == "" {
		problems = append(problems, "APP_NAME 不能为空")
	}
	if strings.TrimSpace(c.DBPath) == "" {
		problems = append(problems, "DB_PATH 不能为空")
	}
	if strings.TrimSpace(c.ReportsDir) == "" {
		problems = append(problems, "REPORTS_DIR 不能为空")
	}
	if c.DefaultModelKind != "mock" && c.DefaultModelKind != "openai" {
		problems = append(problems, "MODEL_KIND 仅支持 mock 或 openai")
	}
	if c.EmbeddingDim <= 0 || c.EmbeddingDim > 8192 {
		problems = append(problems, "EMBEDDING_DIM 需在 1 到 8192 之间")
	}
	if c.MaxHistoryTurns <= 0 {
		problems = append(problems, "MAX_HISTORY_TURNS 必须大于 0")
	}
	if c.StreamChunkDelayMS < 0 {
		problems = append(problems, "STREAM_CHUNK_DELAY_MS 不能为负数")
	}
	if c.SeedDemo {
		if strings.TrimSpace(c.ConfigDir) == "" {
			problems = append(problems, "开启 SEED_DEMO 时 CONFIG_DIR 不能为空")
		} else if info, err := os.Stat(c.ConfigDir); err != nil || !info.IsDir() {
			problems = append(problems, fmt.Sprintf("CONFIG_DIR 不存在或不是目录: %s", c.ConfigDir))
		}
	}
	if len(strings.TrimSpace(c.EncryptionKey)) < 16 {
		problems = append(problems, "DATA_ENCRYPTION_KEY 不能为空且至少 16 个字符")
	}
	if len(problems) > 0 {
		return fmt.Errorf("配置校验失败: %s", strings.Join(problems, "; "))
	}
	return nil
}
