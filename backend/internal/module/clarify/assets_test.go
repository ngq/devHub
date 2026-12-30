package clarify

import (
	"archive/zip"
	"bytes"
	"context"
	"github.com/ngq/admin-platform/internal/pkg/docstorage"
	"gorm.io/gorm"
	"strings"
	"testing"
)

func assetFixture(t *testing.T) *gorm.DB {
	t.Helper()
	for _, key := range []string{"REGION", "ENDPOINT", "BUCKET", "SECURITY_TOKEN", "ACCESS_KEY_ID", "ACCESS_KEY_SECRET"} {
		t.Setenv("DEVHUB_OSS_"+key, "")
	}
	t.Setenv("DEVHUB_DOC_ASSETS_DIR", t.TempDir())
	_, db := newTestClarifyService(t)
	if err := db.Exec("CREATE TABLE dh_req_asset (req_id TEXT,rel_path TEXT,driver TEXT,object_key TEXT,size INTEGER,content_type TEXT,PRIMARY KEY(req_id,rel_path))").Error; err != nil {
		t.Fatal(err)
	}
	return db
}
func expectAsset(t *testing.T, db *gorm.DB, reqID, rel, content string) {
	t.Helper()
	var ref reqAsset
	if err := db.Table("dh_req_asset").Where("req_id=? AND rel_path=?", reqID, rel).Take(&ref).Error; err != nil {
		t.Fatal(err)
	}
	data, err := docstorage.Read(context.Background(), ref.Driver, ref.ObjectKey)
	if err != nil || ref.Driver != "local" || string(data) != content {
		t.Fatalf("incorrect image data at %s: %v", rel, err)
	}
}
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

	db := assetFixture(t)
	res, err := importZipArchive(context.Background(), db, "req_test_01", buf.Bytes())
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
	expectAsset(t, db, "req_test_01", "图片和附件/image 16.png", "\x89PNG\r\n\x1a\nfake-png-bytes")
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

	res, err := importZipArchive(context.Background(), assetFixture(t), "req_gbk_01", buf.Bytes())
	if err != nil {
		t.Fatalf("ImportZipArchive GBK failed: %v", err)
	}
	if res.AssetCount != 1 || res.Assets[0].RelPath != "demo.png" {
		t.Fatalf("unexpected GBK zip result: %+v", res)
	}
}
