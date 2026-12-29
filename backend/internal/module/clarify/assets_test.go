package clarify

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeRelAssetPath_BlocksTraversal(t *testing.T) {
	bad := []string{"", "../etc/passwd", "a/../../secret.png", "__MACOSX/foo.png", ".DS_Store"}
	for _, b := range bad {
		if _, err := sanitizeRelAssetPath(b); err == nil {
			t.Errorf("expected path %q to be rejected", b)
		}
	}
	good, err := sanitizeRelAssetPath("图片和附件/image%2016.png")
	if err != nil || good != "图片和附件/image 16.png" {
		t.Fatalf("expected decoded Chinese+space path, got %q err=%v", good, err)
	}
}

func TestImportZipArchive_ExtractsMarkdownAndRelativeImages(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addFile := func(name string, content []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}

	addFile("导出包/PRD.md", []byte("# 需求文档\n\n![原型](图片和附件/image%2016.png)\n"))
	addFile("导出包/图片和附件/image 16.png", []byte("\x89PNG\r\n\x1a\nfake-png-bytes"))
	addFile("导出包/__MACOSX/._image 16.png", []byte("junk"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	tmpDir := t.TempDir()
	res, err := ImportZipArchive(tmpDir, "req_test_01", buf.Bytes())
	if err != nil {
		t.Fatalf("ImportZipArchive failed: %v", err)
	}
	if !strings.Contains(res.Markdown, "![原型](图片和附件/image%2016.png)") {
		t.Fatalf("unexpected markdown: %q", res.Markdown)
	}
	if res.AssetCount != 1 {
		t.Fatalf("expected 1 asset, got %d (%+v)", res.AssetCount, res.Assets)
	}
	if res.Assets[0].RelPath != "图片和附件/image 16.png" {
		t.Fatalf("unexpected rel_path: %q", res.Assets[0].RelPath)
	}
	expectedOnDisk := filepath.Join(tmpDir, "req_test_01", "图片和附件", "image 16.png")
	if _, err := os.Stat(expectedOnDisk); err != nil {
		t.Fatalf("expected file on disk at %s: %v", expectedOnDisk, err)
	}
}

func TestImportZipArchive_DecodesWindowsGBKFilenames(t *testing.T) {
	// 构造 Windows GBK 编码路径的 ZIP（NonUTF8=true）
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	gbkFolder := []byte{0xcd, 0xbc, 0xc6, 0xac} // "图片" in GBK
	hdr := &zip.FileHeader{Name: string(gbkFolder) + "/demo.png", Method: zip.Deflate, NonUTF8: true}
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nfake"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	tmpDir := t.TempDir()
	res, err := ImportZipArchive(tmpDir, "req_gbk_01", buf.Bytes())
	if err != nil {
		t.Fatalf("ImportZipArchive GBK failed: %v", err)
	}
	if res.AssetCount != 1 || res.Assets[0].RelPath != "demo.png" {
		t.Fatalf("unexpected GBK zip result: %+v", res)
	}
}
