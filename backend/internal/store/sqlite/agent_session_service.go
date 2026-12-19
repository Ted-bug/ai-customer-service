package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"trpc.group/trpc-go/trpc-agent-go/event"
	"trpc.group/trpc-go/trpc-agent-go/session"
)

// AgentSessionService 基于 SQLite 的 tRPC-Agent-Go 会话服务实现。
// 只依赖 session.Service 接口，后续可替换为 MySQL/PostgreSQL 实现。
type AgentSessionService struct {
	db *sql.DB
	mu sync.Mutex
}

var _ session.Service = (*AgentSessionService)(nil)

// NewAgentSessionService 创建会话服务。
func NewAgentSessionService(store *Store) *AgentSessionService {
	return &AgentSessionService{db: store.db}
}

// CreateSession 创建会话。
func (s *AgentSessionService) CreateSession(
	ctx context.Context,
	key session.Key,
	state session.StateMap,
	opts ...session.Option,
) (*session.Session, error) {
	if err := key.CheckUserKey(); err != nil {
		return nil, err
	}
	if key.SessionID == "" {
		key.SessionID = uuid.NewString()
	}
	sess := session.NewSession(key.AppName, key.UserID, key.SessionID)
	for k, v := range state {
		sess.SetState(k, v)
	}
	raw, err := json.Marshal(sess.State)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.ExecContext(ctx, `INSERT INTO agent_sessions(app_name, user_id, session_id, state, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(app_name, user_id, session_id) DO UPDATE SET updated_at = excluded.updated_at`,
		key.AppName, key.UserID, key.SessionID, string(raw), nowMillis(), nowMillis())
	if err != nil {
		return nil, fmt.Errorf("创建智能体会话失败: %w", err)
	}
	return s.withScopedState(ctx, key, sess)
}

// GetSession 查询会话，不存在时返回 (nil, nil) 以匹配框架语义。
func (s *AgentSessionService) GetSession(
	ctx context.Context,
	key session.Key,
	opts ...session.Option,
) (*session.Session, error) {
	if err := key.CheckSessionKey(); err != nil {
		return nil, err
	}
	sess, err := s.loadSession(ctx, key, true)
	if err != nil || sess == nil {
		return nil, err
	}
	opt := &session.Options{}
	for _, o := range opts {
		o(opt)
	}
	sess.ApplyEventFiltering(session.WithEventNum(opt.EventNum), session.WithEventTime(opt.EventTime))
	return s.withScopedState(ctx, key, sess)
}

// ListSessions 查询用户会话列表。
func (s *AgentSessionService) ListSessions(
	ctx context.Context,
	userKey session.UserKey,
	opts ...session.Option,
) ([]*session.Session, error) {
	if err := userKey.CheckUserKey(); err != nil {
		return nil, err
	}
	opt := &session.Options{}
	for _, o := range opts {
		o(opt)
	}
	query := `SELECT session_id, state, created_at, updated_at FROM agent_sessions
		WHERE app_name = ? AND user_id = ? ORDER BY updated_at DESC`
	args := []any{userKey.AppName, userKey.UserID}
	if opt.ListSessionPage != nil {
		query += ` LIMIT ? OFFSET ?`
		args = append(args, opt.ListSessionPage.Limit, opt.ListSessionPage.Offset)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询智能体会话失败: %w", err)
	}
	type meta struct {
		id                   string
		state                string
		createdAt, updatedAt int64
	}
	var metas []meta
	for rows.Next() {
		var m meta
		if err := rows.Scan(&m.id, &m.state, &m.createdAt, &m.updatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		metas = append(metas, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]*session.Session, 0, len(metas))
	for _, m := range metas {
		key := session.Key{AppName: userKey.AppName, UserID: userKey.UserID, SessionID: m.id}
		sess := session.NewSession(key.AppName, key.UserID, key.SessionID)
		sess.CreatedAt = fromMillis(m.createdAt)
		sess.UpdatedAt = fromMillis(m.updatedAt)
		_ = json.Unmarshal([]byte(m.state), &sess.State)
		if !opt.ListSessionOnlyMeta {
			evts, err := s.loadEvents(ctx, key)
			if err != nil {
				return nil, err
			}
			sess.Events = evts
		}
		withState, err := s.withScopedState(ctx, key, sess)
		if err != nil {
			return nil, err
		}
		out = append(out, withState)
	}
	return out, nil
}

// DeleteSession 删除会话与事件。
func (s *AgentSessionService) DeleteSession(
	ctx context.Context,
	key session.Key,
	opts ...session.Option,
) error {
	if err := key.CheckSessionKey(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM agent_session_events
		WHERE app_name = ? AND user_id = ? AND session_id = ?`, key.AppName, key.UserID, key.SessionID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM agent_sessions
		WHERE app_name = ? AND user_id = ? AND session_id = ?`, key.AppName, key.UserID, key.SessionID); err != nil {
		return err
	}
	return nil
}

// UpdateAppState 更新应用级状态。
func (s *AgentSessionService) UpdateAppState(ctx context.Context, appName string, state session.StateMap) error {
	return s.updateStateMap(ctx, `INSERT INTO agent_app_states(app_name, state) VALUES (?, ?)
		ON CONFLICT(app_name) DO UPDATE SET state = excluded.state`, appName, state)
}

// DeleteAppState 删除应用级状态键。
func (s *AgentSessionService) DeleteAppState(ctx context.Context, appName string, key string) error {
	return s.deleteStateKey(ctx, `SELECT state FROM agent_app_states WHERE app_name = ?`,
		`UPDATE agent_app_states SET state = ? WHERE app_name = ?`, []any{appName}, key, appName)
}

// ListAppStates 查询应用级状态。
func (s *AgentSessionService) ListAppStates(ctx context.Context, appName string) (session.StateMap, error) {
	return s.readStateMap(ctx, `SELECT state FROM agent_app_states WHERE app_name = ?`, appName)
}

// UpdateUserState 更新用户级状态。
func (s *AgentSessionService) UpdateUserState(ctx context.Context, userKey session.UserKey, state session.StateMap) error {
	if err := userKey.CheckUserKey(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, err := s.readStateMap(ctx, `SELECT state FROM agent_user_states WHERE app_name = ? AND user_id = ?`,
		userKey.AppName, userKey.UserID)
	if err != nil {
		return err
	}
	for k, v := range state {
		existing[k] = v
	}
	raw, _ := json.Marshal(existing)
	_, err = s.db.ExecContext(ctx, `INSERT INTO agent_user_states(app_name, user_id, state) VALUES (?, ?, ?)
		ON CONFLICT(app_name, user_id) DO UPDATE SET state = excluded.state`,
		userKey.AppName, userKey.UserID, string(raw))
	return err
}

// ListUserStates 查询用户级状态。
func (s *AgentSessionService) ListUserStates(ctx context.Context, userKey session.UserKey) (session.StateMap, error) {
	return s.readStateMap(ctx, `SELECT state FROM agent_user_states WHERE app_name = ? AND user_id = ?`,
		userKey.AppName, userKey.UserID)
}

// DeleteUserState 删除用户级状态键。
func (s *AgentSessionService) DeleteUserState(ctx context.Context, userKey session.UserKey, key string) error {
	return s.deleteStateKey(ctx, `SELECT state FROM agent_user_states WHERE app_name = ? AND user_id = ?`,
		`UPDATE agent_user_states SET state = ? WHERE app_name = ? AND user_id = ?`,
		[]any{userKey.AppName, userKey.UserID}, key, userKey.AppName, userKey.UserID)
}

// UpdateSessionState 更新会话级状态。
func (s *AgentSessionService) UpdateSessionState(ctx context.Context, key session.Key, state session.StateMap) error {
	if err := key.CheckSessionKey(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	existing := session.StateMap{}
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT state FROM agent_sessions
		WHERE app_name = ? AND user_id = ? AND session_id = ?`,
		key.AppName, key.UserID, key.SessionID).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &existing)
	}
	for k, v := range state {
		existing[k] = v
	}
	data, _ := json.Marshal(existing)
	_, err = s.db.ExecContext(ctx, `INSERT INTO agent_sessions(app_name, user_id, session_id, state, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(app_name, user_id, session_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at`,
		key.AppName, key.UserID, key.SessionID, string(data), nowMillis(), nowMillis())
	return err
}

// AppendEvent 追加事件并持久化。
func (s *AgentSessionService) AppendEvent(
	ctx context.Context,
	sess *session.Session,
	evt *event.Event,
	opts ...session.Option,
) error {
	if sess == nil {
		return session.ErrNilSession
	}
	key := session.Key{AppName: sess.AppName, UserID: sess.UserID, SessionID: sess.ID}
	if err := key.CheckSessionKey(); err != nil {
		return err
	}
	sess.UpdateUserSession(evt, opts...)
	if evt.Response == nil || evt.IsPartial {
		return nil
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("序列化智能体事件失败: %w", err)
	}
	stateRaw, _ := json.Marshal(sess.State)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO agent_session_events(app_name, user_id, session_id, payload, created_at)
		VALUES (?, ?, ?, ?, ?)`, key.AppName, key.UserID, key.SessionID, string(raw), evt.Timestamp.UnixMilli()); err != nil {
		return fmt.Errorf("写入智能体事件失败: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `UPDATE agent_sessions SET state = ?, updated_at = ? 
		WHERE app_name = ? AND user_id = ? AND session_id = ?`,
		string(stateRaw), nowMillis(), key.AppName, key.UserID, key.SessionID)
	return err
}

// CreateSessionSummary 当前未启用会话摘要，直接返回。
func (s *AgentSessionService) CreateSessionSummary(
	ctx context.Context,
	sess *session.Session,
	filterKey string,
	force bool,
) error {
	return nil
}

// EnqueueSummaryJob 当前未启用异步摘要任务。
func (s *AgentSessionService) EnqueueSummaryJob(
	ctx context.Context,
	sess *session.Session,
	filterKey string,
	force bool,
) error {
	return nil
}

// GetSessionSummaryText 返回空摘要。
func (s *AgentSessionService) GetSessionSummaryText(
	ctx context.Context,
	sess *session.Session,
	opts ...session.SummaryOption,
) (string, bool) {
	return "", false
}

// Close 数据库由 Store 统一管理，这里不关闭。
func (s *AgentSessionService) Close() error { return nil }

// ---- 内部工具方法 ----

func (s *AgentSessionService) loadSession(ctx context.Context, key session.Key, withEvents bool) (*session.Session, error) {
	var (
		stateRaw             string
		createdAt, updatedAt int64
	)
	err := s.db.QueryRowContext(ctx, `SELECT state, created_at, updated_at FROM agent_sessions
		WHERE app_name = ? AND user_id = ? AND session_id = ?`,
		key.AppName, key.UserID, key.SessionID).Scan(&stateRaw, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询智能体会话失败: %w", err)
	}
	sess := session.NewSession(key.AppName, key.UserID, key.SessionID)
	sess.CreatedAt = fromMillis(createdAt)
	sess.UpdatedAt = fromMillis(updatedAt)
	if stateRaw != "" {
		_ = json.Unmarshal([]byte(stateRaw), &sess.State)
	}
	if withEvents {
		evts, err := s.loadEvents(ctx, key)
		if err != nil {
			return nil, err
		}
		sess.Events = evts
	}
	return sess, nil
}

func (s *AgentSessionService) loadEvents(ctx context.Context, key session.Key) ([]event.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT payload FROM agent_session_events
		WHERE app_name = ? AND user_id = ? AND session_id = ? ORDER BY seq ASC`,
		key.AppName, key.UserID, key.SessionID)
	if err != nil {
		return nil, fmt.Errorf("查询智能体事件失败: %w", err)
	}
	defer rows.Close()
	var out []event.Event
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var evt event.Event
		if err := json.Unmarshal([]byte(payload), &evt); err != nil {
			continue
		}
		out = append(out, evt)
	}
	return out, rows.Err()
}

func (s *AgentSessionService) withScopedState(ctx context.Context, key session.Key, sess *session.Session) (*session.Session, error) {
	appState, err := s.ListAppStates(ctx, key.AppName)
	if err != nil {
		return nil, err
	}
	userState, err := s.ListUserStates(ctx, session.UserKey{AppName: key.AppName, UserID: key.UserID})
	if err != nil {
		return nil, err
	}
	for k, v := range appState {
		sess.SetState(session.StateAppPrefix+k, v)
	}
	for k, v := range userState {
		sess.SetState(session.StateUserPrefix+k, v)
	}
	return sess, nil
}

func (s *AgentSessionService) readStateMap(ctx context.Context, query string, args ...any) (session.StateMap, error) {
	out := session.StateMap{}
	var raw string
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out, nil
}

func (s *AgentSessionService) updateStateMap(ctx context.Context, query, name string, state session.StateMap) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, _ := json.Marshal(state)
	_, err := s.db.ExecContext(ctx, query, name, string(raw))
	return err
}

func (s *AgentSessionService) deleteStateKey(
	ctx context.Context,
	selectQuery, updateQuery string,
	selectArgs []any,
	key string,
	updateArgs ...any,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := session.StateMap{}
	var raw string
	err := s.db.QueryRowContext(ctx, selectQuery, selectArgs...).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &state)
	}
	delete(state, key)
	data, _ := json.Marshal(state)
	args := append([]any{string(data)}, updateArgs...)
	_, err = s.db.ExecContext(ctx, updateQuery, args...)
	return err
}
