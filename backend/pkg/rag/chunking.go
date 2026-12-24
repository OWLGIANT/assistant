package rag

import (
	"strings"
	"unicode/utf8"
)

// ChunkConfig 分块配置
type ChunkConfig struct {
	ChunkSize      int // 目标字符数
	ChunkOverlap   int // 重叠字符数
	MinChunkChars  int // 最小片段长度
}

// Chunker 文档分块器
type Chunker struct {
	config ChunkConfig
}

// NewChunker 创建分块器
func NewChunker(config ChunkConfig) *Chunker {
	return &Chunker{config: config}
}

// Chunk 对文档进行分块
func (c *Chunker) Chunk(text string) []string {
	if text == "" {
		return []string{}
	}

	// 1. 按段落分割
	paragraphs := c.splitParagraphs(text)

	// 2. 合并小段落，分割大段落
	chunks := []string{}
	currentChunk := ""

	for _, para := range paragraphs {
		paraLen := utf8.RuneCountInString(para)
		currentLen := utf8.RuneCountInString(currentChunk)

		// 如果当前块+新段落不超过限制，合并
		if currentLen+paraLen < c.config.ChunkSize {
			if currentChunk != "" {
				currentChunk += "\n\n"
			}
			currentChunk += para
		} else {
			// 保存当前块
			if currentLen >= c.config.MinChunkChars {
				chunks = append(chunks, currentChunk)
			}

			// 大段落需要分割
			if paraLen > c.config.ChunkSize {
				subChunks := c.splitLargeParagraph(para)
				chunks = append(chunks, subChunks...)
				currentChunk = ""
			} else {
				currentChunk = para
			}
		}
	}

	// 保存最后一块
	if utf8.RuneCountInString(currentChunk) >= c.config.MinChunkChars {
		chunks = append(chunks, currentChunk)
	}

	// 3. 添加重叠
	if c.config.ChunkOverlap > 0 {
		chunks = c.addOverlap(chunks)
	}

	return chunks
}

// splitParagraphs 按段落分割
func (c *Chunker) splitParagraphs(text string) []string {
	// 按双换行符分割
	paragraphs := strings.Split(text, "\n\n")

	result := []string{}
	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para != "" {
			result = append(result, para)
		}
	}

	return result
}

// splitLargeParagraph 分割大段落
func (c *Chunker) splitLargeParagraph(para string) []string {
	chunks := []string{}

	// 按句子分割
	sentences := c.splitSentences(para)

	currentChunk := ""
	for _, sent := range sentences {
		sentLen := utf8.RuneCountInString(sent)
		currentLen := utf8.RuneCountInString(currentChunk)

		if currentLen+sentLen < c.config.ChunkSize {
			if currentChunk != "" {
				currentChunk += " "
			}
			currentChunk += sent
		} else {
			if currentLen >= c.config.MinChunkChars {
				chunks = append(chunks, currentChunk)
			}
			currentChunk = sent
		}
	}

	if utf8.RuneCountInString(currentChunk) >= c.config.MinChunkChars {
		chunks = append(chunks, currentChunk)
	}

	return chunks
}

// splitSentences 按句子分割
func (c *Chunker) splitSentences(text string) []string {
	// 简单实现：按标点符号分割
	text = strings.ReplaceAll(text, "。", "。\n")
	text = strings.ReplaceAll(text, "！", "！\n")
	text = strings.ReplaceAll(text, "？", "？\n")
	text = strings.ReplaceAll(text, ".", ".\n")
	text = strings.ReplaceAll(text, "!", "!\n")
	text = strings.ReplaceAll(text, "?", "?\n")

	sentences := strings.Split(text, "\n")
	result := []string{}
	for _, sent := range sentences {
		sent = strings.TrimSpace(sent)
		if sent != "" {
			result = append(result, sent)
		}
	}

	return result
}

// addOverlap 添加重叠
func (c *Chunker) addOverlap(chunks []string) []string {
	if len(chunks) <= 1 {
		return chunks
	}

	result := []string{chunks[0]}

	for i := 1; i < len(chunks); i++ {
		// 取前一块的尾部
		prev := chunks[i-1]
		prevRunes := []rune(prev)
		overlapStart := len(prevRunes) - c.config.ChunkOverlap
		if overlapStart < 0 {
			overlapStart = 0
		}
		overlap := string(prevRunes[overlapStart:])

		// 添加到当前块
		current := chunks[i]
		if !strings.HasPrefix(current, overlap) {
			current = overlap + "\n\n" + current
		}

		result = append(result, current)
	}

	return result
}

// ChunkDocument 对文档进行分块并返回结构化结果
func (c *Chunker) ChunkDocument(documentID, content string) []DocumentChunk {
	textChunks := c.Chunk(content)

	result := make([]DocumentChunk, len(textChunks))
	for i, text := range textChunks {
		result[i] = DocumentChunk{
			DocumentID: documentID,
			Content:    text,
			ChunkIndex: i,
		}
	}

	return result
}

// DocumentChunk 文档片段
type DocumentChunk struct {
	DocumentID string
	Content    string
	ChunkIndex int
}
