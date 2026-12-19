package domain

import "testing"

func TestNewWorkspaceIsValidAndAllowsZeroValues(t *testing.T) {
	ws := NewWorkspace()
	if err := ws.Validate(); err != nil {
		t.Fatalf("默认工作区应当合法: %v", err)
	}
	ws.Temperature = 0
	ws.RAGThreshold = 0
	ws.EnableRewrite = false
	ws.EnableRerank = false
	if err := ws.Validate(); err != nil {
		t.Fatalf("零温度与零阈值应当是合法配置: %v", err)
	}
}

func TestWorkspaceValidateRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Workspace)
	}{
		{"负温度", func(w *Workspace) { w.Temperature = -0.1 }},
		{"topP 为零", func(w *Workspace) { w.TopP = 0 }},
		{"阈值超界", func(w *Workspace) { w.RAGThreshold = 1.1 }},
		{"未知改写模式", func(w *Workspace) { w.RewriteMode = "magic" }},
		{"未知重排模式", func(w *Workspace) { w.RerankMode = "magic" }},
		{"token 上限为零", func(w *Workspace) { w.MaxTokens = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := NewWorkspace()
			tc.mutate(&ws)
			if err := ws.Validate(); err == nil {
				t.Fatalf("期望校验失败")
			}
		})
	}
}

func TestNormalizeFillsStructureWithoutTouchingNumbers(t *testing.T) {
	ws := Workspace{Temperature: 0, RAGThreshold: 0}
	ws.Normalize()
	if ws.Name == "" || ws.RewriteMode == "" || ws.RerankMode == "" {
		t.Fatalf("结构性缺省未被补齐: %+v", ws)
	}
	if ws.KnowledgeBaseIDs == nil || ws.EnabledTools == nil || ws.EnabledSkills == nil || ws.EnabledMCP == nil {
		t.Fatalf("列表字段应归一化为空切片: %+v", ws)
	}
	if ws.Temperature != 0 || ws.RAGThreshold != 0 {
		t.Fatalf("Normalize 不应改动数值字段: %+v", ws)
	}
}
