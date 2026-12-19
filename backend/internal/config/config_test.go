package config

import (
	"strings"
	"testing"
)

func validConfig() *Config {
	return &Config{
		Addr: ":8080", AppName: "test", DBPath: "./data/app.db", ReportsDir: "./data/reports",
		DefaultModelKind: "mock", EmbeddingDim: 384, MaxHistoryTurns: 6, StreamChunkDelayMS: 18,
		EncryptionKey: "unit-test-encryption-key",
	}
}

func TestValidateAcceptsValidConfig(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("合法配置不应报错: %v", err)
	}
}

func TestValidateReportsAllProblems(t *testing.T) {
	cfg := validConfig()
	cfg.Addr = "8080"
	cfg.EmbeddingDim = 0
	cfg.DefaultModelKind = "unknown"
	cfg.MaxHistoryTurns = 0
	cfg.SeedDemo = true
	cfg.ConfigDir = "./not-exist-config-dir"
	cfg.EncryptionKey = "short"
	err := cfg.Validate()
	if err == nil {
		t.Fatal("非法配置应校验失败")
	}
	for _, keyword := range []string{"SERVER_ADDR", "EMBEDDING_DIM", "MODEL_KIND", "MAX_HISTORY_TURNS", "CONFIG_DIR", "DATA_ENCRYPTION_KEY"} {
		if !strings.Contains(err.Error(), keyword) {
			t.Fatalf("错误信息应包含 %s: %v", keyword, err)
		}
	}
}

func TestLoadRejectsMalformedEnv(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "abc")
	t.Setenv("SEED_DEMO", "maybe")
	if _, err := Load(); err == nil {
		t.Fatal("非法环境变量应返回错误，而不是静默回退默认值")
	}
}

func TestLoadParsesValidEnv(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "")
	t.Setenv("SEED_DEMO", "")
	t.Setenv("STREAM_CHUNK_DELAY_MS", "5")
	t.Setenv("SEED_DEMO", "false")
	t.Setenv("CORS_ALLOW_ORIGINS", "https://a.example.com, https://b.example.com")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("合法环境变量不应报错: %v", err)
	}
	if cfg.StreamChunkDelayMS != 5 || cfg.SeedDemo {
		t.Fatalf("解析结果不正确: %+v", cfg)
	}
	if len(cfg.CORSAllowOrigins) != 2 || cfg.CORSAllowOrigins[0] != "https://a.example.com" || cfg.CORSAllowOrigins[1] != "https://b.example.com" {
		t.Fatalf("跨域白名单解析不正确: %+v", cfg.CORSAllowOrigins)
	}
}
