package domain

import "time"

// 知识库类型。
const (
	// KnowledgeLocal 本地知识库，文档入库后使用向量+关键词混合检索。
	KnowledgeLocal = "local"
	// KnowledgeExternal 第三方知识库，通过 HTTP 接口检索。
	KnowledgeExternal = "external"
)

// KnowledgeBase 知识库。
type KnowledgeBase struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"`
	Description string    `json:"description"`
	Endpoint    string    `json:"endpoint,omitempty"`
	APIKey      string    `json:"apiKey,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// KnowledgeDocument 知识库文档。
type KnowledgeDocument struct {
	ID        string    `json:"id"`
	KBID      string    `json:"kbId"`
	Title     string    `json:"title"`
	Source    string    `json:"source"`
	Content   string    `json:"content"`
	ChunkNum  int       `json:"chunkNum"`
	CreatedAt time.Time `json:"createdAt"`
}

// KnowledgeChunk 文档切片，embedding 以 JSON 数组存储。
type KnowledgeChunk struct {
	ID        string    `json:"id"`
	KBID      string    `json:"kbId"`
	DocID     string    `json:"docId"`
	Title     string    `json:"title"`
	Seq       int       `json:"seq"`
	Content   string    `json:"content"`
	Embedding []float64 `json:"embedding,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// RetrievedChunk 检索结果。
type RetrievedChunk struct {
	ChunkID      string  `json:"chunkId"`
	DocID        string  `json:"docId"`
	KBID         string  `json:"kbId"`
	Title        string  `json:"title"`
	Content      string  `json:"content"`
	Score        float64 `json:"score"`
	VectorScore  float64 `json:"vectorScore"`
	KeywordScore float64 `json:"keywordScore"`
	RerankScore  float64 `json:"rerankScore"`
	Origin       string  `json:"origin"`
}

// SearchRequest 知识检索请求（第三方适配器共用）。
type SearchRequest struct {
	Query        string   `json:"query"`
	TopK         int      `json:"topK"`
	KnowledgeIDs []string `json:"knowledgeIds"`
}

// RewriteResult 查询改写结果。
type RewriteResult struct {
	Query   string `json:"query"`
	Applied bool   `json:"applied"`
	Mode    string `json:"mode"`
	Reason  string `json:"reason,omitempty"`
}

// HistoryTurn 供改写/重排使用的历史对话轮次。
type HistoryTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
