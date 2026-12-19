// Package report 生成可下载的会话报告（Markdown）。
package report

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
	"github.com/aics/ai-customer-service/internal/pkg/textutil"
)

// Service 报告服务。
type Service struct {
	sessions port.SessionRepository
	events   port.EventRepository
	reports  port.ReportRepository
	dir      string
}

var _ port.ReportService = (*Service)(nil)

// New 创建报告服务。
func New(sessions port.SessionRepository, events port.EventRepository, reports port.ReportRepository, dir string) *Service {
	return &Service{sessions: sessions, events: events, reports: reports, dir: dir}
}

// Build 生成报告正文。
func (s *Service) Build(ctx context.Context, session *domain.Session) (*domain.ReportContent, error) {
	if session == nil {
		return nil, fmt.Errorf("会话不存在")
	}
	clientEvents, err := s.events.List(ctx, session.ID, domain.ChannelClient, 0)
	if err != nil {
		return nil, err
	}
	frameworkEvents, err := s.events.List(ctx, session.ID, domain.ChannelFramework, 0)
	if err != nil {
		return nil, err
	}

	layerCount := map[string]int{}
	for _, evt := range frameworkEvents {
		switch evt.Type {
		case domain.EventGuardBlocked:
			layerCount["敏感词拦截"]++
		case domain.EventQAHit:
			layerCount["QA 直答"]++
		case domain.EventRAGRetrieve:
			layerCount["RAG 检索"]++
		}
	}

	var b strings.Builder
	b.WriteString("# 客服会话报告\n\n")
	b.WriteString("| 项目 | 内容 |\n| --- | --- |\n")
	b.WriteString(fmt.Sprintf("| 会话 ID | `%s` |\n", session.ID))
	b.WriteString(fmt.Sprintf("| 用户 | %s |\n", emptyDash(session.UserID)))
	b.WriteString(fmt.Sprintf("| 状态 | %s |\n", session.Status))
	b.WriteString(fmt.Sprintf("| 消息数 | %d |\n", session.MessageCount))
	b.WriteString(fmt.Sprintf("| 创建时间 | %s |\n", session.CreatedAt.Format("2006-01-02 15:04:05")))
	b.WriteString(fmt.Sprintf("| 生成时间 | %s |\n\n", time.Now().Format("2006-01-02 15:04:05")))

	b.WriteString("## 分层回复概览\n\n")
	if len(layerCount) == 0 {
		b.WriteString("本次会话未触发分层统计。\n\n")
	} else {
		b.WriteString("| 层级 | 次数 |\n| --- | --- |\n")
		for _, name := range []string{"敏感词拦截", "QA 直答", "RAG 检索"} {
			if n, ok := layerCount[name]; ok {
				b.WriteString(fmt.Sprintf("| %s | %d |\n", name, n))
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("## 对话记录\n\n")
	var sources []string
	for _, evt := range clientEvents {
		switch evt.Type {
		case domain.EventUserMessage:
			b.WriteString("### 用户\n\n")
			b.WriteString(evt.Content)
			b.WriteString("\n\n")
		case domain.EventAssistantMessage:
			b.WriteString("### 智能客服\n\n")
			b.WriteString(evt.Content)
			b.WriteString("\n\n")
			if evt.Payload != nil {
				if layer, ok := evt.Payload["layer"].(string); ok && layer != "" {
					b.WriteString(fmt.Sprintf("> 回复层级：%s\n\n", layer))
				}
				if raw, ok := evt.Payload["sources"].([]any); ok {
					for _, item := range raw {
						if m, ok := item.(map[string]any); ok {
							if title, ok := m["title"].(string); ok && title != "" {
								sources = append(sources, title)
							}
						}
					}
				}
			}
		case domain.EventInterrupt:
			b.WriteString("### 中断追问\n\n")
			b.WriteString(evt.Content)
			b.WriteString("\n\n")
		}
	}
	if len(sources) > 0 {
		b.WriteString("## 参考来源\n\n")
		seen := map[string]struct{}{}
		for _, title := range sources {
			if _, ok := seen[title]; ok {
				continue
			}
			seen[title] = struct{}{}
			b.WriteString("- " + title + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## 框架事件统计\n\n")
	typeCount := map[string]int{}
	for _, evt := range frameworkEvents {
		typeCount[evt.Type]++
	}
	if len(typeCount) == 0 {
		b.WriteString("暂无框架事件。\n")
	} else {
		b.WriteString("| 事件类型 | 次数 |\n| --- | --- |\n")
		for name, count := range typeCount {
			b.WriteString(fmt.Sprintf("| `%s` | %d |\n", name, count))
		}
		b.WriteString("\n")
	}
	b.WriteString("---\n\n*本报告由 AI 客服系统自动生成。*\n")

	title := "客服会话报告"
	if session.Title != "" {
		title = "客服会话报告 - " + textutil.Truncate(session.Title, 30)
	}
	filename := fmt.Sprintf("report_%s_%s.md", session.ID, time.Now().Format("20060102_150405"))
	return &domain.ReportContent{Title: title, Filename: filename, Markdown: b.String()}, nil
}

// Generate 生成报告并落盘。报告文件按租户分目录存放，避免跨租户读取。
func (s *Service) Generate(ctx context.Context, session *domain.Session) (*domain.Report, error) {
	content, err := s.Build(ctx, session)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(s.dir, tenantctx.ID(ctx))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建报告目录失败: %w", err)
	}
	path := filepath.Join(dir, content.Filename)
	if err := os.WriteFile(path, []byte(content.Markdown), 0o644); err != nil {
		return nil, fmt.Errorf("写入报告失败: %w", err)
	}
	record := &domain.Report{
		ID:        idgen.New("rep"),
		SessionID: session.ID,
		Title:     content.Title,
		Filename:  content.Filename,
		// 带租户参数，保证浏览器直接点击下载链接时也能落到正确租户目录。
		URL:       "/api/files/reports/" + url.PathEscape(content.Filename) + "?tenantId=" + url.QueryEscape(tenantctx.ID(ctx)),
		CreatedAt: time.Now(),
	}
	if err := s.reports.Create(ctx, record); err != nil {
		return nil, err
	}
	return record, nil
}

// FilePath 校验文件名并返回当前租户下的磁盘路径，防止路径穿越与跨租户访问。
func (s *Service) FilePath(ctx context.Context, filename string) (string, error) {
	base := filepath.Base(filename)
	if base != filename || !strings.HasPrefix(base, "report_") {
		return "", fmt.Errorf("非法的报告文件名")
	}
	tid := tenantctx.ID(ctx)
	path := filepath.Join(s.dir, tid, base)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	return path, nil
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
