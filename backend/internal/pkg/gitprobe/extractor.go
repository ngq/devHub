package gitprobe

import (
	"path/filepath"
	"strings"

	"github.com/ngq/admin-platform/internal/pkg/contenthash"
)

// ExtractedSymbol 表示从某版本源码中提取出的符号定位与证据哈希。
type ExtractedSymbol struct {
	Symbol       string `json:"symbol"`
	Kind         string `json:"kind"` // func|struct|type|const|var|field|grep
	FilePath     string `json:"file_path"`
	LineStart    int    `json:"line_start"`
	LineEnd      int    `json:"line_end"`
	EvidenceHash string `json:"evidence_hash"`
}

// SymbolExtractor 定义按语言提取源码符号体的插件接口。
type SymbolExtractor interface {
	Supports(filePath string) bool
	Extract(filePath string, src []byte, symbol string) (ExtractedSymbol, bool)
}

// DefaultExtractors 按优先级返回内置符号提取器（Go AST 精确提取 + 通用行匹配降级）。
func DefaultExtractors() []SymbolExtractor {
	return []SymbolExtractor{
		&GoASTExtractor{},
		&GrepFallbackExtractor{},
	}
}

// ExtractSymbol 按内置提取器链路提取符号证据哈希。
func ExtractSymbol(filePath string, src []byte, symbol string) (ExtractedSymbol, bool) {
	for _, ext := range DefaultExtractors() {
		if ext.Supports(filePath) {
			if res, ok := ext.Extract(filePath, src, symbol); ok {
				return res, true
			}
		}
	}
	return ExtractedSymbol{}, false
}

// GrepFallbackExtractor 为非 Go 语言提供基于行文本锚定的降级提取（以匹配行及后续 5 行作为证据窗口）。
type GrepFallbackExtractor struct{}

func (g *GrepFallbackExtractor) Supports(_ string) bool { return true }

func (g *GrepFallbackExtractor) Extract(filePath string, src []byte, symbol string) (ExtractedSymbol, bool) {
	sym := strings.TrimSpace(symbol)
	if sym == "" {
		return ExtractedSymbol{}, false
	}
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	for i, line := range lines {
		if strings.Contains(line, sym) {
			end := min(len(lines), i+6)
			snippet := strings.Join(lines[i:end], "\n")
			return ExtractedSymbol{
				Symbol:       sym,
				Kind:         "grep",
				FilePath:     filepath.ToSlash(filePath),
				LineStart:    i + 1,
				LineEnd:      end,
				EvidenceHash: contenthash.DigestText(snippet),
			}, true
		}
	}
	return ExtractedSymbol{}, false
}
