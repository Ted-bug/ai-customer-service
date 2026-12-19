package knowledge

import (
	"context"
	"strings"
	"testing"

	"github.com/aics/ai-customer-service/internal/pkg/textutil"
)

func TestChunkKeepsMarkdownSections(t *testing.T) {
	content := "# 标题\n\n## 第一节\n内容一\n\n## 第二节\n内容二"
	chunks := Chunk(content, ChunkOptions{MaxRunes: 50, Overlap: 10})
	if len(chunks) < 2 {
		t.Fatalf("预期按标题切分为多个片段，实际 %d", len(chunks))
	}
	joined := strings.Join(chunks, "")
	if !strings.Contains(joined, "第一节") || !strings.Contains(joined, "第二节") {
		t.Fatal("切片丢失标题内容")
	}
}

func TestChunkLongSectionOverlap(t *testing.T) {
	long := strings.Repeat("云杉商城售后政策说明。", 80)
	chunks := Chunk(long, ChunkOptions{MaxRunes: 100, Overlap: 20})
	if len(chunks) < 3 {
		t.Fatalf("长文本应被切分为多个片段，实际 %d", len(chunks))
	}
	for _, chunk := range chunks {
		if len([]rune(chunk)) > 100 {
			t.Fatalf("片段长度超过上限: %d", len([]rune(chunk)))
		}
	}
}

func TestHashEmbedderSimilarity(t *testing.T) {
	embedder := NewHashEmbedder(384)
	vectors, err := embedder.Embed(context.Background(), []string{
		"退款怎么申请，退款多久到账",
		"退款申请流程与到账时间",
		"音箱无法连接无线网络",
	})
	if err != nil {
		t.Fatalf("向量化失败: %v", err)
	}
	related := textutil.Cosine(vectors[0], vectors[1])
	unrelated := textutil.Cosine(vectors[0], vectors[2])
	if related <= unrelated {
		t.Fatalf("相关文本相似度应更高: related=%v unrelated=%v", related, unrelated)
	}
}
