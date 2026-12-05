package contenthash

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

var (
	reMultiSpace = regexp.MustCompile(`[ \t]+`)
	reTableSep   = regexp.MustCompile(`^\|?(\s*:?-+:?\s*\|)+\s*:?-+:?\s*\|?$`)
)

// NormalizeMarkdown 对 Markdown 文本做语义归一化：
// 1. 统一换行符为 \n
// 2. 去除每行尾随空白，折叠连续空行为单个空行
// 3. 对 Markdown 表格行忽略列对齐空格与分隔线横杠数量差异
func NormalizeMarkdown(md string) string {
	text := strings.ReplaceAll(md, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	rawLines := strings.Split(text, "\n")

	out := make([]string, 0, len(rawLines))
	inFence := false
	prevBlank := false

	for _, line := range rawLines {
		trimmedRight := strings.TrimRight(line, " \t")
		trimmed := strings.TrimSpace(trimmedRight)

		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			out = append(out, trimmedRight)
			prevBlank = false
			continue
		}

		if inFence {
			out = append(out, trimmedRight)
			prevBlank = false
			continue
		}

		if trimmed == "" {
			if len(out) > 0 && !prevBlank {
				out = append(out, "")
				prevBlank = true
			}
			continue
		}

		prevBlank = false
		if isTableLine(trimmed) {
			out = append(out, normalizeTableLine(trimmed))
		} else {
			out = append(out, trimmedRight)
		}
	}

	// 去掉末尾可能残留的空行
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

func isTableLine(trimmed string) bool {
	return strings.Contains(trimmed, "|") &&
		(strings.HasPrefix(trimmed, "|") || strings.HasSuffix(trimmed, "|"))
}

func normalizeTableLine(trimmed string) string {
	if reTableSep.MatchString(trimmed) {
		parts := strings.Split(strings.Trim(trimmed, "|"), "|")
		cols := make([]string, 0, len(parts))
		for _, p := range parts {
			c := strings.TrimSpace(p)
			left := strings.HasPrefix(c, ":")
			right := strings.HasSuffix(c, ":")
			switch {
			case left && right:
				cols = append(cols, ":---:")
			case left:
				cols = append(cols, ":---")
			case right:
				cols = append(cols, "---:")
			default:
				cols = append(cols, "---")
			}
		}
		return "| " + strings.Join(cols, " | ") + " |"
	}

	parts := strings.Split(strings.Trim(trimmed, "|"), "|")
	cells := make([]string, 0, len(parts))
	for _, p := range parts {
		cells = append(cells, reMultiSpace.ReplaceAllString(strings.TrimSpace(p), " "))
	}
	return "| " + strings.Join(cells, " | ") + " |"
}

// DigestMarkdown 计算归一化 Markdown 的 16 位十六进制 sha256 摘要（用于陈旧判定）。
func DigestMarkdown(md string) string {
	norm := NormalizeMarkdown(md)
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])[:16]
}

// DigestText 对任意源码或纯文本去首尾与多余空白后计算 16 位十六进制 sha256 摘要。
func DigestText(s string) string {
	norm := strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	clean := make([]string, 0, len(lines))
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			clean = append(clean, reMultiSpace.ReplaceAllString(t, " "))
		}
	}
	sum := sha256.Sum256([]byte(strings.Join(clean, "\n")))
	return hex.EncodeToString(sum[:])[:16]
}

// DigestCanonicalJSON 对任意可序列化对象计算确定性 JSON 的完整 sha256（用于 context_pack）。
func DigestCanonicalJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// DigestArtifact 根据产物下所有块的 (anchor -> content_hash) 计算产物级摘要。
func DigestArtifact(blockHashes map[string]string) string {
	anchors := make([]string, 0, len(blockHashes))
	for a := range blockHashes {
		anchors = append(anchors, a)
	}
	sort.Strings(anchors)
	var b strings.Builder
	for _, a := range anchors {
		b.WriteString(a)
		b.WriteByte('=')
		b.WriteString(blockHashes[a])
		b.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])[:16]
}
