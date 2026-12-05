package anchor

import (
	"sort"
	"strings"
)

const (
	defaultContextRadius = 2
	DefaultWindowRadius  = 40
)

// Context 保存目标行原文及上下各 2 行上下文，用于文档/代码改行后的防漂移重定位。
type Context struct {
	LineText      string `json:"line_text"`
	ContextBefore string `json:"context_before"`
	ContextAfter  string `json:"context_after"`
}

// Signature 描述一条已存储的行内锚点签名。
type Signature struct {
	LineNumber int `json:"line_number"`
	Context
}

// Status 重定位状态：exact（原位命中）、relocated（邻近窗口唯一命中）、drifted（改写/删除/歧义）。
type Status string

const (
	StatusExact     Status = "exact"
	StatusRelocated Status = "relocated"
	StatusDrifted   Status = "drifted"
)

// Relocated 表示锚点重定位结果。
type Relocated struct {
	Status       Status `json:"status"`
	Line         int    `json:"line,omitempty"`
	OriginalLine int    `json:"original_line"`
}

func normalizeLine(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

func splitLines(src string) []string {
	return strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
}

// ExtractContext 提取 1-based 行号处的行文本与上下各 2 行上下文。
func ExtractContext(source string, lineNumber int) (Context, bool) {
	lines := splitLines(source)
	if lineNumber < 1 || lineNumber > len(lines) {
		return Context{}, false
	}
	beforeStart := max(0, lineNumber-1-defaultContextRadius)
	afterEnd := min(len(lines), lineNumber+defaultContextRadius)
	return Context{
		LineText:      lines[lineNumber-1],
		ContextBefore: strings.Join(lines[beforeStart:lineNumber-1], "\n"),
		ContextAfter:  strings.Join(lines[lineNumber:afterEnd], "\n"),
	}, true
}

func scoreContextMatch(lines []string, candidateLine int, expectedBefore, expectedAfter string) int {
	beforeStart := max(0, candidateLine-1-defaultContextRadius)
	afterEnd := min(len(lines), candidateLine+defaultContextRadius)

	actualBefore := make([]string, 0, defaultContextRadius)
	for _, l := range lines[beforeStart : candidateLine-1] {
		actualBefore = append(actualBefore, normalizeLine(l))
	}
	actualAfter := make([]string, 0, defaultContextRadius)
	for _, l := range lines[candidateLine:afterEnd] {
		actualAfter = append(actualAfter, normalizeLine(l))
	}

	var wantBefore, wantAfter []string
	if expectedBefore != "" {
		for _, l := range splitLines(expectedBefore) {
			wantBefore = append(wantBefore, normalizeLine(l))
		}
	}
	if expectedAfter != "" {
		for _, l := range splitLines(expectedAfter) {
			wantAfter = append(wantAfter, normalizeLine(l))
		}
	}

	score := 0
	if hasNonEmpty(wantBefore) && strings.Join(actualBefore, "\n") == strings.Join(wantBefore, "\n") {
		score += 2
	}
	if hasNonEmpty(wantAfter) && strings.Join(actualAfter, "\n") == strings.Join(wantAfter, "\n") {
		score += 2
	}
	if len(wantBefore) > 0 && len(actualBefore) > 0 {
		wp := wantBefore[len(wantBefore)-1]
		if wp != "" && actualBefore[len(actualBefore)-1] == wp {
			score += 2
		}
	}
	if len(wantAfter) > 0 && len(actualAfter) > 0 {
		wn := wantAfter[0]
		if wn != "" && actualAfter[0] == wn {
			score += 2
		}
	}
	if len(wantBefore) >= 2 && len(actualBefore) >= 2 {
		wp2 := wantBefore[len(wantBefore)-2]
		if wp2 != "" && actualBefore[len(actualBefore)-2] == wp2 {
			score++
		}
	}
	if len(wantAfter) >= 2 && len(actualAfter) >= 2 {
		wn2 := wantAfter[1]
		if wn2 != "" && actualAfter[1] == wn2 {
			score++
		}
	}
	return score
}

func hasNonEmpty(list []string) bool {
	for _, s := range list {
		if s != "" {
			return true
		}
	}
	return false
}

// Relocate 验证锚点是否仍指向相同行；当邻近插删行引起行号偏移时在 ±windowRadius 内按上下文打分重定位，
// 若行被改写/删除或出现歧义平局则返回 StatusDrifted（拒绝瞎猜）。
func Relocate(sig Signature, source string, windowRadius int) Relocated {
	if windowRadius <= 0 {
		windowRadius = DefaultWindowRadius
	}
	lines := splitLines(source)
	target := normalizeLine(sig.LineText)
	hasContext := normalizeLine(sig.ContextBefore) != "" || normalizeLine(sig.ContextAfter) != ""

	// 1. 原位精确命中
	if sig.LineNumber >= 1 && sig.LineNumber <= len(lines) {
		if normalizeLine(lines[sig.LineNumber-1]) == target {
			if target != "" {
				return Relocated{Status: StatusExact, Line: sig.LineNumber, OriginalLine: sig.LineNumber}
			}
			if scoreContextMatch(lines, sig.LineNumber, sig.ContextBefore, sig.ContextAfter) >= 2 {
				return Relocated{Status: StatusExact, Line: sig.LineNumber, OriginalLine: sig.LineNumber}
			}
		}
	}

	// 2. 在 ±windowRadius 内扫描候选行并打分
	minLine := max(1, sig.LineNumber-windowRadius)
	maxLine := min(len(lines), sig.LineNumber+windowRadius)
	type candidate struct {
		line     int
		score    int
		distance int
	}
	var candidates []candidate
	for line := minLine; line <= maxLine; line++ {
		if normalizeLine(lines[line-1]) != target {
			continue
		}
		sc := scoreContextMatch(lines, line, sig.ContextBefore, sig.ContextAfter)
		if target == "" && sc < 2 {
			continue
		}
		dist := line - sig.LineNumber
		if dist < 0 {
			dist = -dist
		}
		candidates = append(candidates, candidate{line: line, score: sc, distance: dist})
	}

	if len(candidates) == 0 {
		return Relocated{Status: StatusDrifted, OriginalLine: sig.LineNumber}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].distance < candidates[j].distance
	})

	best := candidates[0]
	if len(candidates) > 1 && best.score == 0 && hasContext {
		return Relocated{Status: StatusDrifted, OriginalLine: sig.LineNumber}
	}
	if len(candidates) > 1 && candidates[1].score == best.score && candidates[1].distance == best.distance {
		return Relocated{Status: StatusDrifted, OriginalLine: sig.LineNumber}
	}
	if best.line == sig.LineNumber {
		return Relocated{Status: StatusExact, Line: best.line, OriginalLine: sig.LineNumber}
	}
	return Relocated{Status: StatusRelocated, Line: best.line, OriginalLine: sig.LineNumber}
}
