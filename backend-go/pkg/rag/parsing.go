package rag

import (
	"bytes"
	"fmt"
	"io"
	"strings"
)

// Parser 文档解析器接口
type Parser interface {
	Parse(reader io.Reader) (string, error)
	SupportedExtensions() []string
}

// TextParser 纯文本解析器
type TextParser struct{}

func (p *TextParser) Parse(reader io.Reader) (string, error) {
	buf := new(bytes.Buffer)
	_, err := io.Copy(buf, reader)
	if err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (p *TextParser) SupportedExtensions() []string {
	return []string{".txt", ".md"}
}

// PDFParser PDF 解析器（占位）
type PDFParser struct{}

func (p *PDFParser) Parse(reader io.Reader) (string, error) {
	// TODO: 实现 PDF 解析
	// 可以使用 github.com/unidoc/unipdf
	return "", fmt.Errorf("PDF parsing not implemented yet")
}

func (p *PDFParser) SupportedExtensions() []string {
	return []string{".pdf"}
}

// DOCXParser DOCX 解析器（占位）
type DOCXParser struct{}

func (p *DOCXParser) Parse(reader io.Reader) (string, error) {
	// TODO: 实现 DOCX 解析
	// 可以使用 github.com/nguyenthenguyen/docx
	return "", fmt.Errorf("DOCX parsing not implemented yet")
}

func (p *DOCXParser) SupportedExtensions() []string {
	return []string{".docx", ".doc"}
}

// ParserRegistry 解析器注册表
type ParserRegistry struct {
	parsers map[string]Parser
}

// NewParserRegistry 创建解析器注册表
func NewParserRegistry() *ParserRegistry {
	registry := &ParserRegistry{
		parsers: make(map[string]Parser),
	}

	// 注册默认解析器
	registry.Register(&TextParser{})
	registry.Register(&PDFParser{})
	registry.Register(&DOCXParser{})

	return registry
}

// Register 注册解析器
func (r *ParserRegistry) Register(parser Parser) {
	for _, ext := range parser.SupportedExtensions() {
		r.parsers[strings.ToLower(ext)] = parser
	}
}

// GetParser 获取解析器
func (r *ParserRegistry) GetParser(filename string) (Parser, error) {
	// 提取扩展名
	ext := ""
	if idx := strings.LastIndex(filename, "."); idx >= 0 {
		ext = strings.ToLower(filename[idx:])
	}

	parser, ok := r.parsers[ext]
	if !ok {
		return nil, fmt.Errorf("unsupported file type: %s", ext)
	}

	return parser, nil
}

// Parse 解析文档
func (r *ParserRegistry) Parse(filename string, reader io.Reader) (string, error) {
	parser, err := r.GetParser(filename)
	if err != nil {
		return "", err
	}

	return parser.Parse(reader)
}

// CleanText 清理文本
func CleanText(text string) string {
	// 去除多余空白
	text = strings.TrimSpace(text)

	// 统一换行符
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	// 去除多余空行
	lines := strings.Split(text, "\n")
	cleaned := []string{}
	prevEmpty := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		isEmpty := line == ""

		if !isEmpty {
			cleaned = append(cleaned, line)
			prevEmpty = false
		} else if !prevEmpty {
			cleaned = append(cleaned, "")
			prevEmpty = true
		}
	}

	return strings.Join(cleaned, "\n")
}
