package bootstrap

import (
	"context"

	"github.com/aics/ai-customer-service/internal/pkg/trace"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

// Provisioner 为新注册企业初始化敏感词、QA、模型、知识库与工作区。
// 它在账号服务构造时注入，避免对象创建后再补接回调。
// 初始化完成后会写入完成标记；失败时标记缺失，由启动流程或后续登录重试。
type Provisioner struct {
	deps   Deps
	states port.TenantProvisioningRepository
}

// NewProvisioner 创建企业初始化器。states 可选，提供后初始化过程可重试。
func NewProvisioner(deps Deps, states ...port.TenantProvisioningRepository) *Provisioner {
	p := &Provisioner{deps: deps}
	if len(states) > 0 {
		p.states = states[0]
	}
	return p
}

// Provision 初始化指定企业的数据，重复调用幂等。
// 已标记完成的企业直接返回，不会再次播种。
func (p *Provisioner) Provision(ctx context.Context, tenantID string) error {
	if p.states != nil {
		done, err := p.states.IsCompleted(ctx, tenantID)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
	if err := Seed(tenantctx.With(ctx, tenantID), p.deps); err != nil {
		return err
	}
	if p.states != nil {
		return p.states.MarkCompleted(ctx, tenantID)
	}
	return nil
}

// RetryPending 重试所有尚未完成初始化的企业。单个企业失败只记录日志，不阻断启动。
func (p *Provisioner) RetryPending(ctx context.Context) {
	if p.states == nil {
		return
	}
	ids, err := p.states.ListPending(ctx)
	if err != nil {
		trace.Logger(ctx, p.deps.Logger).Warn("查询待初始化企业失败", "error", err)
		return
	}
	for _, id := range ids {
		if err := p.Provision(ctx, id); err != nil {
			trace.Logger(ctx, p.deps.Logger).Warn("重试企业初始化失败", "tenantId", id, "error", err)
		}
	}
}
