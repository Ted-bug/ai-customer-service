// Package textutil 提供中文友好的文本归一化与相似度计算工具。
package textutil

import (
	"math"
	"strings"
	"unicode"
)

// Normalize 统一小写、去除空白与常见标点，便于敏感词/QA 匹配。
func Normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if unicode.IsSpace(r) {
			continue
		}
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Tokens 提取检索词：英文/数字按词切分，中文按二元组切分。
func Tokens(s string) []string {
	normalized := strings.ToLower(s)
	var (
		out   []string
		word  []rune
		runes []rune
	)
	flushWord := func() {
		if len(word) > 0 {
			out = append(out, string(word))
			word = word[:0]
		}
	}
	flushRunes := func() {
		if len(runes) == 0 {
			return
		}
		if len(runes) == 1 {
			out = append(out, string(runes))
			runes = runes[:0]
			return
		}
		for i := 0; i < len(runes)-1; i++ {
			out = append(out, string(runes[i:i+2]))
		}
		runes = runes[:0]
	}
	for _, r := range normalized {
		switch {
		case unicode.Is(unicode.Han, r):
			flushWord()
			runes = append(runes, r)
		case unicode.IsLetter(r), unicode.IsDigit(r):
			flushRunes()
			word = append(word, r)
		default:
			flushWord()
			flushRunes()
		}
	}
	flushWord()
	flushRunes()
	return out
}

// Overlap 计算查询词在文档中的覆盖率（0~1）。
func Overlap(queryTokens, docTokens []string) float64 {
	if len(queryTokens) == 0 || len(docTokens) == 0 {
		return 0
	}
	set := make(map[string]struct{}, len(docTokens))
	for _, t := range docTokens {
		set[t] = struct{}{}
	}
	hit := 0
	for _, t := range queryTokens {
		if _, ok := set[t]; ok {
			hit++
		}
	}
	return float64(hit) / float64(len(queryTokens))
}

// Jaccard 计算两个词集合的 Jaccard 相似度。
func Jaccard(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	setA := make(map[string]struct{}, len(a))
	for _, t := range a {
		setA[t] = struct{}{}
	}
	setB := make(map[string]struct{}, len(b))
	for _, t := range b {
		setB[t] = struct{}{}
	}
	inter := 0
	for t := range setA {
		if _, ok := setB[t]; ok {
			inter++
		}
	}
	union := len(setA) + len(setB) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// CharCoverage 计算候选文本中有多少字符出现在查询中，适合中文短问句匹配。
func CharCoverage(query, candidate string) float64 {
	queryChars := map[rune]struct{}{}
	for _, r := range Normalize(query) {
		queryChars[r] = struct{}{}
	}
	candidateChars := map[rune]struct{}{}
	for _, r := range Normalize(candidate) {
		candidateChars[r] = struct{}{}
	}
	if len(candidateChars) == 0 {
		return 0
	}
	hit := 0
	for r := range candidateChars {
		if _, ok := queryChars[r]; ok {
			hit++
		}
	}
	return float64(hit) / float64(len(candidateChars))
}

// Cosine 计算两个等长向量的余弦相似度。
func Cosine(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// Truncate 按字符截断，超出时追加省略号。
func Truncate(s string, max int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max]) + "…"
}
