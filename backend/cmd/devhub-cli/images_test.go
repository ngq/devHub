package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectImages(t *testing.T) {
	dir := t.TempDir()
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(dir, "图片"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"图片/流程 1.png", "副本.png"} {
		if err = os.WriteFile(filepath.Join(dir, file), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	input := "| 名称 | 示意图 |\n|---|---|\n| 图 | ![流程](图片/流程%201.png \"说明\") |\n\n![乙][b]\n\n[b]: 副本.png\n\n![甲](<图片/流程 1.png>)\n\n`![忽略](无.png)`\n\n![外链](https://example.org/图.png)"
	text, images, err := collectImages(dir, []byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 1 || strings.Count(text, "sync/") != 3 || !strings.Contains(text, "`![忽略](无.png)`") || !strings.Contains(text, "https://example.org/图.png") || !strings.Contains(text, `"说明"`) {
		t.Fatalf("incorrect rewrite: %s", text)
	}
	for _, file := range []string{"../out.png", "/tmp/example.png", "不存在.png"} {
		if _, _, err := collectImages(dir, []byte("![图]("+file+")")); err == nil {
			t.Errorf("accepted %q", file)
		}
	}
}
