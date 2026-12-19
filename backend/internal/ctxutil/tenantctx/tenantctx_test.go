package tenantctx

import (
	"context"
	"testing"
)

func TestIDRequiresExplicitTenant(t *testing.T) {
	if got := ID(context.Background()); got != "" {
		t.Fatalf("缺少租户上下文时应返回空值，实际 %q", got)
	}
	ctx := With(context.Background(), " tenant_x ")
	if got := ID(ctx); got != "tenant_x" {
		t.Fatalf("应读取显式写入的租户，实际 %q", got)
	}
	if got := ID(With(context.Background(), "  ")); got != "" {
		t.Fatalf("空租户不应写入上下文，实际 %q", got)
	}
}

func TestAgentAppNameDoesNotFallback(t *testing.T) {
	if got := AgentAppName("app", "tenant_x"); got != "app@tenant_x" {
		t.Fatalf("应用名拼接错误: %q", got)
	}
	if got := AgentAppName("app", ""); got != "app@" {
		t.Fatalf("缺少租户时不应回落到默认租户，实际 %q", got)
	}
}
