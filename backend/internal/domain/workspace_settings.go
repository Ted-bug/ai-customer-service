package domain

import (
	"fmt"
	"strings"
)

// 查询改写模式。
const (
	RewriteModeNone      = "none"
	RewriteModeHeuristic = "heuristic"
	RewriteModeLLM       = "llm"
)

// 检索重排模式。
const (
	RerankModeNone    = "none"
	RerankModeKeyword = "keyword"
	RerankModeLLM     = "llm"
)

// DefaultSystemPrompt 所有工作区共享的客服基础提示词。
const DefaultSystemPrompt = `你是「云杉商城」的 AI 客服助手，负责售前咨询、订单售后与产品使用指导。
请保持专业、简洁、有同理心，优先使用给定的知识库资料回答；资料不足时明确说明，不要编造政策与数字。`

// 工作区默认参数，是创建与兜底配置的唯一来源。
const (
	DefaultWorkspaceTemperature  = 0.3
	DefaultWorkspaceTopP         = 0.9
	DefaultWorkspaceMaxTokens    = 2048
	DefaultWorkspaceTopK         = 4
	DefaultWorkspaceRAGThreshold = 0.22
)

// RewriteModes 返回全部改写模式，顺序与前端展示一致。
func RewriteModes() []string {
	return []string{RewriteModeNone, RewriteModeHeuristic, RewriteModeLLM}
}

// RerankModes 返回全部重排模式，顺序与前端展示一致。
func RerankModes() []string {
	return []string{RerankModeNone, RerankModeKeyword, RerankModeLLM}
}

// WorkspacePatch 是创建工作区与局部更新的输入。
// 全部使用指针，区分“未传”与“显式传 0 / false”。
type WorkspacePatch struct {
	Name             *string   `json:"name"`
	Description      *string   `json:"description"`
	SystemPrompt     *string   `json:"systemPrompt"`
	ModelConfigID    *string   `json:"modelConfigId"`
	Temperature      *float64  `json:"temperature"`
	TopP             *float64  `json:"topP"`
	MaxTokens        *int      `json:"maxTokens"`
	TopK             *int      `json:"topK"`
	RAGThreshold     *float64  `json:"ragThreshold"`
	EnableRewrite    *bool     `json:"enableRewrite"`
	RewriteMode      *string   `json:"rewriteMode"`
	EnableRerank     *bool     `json:"enableRerank"`
	RerankMode       *string   `json:"rerankMode"`
	KnowledgeBaseIDs *[]string `json:"knowledgeBaseIds"`
	EnabledTools     *[]string `json:"enabledTools"`
	EnabledSkills    *[]string `json:"enabledSkills"`
	EnabledMCP       *[]string `json:"enabledMcp"`
}

// ApplyTo 把显式传入的字段覆盖到工作区上，未传字段保持原值。
func (p WorkspacePatch) ApplyTo(ws *Workspace) {
	setIf(&ws.Name, p.Name)
	setIf(&ws.Description, p.Description)
	setIf(&ws.SystemPrompt, p.SystemPrompt)
	setIf(&ws.ModelConfigID, p.ModelConfigID)
	setIf(&ws.Temperature, p.Temperature)
	setIf(&ws.TopP, p.TopP)
	setIf(&ws.MaxTokens, p.MaxTokens)
	setIf(&ws.TopK, p.TopK)
	setIf(&ws.RAGThreshold, p.RAGThreshold)
	setIf(&ws.EnableRewrite, p.EnableRewrite)
	setIf(&ws.RewriteMode, p.RewriteMode)
	setIf(&ws.EnableRerank, p.EnableRerank)
	setIf(&ws.RerankMode, p.RerankMode)
	setIf(&ws.KnowledgeBaseIDs, p.KnowledgeBaseIDs)
	setIf(&ws.EnabledTools, p.EnabledTools)
	setIf(&ws.EnabledSkills, p.EnabledSkills)
	setIf(&ws.EnabledMCP, p.EnabledMCP)
}

func setIf[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

// NewWorkspace 返回带完整默认值的工作区配置。
func NewWorkspace() Workspace {
	return Workspace{
		Name:             "未命名工作区",
		Temperature:      DefaultWorkspaceTemperature,
		TopP:             DefaultWorkspaceTopP,
		MaxTokens:        DefaultWorkspaceMaxTokens,
		TopK:             DefaultWorkspaceTopK,
		RAGThreshold:     DefaultWorkspaceRAGThreshold,
		EnableRewrite:    true,
		RewriteMode:      RewriteModeHeuristic,
		EnableRerank:     true,
		RerankMode:       RerankModeKeyword,
		KnowledgeBaseIDs: []string{},
		EnabledTools:     []string{},
		EnabledSkills:    []string{},
		EnabledMCP:       []string{},
	}
}

// FallbackWorkspace 在租户没有任何工作区时使用，不写入数据库。
func FallbackWorkspace() *Workspace {
	ws := NewWorkspace()
	ws.ID = "default"
	ws.Name = "默认工作区"
	return &ws
}

// Normalize 只补齐结构性缺省（名称、模式、空列表），不改动数值。
// 数值字段的合法性由 Validate 判断，避免把 0 误当成“未填写”。
func (w *Workspace) Normalize() {
	if strings.TrimSpace(w.Name) == "" {
		w.Name = "未命名工作区"
	}
	if w.RewriteMode == "" {
		w.RewriteMode = RewriteModeHeuristic
	}
	if w.RerankMode == "" {
		w.RerankMode = RerankModeKeyword
	}
	if w.KnowledgeBaseIDs == nil {
		w.KnowledgeBaseIDs = []string{}
	}
	if w.EnabledTools == nil {
		w.EnabledTools = []string{}
	}
	if w.EnabledSkills == nil {
		w.EnabledSkills = []string{}
	}
	if w.EnabledMCP == nil {
		w.EnabledMCP = []string{}
	}
}

// Validate 校验工作区配置的取值范围与模式取值。
func (w Workspace) Validate() error {
	if strings.TrimSpace(w.Name) == "" {
		return fmt.Errorf("工作区名称不能为空")
	}
	if w.Temperature < 0 || w.Temperature > 2 {
		return fmt.Errorf("temperature 需在 0 到 2 之间")
	}
	if w.TopP <= 0 || w.TopP > 1 {
		return fmt.Errorf("topP 需在 0(不含) 到 1 之间")
	}
	if w.MaxTokens <= 0 {
		return fmt.Errorf("maxTokens 必须大于 0")
	}
	if w.TopK <= 0 {
		return fmt.Errorf("topK 必须大于 0")
	}
	if w.RAGThreshold < 0 || w.RAGThreshold > 1 {
		return fmt.Errorf("ragThreshold 需在 0 到 1 之间")
	}
	if !contains(RewriteModes(), w.RewriteMode) {
		return fmt.Errorf("不支持的改写模式: %s", w.RewriteMode)
	}
	if !contains(RerankModes(), w.RerankMode) {
		return fmt.Errorf("不支持的重排模式: %s", w.RerankMode)
	}
	return nil
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
