package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/port"
)

// ErrInvalidInput 表示会话引用了不存在的工作区或模型。
var ErrInvalidInput = errors.New("会话配置无效")

// SessionService 承载会话归属与生命周期规则，HTTP 层不再直接拼接这些业务逻辑。
type SessionService struct {
	sessions   port.SessionRepository
	events     port.EventRepository
	workspaces port.WorkspaceRepository
	models     port.ModelRepository
}

// NewSessionService 创建会话服务。
func NewSessionService(
	sessions port.SessionRepository,
	events port.EventRepository,
	workspaces port.WorkspaceRepository,
	models port.ModelRepository,
) *SessionService {
	return &SessionService{sessions: sessions, events: events, workspaces: workspaces, models: models}
}

// validateRefs 校验显式传入的工作区与模型存在且属于当前租户。
func (s *SessionService) validateRefs(ctx context.Context, workspaceID, modelConfigID string) error {
	if workspaceID != "" {
		if _, err := s.workspaces.Get(ctx, workspaceID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("%w: 工作区不存在", ErrInvalidInput)
			}
			return err
		}
	}
	if modelConfigID != "" {
		if _, err := s.models.GetModel(ctx, modelConfigID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("%w: 模型配置不存在", ErrInvalidInput)
			}
			return err
		}
	}
	return nil
}

// CreateInput 创建会话的输入。
type CreateInput struct {
	Title         string
	WorkspaceID   string
	ModelConfigID string
}

// UpdateInput 局部更新会话的输入，nil 表示保持原值。
type UpdateInput struct {
	Title         *string
	WorkspaceID   *string
	ModelConfigID *string
	Status        *string
}

// List 返回指定用户的会话。
func (s *SessionService) List(ctx context.Context, userID string) ([]domain.Session, error) {
	return s.sessions.List(ctx, userID)
}

// Create 为指定用户创建会话，未指定工作区时使用租户默认工作区。
func (s *SessionService) Create(ctx context.Context, userID string, in CreateInput) (*domain.Session, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "新会话"
	}
	workspaceID := in.WorkspaceID
	if workspaceID != "" {
		if err := s.validateRefs(ctx, workspaceID, in.ModelConfigID); err != nil {
			return nil, err
		}
	} else if err := s.validateRefs(ctx, "", in.ModelConfigID); err != nil {
		return nil, err
	}
	if workspaceID == "" {
		ws, err := s.workspaces.GetDefault(ctx)
		if err == nil {
			workspaceID = ws.ID
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	now := time.Now()
	session := &domain.Session{
		ID:            idgen.New("sess"),
		UserID:        userID,
		Title:         title,
		Status:        domain.SessionActive,
		WorkspaceID:   workspaceID,
		ModelConfigID: in.ModelConfigID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.sessions.Create(ctx, session); err != nil {
		return nil, err
	}
	return session, nil
}

// GetOwned 返回会话；不存在或不属于该用户时统一返回 domain.ErrNotFound，
// 避免调用方（以及接口响应）泄露他人会话是否存在。
func (s *SessionService) GetOwned(ctx context.Context, id, userID string) (*domain.Session, error) {
	session, err := s.sessions.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if session.UserID != userID {
		return nil, domain.ErrNotFound
	}
	return session, nil
}

// UpdateOwned 局部更新属于该用户的会话。
func (s *SessionService) UpdateOwned(ctx context.Context, id, userID string, in UpdateInput) (*domain.Session, error) {
	session, err := s.GetOwned(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if in.Title != nil {
		session.Title = *in.Title
	}
	if in.WorkspaceID != nil {
		session.WorkspaceID = *in.WorkspaceID
	}
	if in.ModelConfigID != nil {
		session.ModelConfigID = *in.ModelConfigID
	}
	if in.Status != nil {
		session.Status = domain.SessionStatus(*in.Status)
	}
	// 只校验本次显式修改的引用，避免更新标题等字段时被无关的既有配置阻塞。
	if in.WorkspaceID != nil {
		if err := s.validateRefs(ctx, *in.WorkspaceID, ""); err != nil {
			return nil, err
		}
	}
	if in.ModelConfigID != nil {
		if err := s.validateRefs(ctx, "", *in.ModelConfigID); err != nil {
			return nil, err
		}
	}
	session.UpdatedAt = time.Now()
	if err := s.sessions.Update(ctx, session); err != nil {
		return nil, err
	}
	return session, nil
}

// DeleteOwned 删除属于该用户的会话及其事件。
func (s *SessionService) DeleteOwned(ctx context.Context, id, userID string) error {
	session, err := s.GetOwned(ctx, id, userID)
	if err != nil {
		return err
	}
	return s.sessions.DeleteWithEvents(ctx, session.ID)
}

// MessagesOwned 返回会话的 C 端消息。
func (s *SessionService) MessagesOwned(ctx context.Context, id, userID string) ([]domain.Event, error) {
	session, err := s.GetOwned(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	return s.events.List(ctx, session.ID, domain.ChannelClient, 0)
}

// EventsOwned 返回会话事件，channel 为空表示全部。
func (s *SessionService) EventsOwned(ctx context.Context, id, userID, channel string, limit int) ([]domain.Event, error) {
	session, err := s.GetOwned(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	return s.events.List(ctx, session.ID, channel, limit)
}
