// Package prdimage resolves local Markdown images without touching code examples.
package prdimage

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

const MaxFile = 25 << 20
const MaxTotal = 50 << 20
const MaxFiles = 500

func Name(data []byte) (string, error) {
	if len(data) == 0 || len(data) > MaxFile {
		return "", fmt.Errorf("图片为空或超过 25 MiB")
	}
	var ext string
	switch http.DetectContentType(data) {
	case "image/png":
		ext = "png"
	case "image/jpeg":
		ext = "jpg"
	case "image/gif":
		ext = "gif"
	case "image/webp":
		ext = "webp"
	case "image/bmp":
		ext = "bmp"
	default:
		return "", fmt.Errorf("仅支持 PNG、JPEG、GIF、WebP、BMP 图片")
	}
	return fmt.Sprintf("sync/%x.%s", sha256.Sum256(data), ext), nil
}

var parser = goldmark.New(goldmark.WithExtensions(extension.Table))

// Rewrite only actual image destinations. Reference-style images point into
// the definition, which can precede the image or be shared by several uses.
func Rewrite(source []byte, resolve func(string) (string, error)) (string, error) {
	if !bytes.Contains(source, []byte("![")) {
		return string(source), nil
	}
	root := parser.Parser().Parse(text.NewReader(source))
	type edit struct {
		offset, end int
		value       string
	}
	var edits []edit
	seen := make(map[*byte]bool)
	err := ast.Walk(root, func(node ast.Node, enter bool) (ast.WalkStatus, error) {
		img, ok := node.(*ast.Image)
		if !enter || !ok {
			return ast.WalkContinue, nil
		}
		dest := img.Destination
		if len(dest) == 0 {
			return ast.WalkStop, fmt.Errorf("正文含空图片地址")
		}
		if seen[&dest[0]] {
			return ast.WalkContinue, nil
		}
		seen[&dest[0]] = true
		raw := string(dest)
		if strings.HasPrefix(raw, "/api/") || strings.HasPrefix(raw, "/docs/") || strings.HasPrefix(raw, "//") {
			return ast.WalkContinue, nil
		}
		u, err := url.Parse(raw)
		if err != nil {
			return ast.WalkStop, fmt.Errorf("图片路径无效：%q", raw)
		}
		if u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "data" {
			return ast.WalkContinue, nil
		}
		filename := path.Clean(strings.ReplaceAll(u.Path, `\`, "/"))
		if u.Scheme != "" || filename == "." || filename == ".." || strings.HasPrefix(filename, "../") || strings.HasPrefix(filename, "/") {
			return ast.WalkStop, fmt.Errorf("请将图片放在 Markdown 所在目录或其子目录：%q", raw)
		}
		value, err := resolve(filename)
		if err != nil {
			return ast.WalkStop, err
		}
		start := max(node.Pos(), 0)
		if img.Reference != nil {
			start = 0
		}
		for start < len(source) {
			i := bytes.Index(source[start:], dest)
			if i < 0 {
				break
			}
			start += i
			if &source[start] == &dest[0] {
				edits = append(edits, edit{start, start + len(dest), value})
				return ast.WalkContinue, nil
			}
			start++
		}
		return ast.WalkStop, fmt.Errorf("图片引用无法定位：%q", raw)
	})
	if err != nil {
		return "", err
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].offset < edits[j].offset })
	var out strings.Builder
	out.Grow(len(source))
	start := 0
	for _, e := range edits {
		out.Write(source[start:e.offset])
		out.WriteString(e.value)
		start = e.end
	}
	out.Write(source[start:])
	return out.String(), nil
}
