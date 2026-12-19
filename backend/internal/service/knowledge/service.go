package knowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/pkg/singleflight"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
	"github.com/aics/ai-customer-service/internal/pkg/textutil"
)

// tenantScope 单个租户的知识库元数据与向量索引，租户之间互不可见。
type tenantScope struct {
	versions map[string]int64
	bases    map[string]domain.KnowledgeBase
	index    *localIndex
}

// cacheResources 是参与知识库索引构建的表，任一表写入都会递增版本。
var cacheResources = []string{"knowledge_bases", "knowledge_documents", "knowledge_chunks"}

// Service 知识库服务：聚合本地知识库与第三方知识库检索，按租户隔离索引。
type Service struct {
	repo       port.KnowledgeRepository
	workspaces port.WorkspaceRepository
	embedder   port.Embedder
	versions   port.DataVersionReader
	chunk      ChunkOptions
	client     *http.Client
	logger     *slog.Logger

	mu     sync.RWMutex
	scopes map[string]*tenantScope
	group  singleflight.Group
}

var _ port.KnowledgeManager = (*Service)(nil)

// NewService 创建知识库服务并加载当前租户索引。
// versions 可选；提供后每次检索都会校对数据版本，其他实例的写入同样能被感知。
func NewService(ctx context.Context, repo port.KnowledgeRepository, embedder port.Embedder, versions ...port.DataVersionReader) (*Service, error) {
	s := &Service{
		repo:     repo,
		embedder: embedder,
		chunk:    DefaultChunkOptions(),
		client:   &http.Client{Timeout: 8 * time.Second},
		scopes:   make(map[string]*tenantScope),
		logger:   slog.Default(),
	}
	if len(versions) > 0 {
		s.versions = versions[0]
	}
	if err := s.Reload(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// SetWorkspaces 注入工作区仓储，用于删除知识库前检查引用。
func (s *Service) SetWorkspaces(repo port.WorkspaceRepository) {
	s.workspaces = repo
}

// SetLogger 注入日志器，使知识库检索/入库日志带上 traceId。
func (s *Service) SetLogger(logger *slog.Logger) {
	if logger != nil {
		s.logger = logger
	}
}

func (s *Service) currentVersions(ctx context.Context) (map[string]int64, error) {
	if s.versions == nil {
		return map[string]int64{}, nil
	}
	return s.versions.Versions(ctx, cacheResources...)
}

func sameVersions(a, b map[string]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for resource, version := range a {
		if b[resource] != version {
			return false
		}
	}
	return true
}

// Reload 重新加载当前租户的知识库元数据与切片索引；并发调用会合并为一次加载。
func (s *Service) Reload(ctx context.Context) error {
	return s.group.Do("kb:"+tenantctx.ID(ctx), func() error { return s.reload(ctx) })
}

func (s *Service) reload(ctx context.Context) error {
	versions, err := s.currentVersions(ctx)
	if err != nil {
		return err
	}
	bases, err := s.repo.ListBases(ctx)
	if err != nil {
		return err
	}
	chunks, err := s.repo.ListChunks(ctx, nil)
	if err != nil {
		return err
	}
	baseMap := make(map[string]domain.KnowledgeBase, len(bases))
	for _, b := range bases {
		baseMap[b.ID] = b
	}
	idx := newLocalIndex()
	for _, chunk := range chunks {
		idx.add(chunk)
	}
	s.mu.Lock()
	s.scopes[tenantctx.ID(ctx)] = &tenantScope{versions: versions, bases: baseMap, index: idx}
	s.mu.Unlock()
	trace.Logger(ctx, s.logger).Debug("知识库索引加载完成",
		"tenantId", tenantctx.ID(ctx), "bases", len(baseMap), "chunks", len(chunks))
	return nil
}

// Invalidate 丢弃指定租户的索引缓存，下一次检索时从存储重建。
func (s *Service) Invalidate(ctx context.Context) {
	s.mu.Lock()
	delete(s.scopes, tenantctx.ID(ctx))
	s.mu.Unlock()
}

// ListBases 返回当前租户的知识库列表。
func (s *Service) ListBases(ctx context.Context) ([]domain.KnowledgeBase, error) {
	return s.repo.ListBases(ctx)
}

// CreateBase 新增知识库并使索引缓存失效。
func (s *Service) CreateBase(ctx context.Context, kb *domain.KnowledgeBase) error {
	if err := s.repo.CreateBase(ctx, kb); err != nil {
		return err
	}
	s.Invalidate(ctx)
	return nil
}

// DeleteBase 删除知识库并使索引缓存失效；仍被工作区引用时拒绝删除。
func (s *Service) DeleteBase(ctx context.Context, id string) error {
	if s.workspaces != nil {
		list, err := s.workspaces.List(ctx)
		if err != nil {
			return err
		}
		for _, ws := range list {
			for _, kbID := range ws.KnowledgeBaseIDs {
				if kbID == id {
					return apperr.Conflictf("知识库仍被工作区「%s」使用，请先调整工作区配置", ws.Name)
				}
			}
		}
	}
	if err := s.repo.DeleteBase(ctx, id); err != nil {
		return err
	}
	s.Invalidate(ctx)
	return nil
}

// ListDocuments 返回某个知识库下的文档列表。
func (s *Service) ListDocuments(ctx context.Context, kbID string) ([]domain.KnowledgeDocument, error) {
	return s.repo.ListDocuments(ctx, kbID)
}

// scopeFor 返回当前租户的索引；首次访问或数据版本变化时重建。
func (s *Service) scopeFor(ctx context.Context) (*tenantScope, error) {
	tid := tenantctx.ID(ctx)
	versions, err := s.currentVersions(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	scope := s.scopes[tid]
	s.mu.RUnlock()
	if scope != nil && sameVersions(scope.versions, versions) {
		return scope, nil
	}
	if err := s.Reload(ctx); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if scope = s.scopes[tid]; scope != nil {
		return scope, nil
	}
	return nil, fmt.Errorf("知识库索引加载失败")
}

// ImportDocument 切片、向量化并入库。
func (s *Service) ImportDocument(ctx context.Context, doc *domain.KnowledgeDocument) (*domain.KnowledgeDocument, error) {
	if strings.TrimSpace(doc.Content) == "" {
		return nil, fmt.Errorf("文档内容不能为空")
	}
	if doc.ID == "" {
		doc.ID = idgen.New("doc")
	}
	if doc.CreatedAt.IsZero() {
		doc.CreatedAt = time.Now()
	}
	parts := Chunk(doc.Content, s.chunk)
	if len(parts) == 0 {
		return nil, fmt.Errorf("文档切片为空")
	}
	embedInputs := make([]string, len(parts))
	for i, part := range parts {
		embedInputs[i] = doc.Title + "\n" + part
	}
	vectors, err := s.embedder.Embed(ctx, embedInputs)
	if err != nil {
		return nil, fmt.Errorf("文档向量化失败: %w", err)
	}
	chunks := make([]domain.KnowledgeChunk, 0, len(parts))
	for i, part := range parts {
		chunks = append(chunks, domain.KnowledgeChunk{
			ID:        idgen.New("chk"),
			KBID:      doc.KBID,
			DocID:     doc.ID,
			Title:     doc.Title,
			Seq:       i,
			Content:   part,
			Embedding: vectors[i],
			CreatedAt: time.Now(),
		})
	}
	doc.ChunkNum = len(chunks)
	if err := s.repo.CreateDocument(ctx, doc, chunks); err != nil {
		return nil, err
	}
	// 缓存可能尚未加载；直接追加会与后续从存储重建的内容重复，因此统一失效。
	s.Invalidate(ctx)
	trace.Logger(ctx, s.logger).Info("知识文档入库",
		"tenantId", tenantctx.ID(ctx), "kbId", doc.KBID, "docId", doc.ID, "chunks", len(chunks))
	return doc, nil
}

// DeleteDocument 删除文档并使索引缓存失效。
func (s *Service) DeleteDocument(ctx context.Context, id string) error {
	if err := s.repo.DeleteDocument(ctx, id); err != nil {
		return err
	}
	s.Invalidate(ctx)
	trace.Logger(ctx, s.logger).Info("删除知识文档", "tenantId", tenantctx.ID(ctx), "docId", id)
	return nil
}

// Search 混合检索：本地向量 + 关键词，融合第三方知识库结果。仅检索当前租户数据。
func (s *Service) Search(ctx context.Context, kbIDs []string, query string, topK int) ([]domain.RetrievedChunk, error) {
	if topK <= 0 {
		topK = 4
	}
	vectors, err := s.embedder.Embed(ctx, []string{query})
	if err != nil {
		trace.Logger(ctx, s.logger).Error("知识检索向量化失败", "query", textutil.Truncate(query, 120), "error", err)
		return nil, err
	}
	scope, err := s.scopeFor(ctx)
	if err != nil {
		return nil, err
	}
	bases := make(map[string]domain.KnowledgeBase, len(scope.bases))
	for k, v := range scope.bases {
		bases[k] = v
	}

	results := scope.index.search(query, vectors[0], kbIDs, topK*2)

	// 第三方知识库检索。
	targets := kbIDs
	if len(targets) == 0 {
		for id := range bases {
			targets = append(targets, id)
		}
	}
	for _, id := range targets {
		base, ok := bases[id]
		if !ok || base.Kind != domain.KnowledgeExternal || base.Endpoint == "" {
			continue
		}
		extra, err := s.searchExternal(ctx, base, query, topK)
		if err != nil {
			// 第三方不可用时降级为本地结果，不阻断主流程。
			trace.Logger(ctx, s.logger).Warn("第三方知识库检索失败",
				"kbId", base.ID, "endpoint", base.Endpoint, "error", err)
			continue
		}
		results = append(results, extra...)
	}

	sort.SliceStable(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	if len(results) > topK {
		results = results[:topK]
	}
	trace.Logger(ctx, s.logger).Debug("知识检索完成",
		"tenantId", tenantctx.ID(ctx), "query", textutil.Truncate(query, 120),
		"kbIds", len(kbIDs), "results", len(results))
	return results, nil
}

type externalResponse struct {
	Items []struct {
		ID      string  `json:"id"`
		Title   string  `json:"title"`
		Content string  `json:"content"`
		Score   float64 `json:"score"`
	} `json:"items"`
	Data []struct {
		ID      string  `json:"id"`
		Title   string  `json:"title"`
		Content string  `json:"content"`
		Score   float64 `json:"score"`
	} `json:"data"`
}

func (s *Service) searchExternal(ctx context.Context, base domain.KnowledgeBase, query string, topK int) ([]domain.RetrievedChunk, error) {
	payload, _ := json.Marshal(map[string]any{
		"query":         query,
		"top_k":         topK,
		"knowledge_ids": []string{base.ID},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if base.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+base.APIKey)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("第三方知识库返回状态码 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var parsed externalResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	items := parsed.Items
	if len(items) == 0 {
		items = parsed.Data
	}
	out := make([]domain.RetrievedChunk, 0, len(items))
	for i, item := range items {
		score := item.Score
		if score <= 0 {
			score = 0.6
		}
		out = append(out, domain.RetrievedChunk{
			ChunkID:      fmt.Sprintf("ext_%s_%d", base.ID, i),
			KBID:         base.ID,
			Title:        item.Title,
			Content:      item.Content,
			Score:        score,
			VectorScore:  score,
			KeywordScore: score,
			Origin:       "external",
		})
	}
	return out, nil
}

// localIndex 内存向量索引。
type localIndex struct {
	mu    sync.RWMutex
	items []indexedChunk
}

type indexedChunk struct {
	chunk  domain.KnowledgeChunk
	tokens []string
}

func newLocalIndex() *localIndex { return &localIndex{} }

func (i *localIndex) add(chunk domain.KnowledgeChunk) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.items = append(i.items, indexedChunk{
		chunk:  chunk,
		tokens: textutil.Tokens(chunk.Title + " " + chunk.Content),
	})
}

func (i *localIndex) search(query string, qvec []float64, kbIDs []string, topK int) []domain.RetrievedChunk {
	allowed := map[string]struct{}{}
	for _, id := range kbIDs {
		allowed[id] = struct{}{}
	}
	qTokens := textutil.Tokens(query)
	i.mu.RLock()
	defer i.mu.RUnlock()
	type scored struct {
		chunk domain.RetrievedChunk
	}
	candidates := make([]scored, 0, len(i.items))
	for _, item := range i.items {
		if len(allowed) > 0 {
			if _, ok := allowed[item.chunk.KBID]; !ok {
				continue
			}
		}
		vectorScore := textutil.Cosine(qvec, item.chunk.Embedding)
		keywordScore := textutil.Overlap(qTokens, item.tokens)
		titleScore := textutil.Overlap(qTokens, textutil.Tokens(item.chunk.Title))
		score := 0.68*vectorScore + 0.26*keywordScore + 0.06*titleScore
		if score < 0.05 {
			continue
		}
		candidates = append(candidates, scored{chunk: domain.RetrievedChunk{
			ChunkID:      item.chunk.ID,
			DocID:        item.chunk.DocID,
			KBID:         item.chunk.KBID,
			Title:        item.chunk.Title,
			Content:      item.chunk.Content,
			Score:        score,
			VectorScore:  vectorScore,
			KeywordScore: keywordScore,
			Origin:       "local",
		}})
	}
	sort.SliceStable(candidates, func(a, b int) bool {
		return candidates[a].chunk.Score > candidates[b].chunk.Score
	})
	if len(candidates) > topK {
		candidates = candidates[:topK]
	}
	out := make([]domain.RetrievedChunk, len(candidates))
	for idx := range candidates {
		out[idx] = candidates[idx].chunk
	}
	return out
}
