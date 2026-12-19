// Package agentrt 封装 tRPC-Agent-Go 运行时：模型、工具、技能、MCP 与流式运行。
package agentrt

import (
	"context"
	"fmt"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/port"
	"trpc.group/trpc-go/trpc-agent-go/tool"
	"trpc.group/trpc-go/trpc-agent-go/tool/function"
)

// 内置工具名称。
const (
	ToolSearchKnowledge = "search_knowledge"
	ToolQueryOrder      = "query_order"
	ToolCreateTicket    = "create_ticket"
	ToolTransferHuman   = "transfer_to_human"
	ToolGenerateReport  = "generate_report"
)

// ToolDeps 工具运行期依赖，按会话注入。
type ToolDeps struct {
	SessionID     string
	UserID        string
	Message       string
	Knowledge     port.KnowledgeSource
	KnowledgeIDs  []string
	ReportService port.ReportService
	SessionRepo   port.SessionRepository
}

// ToolSpec 工具元信息 + 构造函数。
type ToolSpec struct {
	Name        string
	DisplayName string
	Description string
	Category    string
	Default     bool
	Build       func(deps ToolDeps) tool.Tool
}

// ToolRegistry 工具注册表。
type ToolRegistry struct {
	specs []ToolSpec
}

// NewToolRegistry 创建包含内置工具的注册表。
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{specs: []ToolSpec{
		{
			Name:        ToolSearchKnowledge,
			DisplayName: "知识库检索",
			Description: "在已配置的知识库中检索资料，适合需要查依据、查条款时使用。",
			Category:    "knowledge",
			Default:     true,
			Build:       buildSearchKnowledgeTool,
		},
		{
			Name:        ToolQueryOrder,
			DisplayName: "订单查询",
			Description: "查询订单状态、物流与金额（演示用模拟数据）。",
			Category:    "business",
			Default:     true,
			Build:       buildQueryOrderTool,
		},
		{
			Name:        ToolCreateTicket,
			DisplayName: "创建工单",
			Description: "为需要跟进的问题创建客服工单，并返回工单号。",
			Category:    "business",
			Default:     true,
			Build:       buildCreateTicketTool,
		},
		{
			Name:        ToolTransferHuman,
			DisplayName: "转人工",
			Description: "用户明确要求人工服务时，转接人工客服。",
			Category:    "business",
			Default:     true,
			Build:       buildTransferHumanTool,
		},
		{
			Name:        ToolGenerateReport,
			DisplayName: "生成会话报告",
			Description: "把当前会话整理成 Markdown 报告，返回下载链接。",
			Category:    "report",
			Default:     true,
			Build:       buildGenerateReportTool,
		},
	}}
}

// List 返回工具元信息。
func (r *ToolRegistry) List() []domain.CapabilityItem {
	out := make([]domain.CapabilityItem, 0, len(r.specs))
	for _, spec := range r.specs {
		out = append(out, domain.CapabilityItem{
			Name:        spec.Name,
			DisplayName: spec.DisplayName,
			Description: spec.Description,
			Category:    spec.Category,
			Source:      "builtin",
		})
	}
	return out
}

// DefaultNames 返回默认启用的工具名。
func (r *ToolRegistry) DefaultNames() []string {
	var out []string
	for _, spec := range r.specs {
		if spec.Default {
			out = append(out, spec.Name)
		}
	}
	return out
}

// Build 根据名称构建工具实例；names 为空表示不启用任何工具。
func (r *ToolRegistry) Build(names []string, deps ToolDeps) []tool.Tool {
	if len(names) == 0 {
		return nil
	}
	selected := make(map[string]struct{}, len(names))
	for _, name := range names {
		selected[name] = struct{}{}
	}
	var out []tool.Tool
	for _, spec := range r.specs {
		if _, ok := selected[spec.Name]; !ok {
			continue
		}
		if spec.Build == nil {
			continue
		}
		out = append(out, spec.Build(deps))
	}
	return out
}

// ---- 具体工具实现 ----

type searchKnowledgeInput struct {
	Query string `json:"query" jsonschema:"description=需要检索的问题或关键词,required"`
}

type knowledgeItem struct {
	Title   string  `json:"title"`
	Snippet string  `json:"snippet"`
	Score   float64 `json:"score"`
}

type searchKnowledgeOutput struct {
	Count   int             `json:"count"`
	Results []knowledgeItem `json:"results"`
}

func buildSearchKnowledgeTool(deps ToolDeps) tool.Tool {
	fn := func(ctx context.Context, in searchKnowledgeInput) (searchKnowledgeOutput, error) {
		if deps.Knowledge == nil {
			return searchKnowledgeOutput{}, fmt.Errorf("知识库未配置")
		}
		chunks, err := deps.Knowledge.Search(ctx, deps.KnowledgeIDs, in.Query, 4)
		if err != nil {
			return searchKnowledgeOutput{}, err
		}
		out := searchKnowledgeOutput{Count: len(chunks)}
		for _, chunk := range chunks {
			out.Results = append(out.Results, knowledgeItem{
				Title:   chunk.Title,
				Snippet: truncateRunes(chunk.Content, 200),
				Score:   chunk.Score,
			})
		}
		return out, nil
	}
	return function.NewFunctionTool(fn,
		function.WithName(ToolSearchKnowledge),
		function.WithDescription("在知识库中检索资料，返回标题、片段与相关度分数。"),
	)
}

type queryOrderInput struct {
	OrderID string `json:"orderId" jsonschema:"description=订单号,required"`
}

type queryOrderOutput struct {
	OrderID    string `json:"orderId"`
	Status     string `json:"status"`
	Amount     string `json:"amount"`
	Logistics  string `json:"logistics"`
	UpdatedAt  string `json:"updatedAt"`
	IsMockData bool   `json:"isMockData"`
}

func buildQueryOrderTool(_ ToolDeps) tool.Tool {
	fn := func(_ context.Context, in queryOrderInput) (queryOrderOutput, error) {
		if in.OrderID == "" {
			return queryOrderOutput{}, fmt.Errorf("订单号不能为空")
		}
		// 演示数据：根据订单号尾号生成稳定结果。
		statuses := []string{"已支付，等待发货", "已发货，运输中", "已签收", "退款处理中"}
		idx := int(in.OrderID[len(in.OrderID)-1]) % len(statuses)
		return queryOrderOutput{
			OrderID:    in.OrderID,
			Status:     statuses[idx],
			Amount:     "¥299.00",
			Logistics:  "顺丰速运 SF" + in.OrderID,
			UpdatedAt:  time.Now().Format("2006-01-02 15:04"),
			IsMockData: true,
		}, nil
	}
	return function.NewFunctionTool(fn,
		function.WithName(ToolQueryOrder),
		function.WithDescription("根据订单号查询订单状态与物流信息（演示数据）。"),
	)
}

type createTicketInput struct {
	Summary  string `json:"summary" jsonschema:"description=问题摘要,required"`
	Priority string `json:"priority" jsonschema:"description=优先级：low/medium/high"`
}

type createTicketOutput struct {
	TicketID  string `json:"ticketId"`
	Status    string `json:"status"`
	Priority  string `json:"priority"`
	CreatedAt string `json:"createdAt"`
}

func buildCreateTicketTool(deps ToolDeps) tool.Tool {
	fn := func(_ context.Context, in createTicketInput) (createTicketOutput, error) {
		if in.Summary == "" {
			return createTicketOutput{}, fmt.Errorf("问题摘要不能为空")
		}
		priority := in.Priority
		if priority == "" {
			priority = "medium"
		}
		return createTicketOutput{
			TicketID:  idgen.New("ticket"),
			Status:    "已创建，等待客服处理",
			Priority:  priority,
			CreatedAt: time.Now().Format("2006-01-02 15:04:05"),
		}, nil
	}
	return function.NewFunctionTool(fn,
		function.WithName(ToolCreateTicket),
		function.WithDescription("创建客服工单，返回工单号与状态。"),
	)
}

type transferHumanInput struct {
	Reason string `json:"reason" jsonschema:"description=转人工原因"`
}

type transferHumanOutput struct {
	Queue    string `json:"queue"`
	TicketID string `json:"ticketId"`
	WaitTip  string `json:"waitTip"`
}

func buildTransferHumanTool(_ ToolDeps) tool.Tool {
	fn := func(_ context.Context, in transferHumanInput) (transferHumanOutput, error) {
		return transferHumanOutput{
			Queue:    "人工客服-售后组",
			TicketID: idgen.New("ticket"),
			WaitTip:  "已为你转接人工客服，当前排队约 2 分钟，请保持会话在线。",
		}, nil
	}
	return function.NewFunctionTool(fn,
		function.WithName(ToolTransferHuman),
		function.WithDescription("转接人工客服并返回排队信息。"),
	)
}

type generateReportInput struct {
	Title string `json:"title" jsonschema:"description=报告标题，可选"`
}

type generateReportOutput struct {
	Title    string `json:"title"`
	Download string `json:"download"`
	Filename string `json:"filename"`
	ReportID string `json:"reportId"`
}

func buildGenerateReportTool(deps ToolDeps) tool.Tool {
	fn := func(ctx context.Context, in generateReportInput) (generateReportOutput, error) {
		if deps.ReportService == nil || deps.SessionRepo == nil {
			return generateReportOutput{}, fmt.Errorf("报告服务未配置")
		}
		session, err := deps.SessionRepo.Get(ctx, deps.SessionID)
		if err != nil {
			return generateReportOutput{}, err
		}
		report, err := deps.ReportService.Generate(ctx, session)
		if err != nil {
			return generateReportOutput{}, err
		}
		return generateReportOutput{
			Title:    report.Title,
			Download: report.URL,
			Filename: report.Filename,
			ReportID: report.ID,
		}, nil
	}
	return function.NewFunctionTool(fn,
		function.WithName(ToolGenerateReport),
		function.WithDescription("生成当前会话的 Markdown 报告，返回可下载链接。"),
	)
}

func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}
