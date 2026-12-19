// Package knowledge 实现知识库切片、向量化与混合检索。
package knowledge

import (
	"regexp"
	"strings"
)

var headingPattern = regexp.MustCompile(`(?m)^#{1,4}\s+`)

// ChunkOptions 切片参数。
type ChunkOptions struct {
	MaxRunes int
	Overlap  int
}

// DefaultChunkOptions 默认切片参数。
func DefaultChunkOptions() ChunkOptions {
	return ChunkOptions{MaxRunes: 420, Overlap: 60}
}

// Chunk 按标题与段落切分 Markdown 文本，供知识库入库使用。
func Chunk(content string, opts ChunkOptions) []string {
	if opts.MaxRunes <= 0 {
		opts.MaxRunes = 420
	}
	if opts.Overlap < 0 || opts.Overlap >= opts.MaxRunes {
		opts.Overlap = 60
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	sections := splitSections(content)
	var chunks []string
	for _, section := range sections {
		section = strings.TrimSpace(section)
		if section == "" {
			continue
		}
		// 过滤只有标题没有正文的片段，避免占位切片干扰检索。
		if len([]rune(strings.TrimSpace(stripHeadings(section)))) < 2 {
			continue
		}
		runes := []rune(section)
		if len(runes) <= opts.MaxRunes {
			chunks = append(chunks, section)
			continue
		}
		step := opts.MaxRunes - opts.Overlap
		for start := 0; start < len(runes); start += step {
			end := start + opts.MaxRunes
			if end > len(runes) {
				end = len(runes)
			}
			chunks = append(chunks, strings.TrimSpace(string(runes[start:end])))
			if end == len(runes) {
				break
			}
		}
	}
	return chunks
}

// splitSections 以 Markdown 标题为界切分，标题随正文保留。
func splitSections(content string) []string {
	lines := strings.Split(content, "\n")
	var (
		sections []string
		current  []string
	)
	for _, line := range lines {
		if headingPattern.MatchString(line) && len(current) > 0 {
			sections = append(sections, strings.Join(current, "\n"))
			current = current[:0]
		}
		current = append(current, line)
	}
	if len(current) > 0 {
		sections = append(sections, strings.Join(current, "\n"))
	}
	return sections
}

// stripHeadings 去掉 Markdown 标题行，用于判断片段是否只有标题。
func stripHeadings(section string) string {
	var b strings.Builder
	for _, line := range strings.Split(section, "\n") {
		if headingPattern.MatchString(line) {
			continue
		}
		b.WriteString(line)
	}
	return b.String()
}
