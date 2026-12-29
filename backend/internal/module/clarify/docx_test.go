package clarify

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportDocxArchive_ConvertsHeadingsTablesAndImages(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	add := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}

	add("word/styles.xml", `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:styleId="1"><w:name w:val="heading 1"/></w:style>
  <w:style w:type="paragraph" w:styleId="2"><w:name w:val="heading 2"/></w:style>
</w:styles>`)

	add("word/_rels/document.xml.rels", `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>
</Relationships>`)

	add("word/document.xml", `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
            xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="1"/></w:pPr><w:r><w:t>二期需求文档</w:t></w:r></w:p>
    <w:p><w:r><w:rPr><w:b/></w:rPr><w:t>核心目标</w:t></w:r><w:r><w:t>：支持图片与表格导入</w:t></w:r></w:p>
    <w:p><w:r><w:drawing><a:blip r:embed="rId1"/></w:drawing></w:r></w:p>
    <w:tbl>
      <w:tr><w:tc><w:p><w:r><w:t>模块</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>说明</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:r><w:t>登录</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>支持验证码</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>
  </w:body>
</w:document>`)

	wImg, err := zw.Create("word/media/image1.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = wImg.Write([]byte("\x89PNG\r\n\x1a\nfake-docx-img"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	tmpDir := t.TempDir()
	res, err := ImportDocxArchive(tmpDir, "req_docx_01", "需求说明书.docx", buf.Bytes())
	if err != nil {
		t.Fatalf("ImportDocxArchive failed: %v", err)
	}
	if !strings.Contains(res.Markdown, "# 二期需求文档") {
		t.Fatalf("expected H1 heading, got:\n%s", res.Markdown)
	}
	if !strings.Contains(res.Markdown, "**核心目标**") {
		t.Fatalf("expected bold text, got:\n%s", res.Markdown)
	}
	if !strings.Contains(res.Markdown, "![image1.png](docx_media/image1.png)") {
		t.Fatalf("expected extracted image markdown, got:\n%s", res.Markdown)
	}
	if !strings.Contains(res.Markdown, "| 模块 | 说明 |") || !strings.Contains(res.Markdown, "| 登录 | 支持验证码 |") {
		t.Fatalf("expected markdown table, got:\n%s", res.Markdown)
	}
	if res.AssetCount != 1 {
		t.Fatalf("expected 1 extracted image, got %d", res.AssetCount)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "req_docx_01", "docx_media", "image1.png")); err != nil {
		t.Fatalf("expected extracted image on disk: %v", err)
	}
}
