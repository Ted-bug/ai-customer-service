package agentrt

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"trpc.group/trpc-go/trpc-agent-go/tool"
	"trpc.group/trpc-go/trpc-agent-go/tool/mcp"
)

// MCPManager 管理 MCP 服务配置与工具集连接。
type MCPManager struct {
	servers []domain.MCPServer

	mu    sync.Mutex
	cache map[string]*mcp.ToolSet
}

// NewMCPManager 从配置文件加载 MCP 服务列表；文件不存在时返回空管理器。
func NewMCPManager(configPath string) (*MCPManager, error) {
	m := &MCPManager{cache: map[string]*mcp.ToolSet{}}
	if configPath == "" {
		return m, nil
	}
	raw, err := os.ReadFile(filepath.Clean(configPath))
	if err != nil {
		if os.IsNotExist(err) {
			return m, nil
		}
		return nil, fmt.Errorf("读取 MCP 配置失败: %w", err)
	}
	var servers []domain.MCPServer
	if err := json.Unmarshal(raw, &servers); err != nil {
		return nil, fmt.Errorf("解析 MCP 配置失败: %w", err)
	}
	m.servers = servers
	return m, nil
}

// List 返回 MCP 服务配置。
func (m *MCPManager) List() []domain.MCPServer {
	out := make([]domain.MCPServer, len(m.servers))
	copy(out, m.servers)
	return out
}

// ToolSets 按名称构建并初始化 MCP 工具集。连接失败的服务器会被跳过。
func (m *MCPManager) ToolSets(ctx context.Context, names []string) []tool.ToolSet {
	if len(names) == 0 {
		return nil
	}
	enabled := map[string]struct{}{}
	for _, name := range names {
		enabled[name] = struct{}{}
	}
	var out []tool.ToolSet
	for _, server := range m.servers {
		if _, ok := enabled[server.Name]; !ok || !server.Enabled {
			continue
		}
		ts, err := m.toolSet(ctx, server)
		if err != nil {
			continue
		}
		out = append(out, ts)
	}
	return out
}

func (m *MCPManager) toolSet(ctx context.Context, server domain.MCPServer) (*mcp.ToolSet, error) {
	m.mu.Lock()
	if cached, ok := m.cache[server.Name]; ok {
		m.mu.Unlock()
		return cached, nil
	}
	m.mu.Unlock()

	cfg := mcp.ConnectionConfig{
		Transport: server.Transport,
		ServerURL: server.URL,
		Headers:   server.Headers,
		Command:   server.Command,
		Args:      server.Args,
		Timeout:   10 * time.Second,
	}
	ts := mcp.NewMCPToolSet(cfg)
	initCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := ts.Init(initCtx); err != nil {
		_ = ts.Close()
		return nil, err
	}
	m.mu.Lock()
	m.cache[server.Name] = ts
	m.mu.Unlock()
	return ts, nil
}

// Close 关闭全部 MCP 连接。
func (m *MCPManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, ts := range m.cache {
		_ = ts.Close()
		delete(m.cache, name)
	}
}
