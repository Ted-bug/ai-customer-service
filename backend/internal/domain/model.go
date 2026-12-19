package domain

import "time"

// 模型接入类型。
const (
	ModelKindMock   = "mock"
	ModelKindOpenAI = "openai"
)

// ModelProvider 模型平台（例如 OpenAI 兼容网关、DeepSeek 平台）。
type ModelProvider struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	BaseURL   string    `json:"baseUrl"`
	APIKey    string    `json:"-"`
	HasAPIKey bool      `json:"hasApiKey"`
	Remark    string    `json:"remark,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// ModelConfig 单个可调用的模型配置。
type ModelConfig struct {
	ID          string    `json:"id"`
	ProviderID  string    `json:"providerId"`
	Provider    string    `json:"provider"`
	Name        string    `json:"name"`
	Model       string    `json:"model"`
	Kind        string    `json:"kind"`
	BaseURL     string    `json:"baseUrl,omitempty"`
	APIKey      string    `json:"-"`
	HasAPIKey   bool      `json:"hasApiKey"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"maxTokens"`
	IsDefault   bool      `json:"isDefault"`
	Source      string    `json:"source"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Workspace 工作区配置，决定一轮对话的模型、检索与能力开关。
type Workspace struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	SystemPrompt     string    `json:"systemPrompt"`
	ModelConfigID    string    `json:"modelConfigId"`
	Temperature      float64   `json:"temperature"`
	TopP             float64   `json:"topP"`
	MaxTokens        int       `json:"maxTokens"`
	TopK             int       `json:"topK"`
	RAGThreshold     float64   `json:"ragThreshold"`
	EnableRewrite    bool      `json:"enableRewrite"`
	RewriteMode      string    `json:"rewriteMode"`
	EnableRerank     bool      `json:"enableRerank"`
	RerankMode       string    `json:"rerankMode"`
	KnowledgeBaseIDs []string  `json:"knowledgeBaseIds"`
	EnabledTools     []string  `json:"enabledTools"`
	EnabledSkills    []string  `json:"enabledSkills"`
	EnabledMCP       []string  `json:"enabledMcp"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// MCPServer MCP 服务配置（从 configs/mcp.json 读取）。
type MCPServer struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Transport   string            `json:"transport"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	URL         string            `json:"url,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Enabled     bool              `json:"enabled"`
}
