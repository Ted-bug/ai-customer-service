package knowledge

import (
	"context"
	"hash/fnv"
	"math"

	"github.com/aics/ai-customer-service/internal/pkg/textutil"
)

// HashEmbedder 本地哈希词向量实现。
// 优点：零外部依赖、离线可用；后续可通过 port.Embedder 替换为远程 embedding 服务。
type HashEmbedder struct {
	dim int
}

// NewHashEmbedder 创建哈希词向量器。
func NewHashEmbedder(dim int) *HashEmbedder {
	if dim <= 0 {
		dim = 384
	}
	return &HashEmbedder{dim: dim}
}

// Dimension 返回向量维度。
func (e *HashEmbedder) Dimension() int { return e.dim }

// Embed 将文本批量向量化。
func (e *HashEmbedder) Embed(_ context.Context, texts []string) ([][]float64, error) {
	out := make([][]float64, len(texts))
	for i, text := range texts {
		out[i] = e.embedOne(text)
	}
	return out, nil
}

func (e *HashEmbedder) embedOne(text string) []float64 {
	vec := make([]float64, e.dim)
	counts := map[string]int{}
	for _, token := range textutil.Tokens(text) {
		counts[token]++
	}
	for token, count := range counts {
		h := fnv.New64a()
		_, _ = h.Write([]byte(token))
		sum := h.Sum64()
		idx := int(sum % uint64(e.dim))
		sign := 1.0
		if sum&(1<<63) != 0 {
			sign = -1.0
		}
		// 次线性词频，抑制高频词支配向量。
		vec[idx] += sign * (1 + math.Log(float64(count)))
	}
	// L2 归一化。
	var norm float64
	for _, v := range vec {
		norm += v * v
	}
	if norm > 0 {
		norm = math.Sqrt(norm)
		for i := range vec {
			vec[i] /= norm
		}
	}
	return vec
}
